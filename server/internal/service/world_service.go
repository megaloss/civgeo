package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"net/http"
	"strings"
	"time"

	"civ-server/internal/config"
	"civ-server/internal/domain"
	"civ-server/internal/eventbus"
	"civ-server/internal/geo"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// WorldService handles map bootstrap, GPS heartbeat updates, fog-of-war, and delta sync.
type WorldService struct {
	pool *pgxpool.Pool
	cfg  config.Config
	bus  eventbus.Bus
}

// NewWorldService creates a WorldService.
func NewWorldService(pool *pgxpool.Pool, cfg config.Config, bus eventbus.Bus) *WorldService {
	return &WorldService{pool: pool, cfg: cfg, bus: bus}
}

// BootstrapResponse provides player state, known hexes, visible faction structures, and territory.
type BootstrapResponse struct {
	Player            domain.PlayerProfile         `json:"player"`
	InRangeH3         []string                     `json:"in_range_h3"`
	HomePlaceH3       []string                     `json:"home_place_h3,omitempty"`
	DiscoveredHexes   []domain.HexDTO              `json:"discovered_hexes"`
	Findings          []domain.FindingDTO          `json:"findings"`
	WanderingSpawns   []domain.WanderingSpawnDTO   `json:"wandering_spawns"`
	ActiveTrail       *domain.ExpeditionTrailDTO   `json:"active_trail,omitempty"`
	ActiveStorms      []domain.PolderStormDTO      `json:"active_storms"`
	ClaimedRareRelics []domain.ClaimedRareRelicDTO `json:"claimed_rare_relics"`
	Structures        []domain.StructureDTO        `json:"structures"`
	Territory         domain.TerritoryDTO          `json:"territory"`
	FactionEconomy    domain.FactionEconomyDTO     `json:"faction_economy"`
	AvailableRelics   []domain.RelicItemDTO        `json:"available_relics"`
	SlottedRelics     []domain.SlottedRelicDTO     `json:"slotted_relics"`
	CollectedRelics   []domain.CollectedRelicDTO   `json:"collected_relics"`
	HomeTier          *domain.HomeTierInfoDTO      `json:"home_tier,omitempty"`
	NearbyPlayers     []domain.NearbyPlayerDTO     `json:"nearby_players"`
	SeasonTheme       string                       `json:"season_theme,omitempty"`
	LatestSeq         int64                        `json:"latest_seq"`
}

// LocationResponse returns newly revealed tiles, visible findings, nearby players, and region events.
type LocationResponse struct {
	Player             domain.PlayerProfile     `json:"player"`
	CurrentH3          string                   `json:"current_h3"`
	InRangeH3          []string                 `json:"in_range_h3"`
	HomePlaceH3        []string                 `json:"home_place_h3,omitempty"`
	NewlyDiscoveredH3  []string                 `json:"newly_discovered_h3"`
	DistanceGainedM    float64                  `json:"distance_gained_m"`
	MilestonesUnlocked []string                 `json:"milestones_unlocked"`
	CoinsGained        int                      `json:"coins_gained,omitempty"`
	TavernVisitMessage string                   `json:"tavern_visit_message,omitempty"`
	BeaconActivated    bool                     `json:"beacon_activated"`
	MovementAccepted    bool                     `json:"movement_accepted"`
	LocationRevalidated bool                     `json:"location_revalidated"`
	TechCompletedTitle  string                   `json:"tech_completed_title,omitempty"`
	Autopilot           *AutopilotSummary        `json:"autopilot,omitempty"`
	Hexes               []domain.HexDTO          `json:"hexes"`
	Findings           []domain.FindingDTO        `json:"findings"`
	WanderingSpawns    []domain.WanderingSpawnDTO `json:"wandering_spawns"`
	ActiveTrail        *domain.ExpeditionTrailDTO `json:"active_trail,omitempty"`
	ActiveStorms       []domain.PolderStormDTO    `json:"active_storms"`
	Structures         []domain.StructureDTO      `json:"structures"`
	Territory          domain.TerritoryDTO      `json:"territory"`
	FactionEconomy     domain.FactionEconomyDTO `json:"faction_economy"`
	NearbyPlayers      []domain.NearbyPlayerDTO `json:"nearby_players"`
	Events             []domain.RegionEventDTO  `json:"events"`
	LatestSeq          int64                    `json:"latest_seq"`
}

// ResetProgressRequest configures what resets during a player gameplay restart.
type ResetProgressRequest struct {
	ResetStructures bool `json:"reset_structures"`
}

// HarvestHexResponse is returned after harvesting a hex's resource node.
type HarvestHexResponse struct {
	H3Index             string               `json:"h3_index"`
	TerrainType         string               `json:"terrain_type"`
	ResourceNode        *string              `json:"resource_node,omitempty"`
	Yields              domain.Resources     `json:"yields"`
	EraScoreGained      int                  `json:"era_score_gained"`
	StewardBonusApplied bool                 `json:"steward_bonus_applied"`
	RelicBonusApplied   bool                 `json:"relic_bonus_applied"`
	OutcomeTitle        string               `json:"outcome_title,omitempty"`
	OutcomeMessage      string               `json:"outcome_message,omitempty"`
	NextHarvestAt       time.Time            `json:"next_harvest_at"`
	Player              domain.PlayerProfile `json:"player"`
}

// CreditedWalkDistance computes server-verified walking/cycling distance credit in meters.
func CreditedWalkDistance(distM, elapsedSec, accuracyM float64) float64 {
	return CreditedWalkDistanceWithCap(distM, elapsedSec, accuracyM, 7.0)
}

// CreditedWalkDistanceWithCap applies distance credit using a configurable max cycling speed cap.
func CreditedWalkDistanceWithCap(distM, elapsedSec, accuracyM, cyclingCapMPS float64) float64 {
	if accuracyM > 50.0 || distM < 15.0 || distM > 500.0 || elapsedSec <= 0 || math.IsNaN(elapsedSec) || math.IsInf(elapsedSec, 0) {
		return 0
	}
	if cyclingCapMPS < 4.5 {
		cyclingCapMPS = 7.0
	}
	speed := distM / elapsedSec
	switch {
	case speed <= 4.5:
		return distM
	case speed <= cyclingCapMPS:
		return distM * 0.5
	default:
		return 0
	}
}

// EvaluateDistanceMilestones computes newly unlocked 500m Supply Cart and 2km Expedition rewards.
func EvaluateDistanceMilestones(newWalkedM float64, prev500Count, prev2kmCount int) (int, int, domain.Resources, int, []string) {
	return EvaluateDistanceMilestonesWithBonus(newWalkedM, prev500Count, prev2kmCount, 0)
}

// EvaluateDistanceMilestonesWithBonus computes 500m and 2km milestones plus bonus Science per 2km Expedition.
func EvaluateDistanceMilestonesWithBonus(newWalkedM float64, prev500Count, prev2kmCount, bonusSciencePer2Km int) (int, int, domain.Resources, int, []string) {
	new500 := int(newWalkedM / 500.0)
	new2km := int(newWalkedM / 2000.0)
	var reward domain.Resources
	eraBonus := 0
	labels := []string{}

	if new500 > prev500Count {
		delta := new500 - prev500Count
		reward = reward.Add(domain.Resources{
			Food:  5 * delta,
			Wood:  5 * delta,
			Stone: 3 * delta,
		})
		eraBonus += 5 * delta
		for i := 0; i < delta; i++ {
			labels = append(labels, "supply_cart_500m")
		}
	} else {
		new500 = prev500Count
	}

	if new2km > prev2kmCount {
		delta := new2km - prev2kmCount
		sciPer2km := 10 + max(0, bonusSciencePer2Km)
		reward = reward.Add(domain.Resources{Science: sciPer2km * delta})
		eraBonus += 20 * delta
		for i := 0; i < delta; i++ {
			labels = append(labels, "expedition_2km")
		}
	} else {
		new2km = prev2kmCount
	}

	return new500, new2km, reward, eraBonus, labels
}

// HexVisibility returns "active" if covered by faction vision or visited within 72h, else "shrouded".
func HexVisibility(lastVisitedAt *time.Time, inFactionVision bool, now time.Time) string {
	return HexVisibilityWithMemory(lastVisitedAt, inFactionVision, now, 72*time.Hour)
}

// HexVisibilityWithMemory returns "active" if covered by faction vision or visited within shroudDuration, else "shrouded".
func HexVisibilityWithMemory(lastVisitedAt *time.Time, inFactionVision bool, now time.Time, shroudDuration time.Duration) string {
	if inFactionVision {
		return "active"
	}
	if lastVisitedAt != nil && now.Sub(*lastVisitedAt) < shroudDuration {
		return "active"
	}
	return "shrouded"
}

