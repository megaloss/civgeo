package service

import (
	"context"
	"testing"
	"time"

	"civ-server/internal/config"
	"civ-server/internal/domain"
	"civ-server/internal/eventbus"
	"civ-server/internal/geo"
)

func TestStructureUpgradesAndPassiveOutputMath(t *testing.T) {
	spec, ok := FindNextStructureUpgrade("farm", 1)
	if !ok || spec.Title != "Windmill Estate" || spec.RequiredTech != "irrigation" {
		t.Fatalf("unexpected farm upgrade spec: %+v / %v", spec, ok)
	}
	if _, ok := FindNextStructureUpgrade("farm", 3); ok {
		t.Fatal("expected farm Lv.3 to be max level")
	}

	wsRes, wsCoins := ComputePassiveStructureOutput("workshop", 1, 10)
	if wsRes.Wood != 15 || wsRes.Stone != 10 || wsCoins != 0 {
		t.Fatalf("workshop Lv.1 10h output = %+v / %dc", wsRes, wsCoins)
	}
	acRes, _ := ComputePassiveStructureOutput("academy", 2, 10)
	if acRes.Science != 12 {
		t.Fatalf("academy Lv.2 10h science = %d, want 12", acRes.Science)
	}
	hbRes, hbCoins := ComputePassiveStructureOutput("harbor", 1, 10)
	if hbRes.Food != 12 || hbCoins != 4 {
		t.Fatalf("harbor Lv.1 10h output = %+v / %dc", hbRes, hbCoins)
	}
	// Cap at 72 hours.
	capped, _ := ComputePassiveStructureOutput("workshop", 1, 200)
	exact72, _ := ComputePassiveStructureOutput("workshop", 1, 72)
	if capped != exact72 {
		t.Fatalf("expected 72h cap, got %+v vs %+v", capped, exact72)
	}
}

