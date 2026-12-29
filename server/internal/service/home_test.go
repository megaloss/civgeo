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
	lv5 := HomeTierSpecFor(5)
	lv6 := HomeTierSpecFor(6)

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
	if lv5.ScienceCost != 400 || lv5.WoodCost != 120 || lv5.StoneCost != 100 || lv5.CoalCost != 40 || lv5.CoinsCost != 500 ||
		lv5.RelicCount != 4 || lv5.MinRareRelics != 1 || lv5.RequiredEra != 5 || lv5.RequiredTech != "steam_workshops" ||
		lv5.BuildRadius != 14 || lv5.RelicSlots != 3 {
		t.Fatalf("unexpected lv5 spec: %+v", lv5)
	}
	if lv6.ScienceCost != 900 || lv6.WoodCost != 250 || lv6.StoneCost != 200 || lv6.CoalCost != 100 || lv6.CoinsCost != 1250 ||
		lv6.RelicCount != 5 || lv6.MinRareRelics != 2 || lv6.RequiredEra != 8 || lv6.BuildRadius != 16 || lv6.RelicSlots != 4 {
		t.Fatalf("unexpected lv6 spec: %+v", lv6)
	}

	info4 := BuildHomeTierInfo(4)
	if info4 == nil || info4.NextLevel == nil || *info4.NextLevel != 5 || info4.NextCoinsCost != 500 || info4.NextCoalCost != 40 || info4.NextRequiredEra != 5 {
		t.Fatalf("unexpected tier info for level 4: %+v", info4)
	}
	info5 := BuildHomeTierInfo(5)
	if info5 == nil || info5.NextLevel == nil || *info5.NextLevel != 6 || info5.NextCoinsCost != 1250 || info5.NextMinRareRelics != 2 || info5.NextRequiredEra != 8 {
		t.Fatalf("unexpected tier info for level 5: %+v", info5)
	}
	info6 := BuildHomeTierInfo(6)
	if info6 == nil || info6.NextLevel != nil {
		t.Fatalf("expected no next level at max tier 6, got %+v", info6)
	}

	if BackpackCapForHomeLevel(5) != 800 || BackpackCapForHomeLevel(6) != 1000 {
		t.Fatalf("unexpected backpack caps: lv5=%d lv6=%d", BackpackCapForHomeLevel(5), BackpackCapForHomeLevel(6))
	}
	if StructureHousingPopulation("hut", 5) != 13 || StructureHousingPopulation("hut", 6) != 18 {
		t.Fatalf("unexpected hut housing: lv5=%d lv6=%d", StructureHousingPopulation("hut", 5), StructureHousingPopulation("hut", 6))
	}
	if StructurePowerDemand("hut", 4) != 0 || StructurePowerDemand("hut", 5) != 8 || StructurePowerDemand("hut", 6) != 15 {
		t.Fatalf("unexpected hut power demand: lv4=%.0f lv5=%.0f lv6=%.0f",
			StructurePowerDemand("hut", 4), StructurePowerDemand("hut", 5), StructurePowerDemand("hut", 6))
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
