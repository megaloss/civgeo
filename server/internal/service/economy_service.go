package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"time"

	"civ-server/internal/config"
	"civ-server/internal/domain"
	"civ-server/internal/eventbus"
	"civ-server/internal/geo"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	VisionHexesPerCitizen  = 20
	FoodUpkeepPerCitizenHr = 0.12
	SciencePerCitizenHr    = 0.10
	EraPerCitizenHr        = 0.25

	GranaryBaseCap       = 100
	GranaryOutpostBonus  = 150
	GranaryMonumentBonus = 250

	FarmFoodPerHour = 2.0
	FarmFoodCap     = 120

	FamineGraceDuration = 48 * time.Hour
	FamineDecayInterval = 24 * time.Hour
	ActivePlayerWindow  = 72 * time.Hour
	DecayProgressRatio  = 0.60
	MaxCatchupTickHours = 168
)

// EconomyService runs hourly faction food upkeep, citizen output, and famine frontier decay.
type EconomyService struct {
	pool *pgxpool.Pool
	cfg  config.Config
	bus  eventbus.Bus
}

// NewEconomyService creates an EconomyService.
func NewEconomyService(pool *pgxpool.Pool, cfg config.Config, bus eventbus.Bus) *EconomyService {
	return &EconomyService{pool: pool, cfg: cfg, bus: bus}
}

// StructureHousingPopulation returns the direct Citizen housing bonus provided
// by an active structure at its current level.
func StructureHousingPopulation(kind string, level int) int {
	if level < 1 {
		level = 1
	}
	switch kind {
	case "hut":
		switch {
		case level >= 6:
			return 18
		case level == 5:
			return 13
		case level == 4:
			return 9
		case level == 3:
			return 6
		case level == 2:
			return 4
		default:
			return 2
		}
	case "outpost":
		switch {
		case level >= 3:
			return 8
		case level == 2:
			return 5
		default:
			return 3
		}
	case "market", "monument":
		switch {
		case level >= 3:
			return 6
		case level == 2:
			return 4
		default:
			return 2
		}
	case "farm":
		switch {
		case level >= 3:
			return 5
		case level == 2:
			return 3
		default:
			return 2
		}
	case "workshop", "academy", "harbor":
		switch {
		case level >= 3:
			return 3
		case level == 2:
			return 2
		default:
			return 1
		}
	case "tavern":
		switch {
		case level >= 3:
			return 6
		case level == 2:
			return 4
		default:
			return 2
		}
	default:
		return 0
	}
}

// StructureGranaryCapBonus returns the Faction Granary capacity bonus contributed
// by an active structure at its current level.
func StructureGranaryCapBonus(kind string, level int) int {
	if level < 1 {
		level = 1
	}
	switch kind {
	case "outpost":
		switch {
		case level >= 3:
			return 400
		case level == 2:
			return 250
		default:
			return 150
		}
	case "monument":
		switch {
		case level >= 3:
			return 600
		case level == 2:
			return 400
		default:
			return 250
		}
	case "farm":
		switch {
		case level >= 3:
			return 150
		case level == 2:
			return 100
		default:
			return 50
		}
	case "hut":
		return 25 * level
	default:
		return 0
	}
}

// FarmHarvestTithe returns the bonus 20% Granary Food tithe (min 1) generated
// when a player physically harvests a Polder Farm.
func FarmHarvestTithe(harvested int) int {
	if harvested <= 0 {
		return 0
	}
	tithe := int(math.Round(float64(harvested) * 0.20))
	if tithe < 1 {
		return 1
	}
	return tithe
}

