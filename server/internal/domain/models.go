package domain

import (
	"encoding/json"
	"time"
)

// Resources represents player inventory, yields, costs, or construction progress.
type Resources struct {
	Food    int `json:"food"`
	Wood    int `json:"wood"`
	Stone   int `json:"stone"`
	Coal    int `json:"coal,omitempty"`
	Science int `json:"science"`
}

// Add returns the component-wise sum of r and other.
func (r Resources) Add(other Resources) Resources {
	return Resources{
		Food:    r.Food + other.Food,
		Wood:    r.Wood + other.Wood,
		Stone:   r.Stone + other.Stone,
		Coal:    r.Coal + other.Coal,
		Science: r.Science + other.Science,
	}
}

// Sub returns r minus other component-wise.
func (r Resources) Sub(other Resources) Resources {
	return Resources{
		Food:    r.Food - other.Food,
		Wood:    r.Wood - other.Wood,
		Stone:   r.Stone - other.Stone,
		Coal:    r.Coal - other.Coal,
		Science: r.Science - other.Science,
	}
}

// CanAfford reports whether r has at least as much of every resource as cost.
func (r Resources) CanAfford(cost Resources) bool {
	return r.Food >= cost.Food &&
		r.Wood >= cost.Wood &&
		r.Stone >= cost.Stone &&
		r.Coal >= cost.Coal &&
		r.Science >= cost.Science
}

// Meets reports whether progress satisfies or exceeds cost on every resource.
func (r Resources) Meets(cost Resources) bool {
	return r.CanAfford(cost)
}

// HasNegative reports whether any resource amount is negative.
func (r Resources) HasNegative() bool {
	return r.Food < 0 || r.Wood < 0 || r.Stone < 0 || r.Coal < 0 || r.Science < 0
}

// HasPositive reports whether at least one resource amount is strictly positive.
func (r Resources) HasPositive() bool {
	return r.Food > 0 || r.Wood > 0 || r.Stone > 0 || r.Coal > 0 || r.Science > 0
}

// ClampToRemaining caps each offered resource to what is still needed to reach cost from progress.
func (r Resources) ClampToRemaining(cost, progress Resources) Resources {
	return Resources{
		Food:    clampOne(r.Food, cost.Food-progress.Food),
		Wood:    clampOne(r.Wood, cost.Wood-progress.Wood),
		Stone:   clampOne(r.Stone, cost.Stone-progress.Stone),
		Coal:    clampOne(r.Coal, cost.Coal-progress.Coal),
		Science: clampOne(r.Science, cost.Science-progress.Science),
	}
}

func clampOne(offer, remaining int) int {
	if remaining <= 0 || offer <= 0 {
		return 0
	}
	if offer > remaining {
		return remaining
	}
	return offer
}

// StructureBlueprint defines build cost, vision radius, and build extension radius for a structure kind.
type StructureBlueprint struct {
	Kind         string
	Cost         Resources
	VisionRadius int
	BuildRadius  int
}

// StructureBlueprints lists all buildable structures in v1.
var StructureBlueprints = map[string]StructureBlueprint{
	"hut": {
		Kind:         "hut",
		Cost:         Resources{Wood: 15, Stone: 5},
		VisionRadius: 5,
		BuildRadius:  8,
	},
	"farm": {
		Kind:         "farm",
		Cost:         Resources{Wood: 45, Stone: 25},
		VisionRadius: 1,
		BuildRadius:  4,
	},
	"workshop": {
		Kind:         "workshop",
		Cost:         Resources{Wood: 40, Stone: 20},
		VisionRadius: 1,
		BuildRadius:  4,
	},
	"warehouse": {
		Kind:         "warehouse",
		Cost:         Resources{Wood: 40, Stone: 25},
		VisionRadius: 1,
		BuildRadius:  4,
	},
	"tavern": {
		Kind:         "tavern",
		Cost:         Resources{Food: 20, Wood: 50, Stone: 35},
		VisionRadius: 2,
		BuildRadius:  5,
	},
	"academy": {
		Kind:         "academy",
		Cost:         Resources{Wood: 35, Stone: 35},
		VisionRadius: 2,
		BuildRadius:  6,
	},
	"harbor": {
		Kind:         "harbor",
		Cost:         Resources{Wood: 45, Stone: 25},
		VisionRadius: 2,
		BuildRadius:  5,
	},
	"market": {
		Kind:         "market",
		Cost:         Resources{Wood: 50, Stone: 40},
		VisionRadius: 2,
		BuildRadius:  4,
	},
	"watchtower": {
		Kind:         "watchtower",
		Cost:         Resources{Wood: 30, Stone: 15},
		VisionRadius: 2,
		BuildRadius:  8,
	},
	"outpost": {
		Kind:         "outpost",
		Cost:         Resources{Wood: 50, Stone: 40, Food: 30},
		VisionRadius: 3,
		BuildRadius:  12,
	},
	"monument": {
		Kind:         "monument",
		Cost:         Resources{Wood: 60, Stone: 80, Food: 40},
		VisionRadius: 2,
		BuildRadius:  25,
	},
	"power_plant": {
		Kind:         "power_plant",
		Cost:         Resources{Wood: 55, Stone: 45},
		VisionRadius: 2,
		BuildRadius:  5,
	},
}

// LatLng represents a WGS84 coordinate pair.
type LatLng struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

// PlayerProfile is returned on auth, bootstrap, and location updates.
// EraProgress describes cumulative Era Score and the next era goal for HUD display.
type EraProgress struct {
	Era               int     `json:"era"`
	Name              string  `json:"name"`
	EraScore          int     `json:"era_score"`
	NextEra           int     `json:"next_era,omitempty"`
	NextEraName       string  `json:"next_era_name,omitempty"`
	NextThreshold     int     `json:"next_threshold,omitempty"`
	ScoreToNext       int     `json:"score_to_next,omitempty"`
	EraStartScore     int     `json:"era_start_score"`
	EraEndScore       int     `json:"era_end_score,omitempty"`
	ProgressPercent   float64 `json:"progress_percent"`
	ClaimedRewardEras []int   `json:"claimed_reward_eras"`
}

