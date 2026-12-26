package service

import (
	"testing"

	"civ-server/internal/config"
	"civ-server/internal/domain"
	"civ-server/internal/geo"
)

func pickHexAlongRay(t *testing.T, origin string, exactDist int) string {
	t.Helper()
	disk, err := geo.GridDisk(origin, exactDist)
	if err != nil {
		t.Fatalf("grid disk(%s, %d): %v", origin, exactDist, err)
	}
	for _, cell := range disk {
		d, err := geo.GridDistance(origin, cell)
		if err == nil && d == exactDist {
			return cell
		}
	}
	t.Fatalf("no hex found at exact distance %d from %s", exactDist, origin)
	return ""
}

func pickOuterHexAlong(t *testing.T, prev, via string, distFromVia, minDistFromPrev int) string {
	t.Helper()
	disk, err := geo.GridDisk(via, distFromVia)
	if err != nil {
		t.Fatalf("grid disk(%s, %d): %v", via, distFromVia, err)
	}
	for _, cell := range disk {
		dv, err1 := geo.GridDistance(via, cell)
		dp, err2 := geo.GridDistance(prev, cell)
		if err1 == nil && err2 == nil && dv == distFromVia && dp >= minDistFromPrev {
			return cell
		}
	}
	t.Fatalf("no hex found at dist %d from %s and >= %d from %s", distFromVia, via, minDistFromPrev, prev)
	return ""
}

func TestTerritoryBlueprintsAndConfigDefaults(t *testing.T) {
	hut, ok := domain.StructureBlueprints["hut"]
	if !ok {
		t.Fatal("expected hut blueprint")
	}
	if hut.VisionRadius != 5 || hut.BuildRadius != 8 || hut.Cost != (domain.Resources{Wood: 15, Stone: 5}) {
		t.Fatalf("unexpected hut blueprint: %+v", hut)
	}
	monument := domain.StructureBlueprints["monument"]
	if monument.BuildRadius != 25 || monument.Cost.Science != 0 {
		t.Fatalf("unexpected monument blueprint: %+v", monument)
	}

	var emptyCfg config.Config
	if emptyCfg.BuildRadiusFor("hut") != 8 ||
		emptyCfg.BuildRadiusFor("watchtower") != 8 ||
		emptyCfg.BuildRadiusFor("outpost") != 12 ||
		emptyCfg.BuildRadiusFor("monument") != 25 {
		t.Fatalf("unexpected default BuildRadiusFor values")
	}
	if domain.StructureBlueprints["watchtower"].BuildRadius != 8 ||
		domain.StructureBlueprints["outpost"].BuildRadius != 12 {
		t.Fatalf("unexpected watchtower/outpost blueprint build radii")
	}
}

func TestEvaluatePlayerTerritoryNoHome(t *testing.T) {
	origin := "8a196bb062cffff"
	res := EvaluatePlayerTerritory("p-1", nil, []domain.StructureDTO{
		{
			ID:          "w-1",
			H3Index:     origin,
			BuilderID:   "p-1",
			Kind:        "watchtower",
			Status:      "active",
			BuildRadius: 8,
		},
	}, map[string]bool{})

	if res.HasHome {
		t.Fatal("expected HasHome=false when player has no Home Hut")
	}
	if res.ContainsHex(origin) {
		t.Fatal("expected ContainsHex=false when player has no Home Hut")
	}
	if res.ConnectedIDs["w-1"] {
		t.Fatal("expected watchtower not to be connected without Home Hut")
	}
}

