package service

import (
	"testing"
	"time"
)

func TestVerifiedLocationFreshAt(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	fresh := now.Add(-verifiedLocationFreshness)
	old := now.Add(-verifiedLocationFreshness - time.Nanosecond)
	for _, tc := range []struct {
		name       string
		verifiedAt *time.Time
		required   bool
		want       bool
	}{
		{name: "missing", want: false},
		{name: "fresh", verifiedAt: &fresh, want: true},
		{name: "boundary", verifiedAt: &fresh, want: true},
		{name: "expired", verifiedAt: &old, want: false},
		{name: "future clock", verifiedAt: func() *time.Time { v := now.Add(time.Minute); return &v }(), want: false},
		{name: "revalidation", verifiedAt: &fresh, required: true, want: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := verifiedLocationFreshAt(tc.verifiedAt, tc.required, now); got != tc.want {
				t.Fatalf("fresh=%v want %v", got, tc.want)
			}
		})
	}
}
