package service

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"testing"

	"civ-server/internal/config"
)

func TestEraRewardsPostgresBootstrapMissingPlayerIsNotFound(t *testing.T) {
	pool := eraIntegrationPool(t)
	world := NewWorldService(pool, config.Config{InteractionRadius: 1}, nil)

	_, err := world.Bootstrap(context.Background(), "00000000-0000-0000-0000-000000000001")
	if err == nil {
		t.Fatal("Bootstrap succeeded for an unknown player")
	}
	var appErr *AppError
	if !errors.As(err, &appErr) {
		t.Fatalf("Bootstrap error type = %T, want *AppError: %v", err, err)
	}
	if appErr.Status != http.StatusNotFound || appErr.Code != "player_not_found" {
		t.Fatalf("Bootstrap error = %+v, want 404 player_not_found", appErr)
	}
}

func TestEraRewardsPostgresProfileKeepsClaimedErasAfterReset(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	playerID := createEraIntegrationPlayer(t, ctx, pool, "era-profile", 300)
	if err := syncEraRewards(ctx, pool, playerID); err != nil {
		t.Fatal(err)
	}

	profile, err := loadPlayerProfile(ctx, pool, playerID)
	if err != nil {
		t.Fatal(err)
	}
	if want := []int{2, 3}; !reflect.DeepEqual(profile.EraProgress.ClaimedRewardEras, want) {
		t.Fatalf("claimed eras = %v, want %v", profile.EraProgress.ClaimedRewardEras, want)
	}

	world := NewWorldService(pool, config.Config{InteractionRadius: 1}, nil)
	reset, err := world.ResetPlayerProgress(ctx, playerID, ResetProgressRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if reset.Player.EraScore != 0 || reset.Player.EraProgress.Era != 1 || reset.Player.EraProgress.NextEra != 2 {
		t.Fatalf("reset progress = %+v, want Settler moving toward Pioneer", reset.Player.EraProgress)
	}
	if want := []int{2, 3}; !reflect.DeepEqual(reset.Player.EraProgress.ClaimedRewardEras, want) {
		t.Fatalf("reset claimed eras = %v, want permanent claims %v", reset.Player.EraProgress.ClaimedRewardEras, want)
	}
}
