package service

import (
	"testing"

	"civ-server/internal/geo"
)

func TestSelectTrailWaypointsCreatesDistinctLoop(t *testing.T) {
	start, err := geo.LatLngToCell(52.016, 4.383)
	if err != nil {
		t.Fatalf("LatLngToCell: %v", err)
	}
	disk, err := geo.GridDisk(start, 7)
	if err != nil {
		t.Fatalf("GridDisk: %v", err)
	}
	var cands []trailCandidate
	for i, cell := range disk {
		if cell == start {
			continue
		}
		ctr, err := geo.CellCenter(cell)
		if err != nil {
			continue
		}
		terrain := "urban"
		if i%5 == 0 {
			terrain = "park"
		}
		cands = append(cands, trailCandidate{
			H3Index:     cell,
			TerrainType: terrain,
			Lat:         ctr.Lat,
			Lon:         ctr.Lon,
		})
	}
	wps := SelectTrailWaypoints(start, cands)
	if len(wps) != 3 {
		t.Fatalf("expected 3 waypoints, got %d", len(wps))
	}
	seen := map[string]bool{}
	for _, wp := range wps {
		if seen[wp.H3Index] {
			t.Fatalf("duplicate waypoint %s", wp.H3Index)
		}
		seen[wp.H3Index] = true
	}
}

func TestSelectTrailLoopReturnsConnectedCurvedRoute(t *testing.T) {
	start, err := geo.LatLngToCell(52.016, 4.383)
	if err != nil {
		t.Fatalf("LatLngToCell: %v", err)
	}
	disk, err := geo.GridDisk(start, 9)
	if err != nil {
		t.Fatalf("GridDisk: %v", err)
	}
	var cands []trailCandidate
	for i, cell := range disk {
		ctr, err := geo.CellCenter(cell)
		if err != nil {
			continue
		}
		terrain := "urban"
		if i%5 == 0 {
			terrain = "park"
		}
		cands = append(cands, trailCandidate{
			H3Index:     cell,
			TerrainType: terrain,
			Lat:         ctr.Lat,
			Lon:         ctr.Lon,
		})
	}
	wps, route := SelectTrailLoop(start, cands)
	if len(wps) != 3 {
		t.Fatalf("expected 3 waypoints, got %d", len(wps))
	}
	if len(route) < 4 {
		t.Fatalf("expected connected route_points with >= 4 vertices, got %d", len(route))
	}
	startCtr, _ := geo.CellCenter(start)
	b3Dist := geo.HaversineMeters(startCtr.Lat, startCtr.Lon, wps[2].Lat, wps[2].Lon)
	if b3Dist > 750 {
		t.Fatalf("expected Beacon 3 loop closer to start, got %.0fm", b3Dist)
	}
}

func TestSelectTrailLoopExcludesDisconnectedIsland(t *testing.T) {
	start, err := geo.LatLngToCell(52.016, 4.383)
	if err != nil {
		t.Fatalf("LatLngToCell: %v", err)
	}
	disk, err := geo.GridDisk(start, 2)
	if err != nil {
		t.Fatalf("GridDisk: %v", err)
	}
	far, err := geo.LatLngToCell(52.024, 4.395)
	if err != nil {
		t.Fatalf("LatLngToCell far: %v", err)
	}
	farDisk, _ := geo.GridDisk(far, 1)
	farSet := map[string]bool{}
	for _, c := range farDisk {
		farSet[c] = true
	}

	var cands []trailCandidate
	for _, cell := range append(disk, farDisk...) {
		ctr, err := geo.CellCenter(cell)
		if err != nil {
			continue
		}
		cands = append(cands, trailCandidate{
			H3Index:     cell,
			TerrainType: "park",
			Lat:         ctr.Lat,
			Lon:         ctr.Lon,
		})
	}
	wps, route := SelectTrailLoop(start, cands)
	if len(wps) != 3 {
		t.Fatalf("expected 3 connected waypoints, got %d", len(wps))
	}
	if len(route) < 4 {
		t.Fatalf("expected connected route points, got %d", len(route))
	}
	for _, wp := range wps {
		if farSet[wp.H3Index] {
			t.Fatalf("waypoint %s came from disconnected island", wp.H3Index)
		}
	}
}

func TestPhase3ChronicleSummaries(t *testing.T) {
	if s := FormatChronicleEntry("TrailCompleted", map[string]any{"username": "bob"}); s != "bob completed a 3-Beacon Expedition Trail!" {
		t.Fatalf("unexpected trail summary: %q", s)
	}
	if s := FormatChronicleEntry("PolderStormStarted", map[string]any{"title": "Polder Storm at Farm"}); s != "Polder Storm at Farm — first rescuer earns hero rewards!" {
		t.Fatalf("unexpected storm start summary: %q", s)
	}
	if s := FormatChronicleEntry("PolderStormResolved", map[string]any{"username": "alice", "title": "Polder Storm at Farm"}); s != "alice cleared Polder Storm at Farm!" {
		t.Fatalf("unexpected storm resolved summary: %q", s)
	}
}