// Bootstrap returns the player's known world state on app startup.
func (s *WorldService) Bootstrap(ctx context.Context, playerID string) (BootstrapResponse, error) {
	// Read-only: Era catch-up runs on login and score-awarding write paths.
	player, err := loadPlayerProfile(ctx, s.pool, playerID)
	if err != nil {
		return BootstrapResponse{}, err
	}

	terrRes, structures, terrDTO, err := loadPlayerTerritory(ctx, s.pool, playerID, player.FactionID, player.HomeStructureID, false)
	if err != nil {
		return BootstrapResponse{}, err
	}

	visionSet := make(map[string]struct{})
	for _, st := range structures {
		if st.Status != "active" {
			continue
		}
		if !terrRes.ConnectedIDs[st.ID] {
			// Keep a stormed Watchtower's own single hex (k=0) visible so players
			// can see the Polder Storm badge explaining why the chain broke.
			if isWatchtowerStormDisabled(st) {
				visionSet[st.H3Index] = struct{}{}
			}
			continue
		}
		disk, err := geo.GridDisk(st.H3Index, st.VisionRadius)
		if err != nil {
			continue
		}
		for _, cell := range disk {
			visionSet[cell] = struct{}{}
		}
	}
	factionVisionCells := make([]string, 0, len(visionSet))
	for cell := range visionSet {
		factionVisionCells = append(factionVisionCells, cell)
	}

	inRangeH3 := []string{}
	var homePlaceH3 []string
	if player.LastH3 != nil && *player.LastH3 != "" {
		if disk, err := geo.GridDisk(*player.LastH3, s.cfg.InteractionRadius); err == nil {
			inRangeH3 = disk
		}
		if !terrRes.HasHome {
			if disk, err := geo.GridDisk(*player.LastH3, HomePlaceMaxRingK); err == nil {
				homePlaceH3 = disk
			}
		}
	}

	now := time.Now().UTC()
	_, _ = ExpireStaleRelicSlots(ctx, s.pool, playerID, now)
	buffs, slottedRelics, err := loadPlayerActiveBuffs(ctx, s.pool, playerID, player.BeaconBuffExpiresAt, now)
	if err != nil {
		return BootstrapResponse{}, err
	}
	availRelics, err := loadPlayerAvailableRelics(ctx, s.pool, playerID)
	if err != nil {
		return BootstrapResponse{}, err
	}
	collectedRelics, err := loadPlayerCollectedRelics(ctx, s.pool, playerID)
	if err != nil {
		return BootstrapResponse{}, err
	}
	techBonuses, err := loadPlayerTechBonuses(ctx, s.pool, playerID, now)
	if err != nil {
		return BootstrapResponse{}, err
	}
	shroudHours := 72 + buffs.ShroudMemoryHours + techBonuses.ShroudExtraHours
	harvestCooldownMins := 360 - buffs.NodeCooldownMins
	if harvestCooldownMins < 60 {
		harvestCooldownMins = 60
	}

	hexRows, err := s.pool.Query(ctx, `
		SELECT h.h3_index, h.parent_h3, h.region_id, h.terrain_type, h.base_yields, h.resource_node,
		       h.owner_faction_id::text, h.first_discovered_by::text, h.center_lat, h.center_lon,
		       CASE
		           WHEN h.h3_index = ANY($2) OR d.last_visited_at >= now() - make_interval(hours => $3) THEN 'active'
		           ELSE 'shrouded'
		       END AS visibility,
		       CASE
		           WHEN hh.last_harvested_at IS NOT NULL AND hh.last_harvested_at + make_interval(mins => $4) > now()
		           THEN hh.last_harvested_at + make_interval(mins => $4)
		           ELSE NULL
		       END AS next_harvest_at,
		       h.is_frontier,
		       h.is_commercial
		FROM hexes h
		LEFT JOIN hex_discoveries d ON d.h3_index = h.h3_index AND d.player_id = $1
		LEFT JOIN hex_harvests hh ON hh.h3_index = h.h3_index AND hh.player_id = $1
		WHERE h.h3_index = ANY($2)
		   OR d.player_id IS NOT NULL
	`, playerID, factionVisionCells, shroudHours, harvestCooldownMins)
	if err != nil {
		return BootstrapResponse{}, fmt.Errorf("query discovered hexes: %w", err)
	}
	defer hexRows.Close()

	hexes, err := scanHexRows(hexRows)
	if err != nil {
		return BootstrapResponse{}, err
	}
	activeCells := make([]string, 0, len(hexes))
	for _, h := range hexes {
		if h.Visibility == "active" {
			activeCells = append(activeCells, h.H3Index)
		}
	}

	authorizedCells := make(map[string]struct{}, len(activeCells))
	for _, cell := range activeCells {
		authorizedCells[cell] = struct{}{}
	}
	visibleStructures, visibleTerritory := filterVisibleTerritory(structures, terrDTO, authorizedCells)
	inTerritorySet, err := clipVisibleTerritoryBoundary(ctx, s.pool, terrDTO.Zones, visibleStructures, &visibleTerritory, authorizedCells)
	if err != nil {
		return BootstrapResponse{}, err
	}
	for i := range visibleStructures {
		_, ok := inTerritorySet[visibleStructures[i].H3Index]
		visibleStructures[i].InTerritory = ok
	}
	for i := range hexes {
		_, ok := inTerritorySet[hexes[i].H3Index]
		hexes[i].InTerritory = ok
	}
	if err := annotateHexMarketEligibility(ctx, s.pool, hexes, authorizedCells); err != nil {
		return BootstrapResponse{}, err
	}
	redactShroudedHexes(hexes)
	maskLockedCoalHexes(hexes, playerHasCoalUnlocked(player.EraProgress.Era, player.UnlockedTechs, player.Resources.Coal))

	findings, err := s.queryClaimableFindings(ctx, playerID, activeCells)
	if err != nil {
		return BootstrapResponse{}, err
	}
	wanderingSpawns, err := queryVisibleWanderingSpawns(ctx, s.pool, playerID, authorizedCells)
	if err != nil {
		return BootstrapResponse{}, err
	}
	activeTrail, err := loadActiveTrail(ctx, s.pool, playerID, time.Now().UTC())
	if err != nil {
		return BootstrapResponse{}, err
	}
	activeStorms, err := queryVisiblePolderStorms(ctx, s.pool, player.FactionID, authorizedCells)
	if err != nil {
		return BootstrapResponse{}, err
	}
	claimedRareRelics, err := s.queryClaimedRareRelics(ctx, activeCells)
	if err != nil {
		return BootstrapResponse{}, err
	}
	nearbyPlayers, err := s.queryActiveNearbyPlayers(ctx, playerID, activeCells)
	if err != nil {
		return BootstrapResponse{}, err
	}

	factionEconomy, err := LoadFactionEconomy(ctx, s.pool, player.FactionID, structures)
	if err != nil {
		return BootstrapResponse{}, err
	}
	if err := attachStructureShares(ctx, s.pool, playerID, visibleStructures); err != nil {
		return BootstrapResponse{}, err
	}
	if err := populateWarehouseLockers(ctx, s.pool, playerID, visibleStructures); err != nil {
		return BootstrapResponse{}, err
	}
	if err := populateStructureExtras(ctx, s.pool, visibleStructures); err != nil {
		return BootstrapResponse{}, err
	}
	annotateStructuresPower(ctx, s.pool, player.FactionID, visibleStructures, time.Now().UTC())
	annotateStructuresInHomeRange(playerID, visibleStructures)
	player.CanSubmitFeedback = s.cfg.IsFeedbackAllowed(player.Username)

	return BootstrapResponse{
		Player:            player,
		InRangeH3:         inRangeH3,
		HomePlaceH3:       homePlaceH3,
		DiscoveredHexes:   hexes,
		Findings:          findings,
		WanderingSpawns:   wanderingSpawns,
		ActiveTrail:       activeTrail,
		ActiveStorms:      activeStorms,
		ClaimedRareRelics: claimedRareRelics,
		Structures:        visibleStructures,
		Territory:         visibleTerritory,
		FactionEconomy:    factionEconomy,
		AvailableRelics:   availRelics,
		SlottedRelics:     slottedRelics,
		CollectedRelics:   collectedRelics,
		HomeTier:          BuildHomeTierInfo(player.HomeLevel),
		NearbyPlayers:     nearbyPlayers,
		SeasonTheme:       s.cfg.SeasonTheme,
		LatestSeq:         0, // Event delta cursors start at zero; bootstrap is a snapshot.
	}, nil
}

