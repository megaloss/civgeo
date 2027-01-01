package service

import (
	"testing"
	"time"

	"civ-server/internal/domain"
)

func TestTavernHelpersAndSpecs(t *testing.T) {
	bp, ok := domain.StructureBlueprints["tavern"]
	if !ok {
		t.Fatal("expected tavern blueprint")
	}
	if bp.Cost != (domain.Resources{Food: 20, Wood: 50, Stone: 35}) || bp.VisionRadius != 2 || bp.BuildRadius != 5 {
		t.Fatalf("unexpected tavern blueprint: %+v", bp)
	}
	if req, needed := RequiredTechForStructure("tavern"); !needed || req != "harvest_festivals" {
		t.Fatalf("tavern tech = %q/%v, want harvest_festivals/true", req, needed)
	}
	if TavernOwnerCoinsForLevel(1) != 4 || TavernOwnerCoinsForLevel(2) != 7 || TavernOwnerCoinsForLevel(3) != 10 {
		t.Fatal("unexpected tavern owner coin payouts")
	}
	if StructureHousingPopulation("tavern", 1) != 2 || StructureHousingPopulation("tavern", 2) != 4 || StructureHousingPopulation("tavern", 3) != 6 {
		t.Fatal("unexpected tavern housing pop")
	}
	if StructurePowerDemand("tavern", 1) != 0 || StructurePowerDemand("tavern", 2) != 0 || StructurePowerDemand("tavern", 3) != 6 {
		t.Fatal("unexpected tavern power demand")
	}
	if lv2, ok := FindNextStructureUpgrade("tavern", 1); !ok || lv2.Title != "Grand Tavern" || lv2.RequiredTech != "urban_planning" {
		t.Fatalf("unexpected tavern lv2 upgrade: %+v ok=%v", lv2, ok)
	}
	if lv3, ok := FindNextStructureUpgrade("tavern", 2); !ok || lv3.Title != "Wayfarer's Guildhall" || lv3.RequiredTech != "telegraph_exchange" {
		t.Fatalf("unexpected tavern lv3 upgrade: %+v ok=%v", lv3, ok)
	}
}

func TestWeeklyProjectScalingSalvageAndRollover(t *testing.T) {
	tpl := weeklyProjectSpec{Title: "Canal Lock Restoration", Wood: 200, Stone: 120, Food: 150, WalkM: 10000}

	// Small faction (clamped to min 2 -> 0.4x baseline)
	w, s, f, m := ScaleWeeklyProjectTargets(tpl, 1)
	if w != 80 || s != 50 || f != 60 || m != 4000 {
		t.Fatalf("active=1 got (%d,%d,%d,%d), want (80,50,60,4000)", w, s, f, m)
	}
	// Baseline 5 active players -> 1.0x
	w, s, f, m = ScaleWeeklyProjectTargets(tpl, 5)
	if w != 200 || s != 120 || f != 150 || m != 10000 {
		t.Fatalf("active=5 got (%d,%d,%d,%d), want (200,120,150,10000)", w, s, f, m)
	}
	// Large faction (clamped to 12 -> 2.4x baseline)
	w, s, f, m = ScaleWeeklyProjectTargets(tpl, 20)
	if w != 480 || s != 290 || f != 360 || m != 24000 {
		t.Fatalf("active=20 got (%d,%d,%d,%d), want (480,290,360,24000)", w, s, f, m)
	}

	// 66% salvage rounding matches the live 2026-W52 patch exactly.
	salv := WeeklyProjectSalvage(45, 45, 135)
	if salv.Wood != 30 || salv.Stone != 30 || salv.Food != 89 {
		t.Fatalf("salvage(45,45,135) = %+v, want (30,30,89)", salv)
	}
	salv2 := WeeklyProjectSalvage(17, 59, 0)
	if salv2.Wood != 11 || salv2.Stone != 39 || salv2.Food != 0 {
		t.Fatalf("salvage(17,59,0) = %+v, want (11,39,0)", salv2)
	}

	// Wednesday 2026-12-30 14:00 UTC -> next Monday 2027-01-04 00:00 UTC.
	wed := time.Date(2026, 12, 30, 14, 0, 0, 0, time.UTC)
	gotNext := NextISOWeekStart(wed)
	wantNext := time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC)
	if !gotNext.Equal(wantNext) {
		t.Fatalf("NextISOWeekStart(%s) = %s, want %s", wed, gotNext, wantNext)
	}
}
