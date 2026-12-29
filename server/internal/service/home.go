package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"civ-server/internal/domain"
	"civ-server/internal/geo"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	MaxHomeLevel            = 6
	RelicSwapCooldown       = 24 * time.Hour // retained only for legacy references; slots now expire daily at 06:00 CET
	BeaconBuffDuration      = 30 * time.Minute
	StarlightBeaconDuration = 45 * time.Minute
	BeaconRangeHexes        = 5
	HomeStrideRangeHex      = 5
	HomeStrideRangeHexLv5   = 8
	HomeUpgradeEraBonus     = 25
)

// relicResetZone is fixed CET (UTC+1, no DST shift) so daily Relic resets happen at 06:00 CET (05:00 UTC) year-round.
var relicResetZone = time.FixedZone("CET", 3600)

// NextRelicDailyReset returns the next strictly-future 06:00:00 CET instant in UTC.
func NextRelicDailyReset(now time.Time) time.Time {
	local := now.In(relicResetZone)
	target := time.Date(local.Year(), local.Month(), local.Day(), 6, 0, 0, 0, relicResetZone)
	if !target.After(local) {
		target = target.AddDate(0, 0, 1)
	}
	return target.UTC()
}

// ExpireStaleRelicSlots releases any slotted relics whose expires_at <= now back to Available
// (finding_claims.consumed_for = NULL) and removes their slot rows. Pass playerID == "" to sweep all players.
func ExpireStaleRelicSlots(ctx context.Context, q querier, playerID string, now time.Time) (int64, error) {
	if playerID != "" {
		if _, err := q.Exec(ctx, `
			UPDATE finding_claims
			SET consumed_for = NULL, consumed_at = NULL
			WHERE id IN (
				SELECT finding_claim_id
				FROM player_relic_slots
				WHERE player_id = $2
				  AND expires_at IS NOT NULL
				  AND expires_at <= $1
			)
		`, now, playerID); err != nil {
			return 0, fmt.Errorf("release expired player relics: %w", err)
		}
		tag, err := q.Exec(ctx, `
			DELETE FROM player_relic_slots
			WHERE player_id = $2
			  AND expires_at IS NOT NULL
			  AND expires_at <= $1
		`, now, playerID)
		if err != nil {
			return 0, fmt.Errorf("delete expired player relic slots: %w", err)
		}
		return tag.RowsAffected(), nil
	}
	if _, err := q.Exec(ctx, `
		UPDATE finding_claims
		SET consumed_for = NULL, consumed_at = NULL
		WHERE id IN (
			SELECT finding_claim_id
			FROM player_relic_slots
			WHERE expires_at IS NOT NULL
			  AND expires_at <= $1
		)
	`, now); err != nil {
		return 0, fmt.Errorf("release expired relics: %w", err)
	}
	tag, err := q.Exec(ctx, `
		DELETE FROM player_relic_slots
		WHERE expires_at IS NOT NULL
		  AND expires_at <= $1
	`, now)
	if err != nil {
		return 0, fmt.Errorf("delete expired relic slots: %w", err)
	}
	return tag.RowsAffected(), nil
}

// HomeTierSpec defines upgrade cost, gates, build radius, and Relic Display slots for each Home Hut tier.
type HomeTierSpec struct {
	Level         int
	Title         string
	ScienceCost   int
	WoodCost      int
	StoneCost     int
	CoalCost      int
	CoinsCost     int
	RelicCount    int
	MinRareRelics int
	RequiredEra   int
	RequiredTech  string
	BuildRadius   int
	RelicSlots    int
}

var homeTierSpecs = map[int]HomeTierSpec{
	1: {Level: 1, Title: "Settler's Hut", BuildRadius: 8, RelicSlots: 0},
	2: {Level: 2, Title: "Homestead", ScienceCost: 30, RelicCount: 1, MinRareRelics: 0, BuildRadius: 8, RelicSlots: 0},
	3: {Level: 3, Title: "Lodge", ScienceCost: 75, RelicCount: 2, MinRareRelics: 0, BuildRadius: 12, RelicSlots: 1},
	4: {Level: 4, Title: "Citadel", ScienceCost: 150, RelicCount: 3, MinRareRelics: 1, BuildRadius: 12, RelicSlots: 2},
	5: {Level: 5, Title: "Grand Manor", ScienceCost: 400, WoodCost: 120, StoneCost: 100, CoalCost: 40, CoinsCost: 500, RelicCount: 4, MinRareRelics: 1, RequiredEra: 5, RequiredTech: "steam_workshops", BuildRadius: 14, RelicSlots: 3},
	6: {Level: 6, Title: "Starlight Sanctuary", ScienceCost: 900, WoodCost: 250, StoneCost: 200, CoalCost: 100, CoinsCost: 1250, RelicCount: 5, MinRareRelics: 2, RequiredEra: 8, BuildRadius: 16, RelicSlots: 4},
}

// HomeTierSpecFor returns the tier definition for a Home Hut level (clamped to 1..6).
func HomeTierSpecFor(level int) HomeTierSpec {
	if level < 1 {
		level = 1
	}
	if level > MaxHomeLevel {
		level = MaxHomeLevel
	}
	return homeTierSpecs[level]
}

// BuildHomeTierInfo returns UI-ready tier metadata and next upgrade requirements.
func BuildHomeTierInfo(level int) *domain.HomeTierInfoDTO {
	if level <= 0 {
		return nil
	}
	cur := HomeTierSpecFor(level)
	dto := &domain.HomeTierInfoDTO{
		Level:       cur.Level,
		Title:       cur.Title,
		BuildRadius: cur.BuildRadius,
		RelicSlots:  cur.RelicSlots,
	}
	if cur.Level < MaxHomeLevel {
		next := HomeTierSpecFor(cur.Level + 1)
		nextLvl := next.Level
		dto.NextLevel = &nextLvl
		dto.NextTitle = next.Title
		dto.NextScienceCost = next.ScienceCost
		dto.NextWoodCost = next.WoodCost
		dto.NextStoneCost = next.StoneCost
		dto.NextCoalCost = next.CoalCost
		dto.NextCoinsCost = next.CoinsCost
		dto.NextRelicCount = next.RelicCount
		dto.NextMinRareRelics = next.MinRareRelics
		dto.NextRequiredEra = next.RequiredEra
		dto.NextRequiredTech = next.RequiredTech
	}
	return dto
}

