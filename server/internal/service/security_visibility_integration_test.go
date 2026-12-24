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

func TestFilterVisibleTerritoryHidesHomeMetadata(t *testing.T) {
	homeID := "hidden-home"
	homeCell := "hidden-home-cell"
	home := domain.StructureDTO{ID: homeID, H3Index: homeCell, Kind: "hut", Status: "active"}
	territory := domain.TerritoryDTO{
		HasHome: true, HomeStructureID: &homeID,
		Zones:           []domain.TerritoryZoneDTO{{StructureID: homeID, CenterH3: homeCell}},
		BoundaryGeoJSON: json.RawMessage(`{"type":"Polygon"}`),
	}
	structures, filtered := filterVisibleTerritory([]domain.StructureDTO{home}, territory, map[string]struct{}{})
	if len(structures) != 0 || filtered.HasHome || filtered.HomeStructureID != nil || len(filtered.Zones) != 0 || filtered.BoundaryGeoJSON != nil {
		t.Fatalf("hidden home metadata leaked: structures=%+v territory=%+v", structures, filtered)
	}
}

func TestVisibleTerritoryMetadataUsesOnlyAuthorizedZones(t *testing.T) {
	center, err := geo.LatLngToCell(52.0185, 4.4325)
	if err != nil {
		t.Fatal(err)
	}
	target, err := geo.LatLngToCell(52.0195, 4.4325)
	if err != nil {
		t.Fatal(err)
	}
	homeID := "home"
	territory := domain.TerritoryDTO{
		HasHome: true, HomeStructureID: &homeID,
		Zones: []domain.TerritoryZoneDTO{{
			StructureID: "hidden-source", CenterH3: center,
			BuildRadius: 8, Connected: true, Status: "active",
		}},
	}
	// No authorized zones: a hidden Home/source cannot mark the active target.
	territory.Zones = nil
	if visibleTerritoryContainsHex(territory, target) {
		t.Fatal("hidden territory source marked active target")
	}
	// Control: the same source is effective only after it becomes authorized.
	territory.Zones = []domain.TerritoryZoneDTO{{
		StructureID: "visible-source", CenterH3: center,
		BuildRadius: 8, Connected: true, Status: "active",
	}}
	if !visibleTerritoryContainsHex(territory, target) {
		t.Fatal("visible territory control did not mark target")
	}
}

func TestFilterVisibleRegionEventsCoversAllCellFields(t *testing.T) {
	const visibleCell = "visible-cell"
	const hiddenCell = "hidden-cell"
	visible := map[string]struct{}{visibleCell: {}}
	for _, field := range regionEventCellFields {
		t.Run(field, func(t *testing.T) {
			events := []domain.RegionEventDTO{
				{Seq: 1, EventType: "FindingClaimed", Payload: map[string]any{field: hiddenCell, "player_id": "other", "secret": "hidden"}},
				{Seq: 2, EventType: "FindingClaimed", Payload: map[string]any{field: visibleCell, "player_id": "other", "title": "visible"}},
			}
			filtered := filterVisibleRegionEvents(events, "viewer", visible)
			if len(filtered) != 1 || filtered[0].Seq != 2 {
				t.Fatalf("field %s filter = %+v", field, filtered)
			}
		})
	}
}

