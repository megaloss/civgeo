package service

import (
	"context"
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"time"

	"civ-server/internal/geo"
)

func TestSpawnRotationScheduleFixedCET(t *testing.T) {
	// Sunday 2026-12-27 03:59 UTC == 04:59 CET (1 minute before rotation)
	beforeSun := time.Date(2026, 12, 27, 3, 59, 0, 0, time.UTC)
	wantPrevDaily := time.Date(2026, 12, 26, 4, 0, 0, 0, time.UTC)
	wantPrevWeekly := time.Date(2026, 12, 20, 4, 0, 0, 0, time.UTC)
	if got := MostRecentDailyFishRotation(beforeSun); !got.Equal(wantPrevDaily) {
		t.Fatalf("beforeSun daily: want %v got %v", wantPrevDaily, got)
	}
	if got := MostRecentWeeklyNodeRotation(beforeSun); !got.Equal(wantPrevWeekly) {
		t.Fatalf("beforeSun weekly: want %v got %v", wantPrevWeekly, got)
	}

	// Sunday 2026-12-27 04:00 UTC == 05:00 CET (exact rotation tick)
	atSun := time.Date(2026, 12, 27, 4, 0, 0, 0, time.UTC)
	if got := MostRecentDailyFishRotation(atSun); !got.Equal(atSun) {
		t.Fatalf("atSun daily: want %v got %v", atSun, got)
	}
	if got := MostRecentWeeklyNodeRotation(atSun); !got.Equal(atSun) {
		t.Fatalf("atSun weekly: want %v got %v", atSun, got)
	}

	// Wednesday 2026-12-30 12:00 UTC == 13:00 CET
	midWeek := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	wantWedDaily := time.Date(2026, 12, 30, 4, 0, 0, 0, time.UTC)
	if got := MostRecentDailyFishRotation(midWeek); !got.Equal(wantWedDaily) {
		t.Fatalf("midWeek daily: want %v got %v", wantWedDaily, got)
	}
	if got := MostRecentWeeklyNodeRotation(midWeek); !got.Equal(atSun) {
		t.Fatalf("midWeek weekly: want %v got %v", atSun, got)
	}
}

func TestRollWanderingSpawnProducesClassicAndLuckTiers(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	seenKinds := make(map[string]int)
	jackpots := 0
	luckies := 0

	for i := 0; i < 500; i++ {
		tpl := rollWanderingSpawn(rng)
		if tpl.Kind == "" || tpl.Title == "" || tpl.Era <= 0 {
			t.Fatalf("invalid wandering template: %+v", tpl)
		}
		if tpl.Coins <= 0 && tpl.Resources.Food+tpl.Resources.Wood+tpl.Resources.Stone+tpl.Resources.Science <= 0 {
			t.Fatalf("empty wandering reward: %+v", tpl)
		}
		seenKinds[tpl.Kind]++
		if strings.Contains(tpl.Title, "(Jackpot!)") {
			jackpots++
		}
		if strings.Contains(tpl.Title, "(Lucky!)") {
			luckies++
		}
	}

	for _, kind := range []string{
		"merchant_cart",
		"storm_driftwood",
		"wandering_scholar",
		"lucky_leprechaun",
		"golden_goose",
		"lost_caravan",
		"mysterious_peddler",
	} {
		if seenKinds[kind] == 0 {
			t.Fatalf("expected wandering kind %q to appear in 500 rolls, counts=%v", kind, seenKinds)
		}
	}
	if jackpots == 0 || luckies == 0 {
		t.Fatalf("expected both Lucky and Jackpot rolls, got luckies=%d jackpots=%d", luckies, jackpots)
	}
}

