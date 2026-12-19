package service

import (
	"testing"

	"civ-server/internal/geo"
)

func TestComputeFrontierExpansionDirectionAndBBox(t *testing.T) {
	center := "8a196bb062cffff"
	origin, err := geo.CellCenter(center)
	if err != nil {
		t.Fatalf("cell center: %v", err)
	}
	disk, err := geo.GridDisk(center, FrontierRimDiskK)
	if err != nil {
		t.Fatalf("grid disk: %v", err)
	}

	// Keep western/interior cells loaded; drop all neighbors strictly east of origin.
	existing := make(map[string]struct{})
	for _, cell := range disk {
		pt, err := geo.CellCenter(cell)
		if err != nil {
			t.Fatalf("neighbor center: %v", err)
		}
		if pt.Lon <= origin.Lon {
			existing[cell] = struct{}{}
		}
	}

	plan, ok := ComputeFrontierExpansion(center, existing)
	if !ok {
		t.Fatal("expected frontier expansion plan when eastern neighbors are missing")
	}
	if plan.Direction != "East" {
		t.Fatalf("expected direction East, got %q", plan.Direction)
	}
	if plan.BBox.MaxLon <= origin.Lon+ExpansionHalfSpanLon {
		t.Fatalf("expected sector bbox shifted eastward past origin: %+v (origin=%+v)", plan.BBox, origin)
	}
	widthLat := plan.BBox.MaxLat - plan.BBox.MinLat
	widthLon := plan.BBox.MaxLon - plan.BBox.MinLon
	if widthLat < 0.017 || widthLat > 0.019 || widthLon < 0.028 || widthLon > 0.030 {
		t.Fatalf("unexpected bbox dimensions lat=%.4f lon=%.4f", widthLat, widthLon)
	}
}

func TestComputeFrontierExpansionInteriorSkipped(t *testing.T) {
	center := "8a196bb062cffff"
	disk, err := geo.GridDisk(center, FrontierRimDiskK)
	if err != nil {
		t.Fatalf("grid disk: %v", err)
	}
	existing := make(map[string]struct{}, len(disk))
	for _, cell := range disk {
		existing[cell] = struct{}{}
	}
	if _, ok := ComputeFrontierExpansion(center, existing); ok {
		t.Fatal("expected no expansion plan when entire k=3 disk exists")
	}
}

func TestBBoxesOverlap(t *testing.T) {
	a := ExpansionBBox{MinLat: 52.00, MinLon: 4.35, MaxLat: 52.02, MaxLon: 4.38}
	b := ExpansionBBox{MinLat: 52.01, MinLon: 4.37, MaxLat: 52.03, MaxLon: 4.40}
	c := ExpansionBBox{MinLat: 52.05, MinLon: 4.42, MaxLat: 52.07, MaxLon: 4.45}

	if !BBoxesOverlap(a, b) {
		t.Fatal("expected overlapping bounding boxes to return true")
	}
	if BBoxesOverlap(a, c) {
		t.Fatal("expected disjoint bounding boxes to return false")
	}
}
