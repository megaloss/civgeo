package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"

	"civ-server/internal/domain"
	"github.com/jackc/pgx/v5"
)

// KinSpec defines one playable Kin's identity, visual palette, and perk summary.
type KinSpec struct {
	ID          string
	Name        string
	Title       string
	Palette     string
	PerkSummary string
}

var kinCatalog = []KinSpec{
	{
		ID:          "elf",
		Name:        "Woodland Elves",
		Title:       "Emerald & Gold",
		Palette:     "#2E9E52",
		PerkSummary: "+10% walk distance credit & +1 Wood on tree chops",
	},
	{
		ID:          "dwarf",
		Name:        "Hearth Dwarves",
		Title:       "Terracotta & Brass",
		Palette:     "#C85A38",
		PerkSummary: "+1 Stone on boulders/quarries & -10% Wood/Stone on own blueprints",
	},
	{
		ID:          "halfling",
		Name:        "Polder Halflings",
		Title:       "Honey & Red Cap",
		Palette:     "#E8A838",
		PerkSummary: "+10% Food on food nodes & Farms, +1 Coin on Granary & NPC trades",
	},
	{
		ID:          "riverkin",
		Name:        "Riverkin",
		Title:       "Aqua & Coral",
		Palette:     "#2AA8C8",
		PerkSummary: "Better Canal Fishing odds & +10% Coins on Trails & Wandering Spawns",
	},
	{
		ID:          "arcankin",
		Name:        "Arcankin",
		Title:       "Indigo & Cyan",
		Palette:     "#4840A8",
		PerkSummary: "+15% Science on Civic Study & first-hex finds, -5% Tech Science cost",
	},
	{
		ID:          "orc",
		Name:        "Vanguard Orcs",
		Title:       "Crimson & Bronze",
		Palette:     "#C83838",
		PerkSummary: "+15% Era & +5 Coins on Storms, Frontier Expansions, and Outposts",
	},
}

var kinByID = func() map[string]KinSpec {
	m := make(map[string]KinSpec, len(kinCatalog))
	for _, k := range kinCatalog {
		m[k.ID] = k
	}
	return m
}()

// IsValidKin reports whether kin matches one of the 6 playable Kin IDs.
func IsValidKin(kin string) bool {
	_, ok := kinByID[strings.TrimSpace(strings.ToLower(kin))]
	return ok
}

// GetKinSpec returns the catalog entry for a Kin ID.
func GetKinSpec(kin string) (KinSpec, bool) {
	spec, ok := kinByID[strings.TrimSpace(strings.ToLower(kin))]
	return spec, ok
}

// ListKinOptions returns DTOs describing all 6 playable Kin.
func ListKinOptions() []domain.KinOptionDTO {
	out := make([]domain.KinOptionDTO, 0, len(kinCatalog))
	for _, k := range kinCatalog {
		out = append(out, domain.KinOptionDTO{
			ID:               k.ID,
			Name:             k.Name,
			Title:            k.Title,
			Palette:          k.Palette,
			PerkSummary:      k.PerkSummary,
			PreviewSpriteKey: fmt.Sprintf("kin_%s_t1", k.ID),
		})
	}
	return out
}

// AvatarTierForEra maps player Era (1..7) to avatar visual evolution tier (1..4).
func AvatarTierForEra(era int) int {
	switch {
	case era <= 2:
		return 1
	case era <= 4:
		return 2
	case era <= 6:
		return 3
	default:
		return 4
	}
}

// AvatarSpriteKey returns the Minish Cap sprite key for a Kin and Era, or "" when unset.
func AvatarSpriteKey(kin string, era int) string {
	norm := strings.TrimSpace(strings.ToLower(kin))
	if !IsValidKin(norm) {
		return ""
	}
	return fmt.Sprintf("kin_%s_t%d", norm, AvatarTierForEra(era))
}

func ceilPctBonus(base, pct int) int {
	if base <= 0 || pct <= 0 {
		return base
	}
	bonus := int(math.Ceil(float64(base) * float64(pct) / 100.0))
	if bonus < 1 {
		bonus = 1
	}
	return base + bonus
}

func floorPctDiscount(base, pct int) int {
	if base <= 0 || pct <= 0 {
		return base
	}
	discounted := int(math.Floor(float64(base) * float64(100-pct) / 100.0))
	if discounted < 1 {
		return 1
	}
	return discounted
}

// ApplyKinWalkDistance applies the Woodland Elves +10% distance credit perk.
func ApplyKinWalkDistance(meters float64, kin string) float64 {
	if meters <= 0 || kin != "elf" {
		return meters
	}
	return meters * 1.10
}

// ApplyKinBlueprintCost applies the Hearth Dwarves -10% Wood/Stone blueprint cost perk.
func ApplyKinBlueprintCost(cost domain.Resources, kin string) domain.Resources {
	if kin != "dwarf" {
		return cost
	}
	return domain.Resources{
		Food:    cost.Food,
		Wood:    floorPctDiscount(cost.Wood, 10),
		Stone:   floorPctDiscount(cost.Stone, 10),
		Science: cost.Science,
	}
}

// ApplyKinTechScienceCost applies the Arcankin -5% Tech Tree Science cost perk.
func ApplyKinTechScienceCost(scienceCost int, kin string) int {
	if kin != "arcankin" {
		return scienceCost
	}
	return floorPctDiscount(scienceCost, 5)
}

