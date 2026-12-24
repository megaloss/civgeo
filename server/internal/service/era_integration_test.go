package service

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"civ-server/internal/config"
	"civ-server/internal/db"
	"civ-server/internal/domain"
	"github.com/jackc/pgx/v5/pgxpool"
)

// These tests run only against an explicitly supplied disposable PostgreSQL DB.
// CIV_TEST_DATABASE_URL must never point at a development or production database.
func eraIntegrationPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	databaseURL := os.Getenv("CIV_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("CIV_TEST_DATABASE_URL not set; skipping PostgreSQL Era integration tests")
	}
	ctx := context.Background()
	pool, err := db.Connect(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return pool
}

func createEraIntegrationPlayer(t *testing.T, ctx context.Context, pool *pgxpool.Pool, prefix string, score int) string {
	t.Helper()
	username := fmt.Sprintf("%s-%d-%d", prefix, os.Getpid(), time.Now().UnixNano())
	var playerID string
	err := pool.QueryRow(ctx, `
		INSERT INTO players (username, password_hash, faction_id, era_score)
		SELECT $1, 'integration-test-only', id, $2 FROM factions WHERE slug = 'settlers'
		RETURNING id::text
	`, username, score).Scan(&playerID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM players WHERE id = $1`, playerID)
	})
	return playerID
}

func readEraIntegrationState(t *testing.T, ctx context.Context, pool *pgxpool.Pool, playerID string) (domain.Resources, int) {
	t.Helper()
	var raw []byte
	var claims int
	if err := pool.QueryRow(ctx, `
		SELECT p.resources, (SELECT count(*) FROM player_era_rewards r WHERE r.player_id = p.id)
		FROM players p WHERE p.id = $1
	`, playerID).Scan(&raw, &claims); err != nil {
		t.Fatal(err)
	}
	var resources domain.Resources
	if err := json.Unmarshal(raw, &resources); err != nil {
		t.Fatal(err)
	}
	return resources, claims
}

func grantEraIntegrationReward(t *testing.T, ctx context.Context, pool *pgxpool.Pool, playerID string, commit bool) {
	t.Helper()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT id FROM players WHERE id = $1 FOR UPDATE`, playerID); err != nil {
		t.Fatal(err)
	}
	if _, err := grantEraRewards(ctx, tx, playerID); err != nil {
		t.Fatal(err)
	}
	if commit {
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
}

func TestEraRewardsPostgresCommitAndRealReset(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	playerID := createEraIntegrationPlayer(t, ctx, pool, "era-tx", 300)
	starter := domain.Resources{Food: 20, Wood: 20, Stone: 10}
	want := starter.Add(domain.Resources{Food: 20, Wood: 30, Stone: 30, Science: 35})

	// A jumped score grants both rewards once, in one committed transaction.
	grantEraIntegrationReward(t, ctx, pool, playerID, true)
	resources, claims := readEraIntegrationState(t, ctx, pool, playerID)
	if resources != want || claims != 2 {
		t.Fatalf("committed jump: resources=%+v claims=%d, want %+v and 2", resources, claims, want)
	}

	// Exercise the real Account Reset + Bootstrap path, not a simulated SQL reset.
	world := NewWorldService(pool, config.Config{InteractionRadius: 1}, nil)
	reset, err := world.ResetPlayerProgress(ctx, playerID, ResetProgressRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if reset.Player.EraScore != 0 || reset.Player.EraProgress.Era != 1 || reset.Player.Resources != starter {
		t.Fatalf("real reset profile: score=%d era=%+v resources=%+v", reset.Player.EraScore, reset.Player.EraProgress, reset.Player.Resources)
	}
	resources, claims = readEraIntegrationState(t, ctx, pool, playerID)
	if resources != starter || claims != 2 {
		t.Fatalf("reset replay: resources=%+v claims=%d", resources, claims)
	}

	// Even reaching both thresholds again cannot reclaim either reward.
	if _, err := pool.Exec(ctx, `UPDATE players SET era_score = 300 WHERE id = $1`, playerID); err != nil {
		t.Fatal(err)
	}
	grantEraIntegrationReward(t, ctx, pool, playerID, true)
	resources, claims = readEraIntegrationState(t, ctx, pool, playerID)
	if resources != starter || claims != 2 {
		t.Fatalf("post-reset threshold replay: resources=%+v claims=%d", resources, claims)
	}
}

func TestEraRewardsPostgresRollbackAndConcurrentClaims(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	rollbackID := createEraIntegrationPlayer(t, ctx, pool, "era-rb", 300)
	grantEraIntegrationReward(t, ctx, pool, rollbackID, false)
	resources, claims := readEraIntegrationState(t, ctx, pool, rollbackID)
	starter := domain.Resources{Food: 20, Wood: 20, Stone: 10}
	if resources != starter || claims != 0 {
		t.Fatalf("rollback leaked rewards: resources=%+v claims=%d", resources, claims)
	}

	playerID := createEraIntegrationPlayer(t, ctx, pool, "era-race", 300)
	const workers = 8
	start := make(chan struct{})
	errs := make(chan error, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			tx, err := pool.Begin(ctx)
			if err != nil {
				errs <- err
				return
			}
			defer func() { _ = tx.Rollback(ctx) }()
			if _, err = tx.Exec(ctx, `SELECT id FROM players WHERE id = $1 FOR UPDATE`, playerID); err == nil {
				_, err = grantEraRewards(ctx, tx, playerID)
			}
			if err == nil {
				err = tx.Commit(ctx)
			}
			if err != nil {
				errs <- err
			}
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	if t.Failed() {
		return
	}
	resources, claims = readEraIntegrationState(t, ctx, pool, playerID)
	want := starter.Add(domain.Resources{Food: 20, Wood: 30, Stone: 30, Science: 35})
	if resources != want || claims != 2 {
		t.Fatalf("concurrent claims: resources=%+v claims=%d, want %+v and 2", resources, claims, want)
	}
}

func TestEraRewardsPostgresBootstrapCatchUp(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	playerID := createEraIntegrationPlayer(t, ctx, pool, "era-boot", 300)
	if err := syncEraRewards(ctx, pool, playerID); err != nil {
		t.Fatal(err)
	}
	profile, err := loadPlayerProfile(ctx, pool, playerID)
	if err != nil {
		t.Fatal(err)
	}
	if profile.EraProgress.Era != 3 || profile.EraProgress.EraScore != 300 {
		t.Fatalf("bootstrap profile: %+v", profile.EraProgress)
	}
	resources, claims := readEraIntegrationState(t, ctx, pool, playerID)
	want := (domain.Resources{Food: 20, Wood: 20, Stone: 10}).Add(domain.Resources{Food: 20, Wood: 30, Stone: 30, Science: 35})
	if resources != want || claims != 2 {
		t.Fatalf("bootstrap catch-up: resources=%+v claims=%d", resources, claims)
	}
	if err := syncEraRewards(ctx, pool, playerID); err != nil {
		t.Fatal(err)
	}
	resourcesAfter, claimsAfter := readEraIntegrationState(t, ctx, pool, playerID)
	if resourcesAfter != resources || claimsAfter != claims {
		t.Fatalf("second bootstrap duplicated rewards: before=%+v/%d after=%+v/%d", resources, claims, resourcesAfter, claimsAfter)
	}
}
