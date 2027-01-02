package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"sort"
	"time"

	"civ-server/internal/config"
	"civ-server/internal/domain"
	"civ-server/internal/eventbus"
	"civ-server/internal/geo"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// StructureService handles creating and cooperatively building faction structures.
type StructureService struct {
	pool *pgxpool.Pool
	cfg  config.Config
	bus  eventbus.Bus
}

// NewStructureService creates a StructureService.
func NewStructureService(pool *pgxpool.Pool, cfg config.Config, bus eventbus.Bus) *StructureService {
	return &StructureService{pool: pool, cfg: cfg, bus: bus}
}

// ContributeResponse returns updated structure state, applied contribution, and player profile.
type ContributeResponse struct {
	Structure   *domain.StructureDTO  `json:"structure,omitempty"`
	Applied     *domain.Resources     `json:"applied,omitempty"`
	Completed   *bool                 `json:"completed,omitempty"`
	CoinsGained *int                  `json:"coins_gained,omitempty"`
	Player      *domain.PlayerProfile `json:"player,omitempty"`
}

// HarvestFarmResponse is returned after harvesting Food from an active Polder Farm silo.
type HarvestFarmResponse struct {
	Structure           domain.StructureDTO  `json:"structure"`
	FoodHarvested       int                  `json:"food_harvested"`
	GranaryTithe        int                  `json:"granary_tithe,omitempty"`
	StewardBonusApplied bool                 `json:"steward_bonus_applied"`
	RelicBonusApplied   bool                 `json:"relic_bonus_applied"`
	Player              domain.PlayerProfile `json:"player"`
}

// DepositFoodResponse is returned after depositing Food into the shared Faction Granary.
type DepositFoodResponse struct {
	StructureID        string                   `json:"structure_id"`
	FoodDeposited      int                      `json:"food_deposited"`
	EraScoreGained     int                      `json:"era_score_gained"`
	CoinsGained        int                      `json:"coins_gained,omitempty"`
	CoinTaperExhausted bool                     `json:"coin_taper_exhausted,omitempty"`
	FactionEconomy     domain.FactionEconomyDTO `json:"faction_economy"`
	Player             domain.PlayerProfile     `json:"player"`
}

