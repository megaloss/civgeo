package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"civ-server/internal/config"
	"civ-server/internal/eventbus"
)

func TestLocationPostgresRejectsReportOnlyRewardExploit(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	// Start above Pioneer to prove an unaccepted report cannot trigger catch-up grants.
	playerID := createEraIntegrationPlayer(t, ctx, pool, "security-location", 100)
	cell := insertEraLocationHex(t, ctx, pool, "security-location-test", 52.0185, 4.4325, `{"food":0,"wood":5,"stone":0,"science":0}`, "tree_oak")
	world := NewWorldService(pool, config.Config{VisionRadius: 0, InteractionRadius: 0, MaxAccuracyM: 100, MaxSpeedMPS: 35}, eventbus.NewInMemoryBus(nil))
	req := LocationRequest{Lat: 52.0185, Lon: 4.4325, AccuracyM: 10}

	for attempt := 0; attempt < 2; attempt++ {
		response, err := world.UpdateLocation(ctx, playerID, req)
		if err != nil {
			t.Fatal(err)
		}
		if response.Player.EraScore != 100 || response.Player.LastH3 != nil || response.CurrentH3 != "" || response.MovementAccepted || len(response.InRangeH3) != 0 || len(response.HomePlaceH3) != 0 || len(response.NewlyDiscoveredH3) != 0 || len(response.Hexes) != 0 || len(response.Findings) != 0 || len(response.Structures) != 0 || len(response.NearbyPlayers) != 0 || len(response.Events) != 0 {
			t.Fatalf("report %d changed gameplay state: %+v", attempt+1, response)
		}
	}
	var discoveries, claims int
	var verifiedH3 *string
	var verifiedAt *time.Time
	if err := pool.QueryRow(ctx, `
		SELECT (SELECT count(*) FROM hex_discoveries WHERE player_id = $1),
		       (SELECT count(*) FROM player_era_rewards WHERE player_id = $1),
		       last_h3, verified_location_at
		FROM players WHERE id = $1
	`, playerID).Scan(&discoveries, &claims, &verifiedH3, &verifiedAt); err != nil {
		t.Fatal(err)
	}
	if discoveries != 0 || claims != 0 || verifiedH3 != nil || verifiedAt != nil {
		t.Fatalf("report-only exploit persisted: discoveries=%d claims=%d h3=%v at=%v", discoveries, claims, verifiedH3, verifiedAt)
	}
	if _, err := world.HarvestHex(ctx, playerID, cell); err == nil {
		t.Fatal("first unverified report unlocked harvesting")
	} else {
		var appErr *AppError
		if !errors.As(err, &appErr) || appErr.Code != "location_required" {
			t.Fatalf("unexpected harvest error: %v", err)
		}
	}

	// A fast short jump must fail even though it is below the old 150m exemption.
	jumpCell := insertEraLocationHex(t, ctx, pool, "security-location-test", 52.0195, 4.4325, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	_ = jumpCell
	_, err := world.UpdateLocation(ctx, playerID, LocationRequest{Lat: 52.0195, Lon: 4.4325, AccuracyM: 10})
	var appErr *AppError
	if !errors.As(err, &appErr) || appErr.Status != http.StatusUnprocessableEntity || appErr.Code != "impossible_movement" {
		t.Fatalf("fast short jump accepted: %v", err)
	}
}

func TestBootstrapPostgresOmitsShroudedSecrets(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	playerID := createEraIntegrationPlayer(t, ctx, pool, "security-shroud", 0)
	cell := insertEraLocationHex(t, ctx, pool, "security-shroud-test", 52.0185, 4.4325, `{"food":1,"wood":5,"stone":2,"science":3}`, "tree_oak")
	if _, err := pool.Exec(ctx, `
		UPDATE hexes SET first_discovered_by = $2, first_discovered_at = now() - interval '73 hours',
		                owner_faction_id = (SELECT faction_id FROM players WHERE id = $2)
		WHERE h3_index = $1
	`, cell, playerID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO hex_discoveries (player_id, h3_index, last_visited_at)
		VALUES ($1, $2, now() - interval '73 hours')
	`, playerID, cell); err != nil {
		t.Fatal(err)
	}

	world := NewWorldService(pool, config.Config{InteractionRadius: 1}, eventbus.NewInMemoryBus(nil))
	response, err := world.Bootstrap(ctx, playerID)
	if err != nil {
		t.Fatal(err)
	}
	if len(response.DiscoveredHexes) != 1 {
		t.Fatalf("discovered hexes = %+v", response.DiscoveredHexes)
	}
	hex := response.DiscoveredHexes[0]
	if hex.Visibility != "shrouded" || hex.BaseYields != nil || hex.ResourceNode != nil || hex.OwnerFactionID != nil || hex.FirstDiscoveredBy != nil || hex.NextHarvestAt != nil {
		t.Fatalf("shrouded secrets returned: %+v", hex)
	}
	raw, err := json.Marshal(response)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"tree_oak", "base_yields", "owner_faction_id", "first_discovered_by", "next_harvest_at"} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("bootstrap JSON leaked %q", secret)
		}
	}
}

func TestLocationPostgresNoiseKeepsBaselineForCumulativeValidation(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	playerID := createEraIntegrationPlayer(t, ctx, pool, "security-noise", 0)
	const lat = 52.0185
	const lon = 4.4325
	startCell := insertEraLocationHex(t, ctx, pool, "security-noise-test", lat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	baselineAt := time.Now().UTC().Add(-20 * time.Second)
	if _, err := pool.Exec(ctx, `
		UPDATE players SET last_reported_h3 = $2, last_reported_lat = $3, last_reported_lon = $4, last_reported_at = $5
		WHERE id = $1
	`, playerID, startCell, lat, lon, baselineAt); err != nil {
		t.Fatal(err)
	}
	world := NewWorldService(pool, config.Config{VisionRadius: 0, InteractionRadius: 0, MaxAccuracyM: 100, MaxSpeedMPS: 35}, eventbus.NewInMemoryBus(nil))

	noiseLat := lat + 0.00005 // about 5.6m: valid speed, but below discovery threshold
	insertEraLocationHex(t, ctx, pool, "security-noise-test", noiseLat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	response, err := world.UpdateLocation(ctx, playerID, LocationRequest{Lat: noiseLat, Lon: lon, AccuracyM: 10})
	if err != nil {
		t.Fatal(err)
	}
	if response.MovementAccepted || response.CurrentH3 != "" || response.Player.LastH3 != nil || response.Player.EraScore != 0 || len(response.NewlyDiscoveredH3) != 0 {
		t.Fatalf("noise report changed gameplay state: %+v", response)
	}
	var rawLat, rawLon float64
	var rawH3 string
	var rawAt time.Time
	if err := pool.QueryRow(ctx, `SELECT last_reported_lat, last_reported_lon, last_reported_h3, last_reported_at FROM players WHERE id = $1`, playerID).Scan(&rawLat, &rawLon, &rawH3, &rawAt); err != nil {
		t.Fatal(err)
	}
	if rawLat != lat || rawLon != lon || rawH3 != startCell || rawAt.UnixMicro() != baselineAt.UnixMicro() {
		t.Fatalf("noise advanced raw baseline: lat=%v lon=%v h3=%v at=%v", rawLat, rawLon, rawH3, rawAt)
	}

	// The next report is measured from the original baseline, not the noise fix.
	moveLat := lat + 0.0002 // about 22m from baseline
	insertEraLocationHex(t, ctx, pool, "security-noise-test", moveLat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	response, err = world.UpdateLocation(ctx, playerID, LocationRequest{Lat: moveLat, Lon: lon, AccuracyM: 10})
	if err != nil {
		t.Fatal(err)
	}
	if !response.MovementAccepted || response.CurrentH3 == "" || response.Player.LastH3 == nil || len(response.NewlyDiscoveredH3) == 0 {
		t.Fatalf("cumulative realistic movement was not accepted: %+v", response)
	}
}

func TestLocationPostgresAlternatingNoiseCannotSplitTeleport(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	playerID := createEraIntegrationPlayer(t, ctx, pool, "security-split", 0)
	const lat = 52.0185
	const lon = 4.4325
	startCell := insertEraLocationHex(t, ctx, pool, "security-split-test", lat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	baselineAt := time.Now().UTC().Add(-2 * time.Second).Truncate(time.Microsecond)
	if _, err := pool.Exec(ctx, `
		UPDATE players SET last_reported_h3 = $2, last_reported_lat = $3, last_reported_lon = $4, last_reported_at = $5
		WHERE id = $1
	`, playerID, startCell, lat, lon, baselineAt); err != nil {
		t.Fatal(err)
	}
	world := NewWorldService(pool, config.Config{VisionRadius: 0, InteractionRadius: 0, MaxAccuracyM: 100, MaxSpeedMPS: 35}, eventbus.NewInMemoryBus(nil))

	// Alternate realistic-speed 10m noise and a 100m jump. If noise advanced the
	// baseline or timestamp, the final jump could look like two legal small walks.
	noiseLat := lat + 0.00009
	insertEraLocationHex(t, ctx, pool, "security-split-test", noiseLat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	response, err := world.UpdateLocation(ctx, playerID, LocationRequest{Lat: noiseLat, Lon: lon, AccuracyM: 10})
	if err != nil || response.MovementAccepted {
		t.Fatalf("first noise report: response=%+v err=%v", response, err)
	}
	// Keep the coordinates/H3 baseline unchanged, but control the clock for the
	// final jump so this regression test cannot depend on machine speed.
	if _, err := pool.Exec(ctx, `UPDATE players SET last_reported_at = $2 WHERE id = $1`, playerID, time.Now().UTC().Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	jumpLat := lat + 0.0009 // about 100m from the original baseline
	insertEraLocationHex(t, ctx, pool, "security-split-test", jumpLat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	_, err = world.UpdateLocation(ctx, playerID, LocationRequest{Lat: jumpLat, Lon: lon, AccuracyM: 10})
	var appErr *AppError
	if !errors.As(err, &appErr) || appErr.Code != "impossible_movement" {
		t.Fatalf("alternating-noise teleport was not rejected: %v", err)
	}
	var discoveries, claims int
	if err := pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM hex_discoveries WHERE player_id = $1),
		(SELECT count(*) FROM player_era_rewards WHERE player_id = $1)
	`, playerID).Scan(&discoveries, &claims); err != nil {
		t.Fatal(err)
	}
	if discoveries != 0 || claims != 0 {
		t.Fatalf("split teleport changed state: discoveries=%d claims=%d", discoveries, claims)
	}
}
