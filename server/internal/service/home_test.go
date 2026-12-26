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

func TestDeriveRelicBuffAll31UniqueAndRareStronger(t *testing.T) {
	if len(RelicCatalog) != 31 {
		t.Fatalf("expected 31 relics in catalog, got %d", len(RelicCatalog))
	}
	seenKeys := make(map[string]string, len(RelicCatalog))
	for _, entry := range RelicCatalog {
		ruin := DeriveRelicBuffBySprite(entry.Key, "ancient_ruin")
		rare := DeriveRelicBuffBySprite(entry.Key, "rare_relic")
		if ruin.Type == "" || ruin.Name == "" || ruin.Description == "" {
			t.Fatalf("empty perk field for %s (ruin): %+v", entry.Key, ruin)
		}
		if rare.Type != ruin.Type {
			t.Fatalf("mismatched buff type for %s: ruin=%s rare=%s", entry.Key, ruin.Type, rare.Type)
		}
		if rare.Value <= ruin.Value {
			t.Fatalf("expected rare_relic value > ancient_ruin for %s: ruin=%v rare=%v", entry.Key, ruin.Value, rare.Value)
		}
		if prev, dup := seenKeys[ruin.Type]; dup {
			t.Fatalf("duplicate buff_key %q between %s and %s", ruin.Type, prev, entry.Key)
		}
		seenKeys[ruin.Type] = entry.Key
	}
	if len(seenKeys) != 31 {
		t.Fatalf("expected 31 unique buff_keys, got %d", len(seenKeys))
	}

	// Verify deterministic fallback via findingID.
	a := DeriveRelicBuff("11111111-1111-1111-1111-111111111111", "ancient_ruin", "Historic Ruin")
	b := DeriveRelicBuff("11111111-1111-1111-1111-111111111111", "ancient_ruin", "Historic Ruin")
	if a != b {
		t.Fatalf("expected deterministic buff for identical findingID")
	}
}

func TestNextRelicDailyResetFixedCET(t *testing.T) {
	// Winter: 04:59 UTC == 05:59 CET -> same day 05:00 UTC (06:00 CET)
	beforeWinter := time.Date(2026, 12, 26, 4, 59, 0, 0, time.UTC)
	wantSame := time.Date(2026, 12, 26, 5, 0, 0, 0, time.UTC)
	if got := NextRelicDailyReset(beforeWinter); !got.Equal(wantSame) {
		t.Fatalf("before 06:00 CET got %s want %s", got, wantSame)
	}

	// Exactly 05:00 UTC == 06:00 CET -> next day 05:00 UTC
	atReset := time.Date(2026, 12, 26, 5, 0, 0, 0, time.UTC)
	wantNext := time.Date(2026, 12, 27, 5, 0, 0, 0, time.UTC)
	if got := NextRelicDailyReset(atReset); !got.Equal(wantNext) {
		t.Fatalf("at 06:00 CET got %s want %s", got, wantNext)
	}

	// Summer (July): fixed CET (UTC+1, NOT CEST UTC+2), so still 05:00 UTC!
	summer := time.Date(2026, 7, 15, 10, 0, 0, 0, time.UTC)
	wantSummer := time.Date(2026, 7, 16, 5, 0, 0, 0, time.UTC)
	if got := NextRelicDailyReset(summer); !got.Equal(wantSummer) {
		t.Fatalf("summer 06:00 CET got %s want %s", got, wantSummer)
	}
}

func TestComputeActiveBuffsAndModifiers(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	future := now.Add(20 * time.Minute)
	past := now.Add(-5 * time.Minute)
	slots := []domain.SlottedRelicDTO{
		{SlotIndex: 1, RelicKind: "rare_relic", BuffType: "fog_radius", BuffValue: 2, ExpiresAt: future},
		{SlotIndex: 2, RelicKind: "ancient_ruin", BuffType: "cycling_cap", BuffValue: 1.5, ExpiresAt: future},
		{SlotIndex: 3, RelicKind: "rare_relic", BuffType: "backpack_cap_bonus", BuffValue: 125, ExpiresAt: past}, // expired ignored
		{SlotIndex: 4, RelicKind: "ancient_ruin", BuffType: "autopilot_yield_pct", BuffValue: 15, ExpiresAt: future},
		{SlotIndex: 5, RelicKind: "rare_relic", BuffType: "npc_market_bonus_coins", BuffValue: 4, ExpiresAt: future},
	}
	buffs := ComputeActiveBuffs(slots, &future, now)
	if buffs.FogRadiusBonus != 1 || buffs.CyclingCapBonus != 1.5 || !buffs.BeaconActive {
		t.Fatalf("unexpected active buffs: %+v", buffs)
	}
	if buffs.BackpackCapBonus != 0 {
		t.Fatalf("expected expired slot to be ignored, got BackpackCapBonus=%d", buffs.BackpackCapBonus)
	}
	if buffs.AutopilotYieldPct != 15 || buffs.NPCSellBonusCoins != 4 || buffs.NPCBuyDiscountCoins != 3 {
		t.Fatalf("unexpected extended buffs: %+v", buffs)
	}

	// Standard 7.0 m/s ceiling rejects 8.0 m/s, whereas Canal Compass (+1.5 -> 8.5 m/s) credits 50%.
	dist := 400.0
	elapsed := 50.0 // 8.0 m/s
	if got := CreditedWalkDistanceWithCap(dist, elapsed, 10.0, 7.0); got != 0 {
		t.Fatalf("expected 0 at 8.0 m/s with base cap 7.0, got %.1f", got)
	}
	if got := CreditedWalkDistanceWithCap(dist, elapsed, 10.0, 7.0+buffs.CyclingCapBonus); got != 200.0 {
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
		t.Fatalf("expected 10 + 8 = 18 Science on 2km milestone with Scholar's bonus, got %d", msRes.Science)
	}

	visited90hAgo := now.Add(-90 * time.Hour)
	if vis := HexVisibilityWithMemory(&visited90hAgo, false, now, 72*time.Hour); vis != "shrouded" {
		t.Fatalf("expected shrouded after 90h at default 72h memory, got %s", vis)
	}
	if vis := HexVisibilityWithMemory(&visited90hAgo, false, now, 120*time.Hour); vis != "active" {
		t.Fatalf("expected active after 90h with 120h Lantern memory, got %s", vis)
	}
}
