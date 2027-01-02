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
	// Single active farm Lv.1 -> housing 2 + territory (7/20 = 0) = pop 2, cap 100 + 50 = 150
	pop, housing, terr, uniq, cap := ComputeFactionMetricsDetailed([]domain.StructureDTO{
		{ID: "f-1", H3Index: origin, Kind: "farm", Status: "active", Level: 1, VisionRadius: 1},
	})
	if pop != 2 || housing != 2 || terr != 0 || uniq != 7 || cap != 150 {
		t.Fatalf("unexpected farm metrics: pop=%d housing=%d terr=%d uniq=%d cap=%d", pop, housing, terr, uniq, cap)
	}

	// Hut Lv.1 (k=5 -> 91 hexes, +2 housing) + Outpost Lv.1 (k=3 far away -> +37, +3 housing)
	// + Monument Lv.1 (k=2 -> +19, +2 housing) + under_construction Outpost (ignored)
	farOutpost := pickHexAlongRay(t, origin, 20)
	farMon := pickHexAlongRay(t, farOutpost, 15)
	structs := []domain.StructureDTO{
		{ID: "h-1", H3Index: origin, Kind: "hut", Status: "active", Level: 1, VisionRadius: 5},
		{ID: "o-1", H3Index: farOutpost, Kind: "outpost", Status: "active", Level: 1, VisionRadius: 3},
		{ID: "m-1", H3Index: farMon, Kind: "monument", Status: "active", Level: 1, VisionRadius: 2},
		{ID: "o-uc", H3Index: pickHexAlongRay(t, origin, 4), Kind: "outpost", Status: "under_construction", Level: 1, VisionRadius: 3},
	}
	pop, housing, terr, uniq, cap = ComputeFactionMetricsDetailed(structs)
	expectedCap := 100 + 25 + 150 + 250 // only active hut, outpost & monument count
	if cap != expectedCap {
		t.Fatalf("expected granary cap %d, got %d", expectedCap, cap)
	}
	if uniq != 91+37+19 {
		t.Fatalf("expected deduplicated unique vision 147, got %d", uniq)
	}
	if housing != 7 || terr != 147/20 || pop != 7+(147/20) {
		t.Fatalf("unexpected detailed metrics: pop=%d housing=%d terr=%d", pop, housing, terr)
	}

	// Upgraded structures increase housing & upkeep uses 0.12 Food/Citizen/hr.
	econ := BuildFactionEconomyDTO("f-id", "Settlers", 100, nil, nil, []domain.StructureDTO{
		{ID: "h-1", H3Index: origin, Kind: "hut", Status: "active", Level: 4, VisionRadius: 5},     // +9
		{ID: "o-1", H3Index: farOutpost, Kind: "outpost", Status: "active", Level: 3, VisionRadius: 3}, // +8
		{ID: "w-1", H3Index: farMon, Kind: "watchtower", Status: "active", Level: 2, VisionRadius: 3},  // +0
	}, 2)
	wantHousing := 9 + 8
	wantTerr := (91 + 37 + 37) / 20
	if econ.HousingPopulation != wantHousing || econ.TerritoryPopulation != wantTerr || econ.Population != wantHousing+wantTerr {
		t.Fatalf("unexpected economy pop breakdown: %+v", econ)
	}
	wantUpkeep := float64(wantHousing+wantTerr) * 0.12
	if math.Abs(econ.UpkeepPerHour-wantUpkeep) > 1e-9 {
		t.Fatalf("expected upkeep %v, got %v", wantUpkeep, econ.UpkeepPerHour)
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

	// Level-scaled Farm rates and 60h silo caps (1.0x / 1.6x / 2.3x).
	for _, tc := range []struct {
		level   int
		wantR   float64
		wantCap int
	}{
		{1, 2.0, 120},
		{2, 3.2, 192},
		{3, 4.6, 276},
	} {
		rate, cap := FarmProductionForLevel(tc.level)
		if math.Abs(rate-tc.wantR) > 1e-9 || cap != tc.wantCap {
			t.Fatalf("FarmProductionForLevel(%d) = (%v, %d), want (%v, %d)", tc.level, rate, cap, tc.wantR, tc.wantCap)
		}
	}
	if got := EffectiveFarmFoodForLevel(0, &base, 2, t12); math.Abs(got-38.4) > 1e-9 {
		t.Fatalf("lv2 after 12h: got %v, want 38.4", got)
	}
	if got := EffectiveFarmFoodForLevel(0, &base, 2, t60); math.Abs(got-192.0) > 1e-9 {
		t.Fatalf("lv2 after 60h: got %v, want 192.0", got)
	}
	if got := EffectiveFarmFoodForLevel(0, &base, 3, t12); math.Abs(got-55.2) > 1e-9 {
		t.Fatalf("lv3 after 12h: got %v, want 55.2", got)
	}
	if got := EffectiveFarmFoodForLevel(0, &base, 3, t60); math.Abs(got-276.0) > 1e-9 {
		t.Fatalf("lv3 after 60h: got %v, want 276.0", got)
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

func TestStructureGranaryCapBonusAndFarmTithe(t *testing.T) {
	capCases := []struct {
		kind  string
		level int
		want  int
	}{
		{"outpost", 1, 150},
		{"outpost", 2, 250},
		{"outpost", 3, 400},
		{"monument", 1, 250},
		{"monument", 2, 400},
		{"monument", 3, 600},
		{"farm", 1, 50},
		{"farm", 2, 100},
		{"farm", 3, 150},
		{"hut", 1, 25},
		{"hut", 4, 100},
		{"hut", 6, 150},
		{"watchtower", 2, 0},
	}
	for _, tc := range capCases {
		if got := StructureGranaryCapBonus(tc.kind, tc.level); got != tc.want {
			t.Fatalf("StructureGranaryCapBonus(%q, %d) = %d, want %d", tc.kind, tc.level, got, tc.want)
		}
	}

	titheCases := map[int]int{
		0:   0,
		1:   1,
		5:   1,
		10:  2,
		25:  5,
		120: 24,
	}
	for harvested, want := range titheCases {
		if got := FarmHarvestTithe(harvested); got != want {
			t.Fatalf("FarmHarvestTithe(%d) = %d, want %d", harvested, got, want)
		}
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
