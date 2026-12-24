package service

import (
	"context"
	"testing"
	"time"

	"civ-server/internal/config"
	"civ-server/internal/eventbus"
	"civ-server/internal/geo"
)

// The two points are in different H3 cells but only about 12m apart. This
// makes the old reward-free revalidation drift visible without relying on a
// large teleport.
const (
	fixedAnchorLat = 55.12332961896746
	fixedAnchorLon = 7.234355955875911
	fixedDriftLat  = 55.1234362239783
	fixedDriftLon  = 7.234334333514405
)

func TestLocationPostgresRepeatedNearAnchorReportsCannotDriftTrust(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	playerID := createEraIntegrationPlayer(t, ctx, pool, "security-fixed-anchor", 100)
	anchorCell := insertEraLocationHex(t, ctx, pool, "security-fixed-anchor-test", fixedAnchorLat, fixedAnchorLon, `{"food":0,"wood":5,"stone":0,"science":0}`, "tree_oak")
	driftCell := insertEraLocationHex(t, ctx, pool, "security-fixed-anchor-test", fixedDriftLat, fixedDriftLon, `{"food":0,"wood":5,"stone":0,"science":0}`, "tree_oak")
	if anchorCell == driftCell {
		t.Fatal("fixture points must be in different H3 cells")
	}
	if distance := geo.HaversineMeters(fixedAnchorLat, fixedAnchorLon, fixedDriftLat, fixedDriftLon); distance >= 15 {
		t.Fatalf("fixture distance=%fm, want sub-15m drift", distance)
	}
	verifiedAt := time.Now().UTC().Add(-31 * time.Second).Truncate(time.Microsecond)
	if _, err := pool.Exec(ctx, `
		UPDATE players SET last_reported_h3 = $2, last_reported_lat = $3,
		       last_reported_lon = $4, last_reported_at = $5,
		       last_h3 = $2, last_lat = $3, last_lon = $4,
		       verified_location_at = $5, last_location_at = $5,
		       location_revalidation_required = FALSE
		WHERE id = $1
	`, playerID, anchorCell, fixedAnchorLat, fixedAnchorLon, verifiedAt); err != nil {
		t.Fatal(err)
	}
	world := NewWorldService(pool, config.Config{VisionRadius: 0, InteractionRadius: 0, MaxAccuracyM: 100, MaxSpeedMPS: 35}, eventbus.NewInMemoryBus(nil))

	for attempt := 0; attempt < 3; attempt++ {
		response, err := world.UpdateLocation(ctx, playerID, LocationRequest{Lat: fixedDriftLat, Lon: fixedDriftLon, AccuracyM: 10})
		if err != nil {
			t.Fatal(err)
		}
		if response.MovementAccepted || response.DistanceGainedM != 0 || len(response.NewlyDiscoveredH3) != 0 || len(response.Hexes) != 0 || response.Player.EraScore != 100 {
			t.Fatalf("revalidation %d granted gameplay state: %+v", attempt+1, response)
		}
		if response.CurrentH3 != anchorCell || response.Player.LastH3 == nil || *response.Player.LastH3 != anchorCell || response.Player.LastLat == nil || *response.Player.LastLat != fixedAnchorLat || response.Player.LastLon == nil || *response.Player.LastLon != fixedAnchorLon {
			t.Fatalf("revalidation %d moved returned anchor: %+v", attempt+1, response)
		}
		for _, cell := range response.InRangeH3 {
			if cell == driftCell {
				t.Fatalf("revalidation %d authorized drifted interaction cell", attempt+1)
			}
		}
		// Keep the next report on the stale side of the cadence while leaving
		// the verified anchor itself unchanged.
		if _, err := pool.Exec(ctx, `UPDATE players SET verified_location_at = now() - interval '31 seconds', last_location_at = now() - interval '31 seconds' WHERE id = $1`, playerID); err != nil {
			t.Fatal(err)
		}
	}

	var rawH3, verifiedH3 *string
	var rawLat, rawLon, verifiedLat, verifiedLon float64
	var required bool
	var discoveries, claims int
	var walked float64
	if err := pool.QueryRow(ctx, `
		SELECT last_reported_h3, last_reported_lat, last_reported_lon,
		       last_h3, last_lat, last_lon, location_revalidation_required,
		       (SELECT count(*) FROM hex_discoveries WHERE player_id = $1),
		       (SELECT count(*) FROM player_era_rewards WHERE player_id = $1),
		       walked_meters
		FROM players WHERE id = $1
	`, playerID).Scan(&rawH3, &rawLat, &rawLon, &verifiedH3, &verifiedLat, &verifiedLon, &required, &discoveries, &claims, &walked); err != nil {
		t.Fatal(err)
	}
	if rawH3 == nil || *rawH3 != anchorCell || rawLat != fixedAnchorLat || rawLon != fixedAnchorLon || verifiedH3 == nil || *verifiedH3 != anchorCell || verifiedLat != fixedAnchorLat || verifiedLon != fixedAnchorLon || required || discoveries != 0 || claims != 0 || walked != 0 {
		t.Fatalf("revalidation drifted persisted trust: raw=%v/%v/%v verified=%v/%v/%v required=%v discoveries=%d claims=%d walked=%v", rawH3, rawLat, rawLon, verifiedH3, verifiedLat, verifiedLon, required, discoveries, claims, walked)
	}
	if _, err := pool.Exec(ctx, `UPDATE players SET verified_location_at = now(), last_location_at = now(), location_revalidation_required = FALSE WHERE id = $1`, playerID); err != nil {
		t.Fatal(err)
	}
	// The drifted cell is visible only for this assertion's action authorization;
	// proximity must still reject it because the trusted anchor did not move.
	if _, err := pool.Exec(ctx, `INSERT INTO hex_discoveries (player_id, h3_index, last_visited_at) VALUES ($1, $2, now())`, playerID, driftCell); err != nil {
		t.Fatal(err)
	}
	if _, err := world.HarvestHex(ctx, playerID, driftCell); err == nil {
		t.Fatal("drifted anchor authorized harvest")
	} else {
		requireSecurityErrorCode(t, err, "too_far")
	}
}

