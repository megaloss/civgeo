package service_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"
	"time"

	"civ-server/internal/auth"
	"civ-server/internal/config"
	"civ-server/internal/db"
	"civ-server/internal/domain"
	"civ-server/internal/eventbus"
	"civ-server/internal/geo"
	"civ-server/internal/httpapi"
	"civ-server/internal/service"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Market HTTP integration tests use the same explicitly disposable database
// gate as the other PostgreSQL suites. They exercise JSON decoding, auth,
// routing, service transactions, and persisted balances together.
func marketOverflowPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	databaseURL := os.Getenv("CIV_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("CIV_TEST_DATABASE_URL not set; skipping PostgreSQL market HTTP tests")
	}
	ctx := context.Background()
	pool, err := db.Connect(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return pool
}

func insertMarketOverflowHex(t *testing.T, ctx context.Context, pool *pgxpool.Pool, regionID string, lat, lon float64) string {
	t.Helper()
	cell, err := geo.LatLngToCell(lat, lon)
	if err != nil {
		t.Fatal(err)
	}
	parent, err := geo.ParentCell(cell)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO regions (id, name, min_lat, max_lat, min_lon, max_lon)
		VALUES ($1, $1, $2, $3, $4, $5)
	`, regionID, lat-0.1, lat+0.1, lon-0.1, lon+0.1); err != nil {
		t.Fatalf("insert region: %v", err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), `DELETE FROM regions WHERE id = $1`, regionID); err != nil {
			t.Errorf("clean up market overflow region: %v", err)
		}
	})
	if _, err := pool.Exec(ctx, `
		INSERT INTO hexes (h3_index, parent_h3, region_id, terrain_type, base_yields, center_lat, center_lon, geom)
		VALUES ($1, $2, $3, 'forest', '{"food":0,"wood":0,"stone":0,"science":0}'::jsonb,
			$4::double precision, $5::double precision,
			ST_MakeEnvelope($5::double precision - 0.001, $4::double precision - 0.001,
				$5::double precision + 0.001, $4::double precision + 0.001, 4326))
	`, cell, parent, regionID, lat, lon); err != nil {
		t.Fatalf("insert hex: %v", err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), `DELETE FROM hexes WHERE h3_index = $1`, cell); err != nil {
			t.Errorf("clean up market overflow hex: %v", err)
		}
	})
	return cell
}

type marketOverflowFixture struct {
	pool        *pgxpool.Pool
	playerID    string
	structureID string
	factionID   string
	cell        string
	router      http.Handler
	token       string
}

func newMarketOverflowFixture(t *testing.T, prefix string, resources domain.Resources, coins int) marketOverflowFixture {
	return newMarketOverflowFixtureAt(t, prefix, resources, coins, 52.2185, 4.6225)
}

func newMarketOverflowFixtureAt(t *testing.T, prefix string, resources domain.Resources, coins int, lat, lon float64) marketOverflowFixture {
	t.Helper()
	pool := marketOverflowPool(t)
	ctx := context.Background()
	f := marketOverflowFixture{pool: pool}
	unique := fmt.Sprintf("%s-%d-%d", prefix, os.Getpid(), time.Now().UnixNano())
	if err := pool.QueryRow(ctx, `
		INSERT INTO factions (slug, name, color, granary_food)
		VALUES ($1, $1, '#000000', 0)
		RETURNING id::text
	`, unique).Scan(&f.factionID); err != nil {
		t.Fatalf("insert faction: %v", err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), `DELETE FROM factions WHERE id = $1`, f.factionID); err != nil {
			t.Errorf("clean up market overflow faction: %v", err)
		}
	})
	resRaw, err := json.Marshal(resources)
	if err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO players (username, password_hash, faction_id, resources, coins)
		VALUES ($1, 'market-overflow-test-only', $2, $3::jsonb, $4::int)
		RETURNING id::text
	`, unique, f.factionID, string(resRaw), coins).Scan(&f.playerID); err != nil {
		t.Fatalf("insert player: %v", err)
	}
	// Explicit fixture cleanup is FK-safe and does not depend on faction cascade.
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), `DELETE FROM players WHERE id = $1`, f.playerID); err != nil {
			t.Errorf("clean up market overflow player: %v", err)
		}
	})
	f.cell = insertMarketOverflowHex(t, ctx, pool, unique, lat, lon)
	if err := pool.QueryRow(ctx, `
		INSERT INTO structures (h3_index, faction_id, builder_id, kind, status, cost, progress, vision_radius, build_radius, completed_at)
		VALUES ($1, $2, $3, 'market', 'active', '{"food":0,"wood":50,"stone":40,"science":0}'::jsonb, '{"food":0,"wood":50,"stone":40,"science":0}'::jsonb, 2, 4, now())
		RETURNING id::text
	`, f.cell, f.factionID, f.playerID).Scan(&f.structureID); err != nil {
		t.Fatalf("insert structure: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO hex_discoveries (player_id, h3_index, last_visited_at)
		VALUES ($1, $2, now())
	`, f.playerID, f.cell); err != nil {
		t.Fatalf("set active fixture vision: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		UPDATE players SET last_reported_h3 = $2, last_reported_lat = $3,
		       last_reported_lon = $4, last_reported_at = now(),
		       last_h3 = $2, last_lat = $3, last_lon = $4,
		       verified_location_at = now(), last_location_at = now(),
		       location_revalidation_required = FALSE
		WHERE id = $1
	`, f.playerID, f.cell, lat, lon); err != nil {
		t.Fatalf("set location: %v", err)
	}
	cfg := config.Config{InteractionRadius: 1, MaxAccuracyM: 100, MaxSpeedMPS: 35}
	bus := eventbus.NewInMemoryBus(nil)
	const secret = "market-overflow-test-secret-32-chars"
	f.token, err = auth.GenerateToken(secret, f.playerID, unique, f.factionID, 0)
	if err != nil {
		t.Fatal(err)
	}
	f.router = httpapi.NewRouter(httpapi.Dependencies{
		Pool:             pool,
		JWTSecret:        secret,
		SessionValidator: auth.NewPostgresSessionValidator(pool),
		MarketService:    service.NewMarketService(pool, cfg, bus),
		StructureService: service.NewStructureService(pool, cfg, bus),
	})
	return f
}

