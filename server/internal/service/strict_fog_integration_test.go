package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"civ-server/internal/config"
	"civ-server/internal/domain"
	"civ-server/internal/eventbus"
	"civ-server/internal/geo"
)

func TestStrictFogPostgresBootstrapAndLocationWireContract(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	playerID := createEraIntegrationPlayer(t, ctx, pool, "strict-fog", 0)
	const regionID = "strict-fog-secret-region"
	const zero = `{"food":0,"wood":0,"stone":0,"science":0}`
	activeCell := insertEraLocationHex(t, ctx, pool, regionID, 52.0185, 4.4325, zero, "tree_oak")
	shroudedCell := insertEraLocationHex(t, ctx, pool, regionID, 52.0285, 4.4325, zero, "tree_oak")
	if _, err := pool.Exec(ctx, `
		INSERT INTO hex_discoveries (player_id, h3_index, last_visited_at)
		VALUES ($1, $2, now()), ($1, $3, now() - interval '73 hours')
	`, playerID, activeCell, shroudedCell); err != nil {
		t.Fatal(err)
	}
	world := NewWorldService(pool, config.Config{VisionRadius: 0, InteractionRadius: 0, MaxAccuracyM: 100, MaxSpeedMPS: 35}, eventbus.NewInMemoryBus(nil))
	bootstrap, err := world.Bootstrap(ctx, playerID)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(bootstrap)
	if err != nil {
		t.Fatal(err)
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil {
		t.Fatal(err)
	}
	if _, exists := top["regions"]; exists {
		t.Fatalf("bootstrap exposed regions: %s", raw)
	}
	if strings.Contains(string(raw), regionID) {
		t.Fatalf("bootstrap exposed secret region identity: %s", raw)
	}
	var hexes []map[string]json.RawMessage
	if err := json.Unmarshal(top["discovered_hexes"], &hexes); err != nil {
		t.Fatal(err)
	}
	if len(hexes) != 2 {
		t.Fatalf("known hex count = %d, want 2", len(hexes))
	}
	for _, hex := range hexes {
		var id, visibility string
		if err := json.Unmarshal(hex["h3_index"], &id); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(hex["visibility"], &visibility); err != nil {
			t.Fatal(err)
		}
		if id == shroudedCell {
			if visibility != "shrouded" || len(hex) != 3 || hex["boundary"] == nil {
				t.Fatalf("shrouded wire shape = %v, want exactly three fields", hex)
			}
			for _, key := range []string{"terrain_type", "terrain_color", "center", "parent_h3", "region_id", "resource_node", "base_yields", "owner_faction_id", "first_discovered_by", "in_territory", "next_harvest_at"} {
				if _, exists := hex[key]; exists {
					t.Fatalf("shrouded hex exposed %s: %v", key, hex)
				}
			}
		}
		if id == activeCell {
			if visibility != "active" || hex["terrain_color"] == nil || hex["terrain_type"] == nil || hex["center"] == nil {
				t.Fatalf("active control lacks authorized terrain: %v", hex)
			}
			if hex["parent_h3"] != nil || hex["region_id"] != nil {
				t.Fatalf("active hex exposed internal region fields: %v", hex)
			}
		}
	}

	// Accepted movement returns active data only and never internal parent/region IDs.
	previousLat, previousLon := 52.0187, 4.4325
	previousCell := insertEraLocationHex(t, ctx, pool, regionID, previousLat, previousLon, zero, "")
	if _, err := pool.Exec(ctx, `
		UPDATE players SET last_reported_h3 = $2, last_reported_lat = $3,
		       last_reported_lon = $4, last_reported_at = $5
		WHERE id = $1
	`, playerID, previousCell, previousLat, previousLon, time.Now().UTC().Add(-20*time.Second)); err != nil {
		t.Fatal(err)
	}
	location, err := world.UpdateLocation(ctx, playerID, LocationRequest{Lat: 52.0185, Lon: 4.4325, AccuracyM: 10})
	if err != nil {
		t.Fatal(err)
	}
	if !location.MovementAccepted {
		t.Fatalf("control movement rejected: %+v", location)
	}
	raw, err = json.Marshal(location)
	if err != nil {
		t.Fatal(err)
	}
	var locationTop map[string]json.RawMessage
	if err := json.Unmarshal(raw, &locationTop); err != nil {
		t.Fatal(err)
	}
	hexes = nil
	if err := json.Unmarshal(locationTop["hexes"], &hexes); err != nil {
		t.Fatal(err)
	}
	if len(hexes) == 0 {
		t.Fatal("accepted movement returned no active control hex")
	}
	for _, hex := range hexes {
		if hex["visibility"] == nil || string(hex["visibility"]) != `"active"` {
			t.Fatalf("location returned non-active delta: %v", hex)
		}
		if hex["terrain_color"] == nil || hex["parent_h3"] != nil || hex["region_id"] != nil {
			t.Fatalf("location hex contract wrong: %v", hex)
		}
	}
}

func TestTerritoryBoundaryRequiresEveryCoveredCellVisible(t *testing.T) {
	center, err := geo.LatLngToCell(52.0185, 4.4325)
	if err != nil {
		t.Fatal(err)
	}
	disk, err := geo.GridDisk(center, 1)
	if err != nil || len(disk) < 2 {
		t.Fatalf("territory fixture disk: %v, %v", disk, err)
	}
	homeID := "visible-home"
	territory := domain.TerritoryDTO{
		HasHome: true, HomeStructureID: &homeID,
		Zones: []domain.TerritoryZoneDTO{{
			StructureID: homeID, CenterH3: center, BuildRadius: 1,
			Connected: true, Status: "active",
		}},
		BoundaryGeoJSON: json.RawMessage(`{"type":"Polygon"}`),
	}
	structures := []domain.StructureDTO{{ID: homeID, H3Index: center}}
	visible := make(map[string]struct{}, len(disk)-1)
	for _, cell := range disk[1:] {
		visible[cell] = struct{}{}
	}
	filteredStructures, filtered := filterVisibleTerritory(structures, territory, visible)
	if filtered.BoundaryGeoJSON != nil {
		t.Fatal("territory polygon crossed one hidden covered cell")
	}
	if len(filtered.Zones) != 0 {
		t.Fatal("territory zone/orphan ring crossed one hidden covered cell")
	}
	for _, st := range filteredStructures {
		if st.InTerritory {
			t.Fatal("partially visible zone marked structure territory")
		}
	}
	visible[disk[0]] = struct{}{}
	_, filtered = filterVisibleTerritory(structures, territory, visible)
	if len(filtered.BoundaryGeoJSON) == 0 || len(filtered.Zones) != 1 {
		t.Fatal("fully visible territory control lost its boundary or zone")
	}
}

func TestFilterVisibleTerritoryPreservesHomeConnectedWhenBuildDiskExceedsVision(t *testing.T) {
	homeCell, err := geo.LatLngToCell(52.0185, 4.4325)
	if err != nil {
		t.Fatal(err)
	}
	towerDisk, err := geo.GridDisk(homeCell, 2)
	if err != nil || len(towerDisk) < 2 {
		t.Fatalf("tower disk: %v, %v", towerDisk, err)
	}
	towerCell := towerDisk[len(towerDisk)-1]
	homeID := "home-lv4"
	towerID := "watchtower-1"
	orphanID := "watchtower-orphan"

	territory := domain.TerritoryDTO{
		HasHome:         true,
		HomeStructureID: &homeID,
		Zones: []domain.TerritoryZoneDTO{
			{StructureID: homeID, CenterH3: homeCell, BuildRadius: 12, Connected: true, Status: "active"},
			{StructureID: towerID, CenterH3: towerCell, BuildRadius: 8, Connected: true, Status: "active"},
			{StructureID: orphanID, CenterH3: towerCell, BuildRadius: 8, Connected: false, Status: "active"},
		},
		BoundaryGeoJSON: json.RawMessage(`{"type":"Polygon"}`),
	}
	structures := []domain.StructureDTO{
		{ID: homeID, H3Index: homeCell, Connected: true},
		{ID: towerID, H3Index: towerCell, Connected: true},
		{ID: orphanID, H3Index: towerCell, Connected: false},
	}

	// Only the center and tower cells are visible; outer build-radius hexes (k=6..12) are fogged.
	visible := map[string]struct{}{
		homeCell:  {},
		towerCell: {},
	}
	filteredStructures, filtered := filterVisibleTerritory(structures, territory, visible)
	if !filtered.HasHome {
		t.Fatal("expected HasHome = true when Home Hut cell is visible")
	}
	if len(filtered.Zones) != 0 || filtered.BoundaryGeoJSON != nil {
		t.Fatalf("expected fail-closed zones/boundary when build disk exceeds vision, got zones=%d boundary=%s", len(filtered.Zones), string(filtered.BoundaryGeoJSON))
	}
	byID := make(map[string]domain.StructureDTO, len(filteredStructures))
	for _, st := range filteredStructures {
		byID[st.ID] = st
	}
	if !byID[homeID].Connected {
		t.Fatal("Home Hut was falsely marked orphaned when outer build disk was fogged")
	}
	if !byID[towerID].Connected {
		t.Fatal("connected Watchtower was falsely marked orphaned when outer build disk was fogged")
	}
	if byID[orphanID].Connected {
		t.Fatal("genuinely orphaned Watchtower became connected")
	}

	// When Home Hut itself is fogged, connectivity must be hidden on visible structures.
	visibleWithoutHome := map[string]struct{}{
		towerCell: {},
	}
	filteredNoHome, territoryNoHome := filterVisibleTerritory(structures, territory, visibleWithoutHome)
	if territoryNoHome.HasHome {
		t.Fatal("expected HasHome = false when Home Hut is fogged")
	}
	for _, st := range filteredNoHome {
		if st.Connected {
			t.Fatalf("visible structure %s leaked connected=true while Home Hut is fogged", st.ID)
		}
	}
}

func TestBootstrapPostgresClipsTerritoryBoundaryToActiveVision(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	playerID := createEraIntegrationPlayer(t, ctx, pool, "strict-fog-clipped-territory", 0)
	const regionID = "strict-fog-clipped-territory-region"
	const zero = `{"food":0,"wood":0,"stone":0,"science":0}`
	homeLat, homeLon := 52.1485, 4.5625
	homeCell := insertEraLocationHex(t, ctx, pool, regionID, homeLat, homeLon, zero, "")

	// Active neighbor within Home vision (k <= 5).
	nearDisk, err := geo.GridDisk(homeCell, 1)
	if err != nil || len(nearDisk) < 2 {
		t.Fatalf("near disk: %v, %v", nearDisk, err)
	}
	nearCell := nearDisk[1]
	nearCenter, err := geo.CellCenter(nearCell)
	if err != nil {
		t.Fatal(err)
	}
	insertEraLocationHex(t, ctx, pool, regionID, nearCenter.Lat, nearCenter.Lon, zero, "")

	// Fogged hex inside build_radius=12 but outside Home vision=5 (k=7).
	farDisk, err := geo.GridDisk(homeCell, 7)
	if err != nil {
		t.Fatalf("far disk: %v", err)
	}
	var farCell string
	for _, c := range farDisk {
		if d, dErr := geo.GridDistance(homeCell, c); dErr == nil && d == 7 {
			farCell = c
			break
		}
	}
	if farCell == "" {
		t.Fatal("failed to pick a k=7 cell from GridDisk")
	}
	farCenter, err := geo.CellCenter(farCell)
	if err != nil {
		t.Fatal(err)
	}
	insertEraLocationHex(t, ctx, pool, regionID, farCenter.Lat, farCenter.Lon, zero, "tree_oak")

	var homeID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO structures (h3_index, faction_id, builder_id, kind, status, cost, progress, vision_radius, build_radius, level, completed_at)
		SELECT $1, faction_id, $2, 'hut', 'active', '{"food":0,"wood":15,"stone":5,"science":0}', '{"food":0,"wood":15,"stone":5,"science":0}', 5, 12, 4, now()
		FROM players WHERE id = $2
		RETURNING id::text
	`, homeCell, playerID).Scan(&homeID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE players SET home_structure_id = $2 WHERE id = $1`, playerID, homeID); err != nil {
		t.Fatal(err)
	}

	world := NewWorldService(pool, config.Config{VisionRadius: 1, InteractionRadius: 1}, eventbus.NewInMemoryBus(nil))
	resp, err := world.Bootstrap(ctx, playerID)
	if err != nil {
		t.Fatal(err)
	}
	if !resp.Territory.HasHome {
		t.Fatal("expected Territory.HasHome = true")
	}
	if len(resp.Territory.BoundaryGeoJSON) == 0 {
		t.Fatal("expected clipped Territory.BoundaryGeoJSON to be non-empty for active Home vision")
	}

	var foundHome bool
	for _, st := range resp.Structures {
		if st.ID == homeID {
			foundHome = true
			if !st.Connected || !st.InTerritory {
				t.Fatalf("expected Home Hut connected=true and in_territory=true, got %+v", st)
			}
		}
	}
	if !foundHome {
		t.Fatal("Home Hut missing from bootstrap structures")
	}

	for _, h := range resp.DiscoveredHexes {
		if h.H3Index == farCell {
			t.Fatalf("fogged hex %s leaked into bootstrap DiscoveredHexes", farCell)
		}
		if h.Visibility == "active" && !h.InTerritory {
			t.Fatalf("active hex %s inside Home build radius had in_territory=false", h.H3Index)
		}
	}
	raw, err := json.Marshal(resp)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), farCell) {
		t.Fatalf("fogged hex %s leaked into serialized bootstrap JSON", farCell)
	}
}

