package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"civ-server/internal/config"
	"civ-server/internal/eventbus"
	"civ-server/internal/geo"
)

func TestEventCursorPostgresBootstrapAndPagesDoNotSkipVisibleRows(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	viewerID := createEraIntegrationPlayer(t, ctx, pool, "event-cursor-viewer", 0)
	actorID := createEraIntegrationPlayer(t, ctx, pool, "event-cursor-actor", 0)

	const lat = 53.11111111
	const lon = 5.22222222
	const previousLat = 53.11211111
	const regionID = "security-event-cursor-test"
	zero := `{"food":0,"wood":0,"stone":0,"science":0}`
	cell := insertEraLocationHex(t, ctx, pool, regionID, lat, lon, zero, "")
	previousCell, err := geo.LatLngToCell(previousLat, lon)
	if err != nil {
		t.Fatal(err)
	}
	parent, err := geo.ParentCell(cell)
	if err != nil {
		t.Fatal(err)
	}
	previousParent, err := geo.ParentCell(previousCell)
	if err != nil {
		t.Fatal(err)
	}
	if parent != previousParent {
		t.Fatal("cursor fixture cells must share a parent")
	}
	if _, err := pool.Exec(ctx, `INSERT INTO hex_discoveries (player_id, h3_index, last_visited_at) VALUES ($1, $2, now())`, viewerID, cell); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if _, err := pool.Exec(ctx, `
		UPDATE players SET last_reported_h3 = $2, last_reported_lat = $3, last_reported_lon = $4,
		       last_reported_at = $5, last_h3 = $2, last_lat = $3, last_lon = $4,
		       verified_location_at = $5, last_location_at = $5, location_revalidation_required = FALSE
		WHERE id = $1
	`, viewerID, previousCell, previousLat, lon, now.Add(-20*time.Second)); err != nil {
		t.Fatal(err)
	}

	insertEvent := func(eventType, payload string) int64 {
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
				t.Errorf("clean up cursor event %d: %v", seq, err)
			}
		})
		return seq
	}

	// The hidden parent is the same, but its only H3 is not visible to viewer.
	// A visible row precedes it. Global MAX(seq) used to skip that visible row.
	visibleSeq := insertEvent("FrontierExpanded", fmt.Sprintf(`{
		"center_h3":%q, "direction":"north", "new_hex_count":7,
		"structure_id":"secret-structure", "job_id":991,
		"awarded_players":["%s"], "secret":"visible-cell-secret"
	}`, cell, actorID))
	hiddenCell := insertEraLocationHex(t, ctx, pool, regionID, 53.13, 5.24, zero, "")
	hiddenSeq := insertEvent("FindingClaimed", fmt.Sprintf(`{
		"h3_index":%q, "player_id":%q, "username":"secret-actor", "title":"secret-hidden"
	}`, hiddenCell, actorID))
	// Keep this row in the same parent bucket so the old global cursor skipped visibleSeq.
	if _, err := pool.Exec(ctx, `UPDATE region_events SET parent_h3 = $1 WHERE seq = $2`, parent, hiddenSeq); err != nil {
		t.Fatal(err)
	}

	world := NewWorldService(pool, config.Config{VisionRadius: 0, InteractionRadius: 1, MaxAccuracyM: 100, MaxSpeedMPS: 35}, eventbus.NewInMemoryBus(nil))
	boot, err := world.Bootstrap(ctx, viewerID)
	if err != nil {
		t.Fatal(err)
	}
	if boot.LatestSeq != 0 {
		t.Fatalf("bootstrap cursor = %d, want zero", boot.LatestSeq)
	}
	location, err := world.UpdateLocation(ctx, viewerID, LocationRequest{Lat: lat, Lon: lon, AccuracyM: 10, SinceSeq: boot.LatestSeq})
	if err != nil {
		t.Fatal(err)
	}
	if !location.MovementAccepted {
		t.Fatalf("cursor fixture movement rejected: %+v", location)
	}
	foundVisible := false
	for _, ev := range location.Events {
		if ev.Seq == hiddenSeq {
			t.Fatalf("hidden event returned: %+v", ev)
		}
		if ev.Seq == visibleSeq {
			foundVisible = true
		}
	}
	if !foundVisible {
		t.Fatalf("visible event skipped by bootstrap cursor: seq=%d hidden=%d events=%+v", visibleSeq, hiddenSeq, location.Events)
	}
	raw, err := json.Marshal(location.Events)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"secret-structure", actorID, "991", "awarded_players", "job_id", "structure_id", "visible-cell-secret", "secret-actor", "secret-hidden"} {
		if strings.Contains(string(raw), forbidden) {
			t.Fatalf("event JSON leaked %q: %s", forbidden, raw)
		}
	}

	// Fill a full page with visible events, then interleave hidden rows and add
	// a later visible event. The second request must resume at the first page's
	// last returned seq and eventually return the later visible row.
	firstSeq := location.LatestSeq
	for i := 0; i < 200; i++ {
		insertEvent("StructureCompleted", fmt.Sprintf(`{"h3_index":%q,"kind":"farm","player_id":%q,"structure_id":"secret-%d"}`, cell, actorID, i))
	}
	// location already returned visibleSeq, so this page has 199 slots left in
	// some implementations. Query explicitly from visibleSeq for deterministic pages.
	page1, err := world.queryRegionEvents(ctx, viewerID, []string{parent}, visibleSeq, map[string]struct{}{cell: {}})
	if err != nil {
		t.Fatal(err)
	}
	if len(page1) != 200 {
		t.Fatalf("page 1 length = %d, want 200", len(page1))
	}
	cursor1 := regionEventCursor(visibleSeq, page1)
	if cursor1 != page1[len(page1)-1].Seq {
		t.Fatalf("page 1 cursor = %d, last returned = %d", cursor1, page1[len(page1)-1].Seq)
	}
	for i := 0; i < 20; i++ {
		seq := insertEvent("FindingClaimed", fmt.Sprintf(`{"h3_index":%q,"player_id":%q,"title":"hidden-between-pages"}`, hiddenCell, actorID))
		if _, err := pool.Exec(ctx, `UPDATE region_events SET parent_h3 = $1 WHERE seq = $2`, parent, seq); err != nil {
			t.Fatal(err)
		}
	}
	laterVisible := insertEvent("StructureCompleted", fmt.Sprintf(`{"h3_index":%q,"kind":"farm","player_id":%q,"secret":"later-secret"}`, cell, actorID))
	page2, err := world.queryRegionEvents(ctx, viewerID, []string{parent}, cursor1, map[string]struct{}{cell: {}})
	if err != nil {
		t.Fatal(err)
	}
	if len(page2) == 0 {
		t.Fatal("page 2 is empty; later visible event was skipped")
	}
	foundLater := false
	for _, ev := range page2 {
		if ev.Seq == laterVisible {
			foundLater = true
		}
		if _, exists := ev.Payload["player_id"]; exists {
			t.Fatalf("page payload leaked actor: %+v", ev)
		}
	}
	if !foundLater {
		t.Fatalf("later visible event skipped: cursor=%d later=%d page=%+v", cursor1, laterVisible, page2)
	}
	if got := regionEventCursor(cursor1, page2); got != page2[len(page2)-1].Seq {
		t.Fatalf("page 2 cursor advanced past returned rows: %d", got)
	}
	if firstSeq <= 0 {
		t.Fatal("location did not return a continuation cursor")
	}
}