func TestLocationPostgresZeroCreditThenNearAnchorKeepsOriginalCoordinates(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	playerID := createEraIntegrationPlayer(t, ctx, pool, "security-zero-fixed-anchor", 100)
	anchorCell := insertEraLocationHex(t, ctx, pool, "security-zero-fixed-anchor-test", fixedAnchorLat+0.01, fixedAnchorLon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	driftCell := insertEraLocationHex(t, ctx, pool, "security-zero-fixed-anchor-test", fixedDriftLat+0.01, fixedDriftLon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	jumpLat := fixedAnchorLat + 0.0109 // about 100m in ten seconds: no walking/cycling credit
	insertEraLocationHex(t, ctx, pool, "security-zero-fixed-anchor-test", jumpLat, fixedAnchorLon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	at := time.Now().UTC().Add(-10 * time.Second).Truncate(time.Microsecond)
	if _, err := pool.Exec(ctx, `
		UPDATE players SET last_reported_h3 = $2, last_reported_lat = $3,
		       last_reported_lon = $4, last_reported_at = $5,
		       last_h3 = $2, last_lat = $3, last_lon = $4,
		       verified_location_at = $5, last_location_at = $5
		WHERE id = $1
	`, playerID, anchorCell, fixedAnchorLat+0.01, fixedAnchorLon, at); err != nil {
		t.Fatal(err)
	}
	world := NewWorldService(pool, config.Config{VisionRadius: 0, InteractionRadius: 0, MaxAccuracyM: 100, MaxSpeedMPS: 35}, eventbus.NewInMemoryBus(nil))
	zero, err := world.UpdateLocation(ctx, playerID, LocationRequest{Lat: jumpLat, Lon: fixedAnchorLon, AccuracyM: 10})
	if err != nil {
		t.Fatal(err)
	}
	if zero.MovementAccepted || zero.DistanceGainedM != 0 || zero.Player.EraScore != 100 {
		t.Fatalf("zero-credit report gained rewards: %+v", zero)
	}
	near, err := world.UpdateLocation(ctx, playerID, LocationRequest{Lat: fixedDriftLat + 0.01, Lon: fixedDriftLon, AccuracyM: 10})
	if err != nil {
		t.Fatal(err)
	}
	if near.MovementAccepted || near.CurrentH3 != anchorCell || near.Player.LastH3 == nil || *near.Player.LastH3 != anchorCell || near.Player.LastLat == nil || *near.Player.LastLat != fixedAnchorLat+0.01 || near.Player.LastLon == nil || *near.Player.LastLon != fixedAnchorLon || near.DistanceGainedM != 0 || len(near.NewlyDiscoveredH3) != 0 {
		t.Fatalf("zero-credit recovery moved anchor: %+v", near)
	}
	var rawH3, verifiedH3 *string
	var rawLat, verifiedLat float64
	if err := pool.QueryRow(ctx, `SELECT last_reported_h3, last_reported_lat, last_h3, last_lat FROM players WHERE id = $1`, playerID).Scan(&rawH3, &rawLat, &verifiedH3, &verifiedLat); err != nil {
		t.Fatal(err)
	}
	if rawH3 == nil || *rawH3 != anchorCell || rawLat != fixedAnchorLat+0.01 || verifiedH3 == nil || *verifiedH3 != anchorCell || verifiedLat != fixedAnchorLat+0.01 {
		t.Fatalf("zero-credit recovery persisted drift: raw=%v/%v verified=%v/%v", rawH3, rawLat, verifiedH3, verifiedLat)
	}
	if driftCell == anchorCell {
		t.Fatal("fixture cells unexpectedly match")
	}
}
