package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"civ-server/internal/domain"
	"civ-server/internal/eventbus"
	"civ-server/internal/geo"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// AppError represents a structured domain error mapped to an HTTP status and code.
type AppError struct {
	Status  int
	Code    string
	Message string
}

func (e *AppError) Error() string {
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func newAppError(status int, code, msg string) *AppError {
	return &AppError{Status: status, Code: code, Message: msg}
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func loadPlayerProfile(ctx context.Context, q querier, playerID string) (domain.PlayerProfile, error) {
	var p domain.PlayerProfile
	var resRaw, claimedRaw, techsRaw []byte
	err := q.QueryRow(ctx, `
		SELECT p.id::text, p.username, p.faction_id::text, f.name, COALESCE(p.kin, ''), p.resources, p.coins, p.era_score,
		       COALESCE((SELECT jsonb_agg(r.era ORDER BY r.era) FROM player_era_rewards r WHERE r.player_id = p.id), '[]'::jsonb),
		       COALESCE((SELECT jsonb_agg(t.tech_id ORDER BY t.tech_id) FROM player_techs t WHERE t.player_id = p.id), '[]'::jsonb),
		       p.walked_meters, p.streak_days, p.home_structure_id::text, COALESCE(h.level, 0),
		       COALESCE(p.autopilot_enabled, FALSE),
		       p.beacon_buff_expires_at, p.golden_age_expires_at, p.future_tech_rank,
		       CASE WHEN `+freshVerifiedLocationSQLP+` THEN p.last_h3 ELSE NULL END,
		   CASE WHEN `+freshVerifiedLocationSQLP+` THEN p.last_lat ELSE NULL END,
		   CASE WHEN `+freshVerifiedLocationSQLP+` THEN p.last_lon ELSE NULL END
		FROM players p
		JOIN factions f ON f.id = p.faction_id
		LEFT JOIN structures h ON h.id = p.home_structure_id
		WHERE p.id = $1
	`, playerID).Scan(
		&p.ID, &p.Username, &p.FactionID, &p.Faction, &p.Kin, &resRaw, &p.Coins, &p.EraScore, &claimedRaw, &techsRaw,
		&p.WalkedMeters, &p.StreakDays, &p.HomeStructureID, &p.HomeLevel,
		&p.AutopilotEnabled,
		&p.BeaconBuffExpiresAt, &p.GoldenAgeExpiresAt, &p.FutureTechRank,
		&p.LastH3, &p.LastLat, &p.LastLon,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return p, newAppError(http.StatusNotFound, "player_not_found", "player does not exist")
		}
		return p, err
	}
	p.StreakBonusPct = StreakBonusPercent(p.StreakDays)
	if err := json.Unmarshal(resRaw, &p.Resources); err != nil {
		return p, fmt.Errorf("decode player resources: %w", err)
	}
	p.BackpackUsed = PhysicalResourceTotal(p.Resources)
	p.BackpackCap = BackpackCapForHomeLevel(p.HomeLevel)
	if buffs, _, bErr := loadPlayerActiveBuffs(ctx, q, playerID, p.BeaconBuffExpiresAt, time.Now().UTC()); bErr == nil {
		p.BackpackCap += buffs.BackpackCapBonus
	}
	if boosts, bErr := loadPlayerActiveBoosts(ctx, q, playerID, time.Now().UTC()); bErr == nil && len(boosts) > 0 {
		p.ActiveBoosts = boosts
	}
	if pg, pErr := loadPlayerPowerGrid(ctx, q, playerID, p.FactionID, time.Now().UTC()); pErr == nil {
		p.PowerGrid = pg
	}
	p.EraProgress = BuildEraProgress(p.EraScore)
	p.AvatarTier = AvatarTierForEra(p.EraProgress.Era)
	if spec, ok := GetKinSpec(p.Kin); ok {
		p.KinName = spec.Name
		p.KinPerkSummary = spec.PerkSummary
		p.AvatarSpriteKey = AvatarSpriteKey(p.Kin, p.EraProgress.Era)
	}
	if err := json.Unmarshal(claimedRaw, &p.EraProgress.ClaimedRewardEras); err != nil {
		return p, fmt.Errorf("decode claimed era rewards: %w", err)
	}
	if err := json.Unmarshal(techsRaw, &p.UnlockedTechs); err != nil {
		return p, fmt.Errorf("decode unlocked techs: %w", err)
	}
	if active, aErr := loadActiveTechResearch(ctx, q, playerID); aErr == nil {
		p.ActiveResearch = active
	}
	return p, nil
}

func insertRegionEvent(ctx context.Context, q querier, parentH3, eventType string, payload map[string]any) (eventbus.Event, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return eventbus.Event{}, fmt.Errorf("marshal event payload: %w", err)
	}
	var seq int64
	err = q.QueryRow(ctx, `
		INSERT INTO region_events (parent_h3, event_type, payload)
		VALUES ($1, $2, $3)
		RETURNING seq
	`, parentH3, eventType, raw).Scan(&seq)
	if err != nil {
		return eventbus.Event{}, fmt.Errorf("insert region_event: %w", err)
	}
	payload["seq"] = seq
	return eventbus.Event{
		Type:     eventType,
		ParentH3: parentH3,
		Payload:  payload,
	}, nil
}

