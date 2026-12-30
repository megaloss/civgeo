package service

import (
	"context"
	"fmt"
	"testing"
	"time"

	"civ-server/internal/config"
	"civ-server/internal/domain"
	"civ-server/internal/eventbus"
	"civ-server/internal/geo"
)

func TestErasVIIIThroughXAndEndlessAscension(t *testing.T) {
	p7 := BuildEraProgress(10950)
	if p7.Era != 7 || p7.Name != "Eternal" || p7.NextEra != 8 || p7.NextEraName != "Starlight" || p7.NextThreshold != 20000 {
		t.Fatalf("unexpected era 7 progress: %+v", p7)
	}
	p8 := BuildEraProgress(25000)
	if p8.Era != 8 || p8.Name != "Starlight" || p8.NextEra != 9 || p8.NextThreshold != 40000 {
		t.Fatalf("unexpected era 8 progress: %+v", p8)
	}
	p9 := BuildEraProgress(50000)
	if p9.Era != 9 || p9.Name != "Mythic" || p9.NextEra != 10 || p9.NextThreshold != 75000 {
		t.Fatalf("unexpected era 9 progress: %+v", p9)
	}
	p10 := BuildEraProgress(80000)
	if p10.Era != 10 || p10.Name != "Celestial" || p10.NextEra != 11 || p10.NextThreshold != 100000 {
		t.Fatalf("unexpected era 10 progress: %+v", p10)
	}
	p11 := BuildEraProgress(112500)
	if p11.Era != 11 || p11.Name != "Celestial II" || p11.NextEra != 12 || p11.NextEraName != "Celestial III" || p11.NextThreshold != 125000 {
		t.Fatalf("unexpected ascension era 11 progress: %+v", p11)
	}
	if p11.ProgressPercent != 50 {
		t.Fatalf("expected 50%% in Celestial II, got %v", p11.ProgressPercent)
	}

	due := rewardsDueAtScore(130000, map[int]bool{2: true, 3: true, 4: true, 5: true, 6: true, 7: true})
	if len(due) != 5 { // eras 8, 9, 10, 11, 12
		t.Fatalf("expected 5 due rewards (8..12), got %+v", due)
	}
}

func TestSolarMultiplierAmsterdamDayNight(t *testing.T) {
	// Winter CET (UTC+1): 11:00 UTC = 12:00 CET (peak), 07:00 UTC = 08:00 CET (shoulder), 22:00 UTC = 23:00 CET (night)
	peak, day := SolarMultiplierForTime(time.Date(2026, 12, 27, 11, 0, 0, 0, time.UTC))
	if peak != 1.0 || !day {
		t.Fatalf("expected peak daytime 1.0/true, got %v/%v", peak, day)
	}
	sh, sday := SolarMultiplierForTime(time.Date(2026, 12, 27, 7, 0, 0, 0, time.UTC))
	if sh != 0.45 || !sday {
		t.Fatalf("expected shoulder 0.45/true, got %v/%v", sh, sday)
	}
	nt, nday := SolarMultiplierForTime(time.Date(2026, 12, 27, 22, 0, 0, 0, time.UTC))
	if nt != 0.0 || nday {
		t.Fatalf("expected night 0.0/false, got %v/%v", nt, nday)
	}
}

