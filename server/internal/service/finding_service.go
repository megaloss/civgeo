package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"civ-server/internal/config"
	"civ-server/internal/domain"
	"civ-server/internal/eventbus"
	"civ-server/internal/geo"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// FindingService handles atomic claiming of ruins, relics, and resource caches.
type FindingService struct {
	pool *pgxpool.Pool
	cfg  config.Config
	bus  eventbus.Bus
}

// NewFindingService creates a FindingService.
func NewFindingService(pool *pgxpool.Pool, cfg config.Config, bus eventbus.Bus) *FindingService {
	return &FindingService{pool: pool, cfg: cfg, bus: bus}
}

// ClaimFindingResponse is returned after a successful claim.
type ClaimFindingResponse struct {
	FindingID      string               `json:"finding_id"`
	Kind           string               `json:"kind"`
	Title          string               `json:"title"`
	SpriteKey      string               `json:"sprite_key"`
	RelicTitle     string               `json:"relic_title"`
	LandmarkName   string               `json:"landmark_name"`
	Reward         domain.Resources     `json:"reward"`
	EraScoreGained int                  `json:"era_score_gained"`
	CoinsGained    int                  `json:"coins_gained,omitempty"`
	Player         domain.PlayerProfile `json:"player"`
}

// Claim atomically claims an exclusive or per-player finding within interaction range.
func (s *FindingService) Claim(ctx context.Context, playerID, findingID string) (ClaimFindingResponse, error) {
	if _, err := uuid.Parse(findingID); err != nil {
		return ClaimFindingResponse{}, newAppError(http.StatusBadRequest, "invalid_finding_id", "finding id must be a UUID")
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ClaimFindingResponse{}, fmt.Errorf("begin claim tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var lastH3 *string
	var username string
	var playerResRaw []byte
	var beaconExpiresAt *time.Time
	err = tx.QueryRow(ctx, `
		SELECT CASE WHEN `+freshVerifiedLocationSQL+` THEN last_h3 ELSE NULL END, username, resources, beacon_buff_expires_at
		FROM players
		WHERE id = $1
		FOR UPDATE
	`, playerID).Scan(&lastH3, &username, &playerResRaw, &beaconExpiresAt)
	if err != nil {
		return ClaimFindingResponse{}, fmt.Errorf("lock player: %w", err)
	}
	if lastH3 == nil || *lastH3 == "" {
		return ClaimFindingResponse{}, newAppError(http.StatusBadRequest, "location_required", "report your location before claiming findings")
	}

	var playerRes domain.Resources
	if err := json.Unmarshal(playerResRaw, &playerRes); err != nil {
		return ClaimFindingResponse{}, err
	}

	var targetH3, parentH3, kind, claimMode, title string
	var osmID, storedSpriteKey *string
	var rewardRaw []byte
	var expiresAt *time.Time
	err = tx.QueryRow(ctx, `
		SELECT f.h3_index, h.parent_h3, f.kind, f.claim_mode, f.title, f.osm_id, f.sprite_key, f.reward, f.expires_at
		FROM findings f
		JOIN hexes h ON h.h3_index = f.h3_index
		WHERE f.id = $1
	`, findingID).Scan(&targetH3, &parentH3, &kind, &claimMode, &title, &osmID, &storedSpriteKey, &rewardRaw, &expiresAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ClaimFindingResponse{}, newAppError(http.StatusNotFound, "finding_not_found", "finding does not exist")
		}
		return ClaimFindingResponse{}, fmt.Errorf("load finding: %w", err)
	}
	if expiresAt != nil && expiresAt.Before(time.Now().UTC()) {
		return ClaimFindingResponse{}, newAppError(http.StatusGone, "finding_expired", "finding has expired")
	}

	dist, err := geo.GridDistance(*lastH3, targetH3)
	if err != nil {
		return ClaimFindingResponse{}, fmt.Errorf("grid distance: %w", err)
	}
	if dist > s.cfg.InteractionRadius {
		return ClaimFindingResponse{}, newAppError(http.StatusForbidden, "too_far", "move closer to interact with this finding")
	}
	if err := authorizeVisibleCellAction(ctx, tx, playerID, targetH3); err != nil {
		return ClaimFindingResponse{}, err
	}

	var reward domain.Resources
	if err := json.Unmarshal(rewardRaw, &reward); err != nil {
		return ClaimFindingResponse{}, err
	}

	switch claimMode {
	case "exclusive":
		var claimedID string
		err = tx.QueryRow(ctx, `
			UPDATE findings
			SET claimed_by = $1, claimed_at = now()
			WHERE id = $2
			  AND claim_mode = 'exclusive'
			  AND claimed_by IS NULL
			  AND (expires_at IS NULL OR expires_at > now())
			RETURNING id::text
		`, playerID, findingID).Scan(&claimedID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ClaimFindingResponse{}, newAppError(http.StatusConflict, "already_claimed", "this finding has already been claimed")
		}
		if err != nil {
			return ClaimFindingResponse{}, fmt.Errorf("atomic exclusive claim: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO finding_claims (finding_id, player_id)
			VALUES ($1, $2)
			ON CONFLICT (finding_id, player_id) DO NOTHING
		`, findingID, playerID); err != nil {
			return ClaimFindingResponse{}, fmt.Errorf("record exclusive claim row: %w", err)
		}
	case "per_player":
		var insertedID string
		err = tx.QueryRow(ctx, `
			INSERT INTO finding_claims (finding_id, player_id)
			VALUES ($1, $2)
			ON CONFLICT (finding_id, player_id) DO NOTHING
			RETURNING finding_id::text
		`, findingID, playerID).Scan(&insertedID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ClaimFindingResponse{}, newAppError(http.StatusConflict, "already_claimed", "you have already claimed this finding")
		}
		if err != nil {
			return ClaimFindingResponse{}, fmt.Errorf("per_player claim: %w", err)
		}
	default:
		return ClaimFindingResponse{}, fmt.Errorf("unknown claim_mode %q", claimMode)
	}

	buffs, _, _ := loadPlayerActiveBuffs(ctx, tx, playerID, beaconExpiresAt, time.Now().UTC())
	if kind == "resource_cache" && buffs.CacheBonusPct > 0 {
		reward = ApplyPercentBonus(reward, buffs.CacheBonusPct)
	}
	beaconActive := buffs.BeaconActive
	eraBonus := ApplyBeaconEraBonus(10, beaconActive)
	coinsGained := 0
	if kind == "rare_relic" {
		econCfg, cfgErr := LoadEconomyConfig(ctx, tx)
		if cfgErr != nil {
			return ClaimFindingResponse{}, cfgErr
		}
		coinsGained = econCfg.RareRelicCoinReward
	}
	newRes := playerRes.Add(reward)
	newResRaw, err := json.Marshal(newRes)
	if err != nil {
		return ClaimFindingResponse{}, err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE players
		SET resources = $1, era_score = era_score + $2, coins = coins + $3
		WHERE id = $4
	`, newResRaw, eraBonus, coinsGained, playerID); err != nil {
		return ClaimFindingResponse{}, fmt.Errorf("credit player reward: %w", err)
	}
	if _, err := grantEraRewards(ctx, tx, playerID); err != nil {
		return ClaimFindingResponse{}, err
	}
	if coinsGained > 0 {
		ref := findingID
		if err := recordCoinLedger(ctx, tx, playerID, coinsGained, "rare_relic", &ref); err != nil {
			return ClaimFindingResponse{}, fmt.Errorf("record rare relic coin ledger: %w", err)
		}
	}

	spriteKey := ResolveFindingSpriteKey(kind, storedSpriteKey, osmID, findingID)
	landmarkName := title
	relicTitle := title
	if kind == "ancient_ruin" || kind == "rare_relic" {
		relicTitle = FormatRelicTitle(spriteKey, landmarkName)
		if storedSpriteKey == nil || *storedSpriteKey == "" {
			if _, err := tx.Exec(ctx, `UPDATE findings SET sprite_key = $2 WHERE id = $1 AND sprite_key IS NULL`, findingID, spriteKey); err != nil {
				return ClaimFindingResponse{}, fmt.Errorf("persist finding sprite_key: %w", err)
			}
		}
	}

	ev, err := insertRegionEvent(ctx, tx, parentH3, "FindingClaimed", map[string]any{
		"finding_id": findingID,
		"h3_index":   targetH3,
		"kind":       kind,
		"claim_mode": claimMode,
		"title":      title,
		"sprite_key": spriteKey,
		"player_id":  playerID,
		"username":   username,
	})
	if err != nil {
		return ClaimFindingResponse{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return ClaimFindingResponse{}, fmt.Errorf("commit claim tx: %w", err)
	}

	s.bus.Publish(ctx, ev)

	profile, err := loadPlayerProfile(ctx, s.pool, playerID)
	if err != nil {
		return ClaimFindingResponse{}, err
	}

	return ClaimFindingResponse{
		FindingID:      findingID,
		Kind:           kind,
		Title:          title,
		SpriteKey:      spriteKey,
		RelicTitle:     relicTitle,
		LandmarkName:   landmarkName,
		Reward:         reward,
		EraScoreGained: eraBonus,
		CoinsGained:    coinsGained,
		Player:         profile,
	}, nil
}