// Create places a new under-construction co-op structure on a nearby non-water hex.
func (s *StructureService) Create(ctx context.Context, playerID, h3Index, kind string) (domain.StructureDTO, error) {
	blueprint, ok := domain.StructureBlueprints[kind]
	if !ok {
		return domain.StructureDTO{}, newAppError(http.StatusBadRequest, "invalid_structure_kind", "unsupported structure kind")
	}
	if kind == "hut" {
		return s.PlaceHome(ctx, playerID, h3Index)
	}

	player, err := loadPlayerProfile(ctx, s.pool, playerID)
	if err != nil {
		return domain.StructureDTO{}, err
	}
	if player.LastH3 == nil || *player.LastH3 == "" {
		return domain.StructureDTO{}, newAppError(http.StatusBadRequest, "location_required", "report your location before placing structures")
	}

	dist, err := geo.GridDistance(*player.LastH3, h3Index)
	if err != nil {
		return domain.StructureDTO{}, newAppError(http.StatusBadRequest, "invalid_h3", "invalid h3_index")
	}
	if dist > s.cfg.InteractionRadius {
		return domain.StructureDTO{}, newAppError(http.StatusForbidden, "too_far", "move closer to place a structure on this hex")
	}
	if err := checkStructureTechUnlocked(ctx, s.pool, playerID, kind); err != nil {
		return domain.StructureDTO{}, err
	}

	buildRadius := s.cfg.BuildRadiusFor(kind)

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return domain.StructureDTO{}, fmt.Errorf("begin create structure tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var terrainType, parentH3 string
	err = tx.QueryRow(ctx, `SELECT terrain_type, parent_h3 FROM hexes WHERE h3_index = $1`, h3Index).Scan(&terrainType, &parentH3)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.StructureDTO{}, newAppError(http.StatusNotFound, "hex_not_found", "target hex does not exist")
		}
		return domain.StructureDTO{}, fmt.Errorf("lookup target hex: %w", err)
	}
	if terrainType == "water" {
		return domain.StructureDTO{}, newAppError(http.StatusBadRequest, "invalid_terrain", "cannot build structures on water hexes")
	}
	if kind == "farm" && terrainType != "farmland" {
		return domain.StructureDTO{}, newAppError(http.StatusBadRequest, "invalid_terrain", "Farms can only be built on farmland hexes")
	}
	if kind == "workshop" && terrainType != "forest" && terrainType != "urban" {
		return domain.StructureDTO{}, newAppError(http.StatusBadRequest, "invalid_terrain", "Workshops can only be built on forest or urban hexes")
	}
	if kind == "academy" && terrainType != "urban" && terrainType != "park" {
		return domain.StructureDTO{}, newAppError(http.StatusBadRequest, "invalid_terrain", "Academies can only be built on urban or park hexes")
	}
	if kind == "harbor" {
		disk, dErr := geo.GridDisk(h3Index, 1)
		if dErr != nil {
			return domain.StructureDTO{}, newAppError(http.StatusBadRequest, "invalid_h3", "invalid h3_index")
		}
		var hasWater bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM hexes WHERE h3_index = ANY($1) AND terrain_type = 'water')`, disk).Scan(&hasWater); err != nil {
			return domain.StructureDTO{}, fmt.Errorf("check harbor water neighbor: %w", err)
		}
		if !hasWater {
			return domain.StructureDTO{}, newAppError(http.StatusBadRequest, "invalid_terrain", "Harbors must be built adjacent to water")
		}
	}

	effectiveBlueprintCost := ApplyKinBlueprintCost(blueprint.Cost, player.Kin)
	costRaw, err := json.Marshal(effectiveBlueprintCost)
	if err != nil {
		return domain.StructureDTO{}, err
	}

	var st domain.StructureDTO
	var resCostRaw, resProgRaw []byte
	var ev eventbus.Event

	if kind == "hut" {
		var playerResRaw []byte
		var homeStructureID *string
		err = tx.QueryRow(ctx, `
			SELECT resources, home_structure_id::text
			FROM players
			WHERE id = $1
			FOR UPDATE
		`, playerID).Scan(&playerResRaw, &homeStructureID)
		if err != nil {
			return domain.StructureDTO{}, fmt.Errorf("lock player for hut: %w", err)
		}
		if homeStructureID != nil && *homeStructureID != "" {
			return domain.StructureDTO{}, newAppError(http.StatusConflict, "home_already_exists", "you already have a Home Hut")
		}

		var playerRes domain.Resources
		if err := json.Unmarshal(playerResRaw, &playerRes); err != nil {
			return domain.StructureDTO{}, err
		}
		if !playerRes.CanAfford(blueprint.Cost) {
			return domain.StructureDTO{}, newAppError(http.StatusBadRequest, "insufficient_resources", "not enough resources to build your Home Hut")
		}

		newPlayerResRaw, err := json.Marshal(playerRes.Sub(blueprint.Cost))
		if err != nil {
			return domain.StructureDTO{}, err
		}

		err = tx.QueryRow(ctx, `
			INSERT INTO structures (
				h3_index, faction_id, builder_id, kind, status,
				cost, progress, vision_radius, build_radius, level, completed_at
			)
			VALUES ($1, $2, $3, 'hut', 'active', $4, $4, $5, $6, 1, now())
			RETURNING id::text, h3_index, faction_id::text, builder_id::text, kind, status,
			          cost, progress, vision_radius, build_radius, level, created_at, completed_at
		`, h3Index, player.FactionID, playerID, costRaw, blueprint.VisionRadius, buildRadius).Scan(
			&st.ID, &st.H3Index, &st.FactionID, &st.BuilderID, &st.Kind, &st.Status,
			&resCostRaw, &resProgRaw, &st.VisionRadius, &st.BuildRadius, &st.Level, &st.CreatedAt, &st.CompletedAt,
		)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				if pgErr.ConstraintName == "idx_structures_one_hut_per_builder" {
					return domain.StructureDTO{}, newAppError(http.StatusConflict, "home_already_exists", "you already have a Home Hut")
				}
				return domain.StructureDTO{}, newAppError(http.StatusConflict, "hex_occupied", "a structure already exists on this hex")
			}
			return domain.StructureDTO{}, fmt.Errorf("insert home hut: %w", err)
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO structure_contributions (structure_id, player_id, resources)
			VALUES ($1, $2, $3)
		`, st.ID, playerID, costRaw); err != nil {
			return domain.StructureDTO{}, fmt.Errorf("record home hut contribution: %w", err)
		}

		if _, err := tx.Exec(ctx, `
			UPDATE players
			SET resources = $1, era_score = era_score + 25, home_structure_id = $2
			WHERE id = $3
		`, newPlayerResRaw, st.ID, playerID); err != nil {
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

		ev, err = insertRegionEvent(ctx, tx, parentH3, "StructureCompleted", map[string]any{
			"structure_id": st.ID,
			"h3_index":     st.H3Index,
			"kind":         st.Kind,
			"faction_id":   st.FactionID,
			"player_id":    player.ID,
			"username":     player.Username,
		})
	} else if kind == "market" {
		terr, _, _, err := loadPlayerTerritory(ctx, tx, playerID, player.FactionID, player.HomeStructureID, false)
		if err != nil {
			return domain.StructureDTO{}, err
		}
		if !terr.HasHome {
			return domain.StructureDTO{}, newAppError(http.StatusForbidden, "home_required", "build your Home Hut first before chartering a Market")
		}
		if !terr.ContainsHex(h3Index) {
			return domain.StructureDTO{}, newAppError(http.StatusForbidden, "outside_territory", "this hex is outside your connected territory")
		}

		commDisk, err := geo.GridDisk(h3Index, MarketCommercialRadius)
		if err != nil {
			return domain.StructureDTO{}, newAppError(http.StatusBadRequest, "invalid_h3", "invalid h3_index")
		}
		var hasCommercial bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM hexes WHERE h3_index = ANY($1) AND is_commercial = TRUE)`, commDisk).Scan(&hasCommercial); err != nil {
			return domain.StructureDTO{}, fmt.Errorf("check commercial proximity: %w", err)
		}
		if !hasCommercial {
			return domain.StructureDTO{}, newAppError(http.StatusBadRequest, "market_requires_commercial", "Markets must be placed within 2 hexes of a shop tile")
		}

		spaceDisk, err := geo.GridDisk(h3Index, MarketSpacingRadius)
		if err != nil {
			return domain.StructureDTO{}, newAppError(http.StatusBadRequest, "invalid_h3", "invalid h3_index")
		}
		var nearbyMarket bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS(
				SELECT 1 FROM structures
				WHERE h3_index = ANY($1)
				  AND kind = 'market'
				  AND status IN ('under_construction', 'active')
			)
		`, spaceDisk).Scan(&nearbyMarket); err != nil {
			return domain.StructureDTO{}, fmt.Errorf("check market spacing: %w", err)
		}
		if nearbyMarket {
			return domain.StructureDTO{}, newAppError(http.StatusConflict, "market_too_close", "another Market already exists within 3 hexes")
		}
		if homeDisk, hdErr := geo.GridDisk(h3Index, 1); hdErr == nil {
			var nearHome bool
			if err := tx.QueryRow(ctx, `
				SELECT EXISTS(
					SELECT 1 FROM structures
					WHERE h3_index = ANY($1)
					  AND kind = 'hut'
					  AND status IN ('under_construction', 'active')
				)
			`, homeDisk).Scan(&nearHome); err != nil {
				return domain.StructureDTO{}, err
			}
			if nearHome {
				return domain.StructureDTO{}, newAppError(http.StatusBadRequest, "too_close_to_home", "structures cannot be built next to a Home Hut (k <= 1) — place at least 2 hexes away")
			}
		}

		econCfg, err := LoadEconomyConfig(ctx, tx)
		if err != nil {
			return domain.StructureDTO{}, err
		}
		charterCost := ApplyKinBlueprintCost(domain.Resources{Wood: econCfg.MarketCharterWood, Stone: econCfg.MarketCharterStone}, player.Kin)
		charterCoins := econCfg.MarketCharterCoins
		charterCostRaw, err := json.Marshal(charterCost)
		if err != nil {
			return domain.StructureDTO{}, err
		}

		var playerResRaw []byte
		var playerCoins int
		var lockedLastH3 *string
		var beaconExpiresAt *time.Time
		err = tx.QueryRow(ctx, `
			SELECT resources, coins, CASE WHEN `+freshVerifiedLocationSQL+` THEN last_h3 ELSE NULL END, beacon_buff_expires_at
			FROM players
			WHERE id = $1
			FOR UPDATE
		`, playerID).Scan(&playerResRaw, &playerCoins, &lockedLastH3, &beaconExpiresAt)
		if err != nil {
			return domain.StructureDTO{}, fmt.Errorf("lock player for market charter: %w", err)
		}
		if lockedLastH3 == nil || *lockedLastH3 == "" {
			return domain.StructureDTO{}, newAppError(http.StatusBadRequest, "location_required", "report your location before placing structures")
		}
		if dist, dErr := geo.GridDistance(*lockedLastH3, h3Index); dErr != nil || dist > s.cfg.InteractionRadius {
			return domain.StructureDTO{}, newAppError(http.StatusForbidden, "too_far", "move closer to place a structure on this hex")
		}
		var playerRes domain.Resources
		if err := json.Unmarshal(playerResRaw, &playerRes); err != nil {
			return domain.StructureDTO{}, err
		}
		if !playerRes.CanAfford(charterCost) {
			return domain.StructureDTO{}, newAppError(http.StatusBadRequest, "insufficient_resources", fmt.Sprintf("Market charter requires %d Wood and %d Stone", charterCost.Wood, charterCost.Stone))
		}
		if playerCoins < charterCoins {
			return domain.StructureDTO{}, newAppError(http.StatusBadRequest, "insufficient_coins", fmt.Sprintf("Market charter requires %d Coins", charterCoins))
		}

		newPlayerResRaw, err := json.Marshal(playerRes.Sub(charterCost))
		if err != nil {
			return domain.StructureDTO{}, err
		}
		err = tx.QueryRow(ctx, `
			INSERT INTO structures (
				h3_index, faction_id, builder_id, kind, status,
				cost, progress, vision_radius, build_radius, level, sole_funded, completed_at
			)
			VALUES ($1, $2, $3, 'market', 'active', $4, $4, $5, $6, 1, TRUE, now())
			RETURNING id::text, h3_index, faction_id::text, builder_id::text, kind, status,
			          cost, progress, vision_radius, build_radius, level, tax_coins_pending,
			          is_for_sale, sole_funded, created_at, completed_at
		`, h3Index, player.FactionID, playerID, charterCostRaw, blueprint.VisionRadius, buildRadius).Scan(
			&st.ID, &st.H3Index, &st.FactionID, &st.BuilderID, &st.Kind, &st.Status,
			&resCostRaw, &resProgRaw, &st.VisionRadius, &st.BuildRadius, &st.Level, &st.TaxCoinsPending,
			&st.IsForSale, &st.SoleFunded, &st.CreatedAt, &st.CompletedAt,
		)
		if err != nil {
			if isUniqueViolation(err) {
				return domain.StructureDTO{}, newAppError(http.StatusConflict, "hex_occupied", "a structure already exists on this hex")
			}
			return domain.StructureDTO{}, fmt.Errorf("insert market: %w", err)
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO structure_contributions (structure_id, player_id, resources)
			VALUES ($1, $2, $3)
		`, st.ID, playerID, charterCostRaw); err != nil {
			return domain.StructureDTO{}, fmt.Errorf("record market contribution: %w", err)
		}
		beaconActive := beaconExpiresAt != nil && beaconExpiresAt.After(time.Now().UTC())
		eraGain := ApplyBeaconEraBonus(25, beaconActive)
		if _, err := tx.Exec(ctx, `
			UPDATE players
			SET resources = $1, coins = coins - $2, era_score = era_score + $3
			WHERE id = $4
		`, newPlayerResRaw, charterCoins, eraGain, playerID); err != nil {
			return domain.StructureDTO{}, fmt.Errorf("deduct market charter: %w", err)
		}
		if _, err := grantEraRewards(ctx, tx, playerID); err != nil {
			return domain.StructureDTO{}, err
		}
		ref := st.ID
		if err := recordCoinLedger(ctx, tx, playerID, -charterCoins, "market_charter", &ref); err != nil {
			return domain.StructureDTO{}, fmt.Errorf("record market charter coin ledger: %w", err)
		}
		if err := upsertStructureShare(ctx, tx, st.ID, playerID, charterCost, 0); err != nil {
			return domain.StructureDTO{}, fmt.Errorf("record market share: %w", err)
		}

		st.Connected = true
		st.InTerritory = true
		ev, err = insertRegionEvent(ctx, tx, parentH3, "StructureCompleted", map[string]any{
			"structure_id": st.ID,
			"h3_index":     st.H3Index,
			"kind":         st.Kind,
			"faction_id":   st.FactionID,
			"player_id":    player.ID,
			"username":     player.Username,
		})
	} else {
		terr, _, _, err := loadPlayerTerritory(ctx, tx, playerID, player.FactionID, player.HomeStructureID, false)
		if err != nil {
			return domain.StructureDTO{}, err
		}
		if !terr.HasHome {
			return domain.StructureDTO{}, newAppError(http.StatusForbidden, "home_required", "build your Home Hut first before placing other structures")
		}
		if !terr.ContainsHex(h3Index) {
			return domain.StructureDTO{}, newAppError(http.StatusForbidden, "outside_territory", "this hex is outside your connected territory")
		}
		if kind == "tavern" {
			if err := validateTavernPlacementTx(ctx, tx, h3Index, ""); err != nil {
				return domain.StructureDTO{}, err
			}
		} else if homeDisk, hdErr := geo.GridDisk(h3Index, 1); hdErr == nil {
			var nearHome bool
			if err := tx.QueryRow(ctx, `
				SELECT EXISTS(
					SELECT 1 FROM structures
					WHERE h3_index = ANY($1)
					  AND kind = 'hut'
					  AND status IN ('under_construction', 'active')
				)
			`, homeDisk).Scan(&nearHome); err != nil {
				return domain.StructureDTO{}, err
			}
			if nearHome {
				return domain.StructureDTO{}, newAppError(http.StatusBadRequest, "too_close_to_home", "structures cannot be built next to a Home Hut (k <= 1) — place at least 2 hexes away")
			}
		}

		// No existing structure rows are locked here. Take the player lock only
		// after territory reads, then recheck location before inserting.
		var lockedLastH3 *string
		if err := tx.QueryRow(ctx, `
			SELECT CASE WHEN `+freshVerifiedLocationSQL+` THEN last_h3 ELSE NULL END
			FROM players WHERE id = $1 FOR UPDATE
		`, playerID).Scan(&lockedLastH3); err != nil {
			return domain.StructureDTO{}, fmt.Errorf("lock player for structure placement: %w", err)
		}
		if lockedLastH3 == nil || *lockedLastH3 == "" {
			return domain.StructureDTO{}, newAppError(http.StatusBadRequest, "location_required", "report your location before placing structures")
		}
		if dist, dErr := geo.GridDistance(*lockedLastH3, h3Index); dErr != nil || dist > s.cfg.InteractionRadius {
			return domain.StructureDTO{}, newAppError(http.StatusForbidden, "too_far", "move closer to place a structure on this hex")
		}

		progressRaw, err := json.Marshal(domain.Resources{})
		if err != nil {
			return domain.StructureDTO{}, err
		}

		err = tx.QueryRow(ctx, `
			INSERT INTO structures (h3_index, faction_id, builder_id, kind, status, cost, progress, vision_radius, build_radius, level)
			VALUES ($1, $2, $3, $4, 'under_construction', $5, $6, $7, $8, 1)
			RETURNING id::text, h3_index, faction_id::text, builder_id::text, kind, status,
			          cost, progress, vision_radius, build_radius, level, created_at, completed_at
		`, h3Index, player.FactionID, playerID, kind, costRaw, progressRaw, blueprint.VisionRadius, buildRadius).Scan(
			&st.ID, &st.H3Index, &st.FactionID, &st.BuilderID, &st.Kind, &st.Status,
			&resCostRaw, &resProgRaw, &st.VisionRadius, &st.BuildRadius, &st.Level, &st.CreatedAt, &st.CompletedAt,
		)
		if err != nil {
			if isUniqueViolation(err) {
				return domain.StructureDTO{}, newAppError(http.StatusConflict, "hex_occupied", "a structure already exists on this hex")
			}
			return domain.StructureDTO{}, fmt.Errorf("insert structure: %w", err)
		}
		st.InTerritory = true

		ev, err = insertRegionEvent(ctx, tx, parentH3, "StructureStarted", map[string]any{
			"structure_id": st.ID,
			"h3_index":     st.H3Index,
			"kind":         st.Kind,
			"faction_id":   st.FactionID,
			"builder_id":   player.ID,
			"username":     player.Username,
		})
	}
	if err != nil {
		return domain.StructureDTO{}, err
	}

	if err := json.Unmarshal(resCostRaw, &st.Cost); err != nil {
		return domain.StructureDTO{}, err
	}
	if err := json.Unmarshal(resProgRaw, &st.Progress); err != nil {
		return domain.StructureDTO{}, err
	}
	single := []domain.StructureDTO{st}
	if err := attachStructureShares(ctx, tx, playerID, single); err != nil {
		return domain.StructureDTO{}, err
	}
	st = single[0]

	if err := tx.Commit(ctx); err != nil {
		return domain.StructureDTO{}, fmt.Errorf("commit create structure tx: %w", err)
	}

	s.bus.Publish(ctx, ev)
	return st, nil
}

// Contribute applies player resources toward an under-construction faction structure.
func (s *StructureService) Contribute(ctx context.Context, playerID, structureID string, offer domain.Resources) (ContributeResponse, error) {
	if _, err := uuid.Parse(structureID); err != nil {
		return ContributeResponse{}, newAppError(http.StatusBadRequest, "invalid_structure_id", "structure id must be a UUID")
	}
	if offer.HasNegative() || !offer.HasPositive() {
		return ContributeResponse{}, newAppError(http.StatusBadRequest, "invalid_contribution", "contribution must include at least one positive resource and no negatives")
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ContributeResponse{}, fmt.Errorf("begin contribute tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Lock structure first, then player, for consistent lock ordering.
	var st domain.StructureDTO
	var costRaw, progressRaw []byte
	var parentH3 string
	err = tx.QueryRow(ctx, `
		SELECT st.id::text, st.h3_index, st.faction_id::text, st.builder_id::text, st.kind, st.status,
		       st.cost, st.progress, st.vision_radius, st.build_radius, st.level,
		       st.stored_food, st.last_produced_at, st.created_at, st.completed_at, h.parent_h3
		FROM structures st
		JOIN hexes h ON h.h3_index = st.h3_index
		WHERE st.id = $1
		FOR UPDATE OF st
	`, structureID).Scan(
		&st.ID, &st.H3Index, &st.FactionID, &st.BuilderID, &st.Kind, &st.Status,
		&costRaw, &progressRaw, &st.VisionRadius, &st.BuildRadius, &st.Level,
		&st.StoredFood, &st.LastProducedAt, &st.CreatedAt, &st.CompletedAt, &parentH3,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ContributeResponse{}, newAppError(http.StatusNotFound, "structure_not_found", "structure does not exist")
		}
		return ContributeResponse{}, fmt.Errorf("lock structure: %w", err)
	}
	if err := json.Unmarshal(costRaw, &st.Cost); err != nil {
		return ContributeResponse{}, err
	}
	if err := json.Unmarshal(progressRaw, &st.Progress); err != nil {
		return ContributeResponse{}, err
	}

	var playerFactionID, username string
	var playerResRaw []byte
	var homeStructureID, lastH3 *string
	var beaconExpiresAt *time.Time
	err = tx.QueryRow(ctx, `
		SELECT faction_id::text, username, resources, home_structure_id::text, CASE WHEN `+freshVerifiedLocationSQL+` THEN last_h3 ELSE NULL END, beacon_buff_expires_at
		FROM players
		WHERE id = $1
		FOR UPDATE
	`, playerID).Scan(&playerFactionID, &username, &playerResRaw, &homeStructureID, &lastH3, &beaconExpiresAt)
	if err != nil {
		return ContributeResponse{}, fmt.Errorf("lock player: %w", err)
	}

	var playerRes domain.Resources
	if err := json.Unmarshal(playerResRaw, &playerRes); err != nil {
		return ContributeResponse{}, err
	}

	if st.FactionID != playerFactionID {
		return ContributeResponse{}, newAppError(http.StatusForbidden, "wrong_faction", "you can only contribute to your faction's structures")
	}
	if st.Status != "under_construction" {
		return ContributeResponse{}, newAppError(http.StatusConflict, "already_completed", "structure is already active")
	}
	if homeStructureID == nil || *homeStructureID == "" {
		return ContributeResponse{}, newAppError(http.StatusForbidden, "home_required", "build your Home Hut first before contributing to structures")
	}

	terr, factionStructs, _, err := loadPlayerTerritory(ctx, tx, playerID, playerFactionID, homeStructureID, false)
	if err != nil {
		return ContributeResponse{}, err
	}
	if !terr.ContainsHex(st.H3Index) {
		return ContributeResponse{}, newAppError(http.StatusForbidden, "outside_territory", "this structure is outside your connected territory")
	}

	// Enforce physical interaction proximity (k <= 1) unless Level 2+ Home Remote Logistics covers the site.
	remoteCovered := false
	for _, fs := range factionStructs {
		if fs.ID == *homeStructureID && fs.Kind == "hut" && fs.Status == "active" && fs.Level >= 2 {
			if d, dErr := geo.GridDistance(fs.H3Index, st.H3Index); dErr == nil && d <= fs.BuildRadius {
				remoteCovered = true
			}
			break
		}
	}
	if !remoteCovered {
		if lastH3 == nil || *lastH3 == "" {
			return ContributeResponse{}, newAppError(http.StatusBadRequest, "location_required", "report your location before contributing to structures")
		}
		if d, dErr := geo.GridDistance(*lastH3, st.H3Index); dErr != nil || d > s.cfg.InteractionRadius {
			return ContributeResponse{}, newAppError(http.StatusForbidden, "too_far", "walk closer (k <= 1) or upgrade Home to Lv.2 for Remote Logistics")
		}
	}

	visibleTarget, err := structureActionCellVisible(ctx, tx, playerID, st)
	if err != nil {
		return ContributeResponse{}, err
	}
	if !visibleTarget && !remoteCovered {
		return ContributeResponse{}, newAppError(http.StatusForbidden, "structure_hidden", "structure details are outside your active vision")
	}

	applied := offer.ClampToRemaining(st.Cost, st.Progress)
	if !applied.HasPositive() {
		return ContributeResponse{}, newAppError(http.StatusConflict, "already_completed", "structure requires no further resources")
	}
	if !playerRes.CanAfford(applied) {
		return ContributeResponse{}, newAppError(http.StatusBadRequest, "insufficient_resources", "not enough resources for this contribution")
	}

	newPlayerRes := playerRes.Sub(applied)
	newPlayerResRaw, err := json.Marshal(newPlayerRes)
	if err != nil {
		return ContributeResponse{}, err
	}

	newProgress := st.Progress.Add(applied)
	newProgressRaw, err := json.Marshal(newProgress)
	if err != nil {
		return ContributeResponse{}, err
	}

	completed := newProgress.Meets(st.Cost)
	eraGain := 0
	var vanguardCoins int
	if completed {
		beaconActive := beaconExpiresAt != nil && beaconExpiresAt.After(time.Now().UTC())
		eraGain = ApplyBeaconEraBonus(25, beaconActive)
		if buffs, _, bErr := loadPlayerActiveBuffs(ctx, tx, playerID, beaconExpiresAt, time.Now().UTC()); bErr == nil && buffs.BuildEraPct > 0 {
			eraGain = applyPctBonus(eraGain, buffs.BuildEraPct)
		}
		if playerKin, kErr := loadPlayerKin(ctx, tx, playerID); kErr == nil && playerKin == "orc" {
			if st.Kind == "outpost" {
				eraGain, vanguardCoins = ApplyKinVanguardRewards(eraGain, 0, playerKin)
			} else {
				eraGain, _ = ApplyKinVanguardRewards(eraGain, 0, playerKin)
			}
		}
	}

	if _, err := tx.Exec(ctx, `
		UPDATE players
		SET resources = $1, era_score = era_score + $2, coins = coins + $4
		WHERE id = $3
	`, newPlayerResRaw, eraGain, playerID, vanguardCoins); err != nil {
		return ContributeResponse{}, fmt.Errorf("deduct player resources: %w", err)
	}
	if vanguardCoins > 0 {
		ref := structureID
		if err := recordCoinLedger(ctx, tx, playerID, vanguardCoins, "kin_vanguard", &ref); err != nil {
			return ContributeResponse{}, fmt.Errorf("record vanguard coin ledger: %w", err)
		}
	}
	if _, err := grantEraRewards(ctx, tx, playerID); err != nil {
		return ContributeResponse{}, err
	}

	appliedRaw, err := json.Marshal(applied)
	if err != nil {
		return ContributeResponse{}, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO structure_contributions (structure_id, player_id, resources)
		VALUES ($1, $2, $3)
	`, structureID, playerID, appliedRaw); err != nil {
		return ContributeResponse{}, fmt.Errorf("record contribution: %w", err)
	}
	if err := upsertStructureShare(ctx, tx, structureID, playerID, applied, 0); err != nil {
		return ContributeResponse{}, fmt.Errorf("record contribution share: %w", err)
	}
	sole, err := recomputeSoleFunded(ctx, tx, structureID, st.Kind)
	if err != nil {
		return ContributeResponse{}, err
	}
	st.SoleFunded = sole

	var ev eventbus.Event
	callerCaravanCoins := 0
	if completed {
		if st.Kind == "farm" || st.Kind == "workshop" || st.Kind == "academy" || st.Kind == "harbor" {
			err = tx.QueryRow(ctx, `
				UPDATE structures
				SET progress = $1, status = 'active', completed_at = now(), stored_food = 0, last_produced_at = now()
				WHERE id = $2
				RETURNING status, completed_at, last_produced_at
			`, newProgressRaw, structureID).Scan(&st.Status, &st.CompletedAt, &st.LastProducedAt)
			st.StoredFood = 0
		} else {
			err = tx.QueryRow(ctx, `
				UPDATE structures
				SET progress = $1, status = 'active', completed_at = now()
				WHERE id = $2
				RETURNING status, completed_at
			`, newProgressRaw, structureID).Scan(&st.Status, &st.CompletedAt)
		}
		if err != nil {
			return ContributeResponse{}, fmt.Errorf("complete structure: %w", err)
		}
		enrichFarmState(&st, time.Now().UTC())

		if st.Kind == "outpost" {
			claimCells, err := geo.GridDisk(st.H3Index, 1)
			if err != nil {
				return ContributeResponse{}, err
			}
			if _, err := tx.Exec(ctx, `
				UPDATE hexes
				SET owner_faction_id = $1
				WHERE h3_index = ANY($2) AND owner_faction_id IS NULL
			`, st.FactionID, claimCells); err != nil {
				return ContributeResponse{}, fmt.Errorf("claim outpost territory: %w", err)
			}
		}

		ev, err = insertRegionEvent(ctx, tx, parentH3, "StructureCompleted", map[string]any{
			"structure_id": st.ID,
			"h3_index":     st.H3Index,
			"kind":         st.Kind,
			"faction_id":   st.FactionID,
			"player_id":    playerID,
			"username":     username,
		})
		if err == nil {
			econCfg, cfgErr := LoadEconomyConfig(ctx, tx)
			if cfgErr != nil {
				return ContributeResponse{}, cfgErr
			}
			if econCfg.CaravanCoinReward > 0 {
				cRows, qErr := tx.Query(ctx, `
					SELECT player_id::text
					FROM structure_shares
					WHERE structure_id = $1 AND (wood + stone + food) > 0
				`, structureID)
				if qErr != nil {
					return ContributeResponse{}, fmt.Errorf("query caravan contributors: %w", qErr)
				}
				var contribIDs []string
				for cRows.Next() {
					var cid string
					if sErr := cRows.Scan(&cid); sErr != nil {
						cRows.Close()
						return ContributeResponse{}, sErr
					}
					contribIDs = append(contribIDs, cid)
				}
				cRows.Close()
				if rErr := cRows.Err(); rErr != nil {
					return ContributeResponse{}, rErr
				}
				sort.Strings(contribIDs)
				ref := structureID
				for _, cid := range contribIDs {
					if cid != playerID {
						if _, lErr := tx.Exec(ctx, `SELECT 1 FROM players WHERE id = $1 FOR UPDATE`, cid); lErr != nil {
							return ContributeResponse{}, fmt.Errorf("lock caravan contributor %s: %w", cid, lErr)
						}
					}
					if _, uErr := tx.Exec(ctx, `UPDATE players SET coins = coins + $1 WHERE id = $2`, econCfg.CaravanCoinReward, cid); uErr != nil {
						return ContributeResponse{}, fmt.Errorf("award caravan coins: %w", uErr)
					}
					if lErr := recordCoinLedger(ctx, tx, cid, econCfg.CaravanCoinReward, "coop_caravan", &ref); lErr != nil {
						return ContributeResponse{}, fmt.Errorf("record caravan coin ledger: %w", lErr)
					}
					if cid == playerID {
						callerCaravanCoins = econCfg.CaravanCoinReward
					}
				}
			}
		}
	} else {
		_, err = tx.Exec(ctx, `UPDATE structures SET progress = $1 WHERE id = $2`, newProgressRaw, structureID)
		if err != nil {
			return ContributeResponse{}, fmt.Errorf("update structure progress: %w", err)
		}

		ev, err = insertRegionEvent(ctx, tx, parentH3, "StructureContributed", map[string]any{
			"structure_id": st.ID,
			"h3_index":     st.H3Index,
			"kind":         st.Kind,
			"applied":      applied,
			"player_id":    playerID,
			"username":     username,
		})
	}
	if err != nil {
		return ContributeResponse{}, err
	}
	if err := incrementDailyContractTx(ctx, tx, playerID, "contribute_structure", 1, time.Now().UTC()); err != nil {
		return ContributeResponse{}, err
	}

	st.Progress = newProgress
	st.InTerritory = true
	st.Connected = completed
	if visibleTarget {
		updatedSlice := []domain.StructureDTO{st}
		if err := attachStructureShares(ctx, tx, playerID, updatedSlice); err != nil {
			return ContributeResponse{}, err
		}
		st = updatedSlice[0]
	}

	var frontierEv *eventbus.Event
	if completed {
		var fErr error
		frontierEv, fErr = maybeEnqueueFrontierExpansion(ctx, tx, st, parentH3, playerID, username)
		if fErr != nil {
			return ContributeResponse{}, fErr
		}
		if frontierEv != nil {
			if playerKin, kErr := loadPlayerKin(ctx, tx, playerID); kErr == nil && playerKin == "orc" {
				_, bonusCoins := ApplyKinVanguardRewards(0, 0, playerKin)
				if bonusCoins > 0 {
					if _, uErr := tx.Exec(ctx, `UPDATE players SET coins = coins + $1 WHERE id = $2`, bonusCoins, playerID); uErr != nil {
						return ContributeResponse{}, fmt.Errorf("award vanguard frontier coins: %w", uErr)
					}
					ref := st.ID
					if lErr := recordCoinLedger(ctx, tx, playerID, bonusCoins, "kin_vanguard", &ref); lErr != nil {
						return ContributeResponse{}, fmt.Errorf("record vanguard frontier coin ledger: %w", lErr)
					}
				}
			}
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return ContributeResponse{}, fmt.Errorf("commit contribute tx: %w", err)
	}

	s.bus.Publish(ctx, ev)
	if frontierEv != nil {
		s.bus.Publish(ctx, *frontierEv)
	}

	if !visibleTarget {
		// The contribution is intentionally durable through Remote Logistics, but
		// hidden-site state, actor IDs, rewards, and even the caller profile are
		// not returned. A later visible sync can reveal the committed result.
		return ContributeResponse{}, nil
	}
	profile, err := loadPlayerProfile(ctx, s.pool, playerID)
	if err != nil {
		return ContributeResponse{}, err
	}

	response := ContributeResponse{
		Structure: &st,
		Applied:   &applied,
		Completed: &completed,
		Player:    &profile,
	}
	if callerCaravanCoins != 0 {
		response.CoinsGained = &callerCaravanCoins
	}
	return response, nil
}