// ResetPlayerProgress clears a player's discoveries, harvests, finding claims, inventory, and optional structures.
func (s *WorldService) ResetPlayerProgress(ctx context.Context, playerID string, req ResetProgressRequest) (BootstrapResponse, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return BootstrapResponse{}, fmt.Errorf("begin reset tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var factionID string
	err = tx.QueryRow(ctx, `SELECT faction_id::text FROM players WHERE id = $1`, playerID).Scan(&factionID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return BootstrapResponse{}, newAppError(http.StatusNotFound, "player_not_found", "player does not exist")
		}
		return BootstrapResponse{}, fmt.Errorf("lookup player faction for reset: %w", err)
	}

	// Lock order: factions -> structures -> players -> structure_shares
	var granaryFood float64
	var famineStartedAt *time.Time
	if err := tx.QueryRow(ctx, `
		SELECT granary_food, famine_started_at
		FROM factions
		WHERE id = $1
		FOR UPDATE
	`, factionID).Scan(&granaryFood, &famineStartedAt); err != nil {
		return BootstrapResponse{}, fmt.Errorf("lock faction for reset: %w", err)
	}

	structRows, err := tx.Query(ctx, `
		SELECT id::text, h3_index, faction_id::text, builder_id::text, kind, status,
		       cost, progress, vision_radius, build_radius, level, stored_food, last_produced_at,
		       tax_coins_pending, is_for_sale, sale_price_coins, sale_resources_json, sole_funded,
		       created_at, completed_at
		FROM structures
		WHERE faction_id = $1
		ORDER BY created_at ASC
		FOR UPDATE
	`, factionID)
	if err != nil {
		return BootstrapResponse{}, fmt.Errorf("lock faction structures for reset: %w", err)
	}
	factionStructs, err := scanStructureRows(structRows)
	structRows.Close()
	if err != nil {
		return BootstrapResponse{}, err
	}

	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM players WHERE id = $1 FOR UPDATE)`, playerID).Scan(&exists); err != nil {
		return BootstrapResponse{}, fmt.Errorf("lock player for reset: %w", err)
	}
	if !exists {
		return BootstrapResponse{}, newAppError(http.StatusNotFound, "player_not_found", "player does not exist")
	}

	if _, err := tx.Exec(ctx, `DELETE FROM hex_discoveries WHERE player_id = $1`, playerID); err != nil {
		return BootstrapResponse{}, fmt.Errorf("delete discoveries: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM hex_harvests WHERE player_id = $1`, playerID); err != nil {
		return BootstrapResponse{}, fmt.Errorf("delete harvests: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM player_relic_slots WHERE player_id = $1`, playerID); err != nil {
		return BootstrapResponse{}, fmt.Errorf("delete player relic slots: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM player_techs WHERE player_id = $1`, playerID); err != nil {
		return BootstrapResponse{}, fmt.Errorf("delete player techs: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM player_tech_research WHERE player_id = $1`, playerID); err != nil {
		return BootstrapResponse{}, fmt.Errorf("delete player tech research: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM warehouse_lockers WHERE player_id = $1`, playerID); err != nil {
		return BootstrapResponse{}, fmt.Errorf("delete warehouse lockers on reset: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE market_listings SET status = 'cancelled' WHERE seller_id = $1 AND status = 'active'`, playerID); err != nil {
		return BootstrapResponse{}, fmt.Errorf("cancel market listings on reset: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE market_buy_orders SET status = 'cancelled' WHERE buyer_id = $1 AND status = 'active'`, playerID); err != nil {
		return BootstrapResponse{}, fmt.Errorf("cancel market buy orders on reset: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM player_market_boosts WHERE player_id = $1`, playerID); err != nil {
		return BootstrapResponse{}, fmt.Errorf("delete player market boosts on reset: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM market_daily_claims WHERE player_id = $1`, playerID); err != nil {
		return BootstrapResponse{}, fmt.Errorf("delete market daily claims on reset: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE players SET battery_charge_wh = 0, last_battery_tick_at = NULL WHERE id = $1`, playerID); err != nil {
		return BootstrapResponse{}, fmt.Errorf("reset player battery: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM daily_coin_mint WHERE player_id = $1`, playerID); err != nil {
		return BootstrapResponse{}, fmt.Errorf("clear daily coin mint on reset: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM finding_claims WHERE player_id = $1`, playerID); err != nil {
		return BootstrapResponse{}, fmt.Errorf("delete finding claims: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE findings SET claimed_by = NULL, claimed_at = NULL WHERE claimed_by = $1`, playerID); err != nil {
		return BootstrapResponse{}, fmt.Errorf("release exclusive findings: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE hexes
		SET first_discovered_by = NULL, first_discovered_at = NULL
		WHERE first_discovered_by = $1
		  AND NOT EXISTS (SELECT 1 FROM hex_discoveries hd WHERE hd.h3_index = hexes.h3_index)
	`, playerID); err != nil {
		return BootstrapResponse{}, fmt.Errorf("clear first discoveries: %w", err)
	}

	// Capture granary_food_fed across ALL faction structures (including Home Huts) before deletions.
	var playerGranaryFed, otherGranaryFed int
	if err := tx.QueryRow(ctx, `
		SELECT
			COALESCE(SUM(CASE WHEN ss.player_id = $2 THEN ss.granary_food_fed ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN ss.player_id <> $2 THEN ss.granary_food_fed ELSE 0 END), 0)
		FROM structure_shares ss
		JOIN structures st ON st.id = ss.structure_id
		WHERE st.faction_id = $1
	`, factionID, playerID).Scan(&playerGranaryFed, &otherGranaryFed); err != nil {
		return BootstrapResponse{}, fmt.Errorf("sum granary shares for reset: %w", err)
	}

	// Always remove the resetting player's personal Home Hut.
	if _, err := tx.Exec(ctx, `DELETE FROM structures WHERE builder_id = $1 AND kind = 'hut'`, playerID); err != nil {
		return BootstrapResponse{}, fmt.Errorf("delete player home hut: %w", err)
	}

	structIDs := make([]string, 0, len(factionStructs))
	for _, st := range factionStructs {
		if st.Kind != "hut" {
			structIDs = append(structIDs, st.ID)
		}
	}
	var surviving []domain.StructureDTO
	if len(structIDs) > 0 {
		shareRows, err := tx.Query(ctx, `
			SELECT ss.structure_id::text, ss.player_id::text, p.username,
			       ss.wood, ss.stone, ss.food, ss.granary_food_fed, ss.updated_at
			FROM structure_shares ss
			JOIN players p ON p.id = ss.player_id
			WHERE ss.structure_id = ANY($1)
			FOR UPDATE OF ss
		`, structIDs)
		if err != nil {
			return BootstrapResponse{}, fmt.Errorf("lock structure shares for reset: %w", err)
		}
		type shareCounts struct {
			playerRes domain.Resources
			hasPlayer bool
			otherCnt  int
			records   []ShareRecord
		}
		byStruct := make(map[string]*shareCounts)
		for shareRows.Next() {
			var r ShareRecord
			if err := shareRows.Scan(&r.StructureID, &r.PlayerID, &r.Username, &r.Wood, &r.Stone, &r.Food, &r.GranaryFoodFed, &r.UpdatedAt); err != nil {
				shareRows.Close()
				return BootstrapResponse{}, err
			}
			sc := byStruct[r.StructureID]
			if sc == nil {
				sc = &shareCounts{}
				byStruct[r.StructureID] = sc
			}
			sc.records = append(sc.records, r)
			if r.PlayerID == playerID {
				sc.playerRes = domain.Resources{Wood: r.Wood, Stone: r.Stone, Food: r.Food}
				sc.hasPlayer = true
			} else if r.Wood+r.Stone+r.Food+r.GranaryFoodFed > 0 {
				sc.otherCnt++
			}
		}
		shareRows.Close()
		if err := shareRows.Err(); err != nil {
			return BootstrapResponse{}, err
		}

		if _, err := tx.Exec(ctx, `DELETE FROM structure_shares WHERE player_id = $1`, playerID); err != nil {
			return BootstrapResponse{}, fmt.Errorf("delete player structure shares: %w", err)
		}

		var decayedOutposts []string
		for i := range factionStructs {
			st := factionStructs[i]
			if st.Kind == "hut" {
				if st.BuilderID != playerID {
					surviving = append(surviving, st)
				}
				continue
			}
			sc := byStruct[st.ID]
			hasOthers := sc != nil && sc.otherCnt > 0

			// Solo Markets are always removed on reset (after refunding any other players' escrowed listings)
			// so they cannot regress to an unchartered wood/stone blueprint bypassing the 50-Coin charter.
			if st.Kind == "market" {
				if !hasOthers {
					if err := refundMarketListingsForRemoval(ctx, tx, st.ID, playerID); err != nil {
						return BootstrapResponse{}, err
					}
					if _, err := tx.Exec(ctx, `DELETE FROM structures WHERE id = $1`, st.ID); err != nil {
						return BootstrapResponse{}, fmt.Errorf("delete solo market on reset: %w", err)
					}
					continue
				}
				// Shared Market stays active while teammates hold shares/Stewardship; transfer builder_id if needed.
				if st.BuilderID == playerID {
					if nextBuilder, ok := PickReplacementBuilder(sc.records, playerID); ok {
						if _, err := tx.Exec(ctx, `UPDATE structures SET builder_id = $1 WHERE id = $2`, nextBuilder, st.ID); err != nil {
							return BootstrapResponse{}, fmt.Errorf("transfer shared market builder: %w", err)
						}
						st.BuilderID = nextBuilder
					}
				}
				surviving = append(surviving, st)
				continue
			}

			isSoloBlueprint := st.BuilderID == playerID && !hasOthers
			if req.ResetStructures && isSoloBlueprint {
				if _, err := tx.Exec(ctx, `DELETE FROM structures WHERE id = $1`, st.ID); err != nil {
					return BootstrapResponse{}, fmt.Errorf("delete unshared player structure: %w", err)
				}
				if st.Kind == "outpost" {
					decayedOutposts = append(decayedOutposts, st.H3Index)
				}
				continue
			}

			if hasOthers && st.BuilderID == playerID {
				if nextBuilder, ok := PickReplacementBuilder(sc.records, playerID); ok {
					if _, err := tx.Exec(ctx, `UPDATE structures SET builder_id = $1 WHERE id = $2`, nextBuilder, st.ID); err != nil {
						return BootstrapResponse{}, fmt.Errorf("transfer shared structure builder: %w", err)
					}
					st.BuilderID = nextBuilder
				}
			}

			if sc != nil && sc.hasPlayer {
				newProg := domain.Resources{
					Food:    max(0, st.Progress.Food-sc.playerRes.Food),
					Wood:    max(0, st.Progress.Wood-sc.playerRes.Wood),
					Stone:   max(0, st.Progress.Stone-sc.playerRes.Stone),
					Science: st.Progress.Science,
				}
				newProgRaw, err := json.Marshal(newProg)
				if err != nil {
					return BootstrapResponse{}, err
				}
				regressed := st.Status == "active" && !newProg.Meets(st.Cost)
				if regressed {
					if _, err := tx.Exec(ctx, `
						UPDATE structures
						SET status = 'under_construction',
						    progress = $1,
						    completed_at = NULL,
						    stored_food = 0,
						    last_produced_at = NULL
						WHERE id = $2
					`, newProgRaw, st.ID); err != nil {
						return BootstrapResponse{}, fmt.Errorf("regress structure on reset: %w", err)
					}
					st.Status = "under_construction"
					st.Progress = newProg
					st.CompletedAt = nil
					if st.Kind == "outpost" {
						decayedOutposts = append(decayedOutposts, st.H3Index)
					}
				} else {
					if _, err := tx.Exec(ctx, `UPDATE structures SET progress = $1 WHERE id = $2`, newProgRaw, st.ID); err != nil {
						return BootstrapResponse{}, fmt.Errorf("deduct structure progress on reset: %w", err)
					}
					st.Progress = newProg
				}
			}
			if _, err := recomputeSoleFunded(ctx, tx, st.ID, st.Kind); err != nil {
				return BootstrapResponse{}, err
			}
			surviving = append(surviving, st)
		}
		for _, outpostH3 := range decayedOutposts {
			if err := releaseOrphanedOutpostHexes(ctx, tx, factionID, outpostH3, surviving); err != nil {
				return BootstrapResponse{}, err
			}
		}
	} else {
		for _, st := range factionStructs {
			if st.Kind != "hut" || st.BuilderID != playerID {
				surviving = append(surviving, st)
			}
		}
	}

	var hasOtherActiveMembers bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM players
			WHERE faction_id = $1 AND id <> $2 AND home_structure_id IS NOT NULL
		) OR EXISTS(
			SELECT 1 FROM structure_shares ss
			JOIN structures st ON st.id = ss.structure_id
			WHERE st.faction_id = $1 AND ss.player_id <> $2
			  AND (ss.wood + ss.stone + ss.food + ss.granary_food_fed) > 0
		)
	`, factionID, playerID).Scan(&hasOtherActiveMembers); err != nil {
		return BootstrapResponse{}, fmt.Errorf("check remaining faction members on reset: %w", err)
	}
	for _, st := range surviving {
		if st.BuilderID != playerID {
			hasOtherActiveMembers = true
			break
		}
	}
	_, _, newGranaryCap := ComputeFactionMetrics(surviving)
	gRes := ComputePostResetGranary(granaryFood, playerGranaryFed, otherGranaryFed, newGranaryCap, hasOtherActiveMembers)
	switch {
	case gRes.ClearFamine:
		if _, err := tx.Exec(ctx, `
			UPDATE factions
			SET granary_food = $1, famine_started_at = NULL, last_decay_at = NULL
			WHERE id = $2
		`, gRes.GranaryFood, factionID); err != nil {
			return BootstrapResponse{}, fmt.Errorf("reset faction granary: %w", err)
		}
	case gRes.StartFamine && famineStartedAt == nil:
		if _, err := tx.Exec(ctx, `
			UPDATE factions
			SET granary_food = $1, famine_started_at = now()
			WHERE id = $2
		`, gRes.GranaryFood, factionID); err != nil {
			return BootstrapResponse{}, fmt.Errorf("start famine after reset: %w", err)
		}
	default:
		if _, err := tx.Exec(ctx, `
			UPDATE factions
			SET granary_food = $1
			WHERE id = $2
		`, gRes.GranaryFood, factionID); err != nil {
			return BootstrapResponse{}, fmt.Errorf("update granary after reset: %w", err)
		}
	}

	var prevCoins int
	if err := tx.QueryRow(ctx, `SELECT coins FROM players WHERE id = $1`, playerID).Scan(&prevCoins); err != nil {
		return BootstrapResponse{}, fmt.Errorf("read player coins for reset: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE players
		SET resources = '{"food":20,"wood":20,"stone":10,"science":0}'::jsonb,
		    coins = 100,
		    era_score = 0,
		    walked_meters = 0,
		    milestone_500m_count = 0,
		    milestone_2km_count = 0,
		    pending_science_frac = 0,
		    pending_era_frac = 0,
		    home_structure_id = NULL,
		    beacon_buff_expires_at = NULL,
		    golden_age_expires_at = NULL,
		    future_tech_rank = 0,
		    autopilot_enabled = FALSE,
		    last_h3 = NULL,
		    last_lat = NULL,
		    last_lon = NULL,
		    last_location_at = NULL,
		    last_reported_h3 = NULL,
		    last_reported_lat = NULL,
		    last_reported_lon = NULL,
		    last_reported_at = NULL,
		    verified_location_at = NULL,
		    location_revalidation_required = FALSE
		WHERE id = $1
	`, playerID); err != nil {
		return BootstrapResponse{}, fmt.Errorf("reset player profile: %w", err)
	}
	if delta := 100 - prevCoins; delta != 0 {
		if err := recordCoinLedger(ctx, tx, playerID, delta, "seed", nil); err != nil {
			return BootstrapResponse{}, fmt.Errorf("record reset coin delta: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return BootstrapResponse{}, fmt.Errorf("commit reset tx: %w", err)
	}

	return s.Bootstrap(ctx, playerID)
}

// UpdateLocation validates GPS coordinates, updates Fog of War, and returns nearby delta state.
func (s *WorldService) UpdateLocation(ctx context.Context, playerID string, req LocationRequest) (LocationResponse, error) {
	if math.IsNaN(req.Lat) || math.IsInf(req.Lat, 0) || math.IsNaN(req.Lon) || math.IsInf(req.Lon, 0) || req.Lat < -90 || req.Lat > 90 || req.Lon < -180 || req.Lon > 180 {
		return LocationResponse{}, newAppError(http.StatusBadRequest, "invalid_coordinates", "lat/lon out of range")
	}
	if math.IsNaN(req.AccuracyM) || math.IsInf(req.AccuracyM, 0) || req.AccuracyM < 0 {
		return LocationResponse{}, newAppError(http.StatusBadRequest, "invalid_accuracy", "accuracy_m must be a finite, non-negative number")
	}
	maxAccuracy := s.cfg.MaxAccuracyM
	if maxAccuracy <= 0 {
		maxAccuracy = 100
	}
	if !s.cfg.DevMode && req.AccuracyM > maxAccuracy {
		return LocationResponse{}, newAppError(http.StatusUnprocessableEntity, "low_gps_accuracy", "GPS accuracy is too coarse")
	}

	currentH3, err := geo.LatLngToCell(req.Lat, req.Lon)
	if err != nil {
		return LocationResponse{}, newAppError(http.StatusBadRequest, "invalid_coordinates", "failed to map coordinates to H3 cell")
	}

	var exists bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM hexes WHERE h3_index = $1)`, currentH3).Scan(&exists); err != nil {
		return LocationResponse{}, fmt.Errorf("check playable hex: %w", err)
	}
	if !exists {
		return LocationResponse{}, newAppError(http.StatusBadRequest, "outside_playable_area", "coordinates are outside the loaded playable map")
	}

	inRangeCells, err := geo.GridDisk(currentH3, s.cfg.InteractionRadius)
	if err != nil {
		return LocationResponse{}, fmt.Errorf("interaction disk: %w", err)
	}
	structureCells, err := geo.GridDisk(currentH3, 3)
	if err != nil {
		return LocationResponse{}, fmt.Errorf("structure disk: %w", err)
	}
	parentH3, err := geo.ParentCell(currentH3)
	if err != nil {
		return LocationResponse{}, fmt.Errorf("parent cell: %w", err)
	}
	parentDisk, err := geo.GridDisk(parentH3, 1)
	if err != nil {
		return LocationResponse{}, fmt.Errorf("parent disk: %w", err)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return LocationResponse{}, fmt.Errorf("begin location tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var prevLat, prevLon, verifiedLat, verifiedLon *float64
	var prevH3, verifiedH3 *string
	var prevAt, verifiedAt, beaconExpiresAt *time.Time
	var revalidationRequired bool
	var username, factionID, playerKin string
	var playerResRaw []byte
	var walkedMeters float64
	var m500Count, m2kmCount int
	err = tx.QueryRow(ctx, `
		SELECT username, faction_id::text, COALESCE(kin, ''), resources, walked_meters,
		       milestone_500m_count, milestone_2km_count,
		       last_reported_h3, last_reported_lat, last_reported_lon, last_reported_at,
		       last_h3, last_lat, last_lon, verified_location_at, location_revalidation_required, beacon_buff_expires_at
		FROM players
		WHERE id = $1
		FOR UPDATE
	`, playerID).Scan(
		&username, &factionID, &playerKin, &playerResRaw, &walkedMeters,
		&m500Count, &m2kmCount,
		&prevH3, &prevLat, &prevLon, &prevAt,
		&verifiedH3, &verifiedLat, &verifiedLon, &verifiedAt, &revalidationRequired, &beaconExpiresAt,
	)
	if err != nil {
		return LocationResponse{}, fmt.Errorf("lock player position: %w", err)
	}

	now := time.Now().UTC()
	previousH3 := ""
	if prevH3 != nil {
		previousH3 = *prevH3
	}
	// Once a gameplay location is verified, all later validation is anchored to
	// that trusted fix, not to a raw baseline that a stale/zero-credit report may
	// have moved. Raw GPS is still retained for diagnostics and onboarding.
	validationLat, validationLon, validationAt := prevLat, prevLon, prevAt
	validationH3 := previousH3
	hasVerifiedAnchor := verifiedH3 != nil && *verifiedH3 != "" && verifiedLat != nil && verifiedLon != nil && verifiedAt != nil
	if hasVerifiedAnchor {
		validationLat, validationLon, validationAt = verifiedLat, verifiedLon, verifiedAt
		validationH3 = *verifiedH3
	}
	movement, err := validateMovement(s.cfg, validationLat, validationLon, validationAt, validationH3, currentH3, req, now)
	if err != nil {
		return LocationResponse{}, err
	}
	// A zero-credit or stale report breaks the continuous trusted path. Until a
	// nearby fix revalidates it, even an otherwise plausible report earns nothing.
	// This also applies during onboarding: raw GPS is only a baseline, never a
	// verified gameplay anchor.
	if revalidationRequired {
		movement.accepted = false
		movement.rebaseline = true
	}
	hasReportBaseline := prevH3 != nil && prevLat != nil && prevLon != nil && prevAt != nil
	wasRevalidationRequired := revalidationRequired
	revalidated := false
	onboardingRevalidated := false
	updateRawForReanchor := false
	restoreRawToVerified := false
	if (hasVerifiedAnchor || hasReportBaseline) && movement.rebaseline {
		// Validation coordinates are the verified anchor when one exists, otherwise
		// the original onboarding baseline. A distant report never moves either
		// anchor, so a stale jump cannot be laundered through a later small walk.
		anchorDistance := geo.HaversineMeters(*validationLat, *validationLon, req.Lat, req.Lon)
		if !math.IsNaN(anchorDistance) && !math.IsInf(anchorDistance, 0) && anchorDistance <= 15 {
			revalidationRequired = false
			if hasVerifiedAnchor {
				// Revalidation refreshes trust in the existing fix, not the fix itself.
				// Only accepted movement may change verified H3/coordinates.
				revalidated = true
				restoreRawToVerified = true
			} else if !wasRevalidationRequired && req.AccuracyM <= 50 && isWithinOwnActiveHome(ctx, tx, playerID, *prevH3) {
				verifiedH3, verifiedLat, verifiedLon = prevH3, prevLat, prevLon
				revalidated = true
			} else {
				// Refresh only the onboarding baseline clock. Its coordinates remain
				// fixed until credible movement; gameplay location is still unverified.
				onboardingRevalidated = true
			}
		} else if hasVerifiedAnchor && req.AccuracyM <= 50 && isWithinOwnActiveHome(ctx, tx, playerID, *verifiedH3) && isWithinOwnActiveHome(ctx, tx, playerID, currentH3) {
			// Normal indoor GPS drift (16–45m) while both the trusted anchor and
			// current accurate fix remain inside k <= 1 of the player's own active
			// Home Hut refreshes trust without moving the anchor or granting rewards.
			revalidationRequired = false
			revalidated = true
			restoreRawToVerified = true
		} else if !hasVerifiedAnchor && hasReportBaseline && req.AccuracyM <= 50 && isWithinOwnActiveHome(ctx, tx, playerID, *prevH3) && isWithinOwnActiveHome(ctx, tx, playerID, currentH3) {
			// Unverified players who already own an active Home Hut (e.g. legacy
			// pre-migration baselines flagged for revalidation) verify at their
			// pinned Home baseline without moving coordinates or earning rewards.
			verifiedH3, verifiedLat, verifiedLon = prevH3, prevLat, prevLon
			revalidationRequired = false
			revalidated = true
		} else if hasVerifiedAnchor && req.AccuracyM <= 50 && hasReportBaseline {
			// Already-verified players after a stale gap or drive auto-reanchor on
			// two consecutive accurate walking fixes (>= 4s apart, 15m+, <= 7.0 m/s)
			// or two consecutive accurate fixes back inside their own active Home Hut
			// (k <= 1, <= 50m apart, >= 4s) without crediting distance or rewards for
			// the skipped gap. Sub-15m walking fixes preserve the raw start baseline
			// so slow walkers accumulate distance cleanly across ticks.
			rawDist := geo.HaversineMeters(*prevLat, *prevLon, req.Lat, req.Lon)
			rawElapsed := now.Sub(*prevAt).Seconds()
			homeReturn := isWithinOwnActiveHome(ctx, tx, playerID, currentH3) &&
				isWithinOwnActiveHome(ctx, tx, playerID, *prevH3) &&
				rawElapsed >= 4.0 && rawElapsed <= maxLocationReportGap.Seconds() &&
				rawDist <= 50.0
			walkReanchor := rawElapsed >= 4.0 && rawElapsed <= maxLocationReportGap.Seconds() &&
				rawDist >= 15.0 && rawDist <= maxCredibleMovementSpeedMPS*rawElapsed+gpsJitterGraceM &&
				rawDist/rawElapsed <= 7.0
			if homeReturn || walkReanchor {
				verifiedH3, verifiedLat, verifiedLon = &currentH3, &req.Lat, &req.Lon
				revalidationRequired = false
				revalidated = true
				updateRawForReanchor = true
			} else if rawElapsed > maxLocationReportGap.Seconds() ||
				(rawElapsed > 0 && rawDist/rawElapsed > 7.0) ||
				rawDist > maxCredibleMovementSpeedMPS*rawElapsed+gpsJitterGraceM {
				// Reset raw baseline only when stale or at driving/impossible speed.
				revalidationRequired = true
				updateRawForReanchor = true
			} else {
				// Keep the raw start point fixed so slow walking (< 15m per fix)
				// accumulates toward the 15m re-anchor threshold.
				revalidationRequired = true
			}
		} else {
			revalidationRequired = true
		}
		movement.accepted = false
	}
	// Stationary confirmation: an accurate fix within 15m and <=30s of an
	// unflagged anchor proves presence without moving it or granting rewards.
	// For unverified players, this is restricted to their own active Home Hut
	// (k <= 1) so onboarding players still require real walking outdoors.
	if !revalidationRequired && !movement.accepted && !movement.rebaseline &&
		req.AccuracyM <= 50 && movement.distanceM < 15 {
		if hasVerifiedAnchor {
			revalidated = true
		} else if hasReportBaseline && isWithinOwnActiveHome(ctx, tx, playerID, *prevH3) {
			verifiedH3, verifiedLat, verifiedLon = prevH3, prevLat, prevLon
			revalidated = true
		}
	}
	buffs, _, err := loadPlayerActiveBuffs(ctx, tx, playerID, beaconExpiresAt, now)
	if err != nil {
		return LocationResponse{}, err
	}
	techBonuses, err := loadPlayerTechBonuses(ctx, tx, playerID, now)
	if err != nil {
		return LocationResponse{}, err
	}

	// A report that earns no walking/cycling credit is not accepted gameplay
	// movement. Require revalidation without revealing tiles or verifying location.
	// This covers driving, coarse fixes, and jumps beyond the per-report cap.
	if movement.accepted {
		credited := CreditedWalkDistanceWithCap(movement.distanceM, movement.elapsedSeconds, req.AccuracyM, 7.0+buffs.CyclingCapBonus+techBonuses.CyclingCapBonus)
		if credited <= 0 {
			movement.accepted = false
			movement.rebaseline = true
			revalidationRequired = true
			if hasVerifiedAnchor && req.AccuracyM <= 50 {
				updateRawForReanchor = true
			}
		}
	}

	visibleCells, err := geo.GridDisk(currentH3, s.cfg.VisionRadius+buffs.FogRadiusBonus+techBonuses.FogRadiusBonus)
	if err != nil {
		return LocationResponse{}, fmt.Errorf("grid disk: %w", err)
	}

	// Unaccepted reports cannot reveal new tiles, findings, structures, players,
	// or events. Existing verified state remains safe to return.
	responseH3 := ""
	responseInRange := []string{}
	responseStructureCells := []string{}
	responseParentDisk := []string{}
	responseVisibleCells := []string{}
	if movement.accepted {
		responseH3 = currentH3
		responseInRange = inRangeCells
		responseStructureCells = structureCells
		responseParentDisk = parentDisk
		responseVisibleCells = visibleCells
	} else if verifiedH3 != nil && *verifiedH3 != "" && (revalidated || verifiedLocationFreshAt(verifiedAt, revalidationRequired, now)) {
		// A reward-free nearby report proves presence at the old anchor; it does
		// not move that anchor or authorize a new interaction disk.
		responseH3 = *verifiedH3
		responseInRange, err = geo.GridDisk(responseH3, s.cfg.InteractionRadius)
		if err != nil {
			return LocationResponse{}, fmt.Errorf("verified interaction disk: %w", err)
		}
	}

	// Inspect active faction Home Huts (MVCC read) for Lv.2 Neighborhood Stride & Lv.4 Wayfarer's Beacon.
	hutRows, err := tx.Query(ctx, `
		SELECT builder_id::text, h3_index, level
		FROM structures
		WHERE faction_id = $1 AND kind = 'hut' AND status = 'active'
	`, factionID)
	if err != nil {
		return LocationResponse{}, fmt.Errorf("query faction home huts: %w", err)
	}
	var ownHomeH3 string
	var ownHomeLevel int
	beaconActivated := false
	beaconDuration := BeaconBuffDuration
	for hutRows.Next() {
		var bID, hH3 string
		var hLvl int
		if err := hutRows.Scan(&bID, &hH3, &hLvl); err != nil {
			hutRows.Close()
			return LocationResponse{}, err
		}
		if bID == playerID {
			ownHomeH3 = hH3
			ownHomeLevel = hLvl
			continue
		}
		if movement.accepted && hLvl >= 4 {
			if d, dErr := geo.GridDistance(currentH3, hH3); dErr == nil && d <= BeaconRangeHexes {
				beaconActivated = true
				if hLvl >= 6 {
					beaconDuration = StarlightBeaconDuration
				}
			}
		}
	}
	hutRows.Close()
	if err := hutRows.Err(); err != nil {
		return LocationResponse{}, err
	}

	beaconActive := buffs.BeaconActive || beaconActivated
	var newBeaconExpiresAt *time.Time
	if beaconActivated {
		targetExp := now.Add(beaconDuration)
		if beaconExpiresAt != nil && beaconExpiresAt.After(targetExp) {
			exp := *beaconExpiresAt
			newBeaconExpiresAt = &exp
		} else {
			newBeaconExpiresAt = &targetExp
		}
		if _, err := tx.Exec(ctx, `
			UPDATE hex_discoveries
			SET last_visited_at = now()
			WHERE player_id = $1
		`, playerID); err != nil {
			return LocationResponse{}, fmt.Errorf("refresh shroud from wayfarer beacon: %w", err)
		}
	} else {
		newBeaconExpiresAt = beaconExpiresAt
	}

	var playerRes domain.Resources
	if err := json.Unmarshal(playerResRaw, &playerRes); err != nil {
		return LocationResponse{}, err
	}

	var distanceGained float64
	if movement.accepted {
		distanceGained = CreditedWalkDistanceWithCap(movement.distanceM, movement.elapsedSeconds, req.AccuracyM, 7.0+buffs.CyclingCapBonus+techBonuses.CyclingCapBonus)
		if distanceGained > 0 {
			distanceGained = ApplyKinWalkDistance(distanceGained, playerKin)
		}
		if distanceGained > 0 && techBonuses.DistanceCreditPct > 0 {
			distanceGained *= 1.0 + float64(techBonuses.DistanceCreditPct)/100.0
		}
		if distanceGained > 0 && buffs.WalkDistancePct > 0 {
			distanceGained *= 1.0 + float64(buffs.WalkDistancePct)/100.0
		}
		if distanceGained > 0 && ownHomeLevel >= 2 && ownHomeH3 != "" {
			strideRange := HomeStrideRangeHex
			if ownHomeLevel >= 5 {
				strideRange = HomeStrideRangeHexLv5
			}
			if d, dErr := geo.GridDistance(currentH3, ownHomeH3); dErr == nil && d <= strideRange {
				distanceGained *= 1.25
			}
		}
	}

	newWalked := walkedMeters
	new500, new2km := m500Count, m2kmCount
	var msReward domain.Resources
	msEra := 0
	unlockedLabels := []string{}
	expeditionCoins := 0
	if movement.accepted {
		newWalked = walkedMeters + distanceGained
		_, streakPct, streakErr := recordWalkEngagementTx(ctx, tx, playerID, factionID, distanceGained, now)
		if streakErr != nil {
			return LocationResponse{}, fmt.Errorf("record walk engagement: %w", streakErr)
		}
		if _, tErr := advanceExpeditionTrailTx(ctx, tx, playerID, username, currentH3, now); tErr != nil {
			return LocationResponse{}, fmt.Errorf("advance expedition trail: %w", tErr)
		}
		new500, new2km, msReward, msEra, unlockedLabels = EvaluateDistanceMilestonesWithBonus(newWalked, m500Count, m2kmCount, buffs.ExpeditionScienceBonus)
		if streakPct > 0 && msReward.HasPositive() {
			msReward = ApplyPercentBonus(msReward, streakPct)
		}
		msEra = ApplyBeaconEraBonus(msEra, beaconActive)
		if techBonuses.GoldenAgeActive && msEra > 0 {
			msEra = applyPctBonus(msEra, 30)
		}
		if new2km > m2kmCount {
			econCfg, cfgErr := LoadEconomyConfig(ctx, tx)
			if cfgErr != nil {
				return LocationResponse{}, cfgErr
			}
			expeditionCoins = (new2km - m2kmCount) * econCfg.ExpeditionCoinReward
		}
	}
	updatedRes := playerRes.Add(msReward)
	updatedResRaw, err := json.Marshal(updatedRes)
	if err != nil {
		return LocationResponse{}, err
	}

	if movement.accepted {
		verifiedH3, verifiedLat, verifiedLon = &currentH3, &req.Lat, &req.Lon
		revalidationRequired = false
	}
	verifyLocation := movement.accepted || revalidated
	// Only accepted movement, a first report, or a verified-player re-anchor
	// candidate may advance raw baseline coordinates. Ordinary near-anchor
	// revalidation refreshes its clock and restores raw coords to the verified anchor.
	advanceReportBaseline := movement.accepted || (!hasReportBaseline && !hasVerifiedAnchor) || updateRawForReanchor
	refreshReportBaselineAt := advanceReportBaseline || ((revalidated || onboardingRevalidated) && hasReportBaseline)
	if _, err := tx.Exec(ctx, `
		UPDATE players
		SET last_reported_h3 = CASE WHEN $16 THEN $1 WHEN $20 THEN $4 ELSE last_reported_h3 END,
		    last_reported_lat = CASE WHEN $16 THEN $2 WHEN $20 THEN $5 ELSE last_reported_lat END,
		    last_reported_lon = CASE WHEN $16 THEN $3 WHEN $20 THEN $6 ELSE last_reported_lon END,
		    last_reported_at = CASE WHEN $19 THEN $18 ELSE last_reported_at END,
		    last_h3 = $4, last_lat = $5, last_lon = $6,
		    last_location_at = CASE WHEN $12 THEN $18 ELSE last_location_at END,
		    verified_location_at = CASE WHEN $12 THEN $18 ELSE verified_location_at END,
		    walked_meters = $7, milestone_500m_count = $8, milestone_2km_count = $9,
		    resources = $10, era_score = era_score + $11, coins = coins + $13, beacon_buff_expires_at = $14,
		    location_revalidation_required = $17
		WHERE id = $15
	`, currentH3, req.Lat, req.Lon, verifiedH3, verifiedLat, verifiedLon,
		newWalked, new500, new2km, updatedResRaw, msEra, verifyLocation,
		expeditionCoins, newBeaconExpiresAt, playerID, advanceReportBaseline, revalidationRequired, now, refreshReportBaselineAt, restoreRawToVerified); err != nil {
		return LocationResponse{}, fmt.Errorf("update player location: %w", err)
	}
	if expeditionCoins > 0 {
		if err := recordCoinLedger(ctx, tx, playerID, expeditionCoins, "expedition", nil); err != nil {
			return LocationResponse{}, fmt.Errorf("record expedition coin ledger: %w", err)
		}
	}

	var eventsToPublish []eventbus.Event
	if movement.accepted && len(unlockedLabels) > 0 {
		ev, err := insertRegionEvent(ctx, tx, parentH3, "MilestoneReached", map[string]any{
			"player_id":     playerID,
			"username":      username,
			"milestones":    unlockedLabels,
			"walked_meters": math.Round(newWalked),
		})
		if err != nil {
			return LocationResponse{}, err
		}
		eventsToPublish = append(eventsToPublish, ev)
	}

	newlyDiscovered := []string{}
	if movement.accepted {
		discRows, err := tx.Query(ctx, `
		INSERT INTO hex_discoveries (player_id, h3_index, last_visited_at)
		SELECT $1, h.h3_index, now()
		FROM hexes h
		WHERE h.h3_index = ANY($2)
		ON CONFLICT (player_id, h3_index) DO UPDATE
		SET last_visited_at = now()
		RETURNING h3_index, (xmax = 0) AS is_new
	`, playerID, visibleCells)
		if err != nil {
			return LocationResponse{}, fmt.Errorf("insert hex discoveries: %w", err)
		}
		for discRows.Next() {
			var h3Idx string
			var isNew bool
			if err := discRows.Scan(&h3Idx, &isNew); err != nil {
				discRows.Close()
				return LocationResponse{}, err
			}
			if isNew {
				newlyDiscovered = append(newlyDiscovered, h3Idx)
			}
		}
		discRows.Close()
		if err := discRows.Err(); err != nil {
			return LocationResponse{}, err
		}

		if len(newlyDiscovered) > 0 {
			firstRows, err := tx.Query(ctx, `
			UPDATE hexes
			SET first_discovered_by = $1, first_discovered_at = now()
			WHERE h3_index = ANY($2) AND first_discovered_by IS NULL
			RETURNING h3_index, parent_h3
		`, playerID, newlyDiscovered)
			if err != nil {
				return LocationResponse{}, fmt.Errorf("update first discoveries: %w", err)
			}

			type firstDisc struct {
				h3Idx    string
				parentH3 string
			}
			var firstList []firstDisc
			for firstRows.Next() {
				var fd firstDisc
				if err := firstRows.Scan(&fd.h3Idx, &fd.parentH3); err != nil {
					firstRows.Close()
					return LocationResponse{}, err
				}
				firstList = append(firstList, fd)
			}
			firstRows.Close()
			if err := firstRows.Err(); err != nil {
				return LocationResponse{}, err
			}

			if len(firstList) > 0 {
				eraBonus := ApplyBeaconEraBonus(len(firstList)*5, beaconActive)
				scienceBonus := ApplyKinFirstHexScience(len(firstList)*(2+buffs.FirstDiscoveryScience), playerKin)
				if buffs.ScienceBoostPct > 0 && scienceBonus > 0 {
					scienceBonus = applyPctBonus(scienceBonus, buffs.ScienceBoostPct)
				}
				if _, err := tx.Exec(ctx, `
				UPDATE players
				SET era_score = era_score + $1,
				    resources = jsonb_set(
				        resources,
				        '{science}',
				        to_jsonb(COALESCE((resources->>'science')::int, 0) + $2)
				    )
				WHERE id = $3
			`, eraBonus, scienceBonus, playerID); err != nil {
					return LocationResponse{}, fmt.Errorf("award discovery bonus: %w", err)
				}
				for _, fd := range firstList {
					ev, err := insertRegionEvent(ctx, tx, fd.parentH3, "HexFirstDiscovered", map[string]any{
						"h3_index":  fd.h3Idx,
						"player_id": playerID,
						"username":  username,
					})
					if err != nil {
						return LocationResponse{}, err
					}
					eventsToPublish = append(eventsToPublish, ev)
				}
			}
		}
	}

	// Grant after both milestone and discovery updates so no later inventory write can overwrite Era rewards.
	techCompletedTitle := ""
	tavernVisitMsg := ""
	if movement.accepted {
		tMsg, tCoins, _, tEvs, tErr := processTavernVisitsTx(ctx, tx, playerID, username, factionID, currentH3, now)
		if tErr != nil {
			return LocationResponse{}, fmt.Errorf("process tavern visits: %w", tErr)
		}
		tavernVisitMsg = tMsg
		expeditionCoins += tCoins
		eventsToPublish = append(eventsToPublish, tEvs...)
		if distanceGained > 0 {
			researchDist := distanceGained
			if buffs.TechWalkPct > 0 {
				researchDist *= 1.0 + float64(buffs.TechWalkPct)/100.0
			}
			if doneTitle, doneEv, rErr := advanceActiveTechResearchTx(ctx, tx, playerID, username, researchDist, now); rErr != nil {
				return LocationResponse{}, rErr
			} else if doneTitle != "" {
				techCompletedTitle = doneTitle
				if doneEv != nil {
					eventsToPublish = append(eventsToPublish, *doneEv)
				}
			}
		}
		if _, err := grantEraRewards(ctx, tx, playerID); err != nil {
			return LocationResponse{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return LocationResponse{}, fmt.Errorf("commit location tx: %w", err)
	}

	for _, ev := range eventsToPublish {
		s.bus.Publish(ctx, ev)
	}

	player, err := loadPlayerProfile(ctx, s.pool, playerID)
	if err != nil {
		return LocationResponse{}, err
	}

	terrRes, allFactionStructs, terrDTO, err := loadPlayerTerritory(ctx, s.pool, playerID, player.FactionID, player.HomeStructureID, false)
	if err != nil {
		return LocationResponse{}, err
	}
	authorizedCells, err := loadVisibleWorldCells(ctx, s.pool, playerID, allFactionStructs, terrRes.ConnectedIDs, 72+buffs.ShroudMemoryHours+techBonuses.ShroudExtraHours)
	if err != nil {
		return LocationResponse{}, err
	}

	var autopilotSummary *AutopilotSummary
	if movement.accepted && player.AutopilotEnabled && responseH3 != "" {
		var autoEvents []eventbus.Event
		autopilotSummary, autoEvents = s.runAutopilotSweep(ctx, playerID, responseH3, authorizedCells, now)
		for _, aev := range autoEvents {
			s.bus.Publish(ctx, aev)
		}
		if autopilotSummary != nil {
			if refreshed, rErr := loadPlayerProfile(ctx, s.pool, playerID); rErr == nil {
				player = refreshed
			}
		}
	}
	authorizedList := visibleCellList(authorizedCells)
	responseDetailCells := responseVisibleCells
	visibleStructures, visibleTerritory := filterVisibleTerritory(allFactionStructs, terrDTO, authorizedCells)
	var inTerritorySet map[string]struct{}
	if !movement.accepted {
		// Rejected reports never poll new world deltas. Already authorized
		// territory remains unchanged; bootstrap handles visibility expiry.
		responseDetailCells = []string{}
		responseStructureCells = []string{}
		responseParentDisk = []string{}
		visibleStructures = []domain.StructureDTO{}
		visibleTerritory = domain.TerritoryDTO{Zones: []domain.TerritoryZoneDTO{}}
	} else {
		var clipErr error
		inTerritorySet, clipErr = clipVisibleTerritoryBoundary(ctx, s.pool, terrDTO.Zones, visibleStructures, &visibleTerritory, authorizedCells)
		if clipErr != nil {
			return LocationResponse{}, clipErr
		}
		for i := range visibleStructures {
			_, ok := inTerritorySet[visibleStructures[i].H3Index]
			visibleStructures[i].InTerritory = ok
		}
	}

	hexRows, err := s.pool.Query(ctx, `
		SELECT h.h3_index, h.parent_h3, h.region_id, h.terrain_type, h.base_yields, h.resource_node,
		       h.owner_faction_id::text, h.first_discovered_by::text, h.center_lat, h.center_lon,
		       CASE WHEN h.h3_index = ANY($3) THEN 'active' ELSE 'shrouded' END AS visibility,
		       CASE
		           WHEN hh.last_harvested_at IS NOT NULL AND hh.last_harvested_at + interval '6 hours' > now()
		           THEN hh.last_harvested_at + interval '6 hours'
		           ELSE NULL
		       END AS next_harvest_at,
		       h.is_frontier,
		       h.is_commercial
		FROM hexes h
		LEFT JOIN hex_harvests hh ON hh.h3_index = h.h3_index AND hh.player_id = $2
		WHERE h.h3_index = ANY($1)
	`, responseDetailCells, playerID, authorizedList)
	if err != nil {
		return LocationResponse{}, fmt.Errorf("query visible hexes: %w", err)
	}
	defer hexRows.Close()

	hexes, err := scanHexRows(hexRows)
	if err != nil {
		return LocationResponse{}, err
	}

	for i := range hexes {
		_, ok := inTerritorySet[hexes[i].H3Index]
		hexes[i].InTerritory = ok
	}
	if err := annotateHexMarketEligibility(ctx, s.pool, hexes, authorizedCells); err != nil {
		return LocationResponse{}, err
	}
	redactShroudedHexes(hexes)
	maskLockedCoalHexes(hexes, playerHasCoalUnlocked(player.EraProgress.Era, player.UnlockedTechs, player.Resources.Coal))

	activeResponseCells := intersectVisibleCells(responseDetailCells, authorizedCells)
	findings, err := s.queryClaimableFindings(ctx, playerID, activeResponseCells)
	if err != nil {
		return LocationResponse{}, err
	}
	wanderingSpawns, err := queryVisibleWanderingSpawns(ctx, s.pool, playerID, authorizedCells)
	if err != nil {
		return LocationResponse{}, err
	}
	activeTrail, err := loadActiveTrail(ctx, s.pool, playerID, now)
	if err != nil {
		return LocationResponse{}, err
	}
	activeStorms, err := queryVisiblePolderStorms(ctx, s.pool, player.FactionID, authorizedCells)
	if err != nil {
		return LocationResponse{}, err
	}

	nearbyCellSet := make(map[string]struct{}, len(responseStructureCells))
	for _, c := range responseStructureCells {
		nearbyCellSet[c] = struct{}{}
	}
	structures := make([]domain.StructureDTO, 0)
	for _, st := range visibleStructures {
		if _, ok := nearbyCellSet[st.H3Index]; ok {
			structures = append(structures, st)
		}
	}

	nearbyPlayers, err := s.queryNearbyPlayers(ctx, playerID, responseParentDisk, authorizedList)
	if err != nil {
		return LocationResponse{}, err
	}

	events, err := s.queryRegionEvents(ctx, playerID, responseParentDisk, req.SinceSeq, authorizedCells)
	if err != nil {
		return LocationResponse{}, err
	}

	latestSeq := regionEventCursor(req.SinceSeq, events)

	factionEconomy, err := LoadFactionEconomy(ctx, s.pool, player.FactionID, allFactionStructs)
	if err != nil {
		return LocationResponse{}, err
	}
	if err := attachStructureShares(ctx, s.pool, playerID, structures); err != nil {
		return LocationResponse{}, err
	}
	if err := populateWarehouseLockers(ctx, s.pool, playerID, structures); err != nil {
		return LocationResponse{}, err
	}
	if err := populateStructureExtras(ctx, s.pool, structures); err != nil {
		return LocationResponse{}, err
	}
	annotateStructuresPower(ctx, s.pool, factionID, structures, time.Now().UTC())
	annotateStructuresInHomeRange(playerID, structures)

	var locHomePlaceH3 []string
	if !terrRes.HasHome && responseH3 != "" {
		if disk, dErr := geo.GridDisk(responseH3, HomePlaceMaxRingK); dErr == nil {
			locHomePlaceH3 = disk
		}
	}
	player.CanSubmitFeedback = s.cfg.IsFeedbackAllowed(player.Username)

	return LocationResponse{
		Player:             player,
		CurrentH3:          responseH3,
		InRangeH3:          responseInRange,
		HomePlaceH3:        locHomePlaceH3,
		NewlyDiscoveredH3:  newlyDiscovered,
		DistanceGainedM:    distanceGained,
		MilestonesUnlocked: unlockedLabels,
		CoinsGained:        expeditionCoins,
		TavernVisitMessage: tavernVisitMsg,
		BeaconActivated:     beaconActivated,
		MovementAccepted:    movement.accepted,
		LocationRevalidated: revalidated,
		TechCompletedTitle:  techCompletedTitle,
		Autopilot:           autopilotSummary,
		Hexes:              hexes,
		Findings:           findings,
		WanderingSpawns:    wanderingSpawns,
		ActiveTrail:        activeTrail,
		ActiveStorms:       activeStorms,
		Structures:         structures,
		Territory:          visibleTerritory,
		FactionEconomy:     factionEconomy,
		NearbyPlayers:      nearbyPlayers,
		Events:             events,
		LatestSeq:          latestSeq,
	}, nil
}

// RollFishingCatch returns randomized canal fishing catch yields, era bonus, title, and banner message.
func RollFishingCatch(roll float64) (domain.Resources, int, string, string) {
	switch {
	case roll < 0.15:
		return domain.Resources{Food: 1}, 1, "Old Leather Boot", "Reeled in a soggy boot and a tiny minnow! (+1 Food, +1 Era)"
	case roll < 0.55:
		return domain.Resources{Food: 4}, 2, "Canal Perch", "Caught a fresh canal perch! (+4 Food, +2 Era)"
	case roll < 0.80:
		return domain.Resources{Food: 7}, 3, "Big Dutch Pike", "Great catch! Reeled in a hefty Dutch pike! (+7 Food, +3 Era)"
	case roll < 0.93:
		return domain.Resources{Food: 3, Wood: 4, Stone: 2}, 4, "Sunken Driftwood & Stones", "Lucky haul! Fished up drifted timber and river stones! (+3 Food, +4 Wood, +2 Stone, +4 Era)"
	default:
		return domain.Resources{Food: 8, Science: 5}, 8, "Golden Koi & Canal Relic", "JACKPOT! Shimmering golden koi & a sunken trinket! (+8 Food, +5 Science, +8 Era)"
	}
}

func nodeDisplayName(node string) string {
	switch node {
	case "tree_oak":
		return "Oak Grove"
	case "tree_pine":
		return "Pine Thicket"
	case "rock_boulder":
		return "Stone Outcrop"
	case "rock_quarry":
		return "Limestone Quarry"
	case "ore_coal":
		return "Coal Seam"
	case "food_wheat":
		return "Golden Wheat Field"
	case "food_cow":
		return "Dairy Pasture"
	case "food_berries":
		return "Berry Thicket"
	case "food_fish":
		return "Canal Fishing Spot"
	case "civic_study":
		return "Civic Study Spot"
	default:
		return "Resource Node"
	}
}

// HarvestHex awards a nearby harvestable resource node's yields once every 6 hours per player.
func (s *WorldService) HarvestHex(ctx context.Context, playerID, h3Index string) (HarvestHexResponse, error) {
	const harvestCooldown = 6 * time.Hour

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return HarvestHexResponse{}, fmt.Errorf("begin harvest tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var factionID, playerKin string
	var homeStructureID, lastH3 *string
	var beaconExpiresAt *time.Time
	var playerResRaw []byte
	var eraScore int
	var hasSteamTech bool
	err = tx.QueryRow(ctx, `
		SELECT faction_id::text, COALESCE(kin, ''), home_structure_id::text,
		       CASE WHEN `+freshVerifiedLocationSQL+` THEN last_h3 ELSE NULL END,
		       beacon_buff_expires_at, resources, era_score,
		       EXISTS (SELECT 1 FROM player_techs WHERE player_id = $1 AND tech_id = 'steam_workshops')
		FROM players
		WHERE id = $1
		FOR UPDATE
	`, playerID).Scan(&factionID, &playerKin, &homeStructureID, &lastH3, &beaconExpiresAt, &playerResRaw, &eraScore, &hasSteamTech)
	if err != nil {
		return HarvestHexResponse{}, fmt.Errorf("lock player: %w", err)
	}
	if lastH3 == nil || *lastH3 == "" {
		return HarvestHexResponse{}, newAppError(http.StatusBadRequest, "location_required", "report your location before harvesting hexes")
	}

	dist, err := geo.GridDistance(*lastH3, h3Index)
	if err != nil {
		return HarvestHexResponse{}, newAppError(http.StatusBadRequest, "invalid_h3", "invalid h3_index")
	}
	if dist > s.cfg.InteractionRadius {
		return HarvestHexResponse{}, newAppError(http.StatusForbidden, "too_far", "move closer to harvest this hex")
	}
	if err := authorizeVisibleCellAction(ctx, tx, playerID, h3Index); err != nil {
		return HarvestHexResponse{}, err
	}

	var terrainType string
	var yieldsRaw []byte
	var resourceNode *string
	err = tx.QueryRow(ctx, `
		SELECT terrain_type, base_yields, resource_node
		FROM hexes
		WHERE h3_index = $1
	`, h3Index).Scan(&terrainType, &yieldsRaw, &resourceNode)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return HarvestHexResponse{}, newAppError(http.StatusNotFound, "hex_not_found", "target hex does not exist")
		}
		return HarvestHexResponse{}, fmt.Errorf("load hex: %w", err)
	}
	if resourceNode == nil || *resourceNode == "" {
		return HarvestHexResponse{}, newAppError(http.StatusBadRequest, "not_harvestable", "this hex has no harvestable resource node")
	}

	var yields domain.Resources
	if err := json.Unmarshal(yieldsRaw, &yields); err != nil {
		return HarvestHexResponse{}, err
	}
	var playerRes domain.Resources
	if err := json.Unmarshal(playerResRaw, &playerRes); err != nil {
		return HarvestHexResponse{}, err
	}
	if *resourceNode == "ore_coal" {
		coalTechs := []string(nil)
		if hasSteamTech {
			coalTechs = []string{"steam_workshops"}
		}
		if !playerHasCoalUnlocked(BuildEraProgress(eraScore).Era, coalTechs, playerRes.Coal) {
			return HarvestHexResponse{}, newAppError(http.StatusForbidden, "tech_required", "reach Era V (Sovereign) or unlock Steam Workshops to mine Coal Seams")
		}
	}

	nowHarvest := time.Now().UTC()
	buffs, _, err := loadPlayerActiveBuffs(ctx, tx, playerID, beaconExpiresAt, nowHarvest)
	if err != nil {
		return HarvestHexResponse{}, err
	}
	effectiveCooldown := harvestCooldown - time.Duration(buffs.NodeCooldownMins)*time.Minute
	if effectiveCooldown < time.Hour {
		effectiveCooldown = time.Hour
	}

	var lastHarvested time.Time
	err = tx.QueryRow(ctx, `
		SELECT last_harvested_at
		FROM hex_harvests
		WHERE player_id = $1 AND h3_index = $2
	`, playerID, h3Index).Scan(&lastHarvested)
	if err == nil {
		nextAllowed := lastHarvested.Add(effectiveCooldown)
		if nowHarvest.Before(nextAllowed) {
			minsLeft := int(math.Ceil(nextAllowed.Sub(nowHarvest).Minutes()))
			return HarvestHexResponse{}, newAppError(
				http.StatusTooManyRequests,
				"harvest_cooldown",
				fmt.Sprintf("hex already harvested; ready in %d min", minsLeft),
			)
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return HarvestHexResponse{}, fmt.Errorf("check harvest cooldown: %w", err)
	}

	eraBonus := 2
	outcomeTitle := nodeDisplayName(*resourceNode)
	outcomeMessage := fmt.Sprintf("Harvested %s! (+%d Era Score)", outcomeTitle, eraBonus)
	if *resourceNode == "food_fish" {
		fishRoll := rand.Float64()
		if buffs.FishingLuckyOdds {
			fishRoll = math.Min(0.9999, fishRoll+0.08)
		}
		yields, eraBonus, outcomeTitle, outcomeMessage = RollFishingCatchForKin(fishRoll, playerKin)
	}

	if kinYields, kinApplied := ApplyKinHarvestBonus(*resourceNode, yields, playerKin); kinApplied {
		yields = kinYields
		outcomeMessage += " (+Kin Perk!)"
	}

	stewardCovered, err := isPlayerStewardCoveringHex(ctx, tx, playerID, factionID, homeStructureID, h3Index)
	if err != nil {
		return HarvestHexResponse{}, err
	}
	stewardBonus := false
	if stewardCovered {
		yields, stewardBonus = ApplyStewardHarvestBonus(yields)
		if stewardBonus {
			if buffs.StewardAuraPct > 0 {
				yields = ApplyPercentBonus(yields, buffs.StewardAuraPct)
				outcomeMessage += fmt.Sprintf(" (+%d%% Steward Bonus!)", 20+buffs.StewardAuraPct)
			} else {
				outcomeMessage += " (+20% Steward Bonus!)"
			}
		}
	}

	eraBonus = ApplyBeaconEraBonus(eraBonus, buffs.BeaconActive)
	relicBonus := false
	if buffs.HarvestBonus > 0 {
		switch {
		case strings.HasPrefix(*resourceNode, "tree_"):
			yields.Wood += buffs.HarvestBonus
			relicBonus = true
		case strings.HasPrefix(*resourceNode, "food_"):
			yields.Food += buffs.HarvestBonus
			relicBonus = true
		}
	}
	if (*resourceNode == "food_wheat" || *resourceNode == "food_cow") && buffs.WheatPastureBonus > 0 {
		yields.Food += buffs.WheatPastureBonus
		relicBonus = true
	}
	if *resourceNode == "food_berries" && buffs.BerriesFoodBonus > 0 {
		yields.Food += buffs.BerriesFoodBonus
		relicBonus = true
	}
	if terrainType == "park" && buffs.BerriesParkEraBonus > 0 {
		eraBonus += buffs.BerriesParkEraBonus
		relicBonus = true
	}
	if (*resourceNode == "tree_oak" || *resourceNode == "tree_pine") && buffs.WoodChopBonus > 0 {
		yields.Wood += buffs.WoodChopBonus
		relicBonus = true
	}
	if (*resourceNode == "rock_boulder" || *resourceNode == "rock_quarry") && buffs.StoneMineBonus > 0 {
		yields.Stone += buffs.StoneMineBonus
		relicBonus = true
	}
	if *resourceNode == "ore_coal" && playerKin == "dwarf" {
		yields.Coal += 1
	}
	if *resourceNode == "food_fish" && buffs.FishingFoodBonus > 0 {
		yields.Food += buffs.FishingFoodBonus
		relicBonus = true
	}
	if *resourceNode == "civic_study" && buffs.CivicStudyScienceBonus > 0 {
		yields.Science += buffs.CivicStudyScienceBonus
		relicBonus = true
	}
	if buffs.NodeHarvestPct > 0 && *resourceNode != "food_fish" && *resourceNode != "civic_study" {
		yields = ApplyPercentBonus(yields, buffs.NodeHarvestPct)
		outcomeMessage += fmt.Sprintf(" (+%d%% Tonic!)", buffs.NodeHarvestPct)
	}
	if buffs.ScienceBoostPct > 0 && *resourceNode == "civic_study" && yields.Science > 0 {
		yields.Science = applyPctBonus(yields.Science, buffs.ScienceBoostPct)
		outcomeMessage += fmt.Sprintf(" (+%d%% Lantern!)", buffs.ScienceBoostPct)
	}
	if relicBonus {
		outcomeMessage += " (+Relic Buff!)"
	}

	var curStreak int
	_ = tx.QueryRow(ctx, `SELECT streak_days FROM players WHERE id = $1`, playerID).Scan(&curStreak)
	if streakPct := StreakBonusPercent(curStreak); streakPct > 0 {
		yields = ApplyPercentBonus(yields, streakPct)
		outcomeMessage += fmt.Sprintf(" (+%d%% Streak!)", streakPct)
	}
	if hasBuff, bErr := hasActiveWeeklyHarvestBuff(ctx, tx, factionID, time.Now().UTC()); bErr == nil && hasBuff {
		yields = ApplyPercentBonus(yields, 25)
		outcomeMessage += " (+25% Faction Buff!)"
	}
	if tb, tbErr := loadPlayerTechBonuses(ctx, tx, playerID, time.Now().UTC()); tbErr == nil {
		boosted := ApplyTechHarvestBonus(yields, tb)
		if boosted != yields {
			yields = boosted
			if tb.GoldenAgeActive {
				outcomeMessage += " (+Golden Age!)"
			} else {
				outcomeMessage += " (+Tech Bonus!)"
			}
		}
		if tb.GoldenAgeActive {
			eraBonus = applyPctBonus(eraBonus, 30)
		}
	}
	if HasActiveFestivalBuff(ctx, tx, factionID, time.Now().UTC()) {
		eraBonus = applyPctBonus(eraBonus, 25)
		outcomeMessage += " (+25% Festival!)"
	}
	if playerKin == "orc" {
		eraBonus, _ = ApplyKinVanguardRewards(eraBonus, 0, playerKin)
	}

	backpackCap := BackpackCapForHomeLevel(loadPlayerHomeLevel(ctx, tx, homeStructureID)) + buffs.BackpackCapBonus
	appliedYields, _ := ClampGainToBackpack(playerRes, yields, backpackCap)
	if PhysicalResourceTotal(yields) > 0 && yields.Science == 0 && PhysicalResourceTotal(appliedYields) == 0 {
		return HarvestHexResponse{}, newAppError(
			http.StatusConflict,
			"backpack_full",
			"Backpack full — deposit resources in a Warehouse or spend them",
		)
	}
	yields = appliedYields

	var harvestedAt time.Time
	if err := tx.QueryRow(ctx, `
		INSERT INTO hex_harvests (player_id, h3_index, last_harvested_at)
		VALUES ($1, $2, now())
		ON CONFLICT (player_id, h3_index) DO UPDATE
		SET last_harvested_at = now()
		RETURNING last_harvested_at
	`, playerID, h3Index).Scan(&harvestedAt); err != nil {
		return HarvestHexResponse{}, fmt.Errorf("record hex harvest: %w", err)
	}

	newResRaw, err := json.Marshal(playerRes.Add(yields))
	if err != nil {
		return HarvestHexResponse{}, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE players
		SET resources = $1, era_score = era_score + $2
		WHERE id = $3
	`, newResRaw, eraBonus, playerID); err != nil {
		return HarvestHexResponse{}, fmt.Errorf("credit harvest yields: %w", err)
	}
	if _, err := grantEraRewards(ctx, tx, playerID); err != nil {
		return HarvestHexResponse{}, err
	}
	if err := incrementDailyContractTx(ctx, tx, playerID, "harvest_nodes", 1, time.Now().UTC()); err != nil {
		return HarvestHexResponse{}, fmt.Errorf("update harvest contract: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return HarvestHexResponse{}, fmt.Errorf("commit harvest tx: %w", err)
	}

	profile, err := loadPlayerProfile(ctx, s.pool, playerID)
	if err != nil {
		return HarvestHexResponse{}, err
	}

	return HarvestHexResponse{
		H3Index:             h3Index,
		TerrainType:         terrainType,
		ResourceNode:        resourceNode,
		Yields:              yields,
		EraScoreGained:      eraBonus,
		StewardBonusApplied: stewardBonus,
		RelicBonusApplied:   relicBonus,
		OutcomeTitle:        outcomeTitle,
		OutcomeMessage:      outcomeMessage,
		NextHarvestAt:       harvestedAt.Add(effectiveCooldown),
		Player:              profile,
	}, nil
}

func (s *WorldService) queryClaimableFindings(ctx context.Context, playerID string, cells []string) ([]domain.FindingDTO, error) {
	if len(cells) == 0 {
		return []domain.FindingDTO{}, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT f.id::text, f.h3_index, f.kind, f.claim_mode, f.title, f.sprite_key, f.reward, f.lat, f.lon
		FROM findings f
		WHERE f.h3_index = ANY($1)
		  AND (f.expires_at IS NULL OR f.expires_at > now())
		  AND (
		      (f.claim_mode = 'exclusive' AND f.claimed_by IS NULL)
		      OR (
		          f.claim_mode = 'per_player'
		          AND NOT EXISTS (
		              SELECT 1 FROM finding_claims fc
		              WHERE fc.finding_id = f.id AND fc.player_id = $2
		          )
		      )
		  )
		ORDER BY f.created_at ASC
	`, cells, playerID)
	if err != nil {
		return nil, fmt.Errorf("query claimable findings: %w", err)
	}
	defer rows.Close()
	return scanFindingRows(rows)
}

func (s *WorldService) queryClaimedRareRelics(ctx context.Context, cells []string) ([]domain.ClaimedRareRelicDTO, error) {
	if len(cells) == 0 {
		return []domain.ClaimedRareRelicDTO{}, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT f.id::text, f.h3_index, f.osm_id, f.sprite_key, f.title,
		       p.username, COALESCE(f.claimed_at, f.created_at), f.lat, f.lon
		FROM findings f
		JOIN players p ON p.id = f.claimed_by
		WHERE f.h3_index = ANY($1)
		  AND f.kind = 'rare_relic'
		  AND f.claimed_by IS NOT NULL
		ORDER BY f.claimed_at DESC
	`, cells)
	if err != nil {
		return nil, fmt.Errorf("query claimed rare relics: %w", err)
	}
	defer rows.Close()

	list := []domain.ClaimedRareRelicDTO{}
	for rows.Next() {
		var c domain.ClaimedRareRelicDTO
		var osmID, storedKey *string
		var landmark string
		if err := rows.Scan(
			&c.ID, &c.H3Index, &osmID, &storedKey, &landmark,
			&c.ClaimedByUsername, &c.ClaimedAt, &c.Lat, &c.Lon,
		); err != nil {
			return nil, err
		}
		key := ResolveFindingSpriteKey("rare_relic", storedKey, osmID, c.ID)
		c.SpriteKey = key
		c.LandmarkName = landmark
		c.RelicTitle = FormatRelicTitle(key, landmark)
		list = append(list, c)
	}
	return list, rows.Err()
}

func (s *WorldService) queryActiveNearbyPlayers(ctx context.Context, playerID string, visibleCells []string) ([]domain.NearbyPlayerDTO, error) {
	if len(visibleCells) == 0 {
		return []domain.NearbyPlayerDTO{}, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT p.id::text, p.username, p.faction_id::text, COALESCE(p.kin, ''), p.era_score, p.last_h3,
		       h.center_lat, h.center_lon, p.verified_location_at
		FROM players p
		JOIN hexes h ON h.h3_index = p.last_h3
		WHERE p.id <> $1
		  AND `+freshVerifiedLocationSQLP+`
		  AND p.last_h3 = ANY($2)
	`, playerID, visibleCells)
	if err != nil {
		return nil, fmt.Errorf("query active nearby players: %w", err)
	}
	defer rows.Close()

	list := []domain.NearbyPlayerDTO{}
	for rows.Next() {
		var np domain.NearbyPlayerDTO
		var eraScore int
		if err := rows.Scan(
			&np.PlayerID, &np.Username, &np.FactionID, &np.Kin, &eraScore, &np.H3Index,
			&np.Center.Lat, &np.Center.Lon, &np.UpdatedAt,
		); err != nil {
			return nil, err
		}
		era := BuildEraProgress(eraScore).Era
		np.AvatarTier = AvatarTierForEra(era)
		np.AvatarSpriteKey = AvatarSpriteKey(np.Kin, era)
		list = append(list, np)
	}
	return list, rows.Err()
}

func (s *WorldService) queryNearbyPlayers(ctx context.Context, playerID string, parentDisk, visibleCells []string) ([]domain.NearbyPlayerDTO, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT p.id::text, p.username, p.faction_id::text, COALESCE(p.kin, ''), p.era_score, p.last_h3,
		       h.center_lat, h.center_lon, p.verified_location_at
		FROM players p
		JOIN hexes h ON h.h3_index = p.last_h3
		WHERE p.id <> $1
		  AND `+freshVerifiedLocationSQLP+`
		  AND h.parent_h3 = ANY($2)
		  AND p.last_h3 = ANY($3)
	`, playerID, parentDisk, visibleCells)
	if err != nil {
		return nil, fmt.Errorf("query nearby players: %w", err)
	}
	defer rows.Close()

	list := []domain.NearbyPlayerDTO{}
	for rows.Next() {
		var np domain.NearbyPlayerDTO
		var eraScore int
		if err := rows.Scan(
			&np.PlayerID, &np.Username, &np.FactionID, &np.Kin, &eraScore, &np.H3Index,
			&np.Center.Lat, &np.Center.Lon, &np.UpdatedAt,
		); err != nil {
			return nil, err
		}
		era := BuildEraProgress(eraScore).Era
		np.AvatarTier = AvatarTierForEra(era)
		np.AvatarSpriteKey = AvatarSpriteKey(np.Kin, era)
		list = append(list, np)
	}
	return list, rows.Err()
}

func (s *WorldService) queryRegionEvents(ctx context.Context, playerID string, parentDisk []string, sinceSeq int64, visibleCells map[string]struct{}) ([]domain.RegionEventDTO, error) {
	// Filter before LIMIT so hidden events cannot consume the cursor window and
	// permanently hide later visible events. Keep the Go filter below as a
	// defense-in-depth check for every payload cell field.
	rows, err := s.pool.Query(ctx, `
		SELECT seq, parent_h3, event_type, payload, created_at
		FROM region_events
		WHERE parent_h3 = ANY($1)
		  AND seq > $2
		  AND event_type = ANY($5)
		  AND (
		    (
		      (
		          NULLIF(payload->>'h3_index', '') IS NOT NULL
		          OR NULLIF(payload->>'old_h3', '') IS NOT NULL
		          OR NULLIF(payload->>'new_h3', '') IS NOT NULL
		          OR NULLIF(payload->>'center_h3', '') IS NOT NULL
		      )
		      AND (NULLIF(payload->>'h3_index', '') IS NULL OR payload->>'h3_index' = ANY($4))
		      AND (NULLIF(payload->>'old_h3', '') IS NULL OR payload->>'old_h3' = ANY($4))
		      AND (NULLIF(payload->>'new_h3', '') IS NULL OR payload->>'new_h3' = ANY($4))
		      AND (NULLIF(payload->>'center_h3', '') IS NULL OR payload->>'center_h3' = ANY($4))
		  ) OR (
		      NULLIF(payload->>'h3_index', '') IS NULL
		      AND NULLIF(payload->>'old_h3', '') IS NULL
		      AND NULLIF(payload->>'new_h3', '') IS NULL
		      AND NULLIF(payload->>'center_h3', '') IS NULL
		      AND payload->>'player_id' = $3
		    )
		  )
		ORDER BY seq ASC
		LIMIT 200
	`, parentDisk, sinceSeq, playerID, visibleCellList(visibleCells), knownRegionEventTypes())
	if err != nil {
		return nil, fmt.Errorf("query region events: %w", err)
	}
	defer rows.Close()

	list := []domain.RegionEventDTO{}
	for rows.Next() {
		var ev domain.RegionEventDTO
		var raw []byte
		if err := rows.Scan(&ev.Seq, &ev.ParentH3, &ev.EventType, &raw, &ev.CreatedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &ev.Payload); err != nil {
			return nil, err
		}
		list = append(list, ev)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return filterVisibleRegionEvents(list, playerID, visibleCells), nil
}

func isWithinOwnActiveHome(ctx context.Context, tx pgx.Tx, playerID, cellH3 string) bool {
	var homeH3 string
	if err := tx.QueryRow(ctx, `
		SELECT s.h3_index
		FROM players p
		JOIN structures s ON s.id = p.home_structure_id
		WHERE p.id = $1 AND s.kind = 'hut' AND s.status = 'active'
	`, playerID).Scan(&homeH3); err != nil || homeH3 == "" {
		return false
	}
	d, err := geo.GridDistance(cellH3, homeH3)
	return err == nil && d <= 1
}