func TestEvaluatePlayerTerritoryChainAndOrphanRegression(t *testing.T) {
	origin := "8a196bb062cffff"
	wtHex := pickHexAlongRay(t, origin, 7)
	outpostHex := pickOuterHexAlong(t, origin, wtHex, 7, 12)
	targetHex := pickOuterHexAlong(t, origin, outpostHex, 10, 18)
	farOutsideHex := pickOuterHexAlong(t, origin, targetHex, 12, 28)
	otherPlayerHex := pickHexAlongRay(t, origin, 6)

	homeID := "home-1"
	contributed := map[string]bool{
		"wt-1":  true,
		"out-1": true,
	}

	structs := []domain.StructureDTO{
		{
			ID:          homeID,
			H3Index:     origin,
			BuilderID:   "p-1",
			Kind:        "hut",
			Status:      "active",
			BuildRadius: 8,
		},
		{
			ID:          "wt-1",
			H3Index:     wtHex,
			BuilderID:   "p-1",
			Kind:        "watchtower",
			Status:      "active",
			BuildRadius: 8,
		},
		{
			ID:          "out-1",
			H3Index:     outpostHex,
			BuilderID:   "teammate",
			Kind:        "outpost",
			Status:      "active",
			BuildRadius: 12,
		},
		{
			ID:          "ally-only",
			H3Index:     otherPlayerHex,
			BuilderID:   "teammate",
			Kind:        "watchtower",
			Status:      "active",
			BuildRadius: 8,
		},
		{
			ID:          "other-home",
			H3Index:     pickHexAlongRay(t, origin, 4),
			BuilderID:   "teammate",
			Kind:        "hut",
			Status:      "active",
			BuildRadius: 8,
		},
	}

	res := EvaluatePlayerTerritory("p-1", &homeID, structs, contributed)
	if !res.HasHome {
		t.Fatal("expected HasHome=true")
	}
	if !res.ConnectedIDs[homeID] || !res.ConnectedIDs["wt-1"] || !res.ConnectedIDs["out-1"] {
		t.Fatalf("expected home, watchtower, and contributed outpost to be connected: %+v", res.ConnectedIDs)
	}
	if res.ConnectedIDs["ally-only"] || res.ConnectedIDs["other-home"] {
		t.Fatalf("did not expect uncontributed teammate structure or teammate hut to join territory: %+v", res.ConnectedIDs)
	}
	if !res.ContainsHex(targetHex) {
		t.Fatalf("expected %s to fall inside connected outpost chain", targetHex)
	}
	if res.ContainsHex(farOutsideHex) {
		t.Fatalf("expected %s to fall outside connected chain", farOutsideHex)
	}

	// Simulate watchtower regressing to under_construction -> outpost becomes orphaned!
	structs[1].Status = "under_construction"
	regressed := EvaluatePlayerTerritory("p-1", &homeID, structs, contributed)
	if regressed.ConnectedIDs["out-1"] {
		t.Fatal("expected outpost to become orphaned when bridge watchtower is under_construction")
	}
	if regressed.ContainsHex(targetHex) {
		t.Fatalf("expected %s to leave territory after outpost orphaned", targetHex)
	}
	if !regressed.ContainsHex(wtHex) {
		t.Fatalf("expected hex within Home build radius 8 to remain inside territory")
	}

	foundOrphanZone := false
	for _, z := range regressed.Zones {
		if z.StructureID == "out-1" {
			foundOrphanZone = true
			if z.Connected {
				t.Fatal("expected out-1 zone to report Connected=false when orphaned")
			}
		}
	}
	if !foundOrphanZone {
		t.Fatal("expected orphaned outpost to appear in Zones so UI can draw dashed ring")
	}
}

func TestEvaluatePlayerTerritoryWatchtowerStormBreaksChain(t *testing.T) {
	origin := "8a196bb062cffff"
	wtHex := pickHexAlongRay(t, origin, 7)
	outpostHex := pickOuterHexAlong(t, origin, wtHex, 7, 12)
	farmHex := pickHexAlongRay(t, origin, 5)
	targetHex := pickOuterHexAlong(t, origin, outpostHex, 10, 18)

	homeID := "home-1"
	stormID := "storm-1"
	farmCalamityID := "cal-farm-1"
	contributed := map[string]bool{
		"wt-1":   true,
		"out-1":  true,
		"farm-1": true,
	}

	structs := []domain.StructureDTO{
		{ID: homeID, H3Index: origin, BuilderID: "p-1", Kind: "hut", Status: "active", BuildRadius: 8},
		{ID: "wt-1", H3Index: wtHex, BuilderID: "p-1", Kind: "watchtower", Status: "active", BuildRadius: 8},
		{ID: "out-1", H3Index: outpostHex, BuilderID: "p-1", Kind: "outpost", Status: "active", BuildRadius: 12},
		{ID: "farm-1", H3Index: farmHex, BuilderID: "p-1", Kind: "farm", Status: "active", BuildRadius: 4, ActiveCalamityID: &farmCalamityID},
	}

	normal := EvaluatePlayerTerritory("p-1", &homeID, structs, contributed)
	if !normal.ConnectedIDs["wt-1"] || !normal.ConnectedIDs["out-1"] || !normal.ConnectedIDs["farm-1"] {
		t.Fatalf("expected all structures connected normally: %+v", normal.ConnectedIDs)
	}
	if !normal.ContainsHex(targetHex) {
		t.Fatalf("expected %s inside territory before storm", targetHex)
	}

	// Put Watchtower under storm: breaks downstream chain, while Farm calamity does NOT disconnect Farm.
	structs[1].ActiveCalamityID = &stormID
	stormed := EvaluatePlayerTerritory("p-1", &homeID, structs, contributed)
	if stormed.ConnectedIDs["wt-1"] {
		t.Fatal("expected stormed watchtower to be excluded from ConnectedIDs")
	}
	if stormed.ConnectedIDs["out-1"] {
		t.Fatal("expected downstream outpost to become orphaned while bridge watchtower is under storm")
	}
	if !stormed.ConnectedIDs["farm-1"] {
		t.Fatal("expected farm with non-watchtower calamity to stay connected")
	}
	if stormed.ContainsHex(targetHex) {
		t.Fatalf("expected %s outside territory during watchtower storm", targetHex)
	}
}
