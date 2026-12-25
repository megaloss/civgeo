package service

import (
	"context"
	"testing"
	"time"

	"civ-server/internal/auth"
	"civ-server/internal/config"
	"civ-server/internal/domain"
	"civ-server/internal/eventbus"
	"github.com/jackc/pgx/v5/pgxpool"
)

func setStaleVerifiedLocation(t *testing.T, ctx context.Context, pool *pgxpool.Pool, playerID, cell string, lat, lon float64) {
	t.Helper()
	if _, err := pool.Exec(ctx, `
		UPDATE players SET last_reported_h3 = $2, last_reported_lat = $3,
		       last_reported_lon = $4, last_reported_at = now() - interval '11 minutes',
		       last_h3 = $2, last_lat = $3, last_lon = $4,
		       verified_location_at = now() - interval '11 minutes',
		       last_location_at = now() - interval '11 minutes',
		       location_revalidation_required = FALSE
		WHERE id = $1
	`, playerID, cell, lat, lon); err != nil {
		t.Fatal(err)
	}
}

func TestStaleVerifiedLocationPostgresBlocksAllProximityActions(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	playerID := createEraIntegrationPlayer(t, ctx, pool, "security-stale-actions", 0)
	const lat = 52.0615
	const lon = 4.4825
	cell := insertEraLocationHex(t, ctx, pool, "security-stale-actions-test", lat, lon, `{"food":0,"wood":5,"stone":0,"science":0}`, "tree_oak")
	setStaleVerifiedLocation(t, ctx, pool, playerID, cell, lat, lon)

	cfg := config.Config{VisionRadius: 0, InteractionRadius: 1, MaxAccuracyM: 100, MaxSpeedMPS: 35}
	bus := eventbus.NewInMemoryBus(nil)
	world := NewWorldService(pool, cfg, bus)
	if _, err := world.HarvestHex(ctx, playerID, cell); err == nil {
		t.Fatal("stale location harvested a node")
	} else {
		requireSecurityErrorCode(t, err, "location_required")
	}

	var findingID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO findings (h3_index, kind, claim_mode, title, reward, lat, lon)
		VALUES ($1, 'resource_cache', 'per_player', 'Stale test cache', '{"food":1,"wood":0,"stone":0,"science":0}', $2, $3)
		RETURNING id::text
	`, cell, lat, lon).Scan(&findingID); err != nil {
		t.Fatal(err)
	}
	findings := NewFindingService(pool, cfg, bus)
	if _, err := findings.Claim(ctx, playerID, findingID); err == nil {
		t.Fatal("stale location claimed a finding")
	} else {
		requireSecurityErrorCode(t, err, "location_required")
	}

	structures := NewStructureService(pool, cfg, bus)
	if _, err := structures.PlaceHome(ctx, playerID, cell); err == nil {
		t.Fatal("stale location placed a Home")
	} else {
		requireSecurityErrorCode(t, err, "location_required")
	}
	if _, err := structures.Create(ctx, playerID, cell, "watchtower"); err == nil {
		t.Fatal("stale location created a structure")
	} else {
		requireSecurityErrorCode(t, err, "location_required")
	}

	var structureID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO structures (h3_index, faction_id, builder_id, kind, status, cost, progress, vision_radius, build_radius, completed_at)
		SELECT $1, faction_id, $2, 'market', 'active', '{"food":0,"wood":50,"stone":40,"science":0}', '{"food":0,"wood":50,"stone":40,"science":0}', 2, 4, now()
		FROM players WHERE id = $2
		RETURNING id::text
	`, cell, playerID).Scan(&structureID); err != nil {
		t.Fatal(err)
	}
	markets := NewMarketService(pool, cfg, bus)
	if _, err := markets.GetMarket(ctx, playerID, structureID); err == nil {
		t.Fatal("stale location accessed a Market")
	} else {
		requireSecurityErrorCode(t, err, "location_required")
	}

	bootstrap, err := world.Bootstrap(ctx, playerID)
	if err != nil {
		t.Fatal(err)
	}
	if bootstrap.Player.LastH3 != nil || bootstrap.Player.LastLat != nil || bootstrap.Player.LastLon != nil || len(bootstrap.InRangeH3) != 0 || len(bootstrap.HomePlaceH3) != 0 {
		t.Fatalf("stale bootstrap exposed placement state: %+v", bootstrap.Player)
	}
}