type PlayerProfile struct {
	ID                  string      `json:"id"`
	Username            string      `json:"username"`
	FactionID           string      `json:"faction_id"`
	Faction             string      `json:"faction_name"`
	Resources           Resources   `json:"resources"`
	Coins               int         `json:"coins"`
	EraScore            int         `json:"era_score"`
	EraProgress         EraProgress `json:"era_progress"`
	Kin                 string      `json:"kin,omitempty"`
	KinName             string      `json:"kin_name,omitempty"`
	KinPerkSummary      string      `json:"kin_perk_summary,omitempty"`
	AvatarTier          int         `json:"avatar_tier"`
	AvatarSpriteKey     string      `json:"avatar_sprite_key,omitempty"`
	WalkedMeters        float64     `json:"walked_meters"`
	StreakDays          int         `json:"streak_days,omitempty"`
	StreakBonusPct      int         `json:"streak_bonus_pct,omitempty"`
	HomeStructureID     *string     `json:"home_structure_id,omitempty"`
	HomeLevel           int         `json:"home_level"`
	AutopilotEnabled    bool        `json:"autopilot_enabled"`
	CanSubmitFeedback   bool        `json:"can_submit_feedback,omitempty"`
	BackpackUsed        int         `json:"backpack_used"`
	BackpackCap         int         `json:"backpack_cap"`
	BeaconBuffExpiresAt *time.Time  `json:"beacon_buff_expires_at,omitempty"`
	UnlockedTechs       []string               `json:"unlocked_techs,omitempty"`
	ActiveResearch      *ActiveTechResearchDTO `json:"active_research,omitempty"`
	ActiveBoosts        []PlayerMarketBoostDTO `json:"active_boosts,omitempty"`
	PowerGrid           *PlayerPowerGridDTO    `json:"power_grid,omitempty"`
	GoldenAgeExpiresAt  *time.Time             `json:"golden_age_expires_at,omitempty"`
	FutureTechRank      int         `json:"future_tech_rank,omitempty"`
	LastH3              *string     `json:"last_h3,omitempty"`
	LastLat             *float64    `json:"last_lat,omitempty"`
	LastLon             *float64    `json:"last_lon,omitempty"`
}

// HexDTO represents a playable H3 hex and its requester-authorized details.
// ParentH3 and RegionID remain internal scan fields and are never serialized.
type HexDTO struct {
	H3Index              string     `json:"h3_index"`
	ParentH3             string     `json:"-"`
	RegionID             string     `json:"-"`
	TerrainType          string     `json:"-"`
	BaseYields           *Resources `json:"-"`
	ResourceNode         *string    `json:"-"`
	OwnerFactionID       *string    `json:"-"`
	FirstDiscoveredBy    *string    `json:"-"`
	Visibility           string     `json:"visibility"`
	InTerritory          bool       `json:"-"`
	IsFrontier           bool       `json:"-"`
	IsCommercial         bool       `json:"-"`
	MarketCommercialOK   bool       `json:"-"`
	MarketSpacingBlocked bool       `json:"-"`
	HarborWaterOK        bool       `json:"-"`
	NextHarvestAt        *time.Time `json:"-"`
	Center               LatLng     `json:"-"`
	Boundary             []LatLng   `json:"boundary"`
}

// TerrainColor returns the client fill color for an authorized active hex.
func TerrainColor(terrainType string) string {
	switch terrainType {
	case "forest":
		return "#2E6F38"
	case "water":
		return "#2A74B8"
	case "park":
		return "#5CA961"
	case "farmland":
		return "#BFCF76"
	case "urban":
		return "#9EA7AD"
	default:
		return "#D2D96C"
	}
}

// MarshalJSON enforces the strict-fog wire contract. Empty strings and
// omitempty cannot protect a struct field, so fog uses a separate three-field
// shape. Unknown visibility values fail closed to the same shape.
func (h HexDTO) MarshalJSON() ([]byte, error) {
	boundary := h.Boundary
	if boundary == nil {
		boundary = []LatLng{}
	}
	if h.Visibility != "active" {
		return json.Marshal(struct {
			H3Index    string   `json:"h3_index"`
			Boundary   []LatLng `json:"boundary"`
			Visibility string   `json:"visibility"`
		}{h.H3Index, boundary, h.Visibility})
	}
	return json.Marshal(struct {
		H3Index              string     `json:"h3_index"`
		TerrainType          string     `json:"terrain_type"`
		TerrainColor         string     `json:"terrain_color"`
		BaseYields           *Resources `json:"base_yields,omitempty"`
		ResourceNode         *string    `json:"resource_node,omitempty"`
		OwnerFactionID       *string    `json:"owner_faction_id,omitempty"`
		FirstDiscoveredBy    *string    `json:"first_discovered_by,omitempty"`
		Visibility           string     `json:"visibility"`
		InTerritory          bool       `json:"in_territory,omitempty"`
		IsFrontier           bool       `json:"is_frontier,omitempty"`
		IsCommercial         bool       `json:"is_commercial,omitempty"`
		MarketCommercialOK   bool       `json:"market_commercial_ok,omitempty"`
		MarketSpacingBlocked bool       `json:"market_spacing_blocked,omitempty"`
		HarborWaterOK        bool       `json:"harbor_water_ok,omitempty"`
		NextHarvestAt        *time.Time `json:"next_harvest_at,omitempty"`
		Center               LatLng     `json:"center"`
		Boundary             []LatLng   `json:"boundary"`
	}{
		H3Index: h.H3Index, TerrainType: h.TerrainType, TerrainColor: TerrainColor(h.TerrainType),
		BaseYields: h.BaseYields, ResourceNode: h.ResourceNode, OwnerFactionID: h.OwnerFactionID,
		FirstDiscoveredBy: h.FirstDiscoveredBy, Visibility: h.Visibility, InTerritory: h.InTerritory,
		IsFrontier: h.IsFrontier, IsCommercial: h.IsCommercial, MarketCommercialOK: h.MarketCommercialOK,
		MarketSpacingBlocked: h.MarketSpacingBlocked, HarborWaterOK: h.HarborWaterOK, NextHarvestAt: h.NextHarvestAt,
		Center: h.Center, Boundary: boundary,
	})
}

