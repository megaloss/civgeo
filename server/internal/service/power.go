package service

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"slices"
	"sort"
	"time"

	"civ-server/internal/domain"
	"civ-server/internal/geo"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	PowerHopperCap    = 120.0
	WoodBurnPerHour   = 1.0         // Lv.1 Boiler: 1 Wood/hr
	CoalBurnPerHour   = 1.0 / 3.0   // Lv.2 Station: 1 Coal = 3h
	WoodFallbackPerHr = 2.0         // Lv.2 Station emergency fallback: 2 Wood = 1h
)

// StructurePowerDemand returns the hourly electricity draw (in ⚡) for a structure.
// Lv.1 and Lv.2 structures always require 0 power; Lv.3+ require 5–12 ⚡, and Home Lv.5/Lv.6 draw 8/15 ⚡.
func StructurePowerDemand(kind string, level int) float64 {
	if kind == "hut" {
		switch {
		case level >= 6:
			return 15
		case level == 5:
			return 8
		default:
			return 0
		}
	}
	if level < 3 || kind == "power_plant" || kind == "warehouse" {
		return 0
	}
	switch kind {
	case "farm":
		return 6
	case "workshop":
		return 10
	case "academy":
		return 8
	case "tavern":
		return 6
	case "harbor":
		return 6
	case "market":
		return 6
	case "watchtower":
		return 5
	case "outpost":
		return 8
	case "monument":
		return 12
	default:
		return 6
	}
}

// SolarMultiplierForTime models real Europe/Amsterdam day/night solar output.
func SolarMultiplierForTime(now time.Time) (mult float64, isDaytime bool) {
	loc, err := time.LoadLocation("Europe/Amsterdam")
	if err != nil {
		loc = time.FixedZone("CET", 3600)
	}
	hr := now.In(loc).Hour()
	switch {
	case hr >= 9 && hr <= 17:
		return 1.0, true
	case (hr >= 7 && hr <= 8) || (hr >= 18 && hr <= 20):
		return 0.45, true
	default:
		return 0.0, false
	}
}

// PowerPlantBatteryCap returns battery storage (⚡·h) provided by an active Power Plant.
func PowerPlantBatteryCap(kind string, level int, status string) float64 {
	if kind != "power_plant" || status != "active" {
		return 0
	}
	switch {
	case level >= 4:
		return 400
	case level == 3:
		return 240
	default:
		return 0
	}
}

// PowerPlantOutput returns live ⚡ output for a power_plant considering status, calamities, fuel, and solar day/night.
func PowerPlantOutput(st domain.StructureDTO, now time.Time) float64 {
	if st.Kind != "power_plant" || st.Status != "active" {
		return 0
	}
	if st.ActiveCalamityID != nil && *st.ActiveCalamityID != "" {
		return 0
	}
	switch {
	case st.Level >= 4:
		return 120
	case st.Level == 3:
		mult, _ := SolarMultiplierForTime(now)
		return 60 * mult
	case st.Level == 2:
		if st.FuelCoal > 1e-6 || st.FuelWood > 1e-6 {
			return 35
		}
		return 0
	default:
		if st.FuelWood > 1e-6 {
			return 15
		}
		return 0
	}
}

// PowerAllocationResult summarizes Option A nearest-first power allocation for one player.
type PowerAllocationResult struct {
	Grid       domain.PlayerPowerGridDTO
	PoweredIDs map[string]bool
	OutputByID map[string]float64
	DemandByID map[string]float64
}

