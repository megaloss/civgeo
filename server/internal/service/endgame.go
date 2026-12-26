package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"time"

	"civ-server/internal/domain"
	"github.com/jackc/pgx/v5"
)

const (
	HarvestFestivalCostFood = 150
	HarvestFestivalDuration = 24 * time.Hour
	HarvestFestivalEra      = 30

	RelicSynthCostScience = 150
	RelicSynthCostCoins   = 30
	RelicSynthCooldown    = 7 * 24 * time.Hour
	RelicSynthEra         = 15

	WonderCompletionEra   = 100
	WonderCompletionCoins = 50
)

// HasActiveFestivalBuff reports whether the faction's 24h Harvest Festival is active.
func HasActiveFestivalBuff(ctx context.Context, q querier, factionID string, now time.Time) bool {
	var exp *time.Time
	if err := q.QueryRow(ctx, `SELECT festival_buff_expires_at FROM factions WHERE id = $1`, factionID).Scan(&exp); err != nil {
		return false
	}
	return exp != nil && exp.After(now)
}

// StartHarvestFestival burns 150 Food from the faction Granary to launch a 24h +25% Era & Coin festival.
func (s *WorldService) StartHarvestFestival(ctx context.Context, playerID string) (domain.HarvestFestivalResponse, error) {
	now := time.Now().UTC()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return domain.HarvestFestivalResponse{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var factionID, username string
	if err := tx.QueryRow(ctx, `SELECT faction_id::text, username FROM players WHERE id = $1 FOR UPDATE`, playerID).Scan(&factionID, &username); err != nil {
		return domain.HarvestFestivalResponse{}, err
	}
	var hasTech bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM player_techs WHERE player_id = $1 AND tech_id = 'harvest_festivals')`, playerID).Scan(&hasTech); err != nil {
		return domain.HarvestFestivalResponse{}, err
	}
	if !hasTech {
		return domain.HarvestFestivalResponse{}, newAppError(http.StatusForbidden, "tech_required", "research Harvest Festivals in the Tech Tree first")
	}

	var hasHost bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM structures WHERE faction_id = $1 AND status = 'active' AND kind IN ('outpost', 'monument'))
	`, factionID).Scan(&hasHost); err != nil {
		return domain.HarvestFestivalResponse{}, err
	}
	if !hasHost {
		return domain.HarvestFestivalResponse{}, newAppError(http.StatusBadRequest, "festival_host_required", "build an active Outpost or Monument to host a Harvest Festival")
	}

	var granaryFood float64
	var festExp *time.Time
	if err := tx.QueryRow(ctx, `SELECT granary_food, festival_buff_expires_at FROM factions WHERE id = $1 FOR UPDATE`, factionID).Scan(&granaryFood, &festExp); err != nil {
		return domain.HarvestFestivalResponse{}, err
	}
	if granaryFood < HarvestFestivalCostFood {
		return domain.HarvestFestivalResponse{}, newAppError(http.StatusBadRequest, "insufficient_granary_food", fmt.Sprintf("Granary needs at least %d Food (has %.0f)", HarvestFestivalCostFood, granaryFood))
	}

	base := now
	if festExp != nil && festExp.After(now) {
		base = *festExp
	}
	newExp := base.Add(HarvestFestivalDuration)
	newGranary := math.Max(0, granaryFood-HarvestFestivalCostFood)
	if _, err := tx.Exec(ctx, `
		UPDATE factions SET granary_food = $1, festival_buff_expires_at = $2 WHERE id = $3
	`, newGranary, newExp, factionID); err != nil {
		return domain.HarvestFestivalResponse{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE players SET era_score = era_score + $1 WHERE id = $2`, HarvestFestivalEra, playerID); err != nil {
		return domain.HarvestFestivalResponse{}, err
	}
	if _, err := grantEraRewards(ctx, tx, playerID); err != nil {
		return domain.HarvestFestivalResponse{}, err
	}

	ev, err := insertRegionEvent(ctx, tx, "", "HarvestFestivalStarted", map[string]any{
		"player_id": playerID,
		"username":  username,
	})
	if err != nil {
		return domain.HarvestFestivalResponse{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.HarvestFestivalResponse{}, err
	}
	if s.bus != nil {
		s.bus.Publish(ctx, ev)
	}
	profile, err := loadPlayerProfile(ctx, s.pool, playerID)
	if err != nil {
		return domain.HarvestFestivalResponse{}, err
	}
	return domain.HarvestFestivalResponse{
		FestivalExpiresAt: newExp,
		GranaryFood:       newGranary,
		EraScoreGained:    HarvestFestivalEra,
		Player:            profile,
	}, nil
}

// SynthesizeRelic spends 150 Science + 30 Coins (7d cooldown) to forge one ancient_ruin Relic claim.
func (s *WorldService) SynthesizeRelic(ctx context.Context, playerID string) (domain.SynthesizeRelicResponse, error) {
	now := time.Now().UTC()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return domain.SynthesizeRelicResponse{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var username string
	var resRaw []byte
	var coins int
	var lastSynth *time.Time
	if err := tx.QueryRow(ctx, `
		SELECT username, resources, coins, last_relic_synth_at
		FROM players WHERE id = $1 FOR UPDATE
	`, playerID).Scan(&username, &resRaw, &coins, &lastSynth); err != nil {
		return domain.SynthesizeRelicResponse{}, err
	}
	var hasTech bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM player_techs WHERE player_id = $1 AND tech_id = 'antiquities')`, playerID).Scan(&hasTech); err != nil {
		return domain.SynthesizeRelicResponse{}, err
	}
	if !hasTech {
		return domain.SynthesizeRelicResponse{}, newAppError(http.StatusForbidden, "tech_required", "research Antiquities in the Tech Tree to synthesize Relics")
	}
	if lastSynth != nil && now.Before(lastSynth.Add(RelicSynthCooldown)) {
		hrsLeft := int(math.Ceil(lastSynth.Add(RelicSynthCooldown).Sub(now).Hours()))
		return domain.SynthesizeRelicResponse{}, newAppError(http.StatusTooManyRequests, "synth_cooldown", fmt.Sprintf("Relic synthesis ready in %d hours", hrsLeft))
	}

	var res domain.Resources
	if err := json.Unmarshal(resRaw, &res); err != nil {
		return domain.SynthesizeRelicResponse{}, err
	}
	if res.Science < RelicSynthCostScience || coins < RelicSynthCostCoins {
		return domain.SynthesizeRelicResponse{}, newAppError(http.StatusBadRequest, "insufficient_resources", fmt.Sprintf("need %d Science and %d Coins", RelicSynthCostScience, RelicSynthCostCoins))
	}

	// Pick an unowned ancient_ruin finding first; fall back to any ancient_ruin if player owns all.
	var findingID, landmark, spriteKey string
	err = tx.QueryRow(ctx, `
		SELECT f.id::text, f.title, COALESCE(f.sprite_key, 'relic_ancient_ruin_pedestal')
		FROM findings f
		WHERE f.kind = 'ancient_ruin'
		  AND NOT EXISTS (SELECT 1 FROM finding_claims fc WHERE fc.player_id = $1 AND fc.finding_id = f.id)
		ORDER BY random()
		LIMIT 1
	`, playerID).Scan(&findingID, &landmark, &spriteKey)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.SynthesizeRelicResponse{}, newAppError(http.StatusConflict, "no_unowned_relics", "you have already discovered every ancient ruin Relic")
	}
	if err != nil {
		return domain.SynthesizeRelicResponse{}, err
	}

	var claimID string
	if err := tx.QueryRow(ctx, `
		INSERT INTO finding_claims (finding_id, player_id, claimed_at)
		VALUES ($1, $2, $3)
		RETURNING id::text
	`, findingID, playerID, now).Scan(&claimID); err != nil {
		return domain.SynthesizeRelicResponse{}, err
	}

	res.Science -= RelicSynthCostScience
	newResRaw, err := json.Marshal(res)
	if err != nil {
		return domain.SynthesizeRelicResponse{}, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE players
		SET resources = $1, coins = coins - $2, era_score = era_score + $3, last_relic_synth_at = $4
		WHERE id = $5
	`, newResRaw, RelicSynthCostCoins, RelicSynthEra, now, playerID); err != nil {
		return domain.SynthesizeRelicResponse{}, err
	}
	ref := claimID
	if err := recordCoinLedger(ctx, tx, playerID, -RelicSynthCostCoins, "relic_synthesis", &ref); err != nil {
		return domain.SynthesizeRelicResponse{}, err
	}
	if _, err := grantEraRewards(ctx, tx, playerID); err != nil {
		return domain.SynthesizeRelicResponse{}, err
	}

	relicTitle := FormatRelicTitle(spriteKey, landmark)
	ev, err := insertRegionEvent(ctx, tx, "", "RelicSynthesized", map[string]any{
		"player_id":  playerID,
		"username":   username,
		"title":      relicTitle,
		"sprite_key": spriteKey,
	})
	if err != nil {
		return domain.SynthesizeRelicResponse{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.SynthesizeRelicResponse{}, err
	}
	if s.bus != nil {
		s.bus.Publish(ctx, ev)
	}
	profile, err := loadPlayerProfile(ctx, s.pool, playerID)
	if err != nil {
		return domain.SynthesizeRelicResponse{}, err
	}
	return domain.SynthesizeRelicResponse{
		FindingClaimID: claimID,
		SpriteKey:      spriteKey,
		RelicTitle:     relicTitle,
		LandmarkName:   landmark,
		EraScoreGained: RelicSynthEra,
		Player:         profile,
	}, nil
}

func ensureFactionWonders(ctx context.Context, q querier, factionID string) error {
	_, err := q.Exec(ctx, `
		INSERT INTO faction_wonders (
			faction_id, slug, title, description, sprite_key, perk_summary,
			wood_target, stone_target, food_target, science_target, coins_target
		)
		VALUES
			($1, 'great_windmill', 'The Great Windmill', 'A colossal golden-thatched windmill crowning the polders.', 'wonder_great_windmill', '+20% Farm & Workshop output faction-wide', 500, 350, 400, 200, 100),
			($1, 'grand_observatory', 'The Grand Observatory', 'Ivory dome & brass telescope charting every distant horizon.', 'wonder_grand_observatory', '+15% Science & expanded horizon aura', 450, 500, 250, 600, 180),
			($1, 'horizon_spire', 'The Horizon Spire', 'Radiant citadel spire crowning the Civilization Hall of Fame.', 'wonder_horizon_spire', 'Civilization Victory + Hall of Fame glory', 900, 900, 600, 1000, 350)
		ON CONFLICT (faction_id, slug) DO NOTHING
	`, factionID)
	return err
}

// ListFactionWonders returns all 3 co-op Faction Wonders and the caller's contribution totals.
func (s *WorldService) ListFactionWonders(ctx context.Context, playerID string) ([]domain.FactionWonderDTO, error) {
	var factionID string
	if err := s.pool.QueryRow(ctx, `SELECT faction_id::text FROM players WHERE id = $1`, playerID).Scan(&factionID); err != nil {
		return nil, err
	}
	if err := ensureFactionWonders(ctx, s.pool, factionID); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT w.id::text, w.slug, w.title, w.description, w.sprite_key, w.perk_summary,
		       w.wood_target, w.wood_progress, w.stone_target, w.stone_progress,
		       w.food_target, w.food_progress, w.science_target, w.science_progress,
		       w.coins_target, w.coins_progress, w.completed_at,
		       COALESCE(c.total_units, 0)
		FROM faction_wonders w
		LEFT JOIN faction_wonder_contributions c ON c.wonder_id = w.id AND c.player_id = $2
		WHERE w.faction_id = $1
		ORDER BY w.created_at ASC, w.slug ASC
	`, factionID, playerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []domain.FactionWonderDTO{}
	for rows.Next() {
		var w domain.FactionWonderDTO
		if err := rows.Scan(
			&w.ID, &w.Slug, &w.Title, &w.Description, &w.SpriteKey, &w.PerkSummary,
			&w.WoodTarget, &w.WoodProgress, &w.StoneTarget, &w.StoneProgress,
			&w.FoodTarget, &w.FoodProgress, &w.ScienceTarget, &w.ScienceProgress,
			&w.CoinsTarget, &w.CoinsProgress, &w.CompletedAt, &w.MyContribution,
		); err != nil {
			return nil, err
		}
		list = append(list, w)
	}
	return list, rows.Err()
}

