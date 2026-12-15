package geo

import "testing"

func TestPijnackerDelftH3Operations(t *testing.T) {
	// Pijnacker centrum
	cell, err := LatLngToCell(52.0185, 4.4325)
	if err != nil {
		t.Fatalf("LatLngToCell failed: %v", err)
	}
	if len(cell) == 0 {
		t.Fatal("expected non-empty H3 index")
	}

	parent, err := ParentCell(cell)
	if err != nil {
		t.Fatalf("ParentCell failed: %v", err)
	}
	if parent == cell {
		t.Fatal("expected res 7 parent to differ from res 10 cell")
	}

	disk, err := GridDisk(cell, 1)
	if err != nil {
		t.Fatalf("GridDisk failed: %v", err)
	}
	if len(disk) != 7 {
		t.Fatalf("expected 7 cells in k=1 disk, got %d", len(disk))
	}

	dist, err := GridDistance(disk[0], disk[1])
	if err != nil {
		t.Fatalf("GridDistance failed: %v", err)
	}
	if dist > 1 {
		t.Fatalf("expected distance <= 1 inside k=1 disk, got %d", dist)
	}

	boundary, err := CellBoundary(cell)
	if err != nil {
		t.Fatalf("CellBoundary failed: %v", err)
	}
	if len(boundary) != 6 {
		t.Fatalf("expected 6 boundary vertices for hex, got %d", len(boundary))
	}

	// Pijnacker to Delftse Hout should be roughly 3-4 km
	meters := HaversineMeters(52.0185, 4.4325, 52.0160, 4.3830)
	if meters < 2500 || meters > 5000 {
		t.Fatalf("unexpected Pijnacker-Delftse Hout distance: %.1fm", meters)
	}
}