func TestStructureUpgradesPostgresTerrainCollectAndUpgrade(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	playerID := createEraIntegrationPlayer(t, ctx, pool, "struct-upgrades-test", 1200)
	const lat = 52.1715
	const lon = 4.5825
	urbanCell := insertEraLocationHex(t, ctx, pool, "struct-upgrades-region", lat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	if _, err := pool.Exec(ctx, `UPDATE hexes SET terrain_type = 'urban' WHERE h3_index = $1`, urbanCell); err != nil {
		t.Fatal(err)
	}
	disk, err := geo.GridDisk(urbanCell, 1)
	if err != nil || len(disk) < 2 {
		t.Fatalf("disk: %v, %v", disk, err)
	}
	if _, err := pool.Exec(ctx, `
		UPDATE players
		SET resources = '{"food":300,"wood":400,"stone":400,"science":500}'::jsonb,
		    coins = 300,
		    last_h3 = $2, last_lat = $3, last_lon = $4,
		    verified_location_at = now(), last_location_at = now()
		WHERE id = $1
	`, playerID, urbanCell, lat, lon); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO hex_discoveries (player_id, h3_index, last_visited_at) VALUES ($1, $2, now())`, playerID, urbanCell); err != nil {
		t.Fatal(err)
	}
	// Insert Home Hut and unlock masonry + steam_workshops.
	var homeID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO structures (h3_index, faction_id, builder_id, kind, status, cost, progress, vision_radius, build_radius, level, completed_at)
		SELECT $1, faction_id, $2, 'hut', 'active', '{"food":0,"wood":15,"stone":5,"science":0}', '{"food":0,"wood":15,"stone":5,"science":0}', 5, 8, 1, now()
		FROM players WHERE id = $2
		RETURNING id::text
	`, urbanCell, playerID).Scan(&homeID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE players SET home_structure_id = $2 WHERE id = $1`, playerID, homeID); err != nil {
		t.Fatal(err)
	}
	for _, techID := range []string{"masonry", "steam_workshops"} {
		if _, err := pool.Exec(ctx, `INSERT INTO player_techs (player_id, tech_id) VALUES ($1, $2)`, playerID, techID); err != nil {
			t.Fatal(err)
		}
	}

	cfg := config.Config{VisionRadius: 1, InteractionRadius: 1, MaxAccuracyM: 100, MaxSpeedMPS: 35}
	svc := NewStructureService(pool, cfg, eventbus.NewInMemoryBus(nil))

	// Harbor rejected without adjacent water.
	if _, err := pool.Exec(ctx, `INSERT INTO player_techs (player_id, tech_id) VALUES ($1, 'currency_guilds')`, playerID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, playerID, urbanCell, "harbor"); err == nil {
		t.Fatal("expected harbor without water neighbor to fail")
	} else {
		requireSecurityErrorCode(t, err, "invalid_terrain")
	}

	// Place active workshop directly and test collect + upgrade.
	var wsID string
	past := time.Now().UTC().Add(-10 * time.Hour)
	if err := pool.QueryRow(ctx, `
		INSERT INTO structures (h3_index, faction_id, builder_id, kind, status, cost, progress, vision_radius, build_radius, level, completed_at, last_produced_at)
		SELECT $1, faction_id, $2, 'workshop', 'active', $3::jsonb, $3::jsonb, 1, 4, 1, $4, $4
		FROM players WHERE id = $2
		RETURNING id::text
	`, urbanCell, playerID, `{"food":0,"wood":40,"stone":20,"science":0}`, past).Scan(&wsID); err != nil {
		t.Fatal(err)
	}

	if _, err := pool.Exec(ctx, `
		INSERT INTO structure_shares (structure_id, player_id, wood, stone)
		VALUES ($1, $2, 40, 20)
	`, wsID, playerID); err != nil {
		t.Fatal(err)
	}

	// Keep backpack under the 250 cap before collecting, then check upgrade resources.
	if _, err := pool.Exec(ctx, `UPDATE players SET resources = '{"food":0,"wood":60,"stone":50,"science":0}'::jsonb WHERE id = $1`, playerID); err != nil {
		t.Fatal(err)
	}
	col, err := svc.CollectStructureOutput(ctx, playerID, wsID)
	if err != nil {
		t.Fatalf("collect workshop failed: %v", err)
	}
	if col.Collected.Wood < 15 || col.Collected.Stone < 10 {
		t.Fatalf("unexpected workshop collected output: %+v", col.Collected)
	}
	if !col.Structure.Connected || !col.Structure.InTerritory || col.Structure.StewardID == nil || col.Structure.MyShareScore <= 0 {
		t.Fatalf("collect workshop missing territory/share metadata: connected=%v inTerr=%v steward=%v share=%v",
			col.Structure.Connected, col.Structure.InTerritory, col.Structure.StewardID, col.Structure.MyShareScore)
	}

	upgStart, err := svc.UpgradeStructure(ctx, playerID, wsID)
	if err != nil {
		t.Fatalf("start upgrade workshop failed: %v", err)
	}
	if upgStart.Structure.Status != "upgrading" || upgStart.Title != "Steam Factory" {
		t.Fatalf("unexpected upgrade start response: %+v", upgStart)
	}
	upg, err := svc.ContributeUpgrade(ctx, playerID, wsID, domain.Resources{Wood: 60, Stone: 50}, 20)
	if err != nil {
		t.Fatalf("contribute upgrade workshop failed: %v", err)
	}
	if !upg.Completed || upg.Structure.Level != 2 || upg.EraScoreGained != UpgradeEraReward {
		t.Fatalf("unexpected upgrade response: %+v", upg)
	}
	if !upg.Structure.Connected || !upg.Structure.InTerritory || upg.Structure.StewardID == nil || upg.Structure.MyShareScore <= 0 {
		t.Fatalf("upgrade workshop missing territory/share metadata: connected=%v inTerr=%v steward=%v share=%v",
			upg.Structure.Connected, upg.Structure.InTerritory, upg.Structure.StewardID, upg.Structure.MyShareScore)
	}
}