// ContributeFactionWonderRequest offers resources and/or Coins toward a co-op Wonder.
type ContributeFactionWonderRequest struct {
	Wood    int `json:"wood"`
	Stone   int `json:"stone"`
	Food    int `json:"food"`
	Science int `json:"science"`
	Coins   int `json:"coins"`
}

// ContributeFactionWonderResponse returns updated Wonder state and player profile.
type ContributeFactionWonderResponse struct {
	Wonder         domain.FactionWonderDTO `json:"wonder"`
	Completed      bool                    `json:"completed"`
	EraScoreGained int                     `json:"era_score_gained"`
	Player         domain.PlayerProfile    `json:"player"`
}

// ContributeFactionWonder clamps and applies resources/Coins toward a co-op Faction Wonder.
func (s *WorldService) ContributeFactionWonder(ctx context.Context, playerID, slug string, req ContributeFactionWonderRequest) (ContributeFactionWonderResponse, error) {
	if req.Wood < 0 || req.Stone < 0 || req.Food < 0 || req.Science < 0 || req.Coins < 0 {
		return ContributeFactionWonderResponse{}, newAppError(http.StatusBadRequest, "invalid_amount", "contribution amounts cannot be negative")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ContributeFactionWonderResponse{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var factionID, username string
	var resRaw []byte
	var coins int
	if err := tx.QueryRow(ctx, `
		SELECT faction_id::text, username, resources, coins FROM players WHERE id = $1 FOR UPDATE
	`, playerID).Scan(&factionID, &username, &resRaw, &coins); err != nil {
		return ContributeFactionWonderResponse{}, err
	}
	if err := ensureFactionWonders(ctx, tx, factionID); err != nil {
		return ContributeFactionWonderResponse{}, err
	}

	var w domain.FactionWonderDTO
	err = tx.QueryRow(ctx, `
		SELECT id::text, slug, title, description, sprite_key, perk_summary,
		       wood_target, wood_progress, stone_target, stone_progress,
		       food_target, food_progress, science_target, science_progress,
		       coins_target, coins_progress, completed_at
		FROM faction_wonders
		WHERE faction_id = $1 AND slug = $2
		FOR UPDATE
	`, factionID, slug).Scan(
		&w.ID, &w.Slug, &w.Title, &w.Description, &w.SpriteKey, &w.PerkSummary,
		&w.WoodTarget, &w.WoodProgress, &w.StoneTarget, &w.StoneProgress,
		&w.FoodTarget, &w.FoodProgress, &w.ScienceTarget, &w.ScienceProgress,
		&w.CoinsTarget, &w.CoinsProgress, &w.CompletedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return ContributeFactionWonderResponse{}, newAppError(http.StatusNotFound, "wonder_not_found", "unknown faction wonder")
	}
	if err != nil {
		return ContributeFactionWonderResponse{}, err
	}
	if w.CompletedAt != nil {
		return ContributeFactionWonderResponse{}, newAppError(http.StatusConflict, "wonder_completed", "this Wonder is already completed")
	}

	var res domain.Resources
	if err := json.Unmarshal(resRaw, &res); err != nil {
		return ContributeFactionWonderResponse{}, err
	}

	clamp := func(offer, have, rem int) int {
		if offer <= 0 || have <= 0 || rem <= 0 {
			return 0
		}
		v := offer
		if v > have {
			v = have
		}
		if v > rem {
			v = rem
		}
		return v
	}
	cw := clamp(req.Wood, res.Wood, w.WoodTarget-w.WoodProgress)
	cs := clamp(req.Stone, res.Stone, w.StoneTarget-w.StoneProgress)
	cf := clamp(req.Food, res.Food, w.FoodTarget-w.FoodProgress)
	csci := clamp(req.Science, res.Science, w.ScienceTarget-w.ScienceProgress)
	cc := clamp(req.Coins, coins, w.CoinsTarget-w.CoinsProgress)
	total := cw + cs + cf + csci + cc
	if total <= 0 {
		return ContributeFactionWonderResponse{}, newAppError(http.StatusBadRequest, "nothing_to_contribute", "no usable resources or Coins remain to contribute")
	}

	res.Wood -= cw
	res.Stone -= cs
	res.Food -= cf
	res.Science -= csci
	coins -= cc
	eraGain := max(1, total/10)

	newResRaw, err := json.Marshal(res)
	if err != nil {
		return ContributeFactionWonderResponse{}, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE players SET resources = $1, coins = $2, era_score = era_score + $3 WHERE id = $4
	`, newResRaw, coins, eraGain, playerID); err != nil {
		return ContributeFactionWonderResponse{}, err
	}
	if cc > 0 {
		ref := w.Slug
		if err := recordCoinLedger(ctx, tx, playerID, -cc, "wonder_contribute", &ref); err != nil {
			return ContributeFactionWonderResponse{}, err
		}
	}

	w.WoodProgress += cw
	w.StoneProgress += cs
	w.FoodProgress += cf
	w.ScienceProgress += csci
	w.CoinsProgress += cc

	completedNow := w.WoodProgress >= w.WoodTarget &&
		w.StoneProgress >= w.StoneTarget &&
		w.FoodProgress >= w.FoodTarget &&
		w.ScienceProgress >= w.ScienceTarget &&
		w.CoinsProgress >= w.CoinsTarget

	now := time.Now().UTC()
	if completedNow {
		w.CompletedAt = &now
	}
	if _, err := tx.Exec(ctx, `
		UPDATE faction_wonders
		SET wood_progress = $1, stone_progress = $2, food_progress = $3,
		    science_progress = $4, coins_progress = $5, completed_at = $6
		WHERE id = $7
	`, w.WoodProgress, w.StoneProgress, w.FoodProgress, w.ScienceProgress, w.CoinsProgress, w.CompletedAt, w.ID); err != nil {
		return ContributeFactionWonderResponse{}, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO faction_wonder_contributions (wonder_id, player_id, total_units)
		VALUES ($1, $2, $3)
		ON CONFLICT (wonder_id, player_id) DO UPDATE SET total_units = faction_wonder_contributions.total_units + EXCLUDED.total_units
	`, w.ID, playerID, total); err != nil {
		return ContributeFactionWonderResponse{}, err
	}

	if completedNow {
		cRows, err := tx.Query(ctx, `SELECT player_id::text FROM faction_wonder_contributions WHERE wonder_id = $1`, w.ID)
		if err != nil {
			return ContributeFactionWonderResponse{}, err
		}
		var contributors []string
		for cRows.Next() {
			var pid string
			if err := cRows.Scan(&pid); err != nil {
				cRows.Close()
				return ContributeFactionWonderResponse{}, err
			}
			contributors = append(contributors, pid)
		}
		cRows.Close()
		for _, pid := range contributors {
			if _, err := tx.Exec(ctx, `UPDATE players SET coins = coins + $1, era_score = era_score + $2 WHERE id = $3`, WonderCompletionCoins, WonderCompletionEra, pid); err != nil {
				return ContributeFactionWonderResponse{}, err
			}
			ref := w.Slug
			if err := recordCoinLedger(ctx, tx, pid, WonderCompletionCoins, "wonder_completed", &ref); err != nil {
				return ContributeFactionWonderResponse{}, err
			}
			if _, err := grantEraRewards(ctx, tx, pid); err != nil {
				return ContributeFactionWonderResponse{}, err
			}
		}
		eraGain += WonderCompletionEra
		ev, _ := insertRegionEvent(ctx, tx, "", "WonderCompleted", map[string]any{
			"player_id":  playerID,
			"username":   username,
			"title":      w.Title,
			"sprite_key": w.SpriteKey,
		})
		if s.bus != nil {
			defer s.bus.Publish(ctx, ev)
		}
	} else {
		if _, err := grantEraRewards(ctx, tx, playerID); err != nil {
			return ContributeFactionWonderResponse{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return ContributeFactionWonderResponse{}, err
	}
	profile, err := loadPlayerProfile(ctx, s.pool, playerID)
	if err != nil {
		return ContributeFactionWonderResponse{}, err
	}
	return ContributeFactionWonderResponse{
		Wonder:         w,
		Completed:      completedNow,
		EraScoreGained: eraGain,
		Player:         profile,
	}, nil
}

// GetHallOfFame returns a public, PII-free summary of completed Wonders and aggregate faction stats.
func (s *WorldService) GetHallOfFame(ctx context.Context) (domain.HallOfFameDTO, error) {
	out := domain.HallOfFameDTO{
		CompletedWonders: []domain.HallOfFameWonderDTO{},
		FactionStats:     []domain.HallOfFameFactionDTO{},
	}
	wRows, err := s.pool.Query(ctx, `
		SELECT w.title, w.sprite_key, w.perk_summary, f.name, w.completed_at
		FROM faction_wonders w
		JOIN factions f ON f.id = w.faction_id
		WHERE w.completed_at IS NOT NULL
		ORDER BY w.completed_at DESC
		LIMIT 20
	`)
	if err != nil {
		return out, err
	}
	for wRows.Next() {
		var entry domain.HallOfFameWonderDTO
		if err := wRows.Scan(&entry.Title, &entry.SpriteKey, &entry.PerkSummary, &entry.FactionName, &entry.CompletedAt); err != nil {
			wRows.Close()
			return out, err
		}
		out.CompletedWonders = append(out.CompletedWonders, entry)
	}
	wRows.Close()

	fRows, err := s.pool.Query(ctx, `SELECT id::text, name FROM factions ORDER BY created_at ASC`)
	if err != nil {
		return out, err
	}
	type fRef struct{ id, name string }
	var factions []fRef
	for fRows.Next() {
		var ref fRef
		if err := fRows.Scan(&ref.id, &ref.name); err != nil {
			fRows.Close()
			return out, err
		}
		factions = append(factions, ref)
	}
	fRows.Close()

	for _, f := range factions {
		fs := domain.HallOfFameFactionDTO{FactionName: f.name}
		var walkedM float64
		_ = s.pool.QueryRow(ctx, `
			SELECT COUNT(*), COALESCE(SUM(walked_meters), 0), COALESCE(SUM(era_score), 0)
			FROM players WHERE faction_id = $1
		`, f.id).Scan(&fs.MemberCount, &walkedM, &fs.TotalEraScore)
		fs.TotalWalkedKM = math.Round(walkedM/100.0) / 10.0
		_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM structures WHERE faction_id = $1`, f.id).Scan(&fs.TotalStructures)
		_ = s.pool.QueryRow(ctx, `
			SELECT COUNT(*) FROM finding_claims fc
			JOIN findings fi ON fi.id = fc.finding_id
			JOIN players p ON p.id = fc.player_id
			WHERE p.faction_id = $1 AND fi.kind IN ('ancient_ruin', 'rare_relic')
		`, f.id).Scan(&fs.TotalRelics)
		_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM faction_wonders WHERE faction_id = $1 AND completed_at IS NOT NULL`, f.id).Scan(&fs.WondersCompleted)
		_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM polder_storms WHERE faction_id = $1 AND status = 'resolved'`, f.id).Scan(&fs.CalamitiesFixed)
		if econ, eErr := LoadFactionEconomy(ctx, s.pool, f.id, nil); eErr == nil {
			fs.Population = econ.Population
			fs.HousingPopulation = econ.HousingPopulation
			fs.TerritoryPopulation = econ.TerritoryPopulation
		}
		out.FactionStats = append(out.FactionStats, fs)
	}
	return out, nil
}
