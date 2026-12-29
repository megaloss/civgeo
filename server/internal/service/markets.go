package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"civ-server/internal/config"
	"civ-server/internal/domain"
	"civ-server/internal/eventbus"
	"civ-server/internal/geo"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	MarketCommercialRadius = 2
	MarketSpacingRadius    = 3
	NPCTradeBatchSize      = 10
	DiegeticTillEmptyMsg   = "The merchant's till is empty—more carts arrive at dawn"
	DiegeticGranaryFullMsg = "The Granary is well-stocked today—extra Food still earns Era & Stewardship"
)

var granaryCoinTiers = []int{5, 3, 1}

// MarketService handles P2P escrow listings, NPC vendor trades, and Steward tax collection.
type MarketService struct {
	pool *pgxpool.Pool
	cfg  config.Config
	bus  eventbus.Bus
}

// NewMarketService creates a MarketService.
func NewMarketService(pool *pgxpool.Pool, cfg config.Config, bus eventbus.Bus) *MarketService {
	return &MarketService{pool: pool, cfg: cfg, bus: bus}
}

// CreateListingResponse is returned after placing resources into Market escrow.
type CreateListingResponse struct {
	Listing domain.MarketListingDTO `json:"listing"`
	Player  domain.PlayerProfile    `json:"player"`
}

// BuyListingResponse is returned after completing a P2P Market purchase.
type BuyListingResponse struct {
	Listing    domain.MarketListingDTO `json:"listing"`
	TaxCoins   int                     `json:"tax_coins"`
	SellerPaid int                     `json:"seller_paid"`
	Player     domain.PlayerProfile    `json:"player"`
}

// CancelListingResponse is returned after cancelling an active listing and refunding escrow.
type CancelListingResponse struct {
	Listing domain.MarketListingDTO `json:"listing"`
	Player  domain.PlayerProfile    `json:"player"`
}

// CollectTaxResponse is returned when a Market Steward withdraws pending tax coins.
type CollectTaxResponse struct {
	StructureID    string               `json:"structure_id"`
	CoinsCollected int                  `json:"coins_collected"`
	Player         domain.PlayerProfile `json:"player"`
}

// NPCTradeResponse is returned for Town Vendor buy and sell actions.
type NPCTradeResponse struct {
	Resource      string               `json:"resource"`
	UnitsTraded   int                  `json:"units_traded"`
	CoinsDelta    int                  `json:"coins_delta"`
	TillRemaining int                  `json:"till_remaining"`
	Message       string               `json:"message,omitempty"`
	Player        domain.PlayerProfile `json:"player"`
}

// ComputeMarketTax computes Steward tax for a P2P sale: max(1, floor(price * taxPct)).
func ComputeMarketTax(priceCoins int, taxPct float64) int {
	if priceCoins <= 0 || taxPct <= 0 || math.IsNaN(taxPct) || math.IsInf(taxPct, 0) {
		return 0
	}
	taxFloat := math.Floor(float64(priceCoins)*taxPct + 1e-9)
	// Tax can never exceed the payment. This also makes float-to-int conversion
	// safe for extreme configured rates and preserves non-negative seller pay.
	if taxFloat >= float64(priceCoins) {
		return priceCoins
	}
	if taxFloat < 1 {
		return 1
	}
	return int(taxFloat)
}

// ComputeGranaryCoinTaper computes soft-tapered daily coins (5 -> 3 -> 1 -> 0 per 20 Food chunk).
func ComputeGranaryCoinTaper(depositedFood, alreadyMintedToday int) (coinsGained, nextMinted int, taperExhausted bool) {
	fullCap := 0
	for _, tier := range granaryCoinTiers {
		fullCap += tier
	}
	if alreadyMintedToday < 0 {
		alreadyMintedToday = 0
	}
	nextMinted = alreadyMintedToday

	chunks := depositedFood / 20
	if chunks <= 0 {
		return 0, nextMinted, nextMinted >= fullCap
	}

	// Determine how many tiers are already consumed by today's minted sum.
	for i := 0; i < chunks; i++ {
		if nextMinted >= fullCap {
			break
		}
		award := 0
		cum := 0
		for _, t := range granaryCoinTiers {
			cum += t
			if nextMinted < cum {
				award = cum - nextMinted
				break
			}
		}
		coinsGained += award
		nextMinted += award
	}
	return coinsGained, nextMinted, nextMinted >= fullCap
}

// ComputeNPCSellPayout clamps an NPC sale's coin payout to the player's remaining daily till cap.
func ComputeNPCSellPayout(batches, sellRate, dailyCap, alreadyMinted int) (coinsEarned, tillRemainingAfter int) {
	if batches <= 0 || sellRate <= 0 || dailyCap <= 0 {
		return 0, 0
	}
	if alreadyMinted < 0 {
		alreadyMinted = 0
	}
	if alreadyMinted > dailyCap {
		alreadyMinted = dailyCap
	}
	remaining := dailyCap - alreadyMinted
	if remaining <= 0 {
		return 0, 0
	}
	desired, ok := checkedMulPositive(batches, sellRate)
	if !ok {
		// A valid positive request can exceed int range. Its payout is still
		// bounded by the till, so saturation here is safe; callers separately
		// clamp the batch count to inventory before calculating units.
		desired = maxIntValue
	}
	if desired > remaining {
		return remaining, 0
	}
	return desired, remaining - desired
}

// checkedMulPositive multiplies positive int values without signed overflow.
func checkedMulPositive(a, b int) (int, bool) {
	if a <= 0 || b <= 0 || a > maxIntValue/b {
		return 0, false
	}
	return a * b, true
}

func checkedAddNonNegative(a, b int) (int, bool) {
	if a < 0 || b < 0 || a > maxIntValue-b {
		return 0, false
	}
	return a + b, true
}

const maxIntValue = int(^uint(0) >> 1)
const maxDatabaseInt = int64(1<<31 - 1)
const minDatabaseInt = -maxDatabaseInt - 1

func fitsDatabaseInt(v int) bool {
	wide := int64(v)
	return wide >= minDatabaseInt && wide <= maxDatabaseInt
}

func invalidTradeSize(msg string) *AppError {
	return newAppError(http.StatusBadRequest, "invalid_trade_size", msg)
}

// addResourceAmountChecked applies one inventory delta without signed overflow.
func addResourceAmountChecked(res domain.Resources, name string, delta int) (domain.Resources, bool) {
	if name != "wood" && name != "stone" && name != "food" && name != "coal" {
		return res, false
	}
	current := getResourceAmount(res, name)
	updated, ok := checkedAddSigned(current, delta)
	if !ok || updated < 0 || !fitsDatabaseInt(updated) {
		return res, false
	}
	return addResourceAmount(res, name, delta), true
}

func checkedAddSigned(a, b int) (int, bool) {
	if b > 0 && a > maxIntValue-b {
		return 0, false
	}
	minIntValue := -maxIntValue - 1
	if b < 0 && a < minIntValue-b {
		return 0, false
	}
	return a + b, true
}

func checkedCoinBalance(current, delta int) (int, bool) {
	updated, ok := checkedAddSigned(current, delta)
	return updated, ok && updated >= 0 && fitsDatabaseInt(updated)
}

func addResourcesChecked(base, delta domain.Resources) (domain.Resources, bool) {
	values := [][2]int{
		{base.Food, delta.Food},
		{base.Wood, delta.Wood},
		{base.Stone, delta.Stone},
		{base.Coal, delta.Coal},
		{base.Science, delta.Science},
	}
	updated := make([]int, len(values))
	for i, pair := range values {
		value, ok := checkedAddSigned(pair[0], pair[1])
		if !ok || value < 0 || !fitsDatabaseInt(value) {
			return base, false
		}
		updated[i] = value
	}
	return domain.Resources{Food: updated[0], Wood: updated[1], Stone: updated[2], Coal: updated[3], Science: updated[4]}, true
}

func defaultEconomyConfig() domain.EconomyConfig {
	return domain.EconomyConfig{
		MarketTaxPct:           0.10,
		MarketCharterWood:      50,
		MarketCharterStone:     40,
		MarketCharterCoins:     50,
		ExpeditionCoinReward:   5,
		RareRelicCoinReward:    15,
		CaravanCoinReward:      10,
		NPCSellRate:            8,
		NPCBuyRate:             15,
		NPCDailyTillCap:        60,
		ListingTTLHours:        72,
		StructureRelocateCoins: 15,
		StructureSaleMode:      "resources",
	}
}