func TestStrictFogPostgresRejectedReportReturnsNoWorldDeltas(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	playerID := createEraIntegrationPlayer(t, ctx, pool, "strict-fog-rejected", 0)
	const regionID = "strict-fog-rejected-region"
	const zero = `{"food":0,"wood":0,"stone":0,"science":0}`
	currentLat, currentLon := 52.1185, 4.5325
	cell := insertEraLocationHex(t, ctx, pool, regionID, currentLat, currentLon, zero, "tree_oak")
	parent, err := geo.ParentCell(cell)
	if err != nil {
		t.Fatal(err)
	}
	var findingID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO findings (h3_index, kind, claim_mode, title, reward, lat, lon)
		VALUES ($1, 'resource_cache', 'per_player', 'strict-fog-secret-finding', $2::jsonb, $3, $4)
		RETURNING id::text
	`, cell, zero, currentLat, currentLon).Scan(&findingID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM findings WHERE id = $1`, findingID)
	})
	var eventSeq int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO region_events (parent_h3, event_type, payload)
		VALUES ($1, 'FindingClaimed', $2::jsonb) RETURNING seq
	`, parent, `{"h3_index":"`+cell+`","title":"strict-fog-secret-event"}`).Scan(&eventSeq); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM region_events WHERE seq = $1`, eventSeq)
	})
	// Authorize the full Home build disk before checking rejected-response
	// redaction. This makes the empty territory assertion meaningful.
	homeDisk, err := geo.GridDisk(cell, 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, diskCell := range homeDisk {
		if diskCell != cell {
			var exists bool
			if err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM hexes WHERE h3_index = $1)`, diskCell).Scan(&exists); err != nil {
				t.Fatal(err)
			}
			if !exists {
				center, centerErr := geo.CellCenter(diskCell)
				if centerErr != nil {
					t.Fatal(centerErr)
				}
				insertEraLocationHex(t, ctx, pool, regionID, center.Lat, center.Lon, zero, "")
			}
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO hex_discoveries (player_id, h3_index, last_visited_at)
			VALUES ($1, $2, now())
			ON CONFLICT (player_id, h3_index) DO UPDATE SET last_visited_at = now()
		`, playerID, diskCell); err != nil {
			t.Fatal(err)
		}
	}
	var factionID string
	if err := pool.QueryRow(ctx, `SELECT faction_id::text FROM players WHERE id = $1`, playerID).Scan(&factionID); err != nil {
		t.Fatal(err)
	}
	var homeID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO structures (
			h3_index, faction_id, builder_id, kind, status, cost, progress,
			vision_radius, build_radius, completed_at
		) VALUES ($1, $2, $3, 'hut', 'active', $4::jsonb, $4::jsonb, 0, 1, now())
		RETURNING id::text
	`, cell, factionID, playerID, zero).Scan(&homeID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM structures WHERE id = $1`, homeID)
	})
	if _, err := pool.Exec(ctx, `
		INSERT INTO structure_shares (structure_id, player_id, wood, stone)
		VALUES ($1, $2, 1, 1)
	`, homeID, playerID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		UPDATE players SET home_structure_id = $2, last_h3 = $3, last_lat = $4, last_lon = $5,
		       last_reported_h3 = $3, last_reported_lat = $4, last_reported_lon = $5,
		       verified_location_at = now() - interval '31 seconds',
		       last_reported_at = now() - interval '31 seconds',
		       last_location_at = now() - interval '31 seconds',
		       location_revalidation_required = TRUE
		WHERE id = $1
	`, playerID, homeID, cell, currentLat, currentLon); err != nil {
		t.Fatal(err)
	}
	world := NewWorldService(pool, config.Config{
		VisionRadius: 0, InteractionRadius: 1, MaxAccuracyM: 100, MaxSpeedMPS: 35,
	}, eventbus.NewInMemoryBus(nil))
	response, err := world.UpdateLocation(ctx, playerID, LocationRequest{
		Lat: currentLat, Lon: currentLon, AccuracyM: 10, SinceSeq: 0,
	})
	if err != nil {
		t.Fatal(err)
	}
	if response.MovementAccepted {
		t.Fatal("reward-free revalidation unexpectedly accepted movement")
	}
	if len(response.Hexes) != 0 || len(response.Findings) != 0 || len(response.Structures) != 0 ||
		len(response.NearbyPlayers) != 0 || len(response.Events) != 0 || response.Territory.HasHome ||
		response.Territory.HomeStructureID != nil || len(response.Territory.Zones) != 0 ||
		len(response.Territory.BoundaryGeoJSON) != 0 {
		t.Fatalf("rejected report returned world deltas: %+v", response)
	}
	raw, err := json.Marshal(response)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{findingID, "strict-fog-secret-finding", "strict-fog-secret-event"} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("rejected response exposed %q: %s", secret, raw)
		}
	}
	if response.LatestSeq != 0 {
		t.Fatalf("rejected response advanced cursor to %d", response.LatestSeq)
	}
	// Caller-owned profile Home metadata is intentionally distinct from the
	// filtered world Structure/Territory DTOs.
	if response.Player.HomeStructureID == nil || *response.Player.HomeStructureID != homeID {
		t.Fatal("caller-owned Home profile control was unexpectedly redacted")
	}
}
