package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"time"

	"civ-server/internal/domain"
	"civ-server/internal/geo"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	TrailDuration          = 60 * time.Minute
	TrailRewardCoins       = 20
	TrailRewardScience     = 12
	TrailRewardEra         = 20
	TrailRewardEachRes     = 10
	StormCooldownDuration  = 72 * time.Hour
	StormTTL               = 24 * time.Hour
	StormRewardCoins       = 20
	StormRewardEra         = 15
	StormStewardBonusFood  = 15
)

type trailCandidate struct {
	H3Index     string
	TerrainType string
	Lat         float64
	Lon         float64
}

// ResolveStormResponse is returned after clearing an active PvE Polder Storm.
type ResolveStormResponse struct {
	StormID          string               `json:"storm_id"`
	Title            string               `json:"title"`
	CoinsGained      int                  `json:"coins_gained"`
	EraScoreGained   int                  `json:"era_score_gained"`
	StewardBonusFood int                  `json:"steward_bonus_food"`
	Player           domain.PlayerProfile `json:"player"`
}

// SelectTrailWaypoints picks 3 distinct non-water beacons forming a spread-out walking loop around startH3.
func SelectTrailWaypoints(startH3 string, candidates []trailCandidate) []domain.TrailWaypointDTO {
	if len(candidates) == 0 {
		return nil
	}
	scoreTerrain := func(t string) int {
		switch t {
		case "park":
			return 3
		case "forest":
			return 2
		case "farmland":
			return 1
		default:
			return 0
		}
	}

	pickPool := func(minK, maxK int) []trailCandidate {
		var out []trailCandidate
		for _, c := range candidates {
			d, err := geo.GridDistance(startH3, c.H3Index)
			if err != nil || d < minK || d > maxK {
				continue
			}
			out = append(out, c)
		}
		sort.Slice(out, func(i, j int) bool {
			si, sj := scoreTerrain(out[i].TerrainType), scoreTerrain(out[j].TerrainType)
			if si != sj {
				return si > sj
			}
			return out[i].H3Index < out[j].H3Index
		})
		return out
	}

	pool := pickPool(4, 8)
	if len(pool) < 3 {
		pool = pickPool(2, 10)
	}
	if len(pool) < 3 {
		pool = candidates
	}

	chosen := make([]trailCandidate, 0, 3)
	for len(chosen) < 3 {
		var best *trailCandidate
		bestScore := -1.0
		for i := range pool {
			cand := pool[i]
			dup := false
			minDist := 1e9
			for _, prev := range chosen {
				if prev.H3Index == cand.H3Index {
					dup = true
					break
				}
				d := geo.HaversineMeters(prev.Lat, prev.Lon, cand.Lat, cand.Lon)
				if d < minDist {
					minDist = d
				}
			}
			if dup {
				continue
			}
			sc := float64(scoreTerrain(cand.TerrainType)) * 120.0
			if len(chosen) == 0 {
				sc += 1.0
			} else {
				sc += minDist
			}
			if sc > bestScore {
				bestScore = sc
				c := cand
				best = &c
			}
		}
		if best == nil {
			break
		}
		chosen = append(chosen, *best)
	}

	labels := []string{"Northlight Beacon", "Polder Cairn", "Wayfarer's Post"}
	out := make([]domain.TrailWaypointDTO, len(chosen))
	for i, c := range chosen {
		out[i] = domain.TrailWaypointDTO{
			Step:    i + 1,
			H3Index: c.H3Index,
			Label:   labels[i%len(labels)],
			Lat:     c.Lat,
			Lon:     c.Lon,
		}
	}
	return out
}