func TestRotateFishingAndNaturalNodesPostgres(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()

	// Build a clean synthetic patch well away from other test coordinates.
	const baseLat = 52.2650
	const baseLon = 4.6950
	centerCell, err := geo.LatLngToCell(baseLat, baseLon)
	if err != nil {
		t.Fatalf("LatLngToCell: %v", err)
	}
	disk, err := geo.GridDisk(centerCell, 4)
	if err != nil {
		t.Fatalf("GridDisk: %v", err)
	}
	if len(disk) < 35 {
		t.Fatalf("expected large disk, got %d", len(disk))
	}

	// Ensure clean region for our isolated rotation assertions.
	const regionID = "spawn-rot-test"
	if _, err := pool.Exec(ctx, `
		INSERT INTO regions (id, name, min_lat, max_lat, min_lon, max_lon)
		VALUES ($1, $1, $2, $3, $4, $5)
		ON CONFLICT (id) DO NOTHING
	`, regionID, baseLat-0.1, baseLat+0.1, baseLon-0.1, baseLon+0.1); err != nil {
		t.Fatalf("insert region: %v", err)
	}
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = pool.Exec(bg, `DELETE FROM wandering_spawns WHERE h3_index = ANY($1)`, disk)
		_, _ = pool.Exec(bg, `DELETE FROM findings WHERE h3_index = ANY($1)`, disk)
		_, _ = pool.Exec(bg, `DELETE FROM structures WHERE h3_index = ANY($1)`, disk)
		_, _ = pool.Exec(bg, `DELETE FROM hexes WHERE region_id = $1`, regionID)
		_, _ = pool.Exec(bg, `DELETE FROM regions WHERE id = $1`, regionID)
	})

	// Isolate our synthetic disk so rotation doesn't touch other test rows.
	waterSet := make(map[string]bool)
	civicCell := disk[0]
	structCell := disk[1]
	findingCell := disk[2]
	for i, cell := range disk {
		terrain := "forest"
		node := (*string)(nil)
		yields := `{"food":0,"wood":0,"stone":0,"science":0}`
		if i == 0 {
			terrain = "urban"
			s := "civic_study"
			node = &s
			yields = `{"food":0,"wood":0,"stone":0,"science":4}`
		} else if i >= 3 && i <= 14 {
			terrain = "water"
			waterSet[cell] = true
		} else if i%3 == 0 {
			terrain = "urban"
		} else if i%3 == 1 {
			terrain = "farmland"
		}
		ctr, _ := geo.CellCenter(cell)
		parent, _ := geo.ParentCell(cell)
		_, err := pool.Exec(ctx, `
			INSERT INTO hexes (
				h3_index, parent_h3, region_id, terrain_type, base_yields, resource_node,
				has_public_path, center_lat, center_lon, geom
			)
			VALUES (
				$1, $2, $3, $4, $5::jsonb, $6,
				TRUE,
				$7::double precision, $8::double precision,
				ST_MakeEnvelope(
					$8::double precision - 0.001, $7::double precision - 0.001,
					$8::double precision + 0.001, $7::double precision + 0.001,
					4326
				)
			)
			ON CONFLICT (h3_index) DO UPDATE SET
				region_id = EXCLUDED.region_id,
				terrain_type = EXCLUDED.terrain_type,
				base_yields = EXCLUDED.base_yields,
				resource_node = EXCLUDED.resource_node,
				has_public_path = TRUE
		`, cell, parent, regionID, terrain, yields, node, ctr.Lat, ctr.Lon)
		if err != nil {
			t.Fatalf("insert hex %s: %v", cell, err)
		}
	}

	// Add a finding on findingCell to verify rotation skips it.
	fCtr, _ := geo.CellCenter(findingCell)
	if _, err := pool.Exec(ctx, `
		INSERT INTO findings (h3_index, kind, claim_mode, title, osm_id, reward, lat, lon)
		VALUES ($1, 'resource_cache', 'per_player', 'Test Cache', $2, '{"food":5,"wood":5,"stone":0,"science":0}'::jsonb, $3::double precision, $4::double precision)
	`, findingCell, "test/rot/"+findingCell, fCtr.Lat, fCtr.Lon); err != nil {
		t.Fatalf("insert finding: %v", err)
	}

	// Put a structure on structCell (needs a faction + player).
	authSvc := NewAuthService(pool, "test-secret")
	reg, err := authSvc.Register(ctx, fmt.Sprintf("spwnrot_%d", time.Now().UnixNano()%1_000_000_000), "password123")
	if err != nil {
		t.Fatalf("register player: %v", err)
	}
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = pool.Exec(bg, `DELETE FROM structures WHERE builder_id = $1`, reg.Player.ID)
		_, _ = pool.Exec(bg, `DELETE FROM players WHERE id = $1`, reg.Player.ID)
	})
	if _, err := pool.Exec(ctx, `
		INSERT INTO structures (h3_index, faction_id, builder_id, kind, status, level, vision_radius, build_radius, cost, progress, completed_at)
		VALUES ($1, $2, $3, 'watchtower', 'active', 1, 2, 8, '{"food":0,"wood":30,"stone":15,"science":0}'::jsonb, '{"food":0,"wood":30,"stone":15,"science":0}'::jsonb, now())
	`, structCell, reg.Player.FactionID, reg.Player.ID); err != nil {
		t.Fatalf("insert structure: %v", err)
	}

	fishCount1, err := RotateFishingSpots(ctx, pool, 101)
	if err != nil {
		t.Fatalf("RotateFishingSpots seed 101: %v", err)
	}
	if fishCount1 == 0 {
		t.Fatalf("expected > 0 fishing spots placed")
	}

	// Verify civic_study is preserved and all placed food_fish inside our disk are on water hexes.
	var civicNode string
	if err := pool.QueryRow(ctx, `SELECT resource_node FROM hexes WHERE h3_index = $1`, civicCell).Scan(&civicNode); err != nil {
		t.Fatalf("read civic cell: %v", err)
	}
	if civicNode != "civic_study" {
		t.Fatalf("expected civic_study preserved, got %q", civicNode)
	}

	rows, err := pool.Query(ctx, `SELECT h3_index, terrain_type FROM hexes WHERE region_id = $1 AND resource_node = 'food_fish'`, regionID)
	if err != nil {
		t.Fatalf("query fish: %v", err)
	}
	fishSet1 := make(map[string]bool)
	for rows.Next() {
		var h, terr string
		_ = rows.Scan(&h, &terr)
		if terr != "water" {
			t.Fatalf("food_fish placed on non-water terrain %q (%s)", terr, h)
		}
		fishSet1[h] = true
	}
	rows.Close()

	// Rotate natural nodes and confirm civic_study & food_fish untouched, occupied hexes empty.
	nodeCount, err := RotateNaturalResourceNodes(ctx, pool, 202)
	if err != nil {
		t.Fatalf("RotateNaturalResourceNodes: %v", err)
	}
	if nodeCount == 0 {
		t.Fatalf("expected > 0 natural nodes placed")
	}

	var structNode, findingNode *string
	_ = pool.QueryRow(ctx, `SELECT resource_node FROM hexes WHERE h3_index = $1`, structCell).Scan(&structNode)
	_ = pool.QueryRow(ctx, `SELECT resource_node FROM hexes WHERE h3_index = $1`, findingCell).Scan(&findingNode)
	if structNode != nil || findingNode != nil {
		t.Fatalf("expected occupied hexes skipped, got struct=%v finding=%v", structNode, findingNode)
	}
	if err := pool.QueryRow(ctx, `SELECT resource_node FROM hexes WHERE h3_index = $1`, civicCell).Scan(&civicNode); err != nil || civicNode != "civic_study" {
		t.Fatalf("expected civic_study still preserved after natural node rotation, got %q (%v)", civicNode, err)
	}

	var fishAfter int
	_ = pool.QueryRow(ctx, `SELECT COUNT(*) FROM hexes WHERE region_id = $1 AND resource_node = 'food_fish'`, regionID).Scan(&fishAfter)
	if fishAfter != len(fishSet1) {
		t.Fatalf("expected food_fish untouched by natural node rotation: before=%d after=%d", len(fishSet1), fishAfter)
	}

	// EnsureWanderingSpawns creates valid spawns up to MaxActiveWanderingSpawns.
	if err := EnsureWanderingSpawns(ctx, pool, time.Now().UTC()); err != nil {
		t.Fatalf("EnsureWanderingSpawns: %v", err)
	}
	var spawnCount int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM wandering_spawns WHERE expires_at > now()`).Scan(&spawnCount); err != nil {
		t.Fatalf("count wandering_spawns: %v", err)
	}
	if spawnCount == 0 || spawnCount > MaxActiveWanderingSpawns {
		t.Fatalf("unexpected wandering spawn count: %d (max %d)", spawnCount, MaxActiveWanderingSpawns)
	}
}
