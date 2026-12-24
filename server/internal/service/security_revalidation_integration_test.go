package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"civ-server/internal/config"
	"civ-server/internal/eventbus"
	"civ-server/internal/geo"
)

func requireSecurityErrorCode(t *testing.T, err error, code string) {
	t.Helper()
	var appErr *AppError
	if !errors.As(err, &appErr) || appErr.Code != code {
		t.Fatalf("error = %v, want code %s", err, code)
	}
}

func TestLocationPostgresOnboardingStaleJumpCannotBeLaundered(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	playerID := createEraIntegrationPlayer(t, ctx, pool, "security-onboarding-stale", 0)
	const lat = 52.0315
	const lon = 4.4525
	startCell := insertEraLocationHex(t, ctx, pool, "security-onboarding-stale-test", lat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	baselineAt := time.Now().UTC().Add(-3 * time.Minute).Truncate(time.Microsecond)
	if _, err := pool.Exec(ctx, `
		UPDATE players SET last_reported_h3 = $2, last_reported_lat = $3,
		       last_reported_lon = $4, last_reported_at = $5
		WHERE id = $1
	`, playerID, startCell, lat, lon, baselineAt); err != nil {
		t.Fatal(err)
	}
	world := NewWorldService(pool, config.Config{VisionRadius: 0, InteractionRadius: 0, MaxAccuracyM: 100, MaxSpeedMPS: 35}, eventbus.NewInMemoryBus(nil))

	jumpLat := lat + 0.0009
	insertEraLocationHex(t, ctx, pool, "security-onboarding-stale-test", jumpLat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	response, err := world.UpdateLocation(ctx, playerID, LocationRequest{Lat: jumpLat, Lon: lon, AccuracyM: 10})
	if err != nil {
		t.Fatal(err)
	}
	if response.MovementAccepted || response.CurrentH3 != "" || response.Player.LastH3 != nil || len(response.NewlyDiscoveredH3) != 0 {
		t.Fatalf("onboarding stale jump gained trust: %+v", response)
	}

	// This would be a credible 20m walk if the stale jump had moved the raw
	// baseline. It must still be checked against the original anchor.
	walkLat := jumpLat + 0.0002
	insertEraLocationHex(t, ctx, pool, "security-onboarding-stale-test", walkLat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	response, err = world.UpdateLocation(ctx, playerID, LocationRequest{Lat: walkLat, Lon: lon, AccuracyM: 10})
	if err != nil {
		t.Fatal(err)
	}
	if response.MovementAccepted || response.CurrentH3 != "" || response.Player.LastH3 != nil || response.DistanceGainedM != 0 || len(response.NewlyDiscoveredH3) != 0 {
		t.Fatalf("onboarding stale chain gained trust: %+v", response)
	}
	var rawLat float64
	var required bool
	if err := pool.QueryRow(ctx, `SELECT last_reported_lat, location_revalidation_required FROM players WHERE id = $1`, playerID).Scan(&rawLat, &required); err != nil {
		t.Fatal(err)
	}
	if rawLat != lat || !required {
		t.Fatalf("onboarding anchor moved or guard cleared: lat=%v required=%v", rawLat, required)
	}

	// Recovery is explicit: return within 15m of the original baseline, then
	// make a fresh credible movement. Neither step rewrites history or grants
	// rewards for the rejected jump.
	nearLat := lat + 0.00005
	insertEraLocationHex(t, ctx, pool, "security-onboarding-stale-test", nearLat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	response, err = world.UpdateLocation(ctx, playerID, LocationRequest{Lat: nearLat, Lon: lon, AccuracyM: 10})
	if err != nil {
		t.Fatal(err)
	}
	if response.MovementAccepted || response.Player.LastH3 != nil || response.DistanceGainedM != 0 {
		t.Fatalf("onboarding recovery granted rewards: %+v", response)
	}
	var recoveredRawH3 *string
	var recoveredRawLat, recoveredRawLon float64
	if err := pool.QueryRow(ctx, `SELECT last_reported_h3, last_reported_lat, last_reported_lon FROM players WHERE id = $1`, playerID).Scan(&recoveredRawH3, &recoveredRawLat, &recoveredRawLon); err != nil {
		t.Fatal(err)
	}
	if recoveredRawH3 == nil || *recoveredRawH3 != startCell || recoveredRawLat != lat || recoveredRawLon != lon {
		t.Fatalf("onboarding revalidation moved raw baseline: h3=%v lat=%v lon=%v", recoveredRawH3, recoveredRawLat, recoveredRawLon)
	}
	if _, err := pool.Exec(ctx, `UPDATE players SET last_reported_at = $2 WHERE id = $1`, playerID, time.Now().UTC().Add(-10*time.Second)); err != nil {
		t.Fatal(err)
	}
	moveLat := nearLat + 0.0002
	insertEraLocationHex(t, ctx, pool, "security-onboarding-stale-test", moveLat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	response, err = world.UpdateLocation(ctx, playerID, LocationRequest{Lat: moveLat, Lon: lon, AccuracyM: 10})
	if err != nil {
		t.Fatal(err)
	}
	if !response.MovementAccepted || response.Player.LastH3 == nil || response.DistanceGainedM <= 0 {
		t.Fatalf("legitimate movement did not recover after onboarding revalidation: %+v", response)
	}
}

func TestLocationPostgresOnboardingZeroCreditChainCannotBeLaundered(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	playerID := createEraIntegrationPlayer(t, ctx, pool, "security-onboarding-drive", 0)
	const lat = 52.0415
	const lon = 4.4625
	startCell := insertEraLocationHex(t, ctx, pool, "security-onboarding-drive-test", lat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	if _, err := pool.Exec(ctx, `
		UPDATE players SET last_reported_h3 = $2, last_reported_lat = $3,
		       last_reported_lon = $4, last_reported_at = $5
		WHERE id = $1
	`, playerID, startCell, lat, lon, time.Now().UTC().Add(-10*time.Second)); err != nil {
		t.Fatal(err)
	}
	world := NewWorldService(pool, config.Config{VisionRadius: 0, InteractionRadius: 0, MaxAccuracyM: 100, MaxSpeedMPS: 35}, eventbus.NewInMemoryBus(nil))

	driveLat := lat + 0.0009
	insertEraLocationHex(t, ctx, pool, "security-onboarding-drive-test", driveLat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	response, err := world.UpdateLocation(ctx, playerID, LocationRequest{Lat: driveLat, Lon: lon, AccuracyM: 10})
	if err != nil {
		t.Fatal(err)
	}
	if response.MovementAccepted || response.DistanceGainedM != 0 || response.Player.LastH3 != nil {
		t.Fatalf("onboarding zero-credit report gained trust: %+v", response)
	}
	if _, err := pool.Exec(ctx, `UPDATE players SET last_reported_at = now() - interval '25 seconds' WHERE id = $1`, playerID); err != nil {
		t.Fatal(err)
	}
	walkLat := driveLat + 0.0002
	insertEraLocationHex(t, ctx, pool, "security-onboarding-drive-test", walkLat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	response, err = world.UpdateLocation(ctx, playerID, LocationRequest{Lat: walkLat, Lon: lon, AccuracyM: 10})
	if err != nil {
		t.Fatal(err)
	}
	if response.MovementAccepted || response.CurrentH3 != "" || response.Player.LastH3 != nil || response.DistanceGainedM != 0 || len(response.NewlyDiscoveredH3) != 0 {
		t.Fatalf("onboarding zero-credit chain gained trust: %+v", response)
	}
}

func TestRevalidationPostgresBlocksLocationActionsAndPresence(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	playerID := createEraIntegrationPlayer(t, ctx, pool, "security-actions", 0)
	otherID := createEraIntegrationPlayer(t, ctx, pool, "security-presence", 0)
	const lat = 52.0515
	const lon = 4.4725
	cell := insertEraLocationHex(t, ctx, pool, "security-actions-test", lat, lon, `{"food":0,"wood":5,"stone":0,"science":0}`, "tree_oak")
	verifiedAt := time.Now().UTC().Truncate(time.Microsecond)
	if _, err := pool.Exec(ctx, `
		UPDATE players SET last_reported_h3 = $2, last_reported_lat = $3,
		       last_reported_lon = $4, last_reported_at = $5,
		       last_h3 = $2, last_lat = $3, last_lon = $4,
		       verified_location_at = $5, last_location_at = $5,
		       location_revalidation_required = TRUE
		WHERE id = $1
	`, playerID, cell, lat, lon, verifiedAt); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{VisionRadius: 0, InteractionRadius: 1, MaxAccuracyM: 100, MaxSpeedMPS: 35}
	bus := eventbus.NewInMemoryBus(nil)
	world := NewWorldService(pool, cfg, bus)

	_, err := world.HarvestHex(ctx, playerID, cell)
	requireSecurityErrorCode(t, err, "location_required")
	structures := NewStructureService(pool, cfg, bus)
	_, err = structures.PlaceHome(ctx, playerID, cell)
	requireSecurityErrorCode(t, err, "location_required")

	bootstrap, err := world.Bootstrap(ctx, playerID)
	if err != nil {
		t.Fatal(err)
	}
	if bootstrap.Player.LastH3 != nil || bootstrap.Player.LastLat != nil || bootstrap.Player.LastLon != nil || len(bootstrap.InRangeH3) != 0 || len(bootstrap.HomePlaceH3) != 0 {
		t.Fatalf("bootstrap exposed stale verified location: %+v", bootstrap)
	}

	parent, err := geo.ParentCell(cell)
	if err != nil {
		t.Fatal(err)
	}
	nearby, err := world.queryNearbyPlayers(ctx, otherID, []string{parent}, []string{cell})
	if err != nil {
		t.Fatal(err)
	}
	for _, player := range nearby {
		if player.PlayerID == playerID {
			t.Fatalf("revalidating player remained visible nearby: %+v", player)
		}
	}
}