// ComputeFactionMetricsDetailed calculates total population (min 1), housing vs. territory breakdown,
// deduplicated active vision hexes, and granary cap.
func ComputeFactionMetricsDetailed(structures []domain.StructureDTO) (population, housingPop, territoryPop, uniqueVisionHexes, granaryCap int) {
	visionSet := make(map[string]struct{})
	granaryCap = GranaryBaseCap

	for _, st := range structures {
		if st.Status != "active" {
			continue
		}
		housingPop += StructureHousingPopulation(st.Kind, st.Level)
		granaryCap += StructureGranaryCapBonus(st.Kind, st.Level)
		if st.VisionRadius < 0 {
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

	uniqueVisionHexes = len(visionSet)
	territoryPop = uniqueVisionHexes / VisionHexesPerCitizen
	population = housingPop + territoryPop
	if population < 1 {
		population = 1
	}
	return population, housingPop, territoryPop, uniqueVisionHexes, granaryCap
}

// ComputeFactionMetrics calculates population (min 1), deduplicated active vision hexes, and granary cap.
func ComputeFactionMetrics(structures []domain.StructureDTO) (population int, uniqueVisionHexes int, granaryCap int) {
	population, _, _, uniqueVisionHexes, granaryCap = ComputeFactionMetricsDetailed(structures)
	return population, uniqueVisionHexes, granaryCap
}

// FarmProductionForLevel returns the hourly Food rate and 60h silo cap for an active Farm level
// scaled by LevelMultiplier (1.0x / 1.6x / 2.3x).
func FarmProductionForLevel(level int) (foodPerHour float64, foodCap int) {
	mult := LevelMultiplier(level)
	foodPerHour = math.Round(FarmFoodPerHour*mult*10) / 10
	foodCap = int(math.Round(float64(FarmFoodCap) * mult))
	return foodPerHour, foodCap
}

// EffectiveFarmFoodForLevel computes current Food stored in an active Farm silo scaled by level.
func EffectiveFarmFoodForLevel(storedFood float64, lastProducedAt *time.Time, level int, now time.Time) float64 {
	rate, cap := FarmProductionForLevel(level)
	food := math.Max(0, storedFood)
	if lastProducedAt != nil && now.After(*lastProducedAt) {
		hours := now.Sub(*lastProducedAt).Hours()
		food += hours * rate
	}
	if food > float64(cap) {
		return float64(cap)
	}
	return food
}

// EffectiveFarmFood computes current Food stored in a Lv.1 Farm silo, capped at FarmFoodCap (120).
func EffectiveFarmFood(storedFood float64, lastProducedAt *time.Time, now time.Time) float64 {
	return EffectiveFarmFoodForLevel(storedFood, lastProducedAt, 1, now)
}

// GranaryDepositEraReward calculates Era Score gained from depositing Food into a Faction Granary.
func GranaryDepositEraReward(foodDeposited int) int {
	if foodDeposited <= 0 {
		return 0
	}
	era := foodDeposited / 5
	if era < 1 {
		return 1
	}
	return era
}

// ScaleResourcesForDecay returns 60% floor of each resource cost when a structure decays from famine.
func ScaleResourcesForDecay(cost domain.Resources) domain.Resources {
	return domain.Resources{
		Food:    int(math.Floor(float64(cost.Food) * DecayProgressRatio)),
		Wood:    int(math.Floor(float64(cost.Wood) * DecayProgressRatio)),
		Stone:   int(math.Floor(float64(cost.Stone) * DecayProgressRatio)),
		Science: int(math.Floor(float64(cost.Science) * DecayProgressRatio)),
	}
}

// SelectFrontierDecayTarget picks the active non-hut structure furthest from any active Home Hut.
func SelectFrontierDecayTarget(structures []domain.StructureDTO) *domain.StructureDTO {
	var huts []domain.StructureDTO
	for _, st := range structures {
		if st.Status == "active" && st.Kind == "hut" {
			huts = append(huts, st)
		}
	}

	var bestIdx = -1
	bestDist := -1
	for i, st := range structures {
		if st.Status != "active" || st.Kind == "hut" {
			continue
		}
		minDist := 0
		if len(huts) > 0 {
			minDist = math.MaxInt
			for _, h := range huts {
				d, err := geo.GridDistance(st.H3Index, h.H3Index)
				if err != nil {
					continue
				}
				if d < minDist {
					minDist = d
				}
			}
			if minDist == math.MaxInt {
				minDist = 0
			}
		}

		if bestIdx == -1 ||
			minDist > bestDist ||
			(minDist == bestDist && st.CreatedAt.After(structures[bestIdx].CreatedAt)) ||
			(minDist == bestDist && st.CreatedAt.Equal(structures[bestIdx].CreatedAt) && st.ID < structures[bestIdx].ID) {
			bestIdx = i
			bestDist = minDist
		}
	}

	if bestIdx == -1 {
		return nil
	}
	copyTarget := structures[bestIdx]
	return &copyTarget
}

// BuildFactionEconomyDTO constructs a summary snapshot of faction population, granary, yields, and famine status.
func BuildFactionEconomyDTO(
	factionID, factionName string,
	granaryFood float64,
	famineStartedAt, lastDecayAt *time.Time,
	structures []domain.StructureDTO,
	activePlayers72h int,
) domain.FactionEconomyDTO {
	pop, housingPop, territoryPop, uniqueVision, granaryCap := ComputeFactionMetricsDetailed(structures)
	upkeep := float64(pop) * FoodUpkeepPerCitizenHr
	sciPerHr := float64(pop) * SciencePerCitizenHr
	eraPerHr := float64(pop) * EraPerCitizenHr
	inFamine := granaryFood <= 1e-9 || famineStartedAt != nil

	var hoursUntilEmpty *float64
	if !inFamine && granaryFood > 0 && upkeep > 0 {
		h := granaryFood / upkeep
		hoursUntilEmpty = &h
	}

	var graceEndsAt *time.Time
	var nextDecayAt *time.Time
	if famineStartedAt != nil {
		g := famineStartedAt.Add(FamineGraceDuration)
		graceEndsAt = &g
		next := g
		if lastDecayAt != nil {
			cand := lastDecayAt.Add(FamineDecayInterval)
			if cand.After(next) {
				next = cand
			}
		}
		nextDecayAt = &next
	}

	return domain.FactionEconomyDTO{
		FactionID:           factionID,
		FactionName:         factionName,
		Population:          pop,
		HousingPopulation:   housingPop,
		TerritoryPopulation: territoryPop,
		UniqueVisionHexes:   uniqueVision,
		GranaryFood:       granaryFood,
		GranaryCap:        granaryCap,
		UpkeepPerHour:     upkeep,
		SciencePerHour:    sciPerHr,
		EraPerHour:        eraPerHr,
		ActivePlayers72h:  activePlayers72h,
		HoursUntilEmpty:   hoursUntilEmpty,
		InFamine:          inFamine,
		FamineStartedAt:   famineStartedAt,
		FamineGraceEndsAt: graceEndsAt,
		NextDecayAt:       nextDecayAt,
	}
}

// LoadFactionEconomy queries current granary and active player count for a faction.
func LoadFactionEconomy(ctx context.Context, q querier, factionID string, structures []domain.StructureDTO) (domain.FactionEconomyDTO, error) {
	var factionName string
	var granaryFood float64
	var famineStartedAt, lastDecayAt *time.Time
	err := q.QueryRow(ctx, `
		SELECT name, granary_food, famine_started_at, last_decay_at
		FROM factions
		WHERE id = $1
	`, factionID).Scan(&factionName, &granaryFood, &famineStartedAt, &lastDecayAt)
	if err != nil {
		return domain.FactionEconomyDTO{}, fmt.Errorf("load faction economy: %w", err)
	}

	var activePlayers int
	if err := q.QueryRow(ctx, `
		SELECT count(*)
		FROM players
		WHERE faction_id = $1
		  AND last_location_at >= now() - interval '72 hours'
	`, factionID).Scan(&activePlayers); err != nil {
		return domain.FactionEconomyDTO{}, fmt.Errorf("count active faction players: %w", err)
	}

	if structures == nil {
		rows, sErr := q.Query(ctx, `
			SELECT id::text, h3_index, kind, status, level, vision_radius
			FROM structures
			WHERE faction_id = $1 AND status = 'active'
		`, factionID)
		if sErr != nil {
			return domain.FactionEconomyDTO{}, fmt.Errorf("load active faction structures: %w", sErr)
		}
		for rows.Next() {
			var st domain.StructureDTO
			if scanErr := rows.Scan(&st.ID, &st.H3Index, &st.Kind, &st.Status, &st.Level, &st.VisionRadius); scanErr != nil {
				rows.Close()
				return domain.FactionEconomyDTO{}, scanErr
			}
			structures = append(structures, st)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return domain.FactionEconomyDTO{}, err
		}
	}

	return BuildFactionEconomyDTO(factionID, factionName, granaryFood, famineStartedAt, lastDecayAt, structures, activePlayers), nil
}

// RunTicker periodically runs ProcessDueTicks until ctx is canceled.
func (s *EconomyService) RunTicker(ctx context.Context, interval time.Duration) {
	if err := s.ProcessDueTicks(ctx, time.Now().UTC()); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Printf("economy initial tick error: %v\n", err)
	}
	if _, err := ExpireMarketListings(ctx, s.pool, time.Now().UTC()); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Printf("market expiry initial tick error: %v\n", err)
	}
	if _, err := ExpireStaleRelicSlots(ctx, s.pool, "", time.Now().UTC()); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Printf("relic expiry initial tick error: %v\n", err)
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			utcNow := now.UTC()
			if err := s.ProcessDueTicks(ctx, utcNow); err != nil && !errors.Is(err, context.Canceled) {
				fmt.Printf("economy tick error: %v\n", err)
			}
			if _, err := ExpireMarketListings(ctx, s.pool, utcNow); err != nil && !errors.Is(err, context.Canceled) {
				fmt.Printf("market expiry tick error: %v\n", err)
			}
			if _, err := ExpireStaleRelicSlots(ctx, s.pool, "", utcNow); err != nil && !errors.Is(err, context.Canceled) {
				fmt.Printf("relic expiry tick error: %v\n", err)
			}
		}
	}
}

