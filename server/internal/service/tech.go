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

	"civ-server/internal/domain"
	"civ-server/internal/eventbus"
	"github.com/jackc/pgx/v5"
)

const (
	GoldenAgeDuration   = 48 * time.Hour
	TechEraReward       = 15
	FutureTechEraReward = 50
	MaxFutureTechMastery = 25
)

// TechSpec describes a single researchable technology across Eras I-VII.
type TechSpec struct {
	ID               string
	Era              int
	EraName          string
	Title            string
	Subtitle         string
	Description      string
	SpriteKey        string
	ScienceCost      int
	CoinCost         int
	FoodCost         int
	Prereqs          []string
	UnlocksStructure string
	Repeatable       bool
}

// TechCatalog holds the full 7-Era Tech Tree.
var TechCatalog = []TechSpec{
	// Era I — Settler (0+)
	{
		ID:               "agriculture",
		Era:              1,
		EraName:          "Settler",
		Title:            "Agriculture",
		Subtitle:         "Polder Farming",
		Description:      "Unlocks Polder Farm blueprints on farmland and adds +15% Food from node harvests.",
		SpriteKey:        "struct_farm",
		ScienceCost:      40,
		UnlocksStructure: "farm",
	},
	{
		ID:          "scouting",
		Era:         1,
		EraName:     "Settler",
		Title:       "Scouting",
		Subtitle:    "Trailcraft",
		Description: "+10% Supply Cart distance credit and +5 bonus Coins on completed 3-Beacon Trails.",
		SpriteKey:   "hud_hub",
		ScienceCost: 40,
	},
	{
		ID:               "masonry",
		Era:              1,
		EraName:          "Settler",
		Title:            "Masonry",
		Subtitle:         "Stone Foundations",
		Description:      "Unlocks Outpost blueprints and adds +15% Stone from boulder & quarry harvests.",
		SpriteKey:        "struct_outpost",
		ScienceCost:      60,
		UnlocksStructure: "outpost",
	},

	// Era II — Classical (100+)
	{
		ID:               "currency_guilds",
		Era:              2,
		EraName:          "Classical",
		Title:            "Currency & Guilds",
		Subtitle:         "Trade Charters",
		Description:      "Unlocks Market charters near shops and prepares P2P Relic trading.",
		SpriteKey:        "struct_market",
		ScienceCost:      100,
		CoinCost:         20,
		Prereqs:          []string{"masonry"},
		UnlocksStructure: "market",
	},
	{
		ID:          "cartography",
		Era:         2,
		EraName:     "Classical",
		Title:       "Cartography",
		Subtitle:    "Fine Maps",
		Description: "+1 personal fog-clearing radius (stacks with Relic).",
		SpriteKey:   "hud_tech",
		ScienceCost: 120,
		Prereqs:     []string{"scouting"},
	},
	{
		ID:          "irrigation",
		Era:         2,
		EraName:     "Classical",
		Title:       "Irrigation",
		Subtitle:    "Polder Sluices",
		Description: "Raises Polder Farm silo cap from 120 to 180 Food and +25% production rate.",
		SpriteKey:   "struct_farm_lv2",
		ScienceCost: 100,
		Prereqs:     []string{"agriculture"},
	},

	// Era III — Medieval (300+)
	{
		ID:               "grand_architecture",
		Era:              3,
		EraName:          "Medieval",
		Title:            "Grand Architecture",
		Subtitle:         "Civic Landmarks",
		Description:      "Unlocks Monument blueprints and boosts Steward harvest bonus from 20% to 25%.",
		SpriteKey:        "struct_monument",
		ScienceCost:      220,
		Prereqs:          []string{"masonry"},
		UnlocksStructure: "monument",
	},
	{
		ID:          "harvest_festivals",
		Era:         3,
		EraName:     "Medieval",
		Title:       "Harvest Festivals",
		Subtitle:    "Seasonal Feasts",
		Description: "+10% Food node harvests and prepares the Granary feast sink.",
		SpriteKey:   "hud_food",
		ScienceCost: 200,
		Prereqs:     []string{"irrigation"},
	},
	{
		ID:          "banking",
		Era:         3,
		EraName:     "Medieval",
		Title:       "Banking",
		Subtitle:    "Guild Ledgers",
		Description: "Raises NPC daily till cap 60 -> 100 Coins and Steward Market tax 10% -> 15%.",
		SpriteKey:   "hud_coin",
		ScienceCost: 250,
		CoinCost:    40,
		Prereqs:     []string{"currency_guilds"},
	},

	// Era IV — Governor (1,000+)
	{
		ID:          "antiquities",
		Era:         4,
		EraName:     "Governor",
		Title:       "Antiquities",
		Subtitle:    "Archive Lore",
		Description: "+15% Science from Civic Study spots and prepares Relic synthesis.",
		SpriteKey:   "struct_academy_lv1",
		ScienceCost: 400,
		CoinCost:    50,
		Prereqs:     []string{"grand_architecture"},
	},
	{
		ID:          "royal_roads",
		Era:         4,
		EraName:     "Governor",
		Title:       "Royal Roads",
		Subtitle:    "Cobbled Ways",
		Description: "+1.0 m/s cycling credit cap (7.0 -> 8.0 m/s, stacks with Relic).",
		SpriteKey:   "struct_watchtower",
		ScienceCost: 450,
		Prereqs:     []string{"cartography"},
	},
	{
		ID:          "golden_age",
		Era:         4,
		EraName:     "Governor",
		Title:       "Golden Age",
		Subtitle:    "Repeatable Boost",
		Description: "Activates a 48h personal +30% boost to Era, node harvests, and Trail/contract coins.",
		SpriteKey:   "hud_era",
		ScienceCost: 500,
		FoodCost:    100,
		Prereqs:     []string{"antiquities"},
		Repeatable:  true,
	},

	// Era V — Sovereign (2,500+)
	{
		ID:          "steam_workshops",
		Era:         5,
		EraName:     "Sovereign",
		Title:       "Steam & Workshops",
		Subtitle:    "Guild Industry",
		Description: "+15% Wood & Stone node harvests and prepares the Lumber Mill / Workshop line.",
		SpriteKey:   "struct_workshop_lv1",
		ScienceCost: 600,
		CoinCost:    60,
		Prereqs:     []string{"irrigation", "masonry"},
	},
	{
		ID:          "railways",
		Era:         5,
		EraName:     "Sovereign",
		Title:       "Railways",
		Subtitle:    "Iron Lines",
		Description: "+1.0 m/s cycling credit cap and +15% Supply Cart distance credit.",
		SpriteKey:   "struct_harbor_lv1",
		ScienceCost: 700,
		CoinCost:    80,
		Prereqs:     []string{"royal_roads"},
	},
	{
		ID:          "urban_planning",
		Era:         5,
		EraName:     "Sovereign",
		Title:       "Urban Planning",
		Subtitle:    "Grand Boulevards",
		Description: "+25% harvest mastery boost and prepares Home Lv.5 Manor.",
		SpriteKey:   "struct_hut_lv4",
		ScienceCost: 650,
		CoinCost:    60,
		Prereqs:     []string{"grand_architecture"},
	},

	// Era VI — Luminary (5,000+)
	{
		ID:          "telegraph_exchange",
		Era:         6,
		EraName:     "Luminary",
		Title:       "Telegraph & Exchange",
		Subtitle:    "Market Wire",
		Description: "+20 NPC daily till cap and prepares remote territory trading.",
		SpriteKey:   "struct_market",
		ScienceCost: 1000,
		CoinCost:    100,
		Prereqs:     []string{"banking", "railways"},
	},
	{
		ID:          "electric_mobility",
		Era:         6,
		EraName:     "Luminary",
		Title:       "Electric Mobility",
		Subtitle:    "Clean Transit",
		Description: "+10% Supply Cart distance credit and prepares commuter credit.",
		SpriteKey:   "hud_hub",
		ScienceCost: 1100,
		CoinCost:    100,
		Prereqs:     []string{"railways"},
	},
	{
		ID:          "research_university",
		Era:         6,
		EraName:     "Luminary",
		Title:       "Research University",
		Subtitle:    "Higher Learning",
		Description: "+25% Science from Civic Study spots and prepares the Academy line.",
		SpriteKey:   "struct_academy_lv1",
		ScienceCost: 1200,
		CoinCost:    120,
		Prereqs:     []string{"antiquities", "urban_planning"},
	},
	{
		ID:          "regional_radar",
		Era:         6,
		EraName:     "Luminary",
		Title:       "Regional Radar",
		Subtitle:    "Far Horizon",
		Description: "Extends personal Shroud memory by +72h (72h -> 144h).",
		SpriteKey:   "struct_watchtower",
		ScienceCost: 1000,
		CoinCost:    80,
		Prereqs:     []string{"cartography", "telegraph_exchange"},
	},

	// Era VII — Eternal (10,000+)
	{
		ID:          "orbital_cartography",
		Era:         7,
		EraName:     "Eternal",
		Title:       "Orbital Cartography",
		Subtitle:    "Sky Survey",
		Description: "Extends personal Shroud memory by +24h and prepares Satellite Scans.",
		SpriteKey:   "hud_tech",
		ScienceCost: 1800,
		CoinCost:    150,
		Prereqs:     []string{"regional_radar"},
	},
	{
		ID:          "arcology_grid",
		Era:         7,
		EraName:     "Eternal",
		Title:       "Arcology & Smart Grid",
		Subtitle:    "Living Cities",
		Description: "+20% Polder Farm production rate and prepares Home Lv.6 Arcology.",
		SpriteKey:   "struct_hut_lv4",
		ScienceCost: 2000,
		CoinCost:    200,
		Prereqs:     []string{"urban_planning", "research_university"},
	},
	{
		ID:          "horizon_spire",
		Era:         7,
		EraName:     "Eternal",
		Title:       "Horizon Spire",
		Subtitle:    "Civic Wonder",
		Description: "Unlocks endgame Victory Wonder progression and everlasting fame.",
		SpriteKey:   "struct_monument_lv2",
		ScienceCost: 2500,
		CoinCost:    250,
		Prereqs:     []string{"orbital_cartography", "arcology_grid"},
	},
	{
		ID:          "future_tech",
		Era:         7,
		EraName:     "Eternal",
		Title:       "Future Tech",
		Subtitle:    "Infinite Mastery",
		Description: "+50 Era, permanent +1% harvest mastery (up to +25%), and triggers a 48h Golden Age.",
		SpriteKey:   "hud_era",
		ScienceCost: 800,
		FoodCost:    150,
		CoinCost:    50,
		Prereqs:     []string{"arcology_grid"},
		Repeatable:  true,
	},

	// Era VIII — Starlight (20,000+)
	{
		ID:          "master_forester",
		Era:         8,
		EraName:     "Starlight",
		Title:       "Master Forester",
		Subtitle:    "Deep Woodland Guild",
		Description: "+25% natural Wood/Food node yields & +1 daily Market Boost cap.",
		SpriteKey:   "res_tree_pine",
		ScienceCost: 2800,
		CoinCost:    250,
		Prereqs:     []string{"steam_workshops"},
	},
	{
		ID:          "master_architect",
		Era:         8,
		EraName:     "Starlight",
		Title:       "Master Architect",
		Subtitle:    "Starlight Masonry",
		Description: "+2 Housing Pop per Lv.3+ structure, -15% upgrade costs & unlocks Power Plant Lv.4.",
		SpriteKey:   "struct_power_lv4",
		ScienceCost: 2800,
		CoinCost:    250,
		Prereqs:     []string{"arcology_grid"},
	},

	// Era IX — Mythic (40,000+)
	{
		ID:          "master_alchemist",
		Era:         9,
		EraName:     "Mythic",
		Title:       "Master Alchemist",
		Subtitle:    "Elixir Mastery",
		Description: "+30% Market Boost duration & +25% Science from Academies & Civic Study.",
		SpriteKey:   "struct_academy_lv2",
		ScienceCost: 3600,
		CoinCost:    350,
		Prereqs:     []string{"research_university"},
	},
	{
		ID:          "grand_navigator",
		Era:         9,
		EraName:     "Mythic",
		Title:       "Grand Navigator",
		Subtitle:    "Charting the Beyond",
		Description: "+20% walk distance credit & +25% Trail/Wandering Spawn rewards.",
		SpriteKey:   "hud_hub",
		ScienceCost: 3600,
		CoinCost:    350,
		Prereqs:     []string{"electric_mobility"},
	},

	// Era X — Celestial (75,000+)
	{
		ID:          "astral_cartography",
		Era:         10,
		EraName:     "Celestial",
		Title:       "Astral Cartography",
		Subtitle:    "Starlit Horizons",
		Description: "+72h Shroud memory & +1 bonus active fog radius.",
		SpriteKey:   "hud_tech",
		ScienceCost: 5000,
		CoinCost:    500,
		Prereqs:     []string{"orbital_cartography"},
	},
	{
		ID:          "celestial_crown",
		Era:         10,
		EraName:     "Celestial",
		Title:       "Celestial Crown",
		Subtitle:    "Sovereign of Ages",
		Description: "Permanent +20% Era & Coin multiplier across harvests and events.",
		SpriteKey:   "hud_era",
		ScienceCost: 6000,
		CoinCost:    600,
		Prereqs:     []string{"horizon_spire", "grand_navigator"},
	},
}

