package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"time"

	"civ-server/internal/domain"
	"civ-server/internal/geo"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	HomePlaceMaxRingK   = 2
	HomePlaceMaxMeters  = 150.0
	RelocateMaxRingK    = 2
	DemolishRefundRatio = 0.25
	SaleBuyoutRatio     = 0.50
)

// CancelBlueprintResponse is returned after cancelling an unfinished blueprint with 100% refunds.
type CancelBlueprintResponse struct {
	StructureID string               `json:"structure_id"`
	H3Index     string               `json:"h3_index"`
	Refunded    domain.Resources     `json:"refunded"`
	Player      domain.PlayerProfile `json:"player"`
}

// DemolishStructureResponse is returned after demolishing a sole-funded active structure for a 25% refund.
type DemolishStructureResponse struct {
	StructureID     string               `json:"structure_id"`
	H3Index         string               `json:"h3_index"`
	ResourcesRefund domain.Resources     `json:"resources_refund"`
	CoinsRefund     int                  `json:"coins_refund"`
	RelicsReturned  int                  `json:"relics_returned,omitempty"`
	Player          domain.PlayerProfile `json:"player"`
}

// BuyStructureResponse is returned after buying a listed sole-funded active structure.
type BuyStructureResponse struct {
	Structure domain.StructureDTO  `json:"structure"`
	PaidRes   domain.Resources     `json:"paid_resources"`
	PaidCoins int                  `json:"paid_coins"`
	Player    domain.PlayerProfile `json:"player"`
}

// RelocateStructureResponse is returned after moving a sole-funded active structure within k <= 2.
type RelocateStructureResponse struct {
	Structure domain.StructureDTO  `json:"structure"`
	FeeCoins  int                  `json:"fee_coins"`
	Player    domain.PlayerProfile `json:"player"`
}

// IsWithinHomePlacementRange returns true when targetH3 is within k <= 2 rings OR <= 150 m of GPS.
func IsWithinHomePlacementRange(
	gpsH3 string,
	gpsLat, gpsLon float64,
	targetH3 string,
	targetCenter domain.LatLng,
) bool {
	if gpsH3 != "" && targetH3 != "" {
		if d, err := geo.GridDistance(gpsH3, targetH3); err == nil && d <= HomePlaceMaxRingK {
			return true
		}
	}
	return geo.HaversineMeters(gpsLat, gpsLon, targetCenter.Lat, targetCenter.Lon) <= HomePlaceMaxMeters
}

// ComputeDemolishRefund computes the 25% refund on demolishing a sole-funded active structure.
func ComputeDemolishRefund(cost domain.Resources, kind string, charterCoins int) (domain.Resources, int) {
	res := domain.Resources{
		Food:  int(float64(cost.Food) * DemolishRefundRatio),
		Wood:  int(float64(cost.Wood) * DemolishRefundRatio),
		Stone: int(float64(cost.Stone) * DemolishRefundRatio),
	}
	coins := 0
	if kind == "market" && charterCoins > 0 {
		coins = int(float64(charterCoins) * DemolishRefundRatio)
	}
	return res, coins
}

// ComputeSaleBuyout computes the 50% buyout price for listing a sole-funded active structure for sale.
func ComputeSaleBuyout(cost domain.Resources, kind string, charterCoins int) (domain.Resources, int) {
	res := domain.Resources{
		Food:  int(float64(cost.Food) * SaleBuyoutRatio),
		Wood:  int(float64(cost.Wood) * SaleBuyoutRatio),
		Stone: int(float64(cost.Stone) * SaleBuyoutRatio),
	}
	coins := 0
	if kind == "market" && charterCoins > 0 {
		coins = int(float64(charterCoins) * SaleBuyoutRatio)
	}
	return res, coins
}

func recomputeSoleFunded(ctx context.Context, q querier, structureID, kind string) (bool, error) {
	if kind == "hut" {
		if _, err := q.Exec(ctx, `UPDATE structures SET sole_funded = TRUE WHERE id = $1`, structureID); err != nil {
			return false, err
		}
		return true, nil
	}
	var distinctContributors int
	if err := q.QueryRow(ctx, `
		SELECT COUNT(DISTINCT player_id)
		FROM structure_shares
		WHERE structure_id = $1 AND (wood + stone + food) > 0
	`, structureID).Scan(&distinctContributors); err != nil {
		return false, fmt.Errorf("count structure contributors: %w", err)
	}
	sole := distinctContributors == 1
	if _, err := q.Exec(ctx, `UPDATE structures SET sole_funded = $1 WHERE id = $2`, sole, structureID); err != nil {
		return false, fmt.Errorf("update sole_funded: %w", err)
	}
	return sole, nil
}

func (s *StructureService) lockStructureForLifecycle(
	ctx context.Context,
	tx pgx.Tx,
	structureID string,
) (st domain.StructureDTO, parentH3 string, err error) {
	if _, parseErr := uuid.Parse(structureID); parseErr != nil {
		return st, "", newAppError(http.StatusBadRequest, "invalid_structure_id", "structure id must be a UUID")
	}
	var costRaw, progRaw, saleResRaw []byte
	err = tx.QueryRow(ctx, `
		SELECT st.id::text, st.h3_index, st.faction_id::text, st.builder_id::text, st.kind, st.status,
		       st.cost, st.progress, st.vision_radius, st.build_radius, st.level,
		       st.stored_food, st.last_produced_at, st.tax_coins_pending,
		       st.is_for_sale, st.sale_price_coins, st.sale_resources_json, st.sole_funded,
		       st.created_at, st.completed_at, h.parent_h3
		FROM structures st
		JOIN hexes h ON h.h3_index = st.h3_index
		WHERE st.id = $1
		FOR UPDATE OF st
	`, structureID).Scan(
		&st.ID, &st.H3Index, &st.FactionID, &st.BuilderID, &st.Kind, &st.Status,
		&costRaw, &progRaw, &st.VisionRadius, &st.BuildRadius, &st.Level,
		&st.StoredFood, &st.LastProducedAt, &st.TaxCoinsPending,
		&st.IsForSale, &st.SalePriceCoins, &saleResRaw, &st.SoleFunded,
		&st.CreatedAt, &st.CompletedAt, &parentH3,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return st, "", newAppError(http.StatusNotFound, "structure_not_found", "structure does not exist")
		}
		return st, "", fmt.Errorf("lock structure: %w", err)
	}
	if err := json.Unmarshal(costRaw, &st.Cost); err != nil {
		return st, "", err
	}
	if err := json.Unmarshal(progRaw, &st.Progress); err != nil {
		return st, "", err
	}
	if len(saleResRaw) > 0 && string(saleResRaw) != "null" {
		var sr domain.Resources
		if err := json.Unmarshal(saleResRaw, &sr); err == nil {
			st.SaleResources = &sr
		}
	}
	return st, parentH3, nil
}