// LoadEconomyConfig reads the single-row economy_config table.
func LoadEconomyConfig(ctx context.Context, q querier) (domain.EconomyConfig, error) {
	cfg := defaultEconomyConfig()
	err := q.QueryRow(ctx, `
		SELECT market_tax_pct::double precision, market_charter_wood, market_charter_stone, market_charter_coins,
		       expedition_coin_reward, rare_relic_coin_reward, caravan_coin_reward,
		       npc_sell_rate, npc_buy_rate, npc_daily_till_cap, listing_ttl_hours,
		       structure_relocate_coins, structure_sale_mode
		FROM economy_config
		WHERE id = 1
	`).Scan(
		&cfg.MarketTaxPct, &cfg.MarketCharterWood, &cfg.MarketCharterStone, &cfg.MarketCharterCoins,
		&cfg.ExpeditionCoinReward, &cfg.RareRelicCoinReward, &cfg.CaravanCoinReward,
		&cfg.NPCSellRate, &cfg.NPCBuyRate, &cfg.NPCDailyTillCap, &cfg.ListingTTLHours,
		&cfg.StructureRelocateCoins, &cfg.StructureSaleMode,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return defaultEconomyConfig(), nil
		}
		return cfg, fmt.Errorf("load economy config: %w", err)
	}
	return cfg, nil
}

func recordCoinLedger(ctx context.Context, q querier, playerID string, delta int, source string, refID *string) error {
	if delta == 0 {
		return nil
	}
	_, err := q.Exec(ctx, `
		INSERT INTO coin_ledger (player_id, delta, source, ref_id)
		VALUES ($1, $2, $3, $4)
	`, playerID, delta, source, refID)
	return err
}

func getDailyCoinMint(ctx context.Context, q querier, playerID, source string) (int, error) {
	var minted int
	err := q.QueryRow(ctx, `
		SELECT coins_minted
		FROM daily_coin_mint
		WHERE day = (now() AT TIME ZONE 'UTC')::date
		  AND player_id = $1
		  AND source = $2
	`, playerID, source).Scan(&minted)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, nil
		}
		return 0, fmt.Errorf("query daily_coin_mint: %w", err)
	}
	return minted, nil
}

func addDailyCoinMint(ctx context.Context, q querier, playerID, source string, delta int) error {
	if delta <= 0 {
		return nil
	}
	if !fitsDatabaseInt(delta) {
		return fmt.Errorf("daily coin mint delta exceeds database integer range")
	}
	tag, err := q.Exec(ctx, `
		INSERT INTO daily_coin_mint (day, player_id, source, coins_minted)
		VALUES ((now() AT TIME ZONE 'UTC')::date, $1, $2, $3)
		ON CONFLICT (day, player_id, source) DO UPDATE
		SET coins_minted = (daily_coin_mint.coins_minted::bigint + EXCLUDED.coins_minted::bigint)::int
		WHERE daily_coin_mint.coins_minted::bigint + EXCLUDED.coins_minted::bigint
			BETWEEN -2147483648 AND 2147483647
	`, playerID, source, delta)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("daily coin mint exceeds database integer range")
	}
	return nil
}

func annotateHexMarketEligibility(ctx context.Context, q querier, hexes []domain.HexDTO, visible map[string]struct{}) error {
	if len(hexes) == 0 {
		return nil
	}
	visibleList := visibleCellList(visible)
	if len(visibleList) == 0 {
		for i := range hexes {
			hexes[i].MarketCommercialOK = false
			hexes[i].MarketSpacingBlocked = false
			hexes[i].HarborWaterOK = false
		}
		return nil
	}

	commRows, err := q.Query(ctx, `SELECT h3_index FROM hexes WHERE is_commercial = TRUE AND h3_index = ANY($1)`, visibleList)
	if err != nil {
		return fmt.Errorf("query commercial hexes: %w", err)
	}
	commReach := make(map[string]struct{})
	for commRows.Next() {
		var h3Idx string
		if err := commRows.Scan(&h3Idx); err != nil {
			commRows.Close()
			return err
		}
		disk, dErr := geo.GridDisk(h3Idx, MarketCommercialRadius)
		if dErr != nil {
			continue
		}
		for _, c := range disk {
			commReach[c] = struct{}{}
		}
	}
	commRows.Close()
	if err := commRows.Err(); err != nil {
		return err
	}

	mktRows, err := q.Query(ctx, `
		SELECT h3_index
		FROM structures
		WHERE kind = 'market' AND status IN ('under_construction', 'active')
		  AND h3_index = ANY($1)
	`, visibleList)
	if err != nil {
		return fmt.Errorf("query existing markets: %w", err)
	}
	mktBlocked := make(map[string]struct{})
	for mktRows.Next() {
		var h3Idx string
		if err := mktRows.Scan(&h3Idx); err != nil {
			mktRows.Close()
			return err
		}
		disk, dErr := geo.GridDisk(h3Idx, MarketSpacingRadius)
		if dErr != nil {
			continue
		}
		for _, c := range disk {
			mktBlocked[c] = struct{}{}
		}
	}
	mktRows.Close()
	if err := mktRows.Err(); err != nil {
		return err
	}

	waterReach := make(map[string]struct{})
	for _, h := range hexes {
		if h.Visibility != "active" || h.TerrainType != "water" {
			continue
		}
		disk, dErr := geo.GridDisk(h.H3Index, 1)
		if dErr != nil {
			continue
		}
		for _, c := range disk {
			waterReach[c] = struct{}{}
		}
	}

	for i := range hexes {
		_, okComm := commReach[hexes[i].H3Index]
		_, blocked := mktBlocked[hexes[i].H3Index]
		_, okWater := waterReach[hexes[i].H3Index]
		hexes[i].MarketCommercialOK = okComm
		hexes[i].MarketSpacingBlocked = blocked
		hexes[i].HarborWaterOK = hexes[i].Visibility == "active" && hexes[i].TerrainType != "water" && okWater
	}
	return nil
}

func validateMarketResource(resource string) (string, error) {
	r := strings.ToLower(strings.TrimSpace(resource))
	switch r {
	case "wood", "stone", "food", "coal":
		return r, nil
	default:
		return "", newAppError(http.StatusBadRequest, "invalid_resource", "resource must be wood, stone, food, or coal")
	}
}

func getResourceAmount(res domain.Resources, name string) int {
	switch name {
	case "wood":
		return res.Wood
	case "stone":
		return res.Stone
	case "food":
		return res.Food
	case "coal":
		return res.Coal
	default:
		return 0
	}
}

func addResourceAmount(res domain.Resources, name string, delta int) domain.Resources {
	switch name {
	case "wood":
		res.Wood += delta
	case "stone":
		res.Stone += delta
	case "food":
		res.Food += delta
	case "coal":
		res.Coal += delta
	}
	return res
}

func (s *MarketService) loadMarketAndCheckAccess(
	ctx context.Context,
	q querier,
	playerID, structureID string,
	forUpdate bool,
) (st domain.StructureDTO, playerFactionID string, lastH3 *string, err error) {
	if _, parseErr := uuid.Parse(structureID); parseErr != nil {
		return st, "", nil, newAppError(http.StatusBadRequest, "invalid_structure_id", "structure id must be a UUID")
	}

	lockClause := ""
	if forUpdate {
		lockClause = " FOR UPDATE"
	}
	playerLockClause := ""
	if forUpdate {
		playerLockClause = " FOR UPDATE"
	}
	var costRaw, progRaw []byte
	err = q.QueryRow(ctx, `
		SELECT id::text, h3_index, faction_id::text, builder_id::text, kind, status,
		       cost, progress, vision_radius, build_radius, level, stored_food, last_produced_at,
		       tax_coins_pending, created_at, completed_at
		FROM structures
		WHERE id = $1`+lockClause, structureID).Scan(
		&st.ID, &st.H3Index, &st.FactionID, &st.BuilderID, &st.Kind, &st.Status,
		&costRaw, &progRaw, &st.VisionRadius, &st.BuildRadius, &st.Level,
		&st.StoredFood, &st.LastProducedAt, &st.TaxCoinsPending, &st.CreatedAt, &st.CompletedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return st, "", nil, newAppError(http.StatusNotFound, "structure_not_found", "structure does not exist")
		}
		return st, "", nil, fmt.Errorf("load market structure: %w", err)
	}
	if err := json.Unmarshal(costRaw, &st.Cost); err != nil {
		return st, "", nil, err
	}
	if err := json.Unmarshal(progRaw, &st.Progress); err != nil {
		return st, "", nil, err
	}
	if st.Kind != "market" {
		return st, "", nil, newAppError(http.StatusBadRequest, "not_a_market", "this structure is not a Market")
	}
	if st.Status != "active" {
		return st, "", nil, newAppError(http.StatusConflict, "structure_not_active", "this Market is not active yet")
	}

	err = q.QueryRow(ctx, `
		SELECT faction_id::text, CASE WHEN `+freshVerifiedLocationSQL+` THEN last_h3 ELSE NULL END
		FROM players
		WHERE id = $1`+playerLockClause, playerID).Scan(&playerFactionID, &lastH3)
	if err != nil {
		return st, "", nil, fmt.Errorf("load player for market: %w", err)
	}
	if st.FactionID != playerFactionID {
		return st, "", nil, newAppError(http.StatusForbidden, "wrong_faction", "you can only trade at your faction's Markets")
	}
	if lastH3 == nil || *lastH3 == "" {
		return st, "", nil, newAppError(http.StatusBadRequest, "location_required", "report your location before visiting Markets")
	}
	if dist, dErr := geo.GridDistance(*lastH3, st.H3Index); dErr != nil || dist > s.cfg.InteractionRadius {
		return st, "", nil, newAppError(http.StatusForbidden, "too_far", "walk closer (k <= 1) to trade at this Market")
	}
	if err := authorizeVisibleStructureAction(ctx, q, playerID, st); err != nil {
		return st, "", nil, err
	}
	return st, playerFactionID, lastH3, nil
}