func findTechSpec(techID string) (TechSpec, bool) {
	for _, spec := range TechCatalog {
		if spec.ID == techID {
			return spec, true
		}
	}
	return TechSpec{}, false
}

// RequiredTechForStructure maps buildable structures to their unlocking tech ID.
// Home Huts and Watchtowers are always unlocked for new players.
func RequiredTechForStructure(kind string) (string, bool) {
	switch kind {
	case "farm":
		return "agriculture", true
	case "workshop":
		return "masonry", true
	case "academy":
		return "scouting", true
	case "harbor":
		return "currency_guilds", true
	case "outpost":
		return "masonry", true
	case "market":
		return "currency_guilds", true
	case "monument":
		return "grand_architecture", true
	case "tavern":
		return "harvest_festivals", true
	case "power_plant":
		return "steam_workshops", true
	default:
		return "", false
	}
}

// PlayerTechBonuses aggregates passive bonuses from researched techs and Golden Age.
type PlayerTechBonuses struct {
	Unlocked             map[string]bool
	GoldenAgeActive      bool
	GoldenAgeExpiresAt   *time.Time
	FutureTechRank       int
	FoodHarvestPct       int
	WoodHarvestPct       int
	StoneHarvestPct      int
	ScienceHarvestPct    int
	DistanceCreditPct    int
	CyclingCapBonus      float64
	ShroudExtraHours     int
	FogRadiusBonus       int
	FarmCapOverride      int
	FarmRateMultiplier   float64
	StewardHarvestPct    int
	NPCTillCapBonus           int
	MarketTaxPctOverride      float64
	TrailCoinBonus            int
	ForesterBoostCapBonus     int
	ArchitectHousingBonus     int
	ArchitectUpgradeDiscPct   int
	AlchemistBoostDurationPct int
	NavigatorEventPct         int
	CelestialRewardPct        int
}