func checkSoleFundedOwnerAndClearMarket(
	ctx context.Context,
	tx pgx.Tx,
	st domain.StructureDTO,
	callerID string,
) error {
	if st.TaxCoinsPending > 0 {
		return newAppError(http.StatusConflict, "pending_tax_exists", "collect pending Market tax before modifying this structure")
	}
	var activeListings int
	if err := tx.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM market_listings
		WHERE structure_id = $1 AND status = 'active'
	`, st.ID).Scan(&activeListings); err != nil {
		return fmt.Errorf("check active market listings: %w", err)
	}
	if activeListings > 0 {
		return newAppError(http.StatusConflict, "active_listings_exist", "cancel or wait for active Market listings before modifying this structure")
	}
	if st.Kind == "warehouse" {
		hasItems, wErr := warehouseHasStoredItems(ctx, tx, st.ID)
		if wErr != nil {
			return wErr
		}
		if hasItems {
			return newAppError(http.StatusConflict, "warehouse_not_empty", "all players must withdraw stored items before demolishing or selling this Warehouse")
		}
	}

	if st.Kind == "hut" {
		if st.BuilderID != callerID {
			return newAppError(http.StatusForbidden, "not_owner", "only the Home Hut owner can perform this action")
		}
		return nil
	}

	rows, err := tx.Query(ctx, `
		SELECT player_id::text, wood, stone, food
		FROM structure_shares
		WHERE structure_id = $1 AND (wood + stone + food) > 0
	`, st.ID)
	if err != nil {
		return fmt.Errorf("query structure contributors: %w", err)
	}
	defer rows.Close()
	count := 0
	solePlayer := ""
	for rows.Next() {
		var pid string
		var w, stn, f int
		if err := rows.Scan(&pid, &w, &stn, &f); err != nil {
			return err
		}
		if w+stn+f > 0 {
			count++
			solePlayer = pid
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if count != 1 || solePlayer != callerID {
		return newAppError(http.StatusForbidden, "not_sole_funded", "only a sole-funded owner/steward (100% of build contributions) can perform this action")
	}
	return nil
}

// PlaceHome places a player's starting Home Hut on any non-water hex within k <= 2 or <= 150m of GPS.
// Multiple players can share the same Home hex cleanly.
func (s *StructureService) PlaceHome(ctx context.Context, playerID, h3Index string) (domain.StructureDTO, error) {
	blueprint := domain.StructureBlueprints["hut"]
	buildRadius := s.cfg.BuildRadiusFor("hut")

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return domain.StructureDTO{}, fmt.Errorf("begin place home tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var factionID, username string
	var playerResRaw []byte
	var homeStructureID, lastH3 *string
	var lastLat, lastLon *float64
	var beaconExpiresAt *time.Time
	err = tx.QueryRow(ctx, `
		SELECT faction_id::text, username, resources, home_structure_id::text,
		       CASE WHEN `+freshVerifiedLocationSQL+` THEN last_h3 ELSE NULL END,
		       CASE WHEN `+freshVerifiedLocationSQL+` THEN last_lat ELSE NULL END,
		       CASE WHEN `+freshVerifiedLocationSQL+` THEN last_lon ELSE NULL END, beacon_buff_expires_at
		FROM players
		WHERE id = $1
		FOR UPDATE
	`, playerID).Scan(&factionID, &username, &playerResRaw, &homeStructureID, &lastH3, &lastLat, &lastLon, &beaconExpiresAt)
	if err != nil {
		return domain.StructureDTO{}, fmt.Errorf("lock player for home placement: %w", err)
	}
	if homeStructureID != nil && *homeStructureID != "" {
		return domain.StructureDTO{}, newAppError(http.StatusConflict, "home_already_exists", "you already have a Home Hut")
	}
	if lastH3 == nil || *lastH3 == "" || lastLat == nil || lastLon == nil {
		return domain.StructureDTO{}, newAppError(http.StatusBadRequest, "location_required", "report your location before placing your Home Hut")
	}

	var terrainType, parentH3 string
	var centerLat, centerLon float64
	err = tx.QueryRow(ctx, `
		SELECT terrain_type, parent_h3, center_lat, center_lon
		FROM hexes
		WHERE h3_index = $1
	`, h3Index).Scan(&terrainType, &parentH3, &centerLat, &centerLon)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.StructureDTO{}, newAppError(http.StatusNotFound, "hex_not_found", "target hex does not exist")
		}
		return domain.StructureDTO{}, fmt.Errorf("lookup home target hex: %w", err)
	}
	if terrainType == "water" {
		return domain.StructureDTO{}, newAppError(http.StatusBadRequest, "invalid_terrain", "cannot place a Home Hut on water hexes")
	}
	if !IsWithinHomePlacementRange(*lastH3, *lastLat, *lastLon, h3Index, domain.LatLng{Lat: centerLat, Lon: centerLon}) {
		return domain.StructureDTO{}, newAppError(http.StatusForbidden, "too_far", "pick a hex within 2 rings (~150m) of your GPS location")
	}

	var playerRes domain.Resources
	if err := json.Unmarshal(playerResRaw, &playerRes); err != nil {
		return domain.StructureDTO{}, err
	}
	if !playerRes.CanAfford(blueprint.Cost) {
		return domain.StructureDTO{}, newAppError(http.StatusBadRequest, "insufficient_resources", "not enough resources to build your Home Hut")
	}

	costRaw, err := json.Marshal(blueprint.Cost)
	if err != nil {
		return domain.StructureDTO{}, err
	}
	newPlayerResRaw, err := json.Marshal(playerRes.Sub(blueprint.Cost))
	if err != nil {
		return domain.StructureDTO{}, err
	}

	var st domain.StructureDTO
	var resCostRaw, resProgRaw []byte
	err = tx.QueryRow(ctx, `
		INSERT INTO structures (
			h3_index, faction_id, builder_id, kind, status,
			cost, progress, vision_radius, build_radius, level, sole_funded, completed_at
		)
		VALUES ($1, $2, $3, 'hut', 'active', $4, $4, $5, $6, 1, TRUE, now())
		RETURNING id::text, h3_index, faction_id::text, builder_id::text, kind, status,
		          cost, progress, vision_radius, build_radius, level,
		          tax_coins_pending, is_for_sale, sole_funded, created_at, completed_at
	`, h3Index, factionID, playerID, costRaw, blueprint.VisionRadius, buildRadius).Scan(
		&st.ID, &st.H3Index, &st.FactionID, &st.BuilderID, &st.Kind, &st.Status,
		&resCostRaw, &resProgRaw, &st.VisionRadius, &st.BuildRadius, &st.Level,
		&st.TaxCoinsPending, &st.IsForSale, &st.SoleFunded, &st.CreatedAt, &st.CompletedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return domain.StructureDTO{}, newAppError(http.StatusConflict, "home_already_exists", "you already have a Home Hut")
		}
		return domain.StructureDTO{}, fmt.Errorf("insert home hut: %w", err)
	}
	_ = json.Unmarshal(resCostRaw, &st.Cost)
	_ = json.Unmarshal(resProgRaw, &st.Progress)

	if _, err := tx.Exec(ctx, `
		INSERT INTO structure_contributions (structure_id, player_id, resources)
		VALUES ($1, $2, $3)
	`, st.ID, playerID, costRaw); err != nil {
		return domain.StructureDTO{}, fmt.Errorf("record home hut contribution: %w", err)
	}
	beaconActive := beaconExpiresAt != nil && beaconExpiresAt.After(time.Now().UTC())
	eraGain := ApplyBeaconEraBonus(25, beaconActive)
	if _, err := tx.Exec(ctx, `
		UPDATE players
		SET resources = $1, era_score = era_score + $2, home_structure_id = $3
		WHERE id = $4
	`, newPlayerResRaw, eraGain, st.ID, playerID); err != nil {
		return domain.StructureDTO{}, fmt.Errorf("update player after home hut: %w", err)
	}
	if _, err := grantEraRewards(ctx, tx, playerID); err != nil {
		return domain.StructureDTO{}, err
	}
	if err := upsertStructureShare(ctx, tx, st.ID, playerID, blueprint.Cost, 0); err != nil {
		return domain.StructureDTO{}, fmt.Errorf("record home hut share: %w", err)
	}

	st.Connected = true
	st.InTerritory = true
	st.InHomeRange = true
	single := []domain.StructureDTO{st}
	if err := attachStructureShares(ctx, tx, playerID, single); err != nil {
		return domain.StructureDTO{}, err
	}
	st = single[0]

	ev, err := insertRegionEvent(ctx, tx, parentH3, "StructureCompleted", map[string]any{
		"structure_id": st.ID,
		"h3_index":     st.H3Index,
		"kind":         st.Kind,
		"faction_id":   st.FactionID,
		"player_id":    playerID,
		"username":     username,
	})
	if err != nil {
		return domain.StructureDTO{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.StructureDTO{}, fmt.Errorf("commit place home tx: %w", err)
	}
	s.bus.Publish(ctx, ev)
	return st, nil
}

// CancelBlueprint refunds 100% of every contributor's resources and frees the hex.
func (s *StructureService) CancelBlueprint(ctx context.Context, playerID, structureID string) (CancelBlueprintResponse, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return CancelBlueprintResponse{}, fmt.Errorf("begin cancel blueprint tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	st, parentH3, err := s.lockStructureForLifecycle(ctx, tx, structureID)
	if err != nil {
		return CancelBlueprintResponse{}, err
	}

	var factionID string
	var lastH3 *string
	if err := tx.QueryRow(ctx, `SELECT faction_id::text, CASE WHEN `+freshVerifiedLocationSQL+` THEN last_h3 ELSE NULL END FROM players WHERE id = $1 FOR UPDATE`, playerID).Scan(&factionID, &lastH3); err != nil {
		return CancelBlueprintResponse{}, fmt.Errorf("load player for cancel blueprint: %w", err)
	}
	if st.FactionID != factionID {
		return CancelBlueprintResponse{}, newAppError(http.StatusForbidden, "wrong_faction", "you can only cancel your faction's blueprints")
	}
	if st.Status != "under_construction" {
		return CancelBlueprintResponse{}, newAppError(http.StatusConflict, "not_a_blueprint", "only under-construction blueprints can be cancelled")
	}
	if lastH3 == nil || *lastH3 == "" {
		return CancelBlueprintResponse{}, newAppError(http.StatusBadRequest, "location_required", "report your location before cancelling a blueprint")
	}
	if d, dErr := geo.GridDistance(*lastH3, st.H3Index); dErr != nil || d > s.cfg.InteractionRadius {
		return CancelBlueprintResponse{}, newAppError(http.StatusForbidden, "too_far", "walk closer (k <= 1) to cancel this blueprint")
	}
	if err := authorizeVisibleStructureAction(ctx, tx, playerID, st); err != nil {
		return CancelBlueprintResponse{}, err
	}

	// Collect exact refunds per contributor from structure_shares.
	rows, err := tx.Query(ctx, `
		SELECT player_id::text, wood, stone, food
		FROM structure_shares
		WHERE structure_id = $1 AND (wood + stone + food) > 0
	`, st.ID)
	if err != nil {
		return CancelBlueprintResponse{}, fmt.Errorf("query blueprint shares: %w", err)
	}
	refunds := make(map[string]domain.Resources)
	var contribIDs []string
	for rows.Next() {
		var pid string
		var w, stn, f int
		if err := rows.Scan(&pid, &w, &stn, &f); err != nil {
			rows.Close()
			return CancelBlueprintResponse{}, err
		}
		refunds[pid] = domain.Resources{Wood: w, Stone: stn, Food: f}
		contribIDs = append(contribIDs, pid)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return CancelBlueprintResponse{}, err
	}

	isOnlyContributor := len(contribIDs) == 1 && contribIDs[0] == playerID
	if st.BuilderID != playerID && !isOnlyContributor {
		return CancelBlueprintResponse{}, newAppError(http.StatusForbidden, "not_blueprint_owner", "only the builder or sole contributor can cancel this blueprint")
	}

	sort.Strings(contribIDs)
	for _, pid := range contribIDs {
		var raw []byte
		if err := tx.QueryRow(ctx, `SELECT resources FROM players WHERE id = $1 FOR UPDATE`, pid).Scan(&raw); err != nil {
			return CancelBlueprintResponse{}, fmt.Errorf("lock contributor %s: %w", pid, err)
		}
		var res domain.Resources
		if err := json.Unmarshal(raw, &res); err != nil {
			return CancelBlueprintResponse{}, err
		}
		if pid == playerID {
			if err := checkBackpackFits(ctx, tx, pid, res, refunds[pid], time.Now().UTC()); err != nil {
				return CancelBlueprintResponse{}, err
			}
		}
		newRes, ok := addResourcesChecked(res, refunds[pid])
		if !ok {
			return CancelBlueprintResponse{}, invalidTradeSize("refund would overflow contributor resources")
		}
		newRaw, err := json.Marshal(newRes)
		if err != nil {
			return CancelBlueprintResponse{}, err
		}
		if _, err := tx.Exec(ctx, `UPDATE players SET resources = $1 WHERE id = $2`, newRaw, pid); err != nil {
			return CancelBlueprintResponse{}, fmt.Errorf("refund contributor %s: %w", pid, err)
		}
	}

	if _, err := tx.Exec(ctx, `DELETE FROM structures WHERE id = $1`, st.ID); err != nil {
		return CancelBlueprintResponse{}, fmt.Errorf("delete blueprint: %w", err)
	}

	ev, err := insertRegionEvent(ctx, tx, parentH3, "StructureBlueprintCancelled", map[string]any{
		"structure_id": st.ID,
		"h3_index":     st.H3Index,
		"kind":         st.Kind,
		"player_id":    playerID,
	})
	if err != nil {
		return CancelBlueprintResponse{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return CancelBlueprintResponse{}, fmt.Errorf("commit cancel blueprint tx: %w", err)
	}
	s.bus.Publish(ctx, ev)

	profile, err := loadPlayerProfile(ctx, s.pool, playerID)
	if err != nil {
		return CancelBlueprintResponse{}, err
	}
	return CancelBlueprintResponse{
		StructureID: st.ID,
		H3Index:     st.H3Index,
		Refunded:    refunds[playerID],
		Player:      profile,
	}, nil
}

// DemolishStructure demolishes a sole-funded active structure for a 25% refund and returns any slotted Relics.
func (s *StructureService) DemolishStructure(ctx context.Context, playerID, structureID string) (DemolishStructureResponse, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return DemolishStructureResponse{}, fmt.Errorf("begin demolish tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	st, parentH3, err := s.lockStructureForLifecycle(ctx, tx, structureID)
	if err != nil {
		return DemolishStructureResponse{}, err
	}

	var factionID string
	var lastH3 *string
	if err := tx.QueryRow(ctx, `SELECT faction_id::text, CASE WHEN `+freshVerifiedLocationSQL+` THEN last_h3 ELSE NULL END FROM players WHERE id = $1 FOR UPDATE`, playerID).Scan(&factionID, &lastH3); err != nil {
		return DemolishStructureResponse{}, fmt.Errorf("load player for demolish: %w", err)
	}
	if st.FactionID != factionID {
		return DemolishStructureResponse{}, newAppError(http.StatusForbidden, "wrong_faction", "you can only demolish your faction's structures")
	}
	if st.Kind == "hut" {
		return DemolishStructureResponse{}, newAppError(http.StatusBadRequest, "cannot_demolish_home", "personal Home Huts cannot be demolished — relocate your Home instead")
	}
	if st.Status != "active" {
		return DemolishStructureResponse{}, newAppError(http.StatusConflict, "structure_not_active", "use Cancel Blueprint for unfinished structures")
	}
	if lastH3 == nil || *lastH3 == "" {
		return DemolishStructureResponse{}, newAppError(http.StatusBadRequest, "location_required", "report your location before demolishing a structure")
	}
	if d, dErr := geo.GridDistance(*lastH3, st.H3Index); dErr != nil || d > s.cfg.InteractionRadius {
		return DemolishStructureResponse{}, newAppError(http.StatusForbidden, "too_far", "walk closer (k <= 1) to demolish this structure")
	}
	if err := authorizeVisibleStructureAction(ctx, tx, playerID, st); err != nil {
		return DemolishStructureResponse{}, err
	}
	if err := checkSoleFundedOwnerAndClearMarket(ctx, tx, st, playerID); err != nil {
		return DemolishStructureResponse{}, err
	}

	econCfg, err := LoadEconomyConfig(ctx, tx)
	if err != nil {
		return DemolishStructureResponse{}, err
	}
	resRefund, coinRefund := ComputeDemolishRefund(st.Cost, st.Kind, econCfg.MarketCharterCoins)

	var raw []byte
	var coins int
	if err := tx.QueryRow(ctx, `SELECT resources, coins FROM players WHERE id = $1 FOR UPDATE`, playerID).Scan(&raw, &coins); err != nil {
		return DemolishStructureResponse{}, fmt.Errorf("lock player for demolish refund: %w", err)
	}
	var res domain.Resources
	if err := json.Unmarshal(raw, &res); err != nil {
		return DemolishStructureResponse{}, err
	}
	newRes, ok := addResourcesChecked(res, resRefund)
	if !ok {
		return DemolishStructureResponse{}, invalidTradeSize("refund would overflow resource balance")
	}
	newCoins, ok := checkedCoinBalance(coins, coinRefund)
	if !ok {
		return DemolishStructureResponse{}, invalidTradeSize("refund would overflow coin balance")
	}
	newRaw, err := json.Marshal(newRes)
	if err != nil {
		return DemolishStructureResponse{}, err
	}

	relicsReturned := 0
	if st.Kind == "hut" {
		tag, rErr := tx.Exec(ctx, `
			UPDATE finding_claims
			SET consumed_for = NULL, consumed_at = NULL
			WHERE id IN (SELECT finding_claim_id FROM player_relic_slots WHERE player_id = $1)
		`, playerID)
		if rErr != nil {
			return DemolishStructureResponse{}, fmt.Errorf("return slotted relics on demolish: %w", rErr)
		}
		relicsReturned = int(tag.RowsAffected())
		if _, err := tx.Exec(ctx, `DELETE FROM player_relic_slots WHERE player_id = $1`, playerID); err != nil {
			return DemolishStructureResponse{}, fmt.Errorf("clear relic slots on demolish: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE players SET home_structure_id = NULL, resources = $1, coins = $2 WHERE id = $3`, newRaw, newCoins, playerID); err != nil {
			return DemolishStructureResponse{}, fmt.Errorf("refund owner on home demolish: %w", err)
		}
	} else {
		if _, err := tx.Exec(ctx, `UPDATE players SET resources = $1, coins = $2 WHERE id = $3`, newRaw, newCoins, playerID); err != nil {
			return DemolishStructureResponse{}, fmt.Errorf("refund owner on demolish: %w", err)
		}
	}
	if coinRefund > 0 {
		ref := st.ID
		if err := recordCoinLedger(ctx, tx, playerID, coinRefund, "demolish_refund", &ref); err != nil {
			return DemolishStructureResponse{}, fmt.Errorf("record demolish refund ledger: %w", err)
		}
	}

	if _, err := tx.Exec(ctx, `DELETE FROM structures WHERE id = $1`, st.ID); err != nil {
		return DemolishStructureResponse{}, fmt.Errorf("delete demolished structure: %w", err)
	}
	if st.Kind == "outpost" {
		_, surviving, _, _ := loadPlayerTerritory(ctx, tx, playerID, factionID, nil, false)
		if err := releaseOrphanedOutpostHexes(ctx, tx, factionID, st.H3Index, surviving); err != nil {
			return DemolishStructureResponse{}, err
		}
	}

	ev, err := insertRegionEvent(ctx, tx, parentH3, "StructureDemolished", map[string]any{
		"structure_id": st.ID,
		"h3_index":     st.H3Index,
		"kind":         st.Kind,
		"player_id":    playerID,
	})
	if err != nil {
		return DemolishStructureResponse{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return DemolishStructureResponse{}, fmt.Errorf("commit demolish tx: %w", err)
	}
	s.bus.Publish(ctx, ev)

	profile, err := loadPlayerProfile(ctx, s.pool, playerID)
	if err != nil {
		return DemolishStructureResponse{}, err
	}
	return DemolishStructureResponse{
		StructureID:     st.ID,
		H3Index:         st.H3Index,
		ResourcesRefund: resRefund,
		CoinsRefund:     coinRefund,
		RelicsReturned:  relicsReturned,
		Player:          profile,
	}, nil
}

