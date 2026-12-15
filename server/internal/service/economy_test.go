package service

import (
	"math"
	"testing"
	"time"

	"civ-server/internal/config"
	"civ-server/internal/domain"
	"civ-server/internal/geo"
)

func TestFarmBlueprintAndMetrics(t *testing.T) {
	farm, ok := domain.StructureBlueprints["farm"]
	if !ok {
		t.Fatal("expected farm blueprint")
	}
	if farm.Cost != (domain.Resources{Wood: 45, Stone: 25}) || farm.VisionRadius != 1 || farm.BuildRadius != 4 {
		t.Fatalf("unexpected farm blueprint: %+v", farm)
	}
	var cfg config.Config
	if cfg.BuildRadiusFor("farm") != 4 {
		t.Fatalf("expected default farm build radius 4, got %d", cfg.BuildRadiusFor("farm"))
	}

	origin := "8a196bb062cffff"
	// Single active farm -> k=1 (7 hexes) -> min pop 1, cap 100
	pop, uniq, cap := ComputeFactionMetrics([]domain.StructureDTO{
		{ID: "f-1", H3Index: origin, Kind: "farm", Status: "active", VisionRadius: 1},
	})
	if pop != 1 || uniq != 7 || cap != 100 {
		t.Fatalf("unexpected farm metrics: pop=%d uniq=%d cap=%d", pop, uniq, cap)
	}

	// Hut (k=5 -> 91 hexes) + Outpost (k=3 far away -> +37) + Monument (k=2) + under_construction Outpost (ignored)
	farOutpost := pickHexAlongRay(t, origin, 20)
	farMon := pickHexAlongRay(t, farOutpost, 15)
	structs := []domain.StructureDTO{
		{ID: "h-1", H3Index: origin, Kind: "hut", Status: "active", VisionRadius: 5},
		{ID: "o-1", H3Index: farOutpost, Kind: "outpost", Status: "active", VisionRadius: 3},
		{ID: "m-1", H3Index: farMon, Kind: "monument", Status: "active", VisionRadius: 2},
		{ID: "o-uc", H3Index: pickHexAlongRay(t, origin, 4), Kind: "outpost", Status: "under_construction", VisionRadius: 3},
	}
	pop, uniq, cap = ComputeFactionMetrics(structs)
	expectedCap := 100 + 150 + 250 // only active outpost & monument count
	if cap != expectedCap {
		t.Fatalf("expected granary cap %d, got %d", expectedCap, cap)
	}
	if uniq != 91+37+19 {
		t.Fatalf("expected deduplicated unique vision 147, got %d", uniq)
	}
	if pop != 147/12 {
		t.Fatalf("expected pop %d, got %d", 147/12, pop)
	}
}

func TestEffectiveFarmFoodAndDepositEra(t *testing.T) {
	base := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)

	if got := EffectiveFarmFood(10.0, nil, base); math.Abs(got-10.0) > 1e-9 {
		t.Fatalf("expected nil lastProducedAt to return stored food 10.0, got %v", got)
	}
	t12 := base.Add(12 * time.Hour)
	if got := EffectiveFarmFood(0, &base, t12); math.Abs(got-24.0) > 1e-9 {
		t.Fatalf("expected 24.0 after 12h, got %v", got)
	}
	t60 := base.Add(60 * time.Hour)
	if got := EffectiveFarmFood(0, &base, t60); math.Abs(got-120.0) > 1e-9 {
		t.Fatalf("expected 120.0 after 60h, got %v", got)
	}
	t96 := base.Add(96 * time.Hour)
	if got := EffectiveFarmFood(15.0, &base, t96); math.Abs(got-120.0) > 1e-9 {
		t.Fatalf("expected cap 120.0 after 96h, got %v", got)
	}

	eraCases := map[int]int{
		0:  0,
		1:  1,
		4:  1,
		5:  1,
		9:  1,
		10: 2,
		25: 5,
	}
	for dep, want := range eraCases {
		if got := GranaryDepositEraReward(dep); got != want {
			t.Fatalf("deposit %d: got era %d, want %d", dep, got, want)
		}
	}
}

func TestScaleResourcesForDecay(t *testing.T) {
	if got := ScaleResourcesForDecay(domain.Resources{Wood: 30, Stone: 15}); got != (domain.Resources{Wood: 18, Stone: 9}) {
		t.Fatalf("unexpected decayed watchtower progress: %+v", got)
	}
	if got := ScaleResourcesForDecay(domain.Resources{Food: 30, Wood: 50, Stone: 40}); got != (domain.Resources{Food: 18, Wood: 30, Stone: 24}) {
		t.Fatalf("unexpected decayed outpost progress: %+v", got)
	}
	if got := ScaleResourcesForDecay(domain.Resources{Wood: 45, Stone: 25}); got != (domain.Resources{Wood: 27, Stone: 15}) {
		t.Fatalf("unexpected decayed farm progress: %+v", got)
	}
}

func TestSelectFrontierDecayTarget(t *testing.T) {
	homeA := "8a196bb062cffff"
	homeB := pickHexAlongRay(t, homeA, 15)
	nearA := pickHexAlongRay(t, homeA, 3)
	midBetween := pickHexAlongRay(t, homeA, 7)
	farFromBoth := pickOuterHexAlong(t, homeA, homeB, 10, 22)

	if dist, err := geo.GridDistance(homeB, farFromBoth); err != nil || dist != 10 {
		t.Fatalf("test setup sanity check failed: dist=%d err=%v", dist, err)
	}

	onlyHuts := []domain.StructureDTO{
		{ID: "hut-a", H3Index: homeA, Kind: "hut", Status: "active"},
	}
	if target := SelectFrontierDecayTarget(onlyHuts); target != nil {
		t.Fatalf("expected nil decay target when only huts exist, got %+v", target)
	}

	structs := []domain.StructureDTO{
		{ID: "hut-a", H3Index: homeA, Kind: "hut", Status: "active"},
		{ID: "hut-b", H3Index: homeB, Kind: "hut", Status: "active"},
		{ID: "wt-near", H3Index: nearA, Kind: "watchtower", Status: "active"},
		{ID: "farm-mid", H3Index: midBetween, Kind: "farm", Status: "active"},
		{ID: "out-far", H3Index: farFromBoth, Kind: "outpost", Status: "active"},
		{ID: "mon-uc", H3Index: pickHexAlongRay(t, homeA, 25), Kind: "monument", Status: "under_construction"},
	}

	target := SelectFrontierDecayTarget(structs)
	if target == nil || target.ID != "out-far" {
		t.Fatalf("expected furthest active non-hut out-far (min dist 10), got %+v", target)
	}
}
