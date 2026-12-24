package service

import (
	"context"
	"reflect"
	"testing"

	"civ-server/internal/auth"
	"civ-server/internal/domain"
)

func TestEraRewardsPostgresLoginSyncsOnce(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	playerID := createEraIntegrationPlayer(t, ctx, pool, "era-login", PioneerEraThreshold)

	const password = "era-login-password"
	hash, err := auth.HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	var username string
	if err := pool.QueryRow(ctx, `
		UPDATE players SET password_hash = $1 WHERE id = $2 RETURNING username
	`, hash, playerID).Scan(&username); err != nil {
		t.Fatal(err)
	}

	authService := NewAuthService(pool, "era-integration-test-secret")
	if _, err := authService.Login(ctx, username, "wrong-password"); err == nil {
		t.Fatal("login with wrong password succeeded")
	}
	starter := domain.Resources{Food: 20, Wood: 20, Stone: 10}
	resources, claims := readEraIntegrationState(t, ctx, pool, playerID)
	if resources != starter || claims != 0 {
		t.Fatalf("failed login changed Era state: resources=%+v claims=%d", resources, claims)
	}

	first, err := authService.Login(ctx, username, password)
	if err != nil {
		t.Fatal(err)
	}
	want := starter.Add(domain.Resources{Science: 10, Wood: 10, Stone: 10})
	if first.Player.Resources != want {
		t.Fatalf("first login resources = %+v, want %+v", first.Player.Resources, want)
	}
	if claimed := first.Player.EraProgress.ClaimedRewardEras; !reflect.DeepEqual(claimed, []int{2}) {
		t.Fatalf("first login claimed eras = %v, want [2]", claimed)
	}
	if first.Token == "" {
		t.Fatal("first login returned an empty token")
	}

	second, err := authService.Login(ctx, username, password)
	if err != nil {
		t.Fatal(err)
	}
	if second.Player.Resources != want {
		t.Fatalf("second login resources = %+v, want no duplicate grant %+v", second.Player.Resources, want)
	}
	if claimed := second.Player.EraProgress.ClaimedRewardEras; !reflect.DeepEqual(claimed, []int{2}) {
		t.Fatalf("second login claimed eras = %v, want [2]", claimed)
	}
	resources, claims = readEraIntegrationState(t, ctx, pool, playerID)
	if resources != want || claims != 1 {
		t.Fatalf("login replay: resources=%+v claims=%d, want %+v and 1", resources, claims, want)
	}
}
