package service

import (
	"context"
	"fmt"
	"testing"
	"time"

	"civ-server/internal/config"
	"civ-server/internal/eventbus"
)

func TestLocationPostgresZeroCreditReportRequiresRevalidation(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	playerID := createEraIntegrationPlayer(t, ctx, pool, "security-zero-credit", 0)
	const lat = 52.0185
	const lon = 4.4325
	startCell := insertEraLocationHex(t, ctx, pool, "security-zero-credit-test", lat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	verifiedAt := time.Now().UTC().Add(-10 * time.Second).Truncate(time.Microsecond)
	if _, err := pool.Exec(ctx, `
		UPDATE players SET last_reported_h3 = $2, last_reported_lat = $3,
		       last_reported_lon = $4, last_reported_at = $5,
		       last_h3 = $2, last_lat = $3, last_lon = $4,
		       verified_location_at = $5, last_location_at = $5
		WHERE id = $1
	`, playerID, startCell, lat, lon, verifiedAt); err != nil {
		t.Fatal(err)
	}
	world := NewWorldService(pool, config.Config{VisionRadius: 0, InteractionRadius: 0, MaxAccuracyM: 100, MaxSpeedMPS: 35}, eventbus.NewInMemoryBus(nil))

	// 100m in ten seconds passes the outer speed check but earns no walking or
	// cycling credit. It must break the trusted path rather than move the anchor.
	driveLat := lat + 0.0009
	insertEraLocationHex(t, ctx, pool, "security-zero-credit-test", driveLat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	response, err := world.UpdateLocation(ctx, playerID, LocationRequest{Lat: driveLat, Lon: lon, AccuracyM: 10})
	if err != nil {
		t.Fatal(err)
	}
	if response.MovementAccepted || response.DistanceGainedM != 0 || response.Player.LastH3 != nil || response.Player.LastLat != nil || response.Player.LastLon != nil {
		t.Fatalf("zero-credit report changed trust: %+v", response)
	}
	var required bool
	if err := pool.QueryRow(ctx, `SELECT location_revalidation_required FROM players WHERE id = $1`, playerID).Scan(&required); err != nil {
		t.Fatal(err)
	}
	if !required {
		t.Fatal("zero-credit report did not require revalidation")
	}

	// Model a 25-second follow-up from the unchanged anchor. Revalidation,
	// not a movable raw baseline, must still block the chain.
	if _, err := pool.Exec(ctx, `UPDATE players SET last_reported_at = now() - interval '25 seconds', verified_location_at = CASE WHEN verified_location_at IS NOT NULL THEN now() - interval '25 seconds' ELSE NULL END WHERE id = $1`, playerID); err != nil {
		t.Fatal(err)
	}

	// A small walk after the driving report cannot average the two into credit,
	// and auto-reanchors the verified player silently with 0 rewards/discoveries.
	walkLat := driveLat + 0.0002
	insertEraLocationHex(t, ctx, pool, "security-zero-credit-test", walkLat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	response, err = world.UpdateLocation(ctx, playerID, LocationRequest{Lat: walkLat, Lon: lon, AccuracyM: 10})
	if err != nil {
		t.Fatal(err)
	}
	if response.MovementAccepted || !response.LocationRevalidated || response.DistanceGainedM != 0 || len(response.NewlyDiscoveredH3) != 0 || response.Player.LastH3 == nil {
		t.Fatalf("zero-credit follow-up walk should auto-reanchor with 0 credit/discoveries: %+v", response)
	}
}

func TestLocationPostgresNormalBackgroundIntervalsRemainPlayable(t *testing.T) {
	for _, seconds := range []int{6, 12, 25} {
		t.Run(fmt.Sprintf("%ds", seconds), func(t *testing.T) {
			pool := eraIntegrationPool(t)
			ctx := context.Background()
			playerID := createEraIntegrationPlayer(t, ctx, pool, "security-interval-"+fmt.Sprint(seconds), 0)
			const lat = 52.0185
			const lon = 4.4325
			startCell := insertEraLocationHex(t, ctx, pool, "security-interval-test-"+fmt.Sprint(seconds), lat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
			verifiedAt := time.Now().UTC().Add(-time.Duration(seconds) * time.Second).Truncate(time.Microsecond)
			if _, err := pool.Exec(ctx, `
				UPDATE players SET last_reported_h3 = $2, last_reported_lat = $3,
				       last_reported_lon = $4, last_reported_at = $5,
				       last_h3 = $2, last_lat = $3, last_lon = $4,
				       verified_location_at = $5, last_location_at = $5
				WHERE id = $1
			`, playerID, startCell, lat, lon, verifiedAt); err != nil {
				t.Fatal(err)
			}
			moveLat := lat + 0.00018 // roughly 20m, credible at all three intervals
			insertEraLocationHex(t, ctx, pool, "security-interval-test-"+fmt.Sprint(seconds), moveLat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
			world := NewWorldService(pool, config.Config{VisionRadius: 0, InteractionRadius: 0, MaxAccuracyM: 100, MaxSpeedMPS: 35}, eventbus.NewInMemoryBus(nil))
			response, err := world.UpdateLocation(ctx, playerID, LocationRequest{Lat: moveLat, Lon: lon, AccuracyM: 10})
			if err != nil {
				t.Fatal(err)
			}
			if !response.MovementAccepted || response.DistanceGainedM <= 0 || response.Player.LastH3 == nil || len(response.NewlyDiscoveredH3) == 0 {
				t.Fatalf("normal %ds report rejected: %+v", seconds, response)
			}
		})
	}
}
