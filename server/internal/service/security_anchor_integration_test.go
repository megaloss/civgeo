package service

import (
	"context"
	"testing"
	"time"

	"civ-server/internal/config"
	"civ-server/internal/eventbus"
)

func TestLocationPostgresStaleJumpCannotRebaselineVerifiedAnchor(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	playerID := createEraIntegrationPlayer(t, ctx, pool, "security-anchor", 0)
	const lat = 52.0185
	const lon = 4.4325
	startCell := insertEraLocationHex(t, ctx, pool, "security-anchor-test", lat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	verifiedAt := time.Now().UTC().Add(-3 * time.Minute).Truncate(time.Microsecond)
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

	jumpLat := lat + 0.0009 // about 100m from the trusted anchor
	insertEraLocationHex(t, ctx, pool, "security-anchor-test", jumpLat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	response, err := world.UpdateLocation(ctx, playerID, LocationRequest{Lat: jumpLat, Lon: lon, AccuracyM: 10})
	if err != nil {
		t.Fatal(err)
	}
	if response.MovementAccepted || response.CurrentH3 != "" || response.Player.LastH3 != nil || response.Player.LastLat != nil || response.Player.LastLon != nil || response.Player.EraScore != 0 || len(response.NewlyDiscoveredH3) != 0 {
		t.Fatalf("stale jump moved verified state: %+v", response)
	}

	// The raw report baseline may move, but the next plausible small walk is
	// still measured from the old verified anchor and cannot inherit the jump.
	walkLat := jumpLat + 0.0002
	insertEraLocationHex(t, ctx, pool, "security-anchor-test", walkLat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	response, err = world.UpdateLocation(ctx, playerID, LocationRequest{Lat: walkLat, Lon: lon, AccuracyM: 10})
	if err != nil {
		t.Fatal(err)
	}
	if response.MovementAccepted || response.CurrentH3 != "" || response.Player.LastH3 != nil || len(response.NewlyDiscoveredH3) != 0 {
		t.Fatalf("stale jump plus small walk bypassed anchor: %+v", response)
	}
	var discoveries int
	var verifiedH3 *string
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM hex_discoveries WHERE player_id = $1), last_h3 FROM players WHERE id = $1`, playerID).Scan(&discoveries, &verifiedH3); err != nil {
		t.Fatal(err)
	}
	if discoveries != 0 || verifiedH3 == nil || *verifiedH3 != startCell {
		t.Fatalf("attack persisted: discoveries=%d verified=%v", discoveries, verifiedH3)
	}
}

func TestLocationPostgresStaleNearAnchorRevalidatesWithoutRewards(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	playerID := createEraIntegrationPlayer(t, ctx, pool, "security-revalidate", 100)
	const lat = 52.0185
	const lon = 4.4325
	startCell := insertEraLocationHex(t, ctx, pool, "security-revalidate-test", lat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	verifiedAt := time.Now().UTC().Add(-3 * time.Minute).Truncate(time.Microsecond)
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
	response, err := world.UpdateLocation(ctx, playerID, LocationRequest{Lat: lat + 0.00005, Lon: lon, AccuracyM: 10})
	if err != nil {
		t.Fatal(err)
	}
	if response.MovementAccepted || response.CurrentH3 == "" || response.Player.LastH3 == nil || response.Player.EraScore != 100 || response.DistanceGainedM != 0 || len(response.NewlyDiscoveredH3) != 0 || len(response.Hexes) != 0 {
		t.Fatalf("near-anchor revalidation granted gameplay rewards: %+v", response)
	}
	var currentVerifiedAt *time.Time
	if err := pool.QueryRow(ctx, `SELECT verified_location_at FROM players WHERE id = $1`, playerID).Scan(&currentVerifiedAt); err != nil {
		t.Fatal(err)
	}
	if currentVerifiedAt == nil || !currentVerifiedAt.After(verifiedAt) {
		t.Fatalf("near-anchor report did not revalidate: before=%v after=%v", verifiedAt, currentVerifiedAt)
	}
}
