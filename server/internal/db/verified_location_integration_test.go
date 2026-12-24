package db

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"sort"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func migrationTestDatabase(t *testing.T) *pgxpool.Pool {
	t.Helper()
	databaseURL := os.Getenv("CIV_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("CIV_TEST_DATABASE_URL not set; skipping disposable migration tests")
	}
	ctx := context.Background()
	base, err := pgx.ParseConfig(databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	admin, err := pgx.Connect(ctx, base.ConnString())
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("civ_migration_%d_%d", os.Getpid(), time.Now().UnixNano())
	if _, err := admin.Exec(ctx, `CREATE DATABASE "`+name+`"`); err != nil {
		admin.Close(ctx)
		t.Fatal(err)
	}
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		admin.Close(ctx)
		t.Fatal(err)
	}
	cfg.ConnConfig.Database = name
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		admin.Close(ctx)
		t.Fatal(err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		if _, dropErr := admin.Exec(ctx, `DROP DATABASE "`+name+`" WITH (FORCE)`); dropErr != nil {
			t.Error(dropErr)
		}
		admin.Close(ctx)
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		if _, err := admin.Exec(context.Background(), `DROP DATABASE "`+name+`" WITH (FORCE)`); err != nil {
			t.Error(err)
		}
		admin.Close(context.Background())
	})
	return pool
}

func applyMigrationFilesThrough(t *testing.T, pool *pgxpool.Pool, last string) {
	t.Helper()
	entries, err := fs.ReadDir(migrationsFS, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() && entry.Name() <= last {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	for _, name := range names {
		contents, err := migrationsFS.ReadFile("migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(context.Background(), string(contents)); err != nil {
			t.Fatalf("apply %s: %v", name, err)
		}
	}
}

func TestVerifiedLocationMigrationFreshDatabase(t *testing.T) {
	pool := migrationTestDatabase(t)
	ctx := context.Background()
	if err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var reportedH3, verifiedH3 *string
	var reportedAt, verifiedAt *time.Time
	if err := pool.QueryRow(ctx, `
		SELECT last_reported_h3, verified_location_at, last_reported_at, last_h3
		FROM players LIMIT 1
	`).Scan(&reportedH3, &verifiedAt, &reportedAt, &verifiedH3); err != pgx.ErrNoRows {
		t.Fatalf("fresh players query: %v", err)
	}
	var columns int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.columns
		WHERE table_name = 'players' AND column_name IN
		('last_reported_h3', 'last_reported_lat', 'last_reported_lon', 'last_reported_at', 'verified_location_at', 'location_revalidation_required', 'auth_epoch')
	`).Scan(&columns); err != nil {
		t.Fatal(err)
	}
	if columns != 7 {
		t.Fatalf("location/auth columns = %d, want 7", columns)
	}
}

func TestVerifiedLocationMigrationLegacyFixture(t *testing.T) {
	pool := migrationTestDatabase(t)
	ctx := context.Background()
	applyMigrationFilesThrough(t, pool, "014_era_goals.sql")
	legacyAt := time.Now().UTC().Add(-25 * time.Hour).Truncate(time.Microsecond)
	var playerID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO players (username, password_hash, faction_id, last_h3, last_lat, last_lon, last_location_at)
		SELECT 'legacy-location', 'test-only', id, 'legacy-h3', 52.01, 4.43, $1
		FROM factions WHERE slug = 'settlers'
		RETURNING id::text
	`, legacyAt).Scan(&playerID); err != nil {
		t.Fatal(err)
	}
	applyMigrationFilesThrough(t, pool, "015_verified_location.sql")

	var rawH3, gameplayH3, verifiedH3 *string
	var rawLat, gameplayLat *float64
	var rawAt, gameplayAt, verifiedAt *time.Time
	var revalidationRequired bool
	if err := pool.QueryRow(ctx, `
		SELECT last_reported_h3, last_reported_lat, last_reported_at,
		       last_h3, last_lat, last_location_at, verified_location_at, location_revalidation_required
		FROM players WHERE id = $1
	`, playerID).Scan(&rawH3, &rawLat, &rawAt, &gameplayH3, &gameplayLat, &gameplayAt, &verifiedAt, &revalidationRequired); err != nil {
		t.Fatal(err)
	}
	if rawH3 == nil || *rawH3 != "legacy-h3" || rawLat == nil || *rawLat != 52.01 || rawAt == nil || rawAt.UnixMicro() != legacyAt.UnixMicro() {
		t.Fatalf("legacy raw baseline not preserved: h3=%v lat=%v at=%v", rawH3, rawLat, rawAt)
	}
	if gameplayH3 != nil || gameplayLat != nil || verifiedH3 != nil || verifiedAt != nil || revalidationRequired {
		t.Fatalf("legacy report inherited gameplay trust: h3=%v lat=%v verified=%v/%v", gameplayH3, gameplayLat, verifiedH3, verifiedAt)
	}
	if gameplayAt == nil || gameplayAt.UnixMicro() != legacyAt.UnixMicro() {
		t.Fatalf("legacy away clock changed: %v, want %v", gameplayAt, legacyAt)
	}

	// Reapplying the idempotent migration must not overwrite the raw baseline or
	// restore verified coordinates.
	applyMigrationFilesThrough(t, pool, "015_verified_location.sql")
	if err := pool.QueryRow(ctx, `SELECT last_reported_h3, last_h3, verified_location_at FROM players WHERE id = $1`, playerID).Scan(&rawH3, &gameplayH3, &verifiedAt); err != nil {
		t.Fatal(err)
	}
	if rawH3 == nil || *rawH3 != "legacy-h3" || gameplayH3 != nil || verifiedAt != nil {
		t.Fatalf("migration replay changed location trust: %v %v %v", rawH3, gameplayH3, verifiedAt)
	}
}

func TestAuthEpochMigrationRevokesLegacyTokens(t *testing.T) {
	pool := migrationTestDatabase(t)
	ctx := context.Background()
	applyMigrationFilesThrough(t, pool, "015_verified_location.sql")
	var playerID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO players (username, password_hash, faction_id)
		SELECT 'legacy-auth-epoch', 'test-only', id FROM factions WHERE slug = 'settlers'
		RETURNING id::text
	`).Scan(&playerID); err != nil {
		t.Fatal(err)
	}
	applyMigrationFilesThrough(t, pool, "016_auth_epochs.sql")
	var epoch int64
	if err := pool.QueryRow(ctx, `SELECT auth_epoch FROM players WHERE id = $1`, playerID).Scan(&epoch); err != nil {
		t.Fatal(err)
	}
	if epoch != 1 {
		t.Fatalf("legacy auth epoch=%d want 1 so epoch-zero JWTs are revoked", epoch)
	}
	var freshEpoch int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO players (username, password_hash, faction_id)
		SELECT 'fresh-auth-epoch', 'test-only', id FROM factions WHERE slug = 'settlers'
		RETURNING auth_epoch
	`).Scan(&freshEpoch); err != nil {
		t.Fatal(err)
	}
	if freshEpoch != 0 {
		t.Fatalf("fresh auth epoch=%d want 0", freshEpoch)
	}
}