// RelicBuffSpec describes the deterministic passive buff derived for a relic finding.
type RelicBuffSpec struct {
	Type        string
	Name        string
	Description string
	Value       float64
}

// DeriveRelicBuffBySprite returns the unique, non-duplicate perk for each of the 31 collectible Relic sprites.
func DeriveRelicBuffBySprite(spriteKey, kind string) RelicBuffSpec {
	isRare := kind == "rare_relic"
	name := RelicDisplayName(spriteKey)
	switch strings.TrimSpace(spriteKey) {
	case "relic_bronze_spyglass":
		if isRare {
			return RelicBuffSpec{
				Type:        "fog_radius",
				Name:        name,
				Description: "Expands personal fog-clearing disk from k=1 (7 hexes) to k=2 (19 hexes)",
				Value:       2,
			}
		}
		return RelicBuffSpec{
			Type:        "fog_radius",
			Name:        name,
			Description: "+36h Shroud memory and sharper horizon survey on k=1 fog clears",
			Value:       1,
		}
	case "relic_cartographers_astrolabe":
		v := 2.0
		if isRare {
			v = 4.0
		}
		return RelicBuffSpec{
			Type:        "first_discovery_science",
			Name:        name,
			Description: fmt.Sprintf("+%d Science per first-discovered hex", int(v)),
			Value:       v,
		}
	case "relic_silver_wayfarer_lantern":
		v := 48.0
		if isRare {
			v = 96.0
		}
		return RelicBuffSpec{
			Type:        "shroud_memory",
			Name:        name,
			Description: fmt.Sprintf("+%dh personal Shroud memory", int(v)),
			Value:       v,
		}
	case "relic_polder_plowshare":
		v := 1.0
		if isRare {
			v = 2.0
		}
		return RelicBuffSpec{
			Type:        "wheat_pasture_bonus",
			Name:        name,
			Description: fmt.Sprintf("+%d Food on wheat & pasture harvests", int(v)),
			Value:       v,
		}
	case "relic_golden_sickle":
		v := 15.0
		if isRare {
			v = 25.0
		}
		return RelicBuffSpec{
			Type:        "farm_silo_pct",
			Name:        name,
			Description: fmt.Sprintf("+%d%% Food on Polder Farm harvests", int(v)),
			Value:       v,
		}
	case "relic_golden_tulip":
		v := 2.0
		era := 3
		if isRare {
			v = 3.0
			era = 5
		}
		return RelicBuffSpec{
			Type:        "berries_park_bonus",
			Name:        name,
			Description: fmt.Sprintf("+%d Food on berry nodes & +%d Era on park harvests", int(v), era),
			Value:       v,
		}
	case "relic_canal_compass":
		v := 1.5
		if isRare {
			v = 2.5
		}
		return RelicBuffSpec{
			Type:        "cycling_cap",
			Name:        name,
			Description: fmt.Sprintf("Raises cycling 50%%-credit ceiling from 7.0 to %.1f m/s", 7.0+v),
			Value:       v,
		}
	case "relic_golden_compass":
		v := 10.0
		if isRare {
			v = 20.0
		}
		return RelicBuffSpec{
			Type:        "walk_distance_pct",
			Name:        name,
			Description: fmt.Sprintf("+%d%% credited outdoor walk distance", int(v)),
			Value:       v,
		}
	case "relic_wind_vane":
		v := 10.0
		if isRare {
			v = 20.0
		}
		return RelicBuffSpec{
			Type:        "trail_coins_bonus",
			Name:        name,
			Description: fmt.Sprintf("+%d Coins on completed 3-Beacon Trails", int(v)),
			Value:       v,
		}
	case "relic_scholars_ancient_scroll":
		v := 2.0
		if isRare {
			v = 3.0
		}
		return RelicBuffSpec{
			Type:        "civic_study_science",
			Name:        name,
			Description: fmt.Sprintf("+%d Science on Civic Study harvests", int(v)),
			Value:       v,
		}
	case "relic_leather_grimoire":
		v := 6.0
		if isRare {
			v = 10.0
		}
		return RelicBuffSpec{
			Type:        "expedition_science",
			Name:        name,
			Description: fmt.Sprintf("+%d Science on 2 km Expedition milestones", int(v)),
			Value:       v,
		}
	case "relic_quill_and_inkwell":
		v := 8.0
		if isRare {
			v = 15.0
		}
		return RelicBuffSpec{
			Type:        "tech_science_discount_pct",
			Name:        name,
			Description: fmt.Sprintf("-%d%% Science cost when starting Tech Research", int(v)),
			Value:       v,
		}
	case "relic_winged_boots":
		v := 15.0
		if isRare {
			v = 25.0
		}
		return RelicBuffSpec{
			Type:        "tech_walk_pct",
			Name:        name,
			Description: fmt.Sprintf("+%d%% walk credit toward active Tech Research", int(v)),
			Value:       v,
		}
	case "relic_scout_cloak":
		v := 25.0
		if isRare {
			v = 50.0
		}
		return RelicBuffSpec{
			Type:        "wandering_bonus_pct",
			Name:        name,
			Description: fmt.Sprintf("+%d%% resources & Coins from Wandering Spawns", int(v)),
			Value:       v,
		}
	case "relic_copper_kettle":
		v := 75.0
		if isRare {
			v = 125.0
		}
		return RelicBuffSpec{
			Type:        "backpack_cap_bonus",
			Name:        name,
			Description: fmt.Sprintf("+%d total Backpack Capacity", int(v)),
			Value:       v,
		}
	case "relic_pewter_tankard":
		v := 2.0
		if isRare {
			v = 4.0
		}
		return RelicBuffSpec{
			Type:        "granary_coins_bonus",
			Name:        name,
			Description: fmt.Sprintf("+%d Coins on Granary Food deposits", int(v)),
			Value:       v,
		}
	case "relic_delft_blue_vase":
		v := 15.0
		if isRare {
			v = 25.0
		}
		return RelicBuffSpec{
			Type:        "passive_collect_pct",
			Name:        name,
			Description: fmt.Sprintf("+%d%% output when collecting your own Mill, School, or Pier", int(v)),
			Value:       v,
		}
	case "relic_ancient_hourglass":
		v := 15.0
		if isRare {
			v = 25.0
		}
		return RelicBuffSpec{
			Type:        "autopilot_yield_pct",
			Name:        name,
			Description: fmt.Sprintf("Pocket Autopilot yield raised from 60%% to %d%%", 60+int(v)),
			Value:       v,
		}
	case "relic_mossy_stone_sundial":
		v := 60.0
		if isRare {
			v = 120.0
		}
		return RelicBuffSpec{
			Type:        "node_cooldown_mins",
			Name:        name,
			Description: fmt.Sprintf("-%dm fixed resource node harvest cooldown (6h → %dh)", int(v), 6-int(v)/60),
			Value:       v,
		}
	case "relic_cyan_crystal_prism":
		v := 2.0
		if isRare {
			v = 4.0
		}
		return RelicBuffSpec{
			Type:        "autopilot_era_bonus",
			Name:        name,
			Description: fmt.Sprintf("+%d Era per Autopilot sweep with actions", int(v)),
			Value:       v,
		}
	case "relic_emerald_signet_ring":
		v := 10.0
		if isRare {
			v = 15.0
		}
		return RelicBuffSpec{
			Type:        "courier_fee_pct",
			Name:        name,
			Description: fmt.Sprintf("Shared-structure Courier Fee raised from 25%% to %d%%", 25+int(v)),
			Value:       v,
		}
	case "relic_bronze_skeleton_key":
		v := 25.0
		if isRare {
			v = 50.0
		}
		return RelicBuffSpec{
			Type:        "cache_bonus_pct",
			Name:        name,
			Description: fmt.Sprintf("+%d%% resources from resource cache chests", int(v)),
			Value:       v,
		}
	case "relic_amber_pendant_necklace":
		v := 2.0
		buyOff := 2
		if isRare {
			v = 4.0
			buyOff = 3
		}
		return RelicBuffSpec{
			Type:        "npc_market_bonus_coins",
			Name:        name,
			Description: fmt.Sprintf("+%d Coins on NPC sells & -%d Coins off NPC buys", int(v), buyOff),
			Value:       v,
		}
	case "relic_viking_horn":
		v := 10.0
		if isRare {
			v = 20.0
		}
		return RelicBuffSpec{
			Type:        "calamity_coins_bonus",
			Name:        name,
			Description: fmt.Sprintf("+%d Coins when fixing Structure Calamities", int(v)),
			Value:       v,
		}
	case "relic_bronze_bell":
		v := 10.0
		if isRare {
			v = 20.0
		}
		return RelicBuffSpec{
			Type:        "calamity_era_bonus",
			Name:        name,
			Description: fmt.Sprintf("+%d Era when fixing Structure Calamities", int(v)),
			Value:       v,
		}
	case "relic_carved_oak_shield":
		v := 1.0
		if isRare {
			v = 2.0
		}
		return RelicBuffSpec{
			Type:        "wood_chop_bonus",
			Name:        name,
			Description: fmt.Sprintf("+%d Wood on oak & pine harvests", int(v)),
			Value:       v,
		}
	case "relic_iron_gauntlet":
		v := 1.0
		if isRare {
			v = 2.0
		}
		return RelicBuffSpec{
			Type:        "stone_mine_bonus",
			Name:        name,
			Description: fmt.Sprintf("+%d Stone on boulder & quarry harvests", int(v)),
			Value:       v,
		}
	case "relic_obsidian_arrowhead":
		v := 8.0
		if isRare {
			v = 15.0
		}
		return RelicBuffSpec{
			Type:        "contract_coins_bonus",
			Name:        name,
			Description: fmt.Sprintf("+%d Coins when claiming Daily Contracts", int(v)),
			Value:       v,
		}
	case "relic_polder_windmill_crest":
		v := 20.0
		if isRare {
			v = 35.0
		}
		return RelicBuffSpec{
			Type:        "build_era_pct",
			Name:        name,
			Description: fmt.Sprintf("+%d%% Era on blueprint & upgrade contributions", int(v)),
			Value:       v,
		}
	case "relic_monk_rosary":
		v := 10.0
		if isRare {
			v = 15.0
		}
		return RelicBuffSpec{
			Type:        "steward_aura_pct",
			Name:        name,
			Description: fmt.Sprintf("+%d%% extra Steward harvest bonus", int(v)),
			Value:       v,
		}
	case "relic_golden_river_chalice":
		v := 2.0
		if isRare {
			v = 3.0
		}
		return RelicBuffSpec{
			Type:        "fishing_bonus",
			Name:        name,
			Description: fmt.Sprintf("+%d Food on fishing spots & better Golden Koi odds", int(v)),
			Value:       v,
		}
	default:
		key := DeterministicRelicSpriteKey(nil, spriteKey)
		return DeriveRelicBuffBySprite(key, kind)
	}
}

