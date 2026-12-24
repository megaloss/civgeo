package service

import (
	"testing"
	"time"

	"civ-server/internal/domain"
)

func TestResourcesClampAndAffordability(t *testing.T) {
	cost := domain.Resources{Wood: 30, Stone: 15}
	progress := domain.Resources{Wood: 20, Stone: 5}
	offer := domain.Resources{Food: 10, Wood: 25, Stone: 5, Science: 4}

	clamped := offer.ClampToRemaining(cost, progress)
	expected := domain.Resources{Wood: 10, Stone: 5}
	if clamped != expected {
		t.Fatalf("expected clamped %+v, got %+v", expected, clamped)
	}

	inventory := domain.Resources{Food: 20, Wood: 10, Stone: 10}
	if !inventory.CanAfford(clamped) {
		t.Fatal("expected inventory to afford clamped contribution")
	}

	after := inventory.Sub(clamped)
	if after != (domain.Resources{Food: 20, Wood: 0, Stone: 5}) {
		t.Fatalf("unexpected inventory after subtraction: %+v", after)
	}

	updatedProgress := progress.Add(domain.Resources{Wood: 10, Stone: 10})
	if !updatedProgress.Meets(cost) {
		t.Fatalf("expected progress %+v to meet cost %+v", updatedProgress, cost)
	}
}

func TestCreditedWalkDistance(t *testing.T) {
	// Walking at 2.0 m/s -> 100% credit
	if got := CreditedWalkDistance(100, 50, 10); got != 100 {
		t.Fatalf("expected 100m walking credit, got %v", got)
	}
	// Cycling at 6.0 m/s -> 50% credit
	if got := CreditedWalkDistance(120, 20, 12); got != 60 {
		t.Fatalf("expected 60m cycling credit, got %v", got)
	}
	// Driving at 15.0 m/s -> 0% credit
	if got := CreditedWalkDistance(300, 20, 10); got != 0 {
		t.Fatalf("expected 0m driving credit, got %v", got)
	}
	// Jitter < 15m -> 0% credit
	if got := CreditedWalkDistance(10, 10, 8); got != 0 {
		t.Fatalf("expected 0m jitter credit, got %v", got)
	}
	// Non-positive elapsed time is never silently treated as one second.
	if got := CreditedWalkDistance(20, 0, 10); got != 0 {
		t.Fatalf("expected 0m for non-positive elapsed time, got %v", got)
	}
	// Coarse GPS > 50m -> 0% credit
	if got := CreditedWalkDistance(100, 50, 65); got != 0 {
		t.Fatalf("expected 0m coarse GPS credit, got %v", got)
	}
}

func TestEvaluateDistanceMilestones(t *testing.T) {
	n500, n2k, res, era, labels := EvaluateDistanceMilestones(2100, 3, 0)
	if n500 != 4 || n2k != 1 {
		t.Fatalf("unexpected milestone counts: 500m=%d, 2km=%d", n500, n2k)
	}
	expectedRes := domain.Resources{Food: 5, Wood: 5, Stone: 3, Science: 10}
	if res != expectedRes {
		t.Fatalf("expected reward %+v, got %+v", expectedRes, res)
	}
	if era != 25 {
		t.Fatalf("expected 25 era bonus, got %d", era)
	}
	if len(labels) != 2 || labels[0] != "supply_cart_500m" || labels[1] != "expedition_2km" {
		t.Fatalf("unexpected labels: %+v", labels)
	}
}

func TestHexVisibilityShroudThreshold(t *testing.T) {
	now := time.Date(2026, 12, 12, 20, 0, 0, 0, time.UTC)
	recent := now.Add(-48 * time.Hour)
	stale := now.Add(-73 * time.Hour)

	if got := HexVisibility(&recent, false, now); got != "active" {
		t.Fatalf("expected recent visit to be active, got %s", got)
	}
	if got := HexVisibility(&stale, false, now); got != "shrouded" {
		t.Fatalf("expected >72h visit without watchtower to be shrouded, got %s", got)
	}
	if got := HexVisibility(&stale, true, now); got != "active" {
		t.Fatalf("expected stale visit inside watchtower vision to remain active, got %s", got)
	}
	if got := HexVisibility(nil, true, now); got != "active" {
		t.Fatalf("expected never-visited hex inside watchtower vision to be active, got %s", got)
	}
}

func TestRollFishingCatchBrackets(t *testing.T) {
	cases := []struct {
		roll   float64
		yields domain.Resources
		era    int
		title  string
	}{
		{0.05, domain.Resources{Food: 1}, 1, "Old Leather Boot"},
		{0.30, domain.Resources{Food: 4}, 2, "Canal Perch"},
		{0.65, domain.Resources{Food: 7}, 3, "Big Dutch Pike"},
		{0.85, domain.Resources{Food: 3, Wood: 4, Stone: 2}, 4, "Sunken Driftwood & Stones"},
		{0.97, domain.Resources{Food: 8, Science: 5}, 8, "Golden Koi & Canal Relic"},
	}

	for _, tc := range cases {
		y, era, title, msg := RollFishingCatch(tc.roll)
		if y != tc.yields || era != tc.era || title != tc.title || msg == "" {
			t.Fatalf("roll %.2f: got (%+v, %d, %q, %q), want (%+v, %d, %q)", tc.roll, y, era, title, msg, tc.yields, tc.era, tc.title)
		}
	}
}