// UnmarshalJSON decodes the strict wire shape without reintroducing parent or
// region identifiers. Fog-only input intentionally leaves all details empty.
func (h *HexDTO) UnmarshalJSON(data []byte) error {
	var wire struct {
		H3Index              string     `json:"h3_index"`
		TerrainType          string     `json:"terrain_type"`
		BaseYields           *Resources `json:"base_yields"`
		ResourceNode         *string    `json:"resource_node"`
		OwnerFactionID       *string    `json:"owner_faction_id"`
		FirstDiscoveredBy    *string    `json:"first_discovered_by"`
		Visibility           string     `json:"visibility"`
		InTerritory          bool       `json:"in_territory"`
		IsFrontier           bool       `json:"is_frontier"`
		IsCommercial         bool       `json:"is_commercial"`
		MarketCommercialOK   bool       `json:"market_commercial_ok"`
		MarketSpacingBlocked bool       `json:"market_spacing_blocked"`
		HarborWaterOK        bool       `json:"harbor_water_ok"`
		NextHarvestAt        *time.Time `json:"next_harvest_at"`
		Center               LatLng     `json:"center"`
		Boundary             []LatLng   `json:"boundary"`
	}
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	h.H3Index = wire.H3Index
	h.TerrainType = wire.TerrainType
	h.BaseYields = wire.BaseYields
	h.ResourceNode = wire.ResourceNode
	h.OwnerFactionID = wire.OwnerFactionID
	h.FirstDiscoveredBy = wire.FirstDiscoveredBy
	h.Visibility = wire.Visibility
	h.InTerritory = wire.InTerritory
	h.IsFrontier = wire.IsFrontier
	h.IsCommercial = wire.IsCommercial
	h.MarketCommercialOK = wire.MarketCommercialOK
	h.MarketSpacingBlocked = wire.MarketSpacingBlocked
	h.HarborWaterOK = wire.HarborWaterOK
	h.NextHarvestAt = wire.NextHarvestAt
	h.Center = wire.Center
	h.Boundary = wire.Boundary
	h.ParentH3 = ""
	h.RegionID = ""
	return nil
}

// FindingDTO represents an interactive POI/ruin/resource node in the world.
type FindingDTO struct {
	ID        string    `json:"id"`
	H3Index   string    `json:"h3_index"`
	Kind      string    `json:"kind"`
	ClaimMode string    `json:"claim_mode"`
	Title     string    `json:"title"`
	SpriteKey *string   `json:"sprite_key,omitempty"`
	Reward    Resources `json:"reward"`
	Lat       float64   `json:"lat"`
	Lon       float64   `json:"lon"`
}

// StructureShareDTO exposes a contributor's maintenance equity on a structure.
type StructureShareDTO struct {
	PlayerID         string  `json:"player_id"`
	Username         string  `json:"username"`
	Wood             int     `json:"wood"`
	Stone            int     `json:"stone"`
	Food             int     `json:"food"`
	GranaryFoodFed   int     `json:"granary_food_fed"`
	MaintenanceScore float64 `json:"maintenance_score"`
	SharePercent     float64 `json:"share_percent"`
}

// RelicItemDTO describes an unconsumed ancient_ruin or rare_relic available for upgrades or slotting.
type RelicItemDTO struct {
	ClaimID         string    `json:"claim_id"`
	FindingID       string    `json:"finding_id"`
	Kind            string    `json:"kind"`
	Title           string    `json:"title"`
	SpriteKey       string    `json:"sprite_key,omitempty"`
	LandmarkName    string    `json:"landmark_name,omitempty"`
	BuffType        string    `json:"buff_type"`
	BuffName        string    `json:"buff_name"`
	BuffDescription string    `json:"buff_description"`
	BuffValue       float64   `json:"buff_value"`
	ClaimedAt       time.Time `json:"claimed_at"`
}

// SlottedRelicDTO describes a Relic currently mounted in a Home Hut display slot.
type SlottedRelicDTO struct {
	SlotIndex       int       `json:"slot_index"`
	ClaimID         string    `json:"claim_id"`
	RelicKind       string    `json:"relic_kind"`
	RelicTitle      string    `json:"relic_title"`
	SpriteKey       string    `json:"sprite_key,omitempty"`
	LandmarkName    string    `json:"landmark_name,omitempty"`
	BuffType        string    `json:"buff_type"`
	BuffName        string    `json:"buff_name"`
	BuffDescription string    `json:"buff_description"`
	BuffValue       float64   `json:"buff_value"`
	SlottedAt       time.Time `json:"slotted_at"`
	ExpiresAt       time.Time `json:"expires_at"`
	CanSwapAt       time.Time `json:"can_swap_at"`
}

// CollectedRelicDTO lists any relic claimed by the player for the Relic Vault grid and detail view.
type CollectedRelicDTO struct {
	FindingClaimID string    `json:"finding_claim_id"`
	FindingID      string    `json:"finding_id"`
	SpriteKey      string    `json:"sprite_key"`
	RelicTitle     string    `json:"relic_title"`
	LandmarkName   string    `json:"landmark_name"`
	Kind           string    `json:"kind"`
	ClaimedAt      time.Time `json:"claimed_at"`
	ConsumedFor    *string   `json:"consumed_for,omitempty"`
	BuffName       string    `json:"buff_name,omitempty"`
	BuffDesc       string    `json:"buff_description,omitempty"`
}