func TestEvaluatePlayerPowerGridNearestFirstOptionA(t *testing.T) {
	origin := "8a196bb062cffff"
	near := pickHexAlongRay(t, origin, 2)
	far := pickHexAlongRay(t, origin, 10)
	now := time.Date(2026, 12, 27, 11, 0, 0, 0, time.UTC)

	structs := []domain.StructureDTO{
		{ID: "pp-1", H3Index: origin, BuilderID: "p1", Kind: "power_plant", Status: "active", Level: 1, FuelWood: 10}, // +15 ⚡
		{ID: "ws-near", H3Index: near, BuilderID: "p1", Kind: "workshop", Status: "active", Level: 3},                 // 10 ⚡
		{ID: "ws-far", H3Index: far, BuilderID: "p1", Kind: "workshop", Status: "active", Level: 3},                   // 10 ⚡
	}
	owners := map[string]string{"pp-1": "p1", "ws-near": "p1", "ws-far": "p1"}

	eval := EvaluatePlayerPowerGrid(structs, owners, "p1", 0, now)
	if !eval.PoweredIDs["ws-near"] || eval.PoweredIDs["ws-far"] {
		t.Fatalf("expected nearest powered and furthest unpowered: %+v", eval.PoweredIDs)
	}
	if eval.Grid.Supply != 15 || eval.Grid.Demand != 20 || eval.Grid.UnpoweredCount != 1 {
		t.Fatalf("unexpected grid summary: %+v", eval.Grid)
	}

	// With a Lv.3 Solar plant providing battery capacity (240 Wh) bridging the 5 ⚡ deficit, both stay powered.
	night := time.Date(2026, 12, 27, 22, 0, 0, 0, time.UTC)
	battStructs := append(structs, domain.StructureDTO{ID: "pp-sol", H3Index: origin, BuilderID: "p1", Kind: "power_plant", Status: "active", Level: 3})
	owners["pp-sol"] = "p1"
	evalBatt := EvaluatePlayerPowerGrid(battStructs, owners, "p1", 10, night)
	if !evalBatt.PoweredIDs["ws-near"] || !evalBatt.PoweredIDs["ws-far"] {
		t.Fatalf("expected battery to bridge deficit: %+v", evalBatt.PoweredIDs)
	}
}

