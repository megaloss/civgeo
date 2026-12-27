package service

import (
	"context"
	"fmt"
	"testing"
	"time"

	"civ-server/internal/config"
	"civ-server/internal/eventbus"
	"civ-server/internal/geo"
)

func TestMarketDayKeyAndPricingHelpers(t *testing.T) {
	// 04:59 UTC == 05:59 CET -> still previous market day.
	before := time.Date(2026, 12, 27, 4, 59, 0, 0, time.UTC)
	if got := MarketDayKey(before); got != "2026-12-26" {
		t.Fatalf("before 06:00 CET want 2026-12-26, got %s", got)
	}
	// 05:00 UTC == 06:00 CET -> new market day.
	at := time.Date(2026, 12, 27, 5, 0, 0, 0, time.UTC)
	if got := MarketDayKey(at); got != "2026-12-27" {
		t.Fatalf("at 06:00 CET want 2026-12-27, got %s", got)
	}

	boots, ok := findMarketBoostSpec("wayfarers_boots")
	if !ok {
		t.Fatal("missing wayfarers_boots")
	}
	p1, m1 := BoostPriceAndDuration(boots, 1)
	p2, m2 := BoostPriceAndDuration(boots, 2)
	p3, m3 := BoostPriceAndDuration(boots, 3)
	if p1 != 25 || m1 != 120 {
		t.Fatalf("lv1 want 25/120 got %d/%d", p1, m1)
	}
	if p2 != 23 || m2 != 120 {
		t.Fatalf("lv2 want 23/120 got %d/%d", p2, m2)
	}
	if p3 != 20 || m3 != 150 {
		t.Fatalf("lv3 want 20/150 got %d/%d", p3, m3)
	}

	hotRes, hotRate, o1 := ComputeMarketDailySpecials("m-1", 1, "2026-12-27", 8)
	if hotRes == "" || hotRate != 12 || len(o1) != 2 || o1[1].Unlocked {
		t.Fatalf("unexpected lv1 specials: hot=%s/%d offers=%+v", hotRes, hotRate, o1)
	}
	_, _, o2 := ComputeMarketDailySpecials("m-1", 2, "2026-12-27", 8)
	if len(o2) != 3 || !o2[2].Unlocked {
		t.Fatalf("unexpected lv2 specials: %+v", o2)
	}
}