// ApplyKinHarvestBonus applies Kin gathering bonuses to fixed hex resource nodes.
func ApplyKinHarvestBonus(node string, yields domain.Resources, kin string) (domain.Resources, bool) {
	switch kin {
	case "elf":
		if node == "tree_oak" || node == "tree_pine" {
			yields.Wood++
			return yields, true
		}
	case "dwarf":
		if node == "rock_boulder" || node == "rock_quarry" {
			yields.Stone++
			return yields, true
		}
	case "halfling":
		if strings.HasPrefix(node, "food_") && yields.Food > 0 {
			yields.Food = ceilPctBonus(yields.Food, 10)
			return yields, true
		}
	case "arcankin":
		if node == "civic_study" && yields.Science > 0 {
			yields.Science = ceilPctBonus(yields.Science, 15)
			return yields, true
		}
	}
	return yields, false
}

// ApplyKinFarmFoodBonus applies the Polder Halflings +10% Food perk on Polder Farm harvests.
func ApplyKinFarmFoodBonus(food int, kin string) int {
	if kin != "halfling" || food <= 0 {
		return food
	}
	return ceilPctBonus(food, 10)
}

// RollFishingCatchForKin uses improved jackpot/driftwood thresholds for Riverkin anglers.
func RollFishingCatchForKin(roll float64, kin string) (domain.Resources, int, string, string) {
	if kin == "riverkin" {
		switch {
		case roll >= 0.85:
			return domain.Resources{Food: 8, Science: 5}, 8, "Golden Koi & Canal Relic", "JACKPOT! Riverkin instinct caught a shimmering golden koi & sunken trinket! (+8 Food, +5 Science, +8 Era)"
		case roll >= 0.72:
			return domain.Resources{Food: 3, Wood: 4, Stone: 2}, 4, "Sunken Driftwood & Stones", "Lucky haul! Riverkin skill pulled up timber and river stones! (+3 Food, +4 Wood, +2 Stone, +4 Era)"
		}
	}
	return RollFishingCatch(roll)
}

// ApplyKinFirstHexScience applies the Arcankin +15% Science perk on first-hex discovery bonuses.
func ApplyKinFirstHexScience(science int, kin string) int {
	if kin != "arcankin" || science <= 0 {
		return science
	}
	return ceilPctBonus(science, 15)
}

// ApplyKinTrailOrWanderingCoins applies the Riverkin +10% Coins perk on Trails and Wandering Spawns.
func ApplyKinTrailOrWanderingCoins(coins int, kin string) int {
	if kin != "riverkin" || coins <= 0 {
		return coins
	}
	return ceilPctBonus(coins, 10)
}

// KinGranaryOrNPCBonusCoins returns the Polder Halflings +1 Coin bonus on Granary deposits and NPC trades.
func KinGranaryOrNPCBonusCoins(kin string) int {
	if kin == "halfling" {
		return 1
	}
	return 0
}

// ApplyKinVanguardRewards applies the Vanguard Orcs +15% Era and +5 Coins perk on Storms, Frontier Expansions, and Outposts.
func ApplyKinVanguardRewards(era, coins int, kin string) (int, int) {
	if kin != "orc" {
		return era, coins
	}
	return ceilPctBonus(era, 15), coins + 5
}

func loadPlayerKin(ctx context.Context, q querier, playerID string) (string, error) {
	var kin string
	err := q.QueryRow(ctx, `SELECT COALESCE(kin, '') FROM players WHERE id = $1`, playerID).Scan(&kin)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", newAppError(http.StatusNotFound, "player_not_found", "player does not exist")
		}
		return "", fmt.Errorf("load player kin: %w", err)
	}
	return kin, nil
}

// ChooseKin assigns a Kin once for an existing player whose kin is currently NULL.
func (s *AuthService) ChooseKin(ctx context.Context, playerID, kin string) (domain.PlayerProfile, error) {
	norm := strings.TrimSpace(strings.ToLower(kin))
	if !IsValidKin(norm) {
		return domain.PlayerProfile{}, newAppError(http.StatusBadRequest, "invalid_kin", "kin must be one of: elf, dwarf, halfling, riverkin, arcankin, orc")
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return domain.PlayerProfile{}, fmt.Errorf("begin choose kin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var currentKin *string
	if err := tx.QueryRow(ctx, `SELECT kin FROM players WHERE id = $1 FOR UPDATE`, playerID).Scan(&currentKin); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.PlayerProfile{}, newAppError(http.StatusNotFound, "player_not_found", "player does not exist")
		}
		return domain.PlayerProfile{}, fmt.Errorf("lock player for kin choice: %w", err)
	}
	if currentKin != nil && *currentKin != "" {
		return domain.PlayerProfile{}, newAppError(http.StatusConflict, "kin_already_chosen", "kin has already been selected for this account")
	}
	if _, err := tx.Exec(ctx, `UPDATE players SET kin = $1 WHERE id = $2`, norm, playerID); err != nil {
		return domain.PlayerProfile{}, fmt.Errorf("update player kin: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.PlayerProfile{}, fmt.Errorf("commit choose kin tx: %w", err)
	}
	return loadPlayerProfile(ctx, s.pool, playerID)
}
