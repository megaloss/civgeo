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