// ClaimedRareRelicDTO exposes claimed exclusive rare_relic landmarks for faded First Discoverer map plaques.
type ClaimedRareRelicDTO struct {
	ID                string    `json:"id"`
	H3Index           string    `json:"h3_index"`
	SpriteKey         string    `json:"sprite_key"`
	RelicTitle        string    `json:"relic_title"`
	LandmarkName      string    `json:"landmark_name"`
	ClaimedByUsername string    `json:"claimed_by_username"`
	ClaimedAt         time.Time `json:"claimed_at"`
	Lat               float64   `json:"lat"`
	Lon               float64   `json:"lon"`
}

// HomeTierInfoDTO describes the player's current Home Hut tier and next upgrade requirements.
type HomeTierInfoDTO struct {
	Level             int    `json:"level"`
	Title             string `json:"title"`
	BuildRadius       int    `json:"build_radius"`
	RelicSlots        int    `json:"relic_slots"`
	NextLevel         *int   `json:"next_level,omitempty"`
	NextTitle         string `json:"next_title,omitempty"`
	NextScienceCost   int    `json:"next_science_cost,omitempty"`
	NextWoodCost      int    `json:"next_wood_cost,omitempty"`
	NextStoneCost     int    `json:"next_stone_cost,omitempty"`
	NextCoalCost      int    `json:"next_coal_cost,omitempty"`
	NextCoinsCost     int    `json:"next_coins_cost,omitempty"`
	NextRelicCount    int    `json:"next_relic_count,omitempty"`
	NextMinRareRelics int    `json:"next_min_rare_relics,omitempty"`
	NextRequiredEra   int    `json:"next_required_era,omitempty"`
	NextRequiredTech  string `json:"next_required_tech,omitempty"`
}

// StructureDTO represents a co-op building placed on a hex.
type StructureDTO struct {
	ID              string              `json:"id"`
	H3Index         string              `json:"h3_index"`
	FactionID       string              `json:"faction_id"`
	BuilderID       string              `json:"builder_id"`
	Kind            string              `json:"kind"`
	Status          string              `json:"status"`
	Cost            Resources           `json:"cost"`
	Progress        Resources           `json:"progress"`
	VisionRadius    int                 `json:"vision_radius"`
	BuildRadius     int                 `json:"build_radius"`
	Level           int                 `json:"level"`
	Connected       bool                `json:"connected"`
	InTerritory     bool                `json:"in_territory"`
	InHomeRange     bool                `json:"in_home_range,omitempty"`
	StoredFood        float64             `json:"stored_food,omitempty"`
	FoodCap           int                 `json:"food_cap,omitempty"`
	FoodPerHour       float64             `json:"food_per_hour,omitempty"`
	WarehouseCap      int                 `json:"warehouse_cap,omitempty"`
	MyStoredResources   *Resources          `json:"my_stored_resources,omitempty"`
	MyStoredTotal       int                 `json:"my_stored_total,omitempty"`
	HasStoredItems      bool                `json:"has_stored_items,omitempty"`
	UpgradeTargetLevel  *int                `json:"upgrade_target_level,omitempty"`
	UpgradeCost         *Resources          `json:"upgrade_cost,omitempty"`
	UpgradeProgress     *Resources          `json:"upgrade_progress,omitempty"`
	UpgradeCoinCost     int                 `json:"upgrade_coin_cost,omitempty"`
	UpgradeCoinProgress int                 `json:"upgrade_coin_progress,omitempty"`
	ActiveCalamityID    *string             `json:"active_calamity_id,omitempty"`
	ActiveCalamityKind  *string             `json:"active_calamity_kind,omitempty"`
	ActiveCalamityTitle *string             `json:"active_calamity_title,omitempty"`
	PowerDemand         float64             `json:"power_demand,omitempty"`
	PowerOutput         float64             `json:"power_output,omitempty"`
	IsPowered           *bool               `json:"is_powered,omitempty"`
	FuelWood            float64             `json:"fuel_wood,omitempty"`
	FuelCoal            float64             `json:"fuel_coal,omitempty"`
	LastProducedAt      *time.Time          `json:"last_produced_at,omitempty"`
	TaxCoinsPending int                 `json:"tax_coins_pending,omitempty"`
	IsForSale       bool                `json:"is_for_sale,omitempty"`
	SalePriceCoins  *int                `json:"sale_price_coins,omitempty"`
	SaleResources   *Resources          `json:"sale_resources,omitempty"`
	SoleFunded      bool                `json:"sole_funded,omitempty"`
	StewardID       *string             `json:"steward_id,omitempty"`
	StewardUsername *string             `json:"steward_username,omitempty"`
	StewardScore    float64             `json:"steward_score,omitempty"`
	MyShareScore    float64             `json:"my_share_score,omitempty"`
	MySharePercent  float64             `json:"my_share_percent,omitempty"`
	Contributors    []StructureShareDTO `json:"contributors,omitempty"`
	CreatedAt       time.Time           `json:"created_at"`
	CompletedAt     *time.Time          `json:"completed_at,omitempty"`
}

// FactionEconomyDTO summarizes shared faction population, granary upkeep, citizen output, and famine decay state.
type FactionEconomyDTO struct {
	FactionID           string     `json:"faction_id"`
	FactionName         string     `json:"faction_name"`
	Population          int        `json:"population"`
	HousingPopulation   int        `json:"housing_population"`
	TerritoryPopulation int        `json:"territory_population"`
	UniqueVisionHexes   int        `json:"unique_vision_hexes"`
	GranaryFood       float64    `json:"granary_food"`
	GranaryCap        int        `json:"granary_cap"`
	UpkeepPerHour     float64    `json:"upkeep_per_hour"`
	SciencePerHour    float64    `json:"science_per_hour"`
	EraPerHour        float64    `json:"era_per_hour"`
	ActivePlayers72h  int        `json:"active_players_72h"`
	HoursUntilEmpty   *float64   `json:"hours_until_empty,omitempty"`
	InFamine          bool       `json:"in_famine"`
	FamineStartedAt   *time.Time `json:"famine_started_at,omitempty"`
	FamineGraceEndsAt *time.Time `json:"famine_grace_ends_at,omitempty"`
	NextDecayAt       *time.Time `json:"next_decay_at,omitempty"`
}