// HarvestFarm collects stockpiled Food from an active Polder Farm within interaction range (k <= 1).
func (s *StructureService) HarvestFarm(ctx context.Context, playerID, structureID string) (HarvestFarmResponse, error) {
	if _, err := uuid.Parse(structureID); err != nil {
		return HarvestFarmResponse{}, newAppError(http.StatusBadRequest, "invalid_structure_id", "structure id must be a UUID")
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return HarvestFarmResponse{}, fmt.Errorf("begin harvest farm tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Lock structure first, then player.
	var st domain.StructureDTO
	var costRaw, progressRaw []byte
	var rawStoredFood float64
	var parentH3 string
	err = tx.QueryRow(ctx, `
		SELECT st.id::text, st.h3_index, st.faction_id::text, st.builder_id::text, st.kind, st.status,
		       st.cost, st.progress, st.vision_radius, st.build_radius, st.level,
		       st.stored_food, st.last_produced_at, st.created_at, st.completed_at, h.parent_h3
		FROM structures st
		JOIN hexes h ON h.h3_index = st.h3_index
		WHERE st.id = $1
		FOR UPDATE OF st
	`, structureID).Scan(
		&st.ID, &st.H3Index, &st.FactionID, &st.BuilderID, &st.Kind, &st.Status,
		&costRaw, &progressRaw, &st.VisionRadius, &st.BuildRadius, &st.Level,
		&rawStoredFood, &st.LastProducedAt, &st.CreatedAt, &st.CompletedAt, &parentH3,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return HarvestFarmResponse{}, newAppError(http.StatusNotFound, "structure_not_found", "structure does not exist")
		}
		return HarvestFarmResponse{}, fmt.Errorf("lock farm: %w", err)
	}
	if err := json.Unmarshal(costRaw, &st.Cost); err != nil {
		return HarvestFarmResponse{}, err
	}
	if err := json.Unmarshal(progressRaw, &st.Progress); err != nil {
		return HarvestFarmResponse{}, err
	}

	var playerFactionID, username string
	var playerResRaw []byte
	var lastH3, homeStructureID *string
	var beaconExpiresAt *time.Time
	err = tx.QueryRow(ctx, `
		SELECT faction_id::text, username, resources, CASE WHEN `+freshVerifiedLocationSQL+` THEN last_h3 ELSE NULL END, home_structure_id::text, beacon_buff_expires_at
		FROM players
		WHERE id = $1
		FOR UPDATE
	`, playerID).Scan(&playerFactionID, &username, &playerResRaw, &lastH3, &homeStructureID, &beaconExpiresAt)
	if err != nil {
		return HarvestFarmResponse{}, fmt.Errorf("lock player for farm harvest: %w", err)
	}

	if st.FactionID != playerFactionID {
		return HarvestFarmResponse{}, newAppError(http.StatusForbidden, "wrong_faction", "you can only harvest your faction's farms")
	}
	if st.Kind != "farm" {
		return HarvestFarmResponse{}, newAppError(http.StatusBadRequest, "not_a_farm", "this structure is not a Polder Farm")
	}
	if st.Status != "active" {
		return HarvestFarmResponse{}, newAppError(http.StatusConflict, "structure_not_active", "complete construction on this farm before harvesting")
	}
	if calTitle, hasCal, _ := structureHasActiveCalamity(ctx, tx, st.ID); hasCal {
		return HarvestFarmResponse{}, newAppError(http.StatusConflict, "calamity_active", fmt.Sprintf("fix %s before harvesting this farm", calTitle))
	}
	if powered, pErr := isStructurePoweredNow(ctx, tx, st, time.Now().UTC()); pErr == nil && !powered {
		return HarvestFarmResponse{}, newAppError(http.StatusConflict, "structure_unpowered", "this Lv.3+ farm needs Electricity — build or refuel a Power Plant nearby")
	}
	if lastH3 == nil || *lastH3 == "" {
		return HarvestFarmResponse{}, newAppError(http.StatusBadRequest, "location_required", "report your location before harvesting farms")
	}
	dist, err := geo.GridDistance(*lastH3, st.H3Index)
	if err != nil || dist > s.cfg.InteractionRadius {
		return HarvestFarmResponse{}, newAppError(http.StatusForbidden, "too_far", "walk closer (k <= 1) to harvest this farm")
	}
	if err := authorizeVisibleStructureAction(ctx, tx, playerID, st); err != nil {
		return HarvestFarmResponse{}, err
	}

	now := time.Now().UTC()
	tb, tbErr := loadPlayerTechBonuses(ctx, tx, playerID, now)
	if tbErr != nil {
		return HarvestFarmResponse{}, tbErr
	}
	eff := EffectiveFarmFoodForLevel(rawStoredFood, st.LastProducedAt, st.Level, now)
	if (tb.FarmCapOverride > 0 || tb.FarmRateMultiplier > 1.0) && st.LastProducedAt != nil {
		elapsedHrs := math.Max(0, now.Sub(*st.LastProducedAt).Hours())
		farmCap := float64(FarmFoodCap)
		if tb.FarmCapOverride > 0 {
			farmCap = float64(tb.FarmCapOverride)
		}
		eff = math.Min(farmCap, rawStoredFood+elapsedHrs*FarmFoodPerHour*tb.FarmRateMultiplier)
	}
	baseHarvested := int(math.Floor(eff))
	if baseHarvested < 1 {
		return HarvestFarmResponse{}, newAppError(http.StatusBadRequest, "silo_empty", "farm silo has less than 1 Food ready to harvest")
	}
	rem := eff - float64(baseHarvested)

	stewardCovered, err := isPlayerStewardCoveringHex(ctx, tx, playerID, playerFactionID, homeStructureID, st.H3Index)
	if err != nil {
		return HarvestFarmResponse{}, err
	}
	harvested := baseHarvested
	stewardBonus := false
	if stewardCovered {
		if tb.StewardHarvestPct > 20 {
			harvested = applyPctBonus(baseHarvested, tb.StewardHarvestPct)
			stewardBonus = harvested > baseHarvested
		} else {
			harvested, stewardBonus = ApplyStewardFoodBonus(baseHarvested)
		}
	}
	if tb.GoldenAgeActive {
		harvested = applyPctBonus(harvested, 30)
	}
	buffs, _, err := loadPlayerActiveBuffs(ctx, tx, playerID, beaconExpiresAt, now)
	if err != nil {
		return HarvestFarmResponse{}, err
	}
	if stewardCovered && buffs.StewardAuraPct > 0 {
		harvested = applyPctBonus(harvested, buffs.StewardAuraPct)
	}
	relicBonus := false
	if buffs.FarmSiloPct > 0 {
		harvested = applyPctBonus(harvested, buffs.FarmSiloPct)
		relicBonus = true
	}
	if buffs.HarvestBonus > 0 {
		harvested += buffs.HarvestBonus
		relicBonus = true
	}
	if playerKin, kErr := loadPlayerKin(ctx, tx, playerID); kErr == nil {
		harvested = ApplyKinFarmFoodBonus(harvested, playerKin)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE structures
		SET stored_food = $1, last_produced_at = $2
		WHERE id = $3
	`, rem, now, structureID); err != nil {
		return HarvestFarmResponse{}, fmt.Errorf("update farm silo: %w", err)
	}

	var playerRes domain.Resources
	if err := json.Unmarshal(playerResRaw, &playerRes); err != nil {
		return HarvestFarmResponse{}, err
	}
	backpackCap := BackpackCapForHomeLevel(loadPlayerHomeLevel(ctx, tx, homeStructureID)) + buffs.BackpackCapBonus
	appliedFoodRes, _ := ClampGainToBackpack(playerRes, domain.Resources{Food: harvested}, backpackCap)
	if appliedFoodRes.Food <= 0 {
		return HarvestFarmResponse{}, newAppError(
			http.StatusConflict,
			"backpack_full",
			"Backpack full — deposit resources in a Warehouse or spend them",
		)
	}
	harvested = appliedFoodRes.Food
	newPlayerResRaw, err := json.Marshal(playerRes.Add(appliedFoodRes))
	if err != nil {
		return HarvestFarmResponse{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE players SET resources = $1 WHERE id = $2`, newPlayerResRaw, playerID); err != nil {
		return HarvestFarmResponse{}, fmt.Errorf("credit harvested farm food: %w", err)
	}

	tithe := FarmHarvestTithe(harvested)
	if tithe > 0 {
		econ, econErr := LoadFactionEconomy(ctx, tx, playerFactionID, nil)
		if econErr != nil {
			return HarvestFarmResponse{}, fmt.Errorf("load faction economy for farm tithe: %w", econErr)
		}
		if _, err := tx.Exec(ctx, `
			UPDATE factions
			SET granary_food = LEAST($1::double precision, granary_food + $2::double precision),
			    famine_started_at = CASE WHEN LEAST($1::double precision, granary_food + $2::double precision) > 0 THEN NULL ELSE famine_started_at END
			WHERE id = $3
		`, float64(econ.GranaryCap), float64(tithe), playerFactionID); err != nil {
			return HarvestFarmResponse{}, fmt.Errorf("credit farm harvest granary tithe: %w", err)
		}
	}

	ev, err := insertRegionEvent(ctx, tx, parentH3, "FarmHarvested", map[string]any{
		"structure_id":   st.ID,
		"h3_index":       st.H3Index,
		"food_harvested": harvested,
		"granary_tithe":  tithe,
		"steward_bonus":  stewardBonus,
		"player_id":      playerID,
		"username":       username,
	})
	if err != nil {
		return HarvestFarmResponse{}, err
	}

	terr, _, _, err := loadPlayerTerritory(ctx, tx, playerID, playerFactionID, homeStructureID, false)
	if err != nil {
		return HarvestFarmResponse{}, err
	}

	st.StoredFood = rem
	st.LastProducedAt = &now
	enrichFarmState(&st, now)
	st.Connected = terr.ConnectedIDs[st.ID]
	st.InTerritory = terr.ContainsHex(st.H3Index)
	farmSlice := []domain.StructureDTO{st}
	if err := attachStructureShares(ctx, tx, playerID, farmSlice); err != nil {
		return HarvestFarmResponse{}, err
	}
	st = farmSlice[0]

	if err := tx.Commit(ctx); err != nil {
		return HarvestFarmResponse{}, fmt.Errorf("commit harvest farm tx: %w", err)
	}

	s.bus.Publish(ctx, ev)

	profile, err := loadPlayerProfile(ctx, s.pool, playerID)
	if err != nil {
		return HarvestFarmResponse{}, err
	}
	return HarvestFarmResponse{
		Structure:           st,
		FoodHarvested:       harvested,
		GranaryTithe:        tithe,
		StewardBonusApplied: stewardBonus,
		RelicBonusApplied:   relicBonus,
		Player:              profile,
	}, nil
}

// DepositFood transfers personal Food into the shared Faction Granary at any active structure within k <= 1.
func (s *StructureService) DepositFood(ctx context.Context, playerID, structureID string, amount int) (DepositFoodResponse, error) {
	if _, err := uuid.Parse(structureID); err != nil {
		return DepositFoodResponse{}, newAppError(http.StatusBadRequest, "invalid_structure_id", "structure id must be a UUID")
	}
	if amount <= 0 || !fitsDatabaseInt(amount) {
		return DepositFoodResponse{}, newAppError(http.StatusBadRequest, "invalid_deposit", "deposit amount must be a positive database-sized integer")
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return DepositFoodResponse{}, fmt.Errorf("begin deposit food tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Resolve faction first without locking so we follow global lock order: factions -> structures -> players.
	var factionID, parentH3 string
	err = tx.QueryRow(ctx, `
		SELECT st.faction_id::text, h.parent_h3
		FROM structures st
		JOIN hexes h ON h.h3_index = st.h3_index
		WHERE st.id = $1
	`, structureID).Scan(&factionID, &parentH3)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return DepositFoodResponse{}, newAppError(http.StatusNotFound, "structure_not_found", "structure does not exist")
		}
		return DepositFoodResponse{}, fmt.Errorf("lookup structure faction: %w", err)
	}

	var granaryFood float64
	if err := tx.QueryRow(ctx, `SELECT granary_food FROM factions WHERE id = $1 FOR UPDATE`, factionID).Scan(&granaryFood); err != nil {
		return DepositFoodResponse{}, fmt.Errorf("lock faction: %w", err)
	}
	if granaryFood < 0 || math.IsNaN(granaryFood) || math.IsInf(granaryFood, 0) {
		return DepositFoodResponse{}, fmt.Errorf("invalid faction granary balance")
	}

	structRows, err := tx.Query(ctx, `
		SELECT id::text, h3_index, faction_id::text, builder_id::text, kind, status,
		       cost, progress, vision_radius, build_radius, level, stored_food, last_produced_at,
		       tax_coins_pending, is_for_sale, sale_price_coins, sale_resources_json, sole_funded,
		       created_at, completed_at
		FROM structures
		WHERE faction_id = $1
		ORDER BY created_at ASC
		FOR UPDATE
	`, factionID)
	if err != nil {
		return DepositFoodResponse{}, fmt.Errorf("lock faction structures: %w", err)
	}
	factionStructs, err := scanStructureRows(structRows)
	structRows.Close()
	if err != nil {
		return DepositFoodResponse{}, err
	}

	var target *domain.StructureDTO
	for i := range factionStructs {
		if factionStructs[i].ID == structureID {
			target = &factionStructs[i]
			break
		}
	}
	if target == nil {
		return DepositFoodResponse{}, newAppError(http.StatusNotFound, "structure_not_found", "structure does not exist")
	}

	var playerFactionID, username string
	var playerResRaw []byte
	var lastH3 *string
	var beaconExpiresAt *time.Time
	var eraScore, coins int
	err = tx.QueryRow(ctx, `
		SELECT faction_id::text, username, resources, CASE WHEN `+freshVerifiedLocationSQL+` THEN last_h3 ELSE NULL END, beacon_buff_expires_at, era_score, coins
		FROM players
		WHERE id = $1
		FOR UPDATE
	`, playerID).Scan(&playerFactionID, &username, &playerResRaw, &lastH3, &beaconExpiresAt, &eraScore, &coins)
	if err != nil {
		return DepositFoodResponse{}, fmt.Errorf("lock player for deposit: %w", err)
	}

	if target.FactionID != playerFactionID {
		return DepositFoodResponse{}, newAppError(http.StatusForbidden, "wrong_faction", "you can only deposit to your faction's structures")
	}
	if target.Status != "active" {
		return DepositFoodResponse{}, newAppError(http.StatusConflict, "structure_not_active", "structure must be active to receive Food deposits")
	}
	if lastH3 == nil || *lastH3 == "" {
		return DepositFoodResponse{}, newAppError(http.StatusBadRequest, "location_required", "report your location before depositing Food")
	}
	dist, err := geo.GridDistance(*lastH3, target.H3Index)
	if err != nil || dist > s.cfg.InteractionRadius {
		return DepositFoodResponse{}, newAppError(http.StatusForbidden, "too_far", "walk closer (k <= 1) to an active structure to deposit Food")
	}
	if err := authorizeVisibleStructureAction(ctx, tx, playerID, *target); err != nil {
		return DepositFoodResponse{}, err
	}

	_, _, granaryCap := ComputeFactionMetrics(factionStructs)
	space := int(math.Ceil(float64(granaryCap) - granaryFood - 1e-9))
	if space <= 0 {
		return DepositFoodResponse{}, newAppError(http.StatusConflict, "granary_full", "faction granary is already at full capacity")
	}

	deposited := amount
	if deposited > space {
		deposited = space
	}

	var playerRes domain.Resources
	if err := json.Unmarshal(playerResRaw, &playerRes); err != nil {
		return DepositFoodResponse{}, err
	}
	if playerRes.HasNegative() || eraScore < 0 || coins < 0 {
		return DepositFoodResponse{}, fmt.Errorf("invalid negative player balance")
	}
	if playerRes.Food < deposited {
		return DepositFoodResponse{}, newAppError(http.StatusBadRequest, "insufficient_resources", "not enough Food to deposit")
	}

	var existingFed int
	err = tx.QueryRow(ctx, `SELECT granary_food_fed FROM structure_shares WHERE structure_id = $1 AND player_id = $2 FOR UPDATE`, target.ID, playerID).Scan(&existingFed)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return DepositFoodResponse{}, fmt.Errorf("load existing granary share: %w", err)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		existingFed = 0
	}
	newFed, ok := checkedAddNonNegative(existingFed, deposited)
	if !ok || !fitsDatabaseInt(newFed) {
		return DepositFoodResponse{}, invalidTradeSize("deposit would overflow granary share")
	}

	beaconActive := beaconExpiresAt != nil && beaconExpiresAt.After(time.Now().UTC())
	eraGain := ApplyBeaconEraBonus(GranaryDepositEraReward(deposited), beaconActive)
	depositKin, _ := loadPlayerKin(ctx, tx, playerID)
	if depositKin == "orc" {
		eraGain, _ = ApplyKinVanguardRewards(eraGain, 0, depositKin)
	}
	alreadyMinted, err := getDailyCoinMint(ctx, tx, playerID, "granary_deposit")
	if err != nil {
		return DepositFoodResponse{}, err
	}
	if alreadyMinted < 0 {
		return DepositFoodResponse{}, fmt.Errorf("invalid granary daily mint balance")
	}
	granaryCoins, _, coinTaperExhausted := ComputeGranaryCoinTaper(deposited, alreadyMinted)
	halflingBonusCoins := KinGranaryOrNPCBonusCoins(depositKin)
	if buffs, _, bErr := loadPlayerActiveBuffs(ctx, tx, playerID, beaconExpiresAt, time.Now().UTC()); bErr == nil && buffs.GranaryCoinsBonus > 0 {
		halflingBonusCoins += buffs.GranaryCoinsBonus
	}
	newEraScore, ok := checkedAddNonNegative(eraScore, eraGain)
	if !ok || !fitsDatabaseInt(newEraScore) {
		return DepositFoodResponse{}, invalidTradeSize("deposit would overflow Era Score")
	}
	newCoins, ok := checkedCoinBalance(coins, granaryCoins+halflingBonusCoins)
	if !ok {
		return DepositFoodResponse{}, invalidTradeSize("deposit would overflow coin balance")
	}
	newGranary := math.Min(float64(granaryCap), granaryFood+float64(deposited))
	newPlayerRes, ok := addResourceAmountChecked(playerRes, "food", -deposited)
	if !ok {
		return DepositFoodResponse{}, invalidTradeSize("deposit would create an invalid resource balance")
	}
	newPlayerResRaw, err := json.Marshal(newPlayerRes)
	if err != nil {
		return DepositFoodResponse{}, err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE factions
		SET granary_food = $1, famine_started_at = NULL, last_decay_at = NULL
		WHERE id = $2
	`, newGranary, factionID); err != nil {
		return DepositFoodResponse{}, fmt.Errorf("update faction granary: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE players
		SET resources = $1, era_score = $2, coins = $3
		WHERE id = $4
	`, newPlayerResRaw, newEraScore, newCoins, playerID); err != nil {
		return DepositFoodResponse{}, fmt.Errorf("deduct player deposited food: %w", err)
	}
	if _, err := grantEraRewards(ctx, tx, playerID); err != nil {
		return DepositFoodResponse{}, err
	}
	if granaryCoins > 0 {
		if err := addDailyCoinMint(ctx, tx, playerID, "granary_deposit", granaryCoins); err != nil {
			return DepositFoodResponse{}, fmt.Errorf("update granary daily coin mint: %w", err)
		}
		ref := target.ID
		if err := recordCoinLedger(ctx, tx, playerID, granaryCoins, "granary_deposit", &ref); err != nil {
			return DepositFoodResponse{}, fmt.Errorf("record granary coin ledger: %w", err)
		}
	}
	if halflingBonusCoins > 0 {
		ref := target.ID
		if err := recordCoinLedger(ctx, tx, playerID, halflingBonusCoins, "kin_halfling_trade", &ref); err != nil {
			return DepositFoodResponse{}, fmt.Errorf("record halfling deposit coin ledger: %w", err)
		}
	}
	isTargetOwner := target.Kind == "hut" && target.BuilderID == playerID
	if !isTargetOwner {
		var hasOwnership bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS(
				SELECT 1 FROM structure_shares
				WHERE structure_id = $1 AND player_id = $2
				  AND (wood + stone + food) > 0
			)
		`, target.ID, playerID).Scan(&hasOwnership); err != nil {
			return DepositFoodResponse{}, fmt.Errorf("check structure ownership for granary feed: %w", err)
		}
		isTargetOwner = hasOwnership
	}
	if isTargetOwner {
		if err := upsertStructureShare(ctx, tx, target.ID, playerID, domain.Resources{}, deposited); err != nil {
			return DepositFoodResponse{}, fmt.Errorf("record granary feed share: %w", err)
		}
	}
	if err := incrementDailyContractTx(ctx, tx, playerID, "deposit_food", deposited, time.Now().UTC()); err != nil {
		return DepositFoodResponse{}, fmt.Errorf("update deposit contract: %w", err)
	}

	ev, err := insertRegionEvent(ctx, tx, parentH3, "GranaryDeposited", map[string]any{
		"structure_id":   target.ID,
		"h3_index":       target.H3Index,
		"food_deposited": deposited,
		"era_gained":     eraGain,
		"player_id":      playerID,
		"username":       username,
	})
	if err != nil {
		return DepositFoodResponse{}, err
	}

	econ, err := LoadFactionEconomy(ctx, tx, factionID, factionStructs)
	if err != nil {
		return DepositFoodResponse{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return DepositFoodResponse{}, fmt.Errorf("commit deposit food tx: %w", err)
	}

	s.bus.Publish(ctx, ev)

	profile, err := loadPlayerProfile(ctx, s.pool, playerID)
	if err != nil {
		return DepositFoodResponse{}, err
	}
	return DepositFoodResponse{
		StructureID:        structureID,
		FoodDeposited:      deposited,
		EraScoreGained:     eraGain,
		CoinsGained:        granaryCoins,
		CoinTaperExhausted: coinTaperExhausted,
		FactionEconomy:     econ,
		Player:             profile,
	}, nil
}