// ProcessDueTicks processes any pending hourly upkeep/output/decay ticks across all factions.
func (s *EconomyService) ProcessDueTicks(ctx context.Context, now time.Time) error {
	rows, err := s.pool.Query(ctx, `SELECT id::text FROM factions ORDER BY created_at ASC`)
	if err != nil {
		return fmt.Errorf("list factions for tick: %w", err)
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

	for _, id := range factionIDs {
		if err := s.processFactionTicks(ctx, id, now); err != nil {
			return fmt.Errorf("process faction %s: %w", id, err)
		}
	}
	if err := EnsureSpawnRotations(ctx, s.pool, now); err != nil {
		return fmt.Errorf("ensure spawn rotations: %w", err)
	}
	if err := ProcessPowerTick(ctx, s.pool, now); err != nil {
		return fmt.Errorf("process power tick: %w", err)
	}
	if _, err := ExpireMarketBuyOrders(ctx, s.pool, now); err != nil {
		return fmt.Errorf("expire market buy orders: %w", err)
	}
	if err := EnsureWanderingSpawns(ctx, s.pool, now); err != nil {
		return fmt.Errorf("ensure wandering spawns: %w", err)
	}
	if err := EnsurePolderStorms(ctx, s.pool, now); err != nil {
		return fmt.Errorf("ensure polder storms: %w", err)
	}
	return nil
}

type tickPlayerState struct {
	id              string
	homeStructureID *string
	lastLocationAt  *time.Time
	createdAt       time.Time
	sciFrac         float64
	eraFrac         float64
	sciGained       int
	eraGained       int
	dirty           bool
}

func (s *EconomyService) processFactionTicks(ctx context.Context, factionID string, now time.Time) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin economy tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var granaryFood float64
	var famineStartedAt, lastDecayAt, lastSweepAt *time.Time
	var lastTickAt time.Time
	err = tx.QueryRow(ctx, `
		SELECT granary_food, famine_started_at, last_decay_at, last_economy_tick_at, last_inactivity_sweep_at
		FROM factions
		WHERE id = $1
		FOR UPDATE
	`, factionID).Scan(&granaryFood, &famineStartedAt, &lastDecayAt, &lastTickAt, &lastSweepAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return fmt.Errorf("lock faction: %w", err)
	}

	elapsedHours := int(now.Sub(lastTickAt) / time.Hour)
	if elapsedHours > MaxCatchupTickHours {
		elapsedHours = MaxCatchupTickHours
	}
	sweepDue := lastSweepAt == nil || now.Sub(*lastSweepAt) >= LapsedSweepInterval
	if elapsedHours <= 0 && !sweepDue {
		return nil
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
		return fmt.Errorf("lock faction structures: %w", err)
	}
	structures, err := scanStructureRows(structRows)
	structRows.Close()
	if err != nil {
		return err
	}

	playerRows, err := tx.Query(ctx, `
		SELECT id::text, home_structure_id::text, last_location_at, created_at, pending_science_frac, pending_era_frac
		FROM players
		WHERE faction_id = $1
		ORDER BY created_at ASC
		FOR UPDATE
	`, factionID)
	if err != nil {
		return fmt.Errorf("lock faction players: %w", err)
	}
	var players []tickPlayerState
	playerIdxByID := make(map[string]int)
	for playerRows.Next() {
		var p tickPlayerState
		if err := playerRows.Scan(&p.id, &p.homeStructureID, &p.lastLocationAt, &p.createdAt, &p.sciFrac, &p.eraFrac); err != nil {
			playerRows.Close()
			return err
		}
		playerIdxByID[p.id] = len(players)
		players = append(players, p)
	}
	playerRows.Close()
	if err := playerRows.Err(); err != nil {
		return err
	}

	shareRows, err := tx.Query(ctx, `
		SELECT ss.structure_id::text, ss.player_id::text, p.username,
		       ss.wood, ss.stone, ss.food, ss.granary_food_fed, p.last_location_at, ss.updated_at
		FROM structure_shares ss
		JOIN structures st ON st.id = ss.structure_id
		JOIN players p ON p.id = ss.player_id
		WHERE st.faction_id = $1
		FOR UPDATE OF ss
	`, factionID)
	if err != nil {
		return fmt.Errorf("lock faction shares: %w", err)
	}
	sharesByStruct := make(map[string][]ShareRecord)
	for shareRows.Next() {
		var r ShareRecord
		if err := shareRows.Scan(
			&r.StructureID, &r.PlayerID, &r.Username,
			&r.Wood, &r.Stone, &r.Food, &r.GranaryFoodFed, &r.LastLocationAt, &r.UpdatedAt,
		); err != nil {
			shareRows.Close()
			return err
		}
		sharesByStruct[r.StructureID] = append(sharesByStruct[r.StructureID], r)
	}
	shareRows.Close()
	if err := shareRows.Err(); err != nil {
		return err
	}
	dirtyShareStructs := make(map[string]bool)

	var events []eventbus.Event
	for h := 1; h <= elapsedHours; h++ {
		tickTime := lastTickAt.Add(time.Duration(h) * time.Hour)
		pop, _, _ := ComputeFactionMetrics(structures)
		upkeep := float64(pop) * FoodUpkeepPerCitizenHr

		if granaryFood > 1e-9 {
			granaryFood = math.Max(0, granaryFood-upkeep)
			if granaryFood > 1e-9 {
				famineStartedAt = nil
				lastDecayAt = nil
				distributeHourlyCitizenOutput(pop, tickTime, structures, players, playerIdxByID, sharesByStruct)
			} else {
				granaryFood = 0
				if famineStartedAt == nil {
					t := tickTime
					famineStartedAt = &t
					if ev, ok, err := emitFactionEvent(ctx, tx, structures, "FamineStarted", map[string]any{
						"faction_id": factionID,
						"population": pop,
					}); err != nil {
						return err
					} else if ok {
						events = append(events, ev)
					}
				}
			}
			continue
		}

		granaryFood = 0
		if famineStartedAt == nil {
			t := tickTime
			famineStartedAt = &t
			if ev, ok, err := emitFactionEvent(ctx, tx, structures, "FamineStarted", map[string]any{
				"faction_id": factionID,
				"population": pop,
			}); err != nil {
				return err
			} else if ok {
				events = append(events, ev)
			}
		}

		if tickTime.Sub(*famineStartedAt) >= FamineGraceDuration &&
			(lastDecayAt == nil || tickTime.Sub(*lastDecayAt) >= FamineDecayInterval) {
			target := SelectFrontierDecayTarget(structures)
			if target != nil {
				newProg := ScaleResourcesForDecay(target.Cost)
				strip := target.Cost.Sub(newProg)
				newProgRaw, err := json.Marshal(newProg)
				if err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `
					UPDATE structures
					SET status = 'under_construction',
					    progress = $1,
					    completed_at = NULL,
					    stored_food = 0,
					    last_produced_at = NULL
					WHERE id = $2
				`, newProgRaw, target.ID); err != nil {
					return fmt.Errorf("regress frontier structure: %w", err)
				}

				for i := range structures {
					if structures[i].ID == target.ID {
						structures[i].Status = "under_construction"
						structures[i].Progress = newProg
						structures[i].CompletedAt = nil
						structures[i].StoredFood = 0
						structures[i].LastProducedAt = nil
						break
					}
				}
				sharesByStruct[target.ID] = DeductFamineShares(sharesByStruct[target.ID], strip, tickTime)
				dirtyShareStructs[target.ID] = true

				if target.Kind == "outpost" {
					if err := releaseOrphanedOutpostHexes(ctx, tx, factionID, target.H3Index, structures); err != nil {
						return err
					}
				}

				t := tickTime
				lastDecayAt = &t

				var parentH3 string
				if err := tx.QueryRow(ctx, `SELECT parent_h3 FROM hexes WHERE h3_index = $1`, target.H3Index).Scan(&parentH3); err == nil {
					ev, err := insertRegionEvent(ctx, tx, parentH3, "StructureDecayed", map[string]any{
						"structure_id": target.ID,
						"h3_index":     target.H3Index,
						"kind":         target.Kind,
						"faction_id":   factionID,
						"reason":       "famine",
					})
					if err != nil {
						return err
					}
					events = append(events, ev)
				}
			}
		}
	}

	if sweepDue {
		lapsedEvents, err := applyLapsedPlayerSweep(ctx, tx, factionID, now, structures, players, sharesByStruct, dirtyShareStructs)
		if err != nil {
			return err
		}
		events = append(events, lapsedEvents...)
		t := now
		lastSweepAt = &t
	}

	if err := persistDirtyStructureShares(ctx, tx, sharesByStruct, dirtyShareStructs); err != nil {
		return err
	}

	for _, p := range players {
		if !p.dirty {
			continue
		}
		if _, err := tx.Exec(ctx, `
			UPDATE players
			SET pending_science_frac = $1,
			    pending_era_frac = $2,
			    era_score = era_score + $3,
			    resources = jsonb_set(
			        resources,
			        '{science}',
			        to_jsonb(COALESCE((resources->>'science')::int, 0) + $4)
			    )
			WHERE id = $5
		`, p.sciFrac, p.eraFrac, p.eraGained, p.sciGained, p.id); err != nil {
			return fmt.Errorf("update player citizen yield: %w", err)
		}
		if _, err := grantEraRewards(ctx, tx, p.id); err != nil {
			return err
		}
	}

	newTickAt := lastTickAt
	if elapsedHours > 0 {
		newTickAt = lastTickAt.Add(time.Duration(elapsedHours) * time.Hour)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE factions
		SET granary_food = $1,
		    famine_started_at = $2,
		    last_decay_at = $3,
		    last_economy_tick_at = $4,
		    last_inactivity_sweep_at = $5
		WHERE id = $6
	`, granaryFood, famineStartedAt, lastDecayAt, newTickAt, lastSweepAt, factionID); err != nil {
		return fmt.Errorf("update faction economy state: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit economy tx: %w", err)
	}

	for _, ev := range events {
		s.bus.Publish(ctx, ev)
	}
	return nil
}

func distributeHourlyCitizenOutput(
	pop int,
	tickTime time.Time,
	structures []domain.StructureDTO,
	players []tickPlayerState,
	playerIdxByID map[string]int,
	sharesByStruct map[string][]ShareRecord,
) {
	var activeIDs []string
	for _, p := range players {
		if p.lastLocationAt != nil && tickTime.Sub(*p.lastLocationAt) <= ActivePlayerWindow {
			activeIDs = append(activeIDs, p.id)
		}
	}

	stewardByStruct := make(map[string]string)
	contributedByPlayer := make(map[string]map[string]bool)
	for _, st := range structures {
		if st.Status != "active" {
			continue
		}
		sid, _, _, _, _, _ := ComputeStructureShares(sharesByStruct[st.ID], "")
		if sid != nil {
			stewardByStruct[st.ID] = *sid
		}
		for _, r := range sharesByStruct[st.ID] {
			if MaintenanceScore(r.Wood, r.Stone, r.Food, r.GranaryFoodFed) > 0 {
				if contributedByPlayer[r.PlayerID] == nil {
					contributedByPlayer[r.PlayerID] = make(map[string]bool)
				}
				contributedByPlayer[r.PlayerID][st.ID] = true
			}
		}
	}

	connectedByPlayer := make(map[string]map[string]bool)
	for _, stewID := range stewardByStruct {
		if _, ok := connectedByPlayer[stewID]; ok {
			continue
		}
		idx, ok := playerIdxByID[stewID]
		if !ok {
			connectedByPlayer[stewID] = map[string]bool{}
			continue
		}
		terr := EvaluatePlayerTerritory(stewID, players[idx].homeStructureID, structures, contributedByPlayer[stewID])
		connectedByPlayer[stewID] = terr.ConnectedIDs
	}

	sciByPlayer := SplitHourlyScienceWithStewards(pop, structures, stewardByStruct, connectedByPlayer, activeIDs)
	for pid, gain := range sciByPlayer {
		idx, ok := playerIdxByID[pid]
		if !ok || gain <= 0 {
			continue
		}
		p := &players[idx]
		p.sciFrac += gain
		wholeSci := int(math.Floor(p.sciFrac + 1e-9))
		if wholeSci > 0 {
			p.sciFrac -= float64(wholeSci)
			p.sciGained += wholeSci
		}
		p.dirty = true
	}

	if len(activeIDs) > 0 {
		eraEach := (float64(pop) * EraPerCitizenHr) / float64(len(activeIDs))
		for _, pid := range activeIDs {
			idx := playerIdxByID[pid]
			p := &players[idx]
			p.eraFrac += eraEach
			wholeEra := int(math.Floor(p.eraFrac + 1e-9))
			if wholeEra > 0 {
				p.eraFrac -= float64(wholeEra)
				p.eraGained += wholeEra
			}
			p.dirty = true
		}
	}
}

func applyLapsedPlayerSweep(
	ctx context.Context,
	tx pgx.Tx,
	factionID string,
	now time.Time,
	structures []domain.StructureDTO,
	players []tickPlayerState,
	sharesByStruct map[string][]ShareRecord,
	dirtyShareStructs map[string]bool,
) ([]eventbus.Event, error) {
	lapsed := make(map[string]bool)
	for _, p := range players {
		if p.lastLocationAt != nil {
			if now.Sub(*p.lastLocationAt) >= LapsedPlayerCutoff {
				lapsed[p.id] = true
			}
		} else if now.Sub(p.createdAt) >= LapsedPlayerCutoff {
			lapsed[p.id] = true
		}
	}
	if len(lapsed) == 0 {
		return nil, nil
	}

	var events []eventbus.Event
	var regressedOutposts []string
	for i := range structures {
		st := &structures[i]
		if st.Kind == "hut" {
			continue
		}
		origShares := sharesByStruct[st.ID]
		if len(origShares) == 0 {
			continue
		}

		var dedTotal domain.Resources
		var updated []ShareRecord
		touched := false
		for _, r := range origShares {
			if !lapsed[r.PlayerID] {
				updated = append(updated, r)
				continue
			}
			rem, dedRes, dedG := DeductHalfShare(r)
			if dedRes.HasPositive() || dedG > 0 {
				touched = true
				dedTotal = dedTotal.Add(dedRes)
			}
			if rem.Wood > 0 || rem.Stone > 0 || rem.Food > 0 || rem.GranaryFoodFed > 0 {
				updated = append(updated, rem)
			}
		}
		if !touched {
			continue
		}

		sharesByStruct[st.ID] = updated
		dirtyShareStructs[st.ID] = true

		if !dedTotal.HasPositive() {
			continue
		}

		newProg := domain.Resources{
			Food:    max(0, st.Progress.Food-dedTotal.Food),
			Wood:    max(0, st.Progress.Wood-dedTotal.Wood),
			Stone:   max(0, st.Progress.Stone-dedTotal.Stone),
			Science: st.Progress.Science,
		}
		newProgRaw, err := json.Marshal(newProg)
		if err != nil {
			return nil, err
		}

		regressed := st.Status == "active" && !newProg.Meets(st.Cost)
		st.Progress = newProg
		if regressed {
			st.Status = "under_construction"
			st.CompletedAt = nil
			st.StoredFood = 0
			st.LastProducedAt = nil
			if _, err := tx.Exec(ctx, `
				UPDATE structures
				SET status = 'under_construction',
				    progress = $1,
				    completed_at = NULL,
				    stored_food = 0,
				    last_produced_at = NULL
				WHERE id = $2
			`, newProgRaw, st.ID); err != nil {
				return nil, fmt.Errorf("regress lapsed structure: %w", err)
			}
			if st.Kind == "outpost" {
				regressedOutposts = append(regressedOutposts, st.H3Index)
			}

			var parentH3 string
			if err := tx.QueryRow(ctx, `SELECT parent_h3 FROM hexes WHERE h3_index = $1`, st.H3Index).Scan(&parentH3); err == nil {
				ev, err := insertRegionEvent(ctx, tx, parentH3, "StructureRegressed", map[string]any{
					"structure_id": st.ID,
					"h3_index":     st.H3Index,
					"kind":         st.Kind,
					"faction_id":   factionID,
					"reason":       "inactivity",
				})
				if err != nil {
					return nil, err
				}
				events = append(events, ev)
			}
		} else {
			if _, err := tx.Exec(ctx, `UPDATE structures SET progress = $1 WHERE id = $2`, newProgRaw, st.ID); err != nil {
				return nil, fmt.Errorf("deduct lapsed structure progress: %w", err)
			}
		}
	}

	for _, outpostH3 := range regressedOutposts {
		if err := releaseOrphanedOutpostHexes(ctx, tx, factionID, outpostH3, structures); err != nil {
			return nil, err
		}
	}
	return events, nil
}

func persistDirtyStructureShares(
	ctx context.Context,
	tx pgx.Tx,
	sharesByStruct map[string][]ShareRecord,
	dirtyShareStructs map[string]bool,
) error {
	if len(dirtyShareStructs) == 0 {
		return nil
	}
	dirtyIDs := make([]string, 0, len(dirtyShareStructs))
	for id := range dirtyShareStructs {
		dirtyIDs = append(dirtyIDs, id)
	}
	sort.Strings(dirtyIDs)

	if _, err := tx.Exec(ctx, `DELETE FROM structure_shares WHERE structure_id = ANY($1)`, dirtyIDs); err != nil {
		return fmt.Errorf("clear dirty structure shares: %w", err)
	}
	for _, sid := range dirtyIDs {
		for _, r := range sharesByStruct[sid] {
			if r.Wood == 0 && r.Stone == 0 && r.Food == 0 && r.GranaryFoodFed == 0 {
				continue
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO structure_shares (structure_id, player_id, wood, stone, food, granary_food_fed, updated_at)
				VALUES ($1, $2, $3, $4, $5, $6, $7)
			`, sid, r.PlayerID, r.Wood, r.Stone, r.Food, r.GranaryFoodFed, r.UpdatedAt); err != nil {
				return fmt.Errorf("reinsert structure share: %w", err)
			}
		}
	}
	return nil
}