// DeriveRelicBuff resolves the deterministic sprite key from findingID and delegates to DeriveRelicBuffBySprite.
func DeriveRelicBuff(findingID, kind, _ string) RelicBuffSpec {
	return DeriveRelicBuffBySprite(DeterministicRelicSpriteKey(nil, findingID), kind)
}

func describeBuffForSprite(spriteKey, relicKind string) (string, string) {
	spec := DeriveRelicBuffBySprite(spriteKey, relicKind)
	return spec.Name, spec.Description
}

// PlayerActiveBuffs aggregates active Relic Display Slot modifiers and Wayfarer's Beacon state.
type PlayerActiveBuffs struct {
	FogRadiusBonus         int
	ShroudMemoryHours      int
	FirstDiscoveryScience  int
	WheatPastureBonus      int
	FarmSiloPct            int
	BerriesFoodBonus       int
	BerriesParkEraBonus    int
	CyclingCapBonus        float64
	WalkDistancePct        int
	TrailCoinsBonus        int
	CivicStudyScienceBonus int
	ExpeditionScienceBonus int
	TechScienceDiscountPct int
	TechWalkPct            int
	WanderingBonusPct      int
	BackpackCapBonus       int
	GranaryCoinsBonus      int
	PassiveCollectPct      int
	AutopilotYieldPct      int
	NodeCooldownMins       int
	AutopilotEraBonus      int
	CourierFeePct          int
	CacheBonusPct          int
	NPCSellBonusCoins      int
	NPCBuyDiscountCoins    int
	CalamityCoinsBonus     int
	CalamityEraBonus       int
	WoodChopBonus          int
	StoneMineBonus         int
	ContractCoinsBonus     int
	BuildEraPct            int
	StewardAuraPct         int
	FishingFoodBonus       int
	FishingLuckyOdds       bool
	NodeHarvestPct         int
	ScienceBoostPct        int
	TrailWanderingEraPct   int
	// Legacy HarvestBonus retained at 0 (replaced by targeted node bonuses above).
	HarvestBonus int
	BeaconActive bool
}

