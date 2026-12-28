package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"strings"
	"time"

	"civ-server/internal/domain"
	"civ-server/internal/eventbus"
	"civ-server/internal/geo"
)

const (
	AutopilotYieldScale       = 0.60
	AutopilotMaxActionsPerRun = 12
)

// AutopilotSummary summarizes automatic actions performed during an accepted movement heartbeat.
type AutopilotSummary struct {
	HarvestedNodes    int              `json:"harvested_nodes,omitempty"`
	ClaimedCaches     int              `json:"claimed_caches,omitempty"`
	ClaimedWandering  int              `json:"claimed_wandering,omitempty"`
	CollectedStructs  int              `json:"collected_structs,omitempty"`
	SkippedFullPack   int              `json:"skipped_full_pack,omitempty"`
	ResourcesGained   domain.Resources `json:"resources_gained"`
	CoinsGained       int              `json:"coins_gained,omitempty"`
	EraScoreGained    int              `json:"era_score_gained,omitempty"`
}

func (a *AutopilotSummary) hasActivity() bool {
	return a.HarvestedNodes > 0 ||
		a.ClaimedCaches > 0 ||
		a.ClaimedWandering > 0 ||
		a.CollectedStructs > 0 ||
		a.SkippedFullPack > 0
}

func scaleAutopilotInt(v int, scale float64) int {
	if v <= 0 {
		return 0
	}
	if scale >= 0.9999 {
		return v
	}
	out := int(math.Floor(float64(v) * scale))
	if out < 1 {
		return 1
	}
	return out
}

func scaleAutopilotResources(r domain.Resources, scale float64) domain.Resources {
	if scale >= 0.9999 {
		return r
	}
	return domain.Resources{
		Food:    scaleAutopilotInt(r.Food, scale),
		Wood:    scaleAutopilotInt(r.Wood, scale),
		Stone:   scaleAutopilotInt(r.Stone, scale),
		Coal:    scaleAutopilotInt(r.Coal, scale),
		Science: scaleAutopilotInt(r.Science, scale),
	}
}

// SetAutopilot toggles Pocket Autopilot mode for the authenticated player.
func (s *WorldService) SetAutopilot(ctx context.Context, playerID string, enabled bool) (domain.PlayerProfile, error) {
	if _, err := s.pool.Exec(ctx, `UPDATE players SET autopilot_enabled = $1 WHERE id = $2`, enabled, playerID); err != nil {
		return domain.PlayerProfile{}, fmt.Errorf("update autopilot flag: %w", err)
	}
	return loadPlayerProfile(ctx, s.pool, playerID)
}

