package service

import (
	"context"
	"fmt"
	"testing"
	"time"

	"civ-server/internal/config"
	"civ-server/internal/domain"
	"civ-server/internal/eventbus"
	"civ-server/internal/geo"
)

func TestV021BackpackWarehouseSharedCollectAndAutopilot(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()

	cfg := config.Config{
		VisionRadius:      2,
		InteractionRadius: 1,
		MaxAccuracyM:      100,
		MaxSpeedMPS:       35,
	}
	bus := eventbus.NewInMemoryBus(nil)
	authSvc := NewAuthService(pool, "test-secret")
	worldSvc := NewWorldService(pool, cfg, bus)
	structSvc := NewStructureService(pool, cfg, bus)

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	const lat = 52.1850
	const lon = 4.6150
	homeH3 := insertEraLocationHex(t, ctx, pool, "v021-test-region", lat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	disk, err := geo.GridDisk(homeH3, 3)
	if err != nil {
		t.Fatalf("grid disk: %v", err)
	}
	for _, cell := range disk {
		if cell == homeH3 {
			continue
		}
		ctr, err := geo.CellCenter(cell)
		if err != nil {
			t.Fatalf("cell center: %v", err)
		}
		insertEraLocationHex(t, ctx, pool, "v021-test-region", ctr.Lat, ctr.Lon, `{"food":0,"wood":5,"stone":0,"science":0}`, "tree_oak")
	}
	var farCell, nodeCell, cacheCell, relicCell string
	for _, cell := range disk {
		d, err := geo.GridDistance(homeH3, cell)
		if err != nil {
			continue
		}
		if d == 2 && farCell == "" {
			farCell = cell
		} else if d == 2 && cacheCell == "" {
			cacheCell = cell
		} else if d == 2 && relicCell == "" {
			relicCell = cell
		} else if d == 3 && nodeCell == "" {
			nodeCell = cell
		}
	}
	if farCell == "" || nodeCell == "" || cacheCell == "" || relicCell == "" {
		t.Fatalf("missing test cells: far=%q node=%q cache=%q relic=%q", farCell, nodeCell, cacheCell, relicCell)
	}
	// Make farCell urban so a workshop can be placed there too.
	_, _ = pool.Exec(ctx, `UPDATE hexes SET terrain_type = 'urban', resource_node = NULL WHERE h3_index = $1`, farCell)
	_, _ = pool.Exec(ctx, `UPDATE hexes SET terrain_type = 'forest', resource_node = 'tree_oak', base_yields = '{"food":0,"wood":10,"stone":0,"science":0}'::jsonb WHERE h3_index = $1`, nodeCell)

	t.Cleanup(func() {
		bg := context.Background()
		_, _ = pool.Exec(bg, `DELETE FROM findings WHERE h3_index = ANY($1)`, disk)
		_, _ = pool.Exec(bg, `DELETE FROM structures WHERE h3_index = ANY($1)`, disk)
		_, _ = pool.Exec(bg, `DELETE FROM players WHERE username LIKE 'v021_%_' || $1`, suffix)
	})

	ownerReg, err := authSvc.Register(ctx, "v021_owner_"+suffix, "password123")
	if err != nil {
		t.Fatalf("register owner: %v", err)
	}
	peerReg, err := authSvc.Register(ctx, "v021_peer_"+suffix, "password123")
	if err != nil {
		t.Fatalf("register peer: %v", err)
	}
	ownerID := ownerReg.Player.ID
	peerID := peerReg.Player.ID

	homeCtr, _ := geo.CellCenter(homeH3)
	farCtr, _ := geo.CellCenter(farCell)
	for _, pid := range []string{ownerID, peerID} {
		_, err := pool.Exec(ctx, `
			UPDATE players
			SET last_h3 = $1, last_lat = $2, last_lon = $3, verified_location_at = now(), last_location_at = now(),
			    resources = '{"food":40,"wood":120,"stone":80,"science":0}'::jsonb
			WHERE id = $4
		`, homeH3, homeCtr.Lat, homeCtr.Lon, pid)
		if err != nil {
			t.Fatalf("position player %s: %v", pid, err)
		}
		for _, cell := range disk {
			_, _ = pool.Exec(ctx, `
				INSERT INTO hex_discoveries (player_id, h3_index, last_visited_at)
				VALUES ($1, $2, now())
				ON CONFLICT (player_id, h3_index) DO UPDATE SET last_visited_at = now()
			`, pid, cell)
		}
	}

	// Owner places Home Hut on homeH3, moves to farCell (k=2), builds Warehouse & Workshop.
	if _, err := structSvc.PlaceHome(ctx, ownerID, homeH3); err != nil {
		t.Fatalf("owner place home: %v", err)
	}
	for _, pid := range []string{ownerID, peerID} {
		_, _ = pool.Exec(ctx, `
			UPDATE players SET last_h3 = $1, last_lat = $2, last_lon = $3, verified_location_at = now(), last_location_at = now()
			WHERE id = $4
		`, farCell, farCtr.Lat, farCtr.Lon, pid)
	}

	wh, err := structSvc.Create(ctx, ownerID, farCell, "warehouse")
	if err != nil {
		t.Fatalf("create warehouse: %v", err)
	}
	if _, err := structSvc.Contribute(ctx, ownerID, wh.ID, domain.Resources{Wood: 40, Stone: 25}); err != nil {
		t.Fatalf("complete warehouse: %v", err)
	}

	// Deposit by owner and peer -> verify strict per-player locker isolation.
	_, err = structSvc.DepositWarehouse(ctx, ownerID, wh.ID, domain.Resources{Food: 10, Wood: 20})
	if err != nil {
		t.Fatalf("owner deposit warehouse: %v", err)
	}
	_, err = structSvc.DepositWarehouse(ctx, peerID, wh.ID, domain.Resources{Stone: 15})
	if err != nil {
		t.Fatalf("peer deposit warehouse: %v", err)
	}
	bootOwner, err := worldSvc.Bootstrap(ctx, ownerID)
	if err != nil {
		t.Fatalf("owner bootstrap: %v", err)
	}
	var ownerWH domain.StructureDTO
	for _, st := range bootOwner.Structures {
		if st.ID == wh.ID {
			ownerWH = st
		}
	}
	if ownerWH.MyStoredTotal != 30 || ownerWH.WarehouseCap != 600 || !ownerWH.HasStoredItems {
		t.Fatalf("unexpected owner warehouse state: %+v", ownerWH)
	}
	if _, err := structSvc.WithdrawWarehouse(ctx, ownerID, wh.ID, domain.Resources{Stone: 5}); err == nil {
		t.Fatal("owner must not withdraw peer's stored stone")
	} else {
		requireSecurityErrorCode(t, err, "insufficient_locker_resources")
	}
	if _, err := structSvc.DemolishStructure(ctx, ownerID, wh.ID); err == nil {
		t.Fatal("expected warehouse_not_empty demolish block")
	} else {
		requireSecurityErrorCode(t, err, "warehouse_not_empty")
	}
	if _, err := structSvc.WithdrawWarehouse(ctx, ownerID, wh.ID, domain.Resources{Food: 10, Wood: 20}); err != nil {
		t.Fatalf("owner withdraw: %v", err)
	}
	// Still blocked because peer still has 15 stone stored!
	if _, err := structSvc.DemolishStructure(ctx, ownerID, wh.ID); err == nil {
		t.Fatal("expected warehouse_not_empty demolish block while peer holds items")
	} else {
		requireSecurityErrorCode(t, err, "warehouse_not_empty")
	}
	if _, err := structSvc.WithdrawWarehouse(ctx, peerID, wh.ID, domain.Resources{Stone: 15}); err != nil {
		t.Fatalf("peer withdraw: %v", err)
	}
	// Now demolish succeeds.
	if _, err := structSvc.DemolishStructure(ctx, ownerID, wh.ID); err != nil {
		t.Fatalf("demolish empty warehouse: %v", err)
	}

	// Build a Workshop on farCell and test shared passive collection: non-owner blocked < 36h, allowed >= 36h with 25/75 split.
	_, _ = pool.Exec(ctx, `INSERT INTO player_techs (player_id, tech_id) VALUES ($1, 'masonry') ON CONFLICT DO NOTHING`, ownerID)
	_, _ = pool.Exec(ctx, `UPDATE players SET resources = '{"food":20,"wood":100,"stone":80,"science":0}'::jsonb WHERE id = $1`, ownerID)
	ws, err := structSvc.Create(ctx, ownerID, farCell, "workshop")
	if err != nil {
		t.Fatalf("create workshop: %v", err)
	}
	if _, err := structSvc.Contribute(ctx, ownerID, ws.ID, domain.Resources{Wood: 40, Stone: 20}); err != nil {
		t.Fatalf("complete workshop: %v", err)
	}
	// Set elapsed to 20h (< 36h).
	_, _ = pool.Exec(ctx, `UPDATE structures SET last_produced_at = now() - interval '20 hours' WHERE id = $1`, ws.ID)
	if _, err := structSvc.CollectStructureOutput(ctx, peerID, ws.ID); err == nil {
		t.Fatal("expected courier_threshold_not_met for non-owner at 20h")
	} else {
		requireSecurityErrorCode(t, err, "courier_threshold_not_met")
	}
	// Set elapsed to 40h (>= 36h) and max out owner backpack to verify soft overflow on remote owner payout!
	_, _ = pool.Exec(ctx, `UPDATE structures SET last_produced_at = now() - interval '40 hours' WHERE id = $1`, ws.ID)
	_, _ = pool.Exec(ctx, `UPDATE players SET resources = '{"food":100,"wood":100,"stone":50,"science":0}'::jsonb WHERE id = $1`, ownerID)
	colRes, err := structSvc.CollectStructureOutput(ctx, peerID, ws.ID)
	if err != nil {
		t.Fatalf("peer courier collect at 40h: %v", err)
	}
	if !colRes.CourierFeeApplied {
		t.Fatal("expected CourierFeeApplied=true")
	}
	if colRes.Collected.Wood <= 0 || colRes.OwnersDelivered.Wood <= 0 {
		t.Fatalf("expected both courier and owner wood payouts: %+v", colRes)
	}
	// Owner should soft-overflow above 250 cap!
	ownerProfile, err := loadPlayerProfile(ctx, pool, ownerID)
	if err != nil {
		t.Fatalf("load owner profile: %v", err)
	}
	if ownerProfile.BackpackUsed <= ownerProfile.BackpackCap {
		t.Fatalf("expected owner soft-overflow > %d, got %d", ownerProfile.BackpackCap, ownerProfile.BackpackUsed)
	}

	// Backpack full blocks manual HarvestHex when no Science is gained.
	nodeCtr, _ := geo.CellCenter(nodeCell)
	_, _ = pool.Exec(ctx, `
		UPDATE players SET last_h3 = $1, last_lat = $2, last_lon = $3, verified_location_at = now(), last_location_at = now()
		WHERE id = $4
	`, nodeCell, nodeCtr.Lat, nodeCtr.Lon, ownerID)
	if _, err := worldSvc.HarvestHex(ctx, ownerID, nodeCell); err == nil {
		t.Fatal("expected backpack_full on manual node harvest when over cap")
	} else {
		requireSecurityErrorCode(t, err, "backpack_full")
	}

	// Test Pocket Autopilot: enable on peer, seed a resource_cache + ancient_ruin, send valid movement step near nodeCell.
	if _, err := worldSvc.SetAutopilot(ctx, peerID, true); err != nil {
		t.Fatalf("enable autopilot: %v", err)
	}
	var cacheID, relicID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO findings (h3_index, kind, claim_mode, title, reward, lat, lon)
		VALUES ($1, 'resource_cache', 'per_player', 'Test Cache', '{"food":10,"wood":10,"stone":0,"science":0}'::jsonb, $2, $3)
		RETURNING id::text
	`, nodeCell, nodeCtr.Lat, nodeCtr.Lon).Scan(&cacheID); err != nil {
		t.Fatalf("insert cache: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO findings (h3_index, kind, claim_mode, title, reward, lat, lon)
		VALUES ($1, 'ancient_ruin', 'per_player', 'Test Ruin', '{"food":0,"wood":0,"stone":0,"science":10}'::jsonb, $2, $3)
		RETURNING id::text
	`, nodeCell, nodeCtr.Lat, nodeCtr.Lon).Scan(&relicID); err != nil {
		t.Fatalf("insert relic: %v", err)
	}
	// Reset peer to a fresh anchor on farCell 12s ago, then walk slightly toward nodeCell (within distance).
	stepCell := ""
	for _, cell := range disk {
		d1, _ := geo.GridDistance(farCell, cell)
		d2, _ := geo.GridDistance(nodeCell, cell)
		if d1 == 1 && d2 <= 1 {
			stepCell = cell
			break
		}
	}
	if stepCell == "" {
		stepCell = nodeCell
	}
	stepCtr, _ := geo.CellCenter(stepCell)
	_, _ = pool.Exec(ctx, `
		UPDATE players
		SET last_h3 = $1, last_lat = $2, last_lon = $3,
		    last_location_at = now() - interval '25 seconds',
		    verified_location_at = now() - interval '25 seconds',
		    last_reported_h3 = $1, last_reported_lat = $2, last_reported_lon = $3,
		    last_reported_at = now() - interval '25 seconds',
		    resources = '{"food":0,"wood":0,"stone":0,"science":0}'::jsonb
		WHERE id = $4
	`, farCell, farCtr.Lat, farCtr.Lon, peerID)

	locRes, err := worldSvc.UpdateLocation(ctx, peerID, LocationRequest{
		Lat:       stepCtr.Lat,
		Lon:       stepCtr.Lon,
		AccuracyM: 8,
	})
	if err != nil {
		t.Fatalf("autopilot location update: %v", err)
	}
	if !locRes.MovementAccepted {
		t.Fatalf("expected MovementAccepted=true, got %+v", locRes)
	}
	if locRes.Autopilot == nil || locRes.Autopilot.ClaimedCaches != 1 || locRes.Autopilot.HarvestedNodes < 1 {
		t.Fatalf("expected autopilot to claim cache and harvest node, got %+v", locRes.Autopilot)
	}
	// Confirm ancient_ruin was NOT auto-claimed.
	var ruinClaimed bool
	_ = pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM finding_claims WHERE finding_id = $1 AND player_id = $2)`, relicID, peerID).Scan(&ruinClaimed)
	if ruinClaimed {
		t.Fatal("autopilot must NEVER auto-claim ancient_ruin or rare_relic")
	}
	// Confirm cache was claimed at 60% yield (10 * 0.6 = 6 food, plus >=6 wood from node).
	if locRes.Autopilot.ResourcesGained.Food != 6 {
		t.Fatalf("expected 6 food from 60%% autopilot cache claim, got %+v", locRes.Autopilot.ResourcesGained)
	}
	_ = cacheID
}