// ComputeActiveBuffs aggregates passive bonuses from non-expired slotted relics and active Wayfarer's Beacon state.
func ComputeActiveBuffs(slots []domain.SlottedRelicDTO, beaconExpiresAt *time.Time, now time.Time) PlayerActiveBuffs {
	var out PlayerActiveBuffs
	for _, sl := range slots {
		if !sl.ExpiresAt.IsZero() && !sl.ExpiresAt.After(now) {
			continue
		}
		iv := int(math.Round(sl.BuffValue))
		switch sl.BuffType {
		case "fog_radius":
			if sl.RelicKind == "rare_relic" || iv >= 2 {
				if out.FogRadiusBonus < 1 {
					out.FogRadiusBonus = 1
				}
			} else {
				out.ShroudMemoryHours += 36
			}
		case "first_discovery_science":
			out.FirstDiscoveryScience += iv
		case "shroud_memory":
			out.ShroudMemoryHours += iv
		case "wheat_pasture_bonus":
			out.WheatPastureBonus += iv
		case "farm_silo_pct":
			out.FarmSiloPct += iv
		case "berries_park_bonus":
			out.BerriesFoodBonus += iv
			if sl.RelicKind == "rare_relic" || iv >= 3 {
				out.BerriesParkEraBonus += 5
			} else {
				out.BerriesParkEraBonus += 3
			}
		case "cycling_cap":
			out.CyclingCapBonus += sl.BuffValue
		case "walk_distance_pct":
			out.WalkDistancePct += iv
		case "trail_coins_bonus":
			out.TrailCoinsBonus += iv
		case "civic_study_science":
			out.CivicStudyScienceBonus += iv
		case "expedition_science":
			out.ExpeditionScienceBonus += iv
		case "tech_science_discount_pct":
			out.TechScienceDiscountPct += iv
		case "tech_walk_pct":
			out.TechWalkPct += iv
		case "wandering_bonus_pct":
			out.WanderingBonusPct += iv
		case "backpack_cap_bonus":
			out.BackpackCapBonus += iv
		case "granary_coins_bonus":
			out.GranaryCoinsBonus += iv
		case "passive_collect_pct":
			out.PassiveCollectPct += iv
		case "autopilot_yield_pct":
			out.AutopilotYieldPct += iv
		case "node_cooldown_mins":
			out.NodeCooldownMins += iv
		case "autopilot_era_bonus":
			out.AutopilotEraBonus += iv
		case "courier_fee_pct":
			out.CourierFeePct += iv
		case "cache_bonus_pct":
			out.CacheBonusPct += iv
		case "npc_market_bonus_coins":
			out.NPCSellBonusCoins += iv
			if sl.RelicKind == "rare_relic" || iv >= 4 {
				out.NPCBuyDiscountCoins += 3
			} else {
				out.NPCBuyDiscountCoins += 2
			}
		case "calamity_coins_bonus":
			out.CalamityCoinsBonus += iv
		case "calamity_era_bonus":
			out.CalamityEraBonus += iv
		case "wood_chop_bonus":
			out.WoodChopBonus += iv
		case "stone_mine_bonus":
			out.StoneMineBonus += iv
		case "contract_coins_bonus":
			out.ContractCoinsBonus += iv
		case "build_era_pct":
			out.BuildEraPct += iv
		case "steward_aura_pct":
			out.StewardAuraPct += iv
		case "fishing_bonus":
			out.FishingFoodBonus += iv
			out.FishingLuckyOdds = true
		// Legacy pre-v0.23.0 rows safety mapping:
		case "harvest_bonus":
			out.HarvestBonus += iv
		case "science_bonus":
			out.CivicStudyScienceBonus += iv
			if sl.RelicKind == "rare_relic" || iv >= 2 {
				out.ExpeditionScienceBonus += 8
			} else {
				out.ExpeditionScienceBonus += 5
			}
		}
	}
	if beaconExpiresAt != nil && beaconExpiresAt.After(now) {
		out.BeaconActive = true
	}
	return out
}

// ApplyBeaconEraBonus applies the +10% Wayfarer's Beacon Era Score multiplier (rounded up) when active.
func ApplyBeaconEraBonus(baseEra int, beaconActive bool) int {
	if baseEra <= 0 || !beaconActive {
		return baseEra
	}
	return int(math.Ceil(float64(baseEra) * 1.10))
}

func loadPlayerAvailableRelics(ctx context.Context, q querier, playerID string) ([]domain.RelicItemDTO, error) {
	rows, err := q.Query(ctx, `
		SELECT fc.id::text, f.id::text, f.kind, f.title, f.osm_id, f.sprite_key, fc.claimed_at
		FROM finding_claims fc
		JOIN findings f ON f.id = fc.finding_id
		WHERE fc.player_id = $1
		  AND fc.consumed_for IS NULL
		  AND f.kind IN ('ancient_ruin', 'rare_relic')
		ORDER BY fc.claimed_at ASC, f.id ASC
	`, playerID)
	if err != nil {
		return nil, fmt.Errorf("query available relics: %w", err)
	}
	defer rows.Close()

	items := []domain.RelicItemDTO{}
	for rows.Next() {
		var item domain.RelicItemDTO
		var landmarkName string
		var osmID, storedKey *string
		if err := rows.Scan(&item.ClaimID, &item.FindingID, &item.Kind, &landmarkName, &osmID, &storedKey, &item.ClaimedAt); err != nil {
			return nil, err
		}
		key := ResolveFindingSpriteKey(item.Kind, storedKey, osmID, item.FindingID)
		item.SpriteKey = key
		item.LandmarkName = landmarkName
		item.Title = FormatRelicTitle(key, landmarkName)
		spec := DeriveRelicBuffBySprite(key, item.Kind)
		item.BuffType = spec.Type
		item.BuffName = spec.Name
		item.BuffDescription = spec.Description
		item.BuffValue = spec.Value
		items = append(items, item)
	}
	return items, rows.Err()
}

