package httpapi

import (
	"fmt"
	"testing"
	"time"
)

func TestTokenBucketLimiterCapsUniqueKeysDuringFlood(t *testing.T) {
	limiter := newTokenBucketLimiter(0, 1)
	limiter.maxBuckets = 4
	now := time.Unix(100, 0)
	limiter.now = func() time.Time { return now }

	allowed := 0
	for i := 0; i < 10000; i++ {
		if limiter.allow(fmt.Sprintf("attacker-%d", i)) {
			allowed++
		}
		if len(limiter.buckets) > limiter.maxBuckets {
			t.Fatalf("bucket map grew to %d, cap %d", len(limiter.buckets), limiter.maxBuckets)
		}
	}
	if len(limiter.buckets) != limiter.maxBuckets {
		t.Fatalf("bucket count = %d, want %d", len(limiter.buckets), limiter.maxBuckets)
	}
	if limiter.overflow == nil {
		t.Fatal("new keys did not use shared overflow bucket")
	}
	// Four independent bursts plus one shared overflow burst are admitted.
	if allowed != limiter.maxBuckets+1 {
		t.Fatalf("allowed requests = %d, want %d", allowed, limiter.maxBuckets+1)
	}
}

func TestTokenBucketLimiterOverflowRefills(t *testing.T) {
	limiter := newTokenBucketLimiter(1, 1)
	limiter.maxBuckets = 1
	now := time.Unix(100, 0)
	limiter.now = func() time.Time { return now }

	if !limiter.allow("first") || !limiter.allow("overflow-a") {
		t.Fatal("initial independent and overflow bursts were not available")
	}
	if limiter.allow("overflow-b") {
		t.Fatal("overflow bucket admitted more than its burst")
	}
	now = now.Add(time.Second)
	if !limiter.allow("overflow-c") {
		t.Fatal("shared overflow bucket did not refill")
	}
	if len(limiter.buckets) != 1 {
		t.Fatalf("bucket count = %d, want 1", len(limiter.buckets))
	}
}

func TestTokenBucketLimiterDeniedRequestRunsExpiry(t *testing.T) {
	limiter := newTokenBucketLimiter(0, 1)
	limiter.maxBuckets = 2
	now := time.Unix(100, 0)
	limiter.now = func() time.Time { return now }

	if !limiter.allow("expired") {
		t.Fatal("initial request was limited")
	}
	now = now.Add(5 * time.Minute)
	if !limiter.allow("fresh") {
		t.Fatal("second request was limited")
	}
	now = now.Add(6 * time.Minute)
	if limiter.allow("fresh") {
		t.Fatal("zero-rate fresh bucket should deny request")
	}
	if _, ok := limiter.buckets["expired"]; ok {
		t.Fatal("denied request did not expire idle bucket")
	}
	if _, ok := limiter.buckets["fresh"]; !ok {
		t.Fatal("cleanup removed a bucket that is still active")
	}
}