func scanHexRows(rows pgx.Rows) ([]domain.HexDTO, error) {
	var hexes []domain.HexDTO
	for rows.Next() {
		var h domain.HexDTO
		var yieldsRaw []byte
		if err := rows.Scan(
			&h.H3Index, &h.ParentH3, &h.RegionID, &h.TerrainType, &yieldsRaw,
			&h.ResourceNode, &h.OwnerFactionID, &h.FirstDiscoveredBy, &h.Center.Lat, &h.Center.Lon,
			&h.Visibility, &h.NextHarvestAt, &h.IsFrontier, &h.IsCommercial,
		); err != nil {
			return nil, err
		}
		if len(yieldsRaw) > 0 && string(yieldsRaw) != "null" {
			var yields domain.Resources
			if err := json.Unmarshal(yieldsRaw, &yields); err != nil {
				return nil, err
			}
			h.BaseYields = &yields
		}
		boundary, err := geo.CellBoundary(h.H3Index)
		if err != nil {
			return nil, err
		}
		h.Boundary = boundary
		hexes = append(hexes, h)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if hexes == nil {
		hexes = []domain.HexDTO{}
	}
	return hexes, nil
}

func scanStructureRows(rows pgx.Rows) ([]domain.StructureDTO, error) {
	var list []domain.StructureDTO
	now := time.Now().UTC()
	for rows.Next() {
		var s domain.StructureDTO
		var costRaw, progressRaw, saleResRaw []byte
		if err := rows.Scan(
			&s.ID, &s.H3Index, &s.FactionID, &s.BuilderID, &s.Kind, &s.Status,
			&costRaw, &progressRaw, &s.VisionRadius, &s.BuildRadius, &s.Level,
			&s.StoredFood, &s.LastProducedAt, &s.TaxCoinsPending,
			&s.IsForSale, &s.SalePriceCoins, &saleResRaw, &s.SoleFunded,
			&s.CreatedAt, &s.CompletedAt,
		); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(costRaw, &s.Cost); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(progressRaw, &s.Progress); err != nil {
			return nil, err
		}
		if len(saleResRaw) > 0 && string(saleResRaw) != "null" {
			var sr domain.Resources
			if err := json.Unmarshal(saleResRaw, &sr); err == nil {
				s.SaleResources = &sr
			}
		}
		enrichFarmState(&s, now)
		list = append(list, s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if list == nil {
		list = []domain.StructureDTO{}
	}
	return list, nil
}

func enrichFarmState(s *domain.StructureDTO, now time.Time) {
	if s.Kind != "farm" || s.Status != "active" {
		return
	}
	rate, cap := FarmProductionForLevel(s.Level)
	s.StoredFood = EffectiveFarmFoodForLevel(s.StoredFood, s.LastProducedAt, s.Level, now)
	s.FoodCap = cap
	s.FoodPerHour = rate
}

func scanFindingRows(rows pgx.Rows) ([]domain.FindingDTO, error) {
	var list []domain.FindingDTO
	for rows.Next() {
		var f domain.FindingDTO
		var rewardRaw []byte
		if err := rows.Scan(
			&f.ID, &f.H3Index, &f.Kind, &f.ClaimMode, &f.Title, &f.SpriteKey, &rewardRaw, &f.Lat, &f.Lon,
		); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(rewardRaw, &f.Reward); err != nil {
			return nil, err
		}
		list = append(list, f)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if list == nil {
		list = []domain.FindingDTO{}
	}
	return list, nil
}

// redactShroudedHexes clears every non-active detail before serialization.
// HexDTO.MarshalJSON independently enforces the exact three-field fog shape.
func redactShroudedHexes(hexes []domain.HexDTO) {
	for i := range hexes {
		if hexes[i].Visibility == "active" {
			continue
		}
		hexes[i].ParentH3 = ""
		hexes[i].RegionID = ""
		hexes[i].TerrainType = ""
		hexes[i].Center = domain.LatLng{}
		hexes[i].BaseYields = nil
		hexes[i].ResourceNode = nil
		hexes[i].OwnerFactionID = nil
		hexes[i].FirstDiscoveredBy = nil
		hexes[i].NextHarvestAt = nil
		hexes[i].InTerritory = false
		hexes[i].IsFrontier = false
		hexes[i].IsCommercial = false
		hexes[i].MarketCommercialOK = false
		hexes[i].MarketSpacingBlocked = false
		hexes[i].HarborWaterOK = false
	}
}
