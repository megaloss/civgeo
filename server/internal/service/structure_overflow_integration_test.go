package service_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"civ-server/internal/domain"
)

func TestStructureBuyOverflowHTTPRollsBackEveryBalance(t *testing.T) {
	buyerInitial := domain.Resources{Food: 0, Wood: 20, Stone: 10, Science: 0}
	for _, tc := range []struct {
		name          string
		sellerInitial domain.Resources
		sellerCoins   int
	}{
		{
			name:          "seller resources",
			sellerInitial: domain.Resources{Food: 0, Wood: int(maxDatabaseIntForTest() - 5), Stone: 0, Science: 0},
			sellerCoins:   100,
		},
		{
			name:          "seller coins",
			sellerInitial: domain.Resources{Food: 0, Wood: 0, Stone: 0, Science: 0},
			sellerCoins:   int(maxDatabaseIntForTest() - 5),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			seller := newMarketOverflowFixture(t, "structure-sale-seller-"+tc.name, tc.sellerInitial, tc.sellerCoins)
			buyer := newMarketOverflowFixtureAt(t, "structure-sale-buyer-"+tc.name, buyerInitial, 100, 52.3185, 4.7225)
			ctx := context.Background()

			// Put both players in the seller's faction and give the buyer a
			// fresh fix plus explicit vision of the visible sale structure.
			if _, err := seller.pool.Exec(ctx, `UPDATE players SET faction_id = $2 WHERE id = $1`, buyer.playerID, seller.factionID); err != nil {
				t.Fatal(err)
			}
			if _, err := seller.pool.Exec(ctx, `
				INSERT INTO hex_discoveries (player_id, h3_index, last_visited_at)
				VALUES ($1, $2, now())
			`, buyer.playerID, seller.cell); err != nil {
				t.Fatal(err)
			}
			if _, err := seller.pool.Exec(ctx, `
				UPDATE players SET last_reported_h3 = $2, last_reported_lat = 52.2185,
				       last_reported_lon = 4.6225, last_reported_at = now(),
				       last_h3 = $2, last_lat = 52.2185, last_lon = 4.6225,
				       verified_location_at = now(), last_location_at = now(),
				       location_revalidation_required = FALSE
				WHERE id = $1
			`, buyer.playerID, seller.cell); err != nil {
				t.Fatal(err)
			}
			if _, err := seller.pool.Exec(ctx, `
				UPDATE structures
				SET is_for_sale = TRUE, sale_price_coins = 10,
				    sale_resources_json = '{"food":0,"wood":10,"stone":0,"science":0}'::jsonb,
				    sole_funded = TRUE
				WHERE id = $1
			`, seller.structureID); err != nil {
				t.Fatal(err)
			}

			rec := buyer.post(t, "/api/v1/structures/"+seller.structureID+"/buy-structure", map[string]any{})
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

			buyerRes, buyerCoins, _ := buyer.balances(t)
			sellerRes, sellerCoins, _ := seller.balances(t)
			if buyerRes != buyerInitial || buyerCoins != 100 {
				t.Fatalf("overflow changed buyer: resources=%+v coins=%d", buyerRes, buyerCoins)
			}
			if sellerRes != tc.sellerInitial || sellerCoins != tc.sellerCoins {
				t.Fatalf("overflow changed seller: resources=%+v coins=%d", sellerRes, sellerCoins)
			}
			var builderID string
			var forSale bool
			var salePrice int
			if err := seller.pool.QueryRow(ctx, `
				SELECT builder_id::text, is_for_sale, sale_price_coins
				FROM structures WHERE id = $1
			`, seller.structureID).Scan(&builderID, &forSale, &salePrice); err != nil {
				t.Fatal(err)
			}
			if builderID != seller.playerID || !forSale || salePrice != 10 {
				t.Fatalf("overflow changed sale: builder=%s for_sale=%v price=%d", builderID, forSale, salePrice)
			}
			var shares, ledger int
			if err := seller.pool.QueryRow(ctx, `SELECT count(*) FROM structure_shares WHERE structure_id = $1`, seller.structureID).Scan(&shares); err != nil {
				t.Fatal(err)
			}
			if err := seller.pool.QueryRow(ctx, `SELECT count(*) FROM coin_ledger WHERE player_id = ANY($1)`, []string{buyer.playerID, seller.playerID}).Scan(&ledger); err != nil {
				t.Fatal(err)
			}
			if shares != 0 || ledger != 0 {
				t.Fatalf("overflow wrote dependent state: shares=%d ledger=%d", shares, ledger)
			}
		})
	}
}