func loadActiveTrail(ctx context.Context, q querier, playerID string, now time.Time) (*domain.ExpeditionTrailDTO, error) {
	var t domain.ExpeditionTrailDTO
	var rawWP []byte
	err := q.QueryRow(ctx, `
		SELECT id::text, status, waypoints, current_step, started_at, expires_at, completed_at,
		       reward_coins, reward_science, reward_era
		FROM expedition_trails
		WHERE player_id = $1 AND status = 'active' AND expires_at > $2
		ORDER BY started_at DESC
		LIMIT 1
	`, playerID, now).Scan(
		&t.ID, &t.Status, &rawWP, &t.CurrentStep, &t.StartedAt, &t.ExpiresAt, &t.CompletedAt,
		&t.RewardCoins, &t.RewardScience, &t.RewardEra,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(rawWP, &t.Waypoints); err != nil {
		return nil, err
	}
	return &t, nil
}

// StartExpeditionTrail starts a 3-beacon sequential walking loop around the player's verified position.
func (s *WorldService) StartExpeditionTrail(ctx context.Context, playerID string) (domain.ExpeditionTrailDTO, error) {
	now := time.Now().UTC()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return domain.ExpeditionTrailDTO{}, err
	}
	defer tx.Rollback(ctx)

	var lastH3 *string
	if err := tx.QueryRow(ctx, `
		SELECT CASE WHEN `+freshVerifiedLocationSQL+` THEN last_h3 ELSE NULL END
		FROM players WHERE id = $1 FOR UPDATE
	`, playerID).Scan(&lastH3); err != nil {
		return domain.ExpeditionTrailDTO{}, err
	}
	if lastH3 == nil || *lastH3 == "" {
		return domain.ExpeditionTrailDTO{}, newAppError(http.StatusBadRequest, "location_required", "send a verified location before starting a trail")
	}

	_, _ = tx.Exec(ctx, `
		UPDATE expedition_trails SET status = 'expired'
		WHERE player_id = $1 AND status = 'active' AND expires_at <= $2
	`, playerID, now)

	if existing, err := loadActiveTrail(ctx, tx, playerID, now); err != nil {
		return domain.ExpeditionTrailDTO{}, err
	} else if existing != nil {
		return domain.ExpeditionTrailDTO{}, newAppError(http.StatusConflict, "trail_already_active", "you already have an active expedition trail")
	}

	disk, err := geo.GridDisk(*lastH3, 10)
	if err != nil {
		return domain.ExpeditionTrailDTO{}, err
	}
	rows, err := tx.Query(ctx, `
		SELECT h3_index, terrain_type
		FROM hexes
		WHERE h3_index = ANY($1)
		  AND terrain_type <> 'water'
	`, disk)
	if err != nil {
		return domain.ExpeditionTrailDTO{}, err
	}
	var cands []trailCandidate
	for rows.Next() {
		var c trailCandidate
		if err := rows.Scan(&c.H3Index, &c.TerrainType); err != nil {
			rows.Close()
			return domain.ExpeditionTrailDTO{}, err
		}
		if ctr, cErr := geo.CellCenter(c.H3Index); cErr == nil {
			c.Lat = ctr.Lat
			c.Lon = ctr.Lon
			cands = append(cands, c)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return domain.ExpeditionTrailDTO{}, err
	}

	waypoints := SelectTrailWaypoints(*lastH3, cands)
	if len(waypoints) < 3 {
		return domain.ExpeditionTrailDTO{}, newAppError(http.StatusConflict, "insufficient_hexes", "not enough nearby land hexes to generate a trail")
	}
	rawWP, err := json.Marshal(waypoints)
	if err != nil {
		return domain.ExpeditionTrailDTO{}, err
	}

	expiresAt := now.Add(TrailDuration)
	var trail domain.ExpeditionTrailDTO
	if err := tx.QueryRow(ctx, `
		INSERT INTO expedition_trails (player_id, status, waypoints, current_step, started_at, expires_at, reward_coins, reward_science, reward_era)
		VALUES ($1, 'active', $2, 0, $3, $4, $5, $6, $7)
		RETURNING id::text, status, current_step, started_at, expires_at, reward_coins, reward_science, reward_era
	`, playerID, rawWP, now, expiresAt, TrailRewardCoins, TrailRewardScience, TrailRewardEra).Scan(
		&trail.ID, &trail.Status, &trail.CurrentStep, &trail.StartedAt, &trail.ExpiresAt,
		&trail.RewardCoins, &trail.RewardScience, &trail.RewardEra,
	); err != nil {
		return domain.ExpeditionTrailDTO{}, err
	}
	trail.Waypoints = waypoints

	if err := tx.Commit(ctx); err != nil {
		return domain.ExpeditionTrailDTO{}, err
	}
	return trail, nil
}

// CancelExpeditionTrail cancels the player's currently active trail, if any.
func (s *WorldService) CancelExpeditionTrail(ctx context.Context, playerID string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE expedition_trails SET status = 'cancelled'
		WHERE player_id = $1 AND status = 'active'
	`, playerID)
	return err
}

func advanceExpeditionTrailTx(ctx context.Context, tx pgx.Tx, playerID, username, currentH3 string, now time.Time) (bool, error) {
	trail, err := loadActiveTrail(ctx, tx, playerID, now)
	if err != nil || trail == nil || trail.CurrentStep >= len(trail.Waypoints) {
		return false, err
	}
	wp := trail.Waypoints[trail.CurrentStep]
	dist, dErr := geo.GridDistance(currentH3, wp.H3Index)
	if dErr != nil || dist > 1 {
		return false, nil
	}
	visit := now
	trail.Waypoints[trail.CurrentStep].VisitedAt = &visit
	nextStep := trail.CurrentStep + 1
	rawWP, _ := json.Marshal(trail.Waypoints)

	if nextStep < len(trail.Waypoints) {
		if _, err := tx.Exec(ctx, `
			UPDATE expedition_trails SET waypoints = $1, current_step = $2 WHERE id = $3
		`, rawWP, nextStep, trail.ID); err != nil {
			return false, err
		}
		return false, nil
	}

	// Completed all 3 beacons — award Trail Chest!
	if _, err := tx.Exec(ctx, `
		UPDATE expedition_trails
		SET waypoints = $1, current_step = $2, status = 'completed', completed_at = $3
		WHERE id = $4
	`, rawWP, nextStep, now, trail.ID); err != nil {
		return false, err
	}

	var curRaw []byte
	if err := tx.QueryRow(ctx, `SELECT resources FROM players WHERE id = $1`, playerID).Scan(&curRaw); err != nil {
		return false, err
	}
	var curRes domain.Resources
	_ = json.Unmarshal(curRaw, &curRes)
	chest := domain.Resources{
		Food:    TrailRewardEachRes,
		Wood:    TrailRewardEachRes,
		Stone:   TrailRewardEachRes,
		Science: trail.RewardScience,
	}
	newResRaw, _ := json.Marshal(curRes.Add(chest))
	trailCoins := trail.RewardCoins
	trailEra := trail.RewardEra
	if tb, tbErr := loadPlayerTechBonuses(ctx, tx, playerID, now); tbErr == nil {
		trailCoins += tb.TrailCoinBonus
		if tb.GoldenAgeActive {
			trailCoins = applyPctBonus(trailCoins, 30)
			trailEra = applyPctBonus(trailEra, 30)
		}
	}
	if playerKin, kErr := loadPlayerKin(ctx, tx, playerID); kErr == nil {
		trailCoins = ApplyKinTrailOrWanderingCoins(trailCoins, playerKin)
		if playerKin == "orc" {
			trailEra, _ = ApplyKinVanguardRewards(trailEra, 0, playerKin)
		}
	}
	if _, err := tx.Exec(ctx, `
		UPDATE players SET resources = $1, coins = coins + $2, era_score = era_score + $3 WHERE id = $4
	`, newResRaw, trailCoins, trailEra, playerID); err != nil {
		return false, err
	}
	if _, err := grantEraRewards(ctx, tx, playerID); err != nil {
		return false, err
	}
	ref := trail.ID
	if err := recordCoinLedger(ctx, tx, playerID, trailCoins, "expedition_trail", &ref); err != nil {
		return false, err
	}
	_, _ = insertRegionEvent(ctx, tx, "", "TrailCompleted", map[string]any{
		"player_id":  playerID,
		"username":   username,
		"era_gained": trailEra,
	})
	return true, nil
}

// EnsurePolderStorms expires old storms and triggers at most one storm per 72h per faction on an active Watchtower or Farm.
func EnsurePolderStorms(ctx context.Context, pool *pgxpool.Pool, now time.Time) error {
	if pool == nil {
		return nil
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `
		UPDATE polder_storms SET status = 'expired'
		WHERE status = 'active' AND expires_at <= $1
	`, now); err != nil {
		return err
	}

	rows, err := tx.Query(ctx, `SELECT id::text FROM factions`)
	if err != nil {
		return err
	}
	var factionIDs []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		factionIDs = append(factionIDs, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	cutoff := now.Add(-StormCooldownDuration)
	for _, fid := range factionIDs {
		var recent bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS(
				SELECT 1 FROM polder_storms
				WHERE faction_id = $1 AND (status = 'active' OR started_at >= $2)
			)
		`, fid, cutoff).Scan(&recent); err != nil {
			return err
		}
		if recent {
			continue
		}
		var sid, h3Idx, kind string
		err := tx.QueryRow(ctx, `
			SELECT id::text, h3_index, kind
			FROM structures
			WHERE faction_id = $1 AND status = 'active' AND kind IN ('watchtower', 'farm')
			ORDER BY random()
			LIMIT 1
		`, fid).Scan(&sid, &h3Idx, &kind)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		title := "Polder Storm at Watchtower"
		if kind == "farm" {
			title = "Polder Storm at Farm"
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO polder_storms (faction_id, structure_id, h3_index, title, status, reward_coins, reward_era, steward_bonus_food, started_at, expires_at)
			VALUES ($1, $2, $3, $4, 'active', $5, $6, $7, $8, $9)
		`, fid, sid, h3Idx, title, StormRewardCoins, StormRewardEra, StormStewardBonusFood, now, now.Add(StormTTL)); err != nil {
			return err
		}
		parentH3, _ := geo.ParentCell(h3Idx)
		_, _ = insertRegionEvent(ctx, tx, parentH3, "PolderStormStarted", map[string]any{
			"faction_id": fid,
			"h3_index":   h3Idx,
			"title":      title,
		})
	}
	return tx.Commit(ctx)
}

func queryVisiblePolderStorms(ctx context.Context, q querier, factionID string, visible map[string]struct{}) ([]domain.PolderStormDTO, error) {
	if len(visible) == 0 {
		return []domain.PolderStormDTO{}, nil
	}
	cells := make([]string, 0, len(visible))
	for c := range visible {
		cells = append(cells, c)
	}
	rows, err := q.Query(ctx, `
		SELECT id::text, structure_id::text, h3_index, title, status,
		       reward_coins, reward_era, steward_bonus_food, started_at, expires_at
		FROM polder_storms
		WHERE faction_id = $1 AND status = 'active' AND expires_at > now() AND h3_index = ANY($2)
		ORDER BY expires_at ASC
	`, factionID, cells)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.PolderStormDTO, 0)
	for rows.Next() {
		var d domain.PolderStormDTO
		if err := rows.Scan(&d.ID, &d.StructureID, &d.H3Index, &d.Title, &d.Status, &d.RewardCoins, &d.RewardEra, &d.StewardBonusFood, &d.StartedAt, &d.ExpiresAt); err != nil {
			return nil, err
		}
		if c, cErr := geo.CellCenter(d.H3Index); cErr == nil {
			d.Lat = c.Lat
			d.Lon = c.Lon
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// ResolvePolderStorm clears an active storm within k <= 1 on an active-visible cell and grants hero rewards + Stewardship equity.
func (s *WorldService) ResolvePolderStorm(ctx context.Context, playerID, stormID string) (ResolveStormResponse, error) {
	if _, err := uuid.Parse(stormID); err != nil {
		return ResolveStormResponse{}, newAppError(http.StatusBadRequest, "invalid_storm_id", "storm id must be a UUID")
	}
	now := time.Now().UTC()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ResolveStormResponse{}, err
	}
	defer tx.Rollback(ctx)

	var username, factionID string
	var playerH3 *string
	if err := tx.QueryRow(ctx, `
		SELECT username, faction_id::text, CASE WHEN `+freshVerifiedLocationSQL+` THEN last_h3 ELSE NULL END
		FROM players WHERE id = $1 FOR UPDATE
	`, playerID).Scan(&username, &factionID, &playerH3); err != nil {
		return ResolveStormResponse{}, err
	}
	if playerH3 == nil || *playerH3 == "" {
		return ResolveStormResponse{}, newAppError(http.StatusBadRequest, "location_required", "send a verified location first")
	}

	var stFactionID, structID, stormH3, title, status string
	var rCoins, rEra, rSteward int
	var expiresAt time.Time
	if err := tx.QueryRow(ctx, `
		SELECT faction_id::text, structure_id::text, h3_index, title, status,
		       reward_coins, reward_era, steward_bonus_food, expires_at
		FROM polder_storms WHERE id = $1 FOR UPDATE
	`, stormID).Scan(&stFactionID, &structID, &stormH3, &title, &status, &rCoins, &rEra, &rSteward, &expiresAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ResolveStormResponse{}, newAppError(http.StatusNotFound, "storm_not_found", "storm not found")
		}
		return ResolveStormResponse{}, err
	}
	if stFactionID != factionID {
		return ResolveStormResponse{}, newAppError(http.StatusForbidden, "wrong_faction", "storm belongs to another faction")
	}
	if status != "active" || !expiresAt.After(now) {
		return ResolveStormResponse{}, newAppError(http.StatusConflict, "storm_inactive", "this storm has already ended")
	}
	visible, err := loadStructureActionVisibility(ctx, tx, playerID)
	if err != nil {
		return ResolveStormResponse{}, err
	}
	if _, ok := visible[stormH3]; !ok {
		return ResolveStormResponse{}, newAppError(http.StatusNotFound, "storm_not_found", "storm not found")
	}
	dist, err := geo.GridDistance(*playerH3, stormH3)
	if err != nil || dist > s.cfg.InteractionRadius {
		return ResolveStormResponse{}, newAppError(http.StatusForbidden, "too_far", "move closer (k <= 1) to repair the structure")
	}

	if playerKin, kErr := loadPlayerKin(ctx, tx, playerID); kErr == nil && playerKin == "orc" {
		rEra, rCoins = ApplyKinVanguardRewards(rEra, rCoins, playerKin)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE polder_storms SET status = 'resolved', resolved_by = $1, resolved_at = $2 WHERE id = $3
	`, playerID, now, stormID); err != nil {
		return ResolveStormResponse{}, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE players SET coins = coins + $1, era_score = era_score + $2 WHERE id = $3
	`, rCoins, rEra, playerID); err != nil {
		return ResolveStormResponse{}, err
	}
	if _, err := grantEraRewards(ctx, tx, playerID); err != nil {
		return ResolveStormResponse{}, err
	}
	ref := stormID
	if err := recordCoinLedger(ctx, tx, playerID, rCoins, "polder_storm", &ref); err != nil {
		return ResolveStormResponse{}, err
	}
	if err := upsertStructureShare(ctx, tx, structID, playerID, domain.Resources{}, rSteward); err != nil {
		return ResolveStormResponse{}, err
	}
	if err := incrementDailyContractTx(ctx, tx, playerID, "contribute_structure", 1, now); err != nil {
		return ResolveStormResponse{}, err
	}
	parentH3, _ := geo.ParentCell(stormH3)
	ev, err := insertRegionEvent(ctx, tx, parentH3, "PolderStormResolved", map[string]any{
		"faction_id": factionID,
		"h3_index":   stormH3,
		"title":      title,
		"player_id":  playerID,
		"username":   username,
	})
	if err != nil {
		return ResolveStormResponse{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ResolveStormResponse{}, err
	}
	if s.bus != nil {
		s.bus.Publish(ctx, ev)
	}
	profile, err := loadPlayerProfile(ctx, s.pool, playerID)
	if err != nil {
		return ResolveStormResponse{}, err
	}
	return ResolveStormResponse{
		StormID:          stormID,
		Title:            title,
		CoinsGained:      rCoins,
		EraScoreGained:   rEra,
		StewardBonusFood: rSteward,
		Player:           profile,
	}, nil
}
