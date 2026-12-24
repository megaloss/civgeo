package service

import (
	"context"
	"testing"
	"time"

	"civ-server/internal/config"
	"civ-server/internal/eventbus"
)

func TestLocationPostgresStaleBaselineCannotTeleport(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	playerID := createEraIntegrationPlayer(t, ctx, pool, "security-stale", 100)
	const lat = 52.0185
	const lon = 4.4325
	startCell := insertEraLocationHex(t, ctx, pool, "security-stale-test", lat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	baselineAt := time.Now().UTC().Add(-3 * time.Minute).Truncate(time.Microsecond)
	if _, err := pool.Exec(ctx, `
		UPDATE players SET last_reported_h3 = $2, last_reported_lat = $3,
		       last_reported_lon = $4, last_reported_at = $5
		WHERE id = $1
	`, playerID, startCell, lat, lon, baselineAt); err != nil {
		t.Fatal(err)
	}
	world := NewWorldService(pool, config.Config{VisionRadius: 0, InteractionRadius: 0, MaxAccuracyM: 100, MaxSpeedMPS: 35}, eventbus.NewInMemoryBus(nil))

	// About 100m over three minutes has a plausible average speed. It must still
	// be treated as a stale baseline, not proof that the player walked here.
	jumpLat := lat + 0.0009
	insertEraLocationHex(t, ctx, pool, "security-stale-test", jumpLat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	response, err := world.UpdateLocation(ctx, playerID, LocationRequest{Lat: jumpLat, Lon: lon, AccuracyM: 10})
	if err != nil {
		t.Fatal(err)
	}
	if response.MovementAccepted || response.CurrentH3 != "" || response.Player.LastH3 != nil || response.Player.EraScore != 100 || response.DistanceGainedM != 0 || len(response.NewlyDiscoveredH3) != 0 || len(response.Hexes) != 0 {
		t.Fatalf("stale teleport changed gameplay state: %+v", response)
	}
	var discoveries, claims int
	var verifiedH3 *string
	if err := pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM hex_discoveries WHERE player_id = $1),
		(SELECT count(*) FROM player_era_rewards WHERE player_id = $1),
		last_h3 FROM players WHERE id = $1
	`, playerID).Scan(&discoveries, &claims, &verifiedH3); err != nil {
		t.Fatal(err)
	}
	if discoveries != 0 || claims != 0 || verifiedH3 != nil {
		t.Fatalf("stale teleport persisted: discoveries=%d claims=%d h3=%v", discoveries, claims, verifiedH3)
	}

	// A distant follow-up cannot inherit trust from the stale report. The
	// original onboarding anchor remains fixed; only a nearby report can recover.
	secondLat := jumpLat + 0.0002
	insertEraLocationHex(t, ctx, pool, "security-stale-test", secondLat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	response, err = world.UpdateLocation(ctx, playerID, LocationRequest{Lat: secondLat, Lon: lon, AccuracyM: 10})
	if err != nil {
		t.Fatal(err)
	}
	if response.MovementAccepted || response.CurrentH3 != "" || response.Player.LastH3 != nil || response.DistanceGainedM != 0 || len(response.NewlyDiscoveredH3) != 0 {
		t.Fatalf("stale jump plus small walk regained trust: %+v", response)
	}
	var rawLat float64
	var required bool
	if err := pool.QueryRow(ctx, `SELECT last_reported_lat, location_revalidation_required FROM players WHERE id = $1`, playerID).Scan(&rawLat, &required); err != nil {
		t.Fatal(err)
	}
	if rawLat != lat || !required {
		t.Fatalf("stale report moved onboarding anchor or cleared guard: lat=%v required=%v", rawLat, required)
	}

}
