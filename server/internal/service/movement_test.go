package service

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"civ-server/internal/config"
	"civ-server/internal/domain"
	"civ-server/internal/geo"
)

func TestValidateMovementGatesFirstFixAndShortTeleports(t *testing.T) {
	cfg := config.Config{MaxSpeedMPS: 35}
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	lat1, lon1 := 52.0185, 4.4325
	lat2, lon2 := 52.0195, 4.4325
	cell1, err := geo.LatLngToCell(lat1, lon1)
	if err != nil {
		t.Fatal(err)
	}
	cell2, err := geo.LatLngToCell(lat2, lon2)
	if err != nil {
		t.Fatal(err)
	}
	req := LocationRequest{Lat: lat2, Lon: lon2, AccuracyM: 10}

	first, err := validateMovement(cfg, nil, nil, nil, "", cell1, req, now)
	if err != nil || first.accepted {
		t.Fatalf("first fix must only establish baseline: %+v, %v", first, err)
	}
	previousAt := now.Add(-time.Second)
	decision, err := validateMovement(cfg, &lat1, &lon1, &previousAt, cell1, cell1, LocationRequest{Lat: lat1, Lon: lon1}, now)
	if err != nil || decision.accepted {
		t.Fatalf("repeated fix must not grant discovery: %+v, %v", decision, err)
	}

	// A roughly 40m urban GPS jitter spike in 3s is absorbed by the 30m grace buffer.
	jitterAt := now.Add(-3 * time.Second)
	jitterReq := LocationRequest{Lat: lat1 + 0.00036, Lon: lon1, AccuracyM: 12}
	decision, err = validateMovement(cfg, &lat1, &lon1, &jitterAt, cell1, cell1, jitterReq, now)
	if err != nil || !decision.accepted {
		t.Fatalf("short GPS jitter spike rejected: decision=%+v err=%v", decision, err)
	}

	// A roughly 111m jump in one second still exceeds 15m/s + 30m grace and is rejected.
	decision, err = validateMovement(cfg, &lat1, &lon1, &previousAt, cell1, cell2, req, now)
	var appErr *AppError
	if !errors.As(err, &appErr) || appErr.Status != http.StatusUnprocessableEntity || appErr.Code != "impossible_movement" {
		t.Fatalf("short fast jump was not rejected: decision=%+v err=%v", decision, err)
	}

	validAt := now.Add(-25 * time.Second)
	decision, err = validateMovement(cfg, &lat1, &lon1, &validAt, cell1, cell2, req, now)
	if err != nil || !decision.accepted {
		t.Fatalf("realistic movement rejected: %+v, %v", decision, err)
	}
}

func TestValidateMovementChecksSmallReportsBeforeNoiseFilter(t *testing.T) {
	lat, lon := 52.0, 4.0
	cell, err := geo.LatLngToCell(lat, lon)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	previousAt := now.Add(-100 * time.Millisecond)
	// About 5.6m in 100ms: below the discovery noise threshold, but 56m/s.
	req := LocationRequest{Lat: lat + 0.00005, Lon: lon, AccuracyM: 10}
	_, err = validateMovement(config.Config{MaxSpeedMPS: 35}, &lat, &lon, &previousAt, cell, cell, req, now)
	var appErr *AppError
	if !errors.As(err, &appErr) || appErr.Code != "impossible_movement" {
		t.Fatalf("small fast report bypassed speed validation: %v", err)
	}

	// The same small displacement over a realistic interval is safe, but still
	// does not grant discovery merely because it is a GPS report.
	previousAt = now.Add(-time.Second)
	decision, err := validateMovement(config.Config{MaxSpeedMPS: 35}, &lat, &lon, &previousAt, cell, cell, req, now)
	if err != nil || decision.accepted {
		t.Fatalf("small realistic report should be noise, not a reward: %+v, %v", decision, err)
	}
}

func TestValidateMovementRejectsNonPositiveElapsedTime(t *testing.T) {
	lat, lon := 52.0, 4.0
	cell, err := geo.LatLngToCell(lat, lon)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	_, err = validateMovement(config.Config{MaxSpeedMPS: 35}, &lat, &lon, &now, cell, cell, LocationRequest{Lat: lat, Lon: lon}, now)
	var appErr *AppError
	if !errors.As(err, &appErr) || appErr.Code != "impossible_movement" {
		t.Fatalf("non-positive elapsed time accepted: %v", err)
	}
}