// TerritoryZoneDTO describes a structure stake participating in territory evaluation.
type TerritoryZoneDTO struct {
	StructureID string `json:"structure_id"`
	Kind        string `json:"kind"`
	CenterH3    string `json:"center_h3"`
	Center      LatLng `json:"center"`
	BuildRadius int    `json:"build_radius"`
	Connected   bool   `json:"connected"`
	Status      string `json:"status"`
}

// TerritoryDTO captures a player's connected Home territory and boundary polygon.
type TerritoryDTO struct {
	HasHome         bool               `json:"has_home"`
	HomeStructureID *string            `json:"home_structure_id,omitempty"`
	Zones           []TerritoryZoneDTO `json:"zones"`
	BoundaryGeoJSON json.RawMessage    `json:"boundary_geojson,omitempty"`
}

// NearbyPlayerDTO exposes another player's coarse hex-snapped presence (never raw GPS).
type NearbyPlayerDTO struct {
	PlayerID        string    `json:"player_id"`
	Username        string    `json:"username"`
	FactionID       string    `json:"faction_id"`
	Kin             string    `json:"kin,omitempty"`
	AvatarTier      int       `json:"avatar_tier"`
	AvatarSpriteKey string    `json:"avatar_sprite_key,omitempty"`
	H3Index         string    `json:"h3_index"`
	Center          LatLng    `json:"center"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// KinOptionDTO describes one selectable Kin for registration and the one-time picker.
type KinOptionDTO struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Title            string `json:"title"`
	Palette          string `json:"palette"`
	PerkSummary      string `json:"perk_summary"`
	PreviewSpriteKey string `json:"preview_sprite_key"`
}

// RegionEventDTO is a spatial event returned in delta sync responses.
type RegionEventDTO struct {
	Seq       int64          `json:"seq"`
	ParentH3  string         `json:"-"`
	EventType string         `json:"event_type"`
	Payload   map[string]any `json:"payload"`
	CreatedAt time.Time      `json:"created_at"`
}

// EconomyConfig mirrors the single-row economy_config table.
type EconomyConfig struct {
	MarketTaxPct           float64 `json:"market_tax_pct"`
	MarketCharterWood      int     `json:"market_charter_wood"`
	MarketCharterStone     int     `json:"market_charter_stone"`
	MarketCharterCoins     int     `json:"market_charter_coins"`
	ExpeditionCoinReward   int     `json:"expedition_coin_reward"`
	RareRelicCoinReward    int     `json:"rare_relic_coin_reward"`
	CaravanCoinReward      int     `json:"caravan_coin_reward"`
	NPCSellRate            int     `json:"npc_sell_rate"`
	NPCBuyRate             int     `json:"npc_buy_rate"`
	NPCDailyTillCap        int     `json:"npc_daily_till_cap"`
	ListingTTLHours        int     `json:"listing_ttl_hours"`
	StructureRelocateCoins int     `json:"structure_relocate_coins"`
	StructureSaleMode      string  `json:"structure_sale_mode"`
}

// MarketListingDTO exposes an active P2P escrow listing at a Market structure.
type MarketListingDTO struct {
	ID             int64     `json:"id"`
	StructureID    string    `json:"structure_id"`
	SellerID       string    `json:"seller_id"`
	SellerUsername string    `json:"seller_username"`
	Resource       string    `json:"resource"`
	Qty            int       `json:"qty"`
	PriceCoins     int       `json:"price_coins"`
	FindingClaimID *string   `json:"finding_claim_id,omitempty"`
	RelicTitle     string    `json:"relic_title,omitempty"`
	RelicSpriteKey string    `json:"relic_sprite_key,omitempty"`
	Status         string    `json:"status"`
	IsMine         bool      `json:"is_mine"`
	ExpiresAt      time.Time `json:"expires_at"`
	CreatedAt      time.Time `json:"created_at"`
}

// RemoteMarketListingDTO is returned by remote Market browse (Banking tech).
type RemoteMarketListingDTO struct {
	MarketListingDTO
	MarketLevel int `json:"market_level"`
}

// HarvestFestivalResponse is returned after hosting a 24h faction Harvest Festival.
type HarvestFestivalResponse struct {
	FestivalExpiresAt time.Time     `json:"festival_expires_at"`
	GranaryFood       float64       `json:"granary_food"`
	EraScoreGained    int           `json:"era_score_gained"`
	Player            PlayerProfile `json:"player"`
}

// SynthesizeRelicResponse is returned after forging an ancient_ruin Relic via Antiquities.
type SynthesizeRelicResponse struct {
	FindingClaimID string        `json:"finding_claim_id"`
	SpriteKey      string        `json:"sprite_key"`
	RelicTitle     string        `json:"relic_title"`
	LandmarkName   string        `json:"landmark_name"`
	EraScoreGained int           `json:"era_score_gained"`
	Player         PlayerProfile `json:"player"`
}

// FactionWonderDTO describes a co-op Faction Wonder and its completion progress.
type FactionWonderDTO struct {
	ID              string     `json:"id"`
	Slug            string     `json:"slug"`
	Title           string     `json:"title"`
	Description     string     `json:"description"`
	SpriteKey       string     `json:"sprite_key"`
	PerkSummary     string     `json:"perk_summary"`
	WoodTarget      int        `json:"wood_target"`
	WoodProgress    int        `json:"wood_progress"`
	StoneTarget     int        `json:"stone_target"`
	StoneProgress   int        `json:"stone_progress"`
	FoodTarget      int        `json:"food_target"`
	FoodProgress    int        `json:"food_progress"`
	ScienceTarget   int        `json:"science_target"`
	ScienceProgress int        `json:"science_progress"`
	CoinsTarget     int        `json:"coins_target"`
	CoinsProgress   int        `json:"coins_progress"`
	CompletedAt     *time.Time `json:"completed_at,omitempty"`
	MyContribution  int        `json:"my_contribution"`
}

// HallOfFameWonderDTO summarizes a completed Wonder publicly.
type HallOfFameWonderDTO struct {
	Title       string    `json:"title"`
	SpriteKey   string    `json:"sprite_key"`
	PerkSummary string    `json:"perk_summary"`
	FactionName string    `json:"faction_name"`
	CompletedAt time.Time `json:"completed_at"`
}

// HallOfFameFactionDTO summarizes aggregate faction progress publicly with no individual player identifiers.
type HallOfFameFactionDTO struct {
	FactionName         string  `json:"faction_name"`
	MemberCount         int     `json:"member_count"`
	Population          int     `json:"population"`
	HousingPopulation   int     `json:"housing_population"`
	TerritoryPopulation int     `json:"territory_population"`
	TotalWalkedKM       float64 `json:"total_walked_km"`
	TotalEraScore       int     `json:"total_era_score"`
	TotalStructures     int     `json:"total_structures"`
	TotalRelics         int     `json:"total_relics"`
	WondersCompleted    int     `json:"wonders_completed"`
	CalamitiesFixed     int     `json:"calamities_fixed"`
}

// HallOfFameDTO is served publicly at GET /api/v1/hall-of-fame.
type HallOfFameDTO struct {
	CompletedWonders []HallOfFameWonderDTO  `json:"completed_wonders"`
	FactionStats     []HallOfFameFactionDTO `json:"faction_stats"`
}

// PlayerPowerGridDTO summarizes the player's personal Electricity Grid (Option A).
type PlayerPowerGridDTO struct {
	Supply          float64 `json:"supply"`
	Demand          float64 `json:"demand"`
	BatteryChargeWh float64 `json:"battery_charge_wh"`
	BatteryCapWh    float64 `json:"battery_cap_wh"`
	SolarPct        int     `json:"solar_pct"`
	IsDaytime       bool    `json:"is_daytime"`
	PoweredCount    int     `json:"powered_count"`
	UnpoweredCount  int     `json:"unpowered_count"`
}

// PlayerMarketBoostDTO represents a timed buff bought at a Market.
type PlayerMarketBoostDTO struct {
	ID          string    `json:"id"`
	Kind        string    `json:"kind"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	ExpiresAt   time.Time `json:"expires_at"`
	CreatedAt   time.Time `json:"created_at"`
}

