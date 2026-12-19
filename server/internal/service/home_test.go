package service

import (
	"testing"
	"time"

	"civ-server/internal/domain"
)

func TestHomeTierSpecsAndProgression(t *testing.T) {
	lv1 := HomeTierSpecFor(1)
	lv2 := HomeTierSpecFor(2)
	lv3 := HomeTierSpecFor(3)
	lv4 := HomeTierSpecFor(4)

	if lv1.BuildRadius != 8 || lv1.RelicSlots != 0 {
		t.Fatalf("unexpected lv1 spec: %+v", lv1)
	}
	if lv2.ScienceCost != 30 || lv2.RelicCount != 1 || lv2.MinRareRelics != 0 || lv2.BuildRadius != 8 {
		t.Fatalf("unexpected lv2 spec: %+v", lv2)
	}
	if lv3.ScienceCost != 75 || lv3.RelicCount != 2 || lv3.BuildRadius != 12 || lv3.RelicSlots != 1 {
		t.Fatalf("unexpected lv3 spec: %+v", lv3)
	}
	if lv4.ScienceCost != 150 || lv4.RelicCount != 3 || lv4.MinRareRelics != 1 || lv4.RelicSlots != 2 {
		t.Fatalf("unexpected lv4 spec: %+v", lv4)
	}

	info3 := BuildHomeTierInfo(3)
	if info3 == nil || info3.NextLevel == nil || *info3.NextLevel != 4 || info3.NextScienceCost != 150 || info3.NextMinRareRelics != 1 {
		t.Fatalf("unexpected tier info for level 3: %+v", info3)
	}
	info4 := BuildHomeTierInfo(4)
	if info4 == nil || info4.NextLevel != nil {
		t.Fatalf("expected no next level at max tier 4, got %+v", info4)
	}
}

func TestDeriveRelicBuffDeterministicAndTyped(t *testing.T) {
	park := DeriveRelicBuff("id-1", "ancient_ruin", "Arboretum-Heempark Delft")
	if park.Type != "harvest_bonus" || park.Value != 1 {
		t.Fatalf("expected Polder Plowshare +1 for park ancient_ruin, got %+v", park)
	}

	canalRare := DeriveRelicBuff("id-2", "rare_relic", "De Toren van Duikersloot")
	if canalRare.Type != "cycling_cap" || canalRare.Value != 2.25 {
		t.Fatalf("expected Canal Compass +2.25 for sloot rare_relic, got %+v", canalRare)
	}

	church := DeriveRelicBuff("id-3", "ancient_ruin", "Christ the King")
	if church.Type != "science_bonus" || church.Value != 1 {
		t.Fatalf("expected Scholar's Astrolabe +1 for church ancient_ruin, got %+v", church)
	}

	monumentRare := DeriveRelicBuff("id-4", "rare_relic", "Oorlogsmonument Delft")
	if monumentRare.Type != "fog_radius" || monumentRare.Value != 1 {
		t.Fatalf("expected Cartographer's Lens fog_radius for rare monument, got %+v", monumentRare)
	}

	monumentAncient := DeriveRelicBuff("id-4", "ancient_ruin", "Oorlogsmonument Delft")
	if monumentAncient.Type != "shroud_memory" || monumentAncient.Value != 48 {
		t.Fatalf("expected Cartographer's Lens +48h shroud_memory for ancient monument, got %+v", monumentAncient)
	}

	// Generic titles distribute deterministically by findingID.
	a := DeriveRelicBuff("11111111-1111-1111-1111-111111111111", "ancient_ruin", "Historic Ruin")
	b := DeriveRelicBuff("11111111-1111-1111-1111-111111111111", "ancient_ruin", "Historic Ruin")
	if a != b {
		t.Fatalf("expected deterministic buff for identical findingID")
	}
}

func TestComputeActiveBuffsAndModifiers(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	future := now.Add(20 * time.Minute)
	slots := []domain.SlottedRelicDTO{
		{SlotIndex: 1, RelicKind: "rare_relic", BuffType: "fog_radius", BuffValue: 1},
		{SlotIndex: 2, RelicKind: "ancient_ruin", BuffType: "cycling_cap", BuffValue: 1.5},
	}
	buffs := ComputeActiveBuffs(slots, &future, now)
	if buffs.FogRadiusBonus != 1 || buffs.CyclingCapBonus != 1.5 || !buffs.BeaconActive {
		t.Fatalf("unexpected active buffs: %+v", buffs)
	}

	// Standard 7.0 m/s ceiling rejects 8.0 m/s, whereas Canal Compass (+1.5 -> 8.5 m/s) credits 50%.
	dist := 400.0
	elapsed := 50.0 // 8.0 m/s
	if got := CreditedWalkDistanceWithCap(dist, elapsed, 10.0, false, 7.0); got != 0 {
		t.Fatalf("expected 0 at 8.0 m/s with base cap 7.0, got %.1f", got)
	}
	if got := CreditedWalkDistanceWithCap(dist, elapsed, 10.0, false, 7.0+buffs.CyclingCapBonus); got != 200.0 {
		t.Fatalf("expected 200m (50%% cycling credit) at 8.0 m/s with Canal Compass, got %.1f", got)
	}

	if got := ApplyBeaconEraBonus(25, true); got != 28 {
		t.Fatalf("expected ceil(25*1.10)=28 with active beacon, got %d", got)
	}
	if got := ApplyBeaconEraBonus(25, false); got != 25 {
		t.Fatalf("expected 25 without active beacon, got %d", got)
	}

	_, _, msRes, _, _ := EvaluateDistanceMilestonesWithBonus(2100.0, 4, 0, 8)
	if msRes.Science != 18 {
		t.Fatalf("expected 10 + 8 = 18 Science on 2km milestone with rare Scholar's Astrolabe, got %d", msRes.Science)
	}

	visited90hAgo := now.Add(-90 * time.Hour)
	if vis := HexVisibilityWithMemory(&visited90hAgo, false, now, 72*time.Hour); vis != "shrouded" {
		t.Fatalf("expected shrouded after 90h at default 72h memory, got %s", vis)
	}
	if vis := HexVisibilityWithMemory(&visited90hAgo, false, now, 120*time.Hour); vis != "active" {
		t.Fatalf("expected active after 90h with 120h Cartographer's Lens memory, got %s", vis)
	}
}
