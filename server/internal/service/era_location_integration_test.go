package service

import (
	"context"
	"testing"
	"time"

	"civ-server/internal/config"
	"civ-server/internal/domain"
	"civ-server/internal/eventbus"
	"civ-server/internal/geo"
	"github.com/jackc/pgx/v5/pgxpool"
)

func insertEraLocationHex(t *testing.T, ctx context.Context, pool *pgxpool.Pool, regionID string, lat, lon float64, yields string, node string) string {
	t.Helper()
	cell, err := geo.LatLngToCell(lat, lon)
	if err != nil {
		t.Fatal(err)
	}
	parent, err := geo.ParentCell(cell)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO regions (id, name, min_lat, max_lat, min_lon, max_lon)
		VALUES ($1, $1, $2, $3, $4, $5)
		ON CONFLICT (id) DO UPDATE SET
			name = EXCLUDED.name,
			min_lat = EXCLUDED.min_lat,
			max_lat = EXCLUDED.max_lat,
			min_lon = EXCLUDED.min_lon,
			max_lon = EXCLUDED.max_lon
	`, regionID, lat-0.1, lat+0.1, lon-0.1, lon+0.1); err != nil {
		t.Fatal(err)
	}
	// A region can be shared by several fixture hexes. Cleanups run in LIFO
	// order, so each hex cleanup runs before its region cleanup. The region is
	// removed only after the last fixture hex in that region has been deleted.
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), `
			DELETE FROM regions
			WHERE id = $1
			  AND NOT EXISTS (SELECT 1 FROM hexes WHERE region_id = $1)
		`, regionID); err != nil {
			t.Errorf("clean up era location region %s: %v", regionID, err)
		}
	})

	// Remove a stale row and its dependent fixture data before inserting. This
	// prevents a previous failed run from silently supplying old yields/nodes.
	if _, err := pool.Exec(ctx, `DELETE FROM hexes WHERE h3_index = $1`, cell); err != nil {
		t.Fatalf("remove stale era location hex %s: %v", cell, err)
	}
	var insertedCell string
	if err := pool.QueryRow(ctx, `
		INSERT INTO hexes (
			h3_index, parent_h3, region_id, terrain_type, base_yields, resource_node,
			center_lat, center_lon, geom
		) VALUES (
			$1, $2, $3, 'forest', $4::jsonb, NULLIF($5, ''),
			$6::double precision, $7::double precision,
			ST_MakeEnvelope(
				$7::double precision - 0.001, $6::double precision - 0.001,
				$7::double precision + 0.001, $6::double precision + 0.001,
				4326
			)
		)
		RETURNING h3_index
	`, cell, parent, regionID, yields, node, lat, lon).Scan(&insertedCell); err != nil {
		t.Fatalf("insert era location hex %s: %v", cell, err)
	}
	if insertedCell != cell {
		t.Fatalf("inserted era location hex = %s, want %s", insertedCell, cell)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), `DELETE FROM hexes WHERE h3_index = $1`, cell); err != nil {
			t.Errorf("clean up era location hex %s: %v", cell, err)
		}
	})
	return cell
}

// Cross Pioneer through both UpdateLocation score awards: a 500m milestone (+5)
// and one first discovery (+5), starting at 90. This also checks that the later
// discovery inventory update cannot overwrite the milestone/Era reward writes.
func TestEraRewardsPostgresUpdateLocationCombinesScoreAwards(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	playerID := createEraIntegrationPlayer(t, ctx, pool, "era-location", 90)
	cell := insertEraLocationHex(t, ctx, pool, "era-location-test", 52.0185, 4.4325, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	previousCell, err := geo.LatLngToCell(52.0187, 4.4325)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		UPDATE players
		SET walked_meters = 495, milestone_500m_count = 0, milestone_2km_count = 0,
		    last_reported_h3 = $2, last_reported_lat = 52.0187, last_reported_lon = 4.4325, last_reported_at = $3
		WHERE id = $1
	`, playerID, previousCell, time.Now().UTC().Add(-10*time.Second)); err != nil {
		t.Fatal(err)
	}

	bus := eventbus.NewInMemoryBus(nil)
	world := NewWorldService(pool, config.Config{VisionRadius: 0, InteractionRadius: 0, MaxAccuracyM: 100, MaxSpeedMPS: 35, DevMode: true}, bus)
	response, err := world.UpdateLocation(ctx, playerID, LocationRequest{Lat: 52.0185, Lon: 4.4325, AccuracyM: 10})
	if err != nil {
		t.Fatal(err)
	}
	if response.Player.EraScore != 100 || response.Player.EraProgress.Era != 2 {
		t.Fatalf("location profile: score=%d era=%+v", response.Player.EraScore, response.Player.EraProgress)
	}
	if len(response.MilestonesUnlocked) != 1 || response.MilestonesUnlocked[0] != "supply_cart_500m" {
		t.Fatalf("location milestones: %+v", response.MilestonesUnlocked)
	}
	if len(response.NewlyDiscoveredH3) != 1 || response.NewlyDiscoveredH3[0] != cell {
		t.Fatalf("location discoveries: %+v, want %s", response.NewlyDiscoveredH3, cell)
	}
	resources, claims := readEraIntegrationState(t, ctx, pool, playerID)
	want := domain.Resources{Food: 25, Wood: 35, Stone: 23, Science: 12}
	if resources != want || claims != 1 {
		t.Fatalf("location reward: resources=%+v claims=%d, want %+v/1", resources, claims, want)
	}
}

// Exercises a real gameplay score writer at the exact Pioneer boundary.
func TestEraRewardsPostgresRealHarvestAtPioneerThreshold(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	playerID := createEraIntegrationPlayer(t, ctx, pool, "era-harvest", 98)
	cell := insertEraLocationHex(t, ctx, pool, "era-harvest-test", 52.0185, 4.4325, `{"food":0,"wood":5,"stone":0,"science":0}`, "tree_oak")
	if _, err := pool.Exec(ctx, `INSERT INTO hex_discoveries (player_id, h3_index, last_visited_at) VALUES ($1, $2, now())`, playerID, cell); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		UPDATE players SET last_h3 = $2, last_lat = 52.0185, last_lon = 4.4325,
		       verified_location_at = now(), last_location_at = now()
		WHERE id = $1
	`, playerID, cell); err != nil {
		t.Fatal(err)
	}

	bus := eventbus.NewInMemoryBus(nil)
	world := NewWorldService(pool, config.Config{VisionRadius: 1, InteractionRadius: 1, MaxAccuracyM: 100, MaxSpeedMPS: 35}, bus)
	response, err := world.HarvestHex(ctx, playerID, cell)
	if err != nil {
		t.Fatal(err)
	}
	if response.Player.EraScore != 100 || response.Player.EraProgress.Era != 2 {
		t.Fatalf("harvest profile: score=%d era=%+v", response.Player.EraScore, response.Player.EraProgress)
	}
	resources, claims := readEraIntegrationState(t, ctx, pool, playerID)
	want := domain.Resources{Food: 20, Wood: 35, Stone: 20, Science: 10}
	if resources != want || claims != 1 {
		t.Fatalf("harvest reward: resources=%+v claims=%d, want %+v/1", resources, claims, want)
	}
}
