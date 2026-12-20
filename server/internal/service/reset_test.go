package service

import (
	"math"
	"testing"
	"time"
)

func TestComputePostResetGranary(t *testing.T) {
	// 1. Solo player reset restores starter 100.0 and clears famine.
	res := ComputePostResetGranary(187.7, 150, 0, 100, false)
	if math.Abs(res.GranaryFood-100.0) > 1e-9 || !res.ClearFamine || res.StartFamine {
		t.Fatalf("solo reset: got %+v, want {100, clear=true, start=false}", res)
	}

	// 2. Co-op proportional deduction (150 / 200 = 75% removed, 25% kept).
	res = ComputePostResetGranary(120.0, 150, 50, 100, true)
	if math.Abs(res.GranaryFood-30.0) > 1e-9 || !res.ClearFamine || res.StartFamine {
		t.Fatalf("co-op proportional: got %+v, want {30, clear=true, start=false}", res)
	}

	// 3. Co-op cap clamp after Outpost removal/regression.
	res = ComputePostResetGranary(220.0, 0, 100, 100, true)
	if math.Abs(res.GranaryFood-100.0) > 1e-9 || !res.ClearFamine || res.StartFamine {
		t.Fatalf("co-op cap clamp: got %+v, want {100, clear=true, start=false}", res)
	}

	// 4. Anti-exploit: only resetting player fed in co-op faction -> drops to 0 and starts famine.
	res = ComputePostResetGranary(80.0, 100, 0, 100, true)
	if res.GranaryFood != 0 || res.ClearFamine || !res.StartFamine {
		t.Fatalf("co-op only-resetter-fed: got %+v, want {0, clear=false, start=true}", res)
	}

	// 5. Nobody fed in co-op faction -> preserve existing starter granary stock.
	res = ComputePostResetGranary(85.0, 0, 0, 100, true)
	if math.Abs(res.GranaryFood-85.0) > 1e-9 || !res.ClearFamine || res.StartFamine {
		t.Fatalf("co-op none fed: got %+v, want {85, clear=true, start=false}", res)
	}

	// 6. Solo faction already in famine resets cleanly to 100.0 and clears famine.
	res = ComputePostResetGranary(0.0, 0, 0, 100, false)
	if math.Abs(res.GranaryFood-100.0) > 1e-9 || !res.ClearFamine || res.StartFamine {
		t.Fatalf("solo famine reset: got %+v, want {100, clear=true, start=false}", res)
	}
}

func TestPickReplacementBuilder(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	t1 := t0.Add(time.Hour)

	shares := []ShareRecord{
		{PlayerID: "p-reset", Username: "resetter", Wood: 50, Stone: 40, UpdatedAt: t0},
		{PlayerID: "p-b", Username: "bob", Wood: 10, Stone: 10, UpdatedAt: t1},
		{PlayerID: "p-a", Username: "alice", Wood: 15, Stone: 5, UpdatedAt: t0},
	}
	got, ok := PickReplacementBuilder(shares, "p-reset")
	if !ok || got != "p-a" {
		t.Fatalf("tie-break replacement builder: got (%q, %v), want (\"p-a\", true)", got, ok)
	}

	shares[1].GranaryFoodFed = 10 // +15 score -> bob takes lead
	got, ok = PickReplacementBuilder(shares, "p-reset")
	if !ok || got != "p-b" {
		t.Fatalf("highest score replacement builder: got (%q, %v), want (\"p-b\", true)", got, ok)
	}

	solo := []ShareRecord{{PlayerID: "p-reset", Username: "resetter", Wood: 50}}
	if got, ok = PickReplacementBuilder(solo, "p-reset"); ok || got != "" {
		t.Fatalf("solo shares: got (%q, %v), want (\"\", false)", got, ok)
	}
}
