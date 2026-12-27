package service

import (
	"context"
	"testing"

	"civ-server/internal/config"
	"civ-server/internal/domain"
	"civ-server/internal/eventbus"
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

func TestSelectGraphTrailLoopNeverCrossesUnbridgedCanal(t *testing.T) {
	// West bank (connected chain of 4 nodes, ids 1..4) and East bank across a canal (ids 10..13).
	nodes := map[int64]pathNode{
		1:  {ID: 1, Lat: 52.010, Lon: 4.430, H3Index: "h1", TerrainType: "urban"},
		2:  {ID: 2, Lat: 52.013, Lon: 4.430, H3Index: "h2", TerrainType: "urban"},
		3:  {ID: 3, Lat: 52.016, Lon: 4.430, H3Index: "h3", TerrainType: "park"},
		4:  {ID: 4, Lat: 52.019, Lon: 4.430, H3Index: "h4", TerrainType: "park"},
		10: {ID: 10, Lat: 52.010, Lon: 4.432, H3Index: "h10", TerrainType: "park"},
		11: {ID: 11, Lat: 52.013, Lon: 4.432, H3Index: "h11", TerrainType: "park"},
		12: {ID: 12, Lat: 52.016, Lon: 4.432, H3Index: "h12", TerrainType: "park"},
		13: {ID: 13, Lat: 52.019, Lon: 4.432, H3Index: "h13", TerrainType: "park"},
	}
	edges := []pathEdge{
		{From: 1, To: 2, LengthM: 330, Coords: []domain.LatLng{{Lat: 52.010, Lon: 4.430}, {Lat: 52.013, Lon: 4.430}}},
		{From: 2, To: 3, LengthM: 330, Coords: []domain.LatLng{{Lat: 52.013, Lon: 4.430}, {Lat: 52.016, Lon: 4.430}}},
		{From: 3, To: 4, LengthM: 330, Coords: []domain.LatLng{{Lat: 52.016, Lon: 4.430}, {Lat: 52.019, Lon: 4.430}}},
		{From: 10, To: 11, LengthM: 330, Coords: []domain.LatLng{{Lat: 52.010, Lon: 4.432}, {Lat: 52.013, Lon: 4.432}}},
		{From: 11, To: 12, LengthM: 330, Coords: []domain.LatLng{{Lat: 52.013, Lon: 4.432}, {Lat: 52.016, Lon: 4.432}}},
		{From: 12, To: 13, LengthM: 330, Coords: []domain.LatLng{{Lat: 52.016, Lon: 4.432}, {Lat: 52.019, Lon: 4.432}}},
	}

	wps, route := SelectGraphTrailLoop(52.010, 4.430, nodes, edges)
	if len(wps) != 3 {
		t.Fatalf("expected 3 west-bank waypoints, got %d", len(wps))
	}
	for _, wp := range wps {
		if wp.Lon > 4.431 {
			t.Fatalf("waypoint crossed unbridged canal: %+v", wp)
		}
	}
	for _, pt := range route {
		if pt.Lon > 4.431 {
			t.Fatalf("route crossed unbridged canal: %+v", pt)
		}
	}

	// Now add a real bridge at the north end (4 <-> 13) and confirm crossings occur ONLY at bridge latitude.
	edges = append(edges, pathEdge{
		From: 4, To: 13, LengthM: 140,
		Coords: []domain.LatLng{{Lat: 52.019, Lon: 4.430}, {Lat: 52.019, Lon: 4.432}},
	})
	wps2, route2 := SelectGraphTrailLoop(52.010, 4.430, nodes, edges)
	if len(wps2) != 3 || len(route2) < 4 {
		t.Fatalf("expected 3 bridged waypoints and route, got wps=%d route=%d", len(wps2), len(route2))
	}
	for i := 1; i < len(route2); i++ {
		if (route2[i-1].Lon < 4.431 && route2[i].Lon > 4.431) || (route2[i-1].Lon > 4.431 && route2[i].Lon < 4.431) {
			if route2[i-1].Lat != 52.019 || route2[i].Lat != 52.019 {
				t.Fatalf("canal crossed outside bridge: %+v -> %+v", route2[i-1], route2[i])
			}
		}
	}
}

func TestSelectGraphTrailLoopFollowsRoadGridEdges(t *testing.T) {
	// 4x4 road grid (~250m spacing) so curved loop selection triggers cleanly.
	nodes := map[int64]pathNode{}
	var edges []pathEdge
	idOf := func(r, c int) int64 { return int64(r*10 + c + 1) }
	for r := 0; r < 4; r++ {
		for c := 0; c < 4; c++ {
			id := idOf(r, c)
			lat := 52.010 + float64(r)*0.0022
			lon := 4.430 + float64(c)*0.0036
			cell, _ := geo.LatLngToCell(lat, lon)
			terrain := "urban"
			if r >= 2 {
				terrain = "park"
			}
			nodes[id] = pathNode{ID: id, Lat: lat, Lon: lon, H3Index: cell, TerrainType: terrain}
		}
	}
	for r := 0; r < 4; r++ {
		for c := 0; c < 4; c++ {
			if c+1 < 4 {
				u, v := nodes[idOf(r, c)], nodes[idOf(r, c+1)]
				mid := domain.LatLng{Lat: u.Lat, Lon: (u.Lon + v.Lon) / 2.0}
				edges = append(edges, pathEdge{From: u.ID, To: v.ID, LengthM: 250, Coords: []domain.LatLng{{Lat: u.Lat, Lon: u.Lon}, mid, {Lat: v.Lat, Lon: v.Lon}}})
			}
			if r+1 < 4 {
				u, v := nodes[idOf(r, c)], nodes[idOf(r+1, c)]
				mid := domain.LatLng{Lat: (u.Lat + v.Lat) / 2.0, Lon: u.Lon}
				edges = append(edges, pathEdge{From: u.ID, To: v.ID, LengthM: 245, Coords: []domain.LatLng{{Lat: u.Lat, Lon: u.Lon}, mid, {Lat: v.Lat, Lon: v.Lon}}})
			}
		}
	}
	wps, route := SelectGraphTrailLoop(52.010, 4.430, nodes, edges)
	if len(wps) != 3 {
		t.Fatalf("expected 3 waypoints on road grid, got %d", len(wps))
	}
	if len(route) < 7 {
		t.Fatalf("expected intermediate edge geometry points in route, got %d", len(route))
	}
}

func TestStartExpeditionTrailPostgresUsesPathGraph(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	playerID := createEraIntegrationPlayer(t, ctx, pool, "trail-graph-pg", 0)
	const lat = 52.1915
	const lon = 4.6025
	startCell := insertEraLocationHex(t, ctx, pool, "trail-graph-region", lat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	if _, err := pool.Exec(ctx, `
		UPDATE players
		SET last_h3 = $2, last_lat = $3, last_lon = $4,
		    verified_location_at = now(), last_location_at = now(),
		    location_revalidation_required = FALSE
		WHERE id = $1
	`, playerID, startCell, lat, lon); err != nil {
		t.Fatal(err)
	}

	// Clean any graph rows from other tests and insert a small connected 4-node road chain.
	const (
		n1 int64 = 990001
		n2 int64 = 990002
		n3 int64 = 990003
		n4 int64 = 990004
	)
	for _, n := range []struct {
		id       int64
		lat, lon float64
	}{
		{n1, lat, lon},
		{n2, lat + 0.0022, lon},
		{n3, lat + 0.0022, lon + 0.0036},
		{n4, lat, lon + 0.0036},
	} {
		cell, _ := geo.LatLngToCell(n.lat, n.lon)
		if _, err := pool.Exec(ctx, `
			INSERT INTO public_path_nodes (osm_node_id, lat, lon, h3_index)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (osm_node_id) DO UPDATE SET lat = EXCLUDED.lat, lon = EXCLUDED.lon, h3_index = EXCLUDED.h3_index
		`, n.id, n.lat, n.lon, cell); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM public_path_nodes WHERE osm_node_id IN ($1, $2, $3, $4)`, n1, n2, n3, n4)
	})
	for _, e := range []struct {
		u, v   int64
		coords string
	}{
		{n1, n2, `[[52.1915,4.6025],[52.1937,4.6025]]`},
		{n2, n3, `[[52.1937,4.6025],[52.1937,4.6061]]`},
		{n3, n4, `[[52.1937,4.6061],[52.1915,4.6061]]`},
		{n1, n4, `[[52.1915,4.6025],[52.1915,4.6061]]`},
	} {
		if _, err := pool.Exec(ctx, `
			INSERT INTO public_path_edges (from_node_id, to_node_id, length_m, coords)
			VALUES ($1, $2, 250, $3::jsonb)
			ON CONFLICT (from_node_id, to_node_id) DO UPDATE SET length_m = EXCLUDED.length_m, coords = EXCLUDED.coords
		`, e.u, e.v, e.coords); err != nil {
			t.Fatal(err)
		}
	}

	world := NewWorldService(pool, config.Config{VisionRadius: 1, InteractionRadius: 1, MaxAccuracyM: 100, MaxSpeedMPS: 35}, eventbus.NewInMemoryBus(nil))
	trail, err := world.StartExpeditionTrail(ctx, playerID)
	if err != nil {
		t.Fatalf("StartExpeditionTrail failed: %v", err)
	}
	if len(trail.Waypoints) != 3 {
		t.Fatalf("expected 3 waypoints, got %d", len(trail.Waypoints))
	}
	if len(trail.RoutePoints) < 4 {
		t.Fatalf("expected >= 4 route_points, got %d", len(trail.RoutePoints))
	}
}

func TestSelectGraphTrailLoopTargets3kmOnLargeGrid(t *testing.T) {
	// 7x7 road grid (~400m spacing -> ~2.4km wide) so primary >= 3km loop triggers.
	nodes := map[int64]pathNode{}
	var edges []pathEdge
	idOf := func(r, c int) int64 { return int64(r*100 + c + 1) }
	for r := 0; r < 7; r++ {
		for c := 0; c < 7; c++ {
			id := idOf(r, c)
			lat := 52.005 + float64(r)*0.0036
			lon := 4.420 + float64(c)*0.0058
			cell, _ := geo.LatLngToCell(lat, lon)
			terrain := "urban"
			if r >= 4 {
				terrain = "park"
			}
			nodes[id] = pathNode{ID: id, Lat: lat, Lon: lon, H3Index: cell, TerrainType: terrain}
		}
	}
	for r := 0; r < 7; r++ {
		for c := 0; c < 7; c++ {
			if c+1 < 7 {
				u, v := nodes[idOf(r, c)], nodes[idOf(r, c+1)]
				d := geo.HaversineMeters(u.Lat, u.Lon, v.Lat, v.Lon)
				edges = append(edges, pathEdge{From: u.ID, To: v.ID, LengthM: d, Coords: []domain.LatLng{{Lat: u.Lat, Lon: u.Lon}, {Lat: v.Lat, Lon: v.Lon}}})
			}
			if r+1 < 7 {
				u, v := nodes[idOf(r, c)], nodes[idOf(r+1, c)]
				d := geo.HaversineMeters(u.Lat, u.Lon, v.Lat, v.Lon)
				edges = append(edges, pathEdge{From: u.ID, To: v.ID, LengthM: d, Coords: []domain.LatLng{{Lat: u.Lat, Lon: u.Lon}, {Lat: v.Lat, Lon: v.Lon}}})
			}
		}
	}
	// Start near the center (3,3) of the 7x7 road grid so 360-degree loop angles are available.
	startNode := nodes[idOf(3, 3)]
	wps, route := SelectGraphTrailLoop(startNode.Lat, startNode.Lon, nodes, edges)
	if len(wps) != 3 {
		t.Fatalf("expected 3 waypoints, got %d", len(wps))
	}
	var totalM float64
	for i := 1; i < len(route); i++ {
		totalM += geo.HaversineMeters(route[i-1].Lat, route[i-1].Lon, route[i].Lat, route[i].Lon)
	}
	if totalM < 3000.0 {
		t.Fatalf("expected >= 3000m loop on large grid, got %.0fm", totalM)
	}
}

func TestSelectGraphTrailLoopWithSeedProducesVariedRoutes(t *testing.T) {
	nodes := map[int64]pathNode{}
	var edges []pathEdge
	idOf := func(r, c int) int64 { return int64(r*100 + c + 1) }
	for r := 0; r < 7; r++ {
		for c := 0; c < 7; c++ {
			id := idOf(r, c)
			lat := 52.005 + float64(r)*0.0036
			lon := 4.420 + float64(c)*0.0058
			cell, _ := geo.LatLngToCell(lat, lon)
			nodes[id] = pathNode{ID: id, Lat: lat, Lon: lon, H3Index: cell, TerrainType: "urban"}
		}
	}
	for r := 0; r < 7; r++ {
		for c := 0; c < 7; c++ {
			if c+1 < 7 {
				u, v := nodes[idOf(r, c)], nodes[idOf(r, c+1)]
				d := geo.HaversineMeters(u.Lat, u.Lon, v.Lat, v.Lon)
				edges = append(edges, pathEdge{From: u.ID, To: v.ID, LengthM: d, Coords: []domain.LatLng{{Lat: u.Lat, Lon: u.Lon}, {Lat: v.Lat, Lon: v.Lon}}})
			}
			if r+1 < 7 {
				u, v := nodes[idOf(r, c)], nodes[idOf(r+1, c)]
				d := geo.HaversineMeters(u.Lat, u.Lon, v.Lat, v.Lon)
				edges = append(edges, pathEdge{From: u.ID, To: v.ID, LengthM: d, Coords: []domain.LatLng{{Lat: u.Lat, Lon: u.Lon}, {Lat: v.Lat, Lon: v.Lon}}})
			}
		}
	}
	startNode := nodes[idOf(3, 3)]
	seen := map[string]bool{}
	for seed := int64(1); seed <= 12; seed++ {
		wps, route := SelectGraphTrailLoopWithSeed(startNode.Lat, startNode.Lon, nodes, edges, seed)
		if len(wps) != 3 {
			t.Fatalf("seed %d: expected 3 waypoints, got %d", seed, len(wps))
		}
		var totalM float64
		for i := 1; i < len(route); i++ {
			totalM += geo.HaversineMeters(route[i-1].Lat, route[i-1].Lon, route[i].Lat, route[i].Lon)
		}
		if totalM < 3000.0 {
			t.Fatalf("seed %d: expected >= 3000m loop, got %.0fm", seed, totalM)
		}
		sig := wps[0].H3Index + "|" + wps[1].H3Index + "|" + wps[2].H3Index
		seen[sig] = true
	}
	if len(seen) < 3 {
		t.Fatalf("expected varied routes across seeds, got only %d distinct loops", len(seen))
	}
}

func TestHomeDemolishAndTooCloseToHomeRulesPostgres(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	playerID := createEraIntegrationPlayer(t, ctx, pool, "home-rules-pg", 500)
	const lat = 52.2015
	const lon = 4.6125
	homeCell := insertEraLocationHex(t, ctx, pool, "home-rules-region", lat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	disk, _ := geo.GridDisk(homeCell, 1)
	adjCell := ""
	for _, c := range disk {
		if c != homeCell {
			adjCell = c
			break
		}
	}
	adjCtr, _ := geo.CellCenter(adjCell)
	insertEraLocationHex(t, ctx, pool, "home-rules-region", adjCtr.Lat, adjCtr.Lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")

	if _, err := pool.Exec(ctx, `
		UPDATE players SET resources = '{"food":200,"wood":200,"stone":200,"science":200}'::jsonb, coins = 200,
		       last_h3 = $2, last_lat = $3, last_lon = $4,
		       verified_location_at = now(), last_location_at = now(), location_revalidation_required = FALSE
		WHERE id = $1
	`, playerID, homeCell, lat, lon); err != nil {
		t.Fatal(err)
	}
	var homeID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO structures (h3_index, faction_id, builder_id, kind, status, cost, progress, vision_radius, build_radius, level, completed_at)
		SELECT $1, faction_id, $2, 'hut', 'active', '{"food":0,"wood":15,"stone":5,"science":0}', '{"food":0,"wood":15,"stone":5,"science":0}', 5, 8, 1, now()
		FROM players WHERE id = $2
		RETURNING id::text
	`, homeCell, playerID).Scan(&homeID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE players SET home_structure_id = $2 WHERE id = $1`, playerID, homeID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO structure_shares (structure_id, player_id, wood, stone) VALUES ($1, $2, 15, 5)`, homeID, playerID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO hex_discoveries (player_id, h3_index, last_visited_at) VALUES ($1, $2, now()), ($1, $3, now())`, playerID, homeCell, adjCell); err != nil {
		t.Fatal(err)
	}

	svc := NewStructureService(pool, config.Config{VisionRadius: 1, InteractionRadius: 1, MaxAccuracyM: 100, MaxSpeedMPS: 35}, eventbus.NewInMemoryBus(nil))
	if _, err := svc.DemolishStructure(ctx, playerID, homeID); err == nil {
		t.Fatal("expected Home Hut demolish to be rejected")
	} else {
		requireSecurityErrorCode(t, err, "cannot_demolish_home")
	}
	if _, err := svc.Create(ctx, playerID, adjCell, "watchtower"); err == nil {
		t.Fatal("expected non-hut structure adjacent to Home Hut to be rejected")
	} else {
		requireSecurityErrorCode(t, err, "too_close_to_home")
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
