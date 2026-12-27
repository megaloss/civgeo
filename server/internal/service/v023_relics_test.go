package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"civ-server/internal/config"
	"civ-server/internal/eventbus"
	"civ-server/internal/geo"
)

func TestV023RelicDailyExpiryCET(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()

	cfg := config.Config{VisionRadius: 2, InteractionRadius: 1, MaxAccuracyM: 100, MaxSpeedMPS: 35}
	bus := eventbus.NewInMemoryBus(nil)
	authSvc := NewAuthService(pool, "test-secret")
	structSvc := NewStructureService(pool, cfg, bus)

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	const lat = 52.1850
	const lon = 4.6350
	homeH3 := insertEraLocationHex(t, ctx, pool, "v023-test-region", lat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")

	reg, err := authSvc.Register(ctx, "v023_p_"+suffix, "password123")
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	playerID := reg.Player.ID

	var hutID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO structures (h3_index, faction_id, builder_id, kind, status, level, vision_radius, build_radius, cost, progress, completed_at)
		VALUES ($1, $2, $3, 'hut', 'active', 3, 5, 12, '{}'::jsonb, '{}'::jsonb, now())
		RETURNING id::text
	`, homeH3, reg.Player.FactionID, playerID).Scan(&hutID); err != nil {
		t.Fatalf("insert lv3 hut: %v", err)
	}

	if _, err := pool.Exec(ctx, `
		UPDATE players
		SET home_structure_id = $2,
		    last_h3 = $3,
		    last_lat = $4,
		    last_lon = $5,
		    last_location_at = now(),
		    verified_location_at = now(),
		    last_reported_h3 = $3,
		    last_reported_lat = $4,
		    last_reported_lon = $5,
		    last_reported_at = now(),
		    location_revalidation_required = FALSE
		WHERE id = $1
	`, playerID, hutID, homeH3, lat, lon); err != nil {
		t.Fatalf("update player home & verified loc: %v", err)
	}

	if _, err := pool.Exec(ctx, `
		INSERT INTO hex_discoveries (player_id, h3_index, last_visited_at)
		VALUES ($1, $2, now())
		ON CONFLICT DO NOTHING
	`, playerID, homeH3); err != nil {
		t.Fatalf("insert discovery: %v", err)
	}

	var f1, f2, c1, c2 string
	if err := pool.QueryRow(ctx, `
		INSERT INTO findings (h3_index, lat, lon, kind, claim_mode, title, sprite_key, reward)
		VALUES ($1, $2, $3, 'ancient_ruin', 'per_player', 'Old Kettle Shrine', 'relic_copper_kettle', '{}'::jsonb)
		RETURNING id::text
	`, homeH3, lat, lon).Scan(&f1); err != nil {
		t.Fatalf("insert finding 1: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO findings (h3_index, lat, lon, kind, claim_mode, title, sprite_key, reward)
		VALUES ($1, $2, $3, 'rare_relic', 'exclusive', 'Sky Boots Vault', 'relic_winged_boots', '{}'::jsonb)
		RETURNING id::text
	`, homeH3, lat, lon).Scan(&f2); err != nil {
		t.Fatalf("insert finding 2: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO finding_claims (finding_id, player_id) VALUES ($1, $2) RETURNING id::text
	`, f1, playerID).Scan(&c1); err != nil {
		t.Fatalf("insert claim 1: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO finding_claims (finding_id, player_id) VALUES ($1, $2) RETURNING id::text
	`, f2, playerID).Scan(&c2); err != nil {
		t.Fatalf("insert claim 2: %v", err)
	}

	t.Cleanup(func() {
		bg := context.Background()
		_, _ = pool.Exec(bg, `DELETE FROM player_relic_slots WHERE player_id = $1`, playerID)
		_, _ = pool.Exec(bg, `DELETE FROM finding_claims WHERE player_id = $1`, playerID)
		_, _ = pool.Exec(bg, `DELETE FROM findings WHERE id = ANY($1)`, []string{f1, f2})
		_, _ = pool.Exec(bg, `DELETE FROM structures WHERE id = $1`, hutID)
		_, _ = pool.Exec(bg, `DELETE FROM players WHERE id = $1`, playerID)
	})

	// Slot relic 1 (copper kettle: +75 backpack cap).
	slotRes, err := structSvc.SlotRelic(ctx, playerID, 1, c1)
	if err != nil {
		t.Fatalf("slot relic 1: %v", err)
	}
	if len(slotRes.SlottedRelics) != 1 || slotRes.SlottedRelics[0].BuffType != "backpack_cap_bonus" {
		t.Fatalf("unexpected slotted relic: %+v", slotRes.SlottedRelics)
	}
	if slotRes.Player.BackpackCap != BackpackCapForHomeLevel(3)+75 {
		t.Fatalf("expected backpack cap %d with copper kettle, got %d", BackpackCapForHomeLevel(3)+75, slotRes.Player.BackpackCap)
	}
	wantExp := NextRelicDailyReset(slotRes.SlottedRelics[0].SlottedAt)
	if !slotRes.SlottedRelics[0].ExpiresAt.Equal(wantExp) {
		t.Fatalf("expected expires_at %s, got %s", wantExp, slotRes.SlottedRelics[0].ExpiresAt)
	}

	// Mid-day swap before 06:00 CET must return 429 slot_swap_cooldown.
	_, err = structSvc.SlotRelic(ctx, playerID, 1, c2)
	var appErr *AppError
	if !errors.As(err, &appErr) || appErr.Status != http.StatusTooManyRequests || appErr.Code != "slot_swap_cooldown" {
		t.Fatalf("expected 429 slot_swap_cooldown mid-day, got %v", err)
	}

	// Simulate 06:00 CET passing by backdating expires_at.
	if _, err := pool.Exec(ctx, `
		UPDATE player_relic_slots SET expires_at = now() - interval '1 minute' WHERE player_id = $1
	`, playerID); err != nil {
		t.Fatalf("backdate expires_at: %v", err)
	}

	// Slotting relic 2 now succeeds automatically and releases relic 1 back to Available (consumed_for IS NULL).
	slotRes2, err := structSvc.SlotRelic(ctx, playerID, 1, c2)
	if err != nil {
		t.Fatalf("slot relic 2 after expiry: %v", err)
	}
	if len(slotRes2.SlottedRelics) != 1 || slotRes2.SlottedRelics[0].BuffType != "tech_walk_pct" {
		t.Fatalf("unexpected relic 2 slot: %+v", slotRes2.SlottedRelics)
	}
	var consumed1 *string
	if err := pool.QueryRow(ctx, `SELECT consumed_for FROM finding_claims WHERE id = $1`, c1).Scan(&consumed1); err != nil {
		t.Fatalf("check c1 consumed_for: %v", err)
	}
	if consumed1 != nil {
		t.Fatalf("expected relic 1 released back to Available (NULL), got %v", *consumed1)
	}
}

func TestV023WatchtowerStormBreaksChainDB(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()

	authSvc := NewAuthService(pool, "test-secret")
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	const lat = 52.1950
	const lon = 4.6450
	homeH3 := insertEraLocationHex(t, ctx, pool, "v023-wt-region", lat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	wtH3 := pickHexAlongRay(t, homeH3, 6)
	outH3 := pickOuterHexAlong(t, homeH3, wtH3, 6, 10)
	for _, cell := range []string{wtH3, outH3} {
		ctr, _ := geo.CellCenter(cell)
		insertEraLocationHex(t, ctx, pool, "v023-wt-region", ctr.Lat, ctr.Lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	}

	reg, err := authSvc.Register(ctx, "v023_wt_"+suffix, "password123")
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	playerID := reg.Player.ID
	factionID := reg.Player.FactionID

	var hutID, wtID, outID, stormID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO structures (h3_index, faction_id, builder_id, kind, status, level, vision_radius, build_radius, cost, progress, completed_at)
		VALUES ($1, $2, $3, 'hut', 'active', 1, 5, 8, '{}'::jsonb, '{}'::jsonb, now())
		RETURNING id::text
	`, homeH3, factionID, playerID).Scan(&hutID); err != nil {
		t.Fatalf("insert hut: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO structures (h3_index, faction_id, builder_id, kind, status, level, vision_radius, build_radius, cost, progress, completed_at)
		VALUES ($1, $2, $3, 'watchtower', 'active', 1, 2, 8, '{}'::jsonb, '{}'::jsonb, now())
		RETURNING id::text
	`, wtH3, factionID, playerID).Scan(&wtID); err != nil {
		t.Fatalf("insert watchtower: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO structures (h3_index, faction_id, builder_id, kind, status, level, vision_radius, build_radius, cost, progress, completed_at)
		VALUES ($1, $2, $3, 'outpost', 'active', 1, 3, 12, '{}'::jsonb, '{}'::jsonb, now())
		RETURNING id::text
	`, outH3, factionID, playerID).Scan(&outID); err != nil {
		t.Fatalf("insert outpost: %v", err)
	}
	for _, sid := range []string{wtID, outID} {
		if _, err := pool.Exec(ctx, `
			INSERT INTO structure_shares (structure_id, player_id, wood, stone, food, granary_food_fed)
			VALUES ($1, $2, 10, 10, 0, 0)
		`, sid, playerID); err != nil {
			t.Fatalf("insert share for %s: %v", sid, err)
		}
	}

	t.Cleanup(func() {
		bg := context.Background()
		_, _ = pool.Exec(bg, `DELETE FROM polder_storms WHERE structure_id = $1`, wtID)
		_, _ = pool.Exec(bg, `DELETE FROM structure_shares WHERE player_id = $1`, playerID)
		_, _ = pool.Exec(bg, `DELETE FROM structures WHERE id = ANY($1)`, []string{hutID, wtID, outID})
		_, _ = pool.Exec(bg, `DELETE FROM players WHERE id = $1`, playerID)
	})

	// Before storm: both watchtower and outpost are connected.
	terr1, _, _, err := loadPlayerTerritory(ctx, pool, playerID, factionID, &hutID, false)
	if err != nil {
		t.Fatalf("loadPlayerTerritory before storm: %v", err)
	}
	if !terr1.ConnectedIDs[wtID] || !terr1.ConnectedIDs[outID] {
		t.Fatalf("expected wt and outpost connected before storm: %+v", terr1.ConnectedIDs)
	}

	// Activate Polder Storm on watchtower: both watchtower and downstream outpost disconnect.
	if err := pool.QueryRow(ctx, `
		INSERT INTO polder_storms (faction_id, structure_id, h3_index, title, calamity_kind, status, reward_coins, reward_era, steward_bonus_food, started_at, expires_at)
		VALUES ($1, $2, $3, 'Polder Storm', 'polder_storm', 'active', 15, 15, 10, now(), now() + interval '48 hours')
		RETURNING id::text
	`, factionID, wtID, wtH3).Scan(&stormID); err != nil {
		t.Fatalf("insert storm: %v", err)
	}
	terr2, structs2, _, err := loadPlayerTerritory(ctx, pool, playerID, factionID, &hutID, false)
	if err != nil {
		t.Fatalf("loadPlayerTerritory during storm: %v", err)
	}
	if terr2.ConnectedIDs[wtID] || terr2.ConnectedIDs[outID] {
		t.Fatalf("expected wt and downstream outpost disconnected during storm: %+v", terr2.ConnectedIDs)
	}
	// Stormed Watchtower's own hex (k=0) stays visible so players see the storm badge,
	// while its k=2 vision ring outside Home's k=5 disk remains hidden.
	visDuringStorm, err := loadVisibleWorldCells(ctx, pool, playerID, structs2, terr2.ConnectedIDs, 72)
	if err != nil {
		t.Fatalf("loadVisibleWorldCells during storm: %v", err)
	}
	if _, ok := visDuringStorm[wtH3]; !ok {
		t.Fatalf("expected stormed watchtower hex %s (k=0) to remain visible", wtH3)
	}
	blindedNeighbor := pickOuterHexAlong(t, homeH3, wtH3, 2, 7)
	if _, ok := visDuringStorm[blindedNeighbor]; ok {
		t.Fatalf("expected watchtower vision neighbor %s to remain blinded during storm", blindedNeighbor)
	}

	// Resolve storm: chain reconnects immediately.
	if _, err := pool.Exec(ctx, `UPDATE polder_storms SET status = 'resolved', resolved_at = now() WHERE id = $1`, stormID); err != nil {
		t.Fatalf("resolve storm: %v", err)
	}
	terr3, _, _, err := loadPlayerTerritory(ctx, pool, playerID, factionID, &hutID, false)
	if err != nil {
		t.Fatalf("loadPlayerTerritory after storm: %v", err)
	}
	if !terr3.ConnectedIDs[wtID] || !terr3.ConnectedIDs[outID] {
		t.Fatalf("expected wt and outpost reconnected after storm resolved: %+v", terr3.ConnectedIDs)
	}

	// Verify LoadFactionEconomy(ctx, pool, factionID, nil) auto-loads active structures and computes housing + territory pop.
	econ, err := LoadFactionEconomy(ctx, pool, factionID, nil)
	if err != nil {
		t.Fatalf("LoadFactionEconomy(nil): %v", err)
	}
	if econ.HousingPopulation < 5 || econ.Population < econ.HousingPopulation || econ.GranaryCap < 250 {
		t.Fatalf("expected LoadFactionEconomy(nil) to load active hut+outpost+watchtower, got %+v", econ)
	}
}

func TestV023BlueprintPlacerCanBuySoleFundedStructure(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()

	cfg := config.Config{VisionRadius: 2, InteractionRadius: 1, MaxAccuracyM: 100, MaxSpeedMPS: 35}
	bus := eventbus.NewInMemoryBus(nil)
	authSvc := NewAuthService(pool, "test-secret")
	structSvc := NewStructureService(pool, cfg, bus)

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	const lat = 52.2050
	const lon = 4.6550
	h3Idx := insertEraLocationHex(t, ctx, pool, "v023-sale-region", lat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")

	placerReg, err := authSvc.Register(ctx, "v023_placer_"+suffix, "password123")
	if err != nil {
		t.Fatalf("register placer: %v", err)
	}
	funderReg, err := authSvc.Register(ctx, "v023_funder_"+suffix, "password123")
	if err != nil {
		t.Fatalf("register funder: %v", err)
	}
	placerID := placerReg.Player.ID
	funderID := funderReg.Player.ID
	factionID := placerReg.Player.FactionID

	for _, pid := range []string{placerID, funderID} {
		_, _ = pool.Exec(ctx, `
			UPDATE players
			SET last_h3 = $2, last_lat = $3, last_lon = $4,
			    last_location_at = now(), verified_location_at = now(),
			    last_reported_h3 = $2, last_reported_lat = $3, last_reported_lon = $4,
			    last_reported_at = now(), location_revalidation_required = FALSE,
			    resources = '{"food":100,"wood":200,"stone":200,"science":50}'::jsonb
			WHERE id = $1
		`, pid, h3Idx, lat, lon)
		_, _ = pool.Exec(ctx, `
			INSERT INTO hex_discoveries (player_id, h3_index, last_visited_at)
			VALUES ($1, $2, now())
			ON CONFLICT DO NOTHING
		`, pid, h3Idx)
	}

	var stID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO structures (h3_index, faction_id, builder_id, kind, status, level, vision_radius, build_radius, cost, progress, sole_funded, completed_at)
		VALUES ($1, $2, $3, 'workshop', 'active', 1, 1, 4, '{"food":0,"wood":40,"stone":20,"science":0}'::jsonb, '{"food":0,"wood":40,"stone":20,"science":0}'::jsonb, TRUE, now())
		RETURNING id::text
	`, h3Idx, factionID, placerID).Scan(&stID); err != nil {
		t.Fatalf("insert workshop: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO structure_shares (structure_id, player_id, wood, stone, food, granary_food_fed)
		VALUES ($1, $2, 40, 20, 0, 0)
	`, stID, funderID); err != nil {
		t.Fatalf("insert funder share: %v", err)
	}

	t.Cleanup(func() {
		bg := context.Background()
		_, _ = pool.Exec(bg, `DELETE FROM structure_shares WHERE structure_id = $1`, stID)
		_, _ = pool.Exec(bg, `DELETE FROM structures WHERE id = $1`, stID)
		_, _ = pool.Exec(bg, `DELETE FROM players WHERE id = ANY($1)`, []string{placerID, funderID})
	})

	// Funder puts it on sale.
	if _, err := structSvc.PutStructureForSale(ctx, funderID, stID); err != nil {
		t.Fatalf("funder PutStructureForSale: %v", err)
	}

	// 0-resource blueprint placer cannot cancel sale.
	_, err = structSvc.CancelStructureSale(ctx, placerID, stID)
	var appErr *AppError
	if !errors.As(err, &appErr) || (appErr.Code != "not_sole_funded" && appErr.Code != "not_owner") {
		t.Fatalf("expected placer CancelStructureSale to fail with not_sole_funded/not_owner, got %v", err)
	}

	// Even if a third party takes Steward via Granary deposits, sole funder stays the seller.
	thirdReg, err := authSvc.Register(ctx, "v023_third_"+suffix, "password123")
	if err != nil {
		t.Fatalf("register third: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM players WHERE id = $1`, thirdReg.Player.ID)
	})
	_, _ = pool.Exec(ctx, `
		INSERT INTO structure_shares (structure_id, player_id, wood, stone, food, granary_food_fed)
		VALUES ($1, $2, 0, 0, 0, 200)
	`, stID, thirdReg.Player.ID)

	// Blueprint placer can buy it cleanly and sole funder receives the payout.
	buyRes, err := structSvc.BuyStructure(ctx, placerID, stID)
	if err != nil {
		t.Fatalf("placer BuyStructure: %v", err)
	}
	if buyRes.Structure.IsForSale || buyRes.Structure.BuilderID != placerID {
		t.Fatalf("unexpected bought structure: %+v", buyRes.Structure)
	}
	var funderWood int
	if err := pool.QueryRow(ctx, `SELECT (resources->>'wood')::int FROM players WHERE id = $1`, funderID).Scan(&funderWood); err != nil {
		t.Fatalf("read funder wood: %v", err)
	}
	if funderWood != 220 {
		t.Fatalf("expected sole funder to receive +20 Wood (total 220), got %d", funderWood)
	}
}

func TestV024GranaryNonOwnerNoShareAndMajorOwnerUpgrade(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()

	cfg := config.Config{VisionRadius: 2, InteractionRadius: 1, MaxAccuracyM: 100, MaxSpeedMPS: 35}
	bus := eventbus.NewInMemoryBus(nil)
	authSvc := NewAuthService(pool, "test-secret")
	structSvc := NewStructureService(pool, cfg, bus)

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	const lat = 52.2080
	const lon = 4.6610
	h3Idx := insertEraLocationHex(t, ctx, pool, "v024-rules-region", lat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")

	majorReg, err := authSvc.Register(ctx, "v24m_"+suffix, "password123")
	if err != nil {
		t.Fatalf("register major: %v", err)
	}
	minorReg, err := authSvc.Register(ctx, "v24n_"+suffix, "password123")
	if err != nil {
		t.Fatalf("register minor: %v", err)
	}
	bystanderReg, err := authSvc.Register(ctx, "v24b_"+suffix, "password123")
	if err != nil {
		t.Fatalf("register bystander: %v", err)
	}
	majorID := majorReg.Player.ID
	minorID := minorReg.Player.ID
	bystanderID := bystanderReg.Player.ID
	factionID := majorReg.Player.FactionID

	for _, pid := range []string{majorID, minorID, bystanderID} {
		_, _ = pool.Exec(ctx, `
			UPDATE players
			SET last_h3 = $2, last_lat = $3, last_lon = $4,
			    last_location_at = now(), verified_location_at = now(),
			    last_reported_h3 = $2, last_reported_lat = $3, last_reported_lon = $4,
			    last_reported_at = now(), location_revalidation_required = FALSE,
			    resources = '{"food":100,"wood":200,"stone":200,"science":50}'::jsonb
			WHERE id = $1
		`, pid, h3Idx, lat, lon)
		_, _ = pool.Exec(ctx, `
			INSERT INTO hex_discoveries (player_id, h3_index, last_visited_at)
			VALUES ($1, $2, now())
			ON CONFLICT DO NOTHING
		`, pid, h3Idx)
		_, _ = pool.Exec(ctx, `
			INSERT INTO player_techs (player_id, tech_id)
			VALUES ($1, 'steam_workshops')
			ON CONFLICT DO NOTHING
		`, pid)
	}
	// Ensure granary has headroom for Food deposit test.
	_, _ = pool.Exec(ctx, `UPDATE factions SET granary_food = 10 WHERE id = $1`, factionID)

	var stID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO structures (h3_index, faction_id, builder_id, kind, status, level, vision_radius, build_radius, cost, progress, sole_funded, completed_at)
		VALUES ($1, $2, $3, 'workshop', 'active', 1, 1, 4, '{"food":0,"wood":40,"stone":20,"science":0}'::jsonb, '{"food":0,"wood":40,"stone":20,"science":0}'::jsonb, FALSE, now())
		RETURNING id::text
	`, h3Idx, factionID, minorID).Scan(&stID); err != nil {
		t.Fatalf("insert workshop: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO structure_shares (structure_id, player_id, wood, stone, food, granary_food_fed)
		VALUES ($1, $2, 30, 20, 0, 0),
		       ($1, $3, 10, 0, 0, 0)
	`, stID, majorID, minorID); err != nil {
		t.Fatalf("insert shares: %v", err)
	}

	t.Cleanup(func() {
		bg := context.Background()
		_, _ = pool.Exec(bg, `DELETE FROM structure_shares WHERE structure_id = $1`, stID)
		_, _ = pool.Exec(bg, `DELETE FROM structures WHERE id = $1`, stID)
		_, _ = pool.Exec(bg, `DELETE FROM player_techs WHERE player_id = ANY($1)`, []string{majorID, minorID, bystanderID})
		_, _ = pool.Exec(bg, `DELETE FROM players WHERE id = ANY($1)`, []string{majorID, minorID, bystanderID})
	})

	// 1. Bystander deposits Food at non-owned workshop -> gets Era & Coins, but 0 share rows created.
	dep, err := structSvc.DepositFood(ctx, bystanderID, stID, 10)
	if err != nil {
		t.Fatalf("bystander DepositFood: %v", err)
	}
	if dep.FoodDeposited != 10 || dep.EraScoreGained <= 0 {
		t.Fatalf("expected Era/food credit on bystander deposit, got %+v", dep)
	}
	var bystanderShares int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM structure_shares WHERE structure_id = $1 AND player_id = $2`, stID, bystanderID).Scan(&bystanderShares); err != nil {
		t.Fatalf("count bystander shares: %v", err)
	}
	if bystanderShares != 0 {
		t.Fatalf("expected 0 structure_shares rows for non-owner granary deposit, got %d", bystanderShares)
	}

	// 2. Minor contributor (even if builder_id) cannot start upgrade.
	if _, err := structSvc.StartStructureUpgrade(ctx, minorID, stID); err == nil {
		t.Fatal("expected minor contributor blocked from StartStructureUpgrade")
	} else {
		requireSecurityErrorCode(t, err, "owner_required_for_upgrade")
	}

	// 3. Major owner can start upgrade.
	upg, err := structSvc.StartStructureUpgrade(ctx, majorID, stID)
	if err != nil {
		t.Fatalf("major StartStructureUpgrade: %v", err)
	}
	if upg.Structure.Status != "upgrading" {
		t.Fatalf("expected upgrading status, got %s", upg.Structure.Status)
	}

	// 4. Minor contributor cannot cancel upgrade; major owner can.
	if _, err := structSvc.CancelStructureUpgrade(ctx, minorID, stID); err == nil {
		t.Fatal("expected minor contributor blocked from CancelStructureUpgrade")
	} else {
		requireSecurityErrorCode(t, err, "owner_required_for_upgrade")
	}
	canceled, err := structSvc.CancelStructureUpgrade(ctx, majorID, stID)
	if err != nil {
		t.Fatalf("major CancelStructureUpgrade: %v", err)
	}
	if canceled.Structure.Status != "active" {
		t.Fatalf("expected active status after cancel, got %s", canceled.Structure.Status)
	}
}