// MarketBoostOfferDTO describes a Market Boost available for purchase at a Market.
type MarketBoostOfferDTO struct {
	Kind            string     `json:"kind"`
	Title           string     `json:"title"`
	Description     string     `json:"description"`
	MinLevel        int        `json:"min_level"`
	PriceCoins      int        `json:"price_coins"`
	DurationMinutes int        `json:"duration_minutes"`
	Unlocked        bool       `json:"unlocked"`
	Active          bool       `json:"active"`
	ExpiresAt       *time.Time `json:"expires_at,omitempty"`
}

// MarketSpecialOfferDTO describes a daily Market deal or Lucky Mystery Crate.
type MarketSpecialOfferDTO struct {
	OfferID      string `json:"offer_id"`
	Kind         string `json:"kind"`
	Title        string `json:"title"`
	Description  string `json:"description"`
	PriceCoins   int    `json:"price_coins"`
	Resource     string `json:"resource,omitempty"`
	Qty          int    `json:"qty,omitempty"`
	MinLevel     int    `json:"min_level"`
	Unlocked     bool   `json:"unlocked"`
	ClaimedToday bool   `json:"claimed_today"`
}

// MarketBuyOrderDTO describes a faction-wide Wanted Buy Order with escrowed Coins.
type MarketBuyOrderDTO struct {
	ID            int64     `json:"id"`
	StructureID   string    `json:"structure_id"`
	BuyerID       string    `json:"buyer_id"`
	BuyerUsername string    `json:"buyer_username"`
	Resource      string    `json:"resource"`
	Qty           int       `json:"qty"`
	PriceCoins    int       `json:"price_coins"`
	Status        string    `json:"status"`
	IsMine        bool      `json:"is_mine"`
	ExpiresAt     time.Time `json:"expires_at"`
	CreatedAt     time.Time `json:"created_at"`
}

// MarketDetailsResponse returns active listings, boosts, daily specials, buy orders, NPC vendor rates/till status, and Steward tax info.
type MarketDetailsResponse struct {
	StructureID       string                  `json:"structure_id"`
	MarketLevel       int                     `json:"market_level"`
	StewardUsername   *string                 `json:"steward_username,omitempty"`
	IsSteward         bool                    `json:"is_steward"`
	TaxCoinsPending   int                     `json:"tax_coins_pending"`
	MarketTaxPct      float64                 `json:"market_tax_pct"`
	ListingTTLHours   int                     `json:"listing_ttl_hours"`
	NPCSellRate       int                     `json:"npc_sell_rate"`
	NPCBuyRate        int                     `json:"npc_buy_rate"`
	NPCDailyTillCap   int                     `json:"npc_daily_till_cap"`
	NPCTillRemaining  int                     `json:"npc_till_remaining"`
	HotDemandResource string                  `json:"hot_demand_resource,omitempty"`
	HotDemandSellRate int                     `json:"hot_demand_sell_rate,omitempty"`
	DailyBoostsUsed   int                     `json:"daily_boosts_used"`
	DailyBoostsCap    int                     `json:"daily_boosts_cap"`
	BoostOffers       []MarketBoostOfferDTO   `json:"boost_offers,omitempty"`
	SpecialOffers     []MarketSpecialOfferDTO `json:"special_offers,omitempty"`
	Listings          []MarketListingDTO      `json:"listings"`
	BuyOrders         []MarketBuyOrderDTO     `json:"buy_orders,omitempty"`
}

