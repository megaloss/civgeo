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

func TestV022WalkMetersAndCalamityPicker(t *testing.T) {
	if got := WalkMetersForTechEra(1); got != 3000 {
		t.Fatalf("era 1 walk meters got %v want 3000", got)
	}
	if got := WalkMetersForTechEra(4); got != 20000 {
		t.Fatalf("era 4 walk meters got %v want 20000", got)
	}
	if got := WalkMetersForTechEra(7); got != 50000 {
		t.Fatalf("era 7 walk meters got %v want 50000", got)
	}
	sat := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC) // Saturday
	sun := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC) // Sunday
	mon := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC) // Monday
	if cd, mx := CalamityScheduleForTime(sat); cd != 6*time.Hour || mx != 3 {
		t.Fatalf("saturday schedule got (%v, %d), want (6h, 3)", cd, mx)
	}
	if cd, mx := CalamityScheduleForTime(sun); cd != 6*time.Hour || mx != 3 {
		t.Fatalf("sunday schedule got (%v, %d), want (6h, 3)", cd, mx)
	}
	if cd, mx := CalamityScheduleForTime(mon); cd != 24*time.Hour || mx != 1 {
		t.Fatalf("monday schedule got (%v, %d), want (24h, 1)", cd, mx)
	}
	ck, title := PickCalamityForStructure("academy", 0)
	if ck != "lice_outbreak" || title != "Royal Head Lice Outbreak" {
		t.Fatalf("unexpected academy calamity: %q %q", ck, title)
	}
	if _, fTitle := PickCalamityForStructure("farm", 0); fTitle != "Hungry Polder Locusts" {
		t.Fatalf("unexpected farm calamity: %q", fTitle)
	}
	kinds := []string{"lice_outbreak", "ink_gremlins", "locust_swarm", "cabbage_gnomes", "beaver_dam", "gale_sails", "duck_blockade", "driftwood_jam", "polder_storm"}
	seen := map[string]bool{}
	for _, k := range kinds {
		msg := CalamityResolutionMessage(k)
		if msg == "" {
			t.Fatalf("empty resolution message for %q", k)
		}
		if seen[msg] {
			t.Fatalf("duplicate resolution message for %q: %q", k, msg)
		}
		seen[msg] = true
	}
}