func TestLegacyLocationRecoveryPostgresRequiresPasswordAndPreservesProgress(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	playerID := createEraIntegrationPlayer(t, ctx, pool, "security-recovery", 300)
	const lat = 52.0715
	const lon = 4.4925
	oldCell := insertEraLocationHex(t, ctx, pool, "security-recovery-old-test", lat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	newLat := lat + 0.01 // legitimately far away from the legacy recovery anchor
	insertEraLocationHex(t, ctx, pool, "security-recovery-new-test", newLat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	// Migration 015 leaves legacy accounts with only this untrusted raw baseline.
	// The player is now far away and must not have to return to the old anchor.
	if _, err := pool.Exec(ctx, `
		UPDATE players SET last_reported_h3 = $2, last_reported_lat = $3,
		       last_reported_lon = $4, last_reported_at = now() - interval '25 hours',
		       last_h3 = NULL, last_lat = NULL, last_lon = NULL,
		       verified_location_at = NULL, location_revalidation_required = FALSE
		WHERE id = $1
	`, playerID, oldCell, lat, lon); err != nil {
		t.Fatal(err)
	}
	// Existing permanent claims must survive both recovery and later onboarding.
	grantEraIntegrationReward(t, ctx, pool, playerID, true)

	const password = "location-recovery-password"
	hash, err := auth.HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE players SET password_hash = $1 WHERE id = $2`, hash, playerID); err != nil {
		t.Fatal(err)
	}
	beforeResources, beforeClaims := readEraIntegrationState(t, ctx, pool, playerID)
	authService := NewAuthService(pool, "location-recovery-test-secret")
	if err := authService.RecoverLocation(ctx, playerID, "wrong-password"); err == nil {
		t.Fatal("wrong password recovered location")
	} else {
		requireSecurityErrorCode(t, err, "invalid_credentials")
	}
	var rawH3 *string
	if err := pool.QueryRow(ctx, `SELECT last_reported_h3 FROM players WHERE id = $1`, playerID).Scan(&rawH3); err != nil {
		t.Fatal(err)
	}
	if rawH3 == nil || *rawH3 != oldCell {
		t.Fatal("wrong password changed location state")
	}

	if err := authService.RecoverLocation(ctx, playerID, password); err != nil {
		t.Fatal(err)
	}
	afterResources, afterClaims := readEraIntegrationState(t, ctx, pool, playerID)
	if beforeResources != afterResources || beforeClaims != afterClaims {
		t.Fatalf("recovery changed gameplay progress: resources %+v -> %+v, claims %d -> %d", beforeResources, afterResources, beforeClaims, afterClaims)
	}
	var score, coins int
	var walked float64
	var rawAt, verifiedAt *time.Time
	var gameplayH3 *string
	var required bool
	if err := pool.QueryRow(ctx, `SELECT era_score, coins, walked_meters, last_reported_at, verified_location_at, last_h3, location_revalidation_required FROM players WHERE id = $1`, playerID).Scan(&score, &coins, &walked, &rawAt, &verifiedAt, &gameplayH3, &required); err != nil {
		t.Fatal(err)
	}
	if score != 300 || coins != 100 || walked != 0 || rawAt != nil || verifiedAt != nil || gameplayH3 != nil || required {
		t.Fatalf("recovery did not clear only location trust: score=%d coins=%d walked=%v raw=%v verified=%v h3=%v required=%v", score, coins, walked, rawAt, verifiedAt, gameplayH3, required)
	}

	world := NewWorldService(pool, config.Config{VisionRadius: 0, InteractionRadius: 0, MaxAccuracyM: 100, MaxSpeedMPS: 35}, eventbus.NewInMemoryBus(nil))
	first, err := world.UpdateLocation(ctx, playerID, LocationRequest{Lat: newLat, Lon: lon, AccuracyM: 10})
	if err != nil {
		t.Fatal(err)
	}
	if first.MovementAccepted || first.Player.LastH3 != nil || first.DistanceGainedM != 0 {
		t.Fatalf("first post-recovery report granted trust: %+v", first)
	}
	// Make the second report a credible ten-second walk, as the real client does.
	if _, err := pool.Exec(ctx, `UPDATE players SET last_reported_at = $2 WHERE id = $1`, playerID, time.Now().UTC().Add(-10*time.Second)); err != nil {
		t.Fatal(err)
	}
	moveLat := newLat + 0.00018
	insertEraLocationHex(t, ctx, pool, "security-recovery-new-test", moveLat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	second, err := world.UpdateLocation(ctx, playerID, LocationRequest{Lat: moveLat, Lon: lon, AccuracyM: 10})
	if err != nil {
		t.Fatal(err)
	}
	if !second.MovementAccepted || second.Player.LastH3 == nil || second.DistanceGainedM <= 0 {
		t.Fatalf("away-from-legacy player could not re-onboard: %+v", second)
	}
	_, claimsAfterOnboarding := readEraIntegrationState(t, ctx, pool, playerID)
	if claimsAfterOnboarding != beforeClaims {
		t.Fatalf("onboarding duplicated permanent Era claims: before=%d after=%d", beforeClaims, claimsAfterOnboarding)
	}
}

func TestStaleVerifiedLocationPostgresKeepsCoveredRemoteLogistics(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	playerID := createEraIntegrationPlayer(t, ctx, pool, "security-stale-remote", 0)
	const lat = 52.0815
	const lon = 4.5025
	homeCell := insertEraLocationHex(t, ctx, pool, "security-stale-remote-test", lat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	siteCell := insertEraLocationHex(t, ctx, pool, "security-stale-remote-test", lat+0.00018, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	setStaleVerifiedLocation(t, ctx, pool, playerID, homeCell, lat, lon)

	var factionID, homeID, siteID string
	if err := pool.QueryRow(ctx, `SELECT faction_id::text FROM players WHERE id = $1`, playerID).Scan(&factionID); err != nil {
		t.Fatal(err)
	}
	zero := `{"food":0,"wood":0,"stone":0,"science":0}`
	if err := pool.QueryRow(ctx, `
		INSERT INTO structures (h3_index, faction_id, builder_id, kind, status, cost, progress, vision_radius, build_radius, level, completed_at)
		VALUES ($1, $2, $3, 'hut', 'active', $4::jsonb, $4::jsonb, 5, 8, 2, now())
		RETURNING id::text
	`, homeCell, factionID, playerID, `{"food":0,"wood":15,"stone":5,"science":0}`).Scan(&homeID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO structures (h3_index, faction_id, builder_id, kind, status, cost, progress, vision_radius, build_radius)
		VALUES ($1, $2, $3, 'watchtower', 'under_construction', $4::jsonb, $5::jsonb, 2, 8)
		RETURNING id::text
	`, siteCell, factionID, playerID, `{"food":0,"wood":30,"stone":15,"science":0}`, zero).Scan(&siteID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE players SET home_structure_id = $2 WHERE id = $1`, playerID, homeID); err != nil {
		t.Fatal(err)
	}
	for id, share := range map[string][2]int{homeID: {15, 5}, siteID: {1, 0}} {
		if _, err := pool.Exec(ctx, `
			INSERT INTO structure_shares (structure_id, player_id, wood, stone)
			VALUES ($1, $2, $3, $4)
		`, id, playerID, share[0], share[1]); err != nil {
			t.Fatal(err)
		}
	}

	structures := NewStructureService(pool, config.Config{InteractionRadius: 0}, eventbus.NewInMemoryBus(nil))
	// This adjacent fixture is visible through Home vision and must retain the
	// full response contract, independent of stale GPS.
	if _, err := pool.Exec(ctx, `INSERT INTO hex_discoveries (player_id, h3_index, last_visited_at) VALUES ($1, $2, now())`, playerID, siteCell); err != nil {
		t.Fatal(err)
	}
	response, err := structures.Contribute(ctx, playerID, siteID, domain.Resources{Wood: 1})
	if err != nil {
		t.Fatalf("covered Remote Logistics was blocked by stale GPS: %v", err)
	}
	if response.Applied == nil || response.Applied.Wood != 1 {
		t.Fatalf("Remote Logistics contribution = %+v, want 1 wood", response.Applied)
	}
}

func TestLocationPostgresStationaryHomeBaselineVerifiesWithoutRewards(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	playerID := createEraIntegrationPlayer(t, ctx, pool, "security-stationary-baseline", 100)
	const lat = 52.0915
	const lon = 4.5125
	homeCell := insertEraLocationHex(t, ctx, pool, "security-stationary-baseline-test", lat, lon, `{"food":0,"wood":5,"stone":0,"science":0}`, "tree_oak")
	// Post-migration/recovery baseline at the player's own active Home Hut:
	// raw GPS set, verified location NULL, no revalidation flag.
	var homeID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO structures (h3_index, faction_id, builder_id, kind, status, cost, progress, vision_radius, build_radius, level, completed_at)
		SELECT $1, faction_id, $2, 'hut', 'active', '{"food":0,"wood":15,"stone":5,"science":0}', '{"food":0,"wood":15,"stone":5,"science":0}', 5, 8, 1, now()
		FROM players WHERE id = $2
		RETURNING id::text
	`, homeCell, playerID).Scan(&homeID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		UPDATE players SET home_structure_id = $3,
		       last_reported_h3 = $2, last_reported_lat = $4,
		       last_reported_lon = $5, last_reported_at = now() - interval '10 seconds',
		       last_h3 = NULL, last_lat = NULL, last_lon = NULL,
		       verified_location_at = NULL, last_location_at = NULL,
		       location_revalidation_required = FALSE
		WHERE id = $1
	`, playerID, homeCell, homeID, lat, lon); err != nil {
		t.Fatal(err)
	}

	world := NewWorldService(pool, config.Config{VisionRadius: 0, InteractionRadius: 1, MaxAccuracyM: 100, MaxSpeedMPS: 35}, eventbus.NewInMemoryBus(nil))

	// Coarse fix (> 50m) must NOT verify the stationary baseline.
	coarse, err := world.UpdateLocation(ctx, playerID, LocationRequest{Lat: lat + 0.00002, Lon: lon, AccuracyM: 80})
	if err != nil {
		t.Fatal(err)
	}
	if coarse.CurrentH3 != "" || coarse.Player.LastH3 != nil || coarse.MovementAccepted || coarse.LocationRevalidated || coarse.DistanceGainedM != 0 {
		t.Fatalf("coarse stationary fix unexpectedly verified baseline: %+v", coarse)
	}

	// Accurate fix (< 15m, <= 30s, accuracy <= 50m) verifies the pinned baseline without rewards.
	resp, err := world.UpdateLocation(ctx, playerID, LocationRequest{Lat: lat + 0.00002, Lon: lon, AccuracyM: 12})
	if err != nil {
		t.Fatal(err)
	}
	if resp.MovementAccepted || !resp.LocationRevalidated || resp.DistanceGainedM != 0 || len(resp.NewlyDiscoveredH3) != 0 || len(resp.Hexes) != 0 || resp.Player.EraScore != 100 {
		t.Fatalf("stationary baseline verification granted movement rewards or missed LocationRevalidated: %+v", resp)
	}
	if resp.CurrentH3 != homeCell || resp.Player.LastH3 == nil || *resp.Player.LastH3 != homeCell {
		t.Fatalf("stationary baseline did not return verified home cell: %+v", resp)
	}
	if len(resp.InRangeH3) == 0 {
		t.Fatal("stationary baseline verification returned empty InRangeH3")
	}

	var dbH3 *string
	var dbLat, dbLon *float64
	var dbVerifiedAt *time.Time
	if err := pool.QueryRow(ctx, `
		SELECT last_h3, last_lat, last_lon, verified_location_at
		FROM players WHERE id = $1
	`, playerID).Scan(&dbH3, &dbLat, &dbLon, &dbVerifiedAt); err != nil {
		t.Fatal(err)
	}
	if dbH3 == nil || *dbH3 != homeCell || dbLat == nil || *dbLat != lat || dbLon == nil || *dbLon != lon || dbVerifiedAt == nil {
		t.Fatalf("stationary baseline DB state wrong: h3=%v lat=%v lon=%v verified_at=%v", dbH3, dbLat, dbLon, dbVerifiedAt)
	}
}

func TestLocationPostgresVerifiedPlayerAutoReanchorsAfterGap(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	playerID := createEraIntegrationPlayer(t, ctx, pool, "security-auto-reanchor", 100)
	const lat = 52.1015
	const lon = 4.5225
	oldCell := insertEraLocationHex(t, ctx, pool, "security-auto-reanchor-test", lat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	newLat1 := lat + 0.0018 // ~200m away after >90s gap
	newLat2 := newLat1 + 0.00022 // ~24m walk ~10s later
	insertEraLocationHex(t, ctx, pool, "security-auto-reanchor-test", newLat1, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	newCell2 := insertEraLocationHex(t, ctx, pool, "security-auto-reanchor-test", newLat2, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")

	oldAt := time.Now().UTC().Add(-120 * time.Second).Truncate(time.Microsecond)
	if _, err := pool.Exec(ctx, `
		UPDATE players SET last_reported_h3 = $2, last_reported_lat = $3,
		       last_reported_lon = $4, last_reported_at = $5,
		       last_h3 = $2, last_lat = $3, last_lon = $4,
		       verified_location_at = $5, last_location_at = $5,
		       location_revalidation_required = FALSE
		WHERE id = $1
	`, playerID, oldCell, lat, lon, oldAt); err != nil {
		t.Fatal(err)
	}

	world := NewWorldService(pool, config.Config{VisionRadius: 0, InteractionRadius: 1, MaxAccuracyM: 100, MaxSpeedMPS: 35}, eventbus.NewInMemoryBus(nil))

	// Fix #1 after >90s gap sets revalidation_required=true with 0 rewards and records candidate raw baseline.
	first, err := world.UpdateLocation(ctx, playerID, LocationRequest{Lat: newLat1, Lon: lon, AccuracyM: 12})
	if err != nil {
		t.Fatal(err)
	}
	if first.MovementAccepted || first.LocationRevalidated || first.DistanceGainedM != 0 || first.Player.EraScore != 100 {
		t.Fatalf("first post-gap fix should hold for re-anchor without rewards: %+v", first)
	}

	// Simulate 10s elapsed between Fix #1 and Fix #2 at the new area.
	if _, err := pool.Exec(ctx, `UPDATE players SET last_reported_at = now() - interval '10 seconds' WHERE id = $1`, playerID); err != nil {
		t.Fatal(err)
	}

	// Fix #2 walks ~24m in 10s (~2.4 m/s): auto-reanchors verified location with 0 rewards for the skipped gap.
	second, err := world.UpdateLocation(ctx, playerID, LocationRequest{Lat: newLat2, Lon: lon, AccuracyM: 12})
	if err != nil {
		t.Fatal(err)
	}
	if second.MovementAccepted || !second.LocationRevalidated || second.DistanceGainedM != 0 || len(second.NewlyDiscoveredH3) != 0 || second.Player.EraScore != 100 {
		t.Fatalf("auto-reanchor should revalidate silently with 0 skipped-gap rewards: %+v", second)
	}
	if second.CurrentH3 != newCell2 || second.Player.LastH3 == nil || *second.Player.LastH3 != newCell2 {
		t.Fatalf("auto-reanchor did not move verified cell to %s: %+v", newCell2, second)
	}
}

func TestLocationPostgresStationaryVerifiedAnchorRefreshesFreshness(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	playerID := createEraIntegrationPlayer(t, ctx, pool, "security-stationary-refresh", 100)
	const lat = 52.0955
	const lon = 4.5165
	homeCell := insertEraLocationHex(t, ctx, pool, "security-stationary-refresh-test", lat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	initialVerifiedAt := time.Now().UTC().Add(-10 * time.Second).Truncate(time.Microsecond)
	if _, err := pool.Exec(ctx, `
		UPDATE players SET last_reported_h3 = $2, last_reported_lat = $3,
		       last_reported_lon = $4, last_reported_at = $5,
		       last_h3 = $2, last_lat = $3, last_lon = $4,
		       verified_location_at = $5, last_location_at = $5,
		       location_revalidation_required = FALSE
		WHERE id = $1
	`, playerID, homeCell, lat, lon, initialVerifiedAt); err != nil {
		t.Fatal(err)
	}

	world := NewWorldService(pool, config.Config{VisionRadius: 0, InteractionRadius: 1, MaxAccuracyM: 100, MaxSpeedMPS: 35}, eventbus.NewInMemoryBus(nil))
	resp, err := world.UpdateLocation(ctx, playerID, LocationRequest{Lat: lat + 0.00003, Lon: lon, AccuracyM: 10})
	if err != nil {
		t.Fatal(err)
	}
	if resp.MovementAccepted || resp.DistanceGainedM != 0 || len(resp.NewlyDiscoveredH3) != 0 || len(resp.Hexes) != 0 {
		t.Fatalf("stationary refresh granted movement rewards: %+v", resp)
	}
	if resp.CurrentH3 != homeCell || resp.Player.LastH3 == nil || *resp.Player.LastH3 != homeCell || resp.Player.LastLat == nil || *resp.Player.LastLat != lat || resp.Player.LastLon == nil || *resp.Player.LastLon != lon {
		t.Fatalf("stationary refresh drifted anchor: %+v", resp)
	}

	var refreshedAt *time.Time
	var dbLat, dbLon float64
	if err := pool.QueryRow(ctx, `
		SELECT verified_location_at, last_lat, last_lon FROM players WHERE id = $1
	`, playerID).Scan(&refreshedAt, &dbLat, &dbLon); err != nil {
		t.Fatal(err)
	}
	if refreshedAt == nil || !refreshedAt.After(initialVerifiedAt) {
		t.Fatalf("verified_location_at did not advance: before=%v after=%v", initialVerifiedAt, refreshedAt)
	}
	if dbLat != lat || dbLon != lon {
		t.Fatalf("stationary refresh drifted DB coordinates: got (%v, %v), want (%v, %v)", dbLat, dbLon, lat, lon)
	}
}

func TestLocationPostgresStaleHomeBaselineVerifiesOnSingleReopenFix(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	playerID := createEraIntegrationPlayer(t, ctx, pool, "security-stale-home-reopen", 100)
	const lat = 52.0995
	const lon = 4.5205
	homeCell := insertEraLocationHex(t, ctx, pool, "security-stale-home-reopen-test", lat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	var homeID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO structures (h3_index, faction_id, builder_id, kind, status, cost, progress, vision_radius, build_radius, level, completed_at)
		SELECT $1, faction_id, $2, 'hut', 'active', '{"food":0,"wood":15,"stone":5,"science":0}', '{"food":0,"wood":15,"stone":5,"science":0}', 5, 8, 1, now()
		FROM players WHERE id = $2
		RETURNING id::text
	`, homeCell, playerID).Scan(&homeID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		UPDATE players SET home_structure_id = $3,
		       last_reported_h3 = $2, last_reported_lat = $4,
		       last_reported_lon = $5, last_reported_at = now() - interval '5 minutes',
		       last_h3 = NULL, last_lat = NULL, last_lon = NULL,
		       verified_location_at = NULL, last_location_at = NULL,
		       location_revalidation_required = FALSE
		WHERE id = $1
	`, playerID, homeCell, homeID, lat, lon); err != nil {
		t.Fatal(err)
	}

	world := NewWorldService(pool, config.Config{VisionRadius: 0, InteractionRadius: 1, MaxAccuracyM: 100, MaxSpeedMPS: 35}, eventbus.NewInMemoryBus(nil))
	resp, err := world.UpdateLocation(ctx, playerID, LocationRequest{Lat: lat + 0.00002, Lon: lon, AccuracyM: 12})
	if err != nil {
		t.Fatal(err)
	}
	if resp.MovementAccepted || resp.DistanceGainedM != 0 || len(resp.NewlyDiscoveredH3) != 0 || len(resp.Hexes) != 0 || resp.Player.EraScore != 100 {
		t.Fatalf("stale home reopen granted movement rewards: %+v", resp)
	}
	if resp.CurrentH3 != homeCell || resp.Player.LastH3 == nil || *resp.Player.LastH3 != homeCell || len(resp.InRangeH3) == 0 {
		t.Fatalf("stale home reopen did not verify home cell: %+v", resp)
	}

	var dbH3 *string
	var dbVerifiedAt *time.Time
	if err := pool.QueryRow(ctx, `
		SELECT last_h3, verified_location_at FROM players WHERE id = $1
	`, playerID).Scan(&dbH3, &dbVerifiedAt); err != nil {
		t.Fatal(err)
	}
	if dbH3 == nil || *dbH3 != homeCell || dbVerifiedAt == nil {
		t.Fatalf("stale home reopen DB state wrong: h3=%v verified_at=%v", dbH3, dbVerifiedAt)
	}
}

func TestLocationPostgresHomeIndoorDriftRevalidatesWithoutMovingAnchor(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	playerID := createEraIntegrationPlayer(t, ctx, pool, "security-home-indoor-drift", 100)
	const lat = 52.1045
	const lon = 4.5255
	homeCell := insertEraLocationHex(t, ctx, pool, "security-home-indoor-drift-test", lat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	driftLat := lat + 0.00022 // ~24.5m north, still inside k <= 1 of own active Home Hut
	insertEraLocationHex(t, ctx, pool, "security-home-indoor-drift-test", driftLat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")

	var homeID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO structures (h3_index, faction_id, builder_id, kind, status, cost, progress, vision_radius, build_radius, level, completed_at)
		SELECT $1, faction_id, $2, 'hut', 'active', '{"food":0,"wood":15,"stone":5,"science":0}', '{"food":0,"wood":15,"stone":5,"science":0}', 5, 8, 1, now()
		FROM players WHERE id = $2
		RETURNING id::text
	`, homeCell, playerID).Scan(&homeID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		UPDATE players SET home_structure_id = $3,
		       last_reported_h3 = $2, last_reported_lat = $4,
		       last_reported_lon = $5, last_reported_at = now() - interval '3 hours',
		       last_h3 = $2, last_lat = $4, last_lon = $5,
		       verified_location_at = now() - interval '3 hours', last_location_at = now() - interval '3 hours',
		       location_revalidation_required = TRUE
		WHERE id = $1
	`, playerID, homeCell, homeID, lat, lon); err != nil {
		t.Fatal(err)
	}

	world := NewWorldService(pool, config.Config{VisionRadius: 0, InteractionRadius: 1, MaxAccuracyM: 100, MaxSpeedMPS: 35}, eventbus.NewInMemoryBus(nil))
	resp, err := world.UpdateLocation(ctx, playerID, LocationRequest{Lat: driftLat, Lon: lon, AccuracyM: 20})
	if err != nil {
		t.Fatal(err)
	}
	if resp.MovementAccepted || resp.DistanceGainedM != 0 || len(resp.NewlyDiscoveredH3) != 0 || resp.Player.EraScore != 100 {
		t.Fatalf("home indoor drift granted movement rewards: %+v", resp)
	}
	if resp.CurrentH3 != homeCell || len(resp.InRangeH3) == 0 {
		t.Fatalf("home indoor drift did not restore in_range_h3: %+v", resp)
	}

	var dbLat, dbLon float64
	var dbRequired bool
	if err := pool.QueryRow(ctx, `
		SELECT last_lat, last_lon, location_revalidation_required FROM players WHERE id = $1
	`, playerID).Scan(&dbLat, &dbLon, &dbRequired); err != nil {
		t.Fatal(err)
	}
	if dbRequired {
		t.Fatal("expected location_revalidation_required to clear on indoor Home drift fix")
	}
	if dbLat != lat || dbLon != lon {
		t.Fatalf("home indoor drift moved verified anchor: got (%v, %v), want (%v, %v)", dbLat, dbLon, lat, lon)
	}
}

func TestBootstrapNearbyPlayersAndUnverifiedHomeRevalidation(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	viewerID := createEraIntegrationPlayer(t, ctx, pool, "bootstrap-viewer", 100)
	mateActiveID := createEraIntegrationPlayer(t, ctx, pool, "bootstrap-mate-active", 100)
	mateHiddenID := createEraIntegrationPlayer(t, ctx, pool, "bootstrap-mate-hidden", 100)
	const lat = 52.1145
	const lon = 4.5355
	activeCell := insertEraLocationHex(t, ctx, pool, "bootstrap-nearby-test", lat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	hiddenCell := insertEraLocationHex(t, ctx, pool, "bootstrap-nearby-test", lat+0.02, lon+0.02, `{"food":0,"wood":0,"stone":0,"science":0}`, "")

	var homeID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO structures (h3_index, faction_id, builder_id, kind, status, cost, progress, vision_radius, build_radius, level, completed_at)
		SELECT $1, faction_id, $2, 'hut', 'active', '{"food":0,"wood":15,"stone":5,"science":0}', '{"food":0,"wood":15,"stone":5,"science":0}', 5, 8, 1, now()
		FROM players WHERE id = $2
		RETURNING id::text
	`, activeCell, viewerID).Scan(&homeID); err != nil {
		t.Fatal(err)
	}
	// Legacy unverified baseline flagged for revalidation at own active Home Hut.
	if _, err := pool.Exec(ctx, `
		UPDATE players SET home_structure_id = $3,
		       last_reported_h3 = $2, last_reported_lat = $4,
		       last_reported_lon = $5, last_reported_at = now() - interval '6 hours',
		       last_h3 = NULL, last_lat = NULL, last_lon = NULL,
		       verified_location_at = NULL, last_location_at = NULL,
		       location_revalidation_required = TRUE
		WHERE id = $1
	`, viewerID, activeCell, homeID, lat, lon); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		UPDATE players SET last_h3 = $2, last_lat = $3, last_lon = $4,
		       verified_location_at = now(), last_location_at = now(),
		       location_revalidation_required = FALSE
		WHERE id = $1
	`, mateActiveID, activeCell, lat, lon); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		UPDATE players SET last_h3 = $2, last_lat = $3, last_lon = $4,
		       verified_location_at = now(), last_location_at = now(),
		       location_revalidation_required = FALSE
		WHERE id = $1
	`, mateHiddenID, hiddenCell, lat+0.02, lon+0.02); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO hex_discoveries (player_id, h3_index, last_visited_at)
		VALUES ($1, $2, now()), ($1, $3, now() - interval '100 hours')
	`, viewerID, activeCell, hiddenCell); err != nil {
		t.Fatal(err)
	}

	world := NewWorldService(pool, config.Config{VisionRadius: 0, InteractionRadius: 1, MaxAccuracyM: 100, MaxSpeedMPS: 35}, eventbus.NewInMemoryBus(nil))
	// Single accurate fix at own Home clears revalidation and verifies baseline without drift or rewards.
	resp, err := world.UpdateLocation(ctx, viewerID, LocationRequest{Lat: lat + 0.00022, Lon: lon, AccuracyM: 20})
	if err != nil {
		t.Fatal(err)
	}
	if resp.MovementAccepted || resp.DistanceGainedM != 0 || resp.CurrentH3 != activeCell || len(resp.InRangeH3) == 0 {
		t.Fatalf("unverified home revalidation unexpected result: %+v", resp)
	}

	boot, err := world.Bootstrap(ctx, viewerID)
	if err != nil {
		t.Fatal(err)
	}
	var sawActive, sawHidden bool
	for _, np := range boot.NearbyPlayers {
		if np.PlayerID == mateActiveID {
			sawActive = true
		}
		if np.PlayerID == mateHiddenID {
			sawHidden = true
		}
	}
	if !sawActive || sawHidden {
		t.Fatalf("bootstrap nearby_players strict-fog mismatch: sawActive=%v sawHidden=%v list=%+v", sawActive, sawHidden, boot.NearbyPlayers)
	}
}