func TestPowerPlantRefuelUnpoweredAndCoalMarketPostgres(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	cfg := config.Config{VisionRadius: 2, InteractionRadius: 1, MaxAccuracyM: 100, MaxSpeedMPS: 35}
	bus := eventbus.NewInMemoryBus(nil)
	authSvc := NewAuthService(pool, "test-secret")
	structSvc := NewStructureService(pool, cfg, bus)
	marketSvc := NewMarketService(pool, cfg, bus)

	suffix := fmt.Sprintf("%d", time.Now().UnixNano()%1_000_000_000)
	const lat, lon = 52.2400, 4.6850
	h3Idx := insertEraLocationHex(t, ctx, pool, "power-coal-test", lat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	disk, _ := geo.GridDisk(h3Idx, 1)
	h3B := ""
	h3C := ""
	for _, c := range disk {
		if c == h3Idx {
			continue
		}
		if h3B == "" {
			h3B = c
		} else if h3C == "" {
			h3C = c
			break
		}
	}
	for _, c := range []string{h3B, h3C} {
		ctr, _ := geo.CellCenter(c)
		parent, _ := geo.ParentCell(c)
		_, _ = pool.Exec(ctx, `
			INSERT INTO hexes (h3_index, parent_h3, region_id, terrain_type, base_yields, center_lat, center_lon, geom)
			VALUES ($1, $2, 'power-coal-test', 'urban', '{"food":0,"wood":0,"stone":0,"science":0}'::jsonb, $3::double precision, $4::double precision,
			        ST_MakeEnvelope($4::double precision - 0.001, $3::double precision - 0.001, $4::double precision + 0.001, $3::double precision + 0.001, 4326))
			ON CONFLICT (h3_index) DO NOTHING
		`, c, parent, ctr.Lat, ctr.Lon)
	}

	reg, err := authSvc.Register(ctx, "pwr_"+suffix, "password123")
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	pid := reg.Player.ID
	fid := reg.Player.FactionID
	_, _ = pool.Exec(ctx, `
		UPDATE players
		SET last_h3 = $2, last_lat = $3, last_lon = $4,
		    last_location_at = now(), verified_location_at = now(),
		    last_reported_h3 = $2, last_reported_lat = $3, last_reported_lon = $4,
		    last_reported_at = now(), location_revalidation_required = FALSE,
		    coins = 200, resources = '{"food":20,"wood":60,"stone":40,"coal":25,"science":50}'::jsonb
		WHERE id = $1
	`, pid, h3Idx, lat, lon)
	for _, c := range []string{h3Idx, h3B, h3C} {
		_, _ = pool.Exec(ctx, `INSERT INTO hex_discoveries (player_id, h3_index, last_visited_at) VALUES ($1, $2, now()) ON CONFLICT DO NOTHING`, pid, c)
	}

	var ppID, wsID, mktID string
	_ = pool.QueryRow(ctx, `
		INSERT INTO structures (h3_index, faction_id, builder_id, kind, status, level, vision_radius, build_radius, cost, progress, completed_at)
		VALUES ($1, $2, $3, 'power_plant', 'active', 1, 2, 5, '{"food":0,"wood":55,"stone":45,"science":0}'::jsonb, '{"food":0,"wood":55,"stone":45,"science":0}'::jsonb, now())
		RETURNING id::text
	`, h3Idx, fid, pid).Scan(&ppID)
	_ = pool.QueryRow(ctx, `
		INSERT INTO structures (h3_index, faction_id, builder_id, kind, status, level, vision_radius, build_radius, cost, progress, last_produced_at, completed_at)
		VALUES ($1, $2, $3, 'workshop', 'active', 3, 2, 6, '{"food":0,"wood":40,"stone":20,"science":0}'::jsonb, '{"food":0,"wood":40,"stone":20,"science":0}'::jsonb, now() - interval '10 hours', now())
		RETURNING id::text
	`, h3B, fid, pid).Scan(&wsID)
	_ = pool.QueryRow(ctx, `
		INSERT INTO structures (h3_index, faction_id, builder_id, kind, status, level, vision_radius, build_radius, cost, progress, completed_at)
		VALUES ($1, $2, $3, 'market', 'active', 1, 2, 4, '{"food":0,"wood":50,"stone":40,"science":0}'::jsonb, '{"food":0,"wood":50,"stone":40,"science":0}'::jsonb, now())
		RETURNING id::text
	`, h3C, fid, pid).Scan(&mktID)

	t.Cleanup(func() {
		bg := context.Background()
		_, _ = pool.Exec(bg, `DELETE FROM market_listings WHERE seller_id = $1`, pid)
		_, _ = pool.Exec(bg, `DELETE FROM structures WHERE id = ANY($1)`, []string{ppID, wsID, mktID})
		_, _ = pool.Exec(bg, `DELETE FROM hexes WHERE h3_index = ANY($1)`, []string{h3B, h3C})
		_, _ = pool.Exec(bg, `DELETE FROM players WHERE id = $1`, pid)
	})

	// 1. Unfueled Power Plant -> Lv.3 Workshop cannot collect output.
	if _, err := structSvc.CollectStructureOutput(ctx, pid, wsID); err == nil {
		t.Fatal("expected structure_unpowered error on unfueled Lv.3 workshop")
	} else {
		requireSecurityErrorCode(t, err, "structure_unpowered")
	}

	// 2. Refuel Power Plant with Wood -> Lv.3 Workshop is now powered and collects cleanly.
	refuel, err := structSvc.RefuelPowerPlant(ctx, pid, ppID, 20, 0)
	if err != nil {
		t.Fatalf("RefuelPowerPlant: %v", err)
	}
	if refuel.WoodAdded != 20 || refuel.Structure.PowerOutput != 15 {
		t.Fatalf("unexpected refuel result: %+v", refuel)
	}
	if _, err := structSvc.CollectStructureOutput(ctx, pid, wsID); err != nil {
		t.Fatalf("expected CollectStructureOutput to succeed after refueling: %v", err)
	}

	// 3. Coal can be listed on Market!
	listed, err := marketSvc.CreateListing(ctx, pid, mktID, "coal", 10, 15)
	if err != nil || listed.Listing.Resource != "coal" {
		t.Fatalf("CreateListing coal failed: %+v err=%v", listed, err)
	}
}

func TestCoalPreservedAcrossHarvestBonusHelpers(t *testing.T) {
	base := domain.Resources{Food: 4, Wood: 5, Stone: 6, Coal: 5, Science: 2}
	stew, stewApplied := ApplyStewardHarvestBonus(domain.Resources{Coal: 5})
	if !stewApplied || stew.Coal != 6 {
		t.Fatalf("ApplyStewardHarvestBonus dropped/wrong coal: applied=%v got=%d want 6 (%+v)", stewApplied, stew.Coal, stew)
	}
	pct := ApplyPercentBonus(base, 20)
	if pct.Coal != 6 {
		t.Fatalf("ApplyPercentBonus dropped/wrong coal: got %d want 6 (%+v)", pct.Coal, pct)
	}
	techRes := ApplyTechHarvestBonus(base, PlayerTechBonuses{StoneHarvestPct: 20})
	if techRes.Coal != 6 {
		t.Fatalf("ApplyTechHarvestBonus dropped/wrong coal: got %d want 6 (%+v)", techRes.Coal, techRes)
	}
	autoRes := scaleAutopilotResources(base, 0.60)
	if autoRes.Coal != 3 {
		t.Fatalf("scaleAutopilotResources dropped/wrong coal: got %d want 3 (%+v)", autoRes.Coal, autoRes)
	}
	added, ok := addResourcesChecked(domain.Resources{Coal: 7}, base)
	if !ok || added.Coal != 12 {
		t.Fatalf("addResourcesChecked dropped/wrong coal: ok=%v got=%d want=12", ok, added.Coal)
	}
}

func TestPlayerHasCoalUnlocked(t *testing.T) {
	if playerHasCoalUnlocked(1, nil, 0) {
		t.Fatal("expected Era I with no tech/coal to stay locked")
	}
	if playerHasCoalUnlocked(4, []string{"masonry"}, 0) {
		t.Fatal("expected Era IV without steam_workshops to stay locked")
	}
	if !playerHasCoalUnlocked(5, nil, 0) {
		t.Fatal("expected Era V to unlock coal")
	}
	if !playerHasCoalUnlocked(2, []string{"steam_workshops"}, 0) {
		t.Fatal("expected steam_workshops to unlock coal")
	}
	if !playerHasCoalUnlocked(1, nil, 1) {
		t.Fatal("expected existing coal > 0 to unlock coal UI")
	}
}

func TestSlowWalkingAndHomeReturnAutoReanchorPostgres(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	cfg := config.Config{VisionRadius: 2, InteractionRadius: 1, MaxAccuracyM: 100, MaxSpeedMPS: 35}
	bus := eventbus.NewInMemoryBus(nil)
	authSvc := NewAuthService(pool, "test-secret")
	worldSvc := NewWorldService(pool, cfg, bus)

	suffix := fmt.Sprintf("%d", time.Now().UnixNano()%1_000_000_000)
	const homeLat, homeLon = 52.2500, 4.6950
	homeH3 := insertEraLocationHex(t, ctx, pool, "reanchor-test", homeLat, homeLon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	disk, _ := geo.GridDisk(homeH3, 2)
	for _, c := range disk {
		ctr, _ := geo.CellCenter(c)
		parent, _ := geo.ParentCell(c)
		_, _ = pool.Exec(ctx, `
			INSERT INTO hexes (h3_index, parent_h3, region_id, terrain_type, base_yields, center_lat, center_lon, geom)
			VALUES ($1, $2, 'reanchor-test', 'urban', '{"food":0,"wood":0,"stone":0,"science":0}'::jsonb, $3::double precision, $4::double precision,
			        ST_MakeEnvelope($4::double precision - 0.001, $3::double precision - 0.001, $4::double precision + 0.001, $3::double precision + 0.001, 4326))
			ON CONFLICT (h3_index) DO NOTHING
		`, c, parent, ctr.Lat, ctr.Lon)
	}
	farH3 := pickHexAlongRay(t, homeH3, 15)
	farCtr, _ := geo.CellCenter(farH3)
	farParent, _ := geo.ParentCell(farH3)
	_, _ = pool.Exec(ctx, `
		INSERT INTO hexes (h3_index, parent_h3, region_id, terrain_type, base_yields, center_lat, center_lon, geom)
		VALUES ($1, $2, 'reanchor-test', 'urban', '{"food":0,"wood":0,"stone":0,"science":0}'::jsonb, $3::double precision, $4::double precision,
		        ST_MakeEnvelope($4::double precision - 0.001, $3::double precision - 0.001, $4::double precision + 0.001, $3::double precision + 0.001, 4326))
		ON CONFLICT (h3_index) DO NOTHING
	`, farH3, farParent, farCtr.Lat, farCtr.Lon)

	reg, err := authSvc.Register(ctx, "reanc_"+suffix, "password123")
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	pid := reg.Player.ID
	fid := reg.Player.FactionID
	var hutID string
	_ = pool.QueryRow(ctx, `
		INSERT INTO structures (h3_index, faction_id, builder_id, kind, status, level, vision_radius, build_radius, cost, progress, completed_at)
		VALUES ($1, $2, $3, 'hut', 'active', 1, 5, 8, '{"food":0,"wood":15,"stone":5,"science":0}'::jsonb, '{"food":0,"wood":15,"stone":5,"science":0}'::jsonb, now())
		RETURNING id::text
	`, homeH3, fid, pid).Scan(&hutID)
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = pool.Exec(bg, `DELETE FROM structures WHERE id = $1`, hutID)
		_, _ = pool.Exec(bg, `DELETE FROM hexes WHERE region_id = 'reanchor-test'`)
		_, _ = pool.Exec(bg, `DELETE FROM players WHERE id = $1`, pid)
	})

	// 1. Slow walking (<15m per 6s tick) away from verified anchor (homeH3) after a drive to farH3
	// accumulates from raw baseline and auto-reanchors on step2 (~17.8m total).
	startLat, startLon := homeLat, homeLon
	_, _ = pool.Exec(ctx, `
		UPDATE players
		SET home_structure_id = $2,
		    last_h3 = $3, last_lat = $4, last_lon = $5,
		    last_location_at = now() - interval '120 seconds', verified_location_at = now() - interval '120 seconds',
		    last_reported_h3 = $6, last_reported_lat = $7, last_reported_lon = $8,
		    last_reported_at = now() - interval '6 seconds', location_revalidation_required = TRUE
		WHERE id = $1
	`, pid, hutID, homeH3, startLat, startLon, farH3, farCtr.Lat, farCtr.Lon)

	// Step ~8m north (still <15m): raw baseline must NOT advance, still flagged.
	step1Lat := farCtr.Lat + 0.000072 // ~8.0m
	resp1, err := worldSvc.UpdateLocation(ctx, pid, LocationRequest{Lat: step1Lat, Lon: farCtr.Lon, AccuracyM: 10})
	if err != nil {
		t.Fatalf("slow walk step1: %v", err)
	}
	if resp1.LocationRevalidated {
		t.Fatal("expected step1 (8m) to still await re-anchor")
	}
	// Backdate raw baseline by 6s so elapsed since original raw start is >= 6s without waiting.
	_, _ = pool.Exec(ctx, `UPDATE players SET last_reported_at = now() - interval '12 seconds' WHERE id = $1`, pid)
	step2Lat := farCtr.Lat + 0.000160 // ~17.8m total from original raw start
	resp2, err := worldSvc.UpdateLocation(ctx, pid, LocationRequest{Lat: step2Lat, Lon: farCtr.Lon, AccuracyM: 10})
	if err != nil {
		t.Fatalf("slow walk step2: %v", err)
	}
	if !resp2.LocationRevalidated {
		t.Fatal("expected slow walk step2 (~17.8m accumulated) to auto-reanchor")
	}

	// 2. Home return after driving from farH3 (stale gap > 90s): fix1 resets raw baseline to Home; fix2 clears revalidation.
	_, _ = pool.Exec(ctx, `
		UPDATE players
		SET last_h3 = $2, last_lat = $3, last_lon = $4,
		    last_location_at = now() - interval '120 seconds', verified_location_at = now() - interval '120 seconds',
		    last_reported_h3 = $2, last_reported_lat = $3, last_reported_lon = $4,
		    last_reported_at = now() - interval '120 seconds', location_revalidation_required = TRUE
		WHERE id = $1
	`, pid, farH3, farCtr.Lat, farCtr.Lon)
	hResp1, err := worldSvc.UpdateLocation(ctx, pid, LocationRequest{Lat: startLat, Lon: startLon, AccuracyM: 10})
	if err != nil {
		t.Fatalf("home return fix1: %v", err)
	}
	if hResp1.LocationRevalidated {
		t.Fatal("expected first jump back Home to set raw baseline without immediately revalidating")
	}
	_, _ = pool.Exec(ctx, `UPDATE players SET last_reported_at = now() - interval '6 seconds' WHERE id = $1`, pid)
	hResp2, err := worldSvc.UpdateLocation(ctx, pid, LocationRequest{Lat: startLat + 0.00003, Lon: startLon, AccuracyM: 10})
	if err != nil {
		t.Fatalf("home return fix2: %v", err)
	}
	if !hResp2.LocationRevalidated {
		t.Fatal("expected second consecutive Home fix to clear revalidation")
	}
}
