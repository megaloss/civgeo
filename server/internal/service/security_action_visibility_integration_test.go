package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"civ-server/internal/config"
	"civ-server/internal/domain"
	"civ-server/internal/eventbus"
	"civ-server/internal/geo"
)

func TestRemoteLogisticsPostgresRedactsHiddenStructureActionResponses(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	viewerID := createEraIntegrationPlayer(t, ctx, pool, "remote-action-viewer", 0)
	secretID := createEraIntegrationPlayer(t, ctx, pool, "remote-secret-contributor", 0)

	const lat = 54.1234567
	const lon = 6.7654321
	const regionID = "security-remote-action-visibility"
	zero := `{"food":0,"wood":0,"stone":0,"science":0}`
	homeCell := insertEraLocationHex(t, ctx, pool, regionID, lat, lon, zero, "")
	disk, err := geo.GridDisk(homeCell, 8)
	if err != nil {
		t.Fatal(err)
	}
	var hiddenCell, visibleCell, hiddenMarketCell string
	for _, cell := range disk {
		distance, dErr := geo.GridDistance(homeCell, cell)
		if dErr != nil {
			t.Fatal(dErr)
		}
		center, cErr := geo.CellCenter(cell)
		if cErr != nil {
			t.Fatal(cErr)
		}
		switch {
		case distance == 6 && hiddenCell == "":
			inserted := insertEraLocationHex(t, ctx, pool, regionID, center.Lat, center.Lon, zero, "")
			if inserted != cell {
				t.Fatalf("hidden fixture cell changed: got %s want %s", inserted, cell)
			}
			hiddenCell = cell
		case distance == 6 && hiddenMarketCell == "":
			inserted := insertEraLocationHex(t, ctx, pool, regionID, center.Lat, center.Lon, zero, "")
			if inserted != cell {
				t.Fatalf("hidden Market fixture cell changed: got %s want %s", inserted, cell)
			}
			hiddenMarketCell = cell
		case distance == 5 && visibleCell == "":
			inserted := insertEraLocationHex(t, ctx, pool, regionID, center.Lat, center.Lon, zero, "")
			if inserted != cell {
				t.Fatalf("visible fixture cell changed: got %s want %s", inserted, cell)
			}
			visibleCell = cell
		}
	}
	if hiddenCell == "" || visibleCell == "" || hiddenMarketCell == "" {
		t.Fatalf("fixture rings incomplete: hidden=%q visible=%q market=%q", hiddenCell, visibleCell, hiddenMarketCell)
	}

	var factionID string
	if err := pool.QueryRow(ctx, `SELECT faction_id::text FROM players WHERE id = $1`, viewerID).Scan(&factionID); err != nil {
		t.Fatal(err)
	}
	insertStructure := func(cell, kind, status string, vision, build, level int, progress string) string {
		t.Helper()
		var id string
		if err := pool.QueryRow(ctx, `
			INSERT INTO structures (
				h3_index, faction_id, builder_id, kind, status, cost, progress,
				vision_radius, build_radius, level, completed_at
			) VALUES (
				$1, $2, $3, $4, $5,
				'{"food":0,"wood":30,"stone":15,"science":0}'::jsonb,
				$6::jsonb, $7, $8, $9,
				CASE WHEN $5 = 'active' THEN now() ELSE NULL END
			)
			RETURNING id::text
		`, cell, factionID, viewerID, kind, status, progress, vision, build, level).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	homeID := insertStructure(homeCell, "hut", "active", 5, 8, 2, `{"food":0,"wood":30,"stone":15,"science":0}`)
	hiddenID := insertStructure(hiddenCell, "watchtower", "under_construction", 2, 8, 1, `{"food":0,"wood":2,"stone":0,"science":0}`)
	visibleID := insertStructure(visibleCell, "watchtower", "under_construction", 2, 8, 1, zero)
	hiddenMarketID := insertStructure(hiddenMarketCell, "market", "active", 2, 4, 1, `{"food":0,"wood":30,"stone":15,"science":0}`)
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), `
			DELETE FROM region_events
			WHERE payload->>'structure_id' = ANY($1)
			   OR payload->>'player_id' = ANY($2)
		`, []string{homeID, hiddenID, visibleID, hiddenMarketID}, []string{viewerID, secretID}); err != nil {
			t.Errorf("clean up remote action events: %v", err)
		}
	})
	if _, err := pool.Exec(ctx, `UPDATE players SET home_structure_id = $2 WHERE id = $1`, viewerID, homeID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO structure_shares (structure_id, player_id, wood, stone)
		VALUES ($1, $2, 7, 3), ($3, $4, 15, 5)
	`, hiddenID, secretID, homeID, viewerID); err != nil {
		t.Fatal(err)
	}

	setLocation := func(cell string) {
		t.Helper()
		center, err := geo.CellCenter(cell)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `
			UPDATE players SET last_reported_h3 = $2, last_reported_lat = $3,
			       last_reported_lon = $4, last_reported_at = now(),
			       last_h3 = $2, last_lat = $3, last_lon = $4,
			       verified_location_at = now(), last_location_at = now(),
			       location_revalidation_required = FALSE
			WHERE id = $1
		`, viewerID, cell, center.Lat, center.Lon); err != nil {
			t.Fatal(err)
		}
	}
	setLocation(homeCell)
	bus := eventbus.NewInMemoryBus(nil)
	structures := NewStructureService(pool, config.Config{InteractionRadius: 1}, bus)

	hiddenResponse, err := structures.Contribute(ctx, viewerID, hiddenID, domain.Resources{Wood: 1})
	if err != nil {
		t.Fatalf("covered hidden Remote Logistics contribution failed: %v", err)
	}
	raw, err := json.Marshal(hiddenResponse)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != `{}` {
		t.Fatalf("hidden response was not minimal: %s", raw)
	}
	for _, secret := range []string{homeID, hiddenID, hiddenCell, viewerID, secretID, "remote-secret-contributor"} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("hidden response leaked %q: %s", secret, raw)
		}
	}
	var progressWood, viewerWood int
	if err := pool.QueryRow(ctx, `SELECT (progress->>'wood')::int FROM structures WHERE id = $1`, hiddenID).Scan(&progressWood); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT (resources->>'wood')::int FROM players WHERE id = $1`, viewerID).Scan(&viewerWood); err != nil {
		t.Fatal(err)
	}
	if progressWood != 3 || viewerWood != 19 {
		t.Fatalf("redacted contribution did not commit exactly once: progress=%d wood=%d", progressWood, viewerWood)
	}

	// Perfect GPS proximity does not authorize a hidden Market or its listings.
	setLocation(hiddenMarketCell)
	markets := NewMarketService(pool, config.Config{InteractionRadius: 1}, bus)
	if _, err := markets.GetMarket(ctx, viewerID, hiddenMarketID); err == nil {
		t.Fatal("hidden Market returned details with proximity but no vision")
	} else {
		requireSecurityErrorCode(t, err, "structure_hidden")
	}

	// Visible control: the same contribution returns full authorized state.
	setLocation(visibleCell)
	visibleResponse, err := structures.Contribute(ctx, viewerID, visibleID, domain.Resources{Wood: 1})
	if err != nil {
		t.Fatalf("visible contribution failed: %v", err)
	}
	if visibleResponse.Structure == nil || visibleResponse.Structure.ID != visibleID || visibleResponse.Applied == nil || visibleResponse.Applied.Wood != 1 || visibleResponse.Player == nil {
		t.Fatalf("visible control response was redacted: %+v", visibleResponse)
	}
	visibleRaw, err := json.Marshal(visibleResponse)
	if err != nil {
		t.Fatal(err)
	}
	var visibleFields map[string]json.RawMessage
	if err := json.Unmarshal(visibleRaw, &visibleFields); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"structure", "applied", "completed", "player"} {
		if _, ok := visibleFields[field]; !ok {
			t.Fatalf("visible response omitted %s: %s", field, visibleRaw)
		}
	}
	if _, ok := visibleFields["coins_gained"]; ok {
		t.Fatalf("zero coin reward changed visible response shape: %s", visibleRaw)
	}

	// Without Remote Logistics coverage, a hidden physical contribution is
	// rejected before mutation even when GPS is exactly on the target cell.
	if _, err := pool.Exec(ctx, `UPDATE structures SET level = 1 WHERE id = $1`, homeID); err != nil {
		t.Fatal(err)
	}
	setLocation(hiddenCell)
	if _, err := structures.Contribute(ctx, viewerID, hiddenID, domain.Resources{Wood: 1}); err == nil {
		t.Fatal("hidden physical contribution succeeded")
	} else {
		requireSecurityErrorCode(t, err, "structure_hidden")
	}
	if err := pool.QueryRow(ctx, `SELECT (progress->>'wood')::int FROM structures WHERE id = $1`, hiddenID).Scan(&progressWood); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT (resources->>'wood')::int FROM players WHERE id = $1`, viewerID).Scan(&viewerWood); err != nil {
		t.Fatal(err)
	}
	if progressWood != 3 || viewerWood != 18 {
		// Visible control consumed one Wood; rejected hidden attempt changed neither.
		t.Fatalf("rejected hidden contribution changed state: progress=%d wood=%d", progressWood, viewerWood)
	}
}