func loadPlayerSlottedRelics(ctx context.Context, q querier, playerID string) ([]domain.SlottedRelicDTO, error) {
	now := time.Now().UTC()
	rows, err := q.Query(ctx, `
		SELECT s.slot_index, s.finding_claim_id::text, s.relic_kind, f.id::text, f.title, f.osm_id, f.sprite_key,
		       s.slotted_at, s.expires_at
		FROM player_relic_slots s
		JOIN finding_claims fc ON fc.id = s.finding_claim_id
		JOIN findings f ON f.id = fc.finding_id
		WHERE s.player_id = $1
		  AND (s.expires_at IS NULL OR s.expires_at > $2)
		ORDER BY s.slot_index ASC
	`, playerID, now)
	if err != nil {
		return nil, fmt.Errorf("query slotted relics: %w", err)
	}
	defer rows.Close()

	items := []domain.SlottedRelicDTO{}
	for rows.Next() {
		var item domain.SlottedRelicDTO
		var findingID, landmarkName string
		var osmID, storedKey *string
		var expiresAt *time.Time
		if err := rows.Scan(
			&item.SlotIndex, &item.ClaimID, &item.RelicKind, &findingID, &landmarkName, &osmID, &storedKey,
			&item.SlottedAt, &expiresAt,
		); err != nil {
			return nil, err
		}
		key := ResolveFindingSpriteKey(item.RelicKind, storedKey, osmID, findingID)
		spec := DeriveRelicBuffBySprite(key, item.RelicKind)
		item.SpriteKey = key
		item.LandmarkName = landmarkName
		item.RelicTitle = FormatRelicTitle(key, landmarkName)
		item.BuffType = spec.Type
		item.BuffValue = spec.Value
		item.BuffName = spec.Name
		item.BuffDescription = spec.Description
		if expiresAt != nil {
			item.ExpiresAt = expiresAt.UTC()
		} else {
			item.ExpiresAt = NextRelicDailyReset(item.SlottedAt)
		}
		item.CanSwapAt = item.ExpiresAt
		items = append(items, item)
	}
	return items, rows.Err()
}

func loadPlayerCollectedRelics(ctx context.Context, q querier, playerID string) ([]domain.CollectedRelicDTO, error) {
	rows, err := q.Query(ctx, `
		SELECT fc.id::text, f.id::text, f.kind, f.title, f.osm_id, f.sprite_key, fc.claimed_at, fc.consumed_for
		FROM finding_claims fc
		JOIN findings f ON f.id = fc.finding_id
		WHERE fc.player_id = $1
		  AND f.kind IN ('ancient_ruin', 'rare_relic')
		ORDER BY fc.claimed_at DESC, f.id ASC
	`, playerID)
	if err != nil {
		return nil, fmt.Errorf("query collected relics: %w", err)
	}
	defer rows.Close()

	items := []domain.CollectedRelicDTO{}
	for rows.Next() {
		var item domain.CollectedRelicDTO
		var landmarkName string
		var osmID, storedKey *string
		if err := rows.Scan(
			&item.FindingClaimID, &item.FindingID, &item.Kind, &landmarkName, &osmID, &storedKey, &item.ClaimedAt, &item.ConsumedFor,
		); err != nil {
			return nil, err
		}
		key := ResolveFindingSpriteKey(item.Kind, storedKey, osmID, item.FindingID)
		item.SpriteKey = key
		item.LandmarkName = landmarkName
		item.RelicTitle = FormatRelicTitle(key, landmarkName)
		spec := DeriveRelicBuffBySprite(key, item.Kind)
		item.BuffName = spec.Name
		item.BuffDesc = spec.Description
		items = append(items, item)
	}
	return items, rows.Err()
}

func loadPlayerActiveBuffs(ctx context.Context, q querier, playerID string, beaconExpiresAt *time.Time, now time.Time) (PlayerActiveBuffs, []domain.SlottedRelicDTO, error) {
	slots, err := loadPlayerSlottedRelics(ctx, q, playerID)
	if err != nil {
		return PlayerActiveBuffs{}, nil, err
	}
	buffs := ComputeActiveBuffs(slots, beaconExpiresAt, now)
	if boosts, bErr := loadPlayerActiveBoosts(ctx, q, playerID, now); bErr == nil && len(boosts) > 0 {
		applyMarketBoostsToBuffs(&buffs, boosts)
	}
	return buffs, slots, nil
}

func annotateStructuresInHomeRange(playerID string, structures []domain.StructureDTO) {
	var home *domain.StructureDTO
	for i := range structures {
		if structures[i].Kind == "hut" && structures[i].BuilderID == playerID && structures[i].Status == "active" {
			home = &structures[i]
			break
		}
	}
	if home == nil || home.BuildRadius <= 0 {
		return
	}
	for i := range structures {
		if structures[i].ID == home.ID {
			structures[i].InHomeRange = true
			continue
		}
		if dist, err := geo.GridDistance(home.H3Index, structures[i].H3Index); err == nil && dist <= home.BuildRadius {
			structures[i].InHomeRange = true
		}
	}
}

// UpgradeHomeResponse is returned after upgrading the player's Home Hut tier.
type UpgradeHomeResponse struct {
	HomeStructure   domain.StructureDTO    `json:"home_structure"`
	HomeTier        domain.HomeTierInfoDTO `json:"home_tier"`
	EraScoreGained  int                    `json:"era_score_gained"`
	AvailableRelics []domain.RelicItemDTO  `json:"available_relics"`
	Player          domain.PlayerProfile   `json:"player"`
}

// SlotRelicResponse is returned after placing or swapping a Relic into a Home Hut display slot.
type SlotRelicResponse struct {
	SlottedRelics   []domain.SlottedRelicDTO `json:"slotted_relics"`
	AvailableRelics []domain.RelicItemDTO    `json:"available_relics"`
	Player          domain.PlayerProfile     `json:"player"`
}

