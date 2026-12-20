package service

import (
	"testing"

	"civ-server/internal/config"
	"civ-server/internal/domain"
)

func TestComputeMarketTax(t *testing.T) {
	cases := []struct {
		price int
		pct   float64
		want  int
	}{
		{0, 0.10, 0},
		{1, 0.10, 1},
		{9, 0.10, 1},
		{10, 0.10, 1},
		{25, 0.10, 2},
		{100, 0.10, 10},
		{35, 0.15, 5},
	}
	for _, tc := range cases {
		if got := ComputeMarketTax(tc.price, tc.pct); got != tc.want {
			t.Errorf("ComputeMarketTax(%d, %.2f) = %d, want %d", tc.price, tc.pct, got, tc.want)
		}
	}
}

func TestComputeGranaryCoinTaper(t *testing.T) {
	// Sub-20 food earns 0 coins and does not exhaust taper.
	if g, next, ex := ComputeGranaryCoinTaper(10, 0); g != 0 || next != 0 || ex {
		t.Fatalf("10F from 0: got (%d, %d, %v), want (0, 0, false)", g, next, ex)
	}

	// Sequential 20F deposits: 5 -> 3 -> 1 -> 0
	g, minted, ex := ComputeGranaryCoinTaper(20, 0)
	if g != 5 || minted != 5 || ex {
		t.Fatalf("chunk 1: got (%d, %d, %v), want (5, 5, false)", g, minted, ex)
	}
	g, minted, ex = ComputeGranaryCoinTaper(20, minted)
	if g != 3 || minted != 8 || ex {
		t.Fatalf("chunk 2: got (%d, %d, %v), want (3, 8, false)", g, minted, ex)
	}
	g, minted, ex = ComputeGranaryCoinTaper(20, minted)
	if g != 1 || minted != 9 || !ex {
		t.Fatalf("chunk 3: got (%d, %d, %v), want (1, 9, true)", g, minted, ex)
	}
	g, minted, ex = ComputeGranaryCoinTaper(20, minted)
	if g != 0 || minted != 9 || !ex {
		t.Fatalf("chunk 4: got (%d, %d, %v), want (0, 9, true)", g, minted, ex)
	}

	// Multi-chunk single deposits
	g, minted, ex = ComputeGranaryCoinTaper(40, 0)
	if g != 8 || minted != 8 || ex {
		t.Fatalf("40F from 0: got (%d, %d, %v), want (8, 8, false)", g, minted, ex)
	}
	g, minted, ex = ComputeGranaryCoinTaper(80, 0)
	if g != 9 || minted != 9 || !ex {
		t.Fatalf("80F from 0: got (%d, %d, %v), want (9, 9, true)", g, minted, ex)
	}
}

func TestComputeNPCSellPayout(t *testing.T) {
	if c, rem := ComputeNPCSellPayout(2, 8, 60, 0); c != 16 || rem != 44 {
		t.Fatalf("2 batches from 0: got (%d, %d), want (16, 44)", c, rem)
	}
	if c, rem := ComputeNPCSellPayout(2, 8, 60, 50); c != 10 || rem != 0 {
		t.Fatalf("clamped final payout: got (%d, %d), want (10, 0)", c, rem)
	}
	if c, rem := ComputeNPCSellPayout(1, 8, 60, 60); c != 0 || rem != 0 {
		t.Fatalf("empty till: got (%d, %d), want (0, 0)", c, rem)
	}
}

func TestMarketBlueprintAndConfig(t *testing.T) {
	bp, ok := domain.StructureBlueprints["market"]
	if !ok {
		t.Fatal("missing market blueprint")
	}
	if bp.Cost.Wood != 50 || bp.Cost.Stone != 40 || bp.VisionRadius != 2 || bp.BuildRadius != 4 {
		t.Fatalf("unexpected market blueprint: %+v", bp)
	}
	var cfg config.Config
	if got := cfg.BuildRadiusFor("market"); got != 4 {
		t.Fatalf("default BuildRadiusFor(market) = %d, want 4", got)
	}
}