func TestV022ResearchScaffoldingCalamitiesAndStats(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()

	cfg := config.Config{VisionRadius: 2, InteractionRadius: 1, MaxAccuracyM: 100, MaxSpeedMPS: 35}
	bus := eventbus.NewInMemoryBus(nil)
	authSvc := NewAuthService(pool, "test-secret")
	worldSvc := NewWorldService(pool, cfg, bus)
	structSvc := NewStructureService(pool, cfg, bus)

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	const lat = 52.1750
	const lon = 4.6250
	homeH3 := insertEraLocationHex(t, ctx, pool, "v022-test-region", lat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	disk, err := geo.GridDisk(homeH3, 3)
	if err != nil {
		t.Fatalf("grid disk: %v", err)
	}
	for _, cell := range disk {
		if cell == homeH3 {
			continue
		}
		ctr, _ := geo.CellCenter(cell)
		insertEraLocationHex(t, ctx, pool, "v022-test-region", ctr.Lat, ctr.Lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	}
	var acadCell string
	for _, cell := range disk {
		if d, _ := geo.GridDistance(homeH3, cell); d == 2 {
			acadCell = cell
			break
		}
	}
	_, _ = pool.Exec(ctx, `UPDATE hexes SET terrain_type = 'urban' WHERE h3_index = $1`, acadCell)

	t.Cleanup(func() {
		bg := context.Background()
		_, _ = pool.Exec(bg, `DELETE FROM polder_storms WHERE h3_index = ANY($1)`, disk)
		_, _ = pool.Exec(bg, `DELETE FROM structures WHERE h3_index = ANY($1)`, disk)
		_, _ = pool.Exec(bg, `DELETE FROM players WHERE username LIKE 'v022_%_' || $1`, suffix)
	})

	ownerReg, err := authSvc.Register(ctx, "v022_owner_"+suffix, "password123")
	if err != nil {
		t.Fatalf("register owner: %v", err)
	}
	peerReg, err := authSvc.Register(ctx, "v022_peer_"+suffix, "password123")
	if err != nil {
		t.Fatalf("register peer: %v", err)
	}
	ownerID, peerID := ownerReg.Player.ID, peerReg.Player.ID
	homeCtr, _ := geo.CellCenter(homeH3)
	acadCtr, _ := geo.CellCenter(acadCell)

	for _, pid := range []string{ownerID, peerID} {
		_, _ = pool.Exec(ctx, `
			UPDATE players
			SET last_h3 = $1, last_lat = $2, last_lon = $3, verified_location_at = now(), last_location_at = now(),
			    resources = '{"food":50,"wood":150,"stone":150,"science":200}'::jsonb, coins = 150
			WHERE id = $4
		`, homeH3, homeCtr.Lat, homeCtr.Lon, pid)
		for _, cell := range disk {
			_, _ = pool.Exec(ctx, `
				INSERT INTO hex_discoveries (player_id, h3_index, last_visited_at)
				VALUES ($1, $2, now())
				ON CONFLICT (player_id, h3_index) DO UPDATE SET last_visited_at = now()
			`, pid, cell)
		}
	}

	// 1. Walk-to-research: start scouting (3km), advance partial, cancel -> 100% refund & walked_meters saved, restart & finish!
	rStart, err := worldSvc.ResearchTech(ctx, ownerID, "scouting")
	if err != nil {
		t.Fatalf("start scouting research: %v", err)
	}
	if !rStart.Started || rStart.Completed || rStart.Player.ActiveResearch == nil {
		t.Fatalf("expected active research started, got %+v", rStart)
	}
	if rStart.Player.Resources.Science != 160 {
		t.Fatalf("expected upfront 40 Science deducted (200->160), got %d", rStart.Player.Resources.Science)
	}
	// Simulate walking 1,200m.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if done, _, aErr := advanceActiveTechResearchTx(ctx, tx, ownerID, ownerReg.Player.Username, 1200, time.Now().UTC()); aErr != nil || done != "" {
		t.Fatalf("expected partial progress only: done=%q err=%v", done, aErr)
	}
	_ = tx.Commit(ctx)
	// Cancel refunds 40 Science while keeping 1,200m saved.
	rCancel, err := worldSvc.CancelTechResearch(ctx, ownerID)
	if err != nil {
		t.Fatalf("cancel research: %v", err)
	}
	if rCancel.Player.Resources.Science != 200 || rCancel.Player.ActiveResearch != nil {
		t.Fatalf("expected 100%% refund and no active research: %+v", rCancel.Player)
	}
	var savedM float64
	_ = pool.QueryRow(ctx, `SELECT walked_meters FROM player_tech_research WHERE player_id = $1 AND tech_id = 'scouting'`, ownerID).Scan(&savedM)
	if savedM != 1200 {
		t.Fatalf("expected 1200m saved after cancel, got %v", savedM)
	}
	// Restart and walk remaining 1,800m -> unlocks scouting!
	if _, err := worldSvc.ResearchTech(ctx, ownerID, "scouting"); err != nil {
		t.Fatalf("restart scouting: %v", err)
	}
	tx2, _ := pool.Begin(ctx)
	done, _, err := advanceActiveTechResearchTx(ctx, tx2, ownerID, ownerReg.Player.Username, 1800, time.Now().UTC())
	if err != nil || done != "Scouting" {
		t.Fatalf("expected Scouting completed, got done=%q err=%v", done, err)
	}
	_ = tx2.Commit(ctx)

	// 2. Two-step scaffolding upgrade: owner starts, non-owner blocked from starting, peer contributes, cancel refunds.
	if _, err := structSvc.PlaceHome(ctx, ownerID, homeH3); err != nil {
		t.Fatalf("place home: %v", err)
	}
	_, _ = pool.Exec(ctx, `INSERT INTO player_techs (player_id, tech_id) VALUES ($1, 'antiquities') ON CONFLICT DO NOTHING`, ownerID)
	for _, pid := range []string{ownerID, peerID} {
		_, _ = pool.Exec(ctx, `
			UPDATE players SET last_h3 = $1, last_lat = $2, last_lon = $3, verified_location_at = now(), last_location_at = now()
			WHERE id = $4
		`, acadCell, acadCtr.Lat, acadCtr.Lon, pid)
	}
	acad, err := structSvc.Create(ctx, ownerID, acadCell, "academy")
	if err != nil {
		t.Fatalf("create academy: %v", err)
	}
	if _, err := structSvc.Contribute(ctx, ownerID, acad.ID, domain.Resources{Wood: 35, Stone: 35}); err != nil {
		t.Fatalf("complete academy: %v", err)
	}
	// Non-owner blocked from starting upgrade.
	if _, err := structSvc.StartStructureUpgrade(ctx, peerID, acad.ID); err == nil {
		t.Fatal("expected non-owner blocked from starting upgrade")
	} else {
		requireSecurityErrorCode(t, err, "owner_required_for_upgrade")
	}
	// Owner starts upgrade scaffolding.
	upgStart, err := structSvc.StartStructureUpgrade(ctx, ownerID, acad.ID)
	if err != nil {
		t.Fatalf("owner start upgrade: %v", err)
	}
	if upgStart.Structure.Status != "upgrading" || upgStart.Structure.UpgradeTargetLevel == nil || *upgStart.Structure.UpgradeTargetLevel != 2 {
		t.Fatalf("unexpected scaffolding state: %+v", upgStart.Structure)
	}
	// Peer contributes partial amount -> cancel refunds peer 100% and restores active Lv.1.
	cPart, err := structSvc.ContributeUpgrade(ctx, peerID, acad.ID, domain.Resources{Wood: 10, Stone: 5}, 5)
	if err != nil {
		t.Fatalf("peer partial upgrade contribute: %v", err)
	}
	if cPart.Completed || cPart.Applied.Wood != 10 || cPart.CoinsApplied != 5 {
		t.Fatalf("unexpected partial contribute response: %+v", cPart)
	}
	if _, err := structSvc.CancelStructureUpgrade(ctx, ownerID, acad.ID); err != nil {
		t.Fatalf("cancel upgrade: %v", err)
	}
	var peerWoodAfterCancel, peerCoinsAfterCancel int
	_ = pool.QueryRow(ctx, `SELECT (resources->>'wood')::int, coins FROM players WHERE id = $1`, peerID).Scan(&peerWoodAfterCancel, &peerCoinsAfterCancel)
	if peerWoodAfterCancel != 150 || peerCoinsAfterCancel != 150 {
		t.Fatalf("expected peer 100%% refunded (150W, 150c), got %dW %dc", peerWoodAfterCancel, peerCoinsAfterCancel)
	}

	// 3. Fairy-tale calamity (Academy Royal Head Lice Outbreak) pauses CollectStructureOutput until free fix!
	var stormID string
	_, _ = pool.Exec(ctx, `UPDATE structures SET last_produced_at = now() - interval '10 hours' WHERE id = $1`, acad.ID)
	if err := pool.QueryRow(ctx, `
		INSERT INTO polder_storms (faction_id, structure_id, h3_index, title, calamity_kind, status, reward_coins, reward_era, steward_bonus_food, started_at, expires_at)
		SELECT faction_id, $1, $2, 'Royal Head Lice Outbreak', 'lice_outbreak', 'active', 15, 15, 15, now(), now() + interval '48 hours'
		FROM players WHERE id = $3
		RETURNING id::text
	`, acad.ID, acadCell, ownerID).Scan(&stormID); err != nil {
		t.Fatalf("insert calamity: %v", err)
	}
	if _, err := structSvc.CollectStructureOutput(ctx, ownerID, acad.ID); err == nil {
		t.Fatal("expected calamity_active block on collecting academy output")
	} else {
		requireSecurityErrorCode(t, err, "calamity_active")
	}
	resStorm, err := worldSvc.ResolvePolderStorm(ctx, peerID, stormID)
	if err != nil {
		t.Fatalf("resolve lice outbreak: %v", err)
	}
	if resStorm.CoinsGained != 15 || resStorm.EraScoreGained != 15 || resStorm.ResolutionMessage == "" || resStorm.CalamityKind != "lice_outbreak" {
		t.Fatalf("unexpected calamity reward: %+v", resStorm)
	}
	if _, err := structSvc.CollectStructureOutput(ctx, ownerID, acad.ID); err != nil {
		t.Fatalf("collect should succeed after calamity fixed: %v", err)
	}

	// 4. Stats returned in SocialHub.
	hub, err := worldSvc.GetSocialHub(ctx, peerID)
	if err != nil {
		t.Fatalf("get social hub: %v", err)
	}
	if hub.PlayerStats == nil || hub.FactionStats == nil || hub.PlayerStats.CalamitiesFixed != 1 {
		t.Fatalf("unexpected stats in hub: p=%+v f=%+v", hub.PlayerStats, hub.FactionStats)
	}
}