// UpgradeHome advances the player's personal Home Hut to the next tier (2..4) within k <= 1.
func (s *StructureService) UpgradeHome(ctx context.Context, playerID string) (UpgradeHomeResponse, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return UpgradeHomeResponse{}, fmt.Errorf("begin upgrade home tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Lock order: structures -> players -> finding_claims
	var st domain.StructureDTO
	var costRaw, progressRaw []byte
	var parentH3 string
	err = tx.QueryRow(ctx, `
		SELECT st.id::text, st.h3_index, st.faction_id::text, st.builder_id::text, st.kind, st.status,
		       st.cost, st.progress, st.vision_radius, st.build_radius, st.level,
		       st.stored_food, st.last_produced_at, st.created_at, st.completed_at, h.parent_h3
		FROM structures st
		JOIN hexes h ON h.h3_index = st.h3_index
		WHERE st.builder_id = $1 AND st.kind = 'hut'
		FOR UPDATE OF st
	`, playerID).Scan(
		&st.ID, &st.H3Index, &st.FactionID, &st.BuilderID, &st.Kind, &st.Status,
		&costRaw, &progressRaw, &st.VisionRadius, &st.BuildRadius, &st.Level,
		&st.StoredFood, &st.LastProducedAt, &st.CreatedAt, &st.CompletedAt, &parentH3,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return UpgradeHomeResponse{}, newAppError(http.StatusForbidden, "home_required", "build your Home Hut first before upgrading")
		}
		return UpgradeHomeResponse{}, fmt.Errorf("lock home hut: %w", err)
	}
	if err := json.Unmarshal(costRaw, &st.Cost); err != nil {
		return UpgradeHomeResponse{}, err
	}
	if err := json.Unmarshal(progressRaw, &st.Progress); err != nil {
		return UpgradeHomeResponse{}, err
	}
	if st.Status != "active" {
		return UpgradeHomeResponse{}, newAppError(http.StatusConflict, "structure_not_active", "Home Hut must be active to upgrade")
	}

	var username string
	var playerResRaw []byte
	var lastH3 *string
	var beaconExpiresAt *time.Time
	var eraScore, coins int
	err = tx.QueryRow(ctx, `
		SELECT username, resources, CASE WHEN `+freshVerifiedLocationSQL+` THEN last_h3 ELSE NULL END, beacon_buff_expires_at,
		       era_score, COALESCE(coins, 0)
		FROM players
		WHERE id = $1
		FOR UPDATE
	`, playerID).Scan(&username, &playerResRaw, &lastH3, &beaconExpiresAt, &eraScore, &coins)
	if err != nil {
		return UpgradeHomeResponse{}, fmt.Errorf("lock player for home upgrade: %w", err)
	}
	if lastH3 == nil || *lastH3 == "" {
		return UpgradeHomeResponse{}, newAppError(http.StatusBadRequest, "location_required", "report your location before upgrading your Home Hut")
	}
	dist, err := geo.GridDistance(*lastH3, st.H3Index)
	if err != nil || dist > s.cfg.InteractionRadius {
		return UpgradeHomeResponse{}, newAppError(http.StatusForbidden, "too_far", "walk closer (k <= 1) to your Home Hut to upgrade it")
	}
	if err := authorizeVisibleStructureAction(ctx, tx, playerID, st); err != nil {
		return UpgradeHomeResponse{}, err
	}

	if st.Level >= MaxHomeLevel {
		return UpgradeHomeResponse{}, newAppError(http.StatusConflict, "max_home_level", "Home Hut is already at max Level 6 (Starlight Sanctuary)")
	}
	nextTier := HomeTierSpecFor(st.Level + 1)

	if nextTier.RequiredEra > 0 {
		curEra := BuildEraProgress(eraScore).Era
		if curEra < nextTier.RequiredEra {
			return UpgradeHomeResponse{}, newAppError(
				http.StatusForbidden,
				"era_required",
				fmt.Sprintf("reach Era %d to upgrade to %s", nextTier.RequiredEra, nextTier.Title),
			)
		}
	}
	if nextTier.RequiredTech != "" {
		var hasTech bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM player_techs WHERE player_id = $1 AND tech_id = $2)
		`, playerID, nextTier.RequiredTech).Scan(&hasTech); err != nil {
			return UpgradeHomeResponse{}, fmt.Errorf("check tech gate for home upgrade: %w", err)
		}
		if !hasTech {
			return UpgradeHomeResponse{}, newAppError(
				http.StatusForbidden,
				"tech_required",
				fmt.Sprintf("unlock %s to upgrade to %s", nextTier.RequiredTech, nextTier.Title),
			)
		}
	}

	var playerRes domain.Resources
	if err := json.Unmarshal(playerResRaw, &playerRes); err != nil {
		return UpgradeHomeResponse{}, err
	}
	if playerRes.Science < nextTier.ScienceCost ||
		playerRes.Wood < nextTier.WoodCost ||
		playerRes.Stone < nextTier.StoneCost ||
		playerRes.Coal < nextTier.CoalCost {
		return UpgradeHomeResponse{}, newAppError(
			http.StatusBadRequest,
			"insufficient_resources",
			fmt.Sprintf("insufficient resources to upgrade to %s", nextTier.Title),
		)
	}
	if coins < nextTier.CoinsCost {
		return UpgradeHomeResponse{}, newAppError(
			http.StatusBadRequest,
			"insufficient_coins",
			fmt.Sprintf("need %d Coins to upgrade to %s", nextTier.CoinsCost, nextTier.Title),
		)
	}

	// Release any relics whose daily 06:00 CET window has expired so they count as available.
	if _, err := ExpireStaleRelicSlots(ctx, tx, playerID, time.Now().UTC()); err != nil {
		return UpgradeHomeResponse{}, err
	}

	// Lock unconsumed relics owned by player.
	relicRows, err := tx.Query(ctx, `
		SELECT fc.id::text, f.kind
		FROM finding_claims fc
		JOIN findings f ON f.id = fc.finding_id
		WHERE fc.player_id = $1
		  AND fc.consumed_for IS NULL
		  AND f.kind IN ('ancient_ruin', 'rare_relic')
		ORDER BY fc.claimed_at ASC, f.id ASC
		FOR UPDATE OF fc
	`, playerID)
	if err != nil {
		return UpgradeHomeResponse{}, fmt.Errorf("lock available relics: %w", err)
	}
	var ancients, rares []string
	for relicRows.Next() {
		var cid, kind string
		if err := relicRows.Scan(&cid, &kind); err != nil {
			relicRows.Close()
			return UpgradeHomeResponse{}, err
		}
		if kind == "rare_relic" {
			rares = append(rares, cid)
		} else {
			ancients = append(ancients, cid)
		}
	}
	relicRows.Close()
	if err := relicRows.Err(); err != nil {
		return UpgradeHomeResponse{}, err
	}

	if len(rares) < nextTier.MinRareRelics || len(ancients)+len(rares) < nextTier.RelicCount {
		return UpgradeHomeResponse{}, newAppError(
			http.StatusBadRequest,
			"insufficient_relics",
			fmt.Sprintf("need %d relic(s) (at least %d rare relic) to upgrade to %s", nextTier.RelicCount, nextTier.MinRareRelics, nextTier.Title),
		)
	}

	// Consume required rare relics first, then ancient_ruin, then overflow rare_relic if needed.
	chosen := make([]string, 0, nextTier.RelicCount)
	for i := 0; i < nextTier.MinRareRelics; i++ {
		chosen = append(chosen, rares[i])
	}
	remRare := rares[nextTier.MinRareRelics:]
	needed := nextTier.RelicCount - len(chosen)
	for i := 0; i < len(ancients) && needed > 0; i++ {
		chosen = append(chosen, ancients[i])
		needed--
	}
	for i := 0; i < len(remRare) && needed > 0; i++ {
		chosen = append(chosen, remRare[i])
		needed--
	}

	if _, err := tx.Exec(ctx, `
		UPDATE finding_claims
		SET consumed_for = 'home_upgrade', consumed_at = now()
		WHERE id = ANY($1)
	`, chosen); err != nil {
		return UpgradeHomeResponse{}, fmt.Errorf("consume relics for home upgrade: %w", err)
	}

	newRes := playerRes.Sub(domain.Resources{
		Wood:    nextTier.WoodCost,
		Stone:   nextTier.StoneCost,
		Coal:    nextTier.CoalCost,
		Science: nextTier.ScienceCost,
	})
	newResRaw, err := json.Marshal(newRes)
	if err != nil {
		return UpgradeHomeResponse{}, err
	}
	beaconActive := beaconExpiresAt != nil && beaconExpiresAt.After(time.Now().UTC())
	eraGain := ApplyBeaconEraBonus(HomeUpgradeEraBonus, beaconActive)

	if _, err := tx.Exec(ctx, `
		UPDATE players
		SET resources = $1,
		    coins = GREATEST(0, COALESCE(coins, 0) - $4),
		    era_score = era_score + $2
		WHERE id = $3
	`, newResRaw, eraGain, playerID, nextTier.CoinsCost); err != nil {
		return UpgradeHomeResponse{}, fmt.Errorf("deduct resources for home upgrade: %w", err)
	}
	if nextTier.CoinsCost > 0 {
		if err := recordCoinLedger(ctx, tx, playerID, -nextTier.CoinsCost, "home_upgrade", &st.ID); err != nil {
			return UpgradeHomeResponse{}, fmt.Errorf("record home upgrade coins: %w", err)
		}
	}
	if _, err := grantEraRewards(ctx, tx, playerID); err != nil {
		return UpgradeHomeResponse{}, err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE structures
		SET level = $1, build_radius = $2
		WHERE id = $3
	`, nextTier.Level, nextTier.BuildRadius, st.ID); err != nil {
		return UpgradeHomeResponse{}, fmt.Errorf("update home hut level: %w", err)
	}
	st.Level = nextTier.Level
	st.BuildRadius = nextTier.BuildRadius
	st.Connected = true
	st.InTerritory = true
	st.InHomeRange = true

	ev, err := insertRegionEvent(ctx, tx, parentH3, "HomeUpgraded", map[string]any{
		"structure_id": st.ID,
		"h3_index":     st.H3Index,
		"new_level":    nextTier.Level,
		"title":        nextTier.Title,
		"player_id":    playerID,
		"username":     username,
	})
	if err != nil {
		return UpgradeHomeResponse{}, err
	}

	st.Connected = true
	st.InTerritory = true
	single := []domain.StructureDTO{st}
	if err := attachStructureShares(ctx, tx, playerID, single); err != nil {
		return UpgradeHomeResponse{}, err
	}
	st = single[0]

	availRelics, err := loadPlayerAvailableRelics(ctx, tx, playerID)
	if err != nil {
		return UpgradeHomeResponse{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return UpgradeHomeResponse{}, fmt.Errorf("commit upgrade home tx: %w", err)
	}

	s.bus.Publish(ctx, ev)

	profile, err := loadPlayerProfile(ctx, s.pool, playerID)
	if err != nil {
		return UpgradeHomeResponse{}, err
	}

	return UpgradeHomeResponse{
		HomeStructure:   st,
		HomeTier:        *BuildHomeTierInfo(st.Level),
		EraScoreGained:  eraGain,
		AvailableRelics: availRelics,
		Player:          profile,
	}, nil
}