// EvaluatePlayerPowerGrid implements Option A (connected territory + nearest-first from active fueled Power Plants).
func EvaluatePlayerPowerGrid(
	structures []domain.StructureDTO,
	majorOwnerByID map[string]string,
	playerID string,
	batteryChargeWh float64,
	now time.Time,
) PowerAllocationResult {
	solarMult, isDay := SolarMultiplierForTime(now)
	res := PowerAllocationResult{
		Grid: domain.PlayerPowerGridDTO{
			SolarPct:  int(math.Round(solarMult * 100)),
			IsDaytime: isDay,
		},
		PoweredIDs: make(map[string]bool),
		OutputByID: make(map[string]float64),
		DemandByID: make(map[string]float64),
	}

	var plants []domain.StructureDTO
	var consumers []domain.StructureDTO
	for _, st := range structures {
		if st.Status != "active" {
			continue
		}
		ownerID := majorOwnerByID[st.ID]
		if ownerID == "" {
			ownerID = st.BuilderID
		}
		if ownerID != playerID {
			continue
		}
		if st.Kind == "power_plant" {
			out := PowerPlantOutput(st, now)
			res.OutputByID[st.ID] = out
			res.Grid.Supply += out
			res.Grid.BatteryCapWh += PowerPlantBatteryCap(st.Kind, st.Level, st.Status)
			if out > 0 {
				plants = append(plants, st)
			}
		}
		demand := StructurePowerDemand(st.Kind, st.Level)
		if demand > 0 {
			res.DemandByID[st.ID] = demand
			res.Grid.Demand += demand
			consumers = append(consumers, st)
		}
	}

	if batteryChargeWh < 0 {
		batteryChargeWh = 0
	}
	if batteryChargeWh > res.Grid.BatteryCapWh {
		batteryChargeWh = res.Grid.BatteryCapWh
	}
	res.Grid.BatteryChargeWh = batteryChargeWh

	// Sort consumers closest-to-furthest from nearest active generating Power Plant.
	distToPlant := func(c domain.StructureDTO) int {
		if len(plants) == 0 {
			return 1_000_000
		}
		best := 1_000_000
		for _, p := range plants {
			if d, err := geo.GridDistance(c.H3Index, p.H3Index); err == nil && d < best {
				best = d
			}
		}
		return best
	}
	sort.Slice(consumers, func(i, j int) bool {
		di, dj := distToPlant(consumers[i]), distToPlant(consumers[j])
		if di != dj {
			return di < dj
		}
		if consumers[i].Level != consumers[j].Level {
			return consumers[i].Level > consumers[j].Level
		}
		return consumers[i].CreatedAt.Before(consumers[j].CreatedAt)
	})

	available := res.Grid.Supply
	batteryLeft := batteryChargeWh
	for _, c := range consumers {
		d := res.DemandByID[c.ID]
		if available >= d-1e-9 {
			available -= d
			res.PoweredIDs[c.ID] = true
			res.Grid.PoweredCount++
		} else if available+batteryLeft >= d-1e-9 {
			need := d - available
			available = 0
			batteryLeft -= need
			res.PoweredIDs[c.ID] = true
			res.Grid.PoweredCount++
		} else {
			res.PoweredIDs[c.ID] = false
			res.Grid.UnpoweredCount++
		}
	}
	return res
}

