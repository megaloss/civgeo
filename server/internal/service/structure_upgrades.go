package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"time"

	"civ-server/internal/domain"
	"civ-server/internal/eventbus"
	"civ-server/internal/geo"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	PassiveCollectCapHours = 72.0
	CourierThresholdHours  = 36.0 // 50% of 72h cap
	UpgradeEraReward       = 25
	CollectEraReward       = 2
)

// StructureUpgradeSpec defines the requirements and stat changes for upgrading an active non-hut structure.
type StructureUpgradeSpec struct {
	Kind            string
	NextLevel       int
	Title           string
	RequiredTech    string
	Cost            domain.Resources
	CoinCost        int
	NewVisionRadius int
	NewBuildRadius  int
}

var structureUpgradeSpecs = []StructureUpgradeSpec{
	// Agriculture
	{Kind: "farm", NextLevel: 2, Title: "Windmill Estate", RequiredTech: "irrigation", Cost: domain.Resources{Wood: 55, Stone: 35}, NewVisionRadius: 2, NewBuildRadius: 5},
	{Kind: "farm", NextLevel: 3, Title: "Greenhouse Complex", RequiredTech: "steam_workshops", Cost: domain.Resources{Wood: 85, Stone: 65}, CoinCost: 25, NewVisionRadius: 2, NewBuildRadius: 6},
	// Industry
	{Kind: "workshop", NextLevel: 2, Title: "Steam Factory", RequiredTech: "steam_workshops", Cost: domain.Resources{Wood: 60, Stone: 50}, CoinCost: 20, NewVisionRadius: 2, NewBuildRadius: 5},
	{Kind: "workshop", NextLevel: 3, Title: "Solar Fab", RequiredTech: "electric_mobility", Cost: domain.Resources{Wood: 90, Stone: 80}, CoinCost: 40, NewVisionRadius: 2, NewBuildRadius: 6},
	// Storage
	{Kind: "warehouse", NextLevel: 2, Title: "Grand Depot", RequiredTech: "masonry", Cost: domain.Resources{Wood: 60, Stone: 45}, CoinCost: 15, NewVisionRadius: 1, NewBuildRadius: 5},
	// Knowledge
	{Kind: "academy", NextLevel: 2, Title: "Grand University", RequiredTech: "antiquities", Cost: domain.Resources{Wood: 65, Stone: 65}, CoinCost: 25, NewVisionRadius: 3, NewBuildRadius: 8},
	{Kind: "academy", NextLevel: 3, Title: "Research Institute", RequiredTech: "research_university", Cost: domain.Resources{Wood: 100, Stone: 100}, CoinCost: 50, NewVisionRadius: 4, NewBuildRadius: 10},
	// Commerce
	{Kind: "market", NextLevel: 2, Title: "Guild Exchange", RequiredTech: "banking", Cost: domain.Resources{Wood: 60, Stone: 50}, CoinCost: 30, NewVisionRadius: 3, NewBuildRadius: 6},
	{Kind: "market", NextLevel: 3, Title: "World Exchange", RequiredTech: "telegraph_exchange", Cost: domain.Resources{Wood: 95, Stone: 85}, CoinCost: 60, NewVisionRadius: 3, NewBuildRadius: 8},
	// Harbor
	{Kind: "harbor", NextLevel: 2, Title: "Canal Lock & Tollhouse", RequiredTech: "banking", Cost: domain.Resources{Wood: 60, Stone: 45}, CoinCost: 20, NewVisionRadius: 3, NewBuildRadius: 6},
	{Kind: "harbor", NextLevel: 3, Title: "Hydro Grid", RequiredTech: "arcology_grid", Cost: domain.Resources{Wood: 95, Stone: 80}, CoinCost: 45, NewVisionRadius: 3, NewBuildRadius: 8},
	// Frontier
	{Kind: "watchtower", NextLevel: 2, Title: "Stone Keep", RequiredTech: "grand_architecture", Cost: domain.Resources{Wood: 45, Stone: 45}, NewVisionRadius: 3, NewBuildRadius: 10},
	{Kind: "watchtower", NextLevel: 3, Title: "Radar Tower", RequiredTech: "regional_radar", Cost: domain.Resources{Wood: 70, Stone: 75}, CoinCost: 30, NewVisionRadius: 5, NewBuildRadius: 12},
	{Kind: "outpost", NextLevel: 2, Title: "Walled Burgh", RequiredTech: "urban_planning", Cost: domain.Resources{Food: 40, Wood: 75, Stone: 65}, CoinCost: 25, NewVisionRadius: 4, NewBuildRadius: 15},
	{Kind: "outpost", NextLevel: 3, Title: "Rail Station", RequiredTech: "railways", Cost: domain.Resources{Food: 60, Wood: 110, Stone: 95}, CoinCost: 50, NewVisionRadius: 5, NewBuildRadius: 18},
	// Civic
	{Kind: "monument", NextLevel: 2, Title: "Civic Cathedral", RequiredTech: "urban_planning", Cost: domain.Resources{Food: 50, Wood: 85, Stone: 110}, CoinCost: 40, NewVisionRadius: 3, NewBuildRadius: 28},
	{Kind: "monument", NextLevel: 3, Title: "Horizon Spire", RequiredTech: "horizon_spire", Cost: domain.Resources{Food: 100, Wood: 160, Stone: 180}, CoinCost: 120, NewVisionRadius: 5, NewBuildRadius: 32},
	// Hospitality
	{Kind: "tavern", NextLevel: 2, Title: "Grand Tavern", RequiredTech: "urban_planning", Cost: domain.Resources{Food: 30, Wood: 70, Stone: 55}, CoinCost: 30, NewVisionRadius: 3, NewBuildRadius: 6},
	{Kind: "tavern", NextLevel: 3, Title: "Wayfarer's Guildhall", RequiredTech: "telegraph_exchange", Cost: domain.Resources{Food: 45, Wood: 105, Stone: 85}, CoinCost: 60, NewVisionRadius: 3, NewBuildRadius: 8},
	// Power Grid
	{Kind: "power_plant", NextLevel: 2, Title: "Coal Power Station", RequiredTech: "electric_mobility", Cost: domain.Resources{Wood: 70, Stone: 70, Coal: 15}, CoinCost: 35, NewVisionRadius: 2, NewBuildRadius: 6},
	{Kind: "power_plant", NextLevel: 3, Title: "Solar Array & Battery", RequiredTech: "arcology_grid", Cost: domain.Resources{Wood: 85, Stone: 95, Coal: 30}, CoinCost: 60, NewVisionRadius: 3, NewBuildRadius: 7},
	{Kind: "power_plant", NextLevel: 4, Title: "Starlight Core", RequiredTech: "master_architect", Cost: domain.Resources{Wood: 120, Stone: 140, Coal: 50}, CoinCost: 120, NewVisionRadius: 4, NewBuildRadius: 9},
}