func (f marketOverflowFixture) post(t *testing.T, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
	req.Header.Set("Authorization", "Bearer "+f.token)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	return rec
}

func (f marketOverflowFixture) balances(t *testing.T) (domain.Resources, int, int) {
	t.Helper()
	var raw []byte
	var coins, minted int
	if err := f.pool.QueryRow(context.Background(), `
		SELECT p.resources, p.coins, COALESCE((
			SELECT m.coins_minted FROM daily_coin_mint m
			WHERE m.player_id = p.id AND m.source = 'npc_sell'
			  AND m.day = (now() AT TIME ZONE 'UTC')::date
		), 0)
		FROM players p WHERE p.id = $1
	`, f.playerID).Scan(&raw, &coins, &minted); err != nil {
		t.Fatal(err)
	}
	var res domain.Resources
	if err := json.Unmarshal(raw, &res); err != nil {
		t.Fatal(err)
	}
	return res, coins, minted
}

func TestNPCOverflowHTTPRejectsExactAttacksWithoutBalanceChanges(t *testing.T) {
	if strconv.IntSize < 64 {
		t.Skip("reported overflow values require a 64-bit int build")
	}
	initial := domain.Resources{Food: 20, Wood: 20, Stone: 10}
	for _, tc := range []struct {
		name    string
		path    string
		batches int
	}{
		{name: "sell", path: "/npc/sell", batches: 5534023222112865484},
		{name: "buy", path: "/npc/buy", batches: 3689348814741910323},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newMarketOverflowFixture(t, "market-overflow-"+tc.name, initial, 100)
			rec := f.post(t, "/api/v1/markets/"+f.structureID+tc.path, map[string]any{
				"resource": "wood", "batches": tc.batches,
			})
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status=%d want 400 body=%s", rec.Code, rec.Body.String())
			}
			var envelope struct {
				Error struct {
					Code string `json:"code"`
				} `json:"error"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
				t.Fatal(err)
			}
			if envelope.Error.Code != "invalid_trade_size" {
				t.Fatalf("error code=%q body=%s", envelope.Error.Code, rec.Body.String())
			}
			res, coins, minted := f.balances(t)
			if res != initial || coins != 100 || minted != 0 {
				t.Fatalf("attack changed balances: resources=%+v coins=%d minted=%d", res, coins, minted)
			}
			var ledger int
			if err := f.pool.QueryRow(context.Background(), `SELECT count(*) FROM coin_ledger WHERE player_id = $1`, f.playerID).Scan(&ledger); err != nil {
				t.Fatal(err)
			}
			if ledger != 0 {
				t.Fatalf("attack wrote %d ledger rows, want none", ledger)
			}
		})
	}
}

func TestNPCValidOversizedRequestsClampToActualBalances(t *testing.T) {
	t.Run("sell", func(t *testing.T) {
		initial := domain.Resources{Food: 0, Wood: 25, Stone: 0}
		f := newMarketOverflowFixture(t, "market-clamp-sell", initial, 100)
		rec := f.post(t, "/api/v1/markets/"+f.structureID+"/npc/sell", map[string]any{
			"resource": "wood", "batches": 1000,
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		var response service.NPCTradeResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		// Today's deterministic Hot Demand may pay +50% (24c vs base 16c) for wood.
		if response.UnitsTraded != 20 || (response.CoinsDelta != 16 && response.CoinsDelta != 24) || response.TillRemaining != 60-response.CoinsDelta {
			t.Fatalf("sell clamp response=%+v", response)
		}
		res, coins, minted := f.balances(t)
		if res.Wood != 5 || coins != 100+response.CoinsDelta || minted != response.CoinsDelta {
			t.Fatalf("sell clamp balances: resources=%+v coins=%d minted=%d", res, coins, minted)
		}
	})

	t.Run("buy", func(t *testing.T) {
		initial := domain.Resources{Food: 0, Wood: 3, Stone: 0}
		f := newMarketOverflowFixture(t, "market-clamp-buy", initial, 31)
		rec := f.post(t, "/api/v1/markets/"+f.structureID+"/npc/buy", map[string]any{
			"resource": "wood", "batches": 1000,
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		var response service.NPCTradeResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		if response.UnitsTraded != 20 || response.CoinsDelta != -30 {
			t.Fatalf("buy clamp response=%+v", response)
		}
		res, coins, _ := f.balances(t)
		if res.Wood != 23 || coins != 1 {
			t.Fatalf("buy clamp balances: resources=%+v coins=%d", res, coins)
		}
	})
}

func TestDepositOverflowHTTPRejectedBeforeAnyWrite(t *testing.T) {
	if strconv.IntSize < 64 {
		t.Skip("reported overflow values require a 64-bit int build")
	}
	initial := domain.Resources{Food: 100, Wood: 20, Stone: 10}
	f := newMarketOverflowFixture(t, "deposit-overflow", initial, 100)
	rec := f.post(t, "/api/v1/structures/"+f.structureID+"/deposit", map[string]any{
		"amount": 5534023222112865484,
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d want 400 body=%s", rec.Code, rec.Body.String())
	}
	res, coins, _ := f.balances(t)
	if res != initial || coins != 100 {
		t.Fatalf("deposit attack changed balances: resources=%+v coins=%d", res, coins)
	}
	var food float64
	var era int
	if err := f.pool.QueryRow(context.Background(), `SELECT f.granary_food, p.era_score FROM factions f, players p WHERE f.id = $1 AND p.id = $2`, f.factionID, f.playerID).Scan(&food, &era); err != nil {
		t.Fatal(err)
	}
	if food != 0 || era != 0 {
		t.Fatalf("deposit attack changed faction/Era: food=%v era=%d", food, era)
	}
}

func TestP2PBuyOverflowRollsBackEveryBalance(t *testing.T) {
	buyer := newMarketOverflowFixture(t, "market-p2p-buyer-overflow", domain.Resources{Food: 0, Wood: int(maxDatabaseIntForTest() - 5), Stone: 0}, 100)
	seller := newMarketOverflowFixtureAt(t, "market-p2p-seller", domain.Resources{Food: 0, Wood: 0, Stone: 0}, 0, 52.2285, 4.6325)
	// Both fixtures have isolated factions, so put seller and listing into the
	// buyer's faction/market while keeping independent player cleanup.
	if _, err := buyer.pool.Exec(context.Background(), `UPDATE players SET faction_id = $2 WHERE id = $1`, seller.playerID, buyer.factionID); err != nil {
		t.Fatal(err)
	}
	var listingID int64
	if err := buyer.pool.QueryRow(context.Background(), `
		INSERT INTO market_listings (structure_id, seller_id, resource, qty, price_coins, expires_at)
		VALUES ($1, $2, 'wood', 10, 10, now() + interval '1 hour')
		RETURNING id
	`, buyer.structureID, seller.playerID).Scan(&listingID); err != nil {
		t.Fatal(err)
	}
	rec := buyer.post(t, "/api/v1/markets/"+buyer.structureID+"/listings/"+fmt.Sprint(listingID)+"/buy", map[string]any{})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d want 400 body=%s", rec.Code, rec.Body.String())
	}
	buyerRes, buyerCoins, _ := buyer.balances(t)
	sellerRes, sellerCoins, _ := seller.balances(t)
	if buyerRes.Wood != int(maxDatabaseIntForTest()-5) || buyerCoins != 100 || sellerRes.Wood != 0 || sellerCoins != 0 {
		t.Fatalf("overflow purchase changed balances: buyer=%+v/%d seller=%+v/%d", buyerRes, buyerCoins, sellerRes, sellerCoins)
	}
	var status string
	var pending int
	if err := buyer.pool.QueryRow(context.Background(), `SELECT ml.status, st.tax_coins_pending FROM market_listings ml, structures st WHERE ml.id = $1 AND st.id = $2`, listingID, buyer.structureID).Scan(&status, &pending); err != nil {
		t.Fatal(err)
	}
	if status != "active" || pending != 0 {
		t.Fatalf("overflow purchase changed listing/tax: status=%s pending=%d", status, pending)
	}
}

func TestDepositShareOverflowRollsBackPlayerAndGranary(t *testing.T) {
	initial := domain.Resources{Food: 100, Wood: 20, Stone: 10}
	f := newMarketOverflowFixture(t, "deposit-share-overflow", initial, 100)
	if _, err := f.pool.Exec(context.Background(), `
		INSERT INTO structure_shares (structure_id, player_id, granary_food_fed)
		VALUES ($1, $2, 2147483647)
	`, f.structureID, f.playerID); err != nil {
		t.Fatal(err)
	}
	rec := f.post(t, "/api/v1/structures/"+f.structureID+"/deposit", map[string]any{"amount": 20})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d want 400 body=%s", rec.Code, rec.Body.String())
	}
	res, coins, _ := f.balances(t)
	if res != initial || coins != 100 {
		t.Fatalf("share overflow changed player: resources=%+v coins=%d", res, coins)
	}
	var fed, era int
	var food float64
	if err := f.pool.QueryRow(context.Background(), `
		SELECT ss.granary_food_fed, p.era_score, f.granary_food
		FROM structure_shares ss, players p, factions f
		WHERE ss.structure_id = $1 AND ss.player_id = $2 AND p.id = $2 AND f.id = $3
	`, f.structureID, f.playerID, f.factionID).Scan(&fed, &era, &food); err != nil {
		t.Fatal(err)
	}
	if fed != int(maxDatabaseIntForTest()) || era != 0 || food != 0 {
		t.Fatalf("share overflow changed persisted state: fed=%d era=%d food=%v", fed, era, food)
	}
}

func maxDatabaseIntForTest() int64 {
	return int64(1<<31 - 1)
}
