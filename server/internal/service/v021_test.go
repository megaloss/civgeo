package service

import (
	"testing"

	"civ-server/internal/domain"
)

func TestBackpackCapForHomeLevel(t *testing.T) {
	cases := []struct {
		level int
		want  int
	}{
		{0, 250},
		{1, 250},
		{2, 350},
		{3, 450},
		{4, 600},
		{5, 800},
		{6, 1000},
		{7, 1000},
	}
	for _, tc := range cases {
		if got := BackpackCapForHomeLevel(tc.level); got != tc.want {
			t.Fatalf("homeLevel=%d: got %d, want %d", tc.level, got, tc.want)
		}
	}
}

func TestClampGainToBackpack(t *testing.T) {
	cur := domain.Resources{Food: 100, Wood: 100, Stone: 40, Science: 500}
	gain := domain.Resources{Food: 8, Wood: 5, Stone: 4, Science: 12}
	applied, dropped := ClampGainToBackpack(cur, gain, 250)
	if applied.Science != 12 || dropped.Science != 0 {
		t.Fatalf("science must be uncapped: applied=%+v dropped=%+v", applied, dropped)
	}
	if PhysicalResourceTotal(applied) != 10 {
		t.Fatalf("expected 10 physical applied, got %+v", applied)
	}
	if applied.Food != 8 || applied.Wood != 2 || applied.Stone != 0 {
		t.Fatalf("unexpected allocation: %+v", applied)
	}
	if dropped.Wood != 3 || dropped.Stone != 4 {
		t.Fatalf("unexpected dropped: %+v", dropped)
	}

	full := domain.Resources{Food: 150, Wood: 100, Stone: 10}
	appliedFull, droppedFull := ClampGainToBackpack(full, domain.Resources{Wood: 5, Science: 2}, 250)
	if appliedFull.Wood != 0 || appliedFull.Science != 2 || droppedFull.Wood != 5 {
		t.Fatalf("over-cap clamp failed: applied=%+v dropped=%+v", appliedFull, droppedFull)
	}
}

func TestWarehouseCapForLevel(t *testing.T) {
	if got := WarehouseCapForLevel(1); got != 600 {
		t.Fatalf("lv1 warehouse cap got %d want 600", got)
	}
	if got := WarehouseCapForLevel(2); got != 1200 {
		t.Fatalf("lv2 warehouse cap got %d want 1200", got)
	}
	spec, ok := FindNextStructureUpgrade("warehouse", 1)
	if !ok || spec.Title != "Grand Depot" || spec.RequiredTech != "masonry" {
		t.Fatalf("unexpected warehouse upgrade spec: ok=%v spec=%+v", ok, spec)
	}
}

func TestSplitPassiveAmountAndShares(t *testing.T) {
	fee, pool := SplitPassiveAmount(54)
	if fee != 13 || pool != 41 {
		t.Fatalf("54 split got (%d, %d) want (13, 41)", fee, pool)
	}
	fee1, pool1 := SplitPassiveAmount(1)
	if fee1 != 0 || pool1 != 1 {
		t.Fatalf("1 split got (%d, %d) want (0, 1)", fee1, pool1)
	}
	fee2, pool2 := SplitPassiveAmount(2)
	if fee2 != 1 || pool2 != 1 {
		t.Fatalf("2 split got (%d, %d) want (1, 1)", fee2, pool2)
	}

	owners := []domain.StructureShareDTO{
		{PlayerID: "top", MaintenanceScore: 60},
		{PlayerID: "co", MaintenanceScore: 40},
	}
	alloc := allocateOwnerShares(pool, owners)
	if alloc["top"]+alloc["co"] != pool {
		t.Fatalf("allocated sum %d != pool %d (%v)", alloc["top"]+alloc["co"], pool, alloc)
	}
	if alloc["top"] != 25 || alloc["co"] != 16 {
		t.Fatalf("unexpected allocation: %v", alloc)
	}
}

func TestScaleAutopilotResources(t *testing.T) {
	in := domain.Resources{Food: 10, Wood: 5, Stone: 1, Science: 0}
	got := scaleAutopilotResources(in, AutopilotYieldScale)
	if got.Food != 6 || got.Wood != 3 || got.Stone != 1 || got.Science != 0 {
		t.Fatalf("unexpected autopilot scaling: %+v", got)
	}
	if full := scaleAutopilotResources(in, 1.0); full != in {
		t.Fatalf("scale 1.0 should preserve exact values: %+v", full)
	}
}

func TestFitsInBackpack(t *testing.T) {
	if !FitsInBackpack(domain.Resources{Food: 100, Wood: 100}, domain.Resources{Stone: 50}, 250) {
		t.Fatal("exact cap should fit")
	}
	if !FitsInBackpack(domain.Resources{Food: 100, Wood: 50}, domain.Resources{Stone: 50}, 250) {
		t.Fatal("within cap should fit")
	}
	if FitsInBackpack(domain.Resources{Food: 100, Wood: 100, Stone: 40}, domain.Resources{Wood: 11}, 250) {
		t.Fatal("over cap should not fit")
	}
	if !FitsInBackpack(domain.Resources{Food: 200, Wood: 100}, domain.Resources{Science: 50}, 250) {
		t.Fatal("pure science gain should always fit even when over cap")
	}
	if FitsInBackpack(domain.Resources{Food: 100, Wood: 100, Stone: 40, Coal: 10}, domain.Resources{Coal: 1}, 250) {
		t.Fatal("coal must count toward physical backpack cap")
	}
}