// WanderingSpawnDTO exposes a timed rotating event on an active-visible hex.
type WanderingSpawnDTO struct {
	ID              string    `json:"id"`
	H3Index         string    `json:"h3_index"`
	Kind            string    `json:"kind"`
	Title           string    `json:"title"`
	RewardResources Resources `json:"reward_resources"`
	RewardCoins     int       `json:"reward_coins"`
	RewardEra       int       `json:"reward_era"`
	Lat             float64   `json:"lat"`
	Lon             float64   `json:"lon"`
	ExpiresAt       time.Time `json:"expires_at"`
}

// WalkStreakDTO reports a player's daily walking streak and rain-day grace status.
type WalkStreakDTO struct {
	Days          int     `json:"days"`
	BonusPct      int     `json:"bonus_pct"`
	ActiveToday   bool    `json:"active_today"`
	GraceUsedWeek bool    `json:"grace_used_week"`
	LastActiveDay *string `json:"last_active_day,omitempty"`
}

// DailyContractDTO represents one of the player's 3 daily UTC mini-goals.
type DailyContractDTO struct {
	ID              string     `json:"id"`
	Slot            int        `json:"slot"`
	Kind            string     `json:"kind"`
	Title           string     `json:"title"`
	Target          int        `json:"target"`
	Progress        int        `json:"progress"`
	RewardResources Resources  `json:"reward_resources"`
	RewardCoins     int        `json:"reward_coins"`
	RewardEra       int        `json:"reward_era"`
	Completed       bool       `json:"completed"`
	Claimed         bool       `json:"claimed"`
	ClaimedAt       *time.Time `json:"claimed_at,omitempty"`
}

// WeeklyProjectDTO represents the faction's shared 7-day co-op goal.
type WeeklyProjectDTO struct {
	ID                string     `json:"id"`
	WeekKey           string     `json:"week_key"`
	Title             string     `json:"title"`
	Description       string     `json:"description"`
	TargetWood        int        `json:"target_wood"`
	TargetStone       int        `json:"target_stone"`
	TargetFood        int        `json:"target_food"`
	TargetWalkM       int        `json:"target_walk_m"`
	ProgressWood      int        `json:"progress_wood"`
	ProgressStone     int        `json:"progress_stone"`
	ProgressFood      int        `json:"progress_food"`
	ProgressWalkM     int        `json:"progress_walk_m"`
	MyWood            int        `json:"my_wood"`
	MyStone           int        `json:"my_stone"`
	MyFood            int        `json:"my_food"`
	MyWalkM           int        `json:"my_walk_m"`
	Status            string     `json:"status"`
	CompletedAt       *time.Time `json:"completed_at,omitempty"`
	BuffExpiresAt     *time.Time `json:"buff_expires_at,omitempty"`
	ResetsAt          *time.Time `json:"resets_at,omitempty"`
	HarvestBuffActive bool       `json:"harvest_buff_active"`
}

// ChronicleEntryDTO is a human-readable, strict-fog-safe live feed line.
type ChronicleEntryDTO struct {
	Seq       int64     `json:"seq"`
	EventType string    `json:"event_type"`
	Summary   string    `json:"summary"`
	CreatedAt time.Time `json:"created_at"`
}

// LeaderboardEntryDTO represents one ranked faction player.
type LeaderboardEntryDTO struct {
	Rank     int     `json:"rank"`
	PlayerID string  `json:"player_id"`
	Username string  `json:"username"`
	Value    float64 `json:"value"`
	IsMe     bool    `json:"is_me"`
}

// FactionLeaderboardsDTO groups the 4 friendly co-op rankings.
type FactionLeaderboardsDTO struct {
	EraScore          []LeaderboardEntryDTO `json:"era_score"`
	WalkedKM          []LeaderboardEntryDTO `json:"walked_km"`
	RelicCount        []LeaderboardEntryDTO `json:"relic_count"`
	StewardStructures []LeaderboardEntryDTO `json:"steward_structures"`
}

// PlayerStatsDTO captures personal progression metrics for the Town Hub Stats tab & share card.
type PlayerStatsDTO struct {
	Username              string  `json:"username"`
	KinName               string  `json:"kin_name,omitempty"`
	AvatarSpriteKey       string  `json:"avatar_sprite_key,omitempty"`
	Era                   int     `json:"era"`
	EraName               string  `json:"era_name"`
	EraScore              int     `json:"era_score"`
	WalkedMeters          float64 `json:"walked_meters"`
	StreakDays            int     `json:"streak_days"`
	HexesDiscovered       int     `json:"hexes_discovered"`
	FirstDiscoveries      int     `json:"first_discoveries"`
	RelicsCollected       int     `json:"relics_collected"`
	RelicsTotal           int     `json:"relics_total"`
	RareRelicsCollected   int     `json:"rare_relics_collected"`
	TechsUnlocked         int     `json:"techs_unlocked"`
	TechsTotal            int     `json:"techs_total"`
	StructuresBuilt       int     `json:"structures_built"`
	StructuresStewarded   int     `json:"structures_stewarded"`
	CalamitiesFixed       int     `json:"calamities_fixed"`
	TrailsCompleted       int     `json:"trails_completed"`
	ContractsCompleted    int     `json:"contracts_completed"`
}