// PutStructureForSale lists a sole-funded active non-hut structure for buyout at 50% of build cost.
func (s *StructureService) PutStructureForSale(ctx context.Context, playerID, structureID string) (domain.StructureDTO, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return domain.StructureDTO{}, fmt.Errorf("begin for-sale tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	st, _, err := s.lockStructureForLifecycle(ctx, tx, structureID)
	if err != nil {
		return domain.StructureDTO{}, err
	}
	var factionID string
	var lastH3, homeID *string
	if err := tx.QueryRow(ctx, `SELECT faction_id::text, home_structure_id::text, CASE WHEN `+freshVerifiedLocationSQL+` THEN last_h3 ELSE NULL END FROM players WHERE id = $1 FOR UPDATE`, playerID).Scan(&factionID, &homeID, &lastH3); err != nil {
		return domain.StructureDTO{}, fmt.Errorf("load player for sale: %w", err)
	}
	if st.FactionID != factionID {
		return domain.StructureDTO{}, newAppError(http.StatusForbidden, "wrong_faction", "wrong faction")
	}
	if st.Kind == "hut" {
		return domain.StructureDTO{}, newAppError(http.StatusBadRequest, "cannot_sell_home", "personal Home Huts cannot be put up for sale")
	}
	if st.Status != "active" {
		return domain.StructureDTO{}, newAppError(http.StatusConflict, "structure_not_active", "structure must be active to list for sale")
	}
	if lastH3 == nil || *lastH3 == "" {
		return domain.StructureDTO{}, newAppError(http.StatusBadRequest, "location_required", "report your location before listing a structure")
	}
	if d, dErr := geo.GridDistance(*lastH3, st.H3Index); dErr != nil || d > s.cfg.InteractionRadius {
		return domain.StructureDTO{}, newAppError(http.StatusForbidden, "too_far", "walk closer (k <= 1) to put this structure up for sale")
	}
	if err := authorizeVisibleStructureAction(ctx, tx, playerID, st); err != nil {
		return domain.StructureDTO{}, err
	}
	if err := checkSoleFundedOwnerAndClearMarket(ctx, tx, st, playerID); err != nil {
		return domain.StructureDTO{}, err
	}

	econCfg, err := LoadEconomyConfig(ctx, tx)
	if err != nil {
		return domain.StructureDTO{}, err
	}
	saleRes, saleCoins := ComputeSaleBuyout(st.Cost, st.Kind, econCfg.MarketCharterCoins)
	saleResRaw, err := json.Marshal(saleRes)
	if err != nil {
		return domain.StructureDTO{}, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE structures
		SET is_for_sale = TRUE, sale_price_coins = $1, sale_resources_json = $2, sole_funded = TRUE
		WHERE id = $3
	`, saleCoins, saleResRaw, st.ID); err != nil {
		return domain.StructureDTO{}, fmt.Errorf("mark structure for sale: %w", err)
	}

	st.IsForSale = true
	st.SalePriceCoins = &saleCoins
	st.SaleResources = &saleRes
	st.SoleFunded = true
	if err := populateStructureTerritoryAndShares(ctx, tx, playerID, factionID, homeID, &st); err != nil {
		return domain.StructureDTO{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.StructureDTO{}, fmt.Errorf("commit for-sale tx: %w", err)
	}
	return st, nil
}

// CancelStructureSale removes the for-sale listing from a structure.
func (s *StructureService) CancelStructureSale(ctx context.Context, playerID, structureID string) (domain.StructureDTO, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return domain.StructureDTO{}, fmt.Errorf("begin cancel-sale tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	st, _, err := s.lockStructureForLifecycle(ctx, tx, structureID)
	if err != nil {
		return domain.StructureDTO{}, err
	}
	var factionID string
	var lastH3, homeID *string
	if err := tx.QueryRow(ctx, `SELECT faction_id::text, home_structure_id::text, CASE WHEN `+freshVerifiedLocationSQL+` THEN last_h3 ELSE NULL END FROM players WHERE id = $1 FOR UPDATE`, playerID).Scan(&factionID, &homeID, &lastH3); err != nil {
		return domain.StructureDTO{}, fmt.Errorf("load player for cancel-sale: %w", err)
	}
	if st.FactionID != factionID {
		return domain.StructureDTO{}, newAppError(http.StatusForbidden, "wrong_faction", "wrong faction")
	}
	if lastH3 == nil || *lastH3 == "" {
		return domain.StructureDTO{}, newAppError(http.StatusBadRequest, "location_required", "report your location first")
	}
	if d, dErr := geo.GridDistance(*lastH3, st.H3Index); dErr != nil || d > s.cfg.InteractionRadius {
		return domain.StructureDTO{}, newAppError(http.StatusForbidden, "too_far", "walk closer (k <= 1) to cancel sale")
	}
	if err := authorizeVisibleStructureAction(ctx, tx, playerID, st); err != nil {
		return domain.StructureDTO{}, err
	}
	if err := checkSoleFundedOwnerAndClearMarket(ctx, tx, st, playerID); err != nil {
		return domain.StructureDTO{}, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE structures
		SET is_for_sale = FALSE, sale_price_coins = NULL, sale_resources_json = NULL
		WHERE id = $1
	`, st.ID); err != nil {
		return domain.StructureDTO{}, fmt.Errorf("clear structure sale: %w", err)
	}

	st.IsForSale = false
	st.SalePriceCoins = nil
	st.SaleResources = nil
	if err := populateStructureTerritoryAndShares(ctx, tx, playerID, factionID, homeID, &st); err != nil {
		return domain.StructureDTO{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.StructureDTO{}, fmt.Errorf("commit cancel-sale tx: %w", err)
	}
	return st, nil
}

// BuyStructure atomically transfers ownership & 100% Steward equity of a for-sale structure at k <= 1.
func (s *StructureService) BuyStructure(ctx context.Context, buyerID, structureID string) (BuyStructureResponse, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return BuyStructureResponse{}, fmt.Errorf("begin buy structure tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	st, parentH3, err := s.lockStructureForLifecycle(ctx, tx, structureID)
	if err != nil {
		return BuyStructureResponse{}, err
	}
	if st.Status != "active" || !st.IsForSale {
		return BuyStructureResponse{}, newAppError(http.StatusConflict, "not_for_sale", "this structure is not listed for sale")
	}
	if st.Kind == "hut" {
		return BuyStructureResponse{}, newAppError(http.StatusBadRequest, "cannot_buy_home", "personal Home Huts cannot be bought")
	}
	if err := authorizeVisibleStructureAction(ctx, tx, buyerID, st); err != nil {
		return BuyStructureResponse{}, err
	}

	single := []domain.StructureDTO{st}
	if err := attachStructureShares(ctx, tx, buyerID, single); err != nil {
		return BuyStructureResponse{}, err
	}
	sellerID := st.BuilderID
	if single[0].StewardID != nil && *single[0].StewardID != "" {
		sellerID = *single[0].StewardID
	}
	funderRows, fErr := tx.Query(ctx, `
		SELECT player_id::text
		FROM structure_shares
		WHERE structure_id = $1 AND (wood + stone + food) > 0
	`, st.ID)
	if fErr != nil {
		return BuyStructureResponse{}, fmt.Errorf("query structure sole funder: %w", fErr)
	}
	var funders []string
	for funderRows.Next() {
		var fid string
		if sErr := funderRows.Scan(&fid); sErr != nil {
			funderRows.Close()
			return BuyStructureResponse{}, sErr
		}
		funders = append(funders, fid)
	}
	funderRows.Close()
	if err := funderRows.Err(); err != nil {
		return BuyStructureResponse{}, err
	}
	if len(funders) == 1 {
		sellerID = funders[0]
	}
	if sellerID == buyerID {
		return BuyStructureResponse{}, newAppError(http.StatusBadRequest, "cannot_buy_own_structure", "you already own this structure")
	}

	// Verify market clear before buyout.
	if st.TaxCoinsPending > 0 {
		return BuyStructureResponse{}, newAppError(http.StatusConflict, "pending_tax_exists", "pending Market tax must be collected before transfer")
	}
	var activeListings int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM market_listings WHERE structure_id = $1 AND status = 'active'`, st.ID).Scan(&activeListings); err != nil {
		return BuyStructureResponse{}, err
	}
	if activeListings > 0 {
		return BuyStructureResponse{}, newAppError(http.StatusConflict, "active_listings_exist", "active Market listings must clear before transfer")
	}

	var paidRes domain.Resources
	if st.SaleResources != nil {
		paidRes = *st.SaleResources
	}
	paidCoins := 0
	if st.SalePriceCoins != nil {
		paidCoins = *st.SalePriceCoins
	}
	if paidRes.HasNegative() || paidCoins < 0 ||
		!fitsDatabaseInt(paidRes.Food) || !fitsDatabaseInt(paidRes.Wood) ||
		!fitsDatabaseInt(paidRes.Stone) || !fitsDatabaseInt(paidRes.Science) ||
		!fitsDatabaseInt(paidCoins) {
		return BuyStructureResponse{}, invalidTradeSize("structure sale contains an invalid price")
	}

	ids := []string{buyerID, sellerID}
	sort.Strings(ids)
	type lp struct {
		factionID string
		homeID    *string
		lastH3    *string
		coins     int
		res       domain.Resources
	}
	locked := make(map[string]lp, 2)
	for _, pid := range ids {
		var p lp
		var raw []byte
		if err := tx.QueryRow(ctx, `SELECT faction_id::text, home_structure_id::text, CASE WHEN `+freshVerifiedLocationSQL+` THEN last_h3 ELSE NULL END, coins, resources FROM players WHERE id = $1 FOR UPDATE`, pid).Scan(&p.factionID, &p.homeID, &p.lastH3, &p.coins, &raw); err != nil {
			return BuyStructureResponse{}, fmt.Errorf("lock player %s: %w", pid, err)
		}
		if err := json.Unmarshal(raw, &p.res); err != nil {
			return BuyStructureResponse{}, err
		}
		locked[pid] = p
	}
	buyer := locked[buyerID]
	seller := locked[sellerID]
	if buyer.factionID != st.FactionID {
		return BuyStructureResponse{}, newAppError(http.StatusForbidden, "wrong_faction", "you can only buy structures in your faction")
	}
	if buyer.lastH3 == nil || *buyer.lastH3 == "" {
		return BuyStructureResponse{}, newAppError(http.StatusBadRequest, "location_required", "report your location before buying a structure")
	}
	if d, dErr := geo.GridDistance(*buyer.lastH3, st.H3Index); dErr != nil || d > s.cfg.InteractionRadius {
		return BuyStructureResponse{}, newAppError(http.StatusForbidden, "too_far", "walk closer (k <= 1) to buy this structure")
	}
	if buyer.res.HasNegative() || seller.res.HasNegative() || buyer.coins < 0 || seller.coins < 0 {
		return BuyStructureResponse{}, fmt.Errorf("invalid negative structure buyout balance")
	}
	if !buyer.res.CanAfford(paidRes) {
		return BuyStructureResponse{}, newAppError(http.StatusBadRequest, "insufficient_resources", "not enough resources for buyout")
	}
	if buyer.coins < paidCoins {
		return BuyStructureResponse{}, newAppError(http.StatusBadRequest, "insufficient_coins", "not enough Coins for buyout")
	}

	buyerDebit := domain.Resources{Food: -paidRes.Food, Wood: -paidRes.Wood, Stone: -paidRes.Stone, Science: -paidRes.Science}
	buyerNewRes, ok := addResourcesChecked(buyer.res, buyerDebit)
	if !ok {
		return BuyStructureResponse{}, invalidTradeSize("buyout would create an invalid buyer resource balance")
	}
	sellerNewRes, ok := addResourcesChecked(seller.res, paidRes)
	if !ok {
		return BuyStructureResponse{}, invalidTradeSize("buyout would overflow seller resources")
	}
	buyerNewCoins, ok := checkedCoinBalance(buyer.coins, -paidCoins)
	if !ok {
		return BuyStructureResponse{}, invalidTradeSize("buyout would create an invalid buyer coin balance")
	}
	sellerNewCoins, ok := checkedCoinBalance(seller.coins, paidCoins)
	if !ok {
		return BuyStructureResponse{}, invalidTradeSize("buyout would overflow seller coins")
	}
	buyerNewRaw, err := json.Marshal(buyerNewRes)
	if err != nil {
		return BuyStructureResponse{}, err
	}
	sellerNewRaw, err := json.Marshal(sellerNewRes)
	if err != nil {
		return BuyStructureResponse{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE players SET resources = $1, coins = $2 WHERE id = $3`, buyerNewRaw, buyerNewCoins, buyerID); err != nil {
		return BuyStructureResponse{}, fmt.Errorf("debit buyer: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE players SET resources = $1, coins = $2 WHERE id = $3`, sellerNewRaw, sellerNewCoins, sellerID); err != nil {
		return BuyStructureResponse{}, fmt.Errorf("credit seller: %w", err)
	}
	if paidCoins > 0 {
		ref := st.ID
		if err := recordCoinLedger(ctx, tx, buyerID, -paidCoins, "structure_buy", &ref); err != nil {
			return BuyStructureResponse{}, err
		}
		if err := recordCoinLedger(ctx, tx, sellerID, paidCoins, "structure_sell", &ref); err != nil {
			return BuyStructureResponse{}, err
		}
	}

	// Transfer full ownership & Steward equity to buyer.
	if _, err := tx.Exec(ctx, `DELETE FROM structure_shares WHERE structure_id = $1`, st.ID); err != nil {
		return BuyStructureResponse{}, err
	}
	if err := upsertStructureShare(ctx, tx, st.ID, buyerID, st.Cost, 0); err != nil {
		return BuyStructureResponse{}, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE structures
		SET builder_id = $1, is_for_sale = FALSE, sale_price_coins = NULL, sale_resources_json = NULL, sole_funded = TRUE
		WHERE id = $2
	`, buyerID, st.ID); err != nil {
		return BuyStructureResponse{}, fmt.Errorf("transfer structure ownership: %w", err)
	}

	st.BuilderID = buyerID
	st.IsForSale = false
	st.SalePriceCoins = nil
	st.SaleResources = nil
	st.SoleFunded = true
	if err := populateStructureTerritoryAndShares(ctx, tx, buyerID, buyer.factionID, buyer.homeID, &st); err != nil {
		return BuyStructureResponse{}, err
	}

	ev, err := insertRegionEvent(ctx, tx, parentH3, "StructureSold", map[string]any{
		"structure_id": st.ID,
		"h3_index":     st.H3Index,
		"kind":         st.Kind,
		"buyer_id":     buyerID,
		"seller_id":    sellerID,
	})
	if err != nil {
		return BuyStructureResponse{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return BuyStructureResponse{}, fmt.Errorf("commit buy structure tx: %w", err)
	}
	s.bus.Publish(ctx, ev)

	profile, err := loadPlayerProfile(ctx, s.pool, buyerID)
	if err != nil {
		return BuyStructureResponse{}, err
	}
	return BuyStructureResponse{
		Structure: st,
		PaidRes:   paidRes,
		PaidCoins: paidCoins,
		Player:    profile,
	}, nil
}

// RelocateStructure moves a sole-funded active structure to a valid destination hex within k <= 2.
func (s *StructureService) RelocateStructure(ctx context.Context, playerID, structureID, newH3Index string) (RelocateStructureResponse, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return RelocateStructureResponse{}, fmt.Errorf("begin relocate tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	st, _, err := s.lockStructureForLifecycle(ctx, tx, structureID)
	if err != nil {
		return RelocateStructureResponse{}, err
	}
	var factionID string
	var lastH3, homeID *string
	var coins int
	err = tx.QueryRow(ctx, `
		SELECT faction_id::text, CASE WHEN `+freshVerifiedLocationSQL+` THEN last_h3 ELSE NULL END, home_structure_id::text, coins
		FROM players
		WHERE id = $1
		FOR UPDATE
	`, playerID).Scan(&factionID, &lastH3, &homeID, &coins)
	if err != nil {
		return RelocateStructureResponse{}, fmt.Errorf("lock player for relocate: %w", err)
	}
	if st.FactionID != factionID {
		return RelocateStructureResponse{}, newAppError(http.StatusForbidden, "wrong_faction", "wrong faction")
	}
	if st.Status != "active" {
		return RelocateStructureResponse{}, newAppError(http.StatusConflict, "structure_not_active", "only active structures can be relocated")
	}
	if st.IsForSale {
		return RelocateStructureResponse{}, newAppError(http.StatusConflict, "structure_for_sale", "cancel the sale listing before relocating")
	}
	if lastH3 == nil || *lastH3 == "" {
		return RelocateStructureResponse{}, newAppError(http.StatusBadRequest, "location_required", "report your location before relocating")
	}
	if d, dErr := geo.GridDistance(*lastH3, st.H3Index); dErr != nil || d > s.cfg.InteractionRadius {
		return RelocateStructureResponse{}, newAppError(http.StatusForbidden, "too_far", "walk closer (k <= 1) to relocate this structure")
	}
	if err := authorizeVisibleStructureAction(ctx, tx, playerID, st); err != nil {
		return RelocateStructureResponse{}, err
	}
	// Ownership check (relocate preserves active listings & pending tax, so only check sole-funded owner/steward).
	if st.Kind == "hut" {
		if st.BuilderID != playerID {
			return RelocateStructureResponse{}, newAppError(http.StatusForbidden, "not_owner", "only the Home Hut owner can relocate it")
		}
	} else {
		rows, qErr := tx.Query(ctx, `SELECT player_id::text FROM structure_shares WHERE structure_id = $1 AND (wood + stone + food) > 0`, st.ID)
		if qErr != nil {
			return RelocateStructureResponse{}, qErr
		}
		cnt := 0
		sole := ""
		for rows.Next() {
			var pid string
			if sErr := rows.Scan(&pid); sErr != nil {
				rows.Close()
				return RelocateStructureResponse{}, sErr
			}
			cnt++
			sole = pid
		}
		rows.Close()
		if cnt != 1 || sole != playerID {
			return RelocateStructureResponse{}, newAppError(http.StatusForbidden, "not_sole_funded", "only a sole-funded owner/steward can relocate this structure")
		}
	}

	if newH3Index == st.H3Index {
		return RelocateStructureResponse{}, newAppError(http.StatusBadRequest, "same_hex", "choose a different hex to relocate to")
	}
	dist, dErr := geo.GridDistance(st.H3Index, newH3Index)
	if dErr != nil || dist > RelocateMaxRingK {
		return RelocateStructureResponse{}, newAppError(http.StatusBadRequest, "relocate_too_far", "destination must be within 2 hex rings of the current hex")
	}

	var terrainType, newParentH3 string
	err = tx.QueryRow(ctx, `SELECT terrain_type, parent_h3 FROM hexes WHERE h3_index = $1`, newH3Index).Scan(&terrainType, &newParentH3)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return RelocateStructureResponse{}, newAppError(http.StatusNotFound, "hex_not_found", "destination hex does not exist")
		}
		return RelocateStructureResponse{}, err
	}
	if terrainType == "water" {
		return RelocateStructureResponse{}, newAppError(http.StatusBadRequest, "invalid_terrain", "cannot relocate onto water hexes")
	}
	if st.Kind == "farm" && terrainType != "farmland" {
		return RelocateStructureResponse{}, newAppError(http.StatusBadRequest, "invalid_terrain", "Farms can only be relocated onto farmland hexes")
	}
	if st.Kind == "market" {
		commDisk, _ := geo.GridDisk(newH3Index, MarketCommercialRadius)
		var hasComm bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM hexes WHERE h3_index = ANY($1) AND is_commercial = TRUE)`, commDisk).Scan(&hasComm); err != nil {
			return RelocateStructureResponse{}, err
		}
		if !hasComm {
			return RelocateStructureResponse{}, newAppError(http.StatusBadRequest, "market_requires_commercial", "destination must be within 2 hexes of a shop tile")
		}
		spaceDisk, _ := geo.GridDisk(newH3Index, MarketSpacingRadius)
		var otherMarket bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS(
				SELECT 1 FROM structures
				WHERE id <> $1
				  AND h3_index = ANY($2)
				  AND kind = 'market'
				  AND status IN ('under_construction', 'active')
			)
		`, st.ID, spaceDisk).Scan(&otherMarket); err != nil {
			return RelocateStructureResponse{}, err
		}
		if otherMarket {
			return RelocateStructureResponse{}, newAppError(http.StatusConflict, "market_too_close", "another Market already exists within 3 hexes of the destination")
		}
	}
	if st.Kind == "tavern" {
		if err := validateTavernPlacementTx(ctx, tx, newH3Index, st.ID); err != nil {
			return RelocateStructureResponse{}, err
		}
	}
	if st.Kind != "hut" {
		var occupied bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS(SELECT 1 FROM structures WHERE h3_index = $1 AND kind <> 'hut' AND id <> $2)
		`, newH3Index, st.ID).Scan(&occupied); err != nil {
			return RelocateStructureResponse{}, err
		}
		if occupied {
			return RelocateStructureResponse{}, newAppError(http.StatusConflict, "hex_occupied", "destination hex is already occupied")
		}
		if homeDisk, hdErr := geo.GridDisk(newH3Index, 1); hdErr == nil {
			var nearHome bool
			if err := tx.QueryRow(ctx, `
				SELECT EXISTS(
					SELECT 1 FROM structures
					WHERE h3_index = ANY($1)
					  AND kind = 'hut'
					  AND status IN ('under_construction', 'active')
				)
			`, homeDisk).Scan(&nearHome); err != nil {
				return RelocateStructureResponse{}, err
			}
			if nearHome {
				return RelocateStructureResponse{}, newAppError(http.StatusBadRequest, "too_close_to_home", "structures cannot be placed next to a Home Hut (k <= 1)")
			}
		}
		terr, _, _, err := loadPlayerTerritory(ctx, tx, playerID, factionID, homeID, false)
		if err != nil {
			return RelocateStructureResponse{}, err
		}
		if !terr.ContainsHex(newH3Index) {
			return RelocateStructureResponse{}, newAppError(http.StatusForbidden, "outside_territory", "destination is outside your connected territory")
		}
	}

	econCfg, err := LoadEconomyConfig(ctx, tx)
	if err != nil {
		return RelocateStructureResponse{}, err
	}
	fee := econCfg.StructureRelocateCoins
	if fee < 0 {
		fee = 0
	}
	if coins < fee {
		return RelocateStructureResponse{}, newAppError(http.StatusBadRequest, "insufficient_coins", fmt.Sprintf("relocation requires %d Coins", fee))
	}
	if fee > 0 {
		if _, err := tx.Exec(ctx, `UPDATE players SET coins = coins - $1 WHERE id = $2`, fee, playerID); err != nil {
			return RelocateStructureResponse{}, fmt.Errorf("deduct relocate fee: %w", err)
		}
		ref := st.ID
		if err := recordCoinLedger(ctx, tx, playerID, -fee, "structure_relocate", &ref); err != nil {
			return RelocateStructureResponse{}, err
		}
	}

	if err := authorizeVisibleCellAction(ctx, tx, playerID, newH3Index); err != nil {
		return RelocateStructureResponse{}, err
	}

	oldH3 := st.H3Index
	if _, err := tx.Exec(ctx, `UPDATE structures SET h3_index = $1 WHERE id = $2`, newH3Index, st.ID); err != nil {
		if isUniqueViolation(err) {
			return RelocateStructureResponse{}, newAppError(http.StatusConflict, "hex_occupied", "destination hex is already occupied")
		}
		return RelocateStructureResponse{}, fmt.Errorf("relocate structure: %w", err)
	}
	st.H3Index = newH3Index
	if err := populateStructureTerritoryAndShares(ctx, tx, playerID, factionID, homeID, &st); err != nil {
		return RelocateStructureResponse{}, err
	}

	ev, err := insertRegionEvent(ctx, tx, newParentH3, "StructureRelocated", map[string]any{
		"structure_id": st.ID,
		"old_h3":       oldH3,
		"new_h3":       newH3Index,
		"kind":         st.Kind,
		"player_id":    playerID,
	})
	if err != nil {
		return RelocateStructureResponse{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return RelocateStructureResponse{}, fmt.Errorf("commit relocate tx: %w", err)
	}
	s.bus.Publish(ctx, ev)

	profile, err := loadPlayerProfile(ctx, s.pool, playerID)
	if err != nil {
		return RelocateStructureResponse{}, err
	}
	return RelocateStructureResponse{
		Structure: st,
		FeeCoins:  fee,
		Player:    profile,
	}, nil
}
