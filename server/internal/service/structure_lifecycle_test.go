package service

import (
	"testing"

	"civ-server/internal/domain"
	"civ-server/internal/geo"
)

func TestComputeDemolishRefundAndSaleBuyout(t *testing.T) {
	// Regular structure: Watchtower (30W, 15S)
	wtCost := domain.Resources{Wood: 30, Stone: 15}
	demRes, demCoins := ComputeDemolishRefund(wtCost, "watchtower", 50)
	if demRes != (domain.Resources{Wood: 7, Stone: 3}) || demCoins != 0 {
		t.Fatalf("watchtower demolish: got (%+v, %d), want ({W:7 S:3}, 0)", demRes, demCoins)
	}
	saleRes, saleCoins := ComputeSaleBuyout(wtCost, "watchtower", 50)
	if saleRes != (domain.Resources{Wood: 15, Stone: 7}) || saleCoins != 0 {
		t.Fatalf("watchtower sale: got (%+v, %d), want ({W:15 S:7}, 0)", saleRes, saleCoins)
	}

	// Market: 50W, 40S + 50 charter Coins
	mktCost := domain.Resources{Wood: 50, Stone: 40}
	mDemRes, mDemCoins := ComputeDemolishRefund(mktCost, "market", 50)
	if mDemRes != (domain.Resources{Wood: 12, Stone: 10}) || mDemCoins != 12 {
		t.Fatalf("market demolish: got (%+v, %d), want ({W:12 S:10}, 12)", mDemRes, mDemCoins)
	}
	mSaleRes, mSaleCoins := ComputeSaleBuyout(mktCost, "market", 50)
	if mSaleRes != (domain.Resources{Wood: 25, Stone: 20}) || mSaleCoins != 25 {
		t.Fatalf("market sale: got (%+v, %d), want ({W:25 S:20}, 25)", mSaleRes, mSaleCoins)
	}
}

func TestIsWithinHomePlacementRange(t *testing.T) {
	gpsLat, gpsLon := 52.0160, 4.3830
	gpsH3, err := geo.LatLngToCell(gpsLat, gpsLon)
	if err != nil {
		t.Fatalf("latlng to cell: %v", err)
	}
	center, err := geo.CellCenter(gpsH3)
	if err != nil {
		t.Fatalf("cell center: %v", err)
	}
	if !IsWithinHomePlacementRange(gpsH3, gpsLat, gpsLon, gpsH3, center) {
		t.Fatal("expected exact GPS hex to be allowed")
	}

	// Far away hex (> 1 km) must be rejected.
	farH3, err := geo.LatLngToCell(52.0300, 4.4100)
	if err != nil {
		t.Fatalf("far latlng to cell: %v", err)
	}
	farCenter, _ := geo.CellCenter(farH3)
	if IsWithinHomePlacementRange(gpsH3, gpsLat, gpsLon, farH3, farCenter) {
		t.Fatal("expected far hex to be rejected")
	}

	// Ring k=2 hex must be allowed.
	disk2, err := geo.GridDisk(gpsH3, 2)
	if err != nil || len(disk2) == 0 {
		t.Fatalf("grid disk 2 failed: %v", err)
	}
	last := disk2[len(disk2)-1]
	lastCenter, _ := geo.CellCenter(last)
	if !IsWithinHomePlacementRange(gpsH3, gpsLat, gpsLon, last, lastCenter) {
		t.Fatalf("expected k<=2 hex %s to be allowed", last)
	}
}