func TestMarketPhase1BoostsSpecialsSharedBoardAndOrdersPostgres(t *testing.T) {
	pool := eraIntegrationPool(t)
	ctx := context.Background()
	cfg := config.Config{VisionRadius: 2, InteractionRadius: 1, MaxAccuracyM: 100, MaxSpeedMPS: 35}
	bus := eventbus.NewInMemoryBus(nil)
	authSvc := NewAuthService(pool, "test-secret")
	marketSvc := NewMarketService(pool, cfg, bus)

	suffix := fmt.Sprintf("%d", time.Now().UnixNano()%1_000_000_000)
	const lat1, lon1 = 52.2300, 4.6800
	h3A := insertEraLocationHex(t, ctx, pool, "mkt-p1-region", lat1, lon1, `{"food":0,"wood":0,"stone":0,"science":0}`, "")
	disk, _ := geo.GridDisk(h3A, 2)
	h3B := ""
	for _, c := range disk {
		if c != h3A {
			if d, err := geo.GridDistance(h3A, c); err == nil && d == 2 {
				h3B = c
				break
			}
		}
	}
	ctrB, _ := geo.CellCenter(h3B)
	parentB, _ := geo.ParentCell(h3B)
	_, err := pool.Exec(ctx, `
		INSERT INTO hexes (h3_index, parent_h3, region_id, terrain_type, base_yields, center_lat, center_lon, geom)
		VALUES ($1, $2, 'mkt-p1-region', 'urban', '{"food":0,"wood":0,"stone":0,"science":0}'::jsonb, $3::double precision, $4::double precision,
		        ST_MakeEnvelope($4::double precision - 0.001, $3::double precision - 0.001, $4::double precision + 0.001, $3::double precision + 0.001, 4326))
		ON CONFLICT (h3_index) DO NOTHING
	`, h3B, parentB, ctrB.Lat, ctrB.Lon)
	if err != nil {
		t.Fatalf("insert hex B: %v", err)
	}

	p1Reg, err := authSvc.Register(ctx, "mp1a_"+suffix, "password123")
	if err != nil {
		t.Fatalf("register p1: %v", err)
	}
	p2Reg, err := authSvc.Register(ctx, "mp1b_"+suffix, "password123")
	if err != nil {
		t.Fatalf("register p2: %v", err)
	}
	p1 := p1Reg.Player.ID
	p2 := p2Reg.Player.ID
	factionID := p1Reg.Player.FactionID

	for _, pid := range []string{p1, p2} {
		h3Use, lt, ln := h3A, lat1, lon1
		if pid == p2 {
			h3Use, lt, ln = h3B, ctrB.Lat, ctrB.Lon
		}
		_, _ = pool.Exec(ctx, `
			UPDATE players
			SET last_h3 = $2, last_lat = $3, last_lon = $4,
			    last_location_at = now(), verified_location_at = now(),
			    last_reported_h3 = $2, last_reported_lat = $3, last_reported_lon = $4,
			    last_reported_at = now(), location_revalidation_required = FALSE,
			    coins = 300, resources = '{"food":100,"wood":100,"stone":100,"science":20}'::jsonb
			WHERE id = $1
		`, pid, h3Use, lt, ln)
		_, _ = pool.Exec(ctx, `INSERT INTO hex_discoveries (player_id, h3_index, last_visited_at) VALUES ($1, $2, now()) ON CONFLICT DO NOTHING`, pid, h3Use)
	}

	var mktA, mktB string
	if err := pool.QueryRow(ctx, `
		INSERT INTO structures (h3_index, faction_id, builder_id, kind, status, level, vision_radius, build_radius, cost, progress, completed_at)
		VALUES ($1, $2, $3, 'market', 'active', 2, 2, 4, '{"food":0,"wood":50,"stone":40,"science":0}'::jsonb, '{"food":0,"wood":50,"stone":40,"science":0}'::jsonb, now())
		RETURNING id::text
	`, h3A, factionID, p1).Scan(&mktA); err != nil {
		t.Fatalf("insert market A: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO structures (h3_index, faction_id, builder_id, kind, status, level, vision_radius, build_radius, cost, progress, completed_at)
		VALUES ($1, $2, $3, 'market', 'active', 1, 2, 4, '{"food":0,"wood":50,"stone":40,"science":0}'::jsonb, '{"food":0,"wood":50,"stone":40,"science":0}'::jsonb, now())
		RETURNING id::text
	`, h3B, factionID, p2).Scan(&mktB); err != nil {
		t.Fatalf("insert market B: %v", err)
	}

	t.Cleanup(func() {
		bg := context.Background()
		_, _ = pool.Exec(bg, `DELETE FROM market_buy_orders WHERE buyer_id = ANY($1)`, []string{p1, p2})
		_, _ = pool.Exec(bg, `DELETE FROM market_daily_claims WHERE player_id = ANY($1)`, []string{p1, p2})
		_, _ = pool.Exec(bg, `DELETE FROM player_market_boosts WHERE player_id = ANY($1)`, []string{p1, p2})
		_, _ = pool.Exec(bg, `DELETE FROM market_listings WHERE seller_id = ANY($1)`, []string{p1, p2})
		_, _ = pool.Exec(bg, `DELETE FROM structures WHERE id = ANY($1)`, []string{mktA, mktB})
		_, _ = pool.Exec(bg, `DELETE FROM hexes WHERE h3_index = $1`, h3B)
		_, _ = pool.Exec(bg, `DELETE FROM players WHERE id = ANY($1)`, []string{p1, p2})
	})

	// 1. Boost purchase on Lv.2 Market A (10% discount + 15% Steward tax) + active buff integration.
	bResp, err := marketSvc.BuyMarketBoost(ctx, p1, mktA, "wayfarers_boots")
	if err != nil {
		t.Fatalf("BuyMarketBoost wayfarers_boots: %v", err)
	}
	if bResp.PricePaid != 23 || bResp.TaxPaid != 3 {
		t.Fatalf("expected 23c price / 3c tax, got %d/%d", bResp.PricePaid, bResp.TaxPaid)
	}
	buffs, _, err := loadPlayerActiveBuffs(ctx, pool, p1, nil, time.Now().UTC())
	if err != nil || buffs.WalkDistancePct < 25 {
		t.Fatalf("expected WalkDistancePct >= 25 after boots boost, got %+v err=%v", buffs, err)
	}
	// Lv.1 Market B blocks Lv.2-only scholars_lantern.
	if _, err := marketSvc.BuyMarketBoost(ctx, p2, mktB, "scholars_lantern"); err == nil {
		t.Fatal("expected scholars_lantern blocked on Lv.1 Market")
	} else {
		requireSecurityErrorCode(t, err, "market_level_required")
	}

	// 2. Daily Bargain & Mystery Crate (1x/player/day).
	details, err := marketSvc.GetMarket(ctx, p1, mktA)
	if err != nil {
		t.Fatalf("GetMarket A: %v", err)
	}
	if len(details.SpecialOffers) < 3 {
		t.Fatalf("expected Lv.2 specials (2 bargains + crate), got %d", len(details.SpecialOffers))
	}
	if _, err := marketSvc.ClaimMarketSpecial(ctx, p1, mktA, details.SpecialOffers[0].OfferID); err != nil {
		t.Fatalf("ClaimMarketSpecial bargain: %v", err)
	}
	if _, err := marketSvc.ClaimMarketSpecial(ctx, p1, mktA, details.SpecialOffers[0].OfferID); err == nil {
		t.Fatal("expected already_claimed_today on repeat bargain")
	} else {
		requireSecurityErrorCode(t, err, "already_claimed_today")
	}
	if _, err := marketSvc.ClaimMarketSpecial(ctx, p1, mktA, "mystery_crate"); err != nil {
		t.Fatalf("ClaimMarketSpecial mystery_crate: %v", err)
	}

	// 3. Shared faction board: p1 lists at Market A, p2 buys at Market B.
	listed, err := marketSvc.CreateListing(ctx, p1, mktA, "wood", 20, 20)
	if err != nil {
		t.Fatalf("CreateListing at A: %v", err)
	}
	bought, err := marketSvc.BuyListing(ctx, p2, mktB, listed.Listing.ID)
	if err != nil {
		t.Fatalf("BuyListing cross-market at B: %v", err)
	}
	if bought.Listing.Status != "sold" {
		t.Fatalf("expected sold, got %s", bought.Listing.Status)
	}

	// 4. Wanted Buy Order: p1 posts at A, p2 fulfills at B; p1 posts & cancels at A.
	ord, err := marketSvc.CreateBuyOrder(ctx, p1, mktA, "stone", 15, 25)
	if err != nil {
		t.Fatalf("CreateBuyOrder: %v", err)
	}
	ful, err := marketSvc.FulfillBuyOrder(ctx, p2, mktB, ord.Order.ID)
	if err != nil {
		t.Fatalf("FulfillBuyOrder cross-market: %v", err)
	}
	if ful.Order.Status != "fulfilled" {
		t.Fatalf("expected fulfilled, got %s", ful.Order.Status)
	}
	ord2, err := marketSvc.CreateBuyOrder(ctx, p1, mktA, "food", 10, 15)
	if err != nil {
		t.Fatalf("CreateBuyOrder 2: %v", err)
	}
	can, err := marketSvc.CancelBuyOrder(ctx, p1, mktB, ord2.Order.ID)
	if err == nil {
		t.Fatalf("expected too_far for p1 cancelling at B, got %+v", can)
	}
	can, err = marketSvc.CancelBuyOrder(ctx, p1, mktA, ord2.Order.ID)
	if err != nil || can.Order.Status != "cancelled" {
		t.Fatalf("CancelBuyOrder failed: %+v err=%v", can, err)
	}
}