func TestFilterVisibleRegionEventsWhitelistsVisiblePayload(t *testing.T) {
	const cell = "visible-cell"
	events := []domain.RegionEventDTO{
		{
			Seq: 1, EventType: "FrontierExpanded",
			Payload: map[string]any{
				"center_h3": cell, "direction": "north", "new_hex_count": 42,
				"structure_id": "hidden-structure", "job_id": 987,
				"awarded_players": []string{"hidden-player"}, "secret": "do-not-send",
			},
		},
		{
			Seq: 2, EventType: "FindingClaimed",
			Payload: map[string]any{
				"h3_index": cell, "kind": "rare_relic", "title": "public landmark",
				"finding_id": "hidden-finding", "player_id": "hidden-player",
				"username": "hidden-name", "secret": "do-not-send",
			},
		},
		{Seq: 3, EventType: "FutureUnknownEvent", Payload: map[string]any{"h3_index": cell, "secret": "do-not-send"}},
	}
	filtered := filterVisibleRegionEvents(events, "viewer", map[string]struct{}{cell: {}})
	if len(filtered) != 2 {
		t.Fatalf("unexpected visible event count: %+v", filtered)
	}
	raw, err := json.Marshal(filtered)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"hidden-structure", "hidden-player", "hidden-finding", "hidden-name", "987", "awarded_players", "job_id", "structure_id", "finding_id", "player_id", "username", "secret", "do-not-send"} {
		if strings.Contains(string(raw), forbidden) {
			t.Fatalf("visible event payload leaked %q: %s", forbidden, raw)
		}
	}
	if filtered[0].Payload["direction"] != "north" || filtered[1].Payload["title"] != "public landmark" {
		t.Fatalf("safe public fields missing: %+v", filtered)
	}
}

func TestRegionEventCursorDoesNotSkipUnreturnedRows(t *testing.T) {
	events := []domain.RegionEventDTO{{Seq: 8}, {Seq: 13}}
	if got := regionEventCursor(5, events); got != 13 {
		t.Fatalf("cursor = %d, want last returned 13", got)
	}
	if got := regionEventCursor(13, nil); got != 13 {
		t.Fatalf("empty page moved cursor to %d", got)
	}
}