// ComputePlayerTechBonuses derives passive modifiers purely from unlocked tech IDs and timestamps.
func ComputePlayerTechBonuses(unlocked map[string]bool, goldenAgeExpiresAt *time.Time, futureTechRank int, now time.Time) PlayerTechBonuses {
	b := PlayerTechBonuses{
		Unlocked:           unlocked,
		GoldenAgeExpiresAt: goldenAgeExpiresAt,
		FutureTechRank:     futureTechRank,
		FarmRateMultiplier: 1.0,
		StewardHarvestPct:  20,
	}
	if goldenAgeExpiresAt != nil && goldenAgeExpiresAt.After(now) {
		b.GoldenAgeActive = true
	}
	if unlocked["agriculture"] {
		b.FoodHarvestPct += 15
	}
	if unlocked["scouting"] {
		b.DistanceCreditPct += 10
		b.TrailCoinBonus += 5
	}
	if unlocked["masonry"] {
		b.StoneHarvestPct += 15
	}
	if unlocked["cartography"] {
		b.FogRadiusBonus += 1
	}
	if unlocked["irrigation"] {
		b.FarmCapOverride = 180
		b.FarmRateMultiplier *= 1.25
	}
	if unlocked["grand_architecture"] {
		b.StewardHarvestPct = 25
	}
	if unlocked["harvest_festivals"] {
		b.FoodHarvestPct += 10
	}
	if unlocked["banking"] {
		b.NPCTillCapBonus += 40
		b.MarketTaxPctOverride = 0.15
	}
	if unlocked["antiquities"] {
		b.ScienceHarvestPct += 15
	}
	if unlocked["royal_roads"] {
		b.CyclingCapBonus += 1.0
	}
	if unlocked["steam_workshops"] {
		b.WoodHarvestPct += 15
		b.StoneHarvestPct += 15
	}
	if unlocked["railways"] {
		b.CyclingCapBonus += 1.0
		b.DistanceCreditPct += 15
	}
	if unlocked["urban_planning"] {
		b.FoodHarvestPct += 25
		b.WoodHarvestPct += 25
		b.StoneHarvestPct += 25
	}
	if unlocked["telegraph_exchange"] {
		b.NPCTillCapBonus += 20
	}
	if unlocked["electric_mobility"] {
		b.DistanceCreditPct += 10
	}
	if unlocked["research_university"] {
		b.ScienceHarvestPct += 25
	}
	if unlocked["regional_radar"] {
		b.ShroudExtraHours += 72
	}
	if unlocked["orbital_cartography"] {
		b.ShroudExtraHours += 24
	}
	if unlocked["arcology_grid"] {
		b.FarmRateMultiplier *= 1.20
	}
	if unlocked["master_forester"] {
		b.WoodHarvestPct += 25
		b.FoodHarvestPct += 25
		b.ForesterBoostCapBonus += 1
	}
	if unlocked["master_architect"] {
		b.ArchitectHousingBonus += 2
		b.ArchitectUpgradeDiscPct += 15
	}
	if unlocked["master_alchemist"] {
		b.AlchemistBoostDurationPct += 30
		b.ScienceHarvestPct += 25
	}
	if unlocked["grand_navigator"] {
		b.DistanceCreditPct += 20
		b.NavigatorEventPct += 25
	}
	if unlocked["astral_cartography"] {
		b.ShroudExtraHours += 72
		b.FogRadiusBonus += 1
	}
	if unlocked["celestial_crown"] {
		b.CelestialRewardPct += 20
	}
	if futureTechRank > 0 {
		mastery := futureTechRank
		if mastery > MaxFutureTechMastery {
			mastery = MaxFutureTechMastery
		}
		b.FoodHarvestPct += mastery
		b.WoodHarvestPct += mastery
		b.StoneHarvestPct += mastery
		b.ScienceHarvestPct += mastery
	}
	if b.GoldenAgeActive {
		b.FoodHarvestPct += 30
		b.WoodHarvestPct += 30
		b.StoneHarvestPct += 30
		b.ScienceHarvestPct += 30
	}
	return b
}