// FindNextStructureUpgrade returns the upgrade specification for (kind, currentLevel + 1).
func FindNextStructureUpgrade(kind string, currentLevel int) (StructureUpgradeSpec, bool) {
	target := currentLevel + 1
	for _, spec := range structureUpgradeSpecs {
		if spec.Kind == kind && spec.NextLevel == target {
			return spec, true
		}
	}
	return StructureUpgradeSpec{}, false
}

// LevelMultiplier returns the passive output multiplier for a structure level.
func LevelMultiplier(level int) float64 {
	switch {
	case level >= 3:
		return 2.3
	case level == 2:
		return 1.6
	default:
		return 1.0
	}
}

// ComputePassiveStructureOutput computes accrued resources & coins for workshop, academy, or harbor.
func ComputePassiveStructureOutput(kind string, level int, elapsedHours float64) (domain.Resources, int) {
	if elapsedHours <= 0 {
		return domain.Resources{}, 0
	}
	if elapsedHours > PassiveCollectCapHours {
		elapsedHours = PassiveCollectCapHours
	}
	mult := LevelMultiplier(level)
	switch kind {
	case "workshop":
		return domain.Resources{
			Wood:  int(math.Floor(elapsedHours * 1.5 * mult)),
			Stone: int(math.Floor(elapsedHours * 1.0 * mult)),
		}, 0
	case "academy":
		return domain.Resources{
			Science: int(math.Floor(elapsedHours * 0.8 * mult)),
		}, 0
	case "harbor":
		return domain.Resources{
			Food: int(math.Floor(elapsedHours * 1.2 * mult)),
		}, int(math.Floor(elapsedHours * 0.4 * mult))
	default:
		return domain.Resources{}, 0
	}
}

// UpgradeStructureResponse is returned after upgrading an active non-hut structure.
type UpgradeStructureResponse struct {
	Structure      domain.StructureDTO  `json:"structure"`
	Title          string               `json:"title"`
	EraScoreGained int                  `json:"era_score_gained"`
	Player         domain.PlayerProfile `json:"player"`
}

// CollectStructureResponse is returned after collecting passive output from workshop/academy/harbor.
type CollectStructureResponse struct {
	Structure            domain.StructureDTO  `json:"structure"`
	Collected            domain.Resources     `json:"collected"`
	CoinsGained          int                  `json:"coins_gained"`
	OwnersDelivered      domain.Resources     `json:"owners_delivered"`
	OwnersCoinsDelivered int                  `json:"owners_coins_delivered,omitempty"`
	CourierFeeApplied    bool                 `json:"courier_fee_applied,omitempty"`
	EraScoreGained       int                  `json:"era_score_gained"`
	Player               domain.PlayerProfile `json:"player"`
}

// SplitPassiveAmount splits a single accrued integer amount into a 25% collector's
// courier fee and 75% owner pool.
func SplitPassiveAmount(total int) (courierFee, ownerPool int) {
	return SplitPassiveAmountWithFee(total, 0.25)
}

// SplitPassiveAmountWithFee splits total using feeRatio (e.g. 0.25 base, up to 0.40 with Relic).
func SplitPassiveAmountWithFee(total int, feeRatio float64) (courierFee, ownerPool int) {
	if total <= 0 {
		return 0, 0
	}
	if total == 1 {
		return 0, 1
	}
	if feeRatio < 0.05 {
		feeRatio = 0.05
	}
	if feeRatio > 0.75 {
		feeRatio = 0.75
	}
	courierFee = int(math.Floor(float64(total) * feeRatio))
	if courierFee < 1 {
		courierFee = 1
	}
	if courierFee >= total {
		courierFee = total - 1
	}
	return courierFee, total - courierFee
}

// allocateOwnerShares divides ownerPool proportionally by MaintenanceScore, placing any
// rounding remainder onto the top owner (index 0 in the ranked slice).
func allocateOwnerShares(ownerPool int, owners []domain.StructureShareDTO) map[string]int {
	out := make(map[string]int, len(owners))
	if ownerPool <= 0 || len(owners) == 0 {
		return out
	}
	totalScore := 0.0
	for _, o := range owners {
		if o.MaintenanceScore > 0 {
			totalScore += o.MaintenanceScore
		}
	}
	if totalScore <= 0 {
		out[owners[0].PlayerID] = ownerPool
		return out
	}
	assigned := 0
	for _, o := range owners {
		if o.MaintenanceScore <= 0 {
			continue
		}
		share := int(math.Floor(float64(ownerPool) * (o.MaintenanceScore / totalScore)))
		if share > 0 {
			out[o.PlayerID] += share
			assigned += share
		}
	}
	if rem := ownerPool - assigned; rem > 0 {
		out[owners[0].PlayerID] += rem
	}
	return out
}

// UpgradeStructure preserves the legacy route by starting two-step upgrade scaffolding.
func (s *StructureService) UpgradeStructure(ctx context.Context, playerID, structureID string) (UpgradeStructureResponse, error) {
	return s.StartStructureUpgrade(ctx, playerID, structureID)
}

func resolveMajorOwnerID(ctx context.Context, tx pgx.Tx, structureID, fallbackBuilderID string) (string, error) {
	var ownerID string
	err := tx.QueryRow(ctx, `
		SELECT player_id::text
		FROM structure_shares
		WHERE structure_id = $1 AND (wood + stone + food) > 0
		ORDER BY (wood + stone + food + granary_food_fed * 1.5) DESC,
		         (wood + stone + food) DESC,
		         updated_at ASC,
		         player_id ASC
		LIMIT 1
	`, structureID).Scan(&ownerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return fallbackBuilderID, nil
	}
	if err != nil {
		return "", err
	}
	return ownerID, nil
}

