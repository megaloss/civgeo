package service

import (
	"context"
	"testing"
	"time"

	"civ-server/internal/config"
	"civ-server/internal/eventbus"
	"civ-server/internal/geo"
)

func TestEndgamePostgresFestivalsSynthesisWondersAndRelicTrade(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	sellerID := createEraIntegrationPlayer(t, ctx, pool, "endgame-seller", 1500)
	buyerID := createEraIntegrationPlayer(t, ctx, pool, "endgame-buyer", 500)
	const lat = 52.1815
	const lon = 4.5925
	cell := insertEraLocationHex(t, ctx, pool, "endgame-region", lat, lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	disk, _ := geo.GridDisk(cell, 1)
	outpostCell := disk[1]
	ctr, _ := geo.CellCenter(outpostCell)
	insertEraLocationHex(t, ctx, pool, "endgame-region", ctr.Lat, ctr.Lon, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	if _, err := pool.Exec(ctx, `
		UPDATE players
		SET resources = '{"food":600,"wood":1000,"stone":1000,"science":1200}'::jsonb,
		    coins = 500,
		    last_h3 = $2, last_lat = $3, last_lon = $4,
		    verified_location_at = now(), last_location_at = now()
		WHERE id IN ($1, $5)
	`, sellerID, cell, lat, lon, buyerID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO hex_discoveries (player_id, h3_index, last_visited_at)
		VALUES ($1, $3, now()), ($2, $3, now())
	`, sellerID, buyerID, cell); err != nil {
		t.Fatal(err)
	}
	// Active Outpost (host for Harvest Festival) + active Market (for Relic trade).
	var marketID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO structures (h3_index, faction_id, builder_id, kind, status, cost, progress, vision_radius, build_radius, level, completed_at)
		SELECT $1, faction_id, $2, 'market', 'active', '{"food":0,"wood":50,"stone":40,"science":0}', '{"food":0,"wood":50,"stone":40,"science":0}', 2, 4, 1, now()
		FROM players WHERE id = $2
		RETURNING id::text
	`, cell, sellerID).Scan(&marketID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO structures (h3_index, faction_id, builder_id, kind, status, cost, progress, vision_radius, build_radius, level, completed_at)
		SELECT $1, faction_id, $2, 'outpost', 'active', '{"food":30,"wood":50,"stone":40,"science":0}', '{"food":30,"wood":50,"stone":40,"science":0}', 3, 12, 1, now()
		FROM players WHERE id = $2
	`, outpostCell, sellerID); err != nil {
		t.Fatal(err)
	}
	// Ensure granary >= 200 and unlock techs; restore shared faction state on cleanup.
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `UPDATE factions SET granary_food = 100, festival_buff_expires_at = NULL WHERE slug = 'settlers'`)
		_, _ = pool.Exec(context.Background(), `DELETE FROM faction_wonders`)
		_, _ = pool.Exec(context.Background(), `DELETE FROM findings WHERE title = 'Test Mill Ruin'`)
	})
	if _, err := pool.Exec(ctx, `UPDATE factions SET granary_food = 250 WHERE id = (SELECT faction_id FROM players WHERE id = $1)`, sellerID); err != nil {
		t.Fatal(err)
	}
	for _, techID := range []string{"currency_guilds", "banking", "harvest_festivals", "antiquities"} {
		if _, err := pool.Exec(ctx, `INSERT INTO player_techs (player_id, tech_id) VALUES ($1, $2)`, sellerID, techID); err != nil {
			t.Fatal(err)
		}
	}

	// Insert a synthetic ancient_ruin finding so synthesis always succeeds in empty test DB.
	if _, err := pool.Exec(ctx, `
		INSERT INTO findings (h3_index, kind, claim_mode, title, reward, lat, lon, sprite_key)
		VALUES ($1, 'ancient_ruin', 'per_player', 'Test Mill Ruin', '{"food":0,"wood":0,"stone":0,"science":0}', $2, $3, 'relic_copper_kettle')
	`, cell, lat, lon); err != nil {
		t.Fatal(err)
	}

	cfg := config.Config{VisionRadius: 1, InteractionRadius: 1, MaxAccuracyM: 100, MaxSpeedMPS: 35}
	bus := eventbus.NewInMemoryBus(nil)
	world := NewWorldService(pool, cfg, bus)
	markets := NewMarketService(pool, cfg, bus)

	// 1. Harvest Festival
	fest, err := world.StartHarvestFestival(ctx, sellerID)
	if err != nil {
		t.Fatalf("harvest festival failed: %v", err)
	}
	if !fest.FestivalExpiresAt.After(time.Now().UTC()) || fest.EraScoreGained != HarvestFestivalEra {
		t.Fatalf("unexpected festival response: %+v", fest)
	}

	// 2. Antiquities Relic Synthesis
	synth, err := world.SynthesizeRelic(ctx, sellerID)
	if err != nil {
		t.Fatalf("relic synthesis failed: %v", err)
	}
	if synth.FindingClaimID == "" {
		t.Fatal("empty synthesized claim id")
	}

	// Cooldown blocks second immediate synthesis.
	if _, err := world.SynthesizeRelic(ctx, sellerID); err == nil {
		t.Fatal("expected synth cooldown")
	} else {
		requireSecurityErrorCode(t, err, "synth_cooldown")
	}

	// 3. P2P Relic Listing + Remote Browse + Buy
	listed, err := markets.CreateRelicListing(ctx, sellerID, marketID, synth.FindingClaimID, 40)
	if err != nil {
		t.Fatalf("create relic listing failed: %v", err)
	}
	if listed.Listing.Resource != "relic" {
		t.Fatalf("expected resource=relic, got %s", listed.Listing.Resource)
	}
	remote, err := markets.BrowseMarkets(ctx, sellerID)
	if err != nil || len(remote) == 0 {
		t.Fatalf("remote browse failed: len=%d err=%v", len(remote), err)
	}
	bought, err := markets.BuyListing(ctx, buyerID, marketID, listed.Listing.ID)
	if err != nil {
		t.Fatalf("buy relic listing failed: %v", err)
	}
	if bought.Listing.Status != "sold" {
		t.Fatalf("expected listing sold, got %s", bought.Listing.Status)
	}

	// 4. Faction Wonder contribution -> complete Great Windmill & verify Hall of Fame
	wResp, err := world.ContributeFactionWonder(ctx, sellerID, "great_windmill", ContributeFactionWonderRequest{
		Wood: 500, Stone: 350, Food: 400, Science: 200, Coins: 100,
	})
	if err != nil {
		t.Fatalf("contribute wonder failed: %v", err)
	}
	if !wResp.Completed {
		t.Fatal("expected great_windmill to complete")
	}
	hof, err := world.GetHallOfFame(ctx)
	if err != nil {
		t.Fatalf("hall of fame failed: %v", err)
	}
	if len(hof.CompletedWonders) == 0 || len(hof.FactionStats) == 0 {
		t.Fatalf("hall of fame empty: %+v", hof)
	}
}