func loadPlayerTechBonuses(ctx context.Context, q querier, playerID string, now time.Time) (PlayerTechBonuses, error) {
	unlocked := make(map[string]bool)
	rows, err := q.Query(ctx, `SELECT tech_id FROM player_techs WHERE player_id = $1`, playerID)
	if err != nil {
		return PlayerTechBonuses{}, fmt.Errorf("query player_techs: %w", err)
	}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return PlayerTechBonuses{}, err
		}
		unlocked[id] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return PlayerTechBonuses{}, err
	}

	var goldenAgeExpiresAt *time.Time
	var futureTechRank int
	if err := q.QueryRow(ctx, `
		SELECT golden_age_expires_at, future_tech_rank
		FROM players WHERE id = $1
	`, playerID).Scan(&goldenAgeExpiresAt, &futureTechRank); err != nil {
		return PlayerTechBonuses{}, fmt.Errorf("query player tech state: %w", err)
	}
	return ComputePlayerTechBonuses(unlocked, goldenAgeExpiresAt, futureTechRank, now), nil
}

func sortedUnlockedTechs(unlocked map[string]bool) []string {
	if len(unlocked) == 0 {
		return []string{}
	}
	out := make([]string, 0, len(unlocked))
	for id, ok := range unlocked {
		if ok {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}

// WalkMetersForTechEra returns the mandatory outdoor walking distance to unlock a tech of the given Era.
func WalkMetersForTechEra(era int) float64 {
	switch era {
	case 1:
		return 3000
	case 2:
		return 6000
	case 3:
		return 12000
	case 4:
		return 20000
	case 5:
		return 30000
	case 6:
		return 40000
	case 7:
		return 50000
	case 8:
		return 60000
	case 9:
		return 80000
	case 10:
		return 100000
	default:
		return 50000
	}
}

func loadActiveTechResearch(ctx context.Context, q querier, playerID string) (*domain.ActiveTechResearchDTO, error) {
	var a domain.ActiveTechResearchDTO
	err := q.QueryRow(ctx, `
		SELECT tech_id, required_meters, walked_meters, paid_science, paid_coins, paid_food, started_at
		FROM player_tech_research
		WHERE player_id = $1 AND is_active = TRUE
		LIMIT 1
	`, playerID).Scan(&a.TechID, &a.RequiredMeters, &a.WalkedMeters, &a.PaidScience, &a.PaidCoins, &a.PaidFood, &a.StartedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	if spec, ok := findTechSpec(a.TechID); ok {
		a.Title = spec.Title
		a.SpriteKey = spec.SpriteKey
		a.Era = spec.Era
	}
	return &a, nil
}

func loadSavedTechWalkMeters(ctx context.Context, q querier, playerID string) map[string]float64 {
	out := make(map[string]float64)
	rows, err := q.Query(ctx, `SELECT tech_id, walked_meters FROM player_tech_research WHERE player_id = $1`, playerID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var m float64
		if rows.Scan(&id, &m) == nil && m > 0 {
			out[id] = m
		}
	}
	return out
}

func buildTechTreeDTO(player domain.PlayerProfile, unlocked map[string]bool, savedMeters map[string]float64, now time.Time) domain.TechTreeDTO {
	era := player.EraProgress.Era
	activeID := ""
	if player.ActiveResearch != nil {
		activeID = player.ActiveResearch.TechID
	}
	nodes := make([]domain.TechNodeDTO, 0, len(TechCatalog))
	for _, spec := range TechCatalog {
		prereqs := spec.Prereqs
		if prereqs == nil {
			prereqs = []string{}
		}
		isUnlocked := !spec.Repeatable && unlocked[spec.ID]
		inProgress := activeID != "" && activeID == spec.ID
		prereqsMet := true
		for _, pre := range prereqs {
			if !unlocked[pre] {
				prereqsMet = false
				break
			}
		}
		eraMet := era >= spec.Era
		scienceCost := ApplyKinTechScienceCost(spec.ScienceCost, player.Kin)
		affordable := player.Resources.Science >= scienceCost &&
			player.Coins >= spec.CoinCost &&
			player.Resources.Food >= spec.FoodCost
		canResearch := (!isUnlocked) && (!inProgress) && activeID == "" && eraMet && prereqsMet && affordable
		savedM := 0.0
		if savedMeters != nil {
			savedM = savedMeters[spec.ID]
		}
		nodes = append(nodes, domain.TechNodeDTO{
			ID:                 spec.ID,
			Era:                spec.Era,
			EraName:            spec.EraName,
			Title:              spec.Title,
			Subtitle:           spec.Subtitle,
			Description:        spec.Description,
			SpriteKey:          spec.SpriteKey,
			ScienceCost:        scienceCost,
			CoinCost:           spec.CoinCost,
			FoodCost:           spec.FoodCost,
			RequiredWalkMeters: WalkMetersForTechEra(spec.Era),
			SavedWalkedMeters:  savedM,
			Prereqs:            prereqs,
			UnlocksStructure:   spec.UnlocksStructure,
			Repeatable:         spec.Repeatable,
			Unlocked:           isUnlocked,
			InProgress:         inProgress,
			EraMet:             eraMet,
			PrereqsMet:         prereqsMet,
			Affordable:         affordable,
			CanResearch:        canResearch,
		})
	}
	return domain.TechTreeDTO{
		CurrentEra:         era,
		CurrentEraName:     player.EraProgress.Name,
		ActiveResearch:     player.ActiveResearch,
		GoldenAgeExpiresAt: player.GoldenAgeExpiresAt,
		FutureTechRank:     player.FutureTechRank,
		UnlockedCount:      len(unlocked),
		TotalUniqueCount:   countNonRepeatableTechs(),
		Techs:              nodes,
	}
}

func countNonRepeatableTechs() int {
	n := 0
	for _, spec := range TechCatalog {
		if !spec.Repeatable {
			n++
		}
	}
	return n
}

// ResearchTechResponse is returned after starting, completing, or cancelling tech research.
type ResearchTechResponse struct {
	TechID         string               `json:"tech_id"`
	Started        bool                 `json:"started,omitempty"`
	Completed      bool                 `json:"completed,omitempty"`
	EraScoreGained int                  `json:"era_score_gained"`
	GoldenAgeUntil *time.Time           `json:"golden_age_expires_at,omitempty"`
	FutureTechRank int                  `json:"future_tech_rank,omitempty"`
	Tree           domain.TechTreeDTO   `json:"tree"`
	Player         domain.PlayerProfile `json:"player"`
}

// GetTechTree returns the player's current 7-Era Tech Tree state.
func (s *WorldService) GetTechTree(ctx context.Context, playerID string) (domain.TechTreeDTO, error) {
	now := time.Now().UTC()
	player, err := loadPlayerProfile(ctx, s.pool, playerID)
	if err != nil {
		return domain.TechTreeDTO{}, err
	}
	unlocked := make(map[string]bool, len(player.UnlockedTechs))
	for _, id := range player.UnlockedTechs {
		unlocked[id] = true
	}
	saved := loadSavedTechWalkMeters(ctx, s.pool, playerID)
	return buildTechTreeDTO(player, unlocked, saved, now), nil
}

// completeTechResearchTx finalizes a tech unlock (or repeatable Golden Age / Future Tech).
func completeTechResearchTx(
	ctx context.Context,
	tx pgx.Tx,
	playerID, username string,
	spec TechSpec,
	now time.Time,
) (int, *time.Time, int, eventbus.Event, error) {
	var goldenUntil *time.Time
	var futureRank int
	if err := tx.QueryRow(ctx, `SELECT golden_age_expires_at, future_tech_rank FROM players WHERE id = $1 FOR UPDATE`, playerID).Scan(&goldenUntil, &futureRank); err != nil {
		return 0, nil, 0, eventbus.Event{}, err
	}
	eraGained := TechEraReward
	if spec.ID == "future_tech" {
		eraGained = FutureTechEraReward
		futureRank++
	}
	if spec.ID == "golden_age" || spec.ID == "future_tech" {
		base := now
		if goldenUntil != nil && goldenUntil.After(now) {
			base = *goldenUntil
		}
		exp := base.Add(GoldenAgeDuration)
		goldenUntil = &exp
	} else {
		if _, err := tx.Exec(ctx, `
			INSERT INTO player_techs (player_id, tech_id, unlocked_at)
			VALUES ($1, $2, $3)
			ON CONFLICT DO NOTHING
		`, playerID, spec.ID, now); err != nil {
			return 0, nil, 0, eventbus.Event{}, fmt.Errorf("insert player_techs: %w", err)
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM player_tech_research WHERE player_id = $1 AND tech_id = $2`, playerID, spec.ID); err != nil {
		return 0, nil, 0, eventbus.Event{}, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE players
		SET era_score = era_score + $1,
		    golden_age_expires_at = $2,
		    future_tech_rank = $3
		WHERE id = $4
	`, eraGained, goldenUntil, futureRank, playerID); err != nil {
		return 0, nil, 0, eventbus.Event{}, fmt.Errorf("update player for completed tech: %w", err)
	}
	if _, err := grantEraRewards(ctx, tx, playerID); err != nil {
		return 0, nil, 0, eventbus.Event{}, err
	}
	ev, err := insertRegionEvent(ctx, tx, "", "TechResearched", map[string]any{
		"player_id": playerID,
		"username":  username,
		"tech_id":   spec.ID,
		"title":     spec.Title,
		"era":       spec.Era,
	})
	if err != nil {
		return 0, nil, 0, eventbus.Event{}, err
	}
	return eraGained, goldenUntil, futureRank, ev, nil
}

// advanceActiveTechResearchTx credits accepted outdoor walking distance to the player's
// active research project, unlocking it automatically once required_meters is reached.
func advanceActiveTechResearchTx(
	ctx context.Context,
	tx pgx.Tx,
	playerID, username string,
	distanceGainedM float64,
	now time.Time,
) (completedTitle string, ev *eventbus.Event, err error) {
	if distanceGainedM <= 0 {
		return "", nil, nil
	}
	var techID string
	var reqM, curM float64
	qErr := tx.QueryRow(ctx, `
		UPDATE player_tech_research
		SET walked_meters = walked_meters + $2, updated_at = $3
		WHERE player_id = $1 AND is_active = TRUE
		RETURNING tech_id, required_meters, walked_meters
	`, playerID, distanceGainedM, now).Scan(&techID, &reqM, &curM)
	if qErr != nil {
		if errors.Is(qErr, pgx.ErrNoRows) {
			return "", nil, nil
		}
		return "", nil, qErr
	}
	if curM < reqM {
		return "", nil, nil
	}
	spec, ok := findTechSpec(techID)
	if !ok {
		return "", nil, nil
	}
	_, _, _, doneEv, cErr := completeTechResearchTx(ctx, tx, playerID, username, spec, now)
	if cErr != nil {
		return "", nil, cErr
	}
	return spec.Title, &doneEv, nil
}

// ResearchTech pays upfront resources and starts a mandatory walk-to-research project.
// If the player already has enough saved walked_meters for that tech, it completes immediately.
func (s *WorldService) ResearchTech(ctx context.Context, playerID, techID string) (ResearchTechResponse, error) {
	spec, ok := findTechSpec(techID)
	if !ok {
		return ResearchTechResponse{}, newAppError(http.StatusNotFound, "tech_not_found", "unknown technology")
	}

	now := time.Now().UTC()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ResearchTechResponse{}, fmt.Errorf("begin research tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var username string
	var resRaw []byte
	var coins, eraScore int
	if err := tx.QueryRow(ctx, `
		SELECT username, resources, coins, era_score
		FROM players
		WHERE id = $1
		FOR UPDATE
	`, playerID).Scan(&username, &resRaw, &coins, &eraScore); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ResearchTechResponse{}, newAppError(http.StatusNotFound, "player_not_found", "player does not exist")
		}
		return ResearchTechResponse{}, fmt.Errorf("lock player for tech research: %w", err)
	}

	var activeTechID string
	if aErr := tx.QueryRow(ctx, `
		SELECT tech_id FROM player_tech_research WHERE player_id = $1 AND is_active = TRUE LIMIT 1
	`, playerID).Scan(&activeTechID); aErr == nil && activeTechID != "" {
		return ResearchTechResponse{}, newAppError(http.StatusConflict, "research_already_active", "finish or cancel your active research project first")
	}

	var res domain.Resources
	if err := json.Unmarshal(resRaw, &res); err != nil {
		return ResearchTechResponse{}, err
	}

	currentEra := BuildEraProgress(eraScore).Era
	if currentEra < spec.Era {
		return ResearchTechResponse{}, newAppError(http.StatusForbidden, "era_required", fmt.Sprintf("reach Era %d (%s) to research %s", spec.Era, spec.EraName, spec.Title))
	}

	rows, err := tx.Query(ctx, `SELECT tech_id FROM player_techs WHERE player_id = $1`, playerID)
	if err != nil {
		return ResearchTechResponse{}, fmt.Errorf("load player_techs: %w", err)
	}
	unlocked := make(map[string]bool)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return ResearchTechResponse{}, err
		}
		unlocked[id] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return ResearchTechResponse{}, err
	}

	if !spec.Repeatable && unlocked[spec.ID] {
		return ResearchTechResponse{}, newAppError(http.StatusConflict, "already_researched", "technology already researched")
	}
	for _, pre := range spec.Prereqs {
		if !unlocked[pre] {
			preName := pre
			if pSpec, found := findTechSpec(pre); found {
				preName = pSpec.Title
			}
			return ResearchTechResponse{}, newAppError(http.StatusForbidden, "prereq_required", fmt.Sprintf("research %s first", preName))
		}
	}

	playerKin, _ := loadPlayerKin(ctx, tx, playerID)
	scienceCost := ApplyKinTechScienceCost(spec.ScienceCost, playerKin)
	if buffs, _, bErr := loadPlayerActiveBuffs(ctx, tx, playerID, nil, now); bErr == nil && buffs.TechScienceDiscountPct > 0 {
		scienceCost = int(math.Ceil(float64(scienceCost) * (1.0 - float64(buffs.TechScienceDiscountPct)/100.0)))
		if scienceCost < 1 && spec.ScienceCost > 0 {
			scienceCost = 1
		}
	}
	if res.Science < scienceCost || res.Food < spec.FoodCost || coins < spec.CoinCost {
		return ResearchTechResponse{}, newAppError(http.StatusBadRequest, "insufficient_resources", "not enough Science, Coins, or Food to research this technology")
	}

	res.Science -= scienceCost
	res.Food -= spec.FoodCost
	coins -= spec.CoinCost

	newResRaw, err := json.Marshal(res)
	if err != nil {
		return ResearchTechResponse{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE players SET resources = $1, coins = $2 WHERE id = $3`, newResRaw, coins, playerID); err != nil {
		return ResearchTechResponse{}, fmt.Errorf("deduct player resources for tech research: %w", err)
	}
	if spec.CoinCost > 0 {
		ref := spec.ID
		if err := recordCoinLedger(ctx, tx, playerID, -spec.CoinCost, "tech_research", &ref); err != nil {
			return ResearchTechResponse{}, err
		}
	}

	reqMeters := WalkMetersForTechEra(spec.Era)
	var walkedM float64
	if err := tx.QueryRow(ctx, `
		INSERT INTO player_tech_research (
			player_id, tech_id, is_active, required_meters, walked_meters,
			paid_science, paid_coins, paid_food, started_at, updated_at
		)
		VALUES ($1, $2, TRUE, $3, 0, $4, $5, $6, $7, $7)
		ON CONFLICT (player_id, tech_id) DO UPDATE
		SET is_active = TRUE,
		    required_meters = EXCLUDED.required_meters,
		    paid_science = EXCLUDED.paid_science,
		    paid_coins = EXCLUDED.paid_coins,
		    paid_food = EXCLUDED.paid_food,
		    started_at = EXCLUDED.started_at,
		    updated_at = EXCLUDED.updated_at
		RETURNING walked_meters
	`, playerID, spec.ID, reqMeters, scienceCost, spec.CoinCost, spec.FoodCost, now).Scan(&walkedM); err != nil {
		return ResearchTechResponse{}, fmt.Errorf("start tech research: %w", err)
	}

	started := true
	completed := false
	eraGained := 0
	var goldenUntil *time.Time
	futureRank := 0
	var ev *eventbus.Event
	if walkedM >= reqMeters {
		var doneEv eventbus.Event
		eraGained, goldenUntil, futureRank, doneEv, err = completeTechResearchTx(ctx, tx, playerID, username, spec, now)
		if err != nil {
			return ResearchTechResponse{}, err
		}
		unlocked[spec.ID] = true
		ev = &doneEv
		completed = true
		started = false
	}

	if err := tx.Commit(ctx); err != nil {
		return ResearchTechResponse{}, fmt.Errorf("commit research tx: %w", err)
	}
	if s.bus != nil && ev != nil {
		s.bus.Publish(ctx, *ev)
	}

	player, err := loadPlayerProfile(ctx, s.pool, playerID)
	if err != nil {
		return ResearchTechResponse{}, err
	}
	saved := loadSavedTechWalkMeters(ctx, s.pool, playerID)
	return ResearchTechResponse{
		TechID:         spec.ID,
		Started:        started,
		Completed:      completed,
		EraScoreGained: eraGained,
		GoldenAgeUntil: goldenUntil,
		FutureTechRank: futureRank,
		Tree:           buildTechTreeDTO(player, unlocked, saved, now),
		Player:         player,
	}, nil
}

// CancelTechResearch cancels the player's active research project, refunding 100% of paid
// Science, Coins, and Food while preserving walked_meters so progress can be resumed later.
func (s *WorldService) CancelTechResearch(ctx context.Context, playerID string) (ResearchTechResponse, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ResearchTechResponse{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var resRaw []byte
	var coins int
	if err := tx.QueryRow(ctx, `SELECT resources, coins FROM players WHERE id = $1 FOR UPDATE`, playerID).Scan(&resRaw, &coins); err != nil {
		return ResearchTechResponse{}, err
	}
	var techID string
	var paidSci, paidCoins, paidFood int
	if err := tx.QueryRow(ctx, `
		SELECT tech_id, paid_science, paid_coins, paid_food
		FROM player_tech_research
		WHERE player_id = $1 AND is_active = TRUE
		FOR UPDATE
	`, playerID).Scan(&techID, &paidSci, &paidCoins, &paidFood); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ResearchTechResponse{}, newAppError(http.StatusNotFound, "no_active_research", "no active research project to cancel")
		}
		return ResearchTechResponse{}, err
	}

	var curRes domain.Resources
	_ = json.Unmarshal(resRaw, &curRes)
	if paidFood > 0 {
		if err := checkBackpackFits(ctx, tx, playerID, curRes, domain.Resources{Food: paidFood}, time.Now().UTC()); err != nil {
			return ResearchTechResponse{}, err
		}
	}
	curRes.Science += paidSci
	curRes.Food += paidFood
	coins += paidCoins
	newResRaw, _ := json.Marshal(curRes)
	if _, err := tx.Exec(ctx, `UPDATE players SET resources = $1, coins = $2 WHERE id = $3`, newResRaw, coins, playerID); err != nil {
		return ResearchTechResponse{}, err
	}
	if paidCoins > 0 {
		ref := techID
		if err := recordCoinLedger(ctx, tx, playerID, paidCoins, "tech_refund", &ref); err != nil {
			return ResearchTechResponse{}, err
		}
	}
	if _, err := tx.Exec(ctx, `
		UPDATE player_tech_research
		SET is_active = FALSE, paid_science = 0, paid_coins = 0, paid_food = 0, updated_at = now()
		WHERE player_id = $1 AND tech_id = $2
	`, playerID, techID); err != nil {
		return ResearchTechResponse{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ResearchTechResponse{}, err
	}

	player, err := loadPlayerProfile(ctx, s.pool, playerID)
	if err != nil {
		return ResearchTechResponse{}, err
	}
	unlocked := make(map[string]bool, len(player.UnlockedTechs))
	for _, id := range player.UnlockedTechs {
		unlocked[id] = true
	}
	saved := loadSavedTechWalkMeters(ctx, s.pool, playerID)
	return ResearchTechResponse{
		TechID: techID,
		Tree:   buildTechTreeDTO(player, unlocked, saved, time.Now().UTC()),
		Player: player,
	}, nil
}

func checkStructureTechUnlocked(ctx context.Context, q querier, playerID, kind string) error {
	reqTech, needed := RequiredTechForStructure(kind)
	if !needed {
		return nil
	}
	var exists bool
	if err := q.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM player_techs WHERE player_id = $1 AND tech_id = $2)
	`, playerID, reqTech).Scan(&exists); err != nil {
		return fmt.Errorf("check structure tech %s: %w", reqTech, err)
	}
	if !exists {
		title := reqTech
		if spec, ok := findTechSpec(reqTech); ok {
			title = spec.Title
		}
		return newAppError(http.StatusForbidden, "tech_required", fmt.Sprintf("research %s in the Tech Tree to build a %s", title, kind))
	}
	return nil
}

// applyPctBonus increases positive resource values by pct percent (rounded up, min +1 when pct > 0 and value > 0).
func applyPctBonus(v, pct int) int {
	if v <= 0 || pct <= 0 {
		return v
	}
	bonus := (v*pct + 99) / 100
	return v + bonus
}

// ApplyTechHarvestBonus boosts harvested resources by tech & Golden Age bonuses.
func ApplyTechHarvestBonus(r domain.Resources, b PlayerTechBonuses) domain.Resources {
	return domain.Resources{
		Food:    applyPctBonus(r.Food, b.FoodHarvestPct),
		Wood:    applyPctBonus(r.Wood, b.WoodHarvestPct),
		Stone:   applyPctBonus(r.Stone, b.StoneHarvestPct),
		Coal:    applyPctBonus(r.Coal, b.StoneHarvestPct),
		Science: applyPctBonus(r.Science, b.ScienceHarvestPct),
	}
}