func loadFactionStructuresForPower(ctx context.Context, q querier, factionID string) ([]domain.StructureDTO, map[string]string, error) {
	rows, err := q.Query(ctx, `
		SELECT id::text, h3_index, faction_id::text, builder_id::text, kind, status, level,
		       COALESCE(fuel_wood, 0), COALESCE(fuel_coal, 0), created_at
		FROM structures
		WHERE faction_id = $1 AND status = 'active'
		ORDER BY created_at ASC
	`, factionID)
	if err != nil {
		return nil, nil, err
	}
	var list []domain.StructureDTO
	var ids []string
	for rows.Next() {
		var st domain.StructureDTO
		if err := rows.Scan(&st.ID, &st.H3Index, &st.FactionID, &st.BuilderID, &st.Kind, &st.Status, &st.Level, &st.FuelWood, &st.FuelCoal, &st.CreatedAt); err != nil {
			rows.Close()
			return nil, nil, err
		}
		list = append(list, st)
		ids = append(ids, st.ID)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	if len(ids) == 0 {
		return list, map[string]string{}, nil
	}
	_ = populateStructureExtras(ctx, q, list)

	owners := make(map[string]string, len(ids))
	oRows, err := q.Query(ctx, `
		SELECT DISTINCT ON (structure_id) structure_id::text, player_id::text
		FROM structure_shares
		WHERE structure_id = ANY($1::uuid[]) AND (wood + stone + food) > 0
		ORDER BY structure_id,
		         (wood + stone + food) DESC,
		         (wood + stone + food + granary_food_fed * 1.5) DESC,
		         updated_at ASC,
		         player_id ASC
	`, ids)
	if err == nil {
		for oRows.Next() {
			var sid, pid string
			if oRows.Scan(&sid, &pid) == nil {
				owners[sid] = pid
			}
		}
		oRows.Close()
	}
	return list, owners, nil
}

func loadPlayerPowerGrid(ctx context.Context, q querier, playerID, factionID string, now time.Time) (*domain.PlayerPowerGridDTO, error) {
	var batt float64
	if err := q.QueryRow(ctx, `SELECT COALESCE(battery_charge_wh, 0) FROM players WHERE id = $1`, playerID).Scan(&batt); err != nil {
		return nil, err
	}
	list, owners, err := loadFactionStructuresForPower(ctx, q, factionID)
	if err != nil {
		return nil, err
	}
	res := EvaluatePlayerPowerGrid(list, owners, playerID, batt, now)
	return &res.Grid, nil
}

func isStructurePoweredNow(ctx context.Context, q querier, st domain.StructureDTO, now time.Time) (bool, error) {
	if StructurePowerDemand(st.Kind, st.Level) <= 0 {
		return true, nil
	}
	list, owners, err := loadFactionStructuresForPower(ctx, q, st.FactionID)
	if err != nil {
		return true, err
	}
	ownerID := owners[st.ID]
	if ownerID == "" {
		ownerID = st.BuilderID
	}
	var batt float64
	_ = q.QueryRow(ctx, `SELECT COALESCE(battery_charge_wh, 0) FROM players WHERE id = $1`, ownerID).Scan(&batt)
	eval := EvaluatePlayerPowerGrid(list, owners, ownerID, batt, now)
	powered, ok := eval.PoweredIDs[st.ID]
	if !ok {
		return true, nil
	}
	return powered, nil
}

// annotateStructuresPower attaches fuel, demand, output, and live is_powered fields onto StructureDTOs.
func annotateStructuresPower(ctx context.Context, q querier, factionID string, structures []domain.StructureDTO, now time.Time) {
	if len(structures) == 0 {
		return
	}
	list, owners, err := loadFactionStructuresForPower(ctx, q, factionID)
	if err != nil {
		return
	}
	byID := make(map[string]domain.StructureDTO, len(list))
	ownerSet := make(map[string]bool)
	for _, s := range list {
		byID[s.ID] = s
		if o := owners[s.ID]; o != "" {
			ownerSet[o] = true
		} else {
			ownerSet[s.BuilderID] = true
		}
	}
	evalByOwner := make(map[string]PowerAllocationResult, len(ownerSet))
	for oid := range ownerSet {
		var batt float64
		_ = q.QueryRow(ctx, `SELECT COALESCE(battery_charge_wh, 0) FROM players WHERE id = $1`, oid).Scan(&batt)
		evalByOwner[oid] = EvaluatePlayerPowerGrid(list, owners, oid, batt, now)
	}
	for i := range structures {
		s := &structures[i]
		if src, ok := byID[s.ID]; ok {
			s.FuelWood = src.FuelWood
			s.FuelCoal = src.FuelCoal
		}
		if s.Kind == "power_plant" && s.Status == "active" {
			s.PowerOutput = PowerPlantOutput(*s, now)
		}
		demand := StructurePowerDemand(s.Kind, s.Level)
		if demand > 0 && s.Status == "active" {
			s.PowerDemand = demand
			oid := owners[s.ID]
			if oid == "" {
				oid = s.BuilderID
			}
			if eval, ok := evalByOwner[oid]; ok {
				p := eval.PoweredIDs[s.ID]
				s.IsPowered = &p
			}
		}
	}
}

// ProcessPowerTick burns hourly fuel on Lv.1/Lv.2 Power Plants and updates players' Battery Banks.
func ProcessPowerTick(ctx context.Context, pool *pgxpool.Pool, now time.Time) error {
	if pool == nil {
		return nil
	}
	fRows, err := pool.Query(ctx, `SELECT id::text FROM factions`)
	if err != nil {
		return err
	}
	var fIDs []string
	for fRows.Next() {
		var id string
		if fRows.Scan(&id) == nil {
			fIDs = append(fIDs, id)
		}
	}
	fRows.Close()

	for _, fid := range fIDs {
		list, owners, err := loadFactionStructuresForPower(ctx, pool, fid)
		if err != nil {
			return err
		}
		// Burn fuel on active Lv.1/Lv.2 Power Plants (up to 6h catch-up per tick).
		for _, st := range list {
			if st.Kind != "power_plant" || st.Status != "active" || st.Level >= 3 {
				continue
			}
			if st.ActiveCalamityID != nil && *st.ActiveCalamityID != "" {
				continue
			}
			var lastTick *time.Time
			_ = pool.QueryRow(ctx, `SELECT last_power_tick_at FROM structures WHERE id = $1`, st.ID).Scan(&lastTick)
			if lastTick == nil {
				_, _ = pool.Exec(ctx, `UPDATE structures SET last_power_tick_at = $1 WHERE id = $2`, now, st.ID)
				continue
			}
			hrs := now.Sub(*lastTick).Hours()
			if hrs < 0.25 {
				continue
			}
			if hrs > 6 {
				hrs = 6
			}
			fw, fc := st.FuelWood, st.FuelCoal
			if st.Level == 1 {
				burn := WoodBurnPerHour * hrs
				fw = math.Max(0, fw-burn)
			} else {
				needCoal := CoalBurnPerHour * hrs
				if fc >= needCoal {
					fc -= needCoal
				} else {
					remRatio := (needCoal - fc) / needCoal
					fc = 0
					fw = math.Max(0, fw-WoodFallbackPerHr*hrs*remRatio)
				}
			}
			_, _ = pool.Exec(ctx, `
				UPDATE structures SET fuel_wood = $1, fuel_coal = $2, last_power_tick_at = $3 WHERE id = $4
			`, fw, fc, now, st.ID)
		}

		// Update battery charge for owners who have battery capacity.
		ownerSet := make(map[string]bool)
		for _, st := range list {
			o := owners[st.ID]
			if o == "" {
				o = st.BuilderID
			}
			ownerSet[o] = true
		}
		for oid := range ownerSet {
			var batt float64
			var lastBTick *time.Time
			if err := pool.QueryRow(ctx, `SELECT COALESCE(battery_charge_wh, 0), last_battery_tick_at FROM players WHERE id = $1`, oid).Scan(&batt, &lastBTick); err != nil {
				continue
			}
			eval := EvaluatePlayerPowerGrid(list, owners, oid, batt, now)
			if eval.Grid.BatteryCapWh <= 0 {
				continue
			}
			if lastBTick == nil {
				_, _ = pool.Exec(ctx, `UPDATE players SET last_battery_tick_at = $1 WHERE id = $2`, now, oid)
				continue
			}
			hrs := now.Sub(*lastBTick).Hours()
			if hrs < 0.25 {
				continue
			}
			if hrs > 6 {
				hrs = 6
			}
			net := (eval.Grid.Supply - eval.Grid.Demand) * hrs
			newBatt := math.Max(0, math.Min(eval.Grid.BatteryCapWh, batt+net))
			_, _ = pool.Exec(ctx, `UPDATE players SET battery_charge_wh = $1, last_battery_tick_at = $2 WHERE id = $3`, newBatt, now, oid)
		}
	}
	return nil
}

// RefuelPowerPlantResponse is returned after adding Wood or Coal fuel to a Power Plant hopper.
type RefuelPowerPlantResponse struct {
	Structure      domain.StructureDTO  `json:"structure"`
	WoodAdded      int                  `json:"wood_added"`
	CoalAdded      int                  `json:"coal_added"`
	EraScoreGained int                  `json:"era_score_gained"`
	Player         domain.PlayerProfile `json:"player"`
}

// RefuelPowerPlant loads Wood or Coal into an active Lv.1/Lv.2 Power Plant (k <= 1).
func (s *StructureService) RefuelPowerPlant(ctx context.Context, playerID, structureID string, wood, coal int) (RefuelPowerPlantResponse, error) {
	if _, err := uuid.Parse(structureID); err != nil {
		return RefuelPowerPlantResponse{}, newAppError(http.StatusBadRequest, "invalid_structure_id", "structure id must be a UUID")
	}
	if wood < 0 || coal < 0 || (wood == 0 && coal == 0) {
		return RefuelPowerPlantResponse{}, newAppError(http.StatusBadRequest, "invalid_amount", "specify positive Wood or Coal to add")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return RefuelPowerPlantResponse{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var st domain.StructureDTO
	var costRaw, progRaw []byte
	err = tx.QueryRow(ctx, `
		SELECT id::text, h3_index, faction_id::text, builder_id::text, kind, status,
		       cost, progress, vision_radius, build_radius, level,
		       COALESCE(fuel_wood, 0), COALESCE(fuel_coal, 0), created_at, completed_at
		FROM structures WHERE id = $1 FOR UPDATE
	`, structureID).Scan(
		&st.ID, &st.H3Index, &st.FactionID, &st.BuilderID, &st.Kind, &st.Status,
		&costRaw, &progRaw, &st.VisionRadius, &st.BuildRadius, &st.Level,
		&st.FuelWood, &st.FuelCoal, &st.CreatedAt, &st.CompletedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return RefuelPowerPlantResponse{}, newAppError(http.StatusNotFound, "structure_not_found", "structure does not exist")
		}
		return RefuelPowerPlantResponse{}, err
	}
	if st.Kind != "power_plant" || st.Status != "active" {
		return RefuelPowerPlantResponse{}, newAppError(http.StatusConflict, "not_power_plant", "only active Power Plants accept fuel")
	}
	if st.Level >= 3 {
		return RefuelPowerPlantResponse{}, newAppError(http.StatusConflict, "clean_energy_plant", "Solar Arrays and Starlight Cores do not need fuel")
	}

	var factionID string
	var lastH3, homeID *string
	var resRaw []byte
	if err := tx.QueryRow(ctx, `
		SELECT faction_id::text, home_structure_id::text, resources,
		       CASE WHEN `+freshVerifiedLocationSQL+` THEN last_h3 ELSE NULL END
		FROM players WHERE id = $1 FOR UPDATE
	`, playerID).Scan(&factionID, &homeID, &resRaw, &lastH3); err != nil {
		return RefuelPowerPlantResponse{}, err
	}
	if factionID != st.FactionID {
		return RefuelPowerPlantResponse{}, newAppError(http.StatusForbidden, "wrong_faction", "wrong faction")
	}
	if lastH3 == nil || *lastH3 == "" {
		return RefuelPowerPlantResponse{}, newAppError(http.StatusBadRequest, "location_required", "report your location before refueling")
	}
	if dist, dErr := geo.GridDistance(*lastH3, st.H3Index); dErr != nil || dist > s.cfg.InteractionRadius {
		return RefuelPowerPlantResponse{}, newAppError(http.StatusForbidden, "too_far", "walk closer (k <= 1) to refuel this Power Plant")
	}

	var res domain.Resources
	if err := json.Unmarshal(resRaw, &res); err != nil {
		return RefuelPowerPlantResponse{}, err
	}
	if st.Level == 1 && coal > 0 {
		coal = 0
	}
	addWood := wood
	if maxW := int(math.Floor(PowerHopperCap - st.FuelWood)); addWood > maxW {
		addWood = maxW
	}
	if addWood > res.Wood {
		addWood = res.Wood
	}
	addCoal := coal
	if maxC := int(math.Floor(PowerHopperCap - st.FuelCoal)); addCoal > maxC {
		addCoal = maxC
	}
	if addCoal > res.Coal {
		addCoal = res.Coal
	}
	if addWood <= 0 && addCoal <= 0 {
		return RefuelPowerPlantResponse{}, newAppError(http.StatusConflict, "cannot_refuel", "not enough fuel or hopper is already full (120 max)")
	}

	res.Wood -= addWood
	res.Coal -= addCoal
	st.FuelWood += float64(addWood)
	st.FuelCoal += float64(addCoal)
	eraGain := (addWood + addCoal + 9) / 10
	newResRaw, _ := json.Marshal(res)
	if _, err := tx.Exec(ctx, `UPDATE players SET resources = $1, era_score = era_score + $2 WHERE id = $3`, newResRaw, eraGain, playerID); err != nil {
		return RefuelPowerPlantResponse{}, err
	}
	if _, err := grantEraRewards(ctx, tx, playerID); err != nil {
		return RefuelPowerPlantResponse{}, err
	}
	now := time.Now().UTC()
	if _, err := tx.Exec(ctx, `
		UPDATE structures SET fuel_wood = $1, fuel_coal = $2, last_power_tick_at = COALESCE(last_power_tick_at, $3)
		WHERE id = $4
	`, st.FuelWood, st.FuelCoal, now, st.ID); err != nil {
		return RefuelPowerPlantResponse{}, err
	}

	_ = json.Unmarshal(costRaw, &st.Cost)
	_ = json.Unmarshal(progRaw, &st.Progress)
	st.PowerOutput = PowerPlantOutput(st, now)
	_ = populateStructureTerritoryAndShares(ctx, tx, playerID, factionID, homeID, &st)
	if err := tx.Commit(ctx); err != nil {
		return RefuelPowerPlantResponse{}, err
	}
	profile, err := loadPlayerProfile(ctx, s.pool, playerID)
	if err != nil {
		return RefuelPowerPlantResponse{}, err
	}
	return RefuelPowerPlantResponse{
		Structure:      st,
		WoodAdded:      addWood,
		CoalAdded:      addCoal,
		EraScoreGained: eraGain,
		Player:         profile,
	}, nil
}

// playerHasCoalUnlocked gates Coal nodes and Coal UI until Era V (Sovereign),
// steam_workshops tech, or the player already holding Coal (> 0).
func playerHasCoalUnlocked(era int, unlockedTechs []string, coalQty int) bool {
	if era >= 5 || coalQty > 0 {
		return true
	}
	return slices.Contains(unlockedTechs, "steam_workshops")
}

// maskLockedCoalHexes hides ore_coal node details from players who have not yet unlocked Coal.
func maskLockedCoalHexes(hexes []domain.HexDTO, unlocked bool) {
	if unlocked {
		return
	}
	for i := range hexes {
		if hexes[i].ResourceNode != nil && *hexes[i].ResourceNode == "ore_coal" {
			hexes[i].ResourceNode = nil
			hexes[i].BaseYields = &domain.Resources{}
			hexes[i].NextHarvestAt = nil
		}
	}
}