// FactionStatsDTO captures shared faction metrics for the Town Hub Stats tab.
type FactionStatsDTO struct {
	FactionName         string  `json:"faction_name"`
	MemberCount         int     `json:"member_count"`
	ActivePlayers72h    int     `json:"active_players_72h"`
	Population          int     `json:"population"`
	HousingPopulation   int     `json:"housing_population"`
	TerritoryPopulation int     `json:"territory_population"`
	UniqueVisionHexes   int     `json:"unique_vision_hexes"`
	TotalWalkedMeters float64 `json:"total_walked_meters"`
	TotalEraScore     int     `json:"total_era_score"`
	TotalStructures   int     `json:"total_structures"`
	TotalRelics       int     `json:"total_relics"`
	WondersCompleted  int     `json:"wonders_completed"`
	CalamitiesFixed   int     `json:"calamities_fixed"`
	GranaryFood       float64 `json:"granary_food"`
	GranaryCap        int     `json:"granary_cap"`
}

// SocialHubResponse powers the 5-tab Daily / Co-op / Chronicle / Ranks / Stats sheet.
type SocialHubResponse struct {
	Streak        WalkStreakDTO          `json:"streak"`
	Contracts     []DailyContractDTO     `json:"contracts"`
	WeeklyProject      WeeklyProjectDTO       `json:"weekly_project"`
	PastWeeklyProjects []WeeklyProjectDTO     `json:"past_weekly_projects,omitempty"`
	Chronicle          []ChronicleEntryDTO    `json:"chronicle"`
	Leaderboards  FactionLeaderboardsDTO `json:"leaderboards"`
	PlayerStats   *PlayerStatsDTO        `json:"player_stats,omitempty"`
	FactionStats  *FactionStatsDTO       `json:"faction_stats,omitempty"`
}

// TrailWaypointDTO represents one beacon along a 3-beacon Expedition Trail.
type TrailWaypointDTO struct {
	Step      int        `json:"step"`
	H3Index   string     `json:"h3_index"`
	Label     string     `json:"label"`
	Lat       float64    `json:"lat"`
	Lon       float64    `json:"lon"`
	VisitedAt *time.Time `json:"visited_at,omitempty"`
}

// ExpeditionTrailDTO describes a player's active 3-beacon walking loop.
type ExpeditionTrailDTO struct {
	ID            string             `json:"id"`
	Status        string             `json:"status"`
	Waypoints     []TrailWaypointDTO `json:"waypoints"`
	RoutePoints   []LatLng           `json:"route_points,omitempty"`
	CurrentStep   int                `json:"current_step"`
	StartedAt     time.Time          `json:"started_at"`
	ExpiresAt     time.Time          `json:"expires_at"`
	CompletedAt   *time.Time         `json:"completed_at,omitempty"`
	RewardCoins   int                `json:"reward_coins"`
	RewardScience int                `json:"reward_science"`
	RewardEra     int                `json:"reward_era"`
}

// PolderStormDTO represents an active fairy-tale calamity on an active faction structure.
type PolderStormDTO struct {
	ID               string    `json:"id"`
	StructureID      string    `json:"structure_id"`
	H3Index          string    `json:"h3_index"`
	Title            string    `json:"title"`
	CalamityKind     string    `json:"calamity_kind,omitempty"`
	Status           string    `json:"status"`
	RewardCoins      int       `json:"reward_coins"`
	RewardEra        int       `json:"reward_era"`
	StewardBonusFood int       `json:"steward_bonus_food"`
	Lat              float64   `json:"lat"`
	Lon              float64   `json:"lon"`
	StartedAt        time.Time `json:"started_at"`
	ExpiresAt        time.Time `json:"expires_at"`
}

// ActiveTechResearchDTO describes a player's active walk-to-research technology project.
type ActiveTechResearchDTO struct {
	TechID         string    `json:"tech_id"`
	Title          string    `json:"title"`
	SpriteKey      string    `json:"sprite_key"`
	Era            int       `json:"era"`
	RequiredMeters float64   `json:"required_meters"`
	WalkedMeters   float64   `json:"walked_meters"`
	PaidScience    int       `json:"paid_science"`
	PaidCoins      int       `json:"paid_coins"`
	PaidFood       int       `json:"paid_food"`
	StartedAt      time.Time `json:"started_at"`
}

// TechNodeDTO represents one researchable technology node in the 7-Era Tech Tree.
type TechNodeDTO struct {
	ID                 string   `json:"id"`
	Era                int      `json:"era"`
	EraName            string   `json:"era_name"`
	Title              string   `json:"title"`
	Subtitle           string   `json:"subtitle"`
	Description        string   `json:"description"`
	SpriteKey          string   `json:"sprite_key"`
	ScienceCost        int      `json:"science_cost"`
	CoinCost           int      `json:"coin_cost"`
	FoodCost           int      `json:"food_cost"`
	RequiredWalkMeters float64  `json:"required_walk_meters"`
	SavedWalkedMeters  float64  `json:"saved_walked_meters,omitempty"`
	Prereqs            []string `json:"prereqs"`
	UnlocksStructure   string   `json:"unlocks_structure,omitempty"`
	Repeatable         bool     `json:"repeatable,omitempty"`
	Unlocked           bool     `json:"unlocked"`
	InProgress         bool     `json:"in_progress,omitempty"`
	EraMet             bool     `json:"era_met"`
	PrereqsMet         bool     `json:"prereqs_met"`
	Affordable         bool     `json:"affordable"`
	CanResearch        bool     `json:"can_research"`
}

// TechTreeDTO returns the full 7-Era Tech Tree and active endgame boost state.
type TechTreeDTO struct {
	CurrentEra         int                    `json:"current_era"`
	CurrentEraName     string                 `json:"current_era_name"`
	ActiveResearch     *ActiveTechResearchDTO `json:"active_research,omitempty"`
	GoldenAgeExpiresAt *time.Time             `json:"golden_age_expires_at,omitempty"`
	FutureTechRank     int                    `json:"future_tech_rank,omitempty"`
	UnlockedCount      int                    `json:"unlocked_count"`
	TotalUniqueCount   int                    `json:"total_unique_count"`
	Techs              []TechNodeDTO          `json:"techs"`
}