func TestWorldResponsesPostgresHideShroudedStructuresPlayersAndEvents(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	viewerID := createEraIntegrationPlayer(t, ctx, pool, "visibility-viewer", 0)
	hiddenPlayerID := createEraIntegrationPlayer(t, ctx, pool, "visibility-hidden-player", 0)
	visiblePlayerID := createEraIntegrationPlayer(t, ctx, pool, "visibility-visible-player", 0)

	// The previous and current cells are adjacent. The hidden cell is two rings
	// from current: inside the old k=3 structure response, outside k=0 vision.
	const previousLat = 52.31929031
	const previousLon = 4.72265046
	const currentLat = 52.31831595
	const currentLon = 4.72319959
	const hiddenLat = 52.32015866
	const hiddenLon = 4.72387136
	const regionID = "security-visibility-test"
	zero := `{"food":0,"wood":0,"stone":0,"science":0}`
	previousCell := insertEraLocationHex(t, ctx, pool, regionID, previousLat, previousLon, zero, "")
	currentCell := insertEraLocationHex(t, ctx, pool, regionID, currentLat, currentLon, zero, "")
	hiddenCell := insertEraLocationHex(t, ctx, pool, regionID, hiddenLat, hiddenLon, zero, "")
	previousParent, err := geo.ParentCell(previousCell)
	if err != nil {
		t.Fatal(err)
	}
	currentParent, err := geo.ParentCell(currentCell)
	if err != nil {
		t.Fatal(err)
	}
	hiddenParent, err := geo.ParentCell(hiddenCell)
	if err != nil {
		t.Fatal(err)
	}
	if previousParent != currentParent || hiddenParent != currentParent {
		t.Fatal("visibility fixture cells must share a Res7 parent")
	}

	var factionID string
	if err := pool.QueryRow(ctx, `SELECT faction_id::text FROM players WHERE id = $1`, viewerID).Scan(&factionID); err != nil {
		t.Fatal(err)
	}
	// Only the current cell is in the viewer's personal active memory.
	if _, err := pool.Exec(ctx, `
		INSERT INTO hex_discoveries (player_id, h3_index, last_visited_at)
		VALUES ($1, $2, now())
	`, viewerID, currentCell); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	for id, fixture := range map[string]struct {
		cell string
		lat  float64
		lon  float64
	}{
		hiddenPlayerID:  {cell: hiddenCell, lat: hiddenLat, lon: hiddenLon},
		visiblePlayerID: {cell: currentCell, lat: currentLat, lon: currentLon},
	} {
		if _, err := pool.Exec(ctx, `
			UPDATE players SET last_reported_h3 = $2, last_reported_lat = $3,
			       last_reported_lon = $4, last_reported_at = $5,
			       last_h3 = $2, last_lat = $3, last_lon = $4,
			       verified_location_at = $5, last_location_at = $5,
			       location_revalidation_required = FALSE
			WHERE id = $1
		`, id, fixture.cell, fixture.lat, fixture.lon, now); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `
		UPDATE players SET last_reported_h3 = $2, last_reported_lat = $3,
	       last_reported_lon = $4, last_reported_at = $5,
	       last_h3 = $2, last_lat = $3, last_lon = $4,
	       verified_location_at = $5, last_location_at = $5,
	       location_revalidation_required = FALSE
		WHERE id = $1
	`, viewerID, previousCell, previousLat, previousLon, now.Add(-20*time.Second)); err != nil {
		t.Fatal(err)
	}

	insertStructure := func(builderID, cell, kind string, storedFood float64, tax int) string {
		t.Helper()
		var id string
		if err := pool.QueryRow(ctx, `
			INSERT INTO structures (
				h3_index, faction_id, builder_id, kind, status, cost, progress,
				vision_radius, build_radius, stored_food, tax_coins_pending,
				is_for_sale, sale_price_coins, completed_at
			) VALUES (
				$1, $2, $3, $4, 'active', $5::jsonb, $5::jsonb,
				0, 4, $6, $7, TRUE, 999, now()
			)
			RETURNING id::text
		`, cell, factionID, builderID, kind, zero, storedFood, tax).Scan(&id); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if _, err := pool.Exec(context.Background(), `DELETE FROM structures WHERE id = $1`, id); err != nil {
				t.Errorf("clean up visibility structure %s: %v", id, err)
			}
		})
		if _, err := pool.Exec(ctx, `
			INSERT INTO structure_shares (structure_id, player_id, wood, stone)
			VALUES ($1, $2, 1, 1), ($1, $3, 1, 1)
			ON CONFLICT (structure_id, player_id) DO NOTHING
		`, id, builderID, viewerID); err != nil {
			t.Fatal(err)
		}
		return id
	}
	hiddenStructureID := insertStructure(hiddenPlayerID, hiddenCell, "market", 777, 888)
	visibleStructureID := insertStructure(visiblePlayerID, currentCell, "farm", 12, 0)
	// Keep a visible zone control without authorizing the hidden Market cell
	// through a build disk. Partially visible radius zones have a separate
	// fail-closed regression in strict_fog_integration_test.go.
	if _, err := pool.Exec(ctx, `UPDATE structures SET build_radius = 0 WHERE id = $1`, visibleStructureID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE hexes SET is_commercial = TRUE WHERE h3_index = $1`, hiddenCell); err != nil {
		t.Fatal(err)
	}

	insertEvent := func(parent, eventType, payload string) int64 {
		t.Helper()
		var seq int64
		if err := pool.QueryRow(ctx, `
			INSERT INTO region_events (parent_h3, event_type, payload)
			VALUES ($1, $2, $3::jsonb) RETURNING seq
		`, parent, eventType, payload).Scan(&seq); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if _, err := pool.Exec(context.Background(), `DELETE FROM region_events WHERE seq = $1`, seq); err != nil {
				t.Errorf("clean up visibility event %d: %v", seq, err)
			}
		})
		return seq
	}
	hiddenEventSeq := insertEvent(hiddenParent, "FindingClaimed", `{
		"h3_index":"`+hiddenCell+`", "player_id":"`+hiddenPlayerID+`",
		"username":"visibility-hidden-player", "title":"secret-event-payload"
	}`)
	visibleEventSeq := insertEvent(currentParent, "FindingClaimed", `{
		"h3_index":"`+currentCell+`", "player_id":"`+visiblePlayerID+`",
		"username":"visibility-visible-player", "title":"visible-event-control"
	}`)
	insertEvent(currentParent, "MilestoneReached", `{
		"player_id":"`+hiddenPlayerID+`", "username":"visibility-hidden-player",
		"secret":"secret-no-h3-payload"
	}`)

	world := NewWorldService(pool, config.Config{
		VisionRadius: 0, InteractionRadius: 1, MaxAccuracyM: 100, MaxSpeedMPS: 35,
	}, eventbus.NewInMemoryBus(nil))
	bootstrap, err := world.Bootstrap(ctx, viewerID)
	if err != nil {
		t.Fatal(err)
	}
	assertVisibleStructure := func(structuresJSON string, wantVisible bool) {
		t.Helper()
		if wantVisible && !strings.Contains(structuresJSON, visibleStructureID) {
			t.Fatalf("visible structure missing: %s", structuresJSON)
		}
		if strings.Contains(structuresJSON, hiddenStructureID) || strings.Contains(structuresJSON, "visibility-hidden-player") {
			t.Fatalf("hidden structure/contributor leaked: %s", structuresJSON)
		}
	}
	bootStructures, err := json.Marshal(bootstrap.Structures)
	if err != nil {
		t.Fatal(err)
	}
	assertVisibleStructure(string(bootStructures), true)
	bootTerritory, err := json.Marshal(bootstrap.Territory)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(bootTerritory), hiddenStructureID) || strings.Contains(string(bootTerritory), hiddenCell) {
		t.Fatalf("hidden territory leaked: %s", bootTerritory)
	}
	if !strings.Contains(string(bootTerritory), visibleStructureID) {
		t.Fatalf("visible territory zone missing: %s", bootTerritory)
	}
	assertHiddenMetadata := func(hexesJSON string) {
		t.Helper()
		var hexes []domain.HexDTO
		if err := json.Unmarshal([]byte(hexesJSON), &hexes); err != nil {
			t.Fatal(err)
		}
		for _, hex := range hexes {
			if hex.H3Index != currentCell {
				continue
			}
			if hex.Visibility != "active" {
				t.Fatalf("metadata control cell is not active: %+v", hex)
			}
			if hex.MarketCommercialOK || hex.MarketSpacingBlocked {
				t.Fatalf("hidden Market/commercial source changed active metadata: %+v", hex)
			}
			return
		}
		t.Fatalf("active metadata control cell missing: %s", hexesJSON)
	}
	bootHexes, err := json.Marshal(bootstrap.DiscoveredHexes)
	if err != nil {
		t.Fatal(err)
	}
	assertHiddenMetadata(string(bootHexes))

	// Control: when the source itself is authorized, the same annotation helper
	// reports its influence. This proves the hidden fixture is within range.
	controlHexes := []domain.HexDTO{{H3Index: currentCell, Visibility: "active"}}
	if err := annotateHexMarketEligibility(ctx, pool, controlHexes, map[string]struct{}{hiddenCell: {}}); err != nil {
		t.Fatal(err)
	}
	if !controlHexes[0].MarketCommercialOK || !controlHexes[0].MarketSpacingBlocked {
		t.Fatalf("visible-source market control missing: %+v", controlHexes[0])
	}

	location, err := world.UpdateLocation(ctx, viewerID, LocationRequest{
		Lat: currentLat, Lon: currentLon, AccuracyM: 10, SinceSeq: 0,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !location.MovementAccepted {
		t.Fatalf("fixture movement was not accepted: %+v", location)
	}
	locationStructures, err := json.Marshal(location.Structures)
	if err != nil {
		t.Fatal(err)
	}
	assertVisibleStructure(string(locationStructures), true)
	locationHexes, err := json.Marshal(location.Hexes)
	if err != nil {
		t.Fatal(err)
	}
	assertHiddenMetadata(string(locationHexes))
	for _, player := range location.NearbyPlayers {
		if player.PlayerID == hiddenPlayerID {
			t.Fatalf("shrouded nearby player leaked: %+v", player)
		}
	}
	foundVisiblePlayer := false
	for _, player := range location.NearbyPlayers {
		if player.PlayerID == visiblePlayerID {
			foundVisiblePlayer = true
		}
	}
	if !foundVisiblePlayer {
		t.Fatalf("visible nearby player missing: %+v", location.NearbyPlayers)
	}
	locationJSON, err := json.Marshal(location)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{hiddenStructureID, hiddenPlayerID, "secret-event-payload", "secret-no-h3-payload"} {
		if strings.Contains(string(locationJSON), secret) {
			t.Fatalf("location JSON leaked %q: %s", secret, locationJSON)
		}
	}
	foundHiddenEvent, foundVisibleEvent := false, false
	for _, ev := range location.Events {
		if ev.Seq == hiddenEventSeq {
			foundHiddenEvent = true
		}
		if ev.Seq == visibleEventSeq {
			foundVisibleEvent = true
		}
	}
	if foundHiddenEvent || !foundVisibleEvent {
		t.Fatalf("event visibility wrong: hidden=%v visible=%v events=%+v", foundHiddenEvent, foundVisibleEvent, location.Events)
	}
	for _, ev := range location.Events {
		if ev.Seq == visibleEventSeq {
			for _, key := range []string{"player_id", "username", "finding_id", "structure_id", "job_id", "awarded_players"} {
				if _, exists := ev.Payload[key]; exists {
					t.Fatalf("visible event exposed %s: %+v", key, ev.Payload)
				}
			}
		}
	}
	if bootstrap.LatestSeq != 0 {
		t.Fatalf("bootstrap advanced event cursor to %d", bootstrap.LatestSeq)
	}
	if location.LatestSeq != regionEventCursor(0, location.Events) {
		t.Fatalf("location cursor %d does not match returned events", location.LatestSeq)
	}

	// Hidden rows must be filtered before LIMIT, not afterward. Otherwise 200
	// hidden rows can hide a newer visible event from this cursor window.
	for i := 0; i < 205; i++ {
		insertEvent(hiddenParent, "FindingClaimed", `{
			"h3_index":"`+hiddenCell+`", "player_id":"`+hiddenPlayerID+`",
			"title":"hidden-cursor-filler"
		}`)
	}
	latestVisibleSeq := insertEvent(currentParent, "FindingClaimed", `{
		"h3_index":"`+currentCell+`", "player_id":"`+visiblePlayerID+`",
		"title":"visible-after-hidden-window"
	}`)
	insertEvent(currentParent, "MilestoneReached", `{
		"player_id":"`+viewerID+`", "title":"owner-only-event"
	}`)
	// Parent and cursor predicates apply to the owner-only branch too.
	outsideScope, err := world.queryRegionEvents(ctx, viewerID, []string{}, int64(1<<63-1), map[string]struct{}{currentCell: {}})
	if err != nil {
		t.Fatal(err)
	}
	if len(outsideScope) != 0 {
		t.Fatalf("event escaped parent/cursor scope: %+v", outsideScope)
	}
	cursorEvents, err := world.queryRegionEvents(ctx, viewerID, []string{currentParent}, 0, map[string]struct{}{currentCell: {}})
	if err != nil {
		t.Fatal(err)
	}
	foundLatestVisible := false
	for _, ev := range cursorEvents {
		if ev.Seq == latestVisibleSeq {
			foundLatestVisible = true
		}
		if ev.Payload["title"] == "hidden-cursor-filler" {
			t.Fatalf("hidden cursor event returned: %+v", ev)
		}
	}
	if !foundLatestVisible {
		t.Fatal("hidden events consumed the cursor window before the visible event")
	}

	// Reward-free revalidation may restore the player's own fresh fix, but it is
	// not accepted movement and must not poll nearby map deltas.
	if _, err := pool.Exec(ctx, `
		UPDATE players SET verified_location_at = now() - interval '31 seconds',
		       last_reported_at = now() - interval '31 seconds',
		       location_revalidation_required = TRUE
		WHERE id = $1
	`, viewerID); err != nil {
		t.Fatal(err)
	}
	revalidated, err := world.UpdateLocation(ctx, viewerID, LocationRequest{
		Lat: currentLat, Lon: currentLon, AccuracyM: 10, SinceSeq: 0,
	})
	if err != nil {
		t.Fatal(err)
	}
	if revalidated.MovementAccepted || len(revalidated.Structures) != 0 || len(revalidated.NearbyPlayers) != 0 || len(revalidated.Events) != 0 || len(revalidated.Findings) != 0 || len(revalidated.Hexes) != 0 {
		t.Fatalf("revalidation returned map deltas: %+v", revalidated)
	}
}
