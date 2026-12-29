package service

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"net/http"
	"sort"
	"time"

	"civ-server/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	MaxActiveMarketBoosts = 2
	MarketBoostTaxPct     = 0.15
)

type marketBoostSpec struct {
	Kind        string
	Title       string
	Description string
	MinLevel    int
	BasePrice   int
	BaseMinutes int
	Buyable     bool
}

var marketBoostCatalog = []marketBoostSpec{
	{
		Kind:        "wayfarers_boots",
		Title:       "Wayfarer's Boots",
		Description: "+25% credited walk distance (speeds up Tech research & Expeditions)",
		MinLevel:    1,
		BasePrice:   25,
		BaseMinutes: 120,
		Buyable:     true,
	},
	{
		Kind:        "lucky_bait",
		Title:       "Lucky Angler's Bait",
		Description: "+2 Food per fish catch & doubled Golden Koi odds",
		MinLevel:    1,
		BasePrice:   20,
		BaseMinutes: 360,
		Buyable:     true,
	},
	{
		Kind:        "harvesters_tonic",
		Title:       "Harvester's Tonic",
		Description: "+35% yield on fixed natural resource nodes",
		MinLevel:    1,
		BasePrice:   30,
		BaseMinutes: 120,
		Buyable:     true,
	},
	{
		Kind:        "scholars_lantern",
		Title:       "Scholar's Lantern",
		Description: "+50% Science on Civic Study & first-hex discoveries",
		MinLevel:    2,
		BasePrice:   35,
		BaseMinutes: 180,
		Buyable:     true,
	},
	{
		Kind:        "couriers_satchel",
		Title:       "Courier's Satchel",
		Description: "+150 temporary Backpack cap & +10% Autopilot yield",
		MinLevel:    2,
		BasePrice:   20,
		BaseMinutes: 240,
		Buyable:     true,
	},
	{
		Kind:        "heralds_compass",
		Title:       "Herald's Compass",
		Description: "+30% Coins & Era on 3-Beacon Trails & Wandering Spawns",
		MinLevel:    3,
		BasePrice:   25,
		BaseMinutes: 120,
		Buyable:     true,
	},
	{
		Kind:        "mystery_draught",
		Title:       "Mystery Draught",
		Description: "Random brew from above, or rare Double Duration / Golden Hour!",
		MinLevel:    1,
		BasePrice:   20,
		BaseMinutes: 120,
		Buyable:     true,
	},
	{
		Kind:        "golden_hour",
		Title:       "Golden Hour Elixir",
		Description: "+25% walk distance, node harvest, Science & Trail/Wandering rewards",
		MinLevel:    1,
		BasePrice:   0,
		BaseMinutes: 120,
		Buyable:     false,
	},
}

func findMarketBoostSpec(kind string) (marketBoostSpec, bool) {
	for _, s := range marketBoostCatalog {
		if s.Kind == kind {
			return s, true
		}
	}
	return marketBoostSpec{}, false
}

// MarketDayStartUTC returns the most recent 06:00:00 CET (05:00:00 UTC) timestamp <= now.
func MarketDayStartUTC(now time.Time) time.Time {
	cet := now.In(relicResetZone)
	start := time.Date(cet.Year(), cet.Month(), cet.Day(), 6, 0, 0, 0, relicResetZone)
	if start.After(cet) {
		start = start.AddDate(0, 0, -1)
	}
	return start.UTC()
}

// MarketDayKey returns a YYYY-MM-DD key anchored to the 06:00 CET daily reset.
func MarketDayKey(now time.Time) string {
	return MarketDayStartUTC(now).In(relicResetZone).Format("2006-01-02")
}

// DailyBoostCapForMarketLevel returns how many Market Boosts a player may buy per 06:00 CET day.
func DailyBoostCapForMarketLevel(marketLevel int) int {
	if marketLevel >= 2 {
		return 3
	}
	return 2
}

// BoostPriceAndDuration applies Market Level discounts and duration bonuses.
func BoostPriceAndDuration(spec marketBoostSpec, marketLevel int) (priceCoins, durationMinutes int) {
	price := spec.BasePrice
	mins := spec.BaseMinutes
	if marketLevel >= 3 {
		price = int(math.Round(float64(price) * 0.80))
		mins = int(math.Round(float64(mins) * 1.25))
	} else if marketLevel == 2 {
		price = int(math.Round(float64(price) * 0.90))
	}
	if spec.BasePrice > 0 && price < 1 {
		price = 1
	}
	return price, mins
}

type marketBargainTpl struct {
	ID          string
	Title       string
	Description string
	Resource    string
	Qty         int
	PriceCoins  int
}