// StartStructureUpgrade places an active non-hut structure into 'upgrading' scaffolding.
// Only the major owner (top wood+stone+food contributor, fallback builder_id) with the required tech may start it.
func (s *StructureService) StartStructureUpgrade(ctx context.Context, playerID, structureID string) (UpgradeStructureResponse, error) {
	if _, err := uuid.Parse(structureID); err != nil {
		return UpgradeStructureResponse{}, newAppError(http.StatusBadRequest, "invalid_structure_id", "structure id must be a UUID")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return UpgradeStructureResponse{}, fmt.Errorf("begin start upgrade tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var st domain.StructureDTO
	var costRaw, progRaw []byte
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
		&costRaw, &progRaw, &st.VisionRadius, &st.BuildRadius, &st.Level,
		&st.StoredFood, &st.LastProducedAt, &st.CreatedAt, &st.CompletedAt, &parentH3,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return UpgradeStructureResponse{}, newAppError(http.StatusNotFound, "structure_not_found", "structure does not exist")
		}
		return UpgradeStructureResponse{}, err
	}
	if st.Kind == "hut" {
		return UpgradeStructureResponse{}, newAppError(http.StatusBadRequest, "use_home_upgrade", "use Home Hut upgrade for your personal Home")
	}
	if st.Status != "active" {
		return UpgradeStructureResponse{}, newAppError(http.StatusConflict, "structure_not_active", "structure must be active to start an upgrade")
	}
	if calTitle, hasCal, _ := structureHasActiveCalamity(ctx, tx, st.ID); hasCal {
		return UpgradeStructureResponse{}, newAppError(http.StatusConflict, "calamity_active", fmt.Sprintf("fix %s before starting an upgrade", calTitle))
	}

	var factionID, username string
	var lastH3, homeID *string
	if err := tx.QueryRow(ctx, `
		SELECT faction_id::text, username, home_structure_id::text,
		       CASE WHEN `+freshVerifiedLocationSQL+` THEN last_h3 ELSE NULL END
		FROM players WHERE id = $1 FOR UPDATE
	`, playerID).Scan(&factionID, &username, &homeID, &lastH3); err != nil {
		return UpgradeStructureResponse{}, err
	}
	if factionID != st.FactionID {
		return UpgradeStructureResponse{}, newAppError(http.StatusForbidden, "wrong_faction", "you can only upgrade your faction's structures")
	}
	if lastH3 == nil || *lastH3 == "" {
		return UpgradeStructureResponse{}, newAppError(http.StatusBadRequest, "location_required", "report your location before upgrading structures")
	}
	dist, err := geo.GridDistance(*lastH3, st.H3Index)
	if err != nil || dist > s.cfg.InteractionRadius {
		return UpgradeStructureResponse{}, newAppError(http.StatusForbidden, "too_far", "walk closer (k <= 1) to start an upgrade")
	}
	if err := authorizeVisibleStructureAction(ctx, tx, playerID, st); err != nil {
		return UpgradeStructureResponse{}, err
	}

	// Only the major owner (highest build share, fallback builder_id) may start upgrade scaffolding.
	majorOwnerID, err := resolveMajorOwnerID(ctx, tx, st.ID, st.BuilderID)
	if err != nil {
		return UpgradeStructureResponse{}, err
	}
	if majorOwnerID != playerID {
		return UpgradeStructureResponse{}, newAppError(http.StatusForbidden, "owner_required_for_upgrade", "only the major owner can start upgrading this structure")
	}

	spec, ok := FindNextStructureUpgrade(st.Kind, st.Level)
	if !ok {
		return UpgradeStructureResponse{}, newAppError(http.StatusBadRequest, "max_level_reached", "this structure is already at max level")
	}
	if spec.RequiredTech != "" {
		var hasTech bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM player_techs WHERE player_id = $1 AND tech_id = $2)`, playerID, spec.RequiredTech).Scan(&hasTech); err != nil {
			return UpgradeStructureResponse{}, err
		}
		if !hasTech {
			title := spec.RequiredTech
			if tSpec, found := findTechSpec(spec.RequiredTech); found {
				title = tSpec.Title
			}
			return UpgradeStructureResponse{}, newAppError(http.StatusForbidden, "tech_required", fmt.Sprintf("research %s in the Tech Tree to upgrade to %s", title, spec.Title))
		}
	}

	upgCostRaw, _ := json.Marshal(spec.Cost)
	emptyProgRaw := []byte(`{"food":0,"wood":0,"stone":0,"science":0}`)
	targetLv := st.Level + 1
	if _, err := tx.Exec(ctx, `
		UPDATE structures
		SET status = 'upgrading',
		    upgrade_target_level = $1,
		    upgrade_cost = $2,
		    upgrade_progress = $3,
		    upgrade_coin_cost = $4,
		    upgrade_coin_progress = 0
		WHERE id = $5
	`, targetLv, upgCostRaw, emptyProgRaw, spec.CoinCost, st.ID); err != nil {
		return UpgradeStructureResponse{}, err
	}

	ev, err := insertRegionEvent(ctx, tx, parentH3, "StructureUpgradeStarted", map[string]any{
		"structure_id": st.ID,
		"h3_index":     st.H3Index,
		"kind":         st.Kind,
		"username":     username,
	})
	if err != nil {
		return UpgradeStructureResponse{}, err
	}
	st.Status = "upgrading"
	_ = json.Unmarshal(costRaw, &st.Cost)
	_ = json.Unmarshal(progRaw, &st.Progress)
	if err := populateStructureTerritoryAndShares(ctx, tx, playerID, factionID, homeID, &st); err != nil {
		return UpgradeStructureResponse{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return UpgradeStructureResponse{}, err
	}
	if s.bus != nil {
		s.bus.Publish(ctx, ev)
	}
	profile, err := loadPlayerProfile(ctx, s.pool, playerID)
	if err != nil {
		return UpgradeStructureResponse{}, err
	}
	return UpgradeStructureResponse{
		Structure: st,
		Title:     spec.Title,
		Player:    profile,
	}, nil
}

// ContributeUpgradeResponse is returned after contributing resources or coins to upgrade scaffolding.
type ContributeUpgradeResponse struct {
	Structure      domain.StructureDTO  `json:"structure"`
	Applied        domain.Resources     `json:"applied"`
	CoinsApplied   int                  `json:"coins_applied"`
	Completed      bool                 `json:"completed"`
	EraScoreGained int                  `json:"era_score_gained"`
	Player         domain.PlayerProfile `json:"player"`
}

// ContributeUpgrade accepts partial or full contributions to an 'upgrading' structure.
func (s *StructureService) ContributeUpgrade(ctx context.Context, playerID, structureID string, offer domain.Resources, offerCoins int) (ContributeUpgradeResponse, error) {
	if _, err := uuid.Parse(structureID); err != nil {
		return ContributeUpgradeResponse{}, newAppError(http.StatusBadRequest, "invalid_structure_id", "structure id must be a UUID")
	}
	if offer.HasNegative() || offerCoins < 0 {
		return ContributeUpgradeResponse{}, newAppError(http.StatusBadRequest, "invalid_amount", "contributions must be non-negative")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ContributeUpgradeResponse{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var st domain.StructureDTO
	var costRaw, progRaw, upgCostRaw, upgProgRaw []byte
	var targetLv *int
	var upgCoinCost, upgCoinProg int
	var parentH3 string
	err = tx.QueryRow(ctx, `
		SELECT st.id::text, st.h3_index, st.faction_id::text, st.builder_id::text, st.kind, st.status,
		       st.cost, st.progress, st.vision_radius, st.build_radius, st.level,
		       st.stored_food, st.last_produced_at, st.created_at, st.completed_at,
		       st.upgrade_target_level, st.upgrade_cost, st.upgrade_progress,
		       COALESCE(st.upgrade_coin_cost, 0), COALESCE(st.upgrade_coin_progress, 0),
		       h.parent_h3
		FROM structures st
		JOIN hexes h ON h.h3_index = st.h3_index
		WHERE st.id = $1
		FOR UPDATE OF st
	`, structureID).Scan(
		&st.ID, &st.H3Index, &st.FactionID, &st.BuilderID, &st.Kind, &st.Status,
		&costRaw, &progRaw, &st.VisionRadius, &st.BuildRadius, &st.Level,
		&st.StoredFood, &st.LastProducedAt, &st.CreatedAt, &st.CompletedAt,
		&targetLv, &upgCostRaw, &upgProgRaw, &upgCoinCost, &upgCoinProg, &parentH3,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ContributeUpgradeResponse{}, newAppError(http.StatusNotFound, "structure_not_found", "structure does not exist")
		}
		return ContributeUpgradeResponse{}, err
	}
	if st.Status != "upgrading" || targetLv == nil {
		return ContributeUpgradeResponse{}, newAppError(http.StatusConflict, "not_upgrading", "this structure does not have active upgrade scaffolding")
	}

	var factionID, username string
	var playerResRaw []byte
	var playerCoins int
	var lastH3, homeID *string
	if err := tx.QueryRow(ctx, `
		SELECT faction_id::text, username, resources, coins, home_structure_id::text,
		       CASE WHEN `+freshVerifiedLocationSQL+` THEN last_h3 ELSE NULL END
		FROM players WHERE id = $1 FOR UPDATE
	`, playerID).Scan(&factionID, &username, &playerResRaw, &playerCoins, &homeID, &lastH3); err != nil {
		return ContributeUpgradeResponse{}, err
	}
	if factionID != st.FactionID {
		return ContributeUpgradeResponse{}, newAppError(http.StatusForbidden, "wrong_faction", "you can only upgrade your faction's structures")
	}
	if lastH3 == nil || *lastH3 == "" {
		return ContributeUpgradeResponse{}, newAppError(http.StatusBadRequest, "location_required", "report your location before contributing")
	}
	dist, err := geo.GridDistance(*lastH3, st.H3Index)
	if err != nil || dist > s.cfg.InteractionRadius {
		return ContributeUpgradeResponse{}, newAppError(http.StatusForbidden, "too_far", "walk closer (k <= 1) to contribute to this upgrade")
	}
	if err := authorizeVisibleStructureAction(ctx, tx, playerID, st); err != nil {
		return ContributeUpgradeResponse{}, err
	}

	var playerRes, upgCost, upgProg domain.Resources
	_ = json.Unmarshal(playerResRaw, &playerRes)
	_ = json.Unmarshal(upgCostRaw, &upgCost)
	_ = json.Unmarshal(upgProgRaw, &upgProg)

	applied := offer.ClampToRemaining(upgCost, upgProg)
	if applied.Food > playerRes.Food {
		applied.Food = playerRes.Food
	}
	if applied.Wood > playerRes.Wood {
		applied.Wood = playerRes.Wood
	}
	if applied.Stone > playerRes.Stone {
		applied.Stone = playerRes.Stone
	}
	if applied.Science > playerRes.Science {
		applied.Science = playerRes.Science
	}
	remCoins := max(0, upgCoinCost-upgCoinProg)
	coinsApplied := offerCoins
	if coinsApplied > remCoins {
		coinsApplied = remCoins
	}
	if coinsApplied > playerCoins {
		coinsApplied = playerCoins
	}
	if !applied.HasPositive() && coinsApplied <= 0 {
		return ContributeUpgradeResponse{}, newAppError(http.StatusBadRequest, "nothing_contributed", "no needed resources or Coins available to contribute")
	}

	newPlayerResRaw, _ := json.Marshal(playerRes.Sub(applied))
	if _, err := tx.Exec(ctx, `UPDATE players SET resources = $1, coins = coins - $2 WHERE id = $3`, newPlayerResRaw, coinsApplied, playerID); err != nil {
		return ContributeUpgradeResponse{}, err
	}
	if coinsApplied > 0 {
		ref := st.ID
		if err := recordCoinLedger(ctx, tx, playerID, -coinsApplied, "structure_upgrade", &ref); err != nil {
			return ContributeUpgradeResponse{}, err
		}
	}
	appliedRaw, _ := json.Marshal(applied)
	if _, err := tx.Exec(ctx, `
		INSERT INTO structure_upgrade_contributions (structure_id, player_id, resources, coins)
		VALUES ($1, $2, $3, $4)
	`, st.ID, playerID, appliedRaw, coinsApplied); err != nil {
		return ContributeUpgradeResponse{}, err
	}
	if err := upsertStructureShare(ctx, tx, st.ID, playerID, applied, 0); err != nil {
		return ContributeUpgradeResponse{}, err
	}

	newProg := upgProg.Add(applied)
	newCoinProg := upgCoinProg + coinsApplied
	completed := newProg.Meets(upgCost) && newCoinProg >= upgCoinCost
	eraGained := 0
	var ev eventbus.Event

	if completed {
		spec, _ := FindNextStructureUpgrade(st.Kind, st.Level)
		newVision := st.VisionRadius
		newBuild := st.BuildRadius
		if spec.NewVisionRadius > newVision {
			newVision = spec.NewVisionRadius
		}
		if spec.NewBuildRadius > newBuild {
			newBuild = spec.NewBuildRadius
		}
		newLevel := *targetLv
		if _, err := tx.Exec(ctx, `
			UPDATE structures
			SET status = 'active',
			    level = $1,
			    vision_radius = $2,
			    build_radius = $3,
			    last_produced_at = now(),
			    upgrade_target_level = NULL,
			    upgrade_cost = NULL,
			    upgrade_progress = NULL,
			    upgrade_coin_cost = 0,
			    upgrade_coin_progress = 0
			WHERE id = $4
		`, newLevel, newVision, newBuild, st.ID); err != nil {
			return ContributeUpgradeResponse{}, err
		}
		_, _ = tx.Exec(ctx, `DELETE FROM structure_upgrade_contributions WHERE structure_id = $1`, st.ID)
		_, _ = recomputeSoleFunded(ctx, tx, st.ID, st.Kind)
		eraGained = UpgradeEraReward
		if buffs, _, bErr := loadPlayerActiveBuffs(ctx, tx, playerID, nil, time.Now().UTC()); bErr == nil && buffs.BuildEraPct > 0 {
			eraGained = applyPctBonus(eraGained, buffs.BuildEraPct)
		}
		if _, err := tx.Exec(ctx, `UPDATE players SET era_score = era_score + $1 WHERE id = $2`, eraGained, playerID); err != nil {
			return ContributeUpgradeResponse{}, err
		}
		_, _ = grantEraRewards(ctx, tx, playerID)
		now := time.Now().UTC()
		st.Status = "active"
		st.Level = newLevel
		st.VisionRadius = newVision
		st.BuildRadius = newBuild
		st.LastProducedAt = &now
		ev, err = insertRegionEvent(ctx, tx, parentH3, "StructureUpgraded", map[string]any{
			"structure_id": st.ID,
			"h3_index":     st.H3Index,
			"kind":         st.Kind,
			"new_level":    newLevel,
			"title":        spec.Title,
			"username":     username,
		})
	} else {
		newProgRaw, _ := json.Marshal(newProg)
		if _, err := tx.Exec(ctx, `
			UPDATE structures
			SET upgrade_progress = $1, upgrade_coin_progress = $2
			WHERE id = $3
		`, newProgRaw, newCoinProg, st.ID); err != nil {
			return ContributeUpgradeResponse{}, err
		}
		ev, err = insertRegionEvent(ctx, tx, parentH3, "StructureContributed", map[string]any{
			"structure_id": st.ID,
			"h3_index":     st.H3Index,
			"kind":         st.Kind,
			"username":     username,
		})
	}
	if err != nil {
		return ContributeUpgradeResponse{}, err
	}
	_ = json.Unmarshal(costRaw, &st.Cost)
	_ = json.Unmarshal(progRaw, &st.Progress)
	if err := populateStructureTerritoryAndShares(ctx, tx, playerID, factionID, homeID, &st); err != nil {
		return ContributeUpgradeResponse{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ContributeUpgradeResponse{}, err
	}
	if s.bus != nil {
		s.bus.Publish(ctx, ev)
	}
	profile, err := loadPlayerProfile(ctx, s.pool, playerID)
	if err != nil {
		return ContributeUpgradeResponse{}, err
	}
	return ContributeUpgradeResponse{
		Structure:      st,
		Applied:        applied,
		CoinsApplied:   coinsApplied,
		Completed:      completed,
		EraScoreGained: eraGained,
		Player:         profile,
	}, nil
}

// CancelStructureUpgrade cancels active upgrade scaffolding (owner only, k <= 1) and
// refunds 100% of every contributor's resources and coins.
func (s *StructureService) CancelStructureUpgrade(ctx context.Context, playerID, structureID string) (UpgradeStructureResponse, error) {
	if _, err := uuid.Parse(structureID); err != nil {
		return UpgradeStructureResponse{}, newAppError(http.StatusBadRequest, "invalid_structure_id", "structure id must be a UUID")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return UpgradeStructureResponse{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var st domain.StructureDTO
	var costRaw, progRaw []byte
	err = tx.QueryRow(ctx, `
		SELECT st.id::text, st.h3_index, st.faction_id::text, st.builder_id::text, st.kind, st.status,
		       st.cost, st.progress, st.vision_radius, st.build_radius, st.level,
		       st.stored_food, st.last_produced_at, st.created_at, st.completed_at
		FROM structures st
		WHERE st.id = $1
		FOR UPDATE OF st
	`, structureID).Scan(
		&st.ID, &st.H3Index, &st.FactionID, &st.BuilderID, &st.Kind, &st.Status,
		&costRaw, &progRaw, &st.VisionRadius, &st.BuildRadius, &st.Level,
		&st.StoredFood, &st.LastProducedAt, &st.CreatedAt, &st.CompletedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return UpgradeStructureResponse{}, newAppError(http.StatusNotFound, "structure_not_found", "structure does not exist")
		}
		return UpgradeStructureResponse{}, err
	}
	if st.Status != "upgrading" {
		return UpgradeStructureResponse{}, newAppError(http.StatusConflict, "not_upgrading", "this structure does not have active upgrade scaffolding")
	}

	var factionID string
	var lastH3, homeID *string
	if err := tx.QueryRow(ctx, `
		SELECT faction_id::text, home_structure_id::text,
		       CASE WHEN `+freshVerifiedLocationSQL+` THEN last_h3 ELSE NULL END
		FROM players WHERE id = $1 FOR UPDATE
	`, playerID).Scan(&factionID, &homeID, &lastH3); err != nil {
		return UpgradeStructureResponse{}, err
	}
	if factionID != st.FactionID {
		return UpgradeStructureResponse{}, newAppError(http.StatusForbidden, "wrong_faction", "wrong faction")
	}
	if lastH3 == nil || *lastH3 == "" {
		return UpgradeStructureResponse{}, newAppError(http.StatusBadRequest, "location_required", "report your location first")
	}
	if d, dErr := geo.GridDistance(*lastH3, st.H3Index); dErr != nil || d > s.cfg.InteractionRadius {
		return UpgradeStructureResponse{}, newAppError(http.StatusForbidden, "too_far", "walk closer (k <= 1) to cancel upgrade scaffolding")
	}
	majorOwnerID, err := resolveMajorOwnerID(ctx, tx, st.ID, st.BuilderID)
	if err != nil {
		return UpgradeStructureResponse{}, err
	}
	if majorOwnerID != playerID {
		return UpgradeStructureResponse{}, newAppError(http.StatusForbidden, "owner_required_for_upgrade", "only the major owner can cancel this upgrade")
	}

	// Refund 100% of every contributor's resources & coins from structure_upgrade_contributions.
	cRows, err := tx.Query(ctx, `
		SELECT player_id::text, resources, coins
		FROM structure_upgrade_contributions
		WHERE structure_id = $1
	`, st.ID)
	if err != nil {
		return UpgradeStructureResponse{}, err
	}
	type refundRow struct {
		pid   string
		res   domain.Resources
		coins int
	}
	refunds := map[string]refundRow{}
	for cRows.Next() {
		var pid string
		var raw []byte
		var c int
		if sErr := cRows.Scan(&pid, &raw, &c); sErr != nil {
			cRows.Close()
			return UpgradeStructureResponse{}, sErr
		}
		var r domain.Resources
		_ = json.Unmarshal(raw, &r)
		cur := refunds[pid]
		cur.pid = pid
		cur.res = cur.res.Add(r)
		cur.coins += c
		refunds[pid] = cur
	}
	cRows.Close()
	for pid, ref := range refunds {
		var pRaw []byte
		if err := tx.QueryRow(ctx, `SELECT resources FROM players WHERE id = $1 FOR UPDATE`, pid).Scan(&pRaw); err != nil {
			continue
		}
		var pr domain.Resources
		_ = json.Unmarshal(pRaw, &pr)
		if pid == playerID {
			if err := checkBackpackFits(ctx, tx, pid, pr, ref.res, time.Now().UTC()); err != nil {
				return UpgradeStructureResponse{}, err
			}
		}
		updRaw, _ := json.Marshal(pr.Add(ref.res))
		if _, err := tx.Exec(ctx, `UPDATE players SET resources = $1, coins = coins + $2 WHERE id = $3`, updRaw, ref.coins, pid); err != nil {
			return UpgradeStructureResponse{}, err
		}
		if ref.coins > 0 {
			sref := st.ID
			_ = recordCoinLedger(ctx, tx, pid, ref.coins, "upgrade_refund", &sref)
		}
		// Reverse equity shares granted by the cancelled upgrade contributions.
		_, _ = tx.Exec(ctx, `
			UPDATE structure_shares
			SET wood = GREATEST(0, wood - $1),
			    stone = GREATEST(0, stone - $2),
			    food = GREATEST(0, food - $3),
			    updated_at = now()
			WHERE structure_id = $4 AND player_id = $5
		`, ref.res.Wood, ref.res.Stone, ref.res.Food, st.ID, pid)
	}
	_, _ = tx.Exec(ctx, `DELETE FROM structure_upgrade_contributions WHERE structure_id = $1`, st.ID)
	if _, err := tx.Exec(ctx, `
		UPDATE structures
		SET status = 'active',
		    upgrade_target_level = NULL,
		    upgrade_cost = NULL,
		    upgrade_progress = NULL,
		    upgrade_coin_cost = 0,
		    upgrade_coin_progress = 0
		WHERE id = $1
	`, st.ID); err != nil {
		return UpgradeStructureResponse{}, err
	}
	_, _ = recomputeSoleFunded(ctx, tx, st.ID, st.Kind)
	st.Status = "active"
	_ = json.Unmarshal(costRaw, &st.Cost)
	_ = json.Unmarshal(progRaw, &st.Progress)
	if err := populateStructureTerritoryAndShares(ctx, tx, playerID, factionID, homeID, &st); err != nil {
		return UpgradeStructureResponse{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return UpgradeStructureResponse{}, err
	}
	profile, err := loadPlayerProfile(ctx, s.pool, playerID)
	if err != nil {
		return UpgradeStructureResponse{}, err
	}
	return UpgradeStructureResponse{
		Structure: st,
		Player:    profile,
	}, nil
}

// CollectStructureOutput collects passive output from an active workshop, academy, or harbor within k <= 1.
func (s *StructureService) CollectStructureOutput(ctx context.Context, playerID, structureID string) (CollectStructureResponse, error) {
	res, ev, err := s.collectStructureOutputWithScale(ctx, playerID, structureID, 1.0, false)
	if err != nil {
		return CollectStructureResponse{}, err
	}
	if s.bus != nil {
		s.bus.Publish(ctx, ev)
	}
	return res, nil
}

func (s *StructureService) collectStructureOutputWithScale(
	ctx context.Context,
	playerID, structureID string,
	autopilotScale float64,
	isAutopilot bool,
) (CollectStructureResponse, eventbus.Event, error) {
	if _, err := uuid.Parse(structureID); err != nil {
		return CollectStructureResponse{}, eventbus.Event{}, newAppError(http.StatusBadRequest, "invalid_structure_id", "structure id must be a UUID")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return CollectStructureResponse{}, eventbus.Event{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var st domain.StructureDTO
	var costRaw, progRaw []byte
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
		&costRaw, &progRaw, &st.VisionRadius, &st.BuildRadius, &st.Level,
		&st.StoredFood, &st.LastProducedAt, &st.CreatedAt, &st.CompletedAt, &parentH3,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return CollectStructureResponse{}, eventbus.Event{}, newAppError(http.StatusNotFound, "structure_not_found", "structure does not exist")
		}
		return CollectStructureResponse{}, eventbus.Event{}, err
	}
	if st.Kind != "workshop" && st.Kind != "academy" && st.Kind != "harbor" && st.Kind != "tavern" {
		return CollectStructureResponse{}, eventbus.Event{}, newAppError(http.StatusBadRequest, "not_collectible", "this structure does not produce collectible output")
	}
	if st.Status != "active" {
		return CollectStructureResponse{}, eventbus.Event{}, newAppError(http.StatusConflict, "structure_not_active", "complete construction before collecting")
	}
	if calTitle, hasCal, _ := structureHasActiveCalamity(ctx, tx, st.ID); hasCal {
		return CollectStructureResponse{}, eventbus.Event{}, newAppError(http.StatusConflict, "calamity_active", fmt.Sprintf("fix %s before collecting output", calTitle))
	}
	if powered, pErr := isStructurePoweredNow(ctx, tx, st, time.Now().UTC()); pErr == nil && !powered {
		return CollectStructureResponse{}, eventbus.Event{}, newAppError(http.StatusConflict, "structure_unpowered", "this Lv.3+ structure needs Electricity — build or refuel a Power Plant nearby")
	}

	var factionID, username string
	var playerResRaw []byte
	var lastH3 *string
	var homeID *string
	if err := tx.QueryRow(ctx, `
		SELECT faction_id::text, username, resources, home_structure_id::text,
		       CASE WHEN `+freshVerifiedLocationSQL+` THEN last_h3 ELSE NULL END
		FROM players WHERE id = $1 FOR UPDATE
	`, playerID).Scan(&factionID, &username, &playerResRaw, &homeID, &lastH3); err != nil {
		return CollectStructureResponse{}, eventbus.Event{}, err
	}
	if factionID != st.FactionID {
		return CollectStructureResponse{}, eventbus.Event{}, newAppError(http.StatusForbidden, "wrong_faction", "you can only collect from your faction's structures")
	}
	if lastH3 == nil || *lastH3 == "" {
		return CollectStructureResponse{}, eventbus.Event{}, newAppError(http.StatusBadRequest, "location_required", "report your location before collecting")
	}
	dist, err := geo.GridDistance(*lastH3, st.H3Index)
	if err != nil || dist > s.cfg.InteractionRadius {
		return CollectStructureResponse{}, eventbus.Event{}, newAppError(http.StatusForbidden, "too_far", "walk closer (k <= 1) to collect output")
	}
	if err := authorizeVisibleStructureAction(ctx, tx, playerID, st); err != nil {
		return CollectStructureResponse{}, eventbus.Event{}, err
	}

	// Roadside Inn collects pending visitor Coins directly for its Steward / major owner.
	if st.Kind == "tavern" {
		majorOwnerID, mErr := resolveMajorOwnerID(ctx, tx, st.ID, st.BuilderID)
		if mErr != nil {
			return CollectStructureResponse{}, eventbus.Event{}, mErr
		}
		if majorOwnerID != playerID {
			return CollectStructureResponse{}, eventbus.Event{}, newAppError(http.StatusForbidden, "not_steward", "only this Inn's Steward can collect visitor Coins")
		}
		var pending int
		if err := tx.QueryRow(ctx, `SELECT tax_coins_pending FROM structures WHERE id = $1`, st.ID).Scan(&pending); err != nil {
			return CollectStructureResponse{}, eventbus.Event{}, err
		}
		if pending <= 0 {
			return CollectStructureResponse{}, eventbus.Event{}, newAppError(http.StatusBadRequest, "output_empty", "no visitor Coins ready yet — check back after teammates pass by")
		}
		if _, err := tx.Exec(ctx, `UPDATE structures SET tax_coins_pending = 0 WHERE id = $1`, st.ID); err != nil {
			return CollectStructureResponse{}, eventbus.Event{}, err
		}
		if _, err := tx.Exec(ctx, `UPDATE players SET coins = coins + $1 WHERE id = $2`, pending, playerID); err != nil {
			return CollectStructureResponse{}, eventbus.Event{}, err
		}
		ref := st.ID
		if err := recordCoinLedger(ctx, tx, playerID, pending, "tavern_income", &ref); err != nil {
			return CollectStructureResponse{}, eventbus.Event{}, err
		}
		st.TaxCoinsPending = 0
		_ = json.Unmarshal(costRaw, &st.Cost)
		_ = json.Unmarshal(progRaw, &st.Progress)
		if err := populateStructureTerritoryAndShares(ctx, tx, playerID, factionID, homeID, &st); err != nil {
			return CollectStructureResponse{}, eventbus.Event{}, err
		}
		ev, _ := insertRegionEvent(ctx, tx, parentH3, "StructureCollected", map[string]any{
			"structure_id": st.ID,
			"h3_index":     st.H3Index,
			"kind":         st.Kind,
			"username":     username,
		})
		return CollectStructureResponse{
			Structure:   st,
			CoinsGained: pending,
		}, ev, nil
	}

	// Load ownership shares before checking the non-owner 50% threshold.
	shareRows, err := tx.Query(ctx, `
		SELECT ss.structure_id::text, ss.player_id::text, p.username,
		       ss.wood, ss.stone, ss.food, ss.granary_food_fed, p.last_location_at, ss.updated_at
		FROM structure_shares ss
		JOIN players p ON p.id = ss.player_id
		WHERE ss.structure_id = $1
	`, st.ID)
	if err != nil {
		return CollectStructureResponse{}, eventbus.Event{}, err
	}
	var shareRecords []ShareRecord
	for shareRows.Next() {
		var sr ShareRecord
		if sErr := shareRows.Scan(
			&sr.StructureID, &sr.PlayerID, &sr.Username,
			&sr.Wood, &sr.Stone, &sr.Food, &sr.GranaryFoodFed,
			&sr.LastLocationAt, &sr.UpdatedAt,
		); sErr != nil {
			shareRows.Close()
			return CollectStructureResponse{}, eventbus.Event{}, sErr
		}
		shareRecords = append(shareRecords, sr)
	}
	shareRows.Close()
	if err := shareRows.Err(); err != nil {
		return CollectStructureResponse{}, eventbus.Event{}, err
	}
	_, _, _, myScore, _, rankedOwners := ComputeStructureShares(shareRecords, playerID)
	if len(rankedOwners) == 0 {
		rankedOwners = []domain.StructureShareDTO{{
			PlayerID:         st.BuilderID,
			MaintenanceScore: 1,
			SharePercent:     100,
		}}
	}
	isOwner := myScore > 0 || st.BuilderID == playerID
	isSoleOwner := len(rankedOwners) == 1 && rankedOwners[0].PlayerID == playerID

	now := time.Now().UTC()
	baseTime := st.CreatedAt
	if st.LastProducedAt != nil {
		baseTime = *st.LastProducedAt
	} else if st.CompletedAt != nil {
		baseTime = *st.CompletedAt
	}
	elapsedHours := math.Max(0, now.Sub(baseTime).Hours())
	if !isOwner && elapsedHours < CourierThresholdHours {
		hoursLeft := int(math.Ceil(CourierThresholdHours - elapsedHours))
		return CollectStructureResponse{}, eventbus.Event{}, newAppError(
			http.StatusConflict,
			"courier_threshold_not_met",
			fmt.Sprintf("non-owners can collect once 50%% full (%dh left)", max(1, hoursLeft)),
		)
	}
	outRes, outCoins := ComputePassiveStructureOutput(st.Kind, st.Level, elapsedHours)
	if !outRes.HasPositive() && outCoins <= 0 {
		return CollectStructureResponse{}, eventbus.Event{}, newAppError(http.StatusBadRequest, "output_empty", "no output ready yet — check back later")
	}

	stewardCovered, _ := isPlayerStewardCoveringHex(ctx, tx, playerID, factionID, homeID, st.H3Index)
	tb, _ := loadPlayerTechBonuses(ctx, tx, playerID, now)
	buffs, _, _ := loadPlayerActiveBuffs(ctx, tx, playerID, nil, now)
	if stewardCovered {
		pct := tb.StewardHarvestPct + buffs.StewardAuraPct
		outRes = ApplyPercentBonus(outRes, pct)
	}
	if isOwner && buffs.PassiveCollectPct > 0 {
		outRes = ApplyPercentBonus(outRes, buffs.PassiveCollectPct)
		outCoins = applyPctBonus(outCoins, buffs.PassiveCollectPct)
	}
	if tb.GoldenAgeActive {
		outRes = ApplyPercentBonus(outRes, 30)
		outCoins = applyPctBonus(outCoins, 30)
	}

	collectorRes := outRes
	collectorCoins := outCoins
	var ownersDelivered domain.Resources
	ownersCoinsDelivered := 0
	ownerResPayouts := map[string]domain.Resources{}
	ownerCoinPayouts := map[string]int{}
	courierFeeApplied := false

	if !isSoleOwner {
		courierFeeApplied = true
		feeRatio := 0.25 + float64(buffs.CourierFeePct)/100.0
		cFood, oFood := SplitPassiveAmountWithFee(outRes.Food, feeRatio)
		cWood, oWood := SplitPassiveAmountWithFee(outRes.Wood, feeRatio)
		cStone, oStone := SplitPassiveAmountWithFee(outRes.Stone, feeRatio)
		cSci, oSci := SplitPassiveAmountWithFee(outRes.Science, feeRatio)
		cCoins, oCoins := SplitPassiveAmountWithFee(outCoins, feeRatio)
		collectorRes = domain.Resources{Food: cFood, Wood: cWood, Stone: cStone, Science: cSci}
		collectorCoins = cCoins

		for pid, amt := range allocateOwnerShares(oFood, rankedOwners) {
			r := ownerResPayouts[pid]
			r.Food += amt
			ownerResPayouts[pid] = r
		}
		for pid, amt := range allocateOwnerShares(oWood, rankedOwners) {
			r := ownerResPayouts[pid]
			r.Wood += amt
			ownerResPayouts[pid] = r
		}
		for pid, amt := range allocateOwnerShares(oStone, rankedOwners) {
			r := ownerResPayouts[pid]
			r.Stone += amt
			ownerResPayouts[pid] = r
		}
		for pid, amt := range allocateOwnerShares(oSci, rankedOwners) {
			r := ownerResPayouts[pid]
			r.Science += amt
			ownerResPayouts[pid] = r
		}
		for pid, amt := range allocateOwnerShares(oCoins, rankedOwners) {
			ownerCoinPayouts[pid] += amt
		}

		if selfRes, ok := ownerResPayouts[playerID]; ok {
			collectorRes = collectorRes.Add(selfRes)
			delete(ownerResPayouts, playerID)
		}
		if selfCoins, ok := ownerCoinPayouts[playerID]; ok {
			collectorCoins += selfCoins
			delete(ownerCoinPayouts, playerID)
		}
	}

	if isAutopilot {
		collectorRes = scaleAutopilotResources(collectorRes, autopilotScale)
		collectorCoins = scaleAutopilotInt(collectorCoins, autopilotScale)
	}

	var playerRes domain.Resources
	if err := json.Unmarshal(playerResRaw, &playerRes); err != nil {
		return CollectStructureResponse{}, eventbus.Event{}, err
	}
	backpackCap := BackpackCapForHomeLevel(loadPlayerHomeLevel(ctx, tx, homeID)) + buffs.BackpackCapBonus
	appliedCollectorRes, _ := ClampGainToBackpack(playerRes, collectorRes, backpackCap)
	if PhysicalResourceTotal(collectorRes) > 0 && collectorRes.Science == 0 && collectorCoins <= 0 &&
		PhysicalResourceTotal(appliedCollectorRes) == 0 && len(ownerResPayouts) == 0 && len(ownerCoinPayouts) == 0 {
		return CollectStructureResponse{}, eventbus.Event{}, newAppError(
			http.StatusConflict,
			"backpack_full",
			"Backpack full — deposit resources in a Warehouse or spend them",
		)
	}

	if _, err := tx.Exec(ctx, `UPDATE structures SET last_produced_at = $1 WHERE id = $2`, now, st.ID); err != nil {
		return CollectStructureResponse{}, eventbus.Event{}, err
	}
	st.LastProducedAt = &now
	_ = json.Unmarshal(costRaw, &st.Cost)
	_ = json.Unmarshal(progRaw, &st.Progress)
	if err := populateStructureTerritoryAndShares(ctx, tx, playerID, factionID, homeID, &st); err != nil {
		return CollectStructureResponse{}, eventbus.Event{}, err
	}

	eraReward := CollectEraReward
	if isAutopilot {
		eraReward = scaleAutopilotInt(CollectEraReward, autopilotScale)
	}
	newResRaw, err := json.Marshal(playerRes.Add(appliedCollectorRes))
	if err != nil {
		return CollectStructureResponse{}, eventbus.Event{}, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE players SET resources = $1, coins = coins + $2, era_score = era_score + $3 WHERE id = $4
	`, newResRaw, collectorCoins, eraReward, playerID); err != nil {
		return CollectStructureResponse{}, eventbus.Event{}, err
	}
	if collectorCoins > 0 {
		ref := st.ID
		if err := recordCoinLedger(ctx, tx, playerID, collectorCoins, "harbor_income", &ref); err != nil {
			return CollectStructureResponse{}, eventbus.Event{}, err
		}
	}

	// Credit non-collector owners directly (soft-overflowing their backpack caps).
	ownerIDs := make(map[string]struct{}, len(ownerResPayouts)+len(ownerCoinPayouts))
	for pid := range ownerResPayouts {
		ownerIDs[pid] = struct{}{}
	}
	for pid := range ownerCoinPayouts {
		ownerIDs[pid] = struct{}{}
	}
	for pid := range ownerIDs {
		oRes := ownerResPayouts[pid]
		oCoins := ownerCoinPayouts[pid]
		var oRaw []byte
		if err := tx.QueryRow(ctx, `SELECT resources FROM players WHERE id = $1 FOR UPDATE`, pid).Scan(&oRaw); err != nil {
			continue
		}
		var existing domain.Resources
		if err := json.Unmarshal(oRaw, &existing); err != nil {
			continue
		}
		updatedRaw, err := json.Marshal(existing.Add(oRes))
		if err != nil {
			continue
		}
		if _, err := tx.Exec(ctx, `UPDATE players SET resources = $1, coins = coins + $2 WHERE id = $3`, updatedRaw, oCoins, pid); err != nil {
			return CollectStructureResponse{}, eventbus.Event{}, err
		}
		if oCoins > 0 {
			ref := st.ID
			if err := recordCoinLedger(ctx, tx, pid, oCoins, "harbor_income", &ref); err != nil {
				return CollectStructureResponse{}, eventbus.Event{}, err
			}
		}
		ownersDelivered = ownersDelivered.Add(oRes)
		ownersCoinsDelivered += oCoins
	}

	if _, err := grantEraRewards(ctx, tx, playerID); err != nil {
		return CollectStructureResponse{}, eventbus.Event{}, err
	}
	ev, err := insertRegionEvent(ctx, tx, parentH3, "StructureCollected", map[string]any{
		"structure_id": st.ID,
		"h3_index":     st.H3Index,
		"username":     username,
		"kind":         st.Kind,
	})
	if err != nil {
		return CollectStructureResponse{}, eventbus.Event{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return CollectStructureResponse{}, eventbus.Event{}, err
	}
	profile, err := loadPlayerProfile(ctx, s.pool, playerID)
	if err != nil {
		return CollectStructureResponse{}, eventbus.Event{}, err
	}
	return CollectStructureResponse{
		Structure:            st,
		Collected:            appliedCollectorRes,
		CoinsGained:          collectorCoins,
		OwnersDelivered:      ownersDelivered,
		OwnersCoinsDelivered: ownersCoinsDelivered,
		CourierFeeApplied:    courierFeeApplied,
		EraScoreGained:       eraReward,
		Player:               profile,
	}, ev, nil
}