// GetMarket returns faction-wide P2P listings & Wanted Buy Orders, local Market Boosts & Daily Specials,
// NPC vendor rates & remaining till, and Steward tax status.
func (s *MarketService) GetMarket(ctx context.Context, playerID, structureID string) (domain.MarketDetailsResponse, error) {
	st, factionID, _, err := s.loadMarketAndCheckAccess(ctx, s.pool, playerID, structureID, false)
	if err != nil {
		return domain.MarketDetailsResponse{}, err
	}
	single := []domain.StructureDTO{st}
	if err := attachStructureShares(ctx, s.pool, playerID, single); err != nil {
		return domain.MarketDetailsResponse{}, err
	}
	st = single[0]

	now := time.Now().UTC()
	dayKey := MarketDayKey(now)
	econCfg, err := LoadEconomyConfig(ctx, s.pool)
	if err != nil {
		return domain.MarketDetailsResponse{}, err
	}
	if tb, tbErr := loadPlayerTechBonuses(ctx, s.pool, playerID, now); tbErr == nil {
		econCfg.NPCDailyTillCap += tb.NPCTillCapBonus
	}
	mintedToday, err := getDailyCoinMint(ctx, s.pool, playerID, "npc_sell")
	if err != nil {
		return domain.MarketDetailsResponse{}, err
	}
	tillRem := 0
	if mintedToday >= 0 && mintedToday < econCfg.NPCDailyTillCap {
		tillRem = econCfg.NPCDailyTillCap - mintedToday
	}

	// Shared faction-wide active P2P listings.
	rows, err := s.pool.Query(ctx, `
		SELECT ml.id, ml.structure_id::text, ml.seller_id::text, p.username,
		       ml.resource, ml.qty, ml.price_coins, ml.finding_claim_id::text,
		       COALESCE(ml.relic_title, ''), COALESCE(ml.relic_sprite_key, ''),
		       ml.status, ml.expires_at, ml.created_at
		FROM market_listings ml
		JOIN structures lst ON lst.id = ml.structure_id
		JOIN players p ON p.id = ml.seller_id
		WHERE lst.faction_id = $1
		  AND lst.status = 'active'
		  AND lst.kind = 'market'
		  AND ml.status = 'active'
		  AND ml.expires_at > now()
		ORDER BY ml.created_at DESC
	`, factionID)
	if err != nil {
		return domain.MarketDetailsResponse{}, fmt.Errorf("query market listings: %w", err)
	}
	defer rows.Close()

	listings := []domain.MarketListingDTO{}
	for rows.Next() {
		var l domain.MarketListingDTO
		if err := rows.Scan(
			&l.ID, &l.StructureID, &l.SellerID, &l.SellerUsername,
			&l.Resource, &l.Qty, &l.PriceCoins, &l.FindingClaimID,
			&l.RelicTitle, &l.RelicSpriteKey,
			&l.Status, &l.ExpiresAt, &l.CreatedAt,
		); err != nil {
			return domain.MarketDetailsResponse{}, err
		}
		l.IsMine = l.SellerID == playerID
		listings = append(listings, l)
	}
	if err := rows.Err(); err != nil {
		return domain.MarketDetailsResponse{}, err
	}

	// Shared faction-wide active Wanted Buy Orders.
	buyOrders := []domain.MarketBuyOrderDTO{}
	oRows, oErr := s.pool.Query(ctx, `
		SELECT o.id, o.structure_id::text, o.buyer_id::text, p.username,
		       o.resource, o.qty, o.price_coins, o.status, o.expires_at, o.created_at
		FROM market_buy_orders o
		JOIN players p ON p.id = o.buyer_id
		WHERE o.faction_id = $1 AND o.status = 'active' AND o.expires_at > now()
		ORDER BY o.created_at DESC
		LIMIT 50
	`, factionID)
	if oErr == nil {
		for oRows.Next() {
			var o domain.MarketBuyOrderDTO
			if err := oRows.Scan(
				&o.ID, &o.StructureID, &o.BuyerID, &o.BuyerUsername,
				&o.Resource, &o.Qty, &o.PriceCoins, &o.Status, &o.ExpiresAt, &o.CreatedAt,
			); err != nil {
				oRows.Close()
				return domain.MarketDetailsResponse{}, err
			}
			o.IsMine = o.BuyerID == playerID
			buyOrders = append(buyOrders, o)
		}
		oRows.Close()
	}

	// Daily Specials + claimed state for this Market.
	hotRes, hotRate, specialOffers := ComputeMarketDailySpecials(st.ID, st.Level, dayKey, econCfg.NPCSellRate)
	claimedMap := make(map[string]bool)
	cRows, cErr := s.pool.Query(ctx, `
		SELECT offer_id FROM market_daily_claims
		WHERE player_id = $1 AND market_id = $2 AND day_key = $3
	`, playerID, st.ID, dayKey)
	if cErr == nil {
		for cRows.Next() {
			var oid string
			if err := cRows.Scan(&oid); err == nil {
				claimedMap[oid] = true
			}
		}
		cRows.Close()
	}
	for i := range specialOffers {
		specialOffers[i].ClaimedToday = claimedMap[specialOffers[i].OfferID]
	}

	// Market Boost offers + active status + daily usage.
	usedToday, _ := countDailyBoostsUsed(ctx, s.pool, playerID, now)
	dailyCap := DailyBoostCapForMarketLevel(st.Level)
	activeBoosts, _ := loadPlayerActiveBoosts(ctx, s.pool, playerID, now)
	activeByKind := make(map[string]domain.PlayerMarketBoostDTO, len(activeBoosts))
	for _, b := range activeBoosts {
		activeByKind[b.Kind] = b
	}
	boostOffers := make([]domain.MarketBoostOfferDTO, 0, len(marketBoostCatalog))
	for _, spec := range marketBoostCatalog {
		if !spec.Buyable {
			continue
		}
		price, mins := BoostPriceAndDuration(spec, st.Level)
		dto := domain.MarketBoostOfferDTO{
			Kind:            spec.Kind,
			Title:           spec.Title,
			Description:     spec.Description,
			MinLevel:        spec.MinLevel,
			PriceCoins:      price,
			DurationMinutes: mins,
			Unlocked:        st.Level >= spec.MinLevel,
		}
		if ab, ok := activeByKind[spec.Kind]; ok {
			exp := ab.ExpiresAt
			dto.Active = true
			dto.ExpiresAt = &exp
		}
		boostOffers = append(boostOffers, dto)
	}

	isSteward := st.StewardID != nil && *st.StewardID == playerID
	taxPending := 0
	if isSteward {
		taxPending = st.TaxCoinsPending
	}

	return domain.MarketDetailsResponse{
		StructureID:       st.ID,
		MarketLevel:       st.Level,
		StewardUsername:   st.StewardUsername,
		IsSteward:         isSteward,
		TaxCoinsPending:   taxPending,
		MarketTaxPct:      econCfg.MarketTaxPct,
		ListingTTLHours:   econCfg.ListingTTLHours,
		NPCSellRate:       econCfg.NPCSellRate,
		NPCBuyRate:        econCfg.NPCBuyRate,
		NPCDailyTillCap:   econCfg.NPCDailyTillCap,
		NPCTillRemaining:  tillRem,
		HotDemandResource: hotRes,
		HotDemandSellRate: hotRate,
		DailyBoostsUsed:   usedToday,
		DailyBoostsCap:    dailyCap,
		BoostOffers:       boostOffers,
		SpecialOffers:     specialOffers,
		Listings:          listings,
		BuyOrders:         buyOrders,
	}, nil
}