var marketBargainPool = []marketBargainTpl{
	{ID: "bargain_wood_20", Title: "Timber Bundle", Description: "20 Wood at a discount", Resource: "wood", Qty: 20, PriceCoins: 12},
	{ID: "bargain_stone_20", Title: "Quarry Bundle", Description: "20 Stone at a discount", Resource: "stone", Qty: 20, PriceCoins: 12},
	{ID: "bargain_food_20", Title: "Baker's Crate", Description: "20 Food at a discount", Resource: "food", Qty: 20, PriceCoins: 12},
	{ID: "bargain_sci_10", Title: "Scholar's Tome", Description: "10 Science scroll", Resource: "science", Qty: 10, PriceCoins: 35},
	{ID: "bargain_stone_30", Title: "Mason's Pallet", Description: "30 Stone bargain", Resource: "stone", Qty: 30, PriceCoins: 18},
	{ID: "bargain_wood_30", Title: "Carpenter's Stack", Description: "30 Wood bargain", Resource: "wood", Qty: 30, PriceCoins: 18},
}

func stableHashUint64(s string) uint64 {
	sum := sha256.Sum256([]byte(s))
	return binary.BigEndian.Uint64(sum[:8])
}

// ComputeMarketDailySpecials returns the deterministic daily Hot Demand and Special Offers for a Market.
func ComputeMarketDailySpecials(marketID string, marketLevel int, dayKey string, baseSellRate int) (hotResource string, hotRate int, offers []domain.MarketSpecialOfferDTO) {
	hotChoices := []string{"food", "wood", "stone"}
	hotResource = hotChoices[stableHashUint64(marketID+":"+dayKey+":hot")%uint64(len(hotChoices))]
	hotRate = int(math.Round(float64(baseSellRate) * 1.5))
	if hotRate <= baseSellRate {
		hotRate = baseSellRate + 1
	}

	numBargains := 1
	if marketLevel >= 3 {
		numBargains = 3
	} else if marketLevel == 2 {
		numBargains = 2
	}
	idxs := make([]int, len(marketBargainPool))
	for i := range idxs {
		idxs[i] = i
	}
	sort.Slice(idxs, func(i, j int) bool {
		hi := stableHashUint64(fmt.Sprintf("%s:%s:b:%d", marketID, dayKey, idxs[i]))
		hj := stableHashUint64(fmt.Sprintf("%s:%s:b:%d", marketID, dayKey, idxs[j]))
		return hi < hj
	})
	for i := 0; i < numBargains && i < len(idxs); i++ {
		tpl := marketBargainPool[idxs[i]]
		offers = append(offers, domain.MarketSpecialOfferDTO{
			OfferID:     tpl.ID,
			Kind:        "bargain",
			Title:       tpl.Title,
			Description: tpl.Description,
			PriceCoins:  tpl.PriceCoins,
			Resource:    tpl.Resource,
			Qty:         tpl.Qty,
			MinLevel:    1,
			Unlocked:    true,
		})
	}

	offers = append(offers, domain.MarketSpecialOfferDTO{
		OfferID:     "mystery_crate",
		Kind:        "mystery_crate",
		Title:       "Lucky Mystery Crate",
		Description: "Roll for supplies, Science, a free 2h Boost, or an unowned Ancient Ruin Relic!",
		PriceCoins:  25,
		MinLevel:    2,
		Unlocked:    marketLevel >= 2,
	})
	return hotResource, hotRate, offers
}