// SlotRelic mounts an unconsumed Relic into Home Hut Display Slot 1 (Lv.3+), 2 (Lv.4+), 3 (Lv.5+), or 4 (Lv.6).
func (s *StructureService) SlotRelic(ctx context.Context, playerID string, slotIndex int, findingClaimID string) (SlotRelicResponse, error) {
	if slotIndex < 1 || slotIndex > 4 {
		return SlotRelicResponse{}, newAppError(http.StatusBadRequest, "invalid_slot_index", "slot_index must be between 1 and 4")
	}
	if _, err := uuid.Parse(findingClaimID); err != nil {
		return SlotRelicResponse{}, newAppError(http.StatusBadRequest, "invalid_claim_id", "finding_claim_id must be a UUID")
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return SlotRelicResponse{}, fmt.Errorf("begin slot relic tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Lock order: structures -> players -> player_relic_slots -> finding_claims
	var hutID, hutH3, hutStatus, parentH3 string
	var hutLevel int
	err = tx.QueryRow(ctx, `
		SELECT st.id::text, st.h3_index, st.status, st.level, h.parent_h3
		FROM structures st
		JOIN hexes h ON h.h3_index = st.h3_index
		WHERE st.builder_id = $1 AND st.kind = 'hut'
		FOR UPDATE OF st
	`, playerID).Scan(&hutID, &hutH3, &hutStatus, &hutLevel, &parentH3)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return SlotRelicResponse{}, newAppError(http.StatusForbidden, "home_required", "build your Home Hut first before slotting relics")
		}
		return SlotRelicResponse{}, fmt.Errorf("lock home hut for slotting: %w", err)
	}
	if hutStatus != "active" {
		return SlotRelicResponse{}, newAppError(http.StatusConflict, "structure_not_active", "Home Hut must be active to slot relics")
	}

	requiredLevel := slotIndex + 2
	if hutLevel < requiredLevel {
		return SlotRelicResponse{}, newAppError(
			http.StatusForbidden,
			"slot_locked",
			fmt.Sprintf("upgrade your Home Hut to Level %d to unlock Relic Display Slot #%d", requiredLevel, slotIndex),
		)
	}

	var username string
	var lastH3 *string
	err = tx.QueryRow(ctx, `
		SELECT username, CASE WHEN `+freshVerifiedLocationSQL+` THEN last_h3 ELSE NULL END
		FROM players
		WHERE id = $1
		FOR UPDATE
	`, playerID).Scan(&username, &lastH3)
	if err != nil {
		return SlotRelicResponse{}, fmt.Errorf("lock player for slotting: %w", err)
	}
	if lastH3 == nil || *lastH3 == "" {
		return SlotRelicResponse{}, newAppError(http.StatusBadRequest, "location_required", "report your location before slotting relics")
	}
	dist, err := geo.GridDistance(*lastH3, hutH3)
	if err != nil || dist > s.cfg.InteractionRadius {
		return SlotRelicResponse{}, newAppError(http.StatusForbidden, "too_far", "walk closer (k <= 1) to your Home Hut to change Relic Display slots")
	}

	now := time.Now().UTC()
	// Release any expired daily relic slots (past 06:00 CET) before checking occupancy.
	if _, err := ExpireStaleRelicSlots(ctx, tx, playerID, now); err != nil {
		return SlotRelicResponse{}, err
	}

	// Check existing slot occupancy & daily 06:00 CET lock.
	var prevClaimID string
	var prevSlottedAt time.Time
	var prevExpiresAt *time.Time
	err = tx.QueryRow(ctx, `
		SELECT finding_claim_id::text, slotted_at, expires_at
		FROM player_relic_slots
		WHERE player_id = $1 AND slot_index = $2
		FOR UPDATE
	`, playerID, slotIndex).Scan(&prevClaimID, &prevSlottedAt, &prevExpiresAt)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return SlotRelicResponse{}, fmt.Errorf("check existing relic slot: %w", err)
	}
	if err == nil {
		if prevClaimID == findingClaimID {
			return SlotRelicResponse{}, newAppError(http.StatusConflict, "relic_already_slotted", "this Relic is already mounted in that slot")
		}
		lockUntil := NextRelicDailyReset(prevSlottedAt)
		if prevExpiresAt != nil {
			lockUntil = prevExpiresAt.UTC()
		}
		if now.Before(lockUntil) {
			minsLeft := int(math.Ceil(lockUntil.Sub(now).Minutes()))
			hLeft := minsLeft / 60
			mLeft := minsLeft % 60
			return SlotRelicResponse{}, newAppError(
				http.StatusTooManyRequests,
				"slot_swap_cooldown",
				fmt.Sprintf("Relic Display Slot #%d is locked until 06:00 CET (%dh %dm)", slotIndex, hLeft, mLeft),
			)
		}
	}

	// Lock and validate target finding_claim.
	var claimPlayerID, findingID, relicKind, relicTitle string
	var consumedFor, osmID, storedKey *string
	err = tx.QueryRow(ctx, `
		SELECT fc.player_id::text, fc.consumed_for, f.id::text, f.kind, f.title, f.osm_id, f.sprite_key
		FROM finding_claims fc
		JOIN findings f ON f.id = fc.finding_id
		WHERE fc.id = $1
		FOR UPDATE OF fc
	`, findingClaimID).Scan(&claimPlayerID, &consumedFor, &findingID, &relicKind, &relicTitle, &osmID, &storedKey)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return SlotRelicResponse{}, newAppError(http.StatusNotFound, "relic_not_found", "claimed relic does not exist")
		}
		return SlotRelicResponse{}, fmt.Errorf("lock finding claim for slotting: %w", err)
	}
	if claimPlayerID != playerID {
		return SlotRelicResponse{}, newAppError(http.StatusNotFound, "relic_not_found", "claimed relic does not belong to you")
	}
	if relicKind != "ancient_ruin" && relicKind != "rare_relic" {
		return SlotRelicResponse{}, newAppError(http.StatusBadRequest, "not_a_relic", "only ancient ruins and rare relics can be slotted")
	}
	if consumedFor != nil {
		return SlotRelicResponse{}, newAppError(http.StatusConflict, "relic_unavailable", "this relic has already been consumed or slotted")
	}

	if prevClaimID != "" {
		if _, err := tx.Exec(ctx, `
			UPDATE finding_claims
			SET consumed_for = NULL, consumed_at = NULL
			WHERE id = $1
		`, prevClaimID); err != nil {
			return SlotRelicResponse{}, fmt.Errorf("release previous slotted relic: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			DELETE FROM player_relic_slots
			WHERE player_id = $1 AND slot_index = $2
		`, playerID, slotIndex); err != nil {
			return SlotRelicResponse{}, fmt.Errorf("clear previous relic slot: %w", err)
		}
	}

	spriteKey := ResolveFindingSpriteKey(relicKind, storedKey, osmID, findingID)
	spec := DeriveRelicBuffBySprite(spriteKey, relicKind)
	expiresAt := NextRelicDailyReset(now)
	if _, err := tx.Exec(ctx, `
		UPDATE finding_claims
		SET consumed_for = 'relic_slot', consumed_at = $2
		WHERE id = $1
	`, findingClaimID, now); err != nil {
		return SlotRelicResponse{}, fmt.Errorf("mark relic slotted: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO player_relic_slots (player_id, slot_index, finding_claim_id, relic_kind, relic_title, buff_type, buff_value, slotted_at, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`, playerID, slotIndex, findingClaimID, relicKind, relicTitle, spec.Type, spec.Value, now, expiresAt); err != nil {
		return SlotRelicResponse{}, fmt.Errorf("insert relic slot: %w", err)
	}

	ev, err := insertRegionEvent(ctx, tx, parentH3, "RelicSlotted", map[string]any{
		"structure_id": hutID,
		"h3_index":     hutH3,
		"slot_index":   slotIndex,
		"relic_title":  relicTitle,
		"buff_name":    spec.Name,
		"player_id":    playerID,
		"username":     username,
	})
	if err != nil {
		return SlotRelicResponse{}, err
	}

	slots, err := loadPlayerSlottedRelics(ctx, tx, playerID)
	if err != nil {
		return SlotRelicResponse{}, err
	}
	availRelics, err := loadPlayerAvailableRelics(ctx, tx, playerID)
	if err != nil {
		return SlotRelicResponse{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return SlotRelicResponse{}, fmt.Errorf("commit slot relic tx: %w", err)
	}

	s.bus.Publish(ctx, ev)

	profile, err := loadPlayerProfile(ctx, s.pool, playerID)
	if err != nil {
		return SlotRelicResponse{}, err
	}

	return SlotRelicResponse{
		SlottedRelics:   slots,
		AvailableRelics: availRelics,
		Player:          profile,
	}, nil
}