func emitFactionEvent(
	ctx context.Context,
	tx pgx.Tx,
	structures []domain.StructureDTO,
	eventType string,
	payload map[string]any,
) (eventbus.Event, bool, error) {
	if len(structures) == 0 {
		return eventbus.Event{}, false, nil
	}
	var anchorH3 string
	for _, st := range structures {
		if st.Kind == "hut" && st.Status == "active" {
			anchorH3 = st.H3Index
			break
		}
	}
	if anchorH3 == "" {
		anchorH3 = structures[0].H3Index
	}
	var parentH3 string
	if err := tx.QueryRow(ctx, `SELECT parent_h3 FROM hexes WHERE h3_index = $1`, anchorH3).Scan(&parentH3); err != nil {
		return eventbus.Event{}, false, nil
	}
	ev, err := insertRegionEvent(ctx, tx, parentH3, eventType, payload)
	if err != nil {
		return eventbus.Event{}, false, err
	}
	return ev, true, nil
}

func releaseOrphanedOutpostHexes(
	ctx context.Context,
	tx pgx.Tx,
	factionID string,
	decayedOutpostH3 string,
	structures []domain.StructureDTO,
) error {
	disk, err := geo.GridDisk(decayedOutpostH3, 1)
	if err != nil {
		return err
	}
	stillCovered := make(map[string]struct{})
	for _, st := range structures {
		if st.Status != "active" || st.Kind != "outpost" {
			continue
		}
		otherDisk, err := geo.GridDisk(st.H3Index, 1)
		if err != nil {
			continue
		}
		for _, c := range otherDisk {
			stillCovered[c] = struct{}{}
		}
	}

	var toRelease []string
	for _, c := range disk {
		if _, ok := stillCovered[c]; !ok {
			toRelease = append(toRelease, c)
		}
	}
	sort.Strings(toRelease)
	if len(toRelease) == 0 {
		return nil
	}
	_, err = tx.Exec(ctx, `
		UPDATE hexes
		SET owner_faction_id = NULL
		WHERE h3_index = ANY($1) AND owner_faction_id = $2
	`, toRelease, factionID)
	return err
}