func TestRedactShroudedHexes(t *testing.T) {
	node, owner, discoverer := "tree_oak", "faction", "player"
	yields := domain.Resources{Wood: 5}
	nextHarvest := time.Now()
	hexes := []domain.HexDTO{
		{H3Index: "hidden", Visibility: "shrouded", BaseYields: &yields, ResourceNode: &node, OwnerFactionID: &owner, FirstDiscoveredBy: &discoverer, NextHarvestAt: &nextHarvest, InTerritory: true, IsFrontier: true, IsCommercial: true, MarketCommercialOK: true, MarketSpacingBlocked: true},
		{H3Index: "visible", Visibility: "active", BaseYields: &yields, ResourceNode: &node, OwnerFactionID: &owner, FirstDiscoveredBy: &discoverer},
	}
	redactShroudedHexes(hexes)
	hidden := hexes[0]
	if hidden.BaseYields != nil || hidden.ResourceNode != nil || hidden.OwnerFactionID != nil || hidden.FirstDiscoveredBy != nil || hidden.NextHarvestAt != nil || hidden.InTerritory || hidden.IsFrontier || hidden.IsCommercial || hidden.MarketCommercialOK || hidden.MarketSpacingBlocked {
		t.Fatalf("shrouded data leaked: %+v", hidden)
	}
	raw, err := json.Marshal(hidden)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"tree_oak", "faction", "player", "base_yields", "next_harvest_at"} {
		if strings.Contains(string(raw), forbidden) {
			t.Fatalf("serialized shrouded hex contains %q: %s", forbidden, raw)
		}
	}
	if hexes[1].ResourceNode == nil || hexes[1].BaseYields == nil {
		t.Fatal("active hex was incorrectly redacted")
	}
}

func TestValidateMovementCellCrossingBelowNoiseThresholdDoesNotGrant(t *testing.T) {
	lat, lon := 52.0185, 4.4325
	cell, err := geo.LatLngToCell(lat, lon)
	if err != nil {
		t.Fatal(err)
	}
	neighbors, err := geo.GridDisk(cell, 1)
	if err != nil || len(neighbors) < 2 {
		t.Fatalf("neighbors: %v %v", neighbors, err)
	}
	neighbor := neighbors[1]
	if neighbor == cell {
		neighbor = neighbors[0]
	}
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	previousAt := now.Add(-time.Second)
	// Roughly 10m: realistic speed and an H3 crossing, but still GPS noise.
	req := LocationRequest{Lat: lat + 0.00009, Lon: lon, AccuracyM: 10}
	decision, err := validateMovement(config.Config{MaxSpeedMPS: 35}, &lat, &lon, &previousAt, cell, neighbor, req, now)
	if err != nil {
		t.Fatal(err)
	}
	if decision.accepted {
		t.Fatalf("sub-15m cell crossing granted movement: %+v", decision)
	}
}

func TestValidateMovementStaleBaselineRebaselinesWithoutReward(t *testing.T) {
	lat, lon := 52.0, 4.0
	cell, err := geo.LatLngToCell(lat, lon)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	previousAt := now.Add(-3 * time.Minute)
	req := LocationRequest{Lat: lat + 0.0009, Lon: lon, AccuracyM: 10}
	decision, err := validateMovement(config.Config{MaxSpeedMPS: 35}, &lat, &lon, &previousAt, cell, cell, req, now)
	if err != nil {
		t.Fatal(err)
	}
	if decision.accepted || !decision.rebaseline || decision.distanceM != 0 {
		t.Fatalf("stale jump was not a reward-free rebaseline: %+v", decision)
	}

	// The cadence boundary still permits ordinary movement validation.
	previousAt = now.Add(-maxLocationReportGap)
	decision, err = validateMovement(config.Config{MaxSpeedMPS: 35}, &lat, &lon, &previousAt, cell, cell, req, now)
	if err != nil || !decision.accepted || decision.rebaseline {
		t.Fatalf("boundary should use normal movement validation: %+v, %v", decision, err)
	}
}

func TestValidateMovementRejectsLongGapAndBuffedSpeedTeleports(t *testing.T) {
	lat, lon := 52.0, 4.0
	cell, err := geo.LatLngToCell(lat, lon)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	req := LocationRequest{Lat: lat + 0.0045, Lon: lon, AccuracyM: 10} // about 500m

	// This exact attack passed the old 35m/s, two-minute average-speed check.
	previousAt := now.Add(-119 * time.Second)
	decision, err := validateMovement(config.Config{MaxSpeedMPS: 1000}, &lat, &lon, &previousAt, cell, cell, req, now)
	if err != nil || decision.accepted || !decision.rebaseline {
		t.Fatalf("500m/119s jump was not fail-closed: %+v, %v", decision, err)
	}

	// Even a configured/buffed high speed cannot exceed the cadence bound.
	previousAt = now.Add(-30 * time.Second)
	decision, err = validateMovement(config.Config{MaxSpeedMPS: 1000}, &lat, &lon, &previousAt, cell, cell, req, now)
	var appErr *AppError
	if !errors.As(err, &appErr) || appErr.Code != "impossible_movement" || decision.accepted {
		t.Fatalf("buffed-speed jump was not fail-closed: %+v, %v", decision, err)
	}

	// A credible strongest-buff cycling report remains playable.
	req.Lat = lat + 0.0022 // about 244m in 30 seconds
	previousAt = now.Add(-30 * time.Second)
	decision, err = validateMovement(config.Config{MaxSpeedMPS: 35}, &lat, &lon, &previousAt, cell, cell, req, now)
	if err != nil || !decision.accepted {
		t.Fatalf("credible cycling report rejected: %+v, %v", decision, err)
	}
}