// CreateListing escrows player resources and creates a time-limited P2P Market listing.
func (s *MarketService) CreateListing(ctx context.Context, playerID, structureID, resource string, qty, priceCoins int) (CreateListingResponse, error) {
	resName, err := validateMarketResource(resource)
	if err != nil {
		return CreateListingResponse{}, err
	}
	if qty <= 0 || !fitsDatabaseInt(qty) {
		return CreateListingResponse{}, newAppError(http.StatusBadRequest, "invalid_qty", "quantity must be a positive database-sized integer")
	}
	if priceCoins <= 0 || !fitsDatabaseInt(priceCoins) {
		return CreateListingResponse{}, newAppError(http.StatusBadRequest, "invalid_price", "price must be a positive database-sized integer")
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return CreateListingResponse{}, fmt.Errorf("begin create listing tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, _, _, err := s.loadMarketAndCheckAccess(ctx, tx, playerID, structureID, true); err != nil {
		return CreateListingResponse{}, err
	}
	econCfg, err := LoadEconomyConfig(ctx, tx)
	if err != nil {
		return CreateListingResponse{}, err
	}

	var username string
	var resRaw []byte
	err = tx.QueryRow(ctx, `SELECT username, resources FROM players WHERE id = $1 FOR UPDATE`, playerID).Scan(&username, &resRaw)
	if err != nil {
		return CreateListingResponse{}, fmt.Errorf("lock seller: %w", err)
	}
	var res domain.Resources
	if err := json.Unmarshal(resRaw, &res); err != nil {
		return CreateListingResponse{}, err
	}
	if res.HasNegative() {
		return CreateListingResponse{}, fmt.Errorf("invalid negative resource balance")
	}
	if getResourceAmount(res, resName) < qty {
		return CreateListingResponse{}, newAppError(http.StatusBadRequest, "insufficient_resources", fmt.Sprintf("not enough %s to list", resName))
	}

	newRes, ok := addResourceAmountChecked(res, resName, -qty)
	if !ok {
		return CreateListingResponse{}, invalidTradeSize("listing would create an invalid resource balance")
	}
	newResRaw, err := json.Marshal(newRes)
	if err != nil {
		return CreateListingResponse{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE players SET resources = $1 WHERE id = $2`, newResRaw, playerID); err != nil {
		return CreateListingResponse{}, fmt.Errorf("escrow seller resources: %w", err)
	}

	var listing domain.MarketListingDTO
	ttl := econCfg.ListingTTLHours
	if ttl <= 0 {
		ttl = 72
	}
	err = tx.QueryRow(ctx, `
		INSERT INTO market_listings (structure_id, seller_id, resource, qty, price_coins, status, expires_at)
		VALUES ($1, $2, $3, $4, $5, 'active', now() + make_interval(hours => $6))
		RETURNING id, structure_id::text, seller_id::text, resource, qty, price_coins, status, expires_at, created_at
	`, structureID, playerID, resName, qty, priceCoins, ttl).Scan(
		&listing.ID, &listing.StructureID, &listing.SellerID, &listing.Resource,
		&listing.Qty, &listing.PriceCoins, &listing.Status, &listing.ExpiresAt, &listing.CreatedAt,
	)
	if err != nil {
		return CreateListingResponse{}, fmt.Errorf("insert market listing: %w", err)
	}
	listing.SellerUsername = username
	listing.IsMine = true

	if err := tx.Commit(ctx); err != nil {
		return CreateListingResponse{}, fmt.Errorf("commit create listing tx: %w", err)
	}
	profile, err := loadPlayerProfile(ctx, s.pool, playerID)
	if err != nil {
		return CreateListingResponse{}, err
	}
	return CreateListingResponse{Listing: listing, Player: profile}, nil
}

// BuyListing executes an atomic P2P trade, routing Steward tax to structures.tax_coins_pending.
func (s *MarketService) BuyListing(ctx context.Context, buyerID, structureID string, listingID int64) (BuyListingResponse, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return BuyListingResponse{}, fmt.Errorf("begin buy listing tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	st, factionID, _, err := s.loadMarketAndCheckAccess(ctx, tx, buyerID, structureID, true)
	if err != nil {
		return BuyListingResponse{}, err
	}
	econCfg, err := LoadEconomyConfig(ctx, tx)
	if err != nil {
		return BuyListingResponse{}, err
	}

	// Lock listing after executing Market structure (shared faction board).
	var listing domain.MarketListingDTO
	err = tx.QueryRow(ctx, `
		SELECT ml.id, ml.structure_id::text, ml.seller_id::text, ml.resource, ml.qty, ml.price_coins,
		       ml.finding_claim_id::text, COALESCE(ml.relic_title, ''), COALESCE(ml.relic_sprite_key, ''),
		       ml.status, ml.expires_at, ml.created_at
		FROM market_listings ml
		JOIN structures lst ON lst.id = ml.structure_id
		WHERE ml.id = $1 AND lst.faction_id = $2
		FOR UPDATE OF ml
	`, listingID, factionID).Scan(
		&listing.ID, &listing.StructureID, &listing.SellerID, &listing.Resource,
		&listing.Qty, &listing.PriceCoins, &listing.FindingClaimID,
		&listing.RelicTitle, &listing.RelicSpriteKey,
		&listing.Status, &listing.ExpiresAt, &listing.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return BuyListingResponse{}, newAppError(http.StatusNotFound, "listing_not_found", "listing does not exist at this Market")
		}
		return BuyListingResponse{}, fmt.Errorf("lock market listing: %w", err)
	}
	if listing.Status != "active" || !listing.ExpiresAt.After(time.Now().UTC()) {
		return BuyListingResponse{}, newAppError(http.StatusConflict, "listing_unavailable", "listing is no longer active")
	}
	if listing.SellerID == buyerID {
		return BuyListingResponse{}, newAppError(http.StatusBadRequest, "cannot_buy_own_listing", "you cannot buy your own listing — cancel it instead")
	}

	// Lock buyer and seller in deterministic UUID order to prevent deadlocks.
	ids := []string{buyerID, listing.SellerID}
	sort.Strings(ids)
	type lockedPlayer struct {
		username string
		coins    int
		res      domain.Resources
	}
	locked := make(map[string]lockedPlayer, 2)
	for _, pid := range ids {
		var lp lockedPlayer
		var raw []byte
		if err := tx.QueryRow(ctx, `SELECT username, coins, resources FROM players WHERE id = $1 FOR UPDATE`, pid).Scan(&lp.username, &lp.coins, &raw); err != nil {
			return BuyListingResponse{}, fmt.Errorf("lock player %s: %w", pid, err)
		}
		if err := json.Unmarshal(raw, &lp.res); err != nil {
			return BuyListingResponse{}, err
		}
		locked[pid] = lp
	}

	buyer := locked[buyerID]
	seller := locked[listing.SellerID]
	if listing.Qty <= 0 || listing.PriceCoins <= 0 || !fitsDatabaseInt(listing.Qty) || !fitsDatabaseInt(listing.PriceCoins) {
		return BuyListingResponse{}, invalidTradeSize("listing contains an invalid quantity or price")
	}
	if listing.Resource != "relic" {
		if _, err := validateMarketResource(listing.Resource); err != nil {
			return BuyListingResponse{}, fmt.Errorf("listing contains an invalid resource: %w", err)
		}
	}
	if buyer.coins < 0 || seller.coins < 0 || buyer.res.HasNegative() || seller.res.HasNegative() || st.TaxCoinsPending < 0 {
		return BuyListingResponse{}, fmt.Errorf("invalid negative market balance")
	}
	if buyer.coins < listing.PriceCoins {
		return BuyListingResponse{}, newAppError(http.StatusBadRequest, "insufficient_coins", "not enough Coins to buy this listing")
	}

	taxPct := econCfg.MarketTaxPct
	if tb, tbErr := loadPlayerTechBonuses(ctx, tx, listing.SellerID, time.Now().UTC()); tbErr == nil && tb.MarketTaxPctOverride > taxPct {
		taxPct = tb.MarketTaxPctOverride
	}
	tax := ComputeMarketTax(listing.PriceCoins, taxPct)
	sellerPaid := listing.PriceCoins - tax
	buyerCoins, ok := checkedCoinBalance(buyer.coins, -listing.PriceCoins)
	if !ok {
		return BuyListingResponse{}, invalidTradeSize("purchase would create an invalid buyer balance")
	}
	sellerCoins, ok := checkedCoinBalance(seller.coins, sellerPaid)
	if !ok {
		return BuyListingResponse{}, invalidTradeSize("purchase would overflow seller balance")
	}
	taxPending, ok := checkedAddNonNegative(st.TaxCoinsPending, tax)
	if !ok || !fitsDatabaseInt(taxPending) {
		return BuyListingResponse{}, invalidTradeSize("purchase would overflow pending market tax")
	}
	if listing.Resource == "relic" {
		if listing.FindingClaimID == nil || *listing.FindingClaimID == "" {
			return BuyListingResponse{}, fmt.Errorf("relic listing missing finding_claim_id")
		}
		var findingID string
		if err := tx.QueryRow(ctx, `SELECT finding_id::text FROM finding_claims WHERE id = $1 FOR UPDATE`, *listing.FindingClaimID).Scan(&findingID); err != nil {
			return BuyListingResponse{}, newAppError(http.StatusConflict, "listing_unavailable", "escrowed relic is no longer available")
		}
		var alreadyOwned bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS(SELECT 1 FROM finding_claims WHERE player_id = $1 AND finding_id = $2 AND id <> $3)
		`, buyerID, findingID, *listing.FindingClaimID).Scan(&alreadyOwned); err != nil {
			return BuyListingResponse{}, err
		}
		if alreadyOwned {
			return BuyListingResponse{}, newAppError(http.StatusConflict, "already_owned_relic", "you already own this landmark's Relic")
		}
		if _, err := tx.Exec(ctx, `
			UPDATE finding_claims SET player_id = $1, consumed_for = NULL, consumed_at = NULL WHERE id = $2
		`, buyerID, *listing.FindingClaimID); err != nil {
			return BuyListingResponse{}, fmt.Errorf("transfer escrowed relic: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE players SET coins = $1 WHERE id = $2`, buyerCoins, buyerID); err != nil {
			return BuyListingResponse{}, fmt.Errorf("debit buyer for relic: %w", err)
		}
	} else {
		if err := checkBackpackFits(ctx, tx, buyerID, buyer.res, addResourceAmount(domain.Resources{}, listing.Resource, listing.Qty), time.Now().UTC()); err != nil {
			return BuyListingResponse{}, err
		}
		buyerRes, ok := addResourceAmountChecked(buyer.res, listing.Resource, listing.Qty)
		if !ok {
			return BuyListingResponse{}, invalidTradeSize("purchase would overflow buyer resources")
		}
		buyerResRaw, err := json.Marshal(buyerRes)
		if err != nil {
			return BuyListingResponse{}, err
		}
		if _, err := tx.Exec(ctx, `UPDATE players SET coins = $1, resources = $2 WHERE id = $3`, buyerCoins, buyerResRaw, buyerID); err != nil {
			return BuyListingResponse{}, fmt.Errorf("debit buyer: %w", err)
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE players SET coins = $1 WHERE id = $2`, sellerCoins, listing.SellerID); err != nil {
		return BuyListingResponse{}, fmt.Errorf("credit seller: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE structures SET tax_coins_pending = $1 WHERE id = $2`, taxPending, structureID); err != nil {
		return BuyListingResponse{}, fmt.Errorf("add market tax: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE market_listings SET status = 'sold' WHERE id = $1`, listingID); err != nil {
		return BuyListingResponse{}, fmt.Errorf("mark listing sold: %w", err)
	}

	ref := fmt.Sprintf("listing:%d", listingID)
	if err := recordCoinLedger(ctx, tx, buyerID, -listing.PriceCoins, "p2p_buy", &ref); err != nil {
		return BuyListingResponse{}, err
	}
	if err := recordCoinLedger(ctx, tx, listing.SellerID, sellerPaid, "p2p_sell", &ref); err != nil {
		return BuyListingResponse{}, err
	}

	single := []domain.StructureDTO{st}
	if err := attachStructureShares(ctx, tx, buyerID, single); err != nil {
		return BuyListingResponse{}, err
	}
	taxOwner := st.BuilderID
	if single[0].StewardID != nil && *single[0].StewardID != "" {
		taxOwner = *single[0].StewardID
	}
	if err := recordCoinLedger(ctx, tx, taxOwner, tax, "market_tax", &ref); err != nil {
		return BuyListingResponse{}, err
	}

	listing.Status = "sold"
	listing.SellerUsername = seller.username

	if err := tx.Commit(ctx); err != nil {
		return BuyListingResponse{}, fmt.Errorf("commit buy listing tx: %w", err)
	}
	profile, err := loadPlayerProfile(ctx, s.pool, buyerID)
	if err != nil {
		return BuyListingResponse{}, err
	}
	return BuyListingResponse{
		Listing:    listing,
		TaxCoins:   tax,
		SellerPaid: sellerPaid,
		Player:     profile,
	}, nil
}

// CancelListing lets the seller cancel an active listing and refunds escrowed resources.
func (s *MarketService) CancelListing(ctx context.Context, sellerID, structureID string, listingID int64) (CancelListingResponse, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return CancelListingResponse{}, fmt.Errorf("begin cancel listing tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	_, factionID, _, err := s.loadMarketAndCheckAccess(ctx, tx, sellerID, structureID, true)
	if err != nil {
		return CancelListingResponse{}, err
	}

	var listing domain.MarketListingDTO
	err = tx.QueryRow(ctx, `
		SELECT ml.id, ml.structure_id::text, ml.seller_id::text, ml.resource, ml.qty, ml.price_coins,
		       ml.finding_claim_id::text, COALESCE(ml.relic_title, ''), COALESCE(ml.relic_sprite_key, ''),
		       ml.status, ml.expires_at, ml.created_at
		FROM market_listings ml
		JOIN structures lst ON lst.id = ml.structure_id
		WHERE ml.id = $1 AND lst.faction_id = $2
		FOR UPDATE OF ml
	`, listingID, factionID).Scan(
		&listing.ID, &listing.StructureID, &listing.SellerID, &listing.Resource,
		&listing.Qty, &listing.PriceCoins, &listing.FindingClaimID,
		&listing.RelicTitle, &listing.RelicSpriteKey,
		&listing.Status, &listing.ExpiresAt, &listing.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return CancelListingResponse{}, newAppError(http.StatusNotFound, "listing_not_found", "listing does not exist at this Market")
		}
		return CancelListingResponse{}, fmt.Errorf("lock listing for cancel: %w", err)
	}
	if listing.SellerID != sellerID {
		return CancelListingResponse{}, newAppError(http.StatusForbidden, "not_listing_owner", "you can only cancel your own listings")
	}
	if listing.Status != "active" {
		return CancelListingResponse{}, newAppError(http.StatusConflict, "listing_unavailable", "listing is no longer active")
	}

	var username string
	var resRaw []byte
	if err := tx.QueryRow(ctx, `SELECT username, resources FROM players WHERE id = $1 FOR UPDATE`, sellerID).Scan(&username, &resRaw); err != nil {
		return CancelListingResponse{}, fmt.Errorf("lock seller for cancel: %w", err)
	}
	var res domain.Resources
	if err := json.Unmarshal(resRaw, &res); err != nil {
		return CancelListingResponse{}, err
	}
	if listing.Qty <= 0 || res.HasNegative() {
		return CancelListingResponse{}, fmt.Errorf("invalid listing refund balance")
	}
	if listing.Resource == "relic" {
		if listing.FindingClaimID != nil && *listing.FindingClaimID != "" {
			if _, err := tx.Exec(ctx, `
				UPDATE finding_claims SET consumed_for = NULL, consumed_at = NULL
				WHERE id = $1 AND consumed_for = 'market_escrow'
			`, *listing.FindingClaimID); err != nil {
				return CancelListingResponse{}, fmt.Errorf("release escrowed relic: %w", err)
			}
		}
	} else {
		if _, err := validateMarketResource(listing.Resource); err != nil {
			return CancelListingResponse{}, fmt.Errorf("listing contains an invalid resource: %w", err)
		}
		if err := checkBackpackFits(ctx, tx, sellerID, res, addResourceAmount(domain.Resources{}, listing.Resource, listing.Qty), time.Now().UTC()); err != nil {
			return CancelListingResponse{}, err
		}
		newRes, ok := addResourceAmountChecked(res, listing.Resource, listing.Qty)
		if !ok {
			return CancelListingResponse{}, invalidTradeSize("refund would overflow resource balance")
		}
		newResRaw, err := json.Marshal(newRes)
		if err != nil {
			return CancelListingResponse{}, err
		}
		if _, err := tx.Exec(ctx, `UPDATE players SET resources = $1 WHERE id = $2`, newResRaw, sellerID); err != nil {
			return CancelListingResponse{}, fmt.Errorf("refund cancelled listing: %w", err)
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE market_listings SET status = 'cancelled' WHERE id = $1`, listingID); err != nil {
		return CancelListingResponse{}, fmt.Errorf("mark listing cancelled: %w", err)
	}
	listing.Status = "cancelled"
	listing.SellerUsername = username
	listing.IsMine = true

	if err := tx.Commit(ctx); err != nil {
		return CancelListingResponse{}, fmt.Errorf("commit cancel listing tx: %w", err)
	}
	profile, err := loadPlayerProfile(ctx, s.pool, sellerID)
	if err != nil {
		return CancelListingResponse{}, err
	}
	return CancelListingResponse{Listing: listing, Player: profile}, nil
}

// CollectTax transfers accumulated tax_coins_pending to the Market's active Steward.
func (s *MarketService) CollectTax(ctx context.Context, playerID, structureID string) (CollectTaxResponse, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return CollectTaxResponse{}, fmt.Errorf("begin collect tax tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	st, _, _, err := s.loadMarketAndCheckAccess(ctx, tx, playerID, structureID, true)
	if err != nil {
		return CollectTaxResponse{}, err
	}
	single := []domain.StructureDTO{st}
	if err := attachStructureShares(ctx, tx, playerID, single); err != nil {
		return CollectTaxResponse{}, err
	}
	if single[0].StewardID == nil || *single[0].StewardID != playerID {
		return CollectTaxResponse{}, newAppError(http.StatusForbidden, "not_steward", "only this Market's Steward can collect tax")
	}

	pending := st.TaxCoinsPending
	if pending <= 0 {
		profile, pErr := loadPlayerProfile(ctx, tx, playerID)
		if pErr != nil {
			return CollectTaxResponse{}, pErr
		}
		return CollectTaxResponse{StructureID: structureID, CoinsCollected: 0, Player: profile}, nil
	}

	var coins int
	if err := tx.QueryRow(ctx, `SELECT coins FROM players WHERE id = $1`, playerID).Scan(&coins); err != nil {
		return CollectTaxResponse{}, fmt.Errorf("load steward coins: %w", err)
	}
	newCoins, ok := checkedCoinBalance(coins, pending)
	if !ok {
		return CollectTaxResponse{}, invalidTradeSize("tax collection would overflow coin balance")
	}
	if _, err := tx.Exec(ctx, `UPDATE structures SET tax_coins_pending = 0 WHERE id = $1`, structureID); err != nil {
		return CollectTaxResponse{}, fmt.Errorf("reset tax pending: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE players SET coins = $1 WHERE id = $2`, newCoins, playerID); err != nil {
		return CollectTaxResponse{}, fmt.Errorf("credit steward tax: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return CollectTaxResponse{}, fmt.Errorf("commit collect tax tx: %w", err)
	}
	profile, err := loadPlayerProfile(ctx, s.pool, playerID)
	if err != nil {
		return CollectTaxResponse{}, err
	}
	return CollectTaxResponse{StructureID: structureID, CoinsCollected: pending, Player: profile}, nil
}

// NPCSell sells batches of 10 resources to the Town Vendor, clamped to the daily till cap.
func (s *MarketService) NPCSell(ctx context.Context, playerID, structureID, resource string, batches int) (NPCTradeResponse, error) {
	resName, err := validateMarketResource(resource)
	if err != nil {
		return NPCTradeResponse{}, err
	}
	if batches <= 0 {
		return NPCTradeResponse{}, newAppError(http.StatusBadRequest, "invalid_batches", "batches must be at least 1")
	}
	if _, ok := checkedMulPositive(batches, NPCTradeBatchSize); !ok {
		return NPCTradeResponse{}, invalidTradeSize("batches is too large")
	}

	// Read the current balances once to handle empty inventory/till without
	// opening a write transaction. The transaction below relocks and rechecks
	// everything before any trade is persisted.
	var initialCoins int
	var initialResRaw []byte
	if err := s.pool.QueryRow(ctx, `SELECT coins, resources FROM players WHERE id = $1`, playerID).Scan(&initialCoins, &initialResRaw); err != nil {
		return NPCTradeResponse{}, fmt.Errorf("load player for npc sell: %w", err)
	}
	var initialRes domain.Resources
	if err := json.Unmarshal(initialResRaw, &initialRes); err != nil {
		return NPCTradeResponse{}, err
	}
	initialMinted, err := getDailyCoinMint(ctx, s.pool, playerID, "npc_sell")
	if err != nil {
		return NPCTradeResponse{}, err
	}
	econCfg, err := LoadEconomyConfig(ctx, s.pool)
	if err != nil {
		return NPCTradeResponse{}, err
	}
	if tb, tbErr := loadPlayerTechBonuses(ctx, s.pool, playerID, time.Now().UTC()); tbErr == nil {
		econCfg.NPCDailyTillCap += tb.NPCTillCapBonus
	}
	if initialCoins >= 0 && !initialRes.HasNegative() && initialMinted >= 0 &&
		econCfg.NPCSellRate > 0 && econCfg.NPCDailyTillCap >= 0 &&
		initialMinted <= econCfg.NPCDailyTillCap {
		available := getResourceAmount(initialRes, resName)
		tillRemaining := econCfg.NPCDailyTillCap - initialMinted
		if available/NPCTradeBatchSize == 0 || tillRemaining == 0 {
			if _, _, _, err := s.loadMarketAndCheckAccess(ctx, s.pool, playerID, structureID, false); err != nil {
				return NPCTradeResponse{}, err
			}
			profile, err := loadPlayerProfile(ctx, s.pool, playerID)
			if err != nil {
				return NPCTradeResponse{}, err
			}
			message := DiegeticTillEmptyMsg
			if tillRemaining > 0 {
				message = fmt.Sprintf("You need a full batch of %d %s to sell", NPCTradeBatchSize, resName)
			}
			return NPCTradeResponse{Resource: resName, TillRemaining: tillRemaining, Message: message, Player: profile}, nil
		}
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return NPCTradeResponse{}, fmt.Errorf("begin npc sell tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	st, _, _, err := s.loadMarketAndCheckAccess(ctx, tx, playerID, structureID, true)
	if err != nil {
		return NPCTradeResponse{}, err
	}
	econCfg, err = LoadEconomyConfig(ctx, tx)
	if err != nil {
		return NPCTradeResponse{}, err
	}
	nowNPC := time.Now().UTC()
	if tb, tbErr := loadPlayerTechBonuses(ctx, tx, playerID, nowNPC); tbErr == nil {
		econCfg.NPCDailyTillCap += tb.NPCTillCapBonus
	}
	if hotRes, hotRate, _ := ComputeMarketDailySpecials(st.ID, st.Level, MarketDayKey(nowNPC), econCfg.NPCSellRate); resName == hotRes {
		econCfg.NPCSellRate = hotRate
	}
	if econCfg.NPCSellRate <= 0 || econCfg.NPCDailyTillCap < 0 {
		return NPCTradeResponse{}, fmt.Errorf("invalid NPC sell economy config")
	}
	var coins int
	var resRaw []byte
	if err := tx.QueryRow(ctx, `SELECT coins, resources FROM players WHERE id = $1 FOR UPDATE`, playerID).Scan(&coins, &resRaw); err != nil {
		return NPCTradeResponse{}, fmt.Errorf("lock player for npc sell: %w", err)
	}
	if coins < 0 {
		return NPCTradeResponse{}, fmt.Errorf("invalid negative coin balance")
	}
	var res domain.Resources
	if err := json.Unmarshal(resRaw, &res); err != nil {
		return NPCTradeResponse{}, err
	}
	if res.HasNegative() {
		return NPCTradeResponse{}, fmt.Errorf("invalid negative resource balance")
	}
	mintedToday, err := getDailyCoinMint(ctx, tx, playerID, "npc_sell")
	if err != nil {
		return NPCTradeResponse{}, err
	}
	if mintedToday < 0 || mintedToday > econCfg.NPCDailyTillCap {
		return NPCTradeResponse{}, fmt.Errorf("invalid NPC daily mint balance")
	}

	// Clamp before deriving units and payout. This avoids both overflow and
	// charging for resources the player does not own when the till is small.
	available := getResourceAmount(res, resName)
	maxInventoryBatches := available / NPCTradeBatchSize
	if batches > maxInventoryBatches {
		batches = maxInventoryBatches
	}
	tillRemaining := econCfg.NPCDailyTillCap - mintedToday
	maxTillBatches := 0
	if tillRemaining > 0 {
		maxTillBatches = 1 + (tillRemaining-1)/econCfg.NPCSellRate
	}
	if batches > maxTillBatches {
		batches = maxTillBatches
	}
	if batches == 0 {
		profile, pErr := loadPlayerProfile(ctx, tx, playerID)
		if pErr != nil {
			return NPCTradeResponse{}, pErr
		}
		message := DiegeticTillEmptyMsg
		if tillRemaining > 0 && maxInventoryBatches == 0 {
			message = fmt.Sprintf("You need a full batch of %d %s to sell", NPCTradeBatchSize, resName)
		}
		if err := tx.Rollback(ctx); err != nil {
			return NPCTradeResponse{}, fmt.Errorf("finish empty npc sell tx: %w", err)
		}
		return NPCTradeResponse{
			Resource:      resName,
			UnitsTraded:   0,
			CoinsDelta:    0,
			TillRemaining: tillRemaining,
			Message:       message,
			Player:        profile,
		}, nil
	}

	units, ok := checkedMulPositive(batches, NPCTradeBatchSize)
	if !ok || units > available {
		return NPCTradeResponse{}, invalidTradeSize("trade size is invalid")
	}
	desiredPayout, ok := checkedMulPositive(batches, econCfg.NPCSellRate)
	if !ok {
		return NPCTradeResponse{}, invalidTradeSize("payout is too large")
	}
	coinsEarned := desiredPayout
	if coinsEarned > tillRemaining {
		coinsEarned = tillRemaining
	}
	if coinsEarned <= 0 {
		return NPCTradeResponse{}, fmt.Errorf("invalid non-positive NPC payout")
	}
	sellerKin, _ := loadPlayerKin(ctx, tx, playerID)
	halflingSellBonus := KinGranaryOrNPCBonusCoins(sellerKin)
	if buffs, _, bErr := loadPlayerActiveBuffs(ctx, tx, playerID, nil, time.Now().UTC()); bErr == nil && buffs.NPCSellBonusCoins > 0 {
		halflingSellBonus += buffs.NPCSellBonusCoins
	}
	newCoins, ok := checkedCoinBalance(coins, coinsEarned+halflingSellBonus)
	if !ok {
		return NPCTradeResponse{}, fmt.Errorf("NPC sell overflows coin balance")
	}
	newRes, ok := addResourceAmountChecked(res, resName, -units)
	if !ok {
		return NPCTradeResponse{}, invalidTradeSize("trade would create an invalid resource balance")
	}
	newResRaw, err := json.Marshal(newRes)
	if err != nil {
		return NPCTradeResponse{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE players SET resources = $1, coins = $2 WHERE id = $3`, newResRaw, newCoins, playerID); err != nil {
		return NPCTradeResponse{}, fmt.Errorf("update player npc sell: %w", err)
	}
	newMinted, ok := checkedAddNonNegative(mintedToday, coinsEarned)
	if !ok || newMinted > econCfg.NPCDailyTillCap || !fitsDatabaseInt(newMinted) {
		return NPCTradeResponse{}, invalidTradeSize("NPC sell overflows daily mint")
	}
	if err := addDailyCoinMint(ctx, tx, playerID, "npc_sell", coinsEarned); err != nil {
		return NPCTradeResponse{}, err
	}
	ref := fmt.Sprintf("market:%s", structureID)
	if err := recordCoinLedger(ctx, tx, playerID, coinsEarned, "npc_sell", &ref); err != nil {
		return NPCTradeResponse{}, err
	}
	if halflingSellBonus > 0 {
		if err := recordCoinLedger(ctx, tx, playerID, halflingSellBonus, "kin_halfling_trade", &ref); err != nil {
			return NPCTradeResponse{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return NPCTradeResponse{}, fmt.Errorf("commit npc sell tx: %w", err)
	}
	profile, err := loadPlayerProfile(ctx, s.pool, playerID)
	if err != nil {
		return NPCTradeResponse{}, err
	}
	tillAfter := tillRemaining - coinsEarned
	msg := ""
	if tillAfter == 0 {
		msg = DiegeticTillEmptyMsg
	} else if coinsEarned < desiredPayout {
		msg = fmt.Sprintf("The merchant paid their last %d Coins for today—more carts arrive at dawn", coinsEarned)
	}
	return NPCTradeResponse{
		Resource:      resName,
		UnitsTraded:   units,
		CoinsDelta:    coinsEarned,
		TillRemaining: tillAfter,
		Message:       msg,
		Player:        profile,
	}, nil
}

// NPCBuy buys batches of 10 resources from the Town Vendor, burning coins via the spread.
func (s *MarketService) NPCBuy(ctx context.Context, playerID, structureID, resource string, batches int) (NPCTradeResponse, error) {
	resName, err := validateMarketResource(resource)
	if err != nil {
		return NPCTradeResponse{}, err
	}
	if batches <= 0 {
		return NPCTradeResponse{}, newAppError(http.StatusBadRequest, "invalid_batches", "batches must be at least 1")
	}
	if _, ok := checkedMulPositive(batches, NPCTradeBatchSize); !ok {
		return NPCTradeResponse{}, invalidTradeSize("batches is too large")
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return NPCTradeResponse{}, fmt.Errorf("begin npc buy tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, _, _, err := s.loadMarketAndCheckAccess(ctx, tx, playerID, structureID, true); err != nil {
		return NPCTradeResponse{}, err
	}
	econCfg, err := LoadEconomyConfig(ctx, tx)
	if err != nil {
		return NPCTradeResponse{}, err
	}
	if econCfg.NPCBuyRate <= 0 || econCfg.NPCDailyTillCap < 0 {
		return NPCTradeResponse{}, fmt.Errorf("invalid NPC buy economy config")
	}
	var coins int
	var resRaw []byte
	if err := tx.QueryRow(ctx, `SELECT coins, resources FROM players WHERE id = $1 FOR UPDATE`, playerID).Scan(&coins, &resRaw); err != nil {
		return NPCTradeResponse{}, fmt.Errorf("lock player for npc buy: %w", err)
	}
	if coins < 0 {
		return NPCTradeResponse{}, fmt.Errorf("invalid negative coin balance")
	}
	var res domain.Resources
	if err := json.Unmarshal(resRaw, &res); err != nil {
		return NPCTradeResponse{}, err
	}
	if res.HasNegative() {
		return NPCTradeResponse{}, fmt.Errorf("invalid negative resource balance")
	}

	// Clamp to what the player can actually afford before deriving units/cost.
	maxAffordableBatches := coins / econCfg.NPCBuyRate
	if batches > maxAffordableBatches {
		batches = maxAffordableBatches
	}
	if batches == 0 {
		return NPCTradeResponse{}, newAppError(http.StatusBadRequest, "insufficient_coins", fmt.Sprintf("need %d Coins to buy one batch", econCfg.NPCBuyRate))
	}
	costCoins, ok := checkedMulPositive(batches, econCfg.NPCBuyRate)
	if !ok || costCoins > coins {
		return NPCTradeResponse{}, invalidTradeSize("trade cost is invalid")
	}
	units, ok := checkedMulPositive(batches, NPCTradeBatchSize)
	if !ok {
		return NPCTradeResponse{}, invalidTradeSize("trade size is too large")
	}
	if err := checkBackpackFits(ctx, tx, playerID, res, addResourceAmount(domain.Resources{}, resName, units), time.Now().UTC()); err != nil {
		return NPCTradeResponse{}, err
	}
	newRes, ok := addResourceAmountChecked(res, resName, units)
	if !ok {
		return NPCTradeResponse{}, invalidTradeSize("trade would overflow resource balance")
	}
	buyerKin, _ := loadPlayerKin(ctx, tx, playerID)
	halflingBuyBonus := KinGranaryOrNPCBonusCoins(buyerKin)
	if buffs, _, bErr := loadPlayerActiveBuffs(ctx, tx, playerID, nil, time.Now().UTC()); bErr == nil && buffs.NPCBuyDiscountCoins > 0 {
		disc := buffs.NPCBuyDiscountCoins
		if disc > costCoins-1 && costCoins > 1 {
			disc = costCoins - 1
		}
		halflingBuyBonus += disc
	}
	newCoins, ok := checkedCoinBalance(coins, -costCoins+halflingBuyBonus)
	if !ok {
		return NPCTradeResponse{}, invalidTradeSize("trade would create an invalid coin balance")
	}
	newResRaw, err := json.Marshal(newRes)
	if err != nil {
		return NPCTradeResponse{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE players SET coins = $1, resources = $2 WHERE id = $3`, newCoins, newResRaw, playerID); err != nil {
		return NPCTradeResponse{}, fmt.Errorf("update player npc buy: %w", err)
	}
	ref := fmt.Sprintf("market:%s", structureID)
	if err := recordCoinLedger(ctx, tx, playerID, -costCoins, "npc_buy", &ref); err != nil {
		return NPCTradeResponse{}, err
	}
	if halflingBuyBonus > 0 {
		if err := recordCoinLedger(ctx, tx, playerID, halflingBuyBonus, "kin_halfling_trade", &ref); err != nil {
			return NPCTradeResponse{}, err
		}
	}
	mintedToday, err := getDailyCoinMint(ctx, tx, playerID, "npc_sell")
	if err != nil {
		return NPCTradeResponse{}, err
	}
	tillRem := 0
	if mintedToday >= 0 && mintedToday < econCfg.NPCDailyTillCap {
		tillRem = econCfg.NPCDailyTillCap - mintedToday
	}

	if err := tx.Commit(ctx); err != nil {
		return NPCTradeResponse{}, fmt.Errorf("commit npc buy tx: %w", err)
	}
	profile, err := loadPlayerProfile(ctx, s.pool, playerID)
	if err != nil {
		return NPCTradeResponse{}, err
	}
	return NPCTradeResponse{
		Resource:      resName,
		UnitsTraded:   units,
		CoinsDelta:    -costCoins,
		TillRemaining: tillRem,
		Player:        profile,
	}, nil
}

// ExpireMarketListings marks overdue active listings expired and refunds escrowed resources to sellers.
func ExpireMarketListings(ctx context.Context, pool *pgxpool.Pool, now time.Time) (int, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin expire listings tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx, `
		SELECT id, seller_id::text, resource, qty, finding_claim_id::text
		FROM market_listings
		WHERE status = 'active' AND expires_at <= $1
		FOR UPDATE SKIP LOCKED
	`, now)
	if err != nil {
		return 0, fmt.Errorf("query expired listings: %w", err)
	}
	type expRow struct {
		id             int64
		sellerID       string
		resource       string
		qty            int
		findingClaimID *string
	}
	var expired []expRow
	sellerSet := make(map[string]struct{})
	for rows.Next() {
		var r expRow
		if err := rows.Scan(&r.id, &r.sellerID, &r.resource, &r.qty, &r.findingClaimID); err != nil {
			rows.Close()
			return 0, err
		}
		expired = append(expired, r)
		sellerSet[r.sellerID] = struct{}{}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if len(expired) == 0 {
		return 0, nil
	}

	// Lock sellers in deterministic order.
	sellerIDs := make([]string, 0, len(sellerSet))
	for id := range sellerSet {
		sellerIDs = append(sellerIDs, id)
	}
	sort.Strings(sellerIDs)

	refunds := make(map[string]domain.Resources, len(sellerIDs))
	for _, r := range expired {
		if r.resource == "relic" {
			if r.findingClaimID != nil && *r.findingClaimID != "" {
				if _, err := tx.Exec(ctx, `
					UPDATE finding_claims SET consumed_for = NULL, consumed_at = NULL
					WHERE id = $1 AND consumed_for = 'market_escrow'
				`, *r.findingClaimID); err != nil {
					return 0, fmt.Errorf("release expired relic %d: %w", r.id, err)
				}
			}
			continue
		}
		if r.qty <= 0 {
			return 0, fmt.Errorf("expired listing %d has invalid quantity", r.id)
		}
		if _, err := validateMarketResource(r.resource); err != nil {
			return 0, fmt.Errorf("expired listing %d has invalid resource: %w", r.id, err)
		}
		updated, ok := addResourceAmountChecked(refunds[r.sellerID], r.resource, r.qty)
		if !ok {
			return 0, fmt.Errorf("expired listing refunds overflow for seller %s", r.sellerID)
		}
		refunds[r.sellerID] = updated
	}
	for _, sid := range sellerIDs {
		var raw []byte
		if err := tx.QueryRow(ctx, `SELECT resources FROM players WHERE id = $1 FOR UPDATE`, sid).Scan(&raw); err != nil {
			return 0, fmt.Errorf("lock seller %s for expiry refund: %w", sid, err)
		}
		var res domain.Resources
		if err := json.Unmarshal(raw, &res); err != nil {
			return 0, err
		}
		if res.HasNegative() {
			return 0, fmt.Errorf("invalid negative resource balance for seller %s", sid)
		}
		updated, ok := addResourcesChecked(res, refunds[sid])
		if !ok {
			return 0, fmt.Errorf("expired listing refund overflows seller %s", sid)
		}
		newRaw, err := json.Marshal(updated)
		if err != nil {
			return 0, err
		}
		if _, err := tx.Exec(ctx, `UPDATE players SET resources = $1 WHERE id = $2`, newRaw, sid); err != nil {
			return 0, fmt.Errorf("refund expired listings for %s: %w", sid, err)
		}
	}

	expIDs := make([]int64, len(expired))
	for i, r := range expired {
		expIDs[i] = r.id
	}
	if _, err := tx.Exec(ctx, `UPDATE market_listings SET status = 'expired' WHERE id = ANY($1)`, expIDs); err != nil {
		return 0, fmt.Errorf("mark listings expired: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit expire listings tx: %w", err)
	}
	return len(expired), nil
}

// CreateRelicListing escrows an unconsumed ancient_ruin Relic claim on an active Market (requires currency_guilds).
func (s *MarketService) CreateRelicListing(ctx context.Context, playerID, structureID, findingClaimID string, priceCoins int) (CreateListingResponse, error) {
	if _, err := uuid.Parse(findingClaimID); err != nil {
		return CreateListingResponse{}, newAppError(http.StatusBadRequest, "invalid_claim_id", "finding_claim_id must be a UUID")
	}
	if priceCoins <= 0 || !fitsDatabaseInt(priceCoins) {
		return CreateListingResponse{}, newAppError(http.StatusBadRequest, "invalid_price", "price must be a positive integer")
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return CreateListingResponse{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, _, _, err := s.loadMarketAndCheckAccess(ctx, tx, playerID, structureID, true); err != nil {
		return CreateListingResponse{}, err
	}
	var hasTech bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM player_techs WHERE player_id = $1 AND tech_id = 'currency_guilds')`, playerID).Scan(&hasTech); err != nil {
		return CreateListingResponse{}, err
	}
	if !hasTech {
		return CreateListingResponse{}, newAppError(http.StatusForbidden, "tech_required", "research Currency & Guilds to trade Relics on Markets")
	}
	econCfg, err := LoadEconomyConfig(ctx, tx)
	if err != nil {
		return CreateListingResponse{}, err
	}

	var username string
	if err := tx.QueryRow(ctx, `SELECT username FROM players WHERE id = $1`, playerID).Scan(&username); err != nil {
		return CreateListingResponse{}, err
	}

	var kind, landmark, spriteKey string
	var consumedFor *string
	err = tx.QueryRow(ctx, `
		SELECT f.kind, f.title, COALESCE(f.sprite_key, 'relic_ancient_ruin_pedestal'), fc.consumed_for
		FROM finding_claims fc
		JOIN findings f ON f.id = fc.finding_id
		WHERE fc.id = $1 AND fc.player_id = $2
		FOR UPDATE OF fc
	`, findingClaimID, playerID).Scan(&kind, &landmark, &spriteKey, &consumedFor)
	if errors.Is(err, pgx.ErrNoRows) {
		return CreateListingResponse{}, newAppError(http.StatusNotFound, "relic_not_found", "Relic claim not found in your Vault")
	}
	if err != nil {
		return CreateListingResponse{}, err
	}
	if kind != "ancient_ruin" {
		return CreateListingResponse{}, newAppError(http.StatusBadRequest, "relic_not_tradeable", "only ancient ruin Relics can be traded on Markets")
	}
	if consumedFor != nil && *consumedFor != "" {
		return CreateListingResponse{}, newAppError(http.StatusConflict, "relic_unavailable", "Relic is already slotted, escrowed, or spent")
	}

	if _, err := tx.Exec(ctx, `
		UPDATE finding_claims SET consumed_for = 'market_escrow', consumed_at = now() WHERE id = $1
	`, findingClaimID); err != nil {
		return CreateListingResponse{}, err
	}
	relicTitle := FormatRelicTitle(spriteKey, landmark)
	expiresAt := time.Now().UTC().Add(time.Duration(econCfg.ListingTTLHours) * time.Hour)
	var listing domain.MarketListingDTO
	if err := tx.QueryRow(ctx, `
		INSERT INTO market_listings (structure_id, seller_id, resource, qty, price_coins, finding_claim_id, relic_title, relic_sprite_key, status, expires_at)
		VALUES ($1, $2, 'relic', 1, $3, $4, $5, $6, 'active', $7)
		RETURNING id, structure_id::text, seller_id::text, resource, qty, price_coins, finding_claim_id::text, COALESCE(relic_title, ''), COALESCE(relic_sprite_key, ''), status, expires_at, created_at
	`, structureID, playerID, priceCoins, findingClaimID, relicTitle, spriteKey, expiresAt).Scan(
		&listing.ID, &listing.StructureID, &listing.SellerID, &listing.Resource,
		&listing.Qty, &listing.PriceCoins, &listing.FindingClaimID,
		&listing.RelicTitle, &listing.RelicSpriteKey, &listing.Status,
		&listing.ExpiresAt, &listing.CreatedAt,
	); err != nil {
		return CreateListingResponse{}, err
	}
	listing.SellerUsername = username
	listing.IsMine = true

	if err := tx.Commit(ctx); err != nil {
		return CreateListingResponse{}, err
	}
	profile, err := loadPlayerProfile(ctx, s.pool, playerID)
	if err != nil {
		return CreateListingResponse{}, err
	}
	return CreateListingResponse{Listing: listing, Player: profile}, nil
}

// BrowseMarkets returns active P2P listings across all faction Markets (open to all players).
func (s *MarketService) BrowseMarkets(ctx context.Context, playerID string) ([]domain.RemoteMarketListingDTO, error) {
	var factionID string
	if err := s.pool.QueryRow(ctx, `SELECT faction_id::text FROM players WHERE id = $1`, playerID).Scan(&factionID); err != nil {
		return nil, err
	}

	rows, err := s.pool.Query(ctx, `
		SELECT ml.id, ml.structure_id::text, ml.seller_id::text, p.username,
		       ml.resource, ml.qty, ml.price_coins, ml.finding_claim_id::text,
		       COALESCE(ml.relic_title, ''), COALESCE(ml.relic_sprite_key, ''),
		       ml.status, ml.expires_at, ml.created_at, st.level
		FROM market_listings ml
		JOIN structures st ON st.id = ml.structure_id
		JOIN players p ON p.id = ml.seller_id
		WHERE st.faction_id = $1
		  AND st.status = 'active'
		  AND st.kind = 'market'
		  AND ml.status = 'active'
		  AND ml.expires_at > now()
		ORDER BY ml.created_at DESC
		LIMIT 50
	`, factionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []domain.RemoteMarketListingDTO{}
	for rows.Next() {
		var r domain.RemoteMarketListingDTO
		if err := rows.Scan(
			&r.ID, &r.StructureID, &r.SellerID, &r.SellerUsername,
			&r.Resource, &r.Qty, &r.PriceCoins, &r.FindingClaimID,
			&r.RelicTitle, &r.RelicSpriteKey,
			&r.Status, &r.ExpiresAt, &r.CreatedAt, &r.MarketLevel,
		); err != nil {
			return nil, err
		}
		r.IsMine = r.SellerID == playerID
		list = append(list, r)
	}
	return list, rows.Err()
}