func loadPlayerActiveBoosts(ctx context.Context, q querier, playerID string, now time.Time) ([]domain.PlayerMarketBoostDTO, error) {
	rows, err := q.Query(ctx, `
		SELECT id::text, boost_kind, title, expires_at, created_at
		FROM player_market_boosts
		WHERE player_id = $1 AND expires_at > $2
		ORDER BY expires_at ASC
	`, playerID, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.PlayerMarketBoostDTO, 0)
	for rows.Next() {
		var b domain.PlayerMarketBoostDTO
		if err := rows.Scan(&b.ID, &b.Kind, &b.Title, &b.ExpiresAt, &b.CreatedAt); err != nil {
			return nil, err
		}
		if spec, ok := findMarketBoostSpec(b.Kind); ok {
			b.Description = spec.Description
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func applyMarketBoostsToBuffs(out *PlayerActiveBuffs, boosts []domain.PlayerMarketBoostDTO) {
	for _, b := range boosts {
		switch b.Kind {
		case "wayfarers_boots":
			out.WalkDistancePct += 25
		case "lucky_bait":
			out.FishingFoodBonus += 2
			out.FishingLuckyOdds = true
		case "harvesters_tonic":
			out.NodeHarvestPct += 35
		case "scholars_lantern":
			out.ScienceBoostPct += 50
		case "couriers_satchel":
			out.BackpackCapBonus += 150
			out.AutopilotYieldPct += 10
		case "heralds_compass":
			out.TrailWanderingEraPct += 30
		case "golden_hour":
			out.WalkDistancePct += 25
			out.NodeHarvestPct += 25
			out.ScienceBoostPct += 25
			out.TrailWanderingEraPct += 25
		}
	}
}

func countDailyBoostsUsed(ctx context.Context, q querier, playerID string, now time.Time) (int, error) {
	var used int
	err := q.QueryRow(ctx, `
		SELECT COUNT(*) FROM player_market_boosts
		WHERE player_id = $1 AND created_at >= $2
	`, playerID, MarketDayStartUTC(now)).Scan(&used)
	return used, err
}

// BuyMarketBoostResponse is returned after buying a timed personal buff at a Market.
type BuyMarketBoostResponse struct {
	Boost     domain.PlayerMarketBoostDTO `json:"boost"`
	TaxPaid   int                         `json:"tax_paid"`
	PricePaid int                         `json:"price_paid"`
	Message   string                      `json:"message"`
	Player    domain.PlayerProfile        `json:"player"`
}

// BuyMarketBoost purchases a timed personal buff at an active Market (k <= 1).
func (s *MarketService) BuyMarketBoost(ctx context.Context, playerID, structureID, boostKind string) (BuyMarketBoostResponse, error) {
	spec, ok := findMarketBoostSpec(boostKind)
	if !ok || !spec.Buyable {
		return BuyMarketBoostResponse{}, newAppError(http.StatusBadRequest, "invalid_boost", "unknown Market boost")
	}
	now := time.Now().UTC()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return BuyMarketBoostResponse{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	st, _, _, err := s.loadMarketAndCheckAccess(ctx, tx, playerID, structureID, true)
	if err != nil {
		return BuyMarketBoostResponse{}, err
	}
	if st.Level < spec.MinLevel {
		return BuyMarketBoostResponse{}, newAppError(http.StatusForbidden, "market_level_required", fmt.Sprintf("upgrade this Market to Lv.%d to unlock %s", spec.MinLevel, spec.Title))
	}

	var coins int
	if err := tx.QueryRow(ctx, `SELECT coins FROM players WHERE id = $1 FOR UPDATE`, playerID).Scan(&coins); err != nil {
		return BuyMarketBoostResponse{}, err
	}

	usedToday, err := countDailyBoostsUsed(ctx, tx, playerID, now)
	if err != nil {
		return BuyMarketBoostResponse{}, err
	}
	dailyCap := DailyBoostCapForMarketLevel(st.Level)
	var boostDurPct int
	if tb, tbErr := loadPlayerTechBonuses(ctx, tx, playerID, now); tbErr == nil {
		dailyCap += tb.ForesterBoostCapBonus
		boostDurPct = tb.AlchemistBoostDurationPct
	}
	if usedToday >= dailyCap {
		return BuyMarketBoostResponse{}, newAppError(http.StatusConflict, "daily_boost_limit", fmt.Sprintf("you already bought %d/%d boosts today (resets 06:00 CET)", usedToday, dailyCap))
	}

	active, err := loadPlayerActiveBoosts(ctx, tx, playerID, now)
	if err != nil {
		return BuyMarketBoostResponse{}, err
	}
	if len(active) >= MaxActiveMarketBoosts {
		return BuyMarketBoostResponse{}, newAppError(http.StatusConflict, "boost_slots_full", fmt.Sprintf("max %d Market boosts active at once", MaxActiveMarketBoosts))
	}

	resolvedSpec := spec
	price, mins := BoostPriceAndDuration(spec, st.Level)
	msg := fmt.Sprintf("Activated %s for %dm!", spec.Title, mins)
	if spec.Kind == "mystery_draught" {
		rng := rand.New(rand.NewSource(time.Now().UnixNano()))
		roll := rng.Intn(100)
		if roll >= 90 {
			resolvedSpec, _ = findMarketBoostSpec("golden_hour")
			mins = 120
			if st.Level >= 3 {
				mins = 150
			}
			msg = "Jackpot! Mystery Draught turned into Golden Hour Elixir!"
		} else {
			pool := []string{"wayfarers_boots", "lucky_bait", "harvesters_tonic", "scholars_lantern", "couriers_satchel", "heralds_compass"}
			pick := pool[rng.Intn(len(pool))]
			resolvedSpec, _ = findMarketBoostSpec(pick)
			_, mins = BoostPriceAndDuration(resolvedSpec, st.Level)
			if roll >= 75 {
				mins *= 2
				msg = fmt.Sprintf("Lucky brew! Double-duration %s (%dm)!", resolvedSpec.Title, mins)
			} else {
				msg = fmt.Sprintf("Mystery Draught brewed %s (%dm)!", resolvedSpec.Title, mins)
			}
		}
	}
	for _, a := range active {
		if a.Kind == resolvedSpec.Kind {
			return BuyMarketBoostResponse{}, newAppError(http.StatusConflict, "boost_already_active", fmt.Sprintf("%s is already active", resolvedSpec.Title))
		}
	}
	if coins < price {
		return BuyMarketBoostResponse{}, newAppError(http.StatusBadRequest, "insufficient_coins", fmt.Sprintf("need %d Coins for %s", price, spec.Title))
	}

	tax := ComputeMarketTax(price, MarketBoostTaxPct)
	newCoins, ok := checkedCoinBalance(coins, -price)
	if !ok {
		return BuyMarketBoostResponse{}, invalidTradeSize("invalid coin balance")
	}
	if _, err := tx.Exec(ctx, `UPDATE players SET coins = $1 WHERE id = $2`, newCoins, playerID); err != nil {
		return BuyMarketBoostResponse{}, err
	}
	if tax > 0 {
		if _, err := tx.Exec(ctx, `UPDATE structures SET tax_coins_pending = tax_coins_pending + $1 WHERE id = $2`, tax, st.ID); err != nil {
			return BuyMarketBoostResponse{}, err
		}
	}
	ref := fmt.Sprintf("market:%s:boost:%s", st.ID, resolvedSpec.Kind)
	if err := recordCoinLedger(ctx, tx, playerID, -price, "market_boost", &ref); err != nil {
		return BuyMarketBoostResponse{}, err
	}

	if boostDurPct > 0 {
		mins = applyPctBonus(mins, boostDurPct)
		msg = fmt.Sprintf("Activated %s for %dm!", resolvedSpec.Title, mins)
	}
	expiresAt := now.Add(time.Duration(mins) * time.Minute)
	var boost domain.PlayerMarketBoostDTO
	if err := tx.QueryRow(ctx, `
		INSERT INTO player_market_boosts (player_id, boost_kind, title, market_id, expires_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id::text, boost_kind, title, expires_at, created_at
	`, playerID, resolvedSpec.Kind, resolvedSpec.Title, st.ID, expiresAt, now).Scan(
		&boost.ID, &boost.Kind, &boost.Title, &boost.ExpiresAt, &boost.CreatedAt,
	); err != nil {
		return BuyMarketBoostResponse{}, err
	}
	boost.Description = resolvedSpec.Description

	if err := tx.Commit(ctx); err != nil {
		return BuyMarketBoostResponse{}, err
	}
	profile, err := loadPlayerProfile(ctx, s.pool, playerID)
	if err != nil {
		return BuyMarketBoostResponse{}, err
	}
	return BuyMarketBoostResponse{
		Boost:     boost,
		TaxPaid:   tax,
		PricePaid: price,
		Message:   msg,
		Player:    profile,
	}, nil
}

// ClaimMarketSpecialResponse is returned after buying a Daily Bargain or Lucky Mystery Crate.
type ClaimMarketSpecialResponse struct {
	OfferID         string               `json:"offer_id"`
	Summary         string               `json:"summary"`
	ResourcesGained domain.Resources     `json:"resources_gained"`
	CoinsPaid       int                  `json:"coins_paid"`
	CoinsBonus      int                  `json:"coins_bonus,omitempty"`
	RelicTitle      string               `json:"relic_title,omitempty"`
	BoostGranted    string               `json:"boost_granted,omitempty"`
	Player          domain.PlayerProfile `json:"player"`
}

// ClaimMarketSpecial purchases a per-Market daily bargain or Lv.2+ Lucky Mystery Crate (1x/player/day).
func (s *MarketService) ClaimMarketSpecial(ctx context.Context, playerID, structureID, offerID string) (ClaimMarketSpecialResponse, error) {
	now := time.Now().UTC()
	dayKey := MarketDayKey(now)
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ClaimMarketSpecialResponse{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	st, _, _, err := s.loadMarketAndCheckAccess(ctx, tx, playerID, structureID, true)
	if err != nil {
		return ClaimMarketSpecialResponse{}, err
	}
	econCfg, err := LoadEconomyConfig(ctx, tx)
	if err != nil {
		return ClaimMarketSpecialResponse{}, err
	}
	_, _, offers := ComputeMarketDailySpecials(st.ID, st.Level, dayKey, econCfg.NPCSellRate)
	var chosen *domain.MarketSpecialOfferDTO
	for i := range offers {
		if offers[i].OfferID == offerID {
			chosen = &offers[i]
			break
		}
	}
	if chosen == nil {
		return ClaimMarketSpecialResponse{}, newAppError(http.StatusNotFound, "special_not_found", "that daily offer is not available today at this Market")
	}
	if !chosen.Unlocked {
		return ClaimMarketSpecialResponse{}, newAppError(http.StatusForbidden, "market_level_required", fmt.Sprintf("upgrade this Market to Lv.%d to unlock %s", chosen.MinLevel, chosen.Title))
	}

	var coins int
	var resRaw []byte
	if err := tx.QueryRow(ctx, `SELECT coins, resources FROM players WHERE id = $1 FOR UPDATE`, playerID).Scan(&coins, &resRaw); err != nil {
		return ClaimMarketSpecialResponse{}, err
	}
	if coins < chosen.PriceCoins {
		return ClaimMarketSpecialResponse{}, newAppError(http.StatusBadRequest, "insufficient_coins", fmt.Sprintf("need %d Coins for %s", chosen.PriceCoins, chosen.Title))
	}

	tag, err := tx.Exec(ctx, `
		INSERT INTO market_daily_claims (player_id, market_id, day_key, offer_id, claimed_at)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT DO NOTHING
	`, playerID, st.ID, dayKey, offerID, now)
	if err != nil {
		return ClaimMarketSpecialResponse{}, err
	}
	if tag.RowsAffected() == 0 {
		return ClaimMarketSpecialResponse{}, newAppError(http.StatusConflict, "already_claimed_today", "you already claimed this offer today at this Market")
	}

	var res domain.Resources
	if err := json.Unmarshal(resRaw, &res); err != nil {
		return ClaimMarketSpecialResponse{}, err
	}
	gainRes := domain.Resources{}
	bonusCoins := 0
	summary := ""
	relicTitle := ""
	boostGranted := ""

	if chosen.Kind == "bargain" {
		gainRes = addResourceAmount(gainRes, chosen.Resource, chosen.Qty)
		if err := checkBackpackFits(ctx, tx, playerID, res, gainRes, now); err != nil {
			return ClaimMarketSpecialResponse{}, err
		}
		summary = fmt.Sprintf("Bought %s (%d %s)!", chosen.Title, chosen.Qty, chosen.Resource)
	} else {
		// Lucky Mystery Crate roll.
		rng := rand.New(rand.NewSource(time.Now().UnixNano()))
		roll := rng.Intn(100)
		switch {
		case roll < 45:
			gainRes = domain.Resources{Wood: 20, Stone: 15, Food: 15}
			summary = "Mystery Crate held a Supply Bundle (+20W, +15S, +15F)!"
		case roll < 70:
			gainRes = domain.Resources{Science: 12}
			summary = "Mystery Crate held Scholar's Notes (+12 Science)!"
		case roll < 85:
			pool := []string{"wayfarers_boots", "lucky_bait", "harvesters_tonic", "scholars_lantern", "couriers_satchel"}
			pick := pool[rng.Intn(len(pool))]
			bSpec, _ := findMarketBoostSpec(pick)
			if _, err := tx.Exec(ctx, `
				INSERT INTO player_market_boosts (player_id, boost_kind, title, market_id, expires_at, created_at)
				VALUES ($1, $2, $3, $4, $5, $6)
			`, playerID, bSpec.Kind, bSpec.Title, st.ID, now.Add(2*time.Hour), now); err != nil {
				return ClaimMarketSpecialResponse{}, err
			}
			boostGranted = bSpec.Title
			summary = fmt.Sprintf("Mystery Crate granted a free 2h %s!", bSpec.Title)
		default:
			var findingID, fTitle string
			fErr := tx.QueryRow(ctx, `
				SELECT f.id::text, f.title
				FROM findings f
				WHERE f.kind = 'ancient_ruin'
				  AND NOT EXISTS (SELECT 1 FROM finding_claims fc WHERE fc.player_id = $1 AND fc.finding_id = f.id)
				ORDER BY random()
				LIMIT 1
			`, playerID).Scan(&findingID, &fTitle)
			if fErr == nil && findingID != "" {
				if _, err := tx.Exec(ctx, `
					INSERT INTO finding_claims (finding_id, player_id, claimed_at)
					VALUES ($1, $2, $3)
					ON CONFLICT DO NOTHING
				`, findingID, playerID, now); err == nil {
					relicTitle = fTitle
					summary = fmt.Sprintf("JACKPOT! Mystery Crate revealed an Ancient Ruin Relic: %s!", fTitle)
				}
			}
			if relicTitle == "" {
				gainRes = domain.Resources{Science: 30}
				bonusCoins = 15
				summary = "JACKPOT! Mystery Crate held a Royal Cache (+30 Science, +15 Coins)!"
			}
		}
	}

	tax := ComputeMarketTax(chosen.PriceCoins, MarketBoostTaxPct)
	newCoins := coins - chosen.PriceCoins + bonusCoins
	newRes := res.Add(gainRes)
	newResRaw, _ := json.Marshal(newRes)
	if _, err := tx.Exec(ctx, `UPDATE players SET coins = $1, resources = $2 WHERE id = $3`, newCoins, newResRaw, playerID); err != nil {
		return ClaimMarketSpecialResponse{}, err
	}
	if tax > 0 {
		if _, err := tx.Exec(ctx, `UPDATE structures SET tax_coins_pending = tax_coins_pending + $1 WHERE id = $2`, tax, st.ID); err != nil {
			return ClaimMarketSpecialResponse{}, err
		}
	}
	ref := fmt.Sprintf("market:%s:special:%s", st.ID, offerID)
	if err := recordCoinLedger(ctx, tx, playerID, -chosen.PriceCoins+bonusCoins, "market_special", &ref); err != nil {
		return ClaimMarketSpecialResponse{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ClaimMarketSpecialResponse{}, err
	}
	profile, err := loadPlayerProfile(ctx, s.pool, playerID)
	if err != nil {
		return ClaimMarketSpecialResponse{}, err
	}
	return ClaimMarketSpecialResponse{
		OfferID:         offerID,
		Summary:         summary,
		ResourcesGained: gainRes,
		CoinsPaid:       chosen.PriceCoins,
		CoinsBonus:      bonusCoins,
		RelicTitle:      relicTitle,
		BoostGranted:    boostGranted,
		Player:          profile,
	}, nil
}

// BuyOrderResponse is returned after creating, fulfilling, or cancelling a Wanted Buy Order.
type BuyOrderResponse struct {
	Order   domain.MarketBuyOrderDTO `json:"order"`
	TaxPaid int                      `json:"tax_paid,omitempty"`
	Player  domain.PlayerProfile     `json:"player"`
}

// CreateBuyOrder escrows Coins and posts a faction-wide Wanted Buy Order (72h TTL).
func (s *MarketService) CreateBuyOrder(ctx context.Context, playerID, structureID, resource string, qty, priceCoins int) (BuyOrderResponse, error) {
	resName, err := validateMarketResource(resource)
	if err != nil {
		return BuyOrderResponse{}, err
	}
	if qty <= 0 || !fitsDatabaseInt(qty) {
		return BuyOrderResponse{}, newAppError(http.StatusBadRequest, "invalid_qty", "quantity must be positive")
	}
	if priceCoins <= 0 || !fitsDatabaseInt(priceCoins) {
		return BuyOrderResponse{}, newAppError(http.StatusBadRequest, "invalid_price", "price must be positive")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return BuyOrderResponse{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	st, factionID, _, err := s.loadMarketAndCheckAccess(ctx, tx, playerID, structureID, true)
	if err != nil {
		return BuyOrderResponse{}, err
	}
	econCfg, err := LoadEconomyConfig(ctx, tx)
	if err != nil {
		return BuyOrderResponse{}, err
	}
	var username string
	var coins int
	if err := tx.QueryRow(ctx, `SELECT username, coins FROM players WHERE id = $1 FOR UPDATE`, playerID).Scan(&username, &coins); err != nil {
		return BuyOrderResponse{}, err
	}
	if coins < priceCoins {
		return BuyOrderResponse{}, newAppError(http.StatusBadRequest, "insufficient_coins", "not enough Coins to escrow this buy order")
	}
	if _, err := tx.Exec(ctx, `UPDATE players SET coins = coins - $1 WHERE id = $2`, priceCoins, playerID); err != nil {
		return BuyOrderResponse{}, err
	}
	expiresAt := time.Now().UTC().Add(time.Duration(econCfg.ListingTTLHours) * time.Hour)
	var order domain.MarketBuyOrderDTO
	if err := tx.QueryRow(ctx, `
		INSERT INTO market_buy_orders (structure_id, faction_id, buyer_id, resource, qty, price_coins, status, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, 'active', $7)
		RETURNING id, structure_id::text, buyer_id::text, resource, qty, price_coins, status, expires_at, created_at
	`, st.ID, factionID, playerID, resName, qty, priceCoins, expiresAt).Scan(
		&order.ID, &order.StructureID, &order.BuyerID, &order.Resource,
		&order.Qty, &order.PriceCoins, &order.Status, &order.ExpiresAt, &order.CreatedAt,
	); err != nil {
		return BuyOrderResponse{}, err
	}
	order.BuyerUsername = username
	order.IsMine = true
	ref := fmt.Sprintf("order:%d", order.ID)
	if err := recordCoinLedger(ctx, tx, playerID, -priceCoins, "buy_order_escrow", &ref); err != nil {
		return BuyOrderResponse{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return BuyOrderResponse{}, err
	}
	profile, err := loadPlayerProfile(ctx, s.pool, playerID)
	if err != nil {
		return BuyOrderResponse{}, err
	}
	return BuyOrderResponse{Order: order, Player: profile}, nil
}

// FulfillBuyOrder delivers the requested resource from any active same-faction Market and pays the seller.
func (s *MarketService) FulfillBuyOrder(ctx context.Context, sellerID, structureID string, orderID int64) (BuyOrderResponse, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return BuyOrderResponse{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	st, factionID, _, err := s.loadMarketAndCheckAccess(ctx, tx, sellerID, structureID, true)
	if err != nil {
		return BuyOrderResponse{}, err
	}
	econCfg, err := LoadEconomyConfig(ctx, tx)
	if err != nil {
		return BuyOrderResponse{}, err
	}
	var order domain.MarketBuyOrderDTO
	err = tx.QueryRow(ctx, `
		SELECT o.id, o.structure_id::text, o.buyer_id::text, p.username,
		       o.resource, o.qty, o.price_coins, o.status, o.expires_at, o.created_at
		FROM market_buy_orders o
		JOIN players p ON p.id = o.buyer_id
		WHERE o.id = $1 AND o.faction_id = $2
		FOR UPDATE OF o
	`, orderID, factionID).Scan(
		&order.ID, &order.StructureID, &order.BuyerID, &order.BuyerUsername,
		&order.Resource, &order.Qty, &order.PriceCoins, &order.Status, &order.ExpiresAt, &order.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return BuyOrderResponse{}, newAppError(http.StatusNotFound, "order_not_found", "buy order not found")
		}
		return BuyOrderResponse{}, err
	}
	if order.Status != "active" || !order.ExpiresAt.After(time.Now().UTC()) {
		return BuyOrderResponse{}, newAppError(http.StatusConflict, "order_unavailable", "buy order is no longer active")
	}
	if order.BuyerID == sellerID {
		return BuyOrderResponse{}, newAppError(http.StatusBadRequest, "cannot_fulfill_own_order", "cancel your own order instead")
	}

	// Lock seller and buyer deterministically.
	ids := []string{sellerID, order.BuyerID}
	sort.Strings(ids)
	type lockedP struct {
		coins int
		res   domain.Resources
	}
	locked := make(map[string]lockedP, 2)
	for _, pid := range ids {
		var lp lockedP
		var raw []byte
		if err := tx.QueryRow(ctx, `SELECT coins, resources FROM players WHERE id = $1 FOR UPDATE`, pid).Scan(&lp.coins, &raw); err != nil {
			return BuyOrderResponse{}, err
		}
		if err := json.Unmarshal(raw, &lp.res); err != nil {
			return BuyOrderResponse{}, err
		}
		locked[pid] = lp
	}
	seller := locked[sellerID]
	buyer := locked[order.BuyerID]
	if getResourceAmount(seller.res, order.Resource) < order.Qty {
		return BuyOrderResponse{}, newAppError(http.StatusBadRequest, "insufficient_resources", fmt.Sprintf("need %d %s to fulfill this order", order.Qty, order.Resource))
	}

	tax := ComputeMarketTax(order.PriceCoins, econCfg.MarketTaxPct)
	sellerGain := order.PriceCoins - tax
	sellerRes, ok := addResourceAmountChecked(seller.res, order.Resource, -order.Qty)
	if !ok {
		return BuyOrderResponse{}, invalidTradeSize("invalid seller resource balance")
	}
	buyerRes, ok := addResourceAmountChecked(buyer.res, order.Resource, order.Qty)
	if !ok {
		return BuyOrderResponse{}, invalidTradeSize("invalid buyer resource balance")
	}
	sRaw, _ := json.Marshal(sellerRes)
	bRaw, _ := json.Marshal(buyerRes)
	if _, err := tx.Exec(ctx, `UPDATE players SET resources = $1, coins = coins + $2 WHERE id = $3`, sRaw, sellerGain, sellerID); err != nil {
		return BuyOrderResponse{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE players SET resources = $1 WHERE id = $2`, bRaw, order.BuyerID); err != nil {
		return BuyOrderResponse{}, err
	}
	if tax > 0 {
		if _, err := tx.Exec(ctx, `UPDATE structures SET tax_coins_pending = tax_coins_pending + $1 WHERE id = $2`, tax, st.ID); err != nil {
			return BuyOrderResponse{}, err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE market_buy_orders SET status = 'fulfilled', fulfilled_by = $1 WHERE id = $2`, sellerID, order.ID); err != nil {
		return BuyOrderResponse{}, err
	}
	ref := fmt.Sprintf("order:%d", order.ID)
	if err := recordCoinLedger(ctx, tx, sellerID, sellerGain, "buy_order_sell", &ref); err != nil {
		return BuyOrderResponse{}, err
	}
	order.Status = "fulfilled"
	if err := tx.Commit(ctx); err != nil {
		return BuyOrderResponse{}, err
	}
	profile, err := loadPlayerProfile(ctx, s.pool, sellerID)
	if err != nil {
		return BuyOrderResponse{}, err
	}
	return BuyOrderResponse{Order: order, TaxPaid: tax, Player: profile}, nil
}

// CancelBuyOrder cancels the caller's own active buy order from any active faction Market and refunds 100% escrow.
func (s *MarketService) CancelBuyOrder(ctx context.Context, buyerID, structureID string, orderID int64) (BuyOrderResponse, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return BuyOrderResponse{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	_, factionID, _, err := s.loadMarketAndCheckAccess(ctx, tx, buyerID, structureID, true)
	if err != nil {
		return BuyOrderResponse{}, err
	}
	var order domain.MarketBuyOrderDTO
	err = tx.QueryRow(ctx, `
		SELECT o.id, o.structure_id::text, o.buyer_id::text, p.username,
		       o.resource, o.qty, o.price_coins, o.status, o.expires_at, o.created_at
		FROM market_buy_orders o
		JOIN players p ON p.id = o.buyer_id
		WHERE o.id = $1 AND o.faction_id = $2
		FOR UPDATE OF o
	`, orderID, factionID).Scan(
		&order.ID, &order.StructureID, &order.BuyerID, &order.BuyerUsername,
		&order.Resource, &order.Qty, &order.PriceCoins, &order.Status, &order.ExpiresAt, &order.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return BuyOrderResponse{}, newAppError(http.StatusNotFound, "order_not_found", "buy order not found")
		}
		return BuyOrderResponse{}, err
	}
	if order.BuyerID != buyerID {
		return BuyOrderResponse{}, newAppError(http.StatusForbidden, "not_order_owner", "you can only cancel your own buy order")
	}
	if order.Status != "active" {
		return BuyOrderResponse{}, newAppError(http.StatusConflict, "order_unavailable", "buy order is no longer active")
	}
	if _, err := tx.Exec(ctx, `UPDATE players SET coins = coins + $1 WHERE id = $2`, order.PriceCoins, buyerID); err != nil {
		return BuyOrderResponse{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE market_buy_orders SET status = 'cancelled' WHERE id = $1`, order.ID); err != nil {
		return BuyOrderResponse{}, err
	}
	ref := fmt.Sprintf("order:%d", order.ID)
	if err := recordCoinLedger(ctx, tx, buyerID, order.PriceCoins, "buy_order_refund", &ref); err != nil {
		return BuyOrderResponse{}, err
	}
	order.Status = "cancelled"
	order.IsMine = true
	if err := tx.Commit(ctx); err != nil {
		return BuyOrderResponse{}, err
	}
	profile, err := loadPlayerProfile(ctx, s.pool, buyerID)
	if err != nil {
		return BuyOrderResponse{}, err
	}
	return BuyOrderResponse{Order: order, Player: profile}, nil
}

// ExpireMarketBuyOrders refunds escrowed Coins for expired active buy orders.
func ExpireMarketBuyOrders(ctx context.Context, pool *pgxpool.Pool, now time.Time) (int, error) {
	if pool == nil {
		return 0, nil
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx, `
		SELECT id, buyer_id::text, price_coins
		FROM market_buy_orders
		WHERE status = 'active' AND expires_at <= $1
		FOR UPDATE
	`, now)
	if err != nil {
		return 0, err
	}
	type expRow struct {
		id      int64
		buyerID string
		coins   int
	}
	var expired []expRow
	for rows.Next() {
		var r expRow
		if err := rows.Scan(&r.id, &r.buyerID, &r.coins); err != nil {
			rows.Close()
			return 0, err
		}
		expired = append(expired, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	for _, r := range expired {
		if _, err := tx.Exec(ctx, `UPDATE players SET coins = coins + $1 WHERE id = $2`, r.coins, r.buyerID); err != nil {
			return 0, err
		}
		if _, err := tx.Exec(ctx, `UPDATE market_buy_orders SET status = 'expired' WHERE id = $1`, r.id); err != nil {
			return 0, err
		}
		ref := fmt.Sprintf("order:%d", r.id)
		if err := recordCoinLedger(ctx, tx, r.buyerID, r.coins, "buy_order_expired", &ref); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return len(expired), nil
}
