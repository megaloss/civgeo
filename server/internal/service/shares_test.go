package service

import (
	"math"
	"testing"
	"time"

	"civ-server/internal/domain"
)

func TestMaintenanceScoreAndStewardTransfer(t *testing.T) {
	if got := MaintenanceScore(30, 15, 0, 10); math.Abs(got-60.0) > 1e-9 {
		t.Fatalf("expected MaintenanceScore 60.0 (30+15+0+10*1.5), got %v", got)
	}

	now := time.Date(2026, 12, 15, 18, 0, 0, 0, time.UTC)
	alice := ShareRecord{
		StructureID: "st-1",
		PlayerID:    "alice",
		Username:    "Alice",
		Wood:        30,
		Stone:       15,
		UpdatedAt:   now.Add(-2 * time.Hour),
	}
	bob := ShareRecord{
		StructureID:    "st-1",
		PlayerID:       "bob",
		Username:       "Bob",
		Wood:           10,
		GranaryFoodFed: 24, // 10 + 36 = 46 > 45!
		UpdatedAt:      now.Add(-1 * time.Hour),
	}

	sid, sname, sscore, myScore, myPct, list := ComputeStructureShares([]ShareRecord{alice, bob}, "alice")
	if sid == nil || *sid != "bob" || *sname != "Bob" {
		t.Fatalf("expected Bob to overtake Steward via Granary 1.5x score, got %v (%v)", sid, sname)
	}
	if math.Abs(sscore-46.0) > 1e-9 || math.Abs(myScore-45.0) > 1e-9 {
		t.Fatalf("unexpected scores steward=%v alice=%v", sscore, myScore)
	}
	if math.Abs(myPct-(45.0/91.0*100.0)) > 0.01 || len(list) != 2 {
		t.Fatalf("unexpected share pct=%v len=%d", myPct, len(list))
	}
}

func TestStewardHarvestBonus(t *testing.T) {
	cases := []struct {
		in   domain.Resources
		want domain.Resources
	}{
		{domain.Resources{Food: 1}, domain.Resources{Food: 2}},
		{domain.Resources{Wood: 5}, domain.Resources{Wood: 6}},
		{domain.Resources{Stone: 6}, domain.Resources{Stone: 8}},
		{domain.Resources{Food: 1, Wood: 5}, domain.Resources{Food: 2, Wood: 6}},
	}
	for _, tc := range cases {
		got, applied := ApplyStewardHarvestBonus(tc.in)
		if !applied || got != tc.want {
			t.Fatalf("ApplyStewardHarvestBonus(%+v) = (%+v, %v), want %+v", tc.in, got, applied, tc.want)
		}
	}
	if got, applied := ApplyStewardFoodBonus(48); !applied || got != 58 {
		t.Fatalf("expected farm 48 -> 58, got (%d, %v)", got, applied)
	}
}

func TestSplitHourlyScienceWithStewards(t *testing.T) {
	origin := "8a196bb062cffff"
	adjacent := pickHexAlongRay(t, origin, 1)

	structs := []domain.StructureDTO{
		{ID: "st-a", H3Index: origin, Kind: "watchtower", Status: "active", VisionRadius: 1},
		{ID: "st-b", H3Index: adjacent, Kind: "watchtower", Status: "active", VisionRadius: 1},
		{ID: "st-orphan", H3Index: pickHexAlongRay(t, origin, 20), Kind: "farm", Status: "active", VisionRadius: 1},
	}
	stewards := map[string]string{
		"st-a":      "alice",
		"st-b":      "bob",
		"st-orphan": "alice",
	}
	connected := map[string]map[string]bool{
		"alice": {"st-a": true}, // st-orphan NOT connected -> gets 0 weight!
		"bob":   {"st-b": true},
	}

	pop := 10
	out := SplitHourlyScienceWithStewards(pop, structs, stewards, connected, []string{"alice", "bob"})
	total := out["alice"] + out["bob"]
	wantTotal := float64(pop) * SciencePerCitizenHr // 1.0 Science total conserved cleanly
	if math.Abs(total-wantTotal) > 1e-9 {
		t.Fatalf("expected conserved total science %v, got %v (alice=%v, bob=%v)", wantTotal, total, out["alice"], out["bob"])
	}
	if math.Abs(out["alice"]-out["bob"]) > 1e-9 {
		t.Fatalf("expected symmetric split between Alice and Bob when orphaned structure suspended, got alice=%v bob=%v", out["alice"], out["bob"])
	}
}

func TestDeductFamineSharesInactiveFirst(t *testing.T) {
	now := time.Date(2026, 12, 15, 18, 0, 0, 0, time.UTC)
	recent := now.Add(-24 * time.Hour)
	old := now.Add(-14 * 24 * time.Hour)

	shares := []ShareRecord{
		{StructureID: "s1", PlayerID: "active", Wood: 30, Stone: 20, LastLocationAt: &recent},
		{StructureID: "s1", PlayerID: "inactive", Wood: 30, Stone: 20, GranaryFoodFed: 10, LastLocationAt: &old},
	}

	// Watchtower/Outpost strip: 24 Wood, 16 Stone -> inactive has 30W/20S, covers entire strip!
	updated := DeductFamineShares(shares, domain.Resources{Wood: 24, Stone: 16}, now)
	if len(updated) != 2 {
		t.Fatalf("expected 2 remaining records, got %d", len(updated))
	}
	if updated[0].Wood != 30 || updated[0].Stone != 20 {
		t.Fatalf("expected active player untouched, got %+v", updated[0])
	}
	if updated[1].Wood != 6 || updated[1].Stone != 4 || updated[1].GranaryFoodFed != 6 {
		t.Fatalf("unexpected remaining inactive share: %+v", updated[1])
	}
}

func TestDeductHalfShare(t *testing.T) {
	rem, dedRes, dedG := DeductHalfShare(ShareRecord{
		PlayerID:       "lapsed",
		Wood:           10,
		Stone:          5,
		Food:           1,
		GranaryFoodFed: 3,
	})
	if dedRes != (domain.Resources{Wood: 5, Stone: 3, Food: 1}) || dedG != 2 {
		t.Fatalf("unexpected deducted resources: %+v granary=%d", dedRes, dedG)
	}
	if rem.Wood != 5 || rem.Stone != 2 || rem.Food != 0 || rem.GranaryFoodFed != 1 {
		t.Fatalf("unexpected remaining share: %+v", rem)
	}
}