// runAutopilotSweep runs in its own transaction after an accepted movement heartbeat so
// it never increases lock duration or deadlock risk on the movement transaction itself.
func (s *WorldService) runAutopilotSweep(
	ctx context.Context,
	playerID string,
	currentH3 string,
	authorizedCells map[string]struct{},
	now time.Time,
) (*AutopilotSummary, []eventbus.Event) {
	if currentH3 == "" {
		return nil, nil
	}
	disk, err := geo.GridDisk(currentH3, s.cfg.InteractionRadius)
	if err != nil {
		return nil, nil
	}
	visibleInRange := make([]string, 0, len(disk))
	for _, cell := range disk {
		if _, ok := authorizedCells[cell]; ok {
			visibleInRange = append(visibleInRange, cell)
		}
	}
	if len(visibleInRange) == 0 {
		return nil, nil
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, nil
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var factionID, username, playerKin string
	var playerResRaw []byte
	var homeID *string
	var beaconExpiresAt *time.Time
	var autopilotOn, hasSteamTech bool
	var eraScore int
	if err := tx.QueryRow(ctx, `
		SELECT faction_id::text, username, COALESCE(kin, ''), resources,
		       home_structure_id::text, beacon_buff_expires_at, COALESCE(autopilot_enabled, FALSE),
		       era_score,
		       EXISTS (SELECT 1 FROM player_techs WHERE player_id = $1 AND tech_id = 'steam_workshops')
		FROM players WHERE id = $1 FOR UPDATE
	`, playerID).Scan(&factionID, &username, &playerKin, &playerResRaw, &homeID, &beaconExpiresAt, &autopilotOn, &eraScore, &hasSteamTech); err != nil || !autopilotOn {
		return nil, nil
	}

	var curRes domain.Resources
	if err := json.Unmarshal(playerResRaw, &curRes); err != nil {
		return nil, nil
	}
	coalTechs := []string(nil)
	if hasSteamTech {
		coalTechs = []string{"steam_workshops"}
	}
	coalUnlocked := playerHasCoalUnlocked(BuildEraProgress(eraScore).Era, coalTechs, curRes.Coal)
	buffs, _, _ := loadPlayerActiveBuffs(ctx, tx, playerID, beaconExpiresAt, now)
	backpackCap := BackpackCapForHomeLevel(loadPlayerHomeLevel(ctx, tx, homeID)) + buffs.BackpackCapBonus
	tb, _ := loadPlayerTechBonuses(ctx, tx, playerID, now)
	effectiveScale := math.Min(1.0, AutopilotYieldScale+float64(buffs.AutopilotYieldPct)/100.0)
	cooldownMins := 360 - buffs.NodeCooldownMins
	if cooldownMins < 60 {
		cooldownMins = 60
	}
	var curStreak int
	_ = tx.QueryRow(ctx, `SELECT streak_days FROM players WHERE id = $1`, playerID).Scan(&curStreak)
	streakPct := StreakBonusPercent(curStreak)
	hasWeeklyBuff, _ := hasActiveWeeklyHarvestBuff(ctx, tx, factionID, now)
	hasFestival := HasActiveFestivalBuff(ctx, tx, factionID, now)

	summary := &AutopilotSummary{}
	var events []eventbus.Event
	actionsDone := 0
	totalEra := 0
	totalCoins := 0
	dirtyRes := false

	// 1. Auto-harvest ready resource nodes in k <= 1 at effective autopilot yield.
	nodeRows, err := tx.Query(ctx, `
		SELECT h.h3_index, h.terrain_type, h.resource_node, h.base_yields
		FROM hexes h
		LEFT JOIN hex_harvests hh ON hh.h3_index = h.h3_index AND hh.player_id = $1
		WHERE h.h3_index = ANY($2)
		  AND h.resource_node IS NOT NULL
		  AND (hh.last_harvested_at IS NULL OR hh.last_harvested_at + make_interval(mins => $4) <= $3)
		ORDER BY h.h3_index
	`, playerID, visibleInRange, now, cooldownMins)
	if err == nil {
		type nodeCandidate struct {
			h3          string
			terrainType string
			node        string
			yields      domain.Resources
		}
		var nodes []nodeCandidate
		for nodeRows.Next() {
			var h3Idx, terrainType, node string
			var yieldsRaw []byte
			if sErr := nodeRows.Scan(&h3Idx, &terrainType, &node, &yieldsRaw); sErr != nil {
				continue
			}
			var y domain.Resources
			_ = json.Unmarshal(yieldsRaw, &y)
			nodes = append(nodes, nodeCandidate{h3: h3Idx, terrainType: terrainType, node: node, yields: y})
		}
		nodeRows.Close()

		for _, n := range nodes {
			if actionsDone >= AutopilotMaxActionsPerRun {
				break
			}
			if n.node == "ore_coal" && !coalUnlocked {
				continue
			}
			yields := n.yields
			eraBonus := 2
			if n.node == "food_fish" {
				fishRoll := rand.Float64()
				if buffs.FishingLuckyOdds {
					fishRoll = math.Min(0.9999, fishRoll+0.08)
				}
				yields, eraBonus, _, _ = RollFishingCatchForKin(fishRoll, playerKin)
			}
			if ky, ok := ApplyKinHarvestBonus(n.node, yields, playerKin); ok {
				yields = ky
			}
			if covered, _ := isPlayerStewardCoveringHex(ctx, tx, playerID, factionID, homeID, n.h3); covered {
				yields, _ = ApplyStewardHarvestBonus(yields)
				if buffs.StewardAuraPct > 0 {
					yields = ApplyPercentBonus(yields, buffs.StewardAuraPct)
				}
			}
			eraBonus = ApplyBeaconEraBonus(eraBonus, buffs.BeaconActive)
			if buffs.HarvestBonus > 0 {
				switch {
				case strings.HasPrefix(n.node, "tree_"):
					yields.Wood += buffs.HarvestBonus
				case strings.HasPrefix(n.node, "food_"):
					yields.Food += buffs.HarvestBonus
				}
			}
			if (n.node == "food_wheat" || n.node == "food_cow") && buffs.WheatPastureBonus > 0 {
				yields.Food += buffs.WheatPastureBonus
			}
			if n.node == "food_berries" && buffs.BerriesFoodBonus > 0 {
				yields.Food += buffs.BerriesFoodBonus
			}
			if n.terrainType == "park" && buffs.BerriesParkEraBonus > 0 {
				eraBonus += buffs.BerriesParkEraBonus
			}
			if (n.node == "tree_oak" || n.node == "tree_pine") && buffs.WoodChopBonus > 0 {
				yields.Wood += buffs.WoodChopBonus
			}
			if (n.node == "rock_boulder" || n.node == "rock_quarry") && buffs.StoneMineBonus > 0 {
				yields.Stone += buffs.StoneMineBonus
			}
			if n.node == "food_fish" && buffs.FishingFoodBonus > 0 {
				yields.Food += buffs.FishingFoodBonus
			}
			if n.node == "civic_study" && buffs.CivicStudyScienceBonus > 0 {
				yields.Science += buffs.CivicStudyScienceBonus
			}
			if streakPct > 0 {
				yields = ApplyPercentBonus(yields, streakPct)
			}
			if hasWeeklyBuff {
				yields = ApplyPercentBonus(yields, 25)
			}
			yields = ApplyTechHarvestBonus(yields, tb)
			if tb.GoldenAgeActive {
				eraBonus = applyPctBonus(eraBonus, 30)
			}
			if hasFestival {
				eraBonus = applyPctBonus(eraBonus, 25)
			}
			if playerKin == "orc" {
				eraBonus, _ = ApplyKinVanguardRewards(eraBonus, 0, playerKin)
			}

			scaled := scaleAutopilotResources(yields, effectiveScale)
			applied, _ := ClampGainToBackpack(curRes, scaled, backpackCap)
			if PhysicalResourceTotal(scaled) > 0 && scaled.Science == 0 && PhysicalResourceTotal(applied) == 0 {
				summary.SkippedFullPack++
				continue
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO hex_harvests (player_id, h3_index, last_harvested_at)
				VALUES ($1, $2, $3)
				ON CONFLICT (player_id, h3_index) DO UPDATE SET last_harvested_at = $3
			`, playerID, n.h3, now); err != nil {
				continue
			}
			curRes = curRes.Add(applied)
			dirtyRes = true
			scaledEra := scaleAutopilotInt(eraBonus, effectiveScale)
			totalEra += scaledEra
			summary.HarvestedNodes++
			summary.ResourcesGained = summary.ResourcesGained.Add(applied)
			summary.EraScoreGained += scaledEra
			_ = incrementDailyContractTx(ctx, tx, playerID, "harvest_nodes", 1, now)
			actionsDone++
		}
	}

	// 2. Auto-claim resource_cache findings ONLY (always skip ancient_ruin & rare_relic).
	if actionsDone < AutopilotMaxActionsPerRun {
		fRows, fErr := tx.Query(ctx, `
			SELECT f.id::text, f.h3_index, h.parent_h3, f.claim_mode, f.title, f.reward
			FROM findings f
			JOIN hexes h ON h.h3_index = f.h3_index
			WHERE f.h3_index = ANY($1)
			  AND f.kind = 'resource_cache'
			  AND (f.expires_at IS NULL OR f.expires_at > $2)
			  AND (
			      (f.claim_mode = 'exclusive' AND f.claimed_by IS NULL)
			      OR (f.claim_mode = 'per_player' AND NOT EXISTS (
			          SELECT 1 FROM finding_claims fc WHERE fc.finding_id = f.id AND fc.player_id = $3
			      ))
			  )
			ORDER BY f.id
		`, visibleInRange, now, playerID)
		if fErr == nil {
			type cacheCandidate struct {
				id       string
				h3       string
				parentH3 string
				mode     string
				title    string
				reward   domain.Resources
			}
			var caches []cacheCandidate
			for fRows.Next() {
				var c cacheCandidate
				var raw []byte
				if sErr := fRows.Scan(&c.id, &c.h3, &c.parentH3, &c.mode, &c.title, &raw); sErr != nil {
					continue
				}
				_ = json.Unmarshal(raw, &c.reward)
				caches = append(caches, c)
			}
			fRows.Close()

			for _, c := range caches {
				if actionsDone >= AutopilotMaxActionsPerRun {
					break
				}
				cacheReward := c.reward
				if buffs.CacheBonusPct > 0 {
					cacheReward = ApplyPercentBonus(cacheReward, buffs.CacheBonusPct)
				}
				scaled := scaleAutopilotResources(cacheReward, effectiveScale)
				applied, _ := ClampGainToBackpack(curRes, scaled, backpackCap)
				if PhysicalResourceTotal(scaled) > 0 && scaled.Science == 0 && PhysicalResourceTotal(applied) == 0 {
					summary.SkippedFullPack++
					continue
				}
				if c.mode == "exclusive" {
					var claimed string
					if err := tx.QueryRow(ctx, `
						UPDATE findings SET claimed_by = $1, claimed_at = $2
						WHERE id = $3 AND claimed_by IS NULL
						RETURNING id::text
					`, playerID, now, c.id).Scan(&claimed); err != nil {
						continue
					}
				}
				tag, err := tx.Exec(ctx, `
					INSERT INTO finding_claims (finding_id, player_id, claimed_at)
					VALUES ($1, $2, $3)
					ON CONFLICT DO NOTHING
				`, c.id, playerID, now)
				if err != nil || tag.RowsAffected() == 0 {
					continue
				}
				curRes = curRes.Add(applied)
				dirtyRes = true
				scaledEra := scaleAutopilotInt(ApplyBeaconEraBonus(10, buffs.BeaconActive), effectiveScale)
				totalEra += scaledEra
				summary.ClaimedCaches++
				summary.ResourcesGained = summary.ResourcesGained.Add(applied)
				summary.EraScoreGained += scaledEra
				if ev, eErr := insertRegionEvent(ctx, tx, c.parentH3, "FindingClaimed", map[string]any{
					"finding_id": c.id,
					"h3_index":   c.h3,
					"kind":       "resource_cache",
					"claim_mode": c.mode,
					"title":      c.title,
				}); eErr == nil {
					events = append(events, ev)
				}
				actionsDone++
			}
		}
	}

	// 3. Auto-claim wandering spawns in k <= 1 at 60% yield.
	if actionsDone < AutopilotMaxActionsPerRun {
		wRows, wErr := tx.Query(ctx, `
			SELECT w.id::text, w.h3_index, h.parent_h3, w.kind, w.title, w.reward_resources, w.reward_coins, w.reward_era
			FROM wandering_spawns w
			JOIN hexes h ON h.h3_index = w.h3_index
			WHERE w.h3_index = ANY($1)
			  AND w.expires_at > $2
			  AND NOT EXISTS (
			      SELECT 1 FROM wandering_spawn_claims wc WHERE wc.spawn_id = w.id AND wc.player_id = $3
			  )
			ORDER BY w.id
		`, visibleInRange, now, playerID)
		if wErr == nil {
			type wanderCandidate struct {
				id       string
				h3       string
				parentH3 string
				kind     string
				title    string
				res      domain.Resources
				coins    int
				era      int
			}
			var spawns []wanderCandidate
			for wRows.Next() {
				var wc wanderCandidate
				var raw []byte
				if sErr := wRows.Scan(&wc.id, &wc.h3, &wc.parentH3, &wc.kind, &wc.title, &raw, &wc.coins, &wc.era); sErr != nil {
					continue
				}
				_ = json.Unmarshal(raw, &wc.res)
				spawns = append(spawns, wc)
			}
			wRows.Close()

			for _, wc := range spawns {
				if actionsDone >= AutopilotMaxActionsPerRun {
					break
				}
				coins := ApplyKinTrailOrWanderingCoins(wc.coins, playerKin)
				era := wc.era
				wRes := wc.res
				if buffs.WanderingBonusPct > 0 {
					wRes = ApplyPercentBonus(wRes, buffs.WanderingBonusPct)
					coins = applyPctBonus(coins, buffs.WanderingBonusPct)
				}
				if playerKin == "orc" {
					era, _ = ApplyKinVanguardRewards(era, 0, playerKin)
				}
				scaledRes := scaleAutopilotResources(wRes, effectiveScale)
				applied, _ := ClampGainToBackpack(curRes, scaledRes, backpackCap)
				if PhysicalResourceTotal(scaledRes) > 0 && scaledRes.Science == 0 && coins <= 0 && PhysicalResourceTotal(applied) == 0 {
					summary.SkippedFullPack++
					continue
				}
				tag, err := tx.Exec(ctx, `
					INSERT INTO wandering_spawn_claims (spawn_id, player_id)
					VALUES ($1, $2)
					ON CONFLICT DO NOTHING
				`, wc.id, playerID)
				if err != nil || tag.RowsAffected() == 0 {
					continue
				}
				curRes = curRes.Add(applied)
				dirtyRes = true
				scaledCoins := scaleAutopilotInt(coins, effectiveScale)
				scaledEra := scaleAutopilotInt(era, effectiveScale)
				totalCoins += scaledCoins
				totalEra += scaledEra
				summary.ClaimedWandering++
				summary.ResourcesGained = summary.ResourcesGained.Add(applied)
				summary.CoinsGained += scaledCoins
				summary.EraScoreGained += scaledEra
				if scaledCoins > 0 {
					ref := wc.id
					_ = recordCoinLedger(ctx, tx, playerID, scaledCoins, "wandering_spawn", &ref)
				}
				_ = incrementDailyContractTx(ctx, tx, playerID, "claim_wandering", 1, now)
				if ev, eErr := insertRegionEvent(ctx, tx, wc.parentH3, "WanderingClaimed", map[string]any{
					"h3_index": wc.h3,
					"kind":     wc.kind,
					"title":    wc.title,
				}); eErr == nil {
					events = append(events, ev)
				}
				actionsDone++
			}
		}
	}

	if actionsDone > 0 && buffs.AutopilotEraBonus > 0 {
		totalEra += buffs.AutopilotEraBonus
		summary.EraScoreGained += buffs.AutopilotEraBonus
	}
	if dirtyRes || totalCoins > 0 || totalEra > 0 {
		newRaw, err := json.Marshal(curRes)
		if err != nil {
			return nil, nil
		}
		if _, err := tx.Exec(ctx, `
			UPDATE players
			SET resources = $1, coins = coins + $2, era_score = era_score + $3
			WHERE id = $4
		`, newRaw, totalCoins, totalEra, playerID); err != nil {
			return nil, nil
		}
	}
	if summary.HarvestedNodes > 0 {
		parentH3, _ := geo.ParentCell(currentH3)
		if ev, eErr := insertRegionEvent(ctx, tx, parentH3, "AutopilotHarvest", map[string]any{
			"h3_index":  currentH3,
			"count":     summary.HarvestedNodes,
			"player_id": playerID,
			"username":  username,
		}); eErr == nil {
			events = append(events, ev)
		}
	}
	if totalEra > 0 {
		_, _ = grantEraRewards(ctx, tx, playerID)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, nil
	}

	// 4. Auto-courier ready active passive structures (workshop/academy/harbor) in their own tx
	//    so lock ordering stays identical to manual CollectStructureOutput.
	if actionsDone < AutopilotMaxActionsPerRun {
		stSvc := &StructureService{pool: s.pool, cfg: s.cfg, bus: s.bus}
		sRows, sErr := s.pool.Query(ctx, `
			SELECT id::text
			FROM structures
			WHERE h3_index = ANY($1)
			  AND faction_id = $2
			  AND status = 'active'
			  AND kind IN ('workshop', 'academy', 'harbor')
			ORDER BY id
		`, visibleInRange, factionID)
		if sErr == nil {
			var structIDs []string
			for sRows.Next() {
				var id string
				if sRows.Scan(&id) == nil {
					structIDs = append(structIDs, id)
				}
			}
			sRows.Close()

			for _, sid := range structIDs {
				if actionsDone >= AutopilotMaxActionsPerRun {
					break
				}
				cRes, cEv, cErr := stSvc.collectStructureOutputWithScale(ctx, playerID, sid, effectiveScale, true)
				if cErr != nil {
					var appErr *AppError
					if errors.As(cErr, &appErr) && appErr.Code == "backpack_full" {
						summary.SkippedFullPack++
					}
					continue
				}
				summary.CollectedStructs++
				summary.ResourcesGained = summary.ResourcesGained.Add(cRes.Collected)
				summary.CoinsGained += cRes.CoinsGained
				summary.EraScoreGained += cRes.EraScoreGained
				events = append(events, cEv)
				actionsDone++
			}
		}
	}

	if !summary.hasActivity() {
		return nil, events
	}
	return summary, events
}
