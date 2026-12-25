package service

import (
	"testing"
	"time"

	"civ-server/internal/domain"
)

func TestComputeNextWalkStreakAndGrace(t *testing.T) {
	day1 := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC) // Monday
	s, d, gw, pct := ComputeNextWalkStreak(0, nil, nil, day1)
	if s != 1 || pct != 0 || gw != nil {
		t.Fatalf("day1 got streak=%d pct=%d gw=%v", s, pct, gw)
	}

	day2 := day1.Add(24 * time.Hour)
	s, d, gw, pct = ComputeNextWalkStreak(s, &d, gw, day2)
	if s != 2 || pct != 10 {
		t.Fatalf("day2 got streak=%d pct=%d", s, pct)
	}

	// Same-day repeat keeps streak unchanged.
	s, d, gw, pct = ComputeNextWalkStreak(s, &d, gw, day2.Add(3*time.Hour))
	if s != 2 || pct != 10 {
		t.Fatalf("same-day got streak=%d pct=%d", s, pct)
	}

	// Miss 1 day -> rain-day grace saves streak once per ISO week.
	day4 := day2.Add(48 * time.Hour)
	s, d, gw, pct = ComputeNextWalkStreak(s, &d, gw, day4)
	if s != 3 || pct != 20 || gw == nil {
		t.Fatalf("grace day got streak=%d pct=%d gw=%v", s, pct, gw)
	}

	// Miss another day in the SAME week -> resets to 1.
	day6 := day4.Add(48 * time.Hour)
	s, d, gw, pct = ComputeNextWalkStreak(s, &d, gw, day6)
	if s != 1 || pct != 0 {
		t.Fatalf("second miss same week got streak=%d pct=%d", s, pct)
	}

	// Cap at +50%.
	if StreakBonusPercent(10) != 50 {
		t.Fatalf("expected cap 50, got %d", StreakBonusPercent(10))
	}
}

func TestApplyPercentBonusAndContractsAndChronicle(t *testing.T) {
	boosted := ApplyPercentBonus(domain.Resources{Food: 5, Wood: 10, Stone: 0, Science: 4}, 25)
	if boosted != (domain.Resources{Food: 7, Wood: 13, Stone: 0, Science: 5}) {
		t.Fatalf("unexpected boosted resources: %+v", boosted)
	}

	specs := BuildDailyContractSpecs("p-1", time.Date(2026, 12, 25, 8, 0, 0, 0, time.UTC))
	if len(specs) != 3 || specs[0].Kind != "walk_meters" || specs[0].Target != 3000 || specs[1].Kind != "harvest_nodes" {
		t.Fatalf("unexpected daily contract specs: %+v", specs)
	}

	tpl := WeeklyProjectTemplate("2026-W52")
	if tpl.Title == "" || tpl.Wood <= 0 || tpl.WalkM <= 0 {
		t.Fatalf("invalid weekly template: %+v", tpl)
	}

	summary := FormatChronicleEntry("WanderingClaimed", map[string]any{"username": "alice", "title": "Stranded Merchant Cart"})
	if summary != "alice met Stranded Merchant Cart" {
		t.Fatalf("unexpected chronicle summary: %q", summary)
	}
}
