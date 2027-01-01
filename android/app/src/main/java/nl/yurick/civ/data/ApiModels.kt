package nl.yurick.civ.data

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import nl.yurick.civ.BuildConfig

@Serializable
data class Resources(
    val food: Int = 0,
    val wood: Int = 0,
    val stone: Int = 0,
    val coal: Int = 0,
    val science: Int = 0,
) {
    fun clampToRemaining(cost: Resources, progress: Resources): Resources = Resources(
        food = minOf(food, (cost.food - progress.food).coerceAtLeast(0)),
        wood = minOf(wood, (cost.wood - progress.wood).coerceAtLeast(0)),
        stone = minOf(stone, (cost.stone - progress.stone).coerceAtLeast(0)),
        coal = minOf(coal, (cost.coal - progress.coal).coerceAtLeast(0)),
        science = minOf(science, (cost.science - progress.science).coerceAtLeast(0)),
    )

    fun hasPositive(): Boolean = food > 0 || wood > 0 || stone > 0 || coal > 0 || science > 0

    fun canAfford(cost: Resources): Boolean =
        food >= cost.food && wood >= cost.wood && stone >= cost.stone && coal >= cost.coal && science >= cost.science
}

@Serializable
data class LatLngDto(
    val lat: Double,
    val lon: Double,
)

@Serializable
data class EraProgressDto(
    val era: Int = 1,
    val name: String = "Settler",
    @SerialName("era_score") val eraScore: Int = 0,
    @SerialName("next_era") val nextEra: Int = 0,
    @SerialName("next_era_name") val nextEraName: String = "",
    @SerialName("next_threshold") val nextThreshold: Int = 0,
    @SerialName("score_to_next") val scoreToNext: Int = 0,
    @SerialName("era_start_score") val eraStartScore: Int = 0,
    @SerialName("era_end_score") val eraEndScore: Int = 0,
    @SerialName("progress_percent") val progressPercent: Double = 0.0,
    @SerialName("claimed_reward_eras") val claimedRewardEras: List<Int> = emptyList(),
) {
    fun hasClaimedReward(era: Int): Boolean = era in claimedRewardEras

    fun nextEraRewardText(): String? {
        val reward = when (nextEra) {
            2 -> "+10 Science, +10 Wood, +10 Stone"
            3 -> "+25 Science, +20 Food, +20 Wood, +20 Stone"
            4 -> "+50 Science, +30 Coins"
            5 -> "+100 Science, +50 Coins"
            6 -> "+150 Science, +80 Coins"
            7 -> "+250 Science, +120 Coins"
            8 -> "+350 Science, +180 Coins"
            9 -> "+500 Science, +250 Coins"
            10 -> "+750 Science, +400 Coins"
            in 11..100 -> "+250 Science, +150 Coins"
            else -> return null
        }
        return if (hasClaimedReward(nextEra)) {
            "$nextEraName reward already claimed — permanent one-time reward"
        } else {
            "$nextEraName reward: $reward (one time)"
        }
    }

    companion object {
        private fun romanNumeral(n: Int): String {
            val vals = listOf(10, 9, 5, 4, 1)
            val syms = listOf("X", "IX", "V", "IV", "I")
            if (n <= 0) return "I"
            if (n > 39) return n.toString()
            var rem = n
            val sb = StringBuilder()
            for (i in vals.indices) {
                while (rem >= vals[i]) {
                    sb.append(syms[i])
                    rem -= vals[i]
                }
            }
            return sb.toString()
        }

        fun fromScore(score: Int): EraProgressDto {
            val safeScore = score.coerceAtLeast(0)
            if (safeScore >= 100_000) {
                val ascIdx = (safeScore - 100_000) / 25_000
                val era = 11 + ascIdx
                val start = 100_000 + ascIdx * 25_000
                val end = start + 25_000
                return EraProgressDto(
                    era = era,
                    name = "Celestial ${romanNumeral(ascIdx + 2)}",
                    eraScore = safeScore,
                    nextEra = era + 1,
                    nextEraName = "Celestial ${romanNumeral(ascIdx + 3)}",
                    nextThreshold = end,
                    scoreToNext = end - safeScore,
                    eraStartScore = start,
                    eraEndScore = end,
                    progressPercent = (safeScore - start) * 100.0 / 25_000.0,
                )
            }
            data class Band(val era: Int, val name: String, val threshold: Int)
            val bands = listOf(
                Band(1, "Settler", 0),
                Band(2, "Pioneer", 100),
                Band(3, "Founder", 300),
                Band(4, "Governor", 1000),
                Band(5, "Sovereign", 2500),
                Band(6, "Luminary", 5000),
                Band(7, "Eternal", 10000),
                Band(8, "Starlight", 20000),
                Band(9, "Mythic", 40000),
                Band(10, "Celestial", 75000),
            )
            val idx = bands.indexOfLast { safeScore >= it.threshold }.coerceAtLeast(0)
            val cur = bands[idx]
            val nextEra = if (idx < bands.lastIndex) bands[idx + 1].era else 11
            val nextName = if (idx < bands.lastIndex) bands[idx + 1].name else "Celestial II"
            val nextThreshold = if (idx < bands.lastIndex) bands[idx + 1].threshold else 100_000
            val span = nextThreshold - cur.threshold
            return EraProgressDto(
                era = cur.era,
                name = cur.name,
                eraScore = safeScore,
                nextEra = nextEra,
                nextEraName = nextName,
                nextThreshold = nextThreshold,
                scoreToNext = nextThreshold - safeScore,
                eraStartScore = cur.threshold,
                eraEndScore = nextThreshold,
                progressPercent = if (span > 0) (safeScore - cur.threshold) * 100.0 / span else 0.0,
            )
        }
    }
}

@Serializable
data class PlayerProfile(
    val id: String,
    val username: String,
    @SerialName("faction_id") val factionId: String,
    @SerialName("faction_name") val factionName: String,
    val resources: Resources,
    val coins: Int = 0,
    @SerialName("era_score") val eraScore: Int,
    @SerialName("era_progress") val eraProgress: EraProgressDto? = null,
    val kin: String? = null,
    @SerialName("kin_name") val kinName: String? = null,
    @SerialName("kin_perk_summary") val kinPerkSummary: String? = null,
    @SerialName("avatar_tier") val avatarTier: Int = 1,
    @SerialName("avatar_sprite_key") val avatarSpriteKey: String? = null,
    @SerialName("walked_meters") val walkedMeters: Double = 0.0,
    @SerialName("streak_days") val streakDays: Int = 0,
    @SerialName("streak_bonus_pct") val streakBonusPct: Int = 0,
    @SerialName("home_structure_id") val homeStructureId: String? = null,
    @SerialName("home_level") val homeLevel: Int = 0,
    @SerialName("autopilot_enabled") val autopilotEnabled: Boolean = false,
    @SerialName("can_submit_feedback") val canSubmitFeedback: Boolean = false,
    @SerialName("backpack_used") val backpackUsed: Int = 0,
    @SerialName("backpack_cap") val backpackCap: Int = 250,
    @SerialName("beacon_buff_expires_at") val beaconBuffExpiresAt: String? = null,
    @SerialName("unlocked_techs") val unlockedTechs: List<String> = emptyList(),
    @SerialName("active_research") val activeResearch: ActiveTechResearchDto? = null,
    @SerialName("active_boosts") val activeBoosts: List<PlayerMarketBoostDto> = emptyList(),
    @SerialName("power_grid") val powerGrid: PlayerPowerGridDto? = null,
    @SerialName("golden_age_expires_at") val goldenAgeExpiresAt: String? = null,
    @SerialName("future_tech_rank") val futureTechRank: Int = 0,
    @SerialName("last_h3") val lastH3: String? = null,
    @SerialName("last_lat") val lastLat: Double? = null,
    @SerialName("last_lon") val lastLon: Double? = null,
) {
    fun eraProgressOrDerived(): EraProgressDto = eraProgress ?: EraProgressDto.fromScore(eraScore)

    fun isCoalUnlocked(): Boolean =
        eraProgressOrDerived().era >= 5 || "steam_workshops" in unlockedTechs || resources.coal > 0

    fun remainingBeaconMinutes(nowEpochMs: Long = System.currentTimeMillis()): Long {
        val raw = beaconBuffExpiresAt ?: return 0L
        val targetMs = runCatching { java.time.Instant.parse(raw).toEpochMilli() }.getOrNull() ?: return 0L
        val diffMs = targetMs - nowEpochMs
        if (diffMs <= 0L) return 0L
        return (diffMs + 59_999L) / 60_000L
    }
}

@Serializable
data class HexDto(
    @SerialName("h3_index") val h3Index: String,
    @SerialName("terrain_type") val terrainType: String = "",
    @SerialName("terrain_color") val terrainColor: String? = null,
    @SerialName("base_yields") val baseYields: Resources? = null,
    @SerialName("resource_node") val resourceNode: String? = null,
    @SerialName("owner_faction_id") val ownerFactionId: String? = null,
    @SerialName("first_discovered_by") val firstDiscoveredBy: String? = null,
    val visibility: String = "shrouded",
    @SerialName("in_territory") val inTerritory: Boolean = false,
    @SerialName("is_frontier") val isFrontier: Boolean = false,
    @SerialName("is_commercial") val isCommercial: Boolean = false,
    @SerialName("market_commercial_ok") val marketCommercialOk: Boolean = false,
    @SerialName("market_spacing_blocked") val marketSpacingBlocked: Boolean = false,
    @SerialName("harbor_water_ok") val harborWaterOk: Boolean = false,
    @SerialName("next_harvest_at") val nextHarvestAt: String? = null,
    val center: LatLngDto? = null,
    val boundary: List<LatLngDto> = emptyList(),
) {
    val isActive: Boolean get() = visibility == "active"

    fun remainingCooldownMinutes(nowEpochMs: Long = System.currentTimeMillis()): Long {
        if (!isActive) return 0L
        val raw = nextHarvestAt ?: return 0L
        val targetMs = runCatching { java.time.Instant.parse(raw).toEpochMilli() }.getOrNull() ?: return 0L
        val diffMs = targetMs - nowEpochMs
        if (diffMs <= 0L) return 0L
        return (diffMs + 59_999L) / 60_000L
    }

    fun isHarvestOnCooldown(nowEpochMs: Long = System.currentTimeMillis()): Boolean =
        remainingCooldownMinutes(nowEpochMs) > 0L

    val isHarvestable: Boolean get() = isActive && !resourceNode.isNullOrBlank()
}

@Serializable
data class FindingDto(
    val id: String,
    @SerialName("h3_index") val h3Index: String,
    val kind: String,
    @SerialName("claim_mode") val claimMode: String,
    val title: String,
    @SerialName("sprite_key") val spriteKey: String? = null,
    val reward: Resources,
    val lat: Double,
    val lon: Double,
)

@Serializable
data class StructureShareDto(
    @SerialName("player_id") val playerId: String,
    val username: String,
    val wood: Int = 0,
    val stone: Int = 0,
    val food: Int = 0,
    @SerialName("granary_food_fed") val granaryFoodFed: Int = 0,
    @SerialName("maintenance_score") val maintenanceScore: Double = 0.0,
    @SerialName("share_percent") val sharePercent: Double = 0.0,
)

@Serializable
data class RelicItemDto(
    @SerialName("claim_id") val claimId: String,
    @SerialName("finding_id") val findingId: String,
    val kind: String,
    val title: String,
    @SerialName("sprite_key") val spriteKey: String? = null,
    @SerialName("landmark_name") val landmarkName: String = "",
    @SerialName("buff_type") val buffType: String,
    @SerialName("buff_name") val buffName: String,
    @SerialName("buff_description") val buffDescription: String,
    @SerialName("buff_value") val buffValue: Double,
    @SerialName("claimed_at") val claimedAt: String,
)

@Serializable
data class SlottedRelicDto(
    @SerialName("slot_index") val slotIndex: Int,
    @SerialName("claim_id") val claimId: String,
    @SerialName("relic_kind") val relicKind: String,
    @SerialName("relic_title") val relicTitle: String,
    @SerialName("sprite_key") val spriteKey: String? = null,
    @SerialName("landmark_name") val landmarkName: String = "",
    @SerialName("buff_type") val buffType: String,
    @SerialName("buff_name") val buffName: String,
    @SerialName("buff_description") val buffDescription: String,
    @SerialName("buff_value") val buffValue: Double,
    @SerialName("slotted_at") val slottedAt: String,
    @SerialName("expires_at") val expiresAt: String = "",
    @SerialName("can_swap_at") val canSwapAt: String,
) {
    fun remainingExpiryMinutes(nowEpochMs: Long = System.currentTimeMillis()): Long {
        val raw = expiresAt.ifBlank { canSwapAt }
        val targetMs = runCatching { java.time.Instant.parse(raw).toEpochMilli() }.getOrNull() ?: return 0L
        val diffMs = targetMs - nowEpochMs
        if (diffMs <= 0L) return 0L
        return (diffMs + 59_999L) / 60_000L
    }

    fun remainingSwapCooldownMinutes(nowEpochMs: Long = System.currentTimeMillis()): Long =
        remainingExpiryMinutes(nowEpochMs)
}

@Serializable
data class CollectedRelicDto(
    @SerialName("finding_claim_id") val findingClaimId: String,
    @SerialName("finding_id") val findingId: String = "",
    @SerialName("sprite_key") val spriteKey: String,
    @SerialName("relic_title") val relicTitle: String,
    @SerialName("landmark_name") val landmarkName: String,
    val kind: String,
    @SerialName("claimed_at") val claimedAt: String,
    @SerialName("consumed_for") val consumedFor: String? = null,
    @SerialName("buff_name") val buffName: String = "",
    @SerialName("buff_description") val buffDescription: String = "",
)

@Serializable
data class ClaimedRareRelicDto(
    val id: String,
    @SerialName("h3_index") val h3Index: String,
    @SerialName("sprite_key") val spriteKey: String = "",
    @SerialName("relic_title") val relicTitle: String = "",
    @SerialName("landmark_name") val landmarkName: String = "",
    @SerialName("claimed_by_username") val claimedByUsername: String,
    @SerialName("claimed_at") val claimedAt: String = "",
    val lat: Double,
    val lon: Double,
)

@Serializable
data class HomeTierInfoDto(
    val level: Int,
    val title: String,
    @SerialName("build_radius") val buildRadius: Int,
    @SerialName("relic_slots") val relicSlots: Int,
    @SerialName("next_level") val nextLevel: Int? = null,
    @SerialName("next_title") val nextTitle: String? = null,
    @SerialName("next_science_cost") val nextScienceCost: Int = 0,
    @SerialName("next_wood_cost") val nextWoodCost: Int = 0,
    @SerialName("next_stone_cost") val nextStoneCost: Int = 0,
    @SerialName("next_coal_cost") val nextCoalCost: Int = 0,
    @SerialName("next_coins_cost") val nextCoinsCost: Int = 0,
    @SerialName("next_relic_count") val nextRelicCount: Int = 0,
    @SerialName("next_min_rare_relics") val nextMinRareRelics: Int = 0,
    @SerialName("next_required_era") val nextRequiredEra: Int = 0,
    @SerialName("next_required_tech") val nextRequiredTech: String? = null,
)

@Serializable
data class StructureDto(
    val id: String,
    @SerialName("h3_index") val h3Index: String,
    @SerialName("faction_id") val factionId: String,
    @SerialName("builder_id") val builderId: String,
    val kind: String,
    val status: String,
    val cost: Resources,
    val progress: Resources,
    @SerialName("vision_radius") val visionRadius: Int,
    @SerialName("build_radius") val buildRadius: Int = 0,
    val level: Int = 1,
    val connected: Boolean = false,
    @SerialName("in_territory") val inTerritory: Boolean = false,
    @SerialName("in_home_range") val inHomeRange: Boolean = false,
    @SerialName("stored_food") val storedFood: Double = 0.0,
    @SerialName("food_cap") val foodCap: Int = 0,
    @SerialName("food_per_hour") val foodPerHour: Double = 0.0,
    @SerialName("warehouse_cap") val warehouseCap: Int = 0,
    @SerialName("my_stored_resources") val myStoredResources: Resources? = null,
    @SerialName("my_stored_total") val myStoredTotal: Int = 0,
    @SerialName("has_stored_items") val hasStoredItems: Boolean = false,
    @SerialName("upgrade_target_level") val upgradeTargetLevel: Int? = null,
    @SerialName("upgrade_cost") val upgradeCost: Resources? = null,
    @SerialName("upgrade_progress") val upgradeProgress: Resources? = null,
    @SerialName("upgrade_coin_cost") val upgradeCoinCost: Int = 0,
    @SerialName("upgrade_coin_progress") val upgradeCoinProgress: Int = 0,
    @SerialName("active_calamity_id") val activeCalamityId: String? = null,
    @SerialName("active_calamity_kind") val activeCalamityKind: String? = null,
    @SerialName("active_calamity_title") val activeCalamityTitle: String? = null,
    @SerialName("power_demand") val powerDemand: Double = 0.0,
    @SerialName("power_output") val powerOutput: Double = 0.0,
    @SerialName("is_powered") val isPowered: Boolean? = null,
    @SerialName("fuel_wood") val fuelWood: Double = 0.0,
    @SerialName("fuel_coal") val fuelCoal: Double = 0.0,
    @SerialName("last_produced_at") val lastProducedAt: String? = null,
    @SerialName("tax_coins_pending") val taxCoinsPending: Int = 0,
    @SerialName("is_for_sale") val isForSale: Boolean = false,
    @SerialName("sale_price_coins") val salePriceCoins: Int? = null,
    @SerialName("sale_resources") val saleResources: Resources? = null,
    @SerialName("sole_funded") val soleFunded: Boolean = false,
    @SerialName("steward_id") val stewardId: String? = null,
    @SerialName("steward_username") val stewardUsername: String? = null,
    @SerialName("steward_score") val stewardScore: Double = 0.0,
    @SerialName("my_share_score") val myShareScore: Double = 0.0,
    @SerialName("my_share_percent") val mySharePercent: Double = 0.0,
    val contributors: List<StructureShareDto> = emptyList(),
    @SerialName("created_at") val createdAt: String,
    @SerialName("completed_at") val completedAt: String? = null,
)

@Serializable
data class FactionEconomyDto(
    @SerialName("faction_id") val factionId: String,
    @SerialName("faction_name") val factionName: String,
    val population: Int,
    @SerialName("housing_population") val housingPopulation: Int = 0,
    @SerialName("territory_population") val territoryPopulation: Int = 0,
    @SerialName("unique_vision_hexes") val uniqueVisionHexes: Int,
    @SerialName("granary_food") val granaryFood: Double,
    @SerialName("granary_cap") val granaryCap: Int,
    @SerialName("upkeep_per_hour") val upkeepPerHour: Double,
    @SerialName("science_per_hour") val sciencePerHour: Double,
    @SerialName("era_per_hour") val eraPerHour: Double,
    @SerialName("active_players_72h") val activePlayers72h: Int = 0,
    @SerialName("hours_until_empty") val hoursUntilEmpty: Double? = null,
    @SerialName("in_famine") val inFamine: Boolean = false,
    @SerialName("famine_started_at") val famineStartedAt: String? = null,
    @SerialName("famine_grace_ends_at") val famineGraceEndsAt: String? = null,
    @SerialName("next_decay_at") val nextDecayAt: String? = null,
) {
    val isOverCap: Boolean
        get() = granaryCap > 0 && granaryFood.toInt() > granaryCap

    fun formatGranaryCompact(): String {
        val food = granaryFood.toInt()
        return if (granaryCap > 0 && food > granaryCap) {
            "$granaryCap/$granaryCap (+${food - granaryCap})"
        } else {
            "$food/${granaryCap}F"
        }
    }

    fun remainingGraceMinutes(nowEpochMs: Long = System.currentTimeMillis()): Long {
        val raw = famineGraceEndsAt ?: return 0L
        val targetMs = runCatching { java.time.Instant.parse(raw).toEpochMilli() }.getOrNull() ?: return 0L
        val diffMs = targetMs - nowEpochMs
        if (diffMs <= 0L) return 0L
        return (diffMs + 59_999L) / 60_000L
    }
}

@Serializable
data class TerritoryZoneDto(
    @SerialName("structure_id") val structureId: String,
    val kind: String,
    @SerialName("center_h3") val centerH3: String,
    val center: LatLngDto,
    @SerialName("build_radius") val buildRadius: Int,
    val connected: Boolean = false,
    val status: String = "active",
)

@Serializable
data class TerritoryDto(
    @SerialName("has_home") val hasHome: Boolean = false,
    @SerialName("home_structure_id") val homeStructureId: String? = null,
    val zones: List<TerritoryZoneDto> = emptyList(),
    @SerialName("boundary_geojson") val boundaryGeoJson: JsonElement? = null,
)

@Serializable
data class NearbyPlayerDto(
    @SerialName("player_id") val playerId: String,
    val username: String,
    @SerialName("faction_id") val factionId: String,
    @SerialName("h3_index") val h3Index: String,
    val center: LatLngDto,
    @SerialName("updated_at") val updatedAt: String,
    val kin: String? = null,
    @SerialName("avatar_tier") val avatarTier: Int = 1,
    @SerialName("avatar_sprite_key") val avatarSpriteKey: String? = null,
)

@Serializable
data class RegionEventDto(
    val seq: Long,
    @SerialName("event_type") val eventType: String,
    val payload: JsonObject? = null,
    @SerialName("created_at") val createdAt: String,
)

@Serializable
data class AuthRequest(
    val username: String,
    val password: String,
    val kin: String? = null,
)

@Serializable
data class ChooseKinRequest(
    val kin: String,
)

@Serializable
data class AuthResponse(
    val token: String,
    val player: PlayerProfile,
)

@Serializable
data class BootstrapResponse(
    val player: PlayerProfile,
    @SerialName("in_range_h3") val inRangeH3: List<String> = emptyList(),
    @SerialName("home_place_h3") val homePlaceH3: List<String> = emptyList(),
    @SerialName("discovered_hexes") val discoveredHexes: List<HexDto>,
    val findings: List<FindingDto>,
    @SerialName("wandering_spawns") val wanderingSpawns: List<WanderingSpawnDto> = emptyList(),
    @SerialName("active_trail") val activeTrail: ExpeditionTrailDto? = null,
    @SerialName("active_storms") val activeStorms: List<PolderStormDto> = emptyList(),
    @SerialName("claimed_rare_relics") val claimedRareRelics: List<ClaimedRareRelicDto> = emptyList(),
    val structures: List<StructureDto>,
    val territory: TerritoryDto = TerritoryDto(),
    @SerialName("faction_economy") val factionEconomy: FactionEconomyDto? = null,
    @SerialName("available_relics") val availableRelics: List<RelicItemDto> = emptyList(),
    @SerialName("slotted_relics") val slottedRelics: List<SlottedRelicDto> = emptyList(),
    @SerialName("collected_relics") val collectedRelics: List<CollectedRelicDto> = emptyList(),
    @SerialName("home_tier") val homeTier: HomeTierInfoDto? = null,
    @SerialName("nearby_players") val nearbyPlayers: List<NearbyPlayerDto> = emptyList(),
    @SerialName("season_theme") val seasonTheme: String = "",
    @SerialName("latest_seq") val latestSeq: Long,
)

@Serializable
data class LocationRequest(
    val lat: Double,
    val lon: Double,
    @SerialName("accuracy_m") val accuracyM: Float,
    @SerialName("since_seq") val sinceSeq: Long,
)

@Serializable
data class LocationResponse(
    val player: PlayerProfile,
    @SerialName("current_h3") val currentH3: String? = null,
    @SerialName("in_range_h3") val inRangeH3: List<String> = emptyList(),
    @SerialName("home_place_h3") val homePlaceH3: List<String> = emptyList(),
    @SerialName("newly_discovered_h3") val newlyDiscoveredH3: List<String>,
    @SerialName("distance_gained_m") val distanceGainedM: Double = 0.0,
    @SerialName("milestones_unlocked") val milestonesUnlocked: List<String> = emptyList(),
    @SerialName("coins_gained") val coinsGained: Int = 0,
    @SerialName("tavern_visit_message") val tavernVisitMessage: String = "",
    @SerialName("beacon_activated") val beaconActivated: Boolean = false,
    @SerialName("movement_accepted") val movementAccepted: Boolean = false,
    @SerialName("tech_completed_title") val techCompletedTitle: String = "",
    val autopilot: AutopilotSummaryDto? = null,
    val hexes: List<HexDto>,
    val findings: List<FindingDto>,
    @SerialName("wandering_spawns") val wanderingSpawns: List<WanderingSpawnDto> = emptyList(),
    @SerialName("active_trail") val activeTrail: ExpeditionTrailDto? = null,
    @SerialName("active_storms") val activeStorms: List<PolderStormDto> = emptyList(),
    val structures: List<StructureDto>,
    val territory: TerritoryDto = TerritoryDto(),
    @SerialName("faction_economy") val factionEconomy: FactionEconomyDto? = null,
    @SerialName("nearby_players") val nearbyPlayers: List<NearbyPlayerDto>,
    val events: List<RegionEventDto>,
    @SerialName("latest_seq") val latestSeq: Long,
    @SerialName("location_revalidated") val locationRevalidated: Boolean = false,
)

@Serializable
data class HarvestHexResponse(
    @SerialName("h3_index") val h3Index: String,
    @SerialName("terrain_type") val terrainType: String,
    @SerialName("resource_node") val resourceNode: String? = null,
    val yields: Resources,
    @SerialName("era_score_gained") val eraScoreGained: Int,
    @SerialName("steward_bonus_applied") val stewardBonusApplied: Boolean = false,
    @SerialName("relic_bonus_applied") val relicBonusApplied: Boolean = false,
    @SerialName("outcome_title") val outcomeTitle: String? = null,
    @SerialName("outcome_message") val outcomeMessage: String? = null,
    @SerialName("next_harvest_at") val nextHarvestAt: String,
    val player: PlayerProfile,
)

@Serializable
data class ClaimFindingResponse(
    @SerialName("finding_id") val findingId: String,
    val kind: String = "",
    val title: String,
    @SerialName("sprite_key") val spriteKey: String = "",
    @SerialName("relic_title") val relicTitle: String = "",
    @SerialName("landmark_name") val landmarkName: String = "",
    val reward: Resources,
    @SerialName("era_score_gained") val eraScoreGained: Int,
    @SerialName("coins_gained") val coinsGained: Int = 0,
    val player: PlayerProfile,
)

@Serializable
data class CreateStructureRequest(
    @SerialName("h3_index") val h3Index: String,
    val kind: String,
)

@Serializable
data class ContributeStructureRequest(
    val resources: Resources,
)

@Serializable
data class ContributeStructureResponse(
    val structure: StructureDto? = null,
    val applied: Resources? = null,
    val completed: Boolean? = null,
    @SerialName("coins_gained") val coinsGained: Int = 0,
    val player: PlayerProfile? = null,
)

@Serializable
data class HarvestFarmResponse(
    val structure: StructureDto,
    @SerialName("food_harvested") val foodHarvested: Int,
    @SerialName("steward_bonus_applied") val stewardBonusApplied: Boolean = false,
    @SerialName("relic_bonus_applied") val relicBonusApplied: Boolean = false,
    val player: PlayerProfile,
)

@Serializable
data class UpgradeHomeResponse(
    @SerialName("home_structure") val homeStructure: StructureDto,
    @SerialName("home_tier") val homeTier: HomeTierInfoDto,
    @SerialName("era_score_gained") val eraScoreGained: Int,
    @SerialName("available_relics") val availableRelics: List<RelicItemDto> = emptyList(),
    val player: PlayerProfile,
)

@Serializable
data class SlotRelicRequest(
    @SerialName("slot_index") val slotIndex: Int,
    @SerialName("finding_claim_id") val findingClaimId: String,
)

@Serializable
data class SlotRelicResponse(
    @SerialName("slotted_relics") val slottedRelics: List<SlottedRelicDto> = emptyList(),
    @SerialName("available_relics") val availableRelics: List<RelicItemDto> = emptyList(),
    val player: PlayerProfile,
)

@Serializable
data class DepositFoodRequest(
    val amount: Int,
)

@Serializable
data class DepositFoodResponse(
    @SerialName("structure_id") val structureId: String,
    @SerialName("food_deposited") val foodDeposited: Int,
    @SerialName("era_score_gained") val eraScoreGained: Int,
    @SerialName("coins_gained") val coinsGained: Int = 0,
    @SerialName("coin_taper_exhausted") val coinTaperExhausted: Boolean = false,
    @SerialName("faction_economy") val factionEconomy: FactionEconomyDto,
    val player: PlayerProfile,
)

@Serializable
data class MarketListingDto(
    val id: Long,
    @SerialName("structure_id") val structureId: String,
    @SerialName("seller_id") val sellerId: String,
    @SerialName("seller_username") val sellerUsername: String = "",
    val resource: String,
    val qty: Int,
    @SerialName("price_coins") val priceCoins: Int,
    @SerialName("finding_claim_id") val findingClaimId: String? = null,
    @SerialName("relic_title") val relicTitle: String = "",
    @SerialName("relic_sprite_key") val relicSpriteKey: String = "",
    val status: String = "active",
    @SerialName("is_mine") val isMine: Boolean = false,
    @SerialName("expires_at") val expiresAt: String = "",
    @SerialName("created_at") val createdAt: String = "",
) {
    fun remainingHours(nowEpochMs: Long = System.currentTimeMillis()): Long {
        val targetMs = runCatching { java.time.Instant.parse(expiresAt).toEpochMilli() }.getOrNull() ?: return 0L
        val diffMs = targetMs - nowEpochMs
        if (diffMs <= 0L) return 0L
        return (diffMs + 3_599_999L) / 3_600_000L
    }
}

@Serializable
data class PlayerMarketBoostDto(
    val id: String = "",
    val kind: String = "",
    val title: String = "",
    val description: String = "",
    @SerialName("expires_at") val expiresAt: String = "",
    @SerialName("created_at") val createdAt: String = "",
) {
    fun remainingMinutes(nowEpochMs: Long = System.currentTimeMillis()): Long {
        val targetMs = runCatching { java.time.Instant.parse(expiresAt).toEpochMilli() }.getOrNull() ?: return 0L
        val diffMs = targetMs - nowEpochMs
        if (diffMs <= 0L) return 0L
        return (diffMs + 59_999L) / 60_000L
    }
}

@Serializable
data class MarketBoostOfferDto(
    val kind: String,
    val title: String,
    val description: String = "",
    @SerialName("min_level") val minLevel: Int = 1,
    @SerialName("price_coins") val priceCoins: Int = 20,
    @SerialName("duration_minutes") val durationMinutes: Int = 120,
    val unlocked: Boolean = true,
    val active: Boolean = false,
    @SerialName("expires_at") val expiresAt: String? = null,
) {
    fun remainingMinutes(nowEpochMs: Long = System.currentTimeMillis()): Long {
        val raw = expiresAt ?: return 0L
        val targetMs = runCatching { java.time.Instant.parse(raw).toEpochMilli() }.getOrNull() ?: return 0L
        val diffMs = targetMs - nowEpochMs
        if (diffMs <= 0L) return 0L
        return (diffMs + 59_999L) / 60_000L
    }
}

@Serializable
data class MarketSpecialOfferDto(
    @SerialName("offer_id") val offerId: String,
    val kind: String,
    val title: String,
    val description: String = "",
    @SerialName("price_coins") val priceCoins: Int = 0,
    val resource: String = "",
    val qty: Int = 0,
    @SerialName("min_level") val minLevel: Int = 1,
    val unlocked: Boolean = true,
    @SerialName("claimed_today") val claimedToday: Boolean = false,
)

@Serializable
data class MarketBuyOrderDto(
    val id: Long,
    @SerialName("structure_id") val structureId: String = "",
    @SerialName("buyer_id") val buyerId: String = "",
    @SerialName("buyer_username") val buyerUsername: String = "",
    val resource: String,
    val qty: Int,
    @SerialName("price_coins") val priceCoins: Int,
    val status: String = "active",
    @SerialName("is_mine") val isMine: Boolean = false,
    @SerialName("expires_at") val expiresAt: String = "",
    @SerialName("created_at") val createdAt: String = "",
) {
    fun remainingHours(nowEpochMs: Long = System.currentTimeMillis()): Long {
        val targetMs = runCatching { java.time.Instant.parse(expiresAt).toEpochMilli() }.getOrNull() ?: return 0L
        val diffMs = targetMs - nowEpochMs
        if (diffMs <= 0L) return 0L
        return (diffMs + 3_599_999L) / 3_600_000L
    }
}

@Serializable
data class MarketDetailsResponse(
    @SerialName("structure_id") val structureId: String,
    @SerialName("market_level") val marketLevel: Int = 1,
    @SerialName("steward_username") val stewardUsername: String? = null,
    @SerialName("is_steward") val isSteward: Boolean = false,
    @SerialName("tax_coins_pending") val taxCoinsPending: Int = 0,
    @SerialName("market_tax_pct") val marketTaxPct: Double = 0.10,
    @SerialName("listing_ttl_hours") val listingTtlHours: Int = 72,
    @SerialName("npc_sell_rate") val npcSellRate: Int = 8,
    @SerialName("npc_buy_rate") val npcBuyRate: Int = 15,
    @SerialName("npc_daily_till_cap") val npcDailyTillCap: Int = 60,
    @SerialName("npc_till_remaining") val npcTillRemaining: Int = 0,
    @SerialName("hot_demand_resource") val hotDemandResource: String = "",
    @SerialName("hot_demand_sell_rate") val hotDemandSellRate: Int = 0,
    @SerialName("daily_boosts_used") val dailyBoostsUsed: Int = 0,
    @SerialName("daily_boosts_cap") val dailyBoostsCap: Int = 2,
    @SerialName("boost_offers") val boostOffers: List<MarketBoostOfferDto> = emptyList(),
    @SerialName("special_offers") val specialOffers: List<MarketSpecialOfferDto> = emptyList(),
    val listings: List<MarketListingDto> = emptyList(),
    @SerialName("buy_orders") val buyOrders: List<MarketBuyOrderDto> = emptyList(),
)

@Serializable
data class BuyMarketBoostRequest(@SerialName("boost_kind") val boostKind: String)

@Serializable
data class BuyMarketBoostResponse(
    val boost: PlayerMarketBoostDto,
    @SerialName("tax_paid") val taxPaid: Int = 0,
    @SerialName("price_paid") val pricePaid: Int = 0,
    val message: String = "",
    val player: PlayerProfile,
)

@Serializable
data class ClaimMarketSpecialRequest(@SerialName("offer_id") val offerId: String)

@Serializable
data class ClaimMarketSpecialResponse(
    @SerialName("offer_id") val offerId: String,
    val summary: String = "",
    @SerialName("resources_gained") val resourcesGained: Resources = Resources(),
    @SerialName("coins_paid") val coinsPaid: Int = 0,
    @SerialName("coins_bonus") val coinsBonus: Int = 0,
    @SerialName("relic_title") val relicTitle: String = "",
    @SerialName("boost_granted") val boostGranted: String = "",
    val player: PlayerProfile,
)

@Serializable
data class CreateBuyOrderRequest(
    val resource: String,
    val qty: Int,
    @SerialName("price_coins") val priceCoins: Int,
)

@Serializable
data class BuyOrderResponse(
    val order: MarketBuyOrderDto,
    @SerialName("tax_paid") val taxPaid: Int = 0,
    val player: PlayerProfile,
)

@Serializable
data class CreateMarketListingRequest(
    val resource: String,
    val qty: Int,
    @SerialName("price_coins") val priceCoins: Int,
    @SerialName("finding_claim_id") val findingClaimId: String = "",
)

@Serializable
data class CreateMarketListingResponse(
    val listing: MarketListingDto,
    val player: PlayerProfile,
)

@Serializable
data class BuyMarketListingResponse(
    val listing: MarketListingDto,
    @SerialName("tax_coins") val taxCoins: Int,
    @SerialName("seller_paid") val sellerPaid: Int,
    val player: PlayerProfile,
)

@Serializable
data class CancelMarketListingResponse(
    val listing: MarketListingDto,
    val player: PlayerProfile,
)

@Serializable
data class CollectTaxResponse(
    @SerialName("structure_id") val structureId: String,
    @SerialName("coins_collected") val coinsCollected: Int,
    val player: PlayerProfile,
)

@Serializable
data class NPCTradeRequest(
    val resource: String,
    val batches: Int = 1,
)

@Serializable
data class NPCTradeResponse(
    val resource: String,
    @SerialName("units_traded") val unitsTraded: Int,
    @SerialName("coins_delta") val coinsDelta: Int,
    @SerialName("till_remaining") val tillRemaining: Int,
    val message: String? = null,
    val player: PlayerProfile,
)

@Serializable
data class PlaceHomeRequest(
    @SerialName("h3_index") val h3Index: String,
)

@Serializable
data class RelocateStructureRequest(
    @SerialName("new_h3_index") val newH3Index: String,
)

@Serializable
data class CancelBlueprintResponse(
    @SerialName("structure_id") val structureId: String,
    @SerialName("h3_index") val h3Index: String,
    val refunded: Resources,
    val player: PlayerProfile,
)

@Serializable
data class DemolishStructureResponse(
    @SerialName("structure_id") val structureId: String,
    @SerialName("h3_index") val h3Index: String,
    @SerialName("resources_refund") val resourcesRefund: Resources,
    @SerialName("coins_refund") val coinsRefund: Int = 0,
    @SerialName("relics_returned") val relicsReturned: Int = 0,
    val player: PlayerProfile,
)

@Serializable
data class BuyStructureResponse(
    val structure: StructureDto,
    @SerialName("paid_resources") val paidResources: Resources,
    @SerialName("paid_coins") val paidCoins: Int = 0,
    val player: PlayerProfile,
)

@Serializable
data class RelocateStructureResponse(
    val structure: StructureDto,
    @SerialName("fee_coins") val feeCoins: Int = 0,
    val player: PlayerProfile,
)

@Serializable
data class ApiErrorBody(
    val code: String,
    val message: String,
)

@Serializable
data class ApiErrorEnvelope(
    val error: ApiErrorBody,
)

@Serializable
data class ChangePasswordRequest(
    @SerialName("current_password") val currentPassword: String,
    @SerialName("new_password") val newPassword: String,
)

@Serializable
data class LocationRecoveryRequest(
    @SerialName("current_password") val currentPassword: String,
)

@Serializable
data class StatusResponse(
    val status: String,
)

@Serializable
data class ResetProgressRequest(
    @SerialName("reset_structures") val resetStructures: Boolean = true,
)

@Serializable
data class FeedbackRequest(
    val kind: String,
    val message: String,
    @SerialName("app_version") val appVersion: String = "",
    @SerialName("app_build") val appBuild: Int = 0,
    @SerialName("gps_status") val gpsStatus: String = "",
    @SerialName("include_hex") val includeHex: Boolean = false,
)

@Serializable
data class FeedbackResponse(
    val saved: Boolean = false,
    val kind: String = "",
    val message: String = "",
)

@Serializable
data class AppVersionDto(
    @SerialName("version_code") val versionCode: Int,
    @SerialName("version_name") val versionName: String,
    @SerialName("download_url") val downloadUrl: String = "/download/civgeo.apk",
    @SerialName("apk_size_bytes") val apkSizeBytes: Long = 0L,
    @SerialName("updated_at") val updatedAt: String = "",
) {
    fun isNewerThan(installedVersionCode: Int): Boolean = versionCode > installedVersionCode

    fun resolveDownloadUrl(serverBaseUrl: String): String {
        if (downloadUrl.startsWith("http://") || downloadUrl.startsWith("https://")) {
            return downloadUrl
        }
        val cleanBase = serverBaseUrl.trim().trimEnd('/').ifBlank { BuildConfig.DEFAULT_API_BASE_URL }
        val cleanPath = if (downloadUrl.startsWith("/")) downloadUrl else "/$downloadUrl"
        return "$cleanBase$cleanPath"
    }
}

object StructureBlueprints {
    data class Spec(
        val kind: String,
        val label: String,
        val cost: Resources,
        val visionRadius: Int,
        val buildRadius: Int,
        val coinCost: Int = 0,
    )

    val specs: Map<String, Spec> = linkedMapOf(
        "hut" to Spec("hut", "Home Hut", Resources(wood = 15, stone = 5), visionRadius = 5, buildRadius = 8),
        "farm" to Spec("farm", "Polder Farm", Resources(wood = 45, stone = 25), visionRadius = 1, buildRadius = 4),
        "workshop" to Spec("workshop", "Lumber Mill", Resources(wood = 40, stone = 20), visionRadius = 1, buildRadius = 4),
        "warehouse" to Spec("warehouse", "Warehouse", Resources(wood = 40, stone = 25), visionRadius = 1, buildRadius = 4),
        "academy" to Spec("academy", "School & Chapel", Resources(wood = 35, stone = 35), visionRadius = 2, buildRadius = 6),
        "harbor" to Spec("harbor", "Canal Pier", Resources(wood = 45, stone = 25), visionRadius = 2, buildRadius = 5),
        "market" to Spec("market", "Market", Resources(wood = 50, stone = 40), visionRadius = 2, buildRadius = 4, coinCost = 50),
        "tavern" to Spec("tavern", "Roadside Inn", Resources(food = 20, wood = 50, stone = 35), visionRadius = 2, buildRadius = 5),
        "watchtower" to Spec("watchtower", "Watchtower", Resources(wood = 30, stone = 15), visionRadius = 2, buildRadius = 8),
        "outpost" to Spec("outpost", "Outpost", Resources(food = 30, wood = 50, stone = 40), visionRadius = 3, buildRadius = 12),
        "monument" to Spec("monument", "Monument", Resources(food = 40, wood = 60, stone = 80), visionRadius = 2, buildRadius = 25),
        "power_plant" to Spec("power_plant", "Power Plant", Resources(wood = 55, stone = 45), visionRadius = 2, buildRadius = 5),
    )

    val costs: Map<String, Resources> = specs.mapValues { it.value.cost }

    fun buildRadiusFor(kind: String?): Int = specs[kind]?.buildRadius ?: 0
}

@Serializable
data class WanderingSpawnDto(
    val id: String,
    @SerialName("h3_index") val h3Index: String,
    val kind: String,
    val title: String,
    @SerialName("reward_resources") val rewardResources: Resources = Resources(),
    @SerialName("reward_coins") val rewardCoins: Int = 0,
    @SerialName("reward_era") val rewardEra: Int = 0,
    val lat: Double = 0.0,
    val lon: Double = 0.0,
    @SerialName("expires_at") val expiresAt: String = "",
) {
    fun remainingMinutes(nowEpochMs: Long = System.currentTimeMillis()): Long {
        val targetMs = runCatching { java.time.Instant.parse(expiresAt).toEpochMilli() }.getOrNull() ?: return 0L
        val diffMs = targetMs - nowEpochMs
        if (diffMs <= 0L) return 0L
        return (diffMs + 59_999L) / 60_000L
    }
}

@Serializable
data class WalkStreakDto(
    val days: Int = 0,
    @SerialName("bonus_pct") val bonusPct: Int = 0,
    @SerialName("active_today") val activeToday: Boolean = false,
    @SerialName("grace_used_week") val graceUsedWeek: Boolean = false,
    @SerialName("last_active_day") val lastActiveDay: String? = null,
)

@Serializable
data class DailyContractDto(
    val id: String,
    val slot: Int,
    val kind: String,
    val title: String,
    val target: Int,
    val progress: Int = 0,
    @SerialName("reward_resources") val rewardResources: Resources = Resources(),
    @SerialName("reward_coins") val rewardCoins: Int = 0,
    @SerialName("reward_era") val rewardEra: Int = 0,
    val completed: Boolean = false,
    val claimed: Boolean = false,
    @SerialName("claimed_at") val claimedAt: String? = null,
)

@Serializable
data class WeeklyProjectDto(
    val id: String,
    @SerialName("week_key") val weekKey: String,
    val title: String,
    val description: String,
    @SerialName("target_wood") val targetWood: Int,
    @SerialName("target_stone") val targetStone: Int,
    @SerialName("target_food") val targetFood: Int,
    @SerialName("target_walk_m") val targetWalkM: Int,
    @SerialName("progress_wood") val progressWood: Int = 0,
    @SerialName("progress_stone") val progressStone: Int = 0,
    @SerialName("progress_food") val progressFood: Int = 0,
    @SerialName("progress_walk_m") val progressWalkM: Int = 0,
    @SerialName("my_wood") val myWood: Int = 0,
    @SerialName("my_stone") val myStone: Int = 0,
    @SerialName("my_food") val myFood: Int = 0,
    @SerialName("my_walk_m") val myWalkM: Int = 0,
    val status: String = "active",
    @SerialName("completed_at") val completedAt: String? = null,
    @SerialName("buff_expires_at") val buffExpiresAt: String? = null,
    @SerialName("resets_at") val resetsAt: String? = null,
    @SerialName("harvest_buff_active") val harvestBuffActive: Boolean = false,
)

@Serializable
data class ChronicleEntryDto(
    val seq: Long,
    @SerialName("event_type") val eventType: String,
    val summary: String,
    @SerialName("created_at") val createdAt: String = "",
)

@Serializable
data class LeaderboardEntryDto(
    val rank: Int,
    @SerialName("player_id") val playerId: String,
    val username: String,
    val value: Double,
    @SerialName("is_me") val isMe: Boolean = false,
)

@Serializable
data class FactionLeaderboardsDto(
    @SerialName("era_score") val eraScore: List<LeaderboardEntryDto> = emptyList(),
    @SerialName("walked_km") val walkedKm: List<LeaderboardEntryDto> = emptyList(),
    @SerialName("relic_count") val relicCount: List<LeaderboardEntryDto> = emptyList(),
    @SerialName("steward_structures") val stewardStructures: List<LeaderboardEntryDto> = emptyList(),
)

@Serializable
data class PlayerStatsDto(
    val username: String = "",
    @SerialName("kin_name") val kinName: String = "",
    @SerialName("avatar_sprite_key") val avatarSpriteKey: String = "",
    val era: Int = 1,
    @SerialName("era_name") val eraName: String = "Settler",
    @SerialName("era_score") val eraScore: Int = 0,
    @SerialName("walked_meters") val walkedMeters: Double = 0.0,
    @SerialName("streak_days") val streakDays: Int = 0,
    @SerialName("hexes_discovered") val hexesDiscovered: Int = 0,
    @SerialName("first_discoveries") val firstDiscoveries: Int = 0,
    @SerialName("relics_collected") val relicsCollected: Int = 0,
    @SerialName("relics_total") val relicsTotal: Int = 31,
    @SerialName("rare_relics_collected") val rareRelicsCollected: Int = 0,
    @SerialName("techs_unlocked") val techsUnlocked: Int = 0,
    @SerialName("techs_total") val techsTotal: Int = 0,
    @SerialName("structures_built") val structuresBuilt: Int = 0,
    @SerialName("structures_stewarded") val structuresStewarded: Int = 0,
    @SerialName("calamities_fixed") val calamitiesFixed: Int = 0,
    @SerialName("trails_completed") val trailsCompleted: Int = 0,
    @SerialName("contracts_completed") val contractsCompleted: Int = 0,
)

@Serializable
data class FactionStatsDto(
    @SerialName("faction_name") val factionName: String = "",
    @SerialName("member_count") val memberCount: Int = 0,
    @SerialName("active_players_72h") val activePlayers72h: Int = 0,
    val population: Int = 0,
    @SerialName("housing_population") val housingPopulation: Int = 0,
    @SerialName("territory_population") val territoryPopulation: Int = 0,
    @SerialName("unique_vision_hexes") val uniqueVisionHexes: Int = 0,
    @SerialName("total_walked_meters") val totalWalkedMeters: Double = 0.0,
    @SerialName("total_era_score") val totalEraScore: Int = 0,
    @SerialName("total_structures") val totalStructures: Int = 0,
    @SerialName("total_relics") val totalRelics: Int = 0,
    @SerialName("wonders_completed") val wondersCompleted: Int = 0,
    @SerialName("calamities_fixed") val calamitiesFixed: Int = 0,
    @SerialName("granary_food") val granaryFood: Double = 0.0,
    @SerialName("granary_cap") val granaryCap: Int = 0,
)

@Serializable
data class SocialHubResponse(
    val streak: WalkStreakDto = WalkStreakDto(),
    val contracts: List<DailyContractDto> = emptyList(),
    @SerialName("weekly_project") val weeklyProject: WeeklyProjectDto,
    @SerialName("past_weekly_projects") val pastWeeklyProjects: List<WeeklyProjectDto> = emptyList(),
    val chronicle: List<ChronicleEntryDto> = emptyList(),
    val leaderboards: FactionLeaderboardsDto = FactionLeaderboardsDto(),
    @SerialName("player_stats") val playerStats: PlayerStatsDto? = null,
    @SerialName("faction_stats") val factionStats: FactionStatsDto? = null,
)

@Serializable
data class ClaimWanderingResponse(
    @SerialName("spawn_id") val spawnId: String,
    val kind: String,
    val title: String,
    @SerialName("resources_gained") val resourcesGained: Resources = Resources(),
    @SerialName("coins_gained") val coinsGained: Int = 0,
    @SerialName("era_score_gained") val eraScoreGained: Int = 0,
    val player: PlayerProfile,
)

@Serializable
data class ClaimContractResponse(
    @SerialName("contract_id") val contractId: String,
    val title: String,
    @SerialName("resources_gained") val resourcesGained: Resources = Resources(),
    @SerialName("coins_gained") val coinsGained: Int = 0,
    @SerialName("era_score_gained") val eraScoreGained: Int = 0,
    val player: PlayerProfile,
)

@Serializable
data class ContributeProjectRequest(
    val wood: Int = 0,
    val stone: Int = 0,
    val food: Int = 0,
)

@Serializable
data class ContributeProjectResponse(
    val applied: Resources = Resources(),
    val completed: Boolean = false,
    @SerialName("weekly_project") val weeklyProject: WeeklyProjectDto,
    val player: PlayerProfile,
)

@Serializable
data class TrailWaypointDto(
    val step: Int,
    @SerialName("h3_index") val h3Index: String,
    val label: String,
    val lat: Double,
    val lon: Double,
    @SerialName("visited_at") val visitedAt: String? = null,
)

@Serializable
data class ExpeditionTrailDto(
    val id: String,
    val status: String,
    val waypoints: List<TrailWaypointDto> = emptyList(),
    @SerialName("route_points") val routePoints: List<LatLngDto> = emptyList(),
    @SerialName("current_step") val currentStep: Int = 0,
    @SerialName("started_at") val startedAt: String = "",
    @SerialName("expires_at") val expiresAt: String = "",
    @SerialName("completed_at") val completedAt: String? = null,
    @SerialName("reward_coins") val rewardCoins: Int = 20,
    @SerialName("reward_science") val rewardScience: Int = 12,
    @SerialName("reward_era") val rewardEra: Int = 20,
) {
    fun remainingMinutes(nowEpochMs: Long = System.currentTimeMillis()): Long {
        val targetMs = runCatching { java.time.Instant.parse(expiresAt).toEpochMilli() }.getOrNull() ?: return 0L
        val diffMs = targetMs - nowEpochMs
        if (diffMs <= 0L) return 0L
        return (diffMs + 59_999L) / 60_000L
    }
}

@Serializable
data class PolderStormDto(
    val id: String,
    @SerialName("structure_id") val structureId: String,
    @SerialName("h3_index") val h3Index: String,
    val title: String,
    @SerialName("calamity_kind") val calamityKind: String = "polder_storm",
    val status: String = "active",
    @SerialName("reward_coins") val rewardCoins: Int = 20,
    @SerialName("reward_era") val rewardEra: Int = 15,
    @SerialName("steward_bonus_food") val stewardBonusFood: Int = 15,
    val lat: Double = 0.0,
    val lon: Double = 0.0,
    @SerialName("started_at") val startedAt: String = "",
    @SerialName("expires_at") val expiresAt: String = "",
) {
    fun remainingHours(nowEpochMs: Long = System.currentTimeMillis()): Long {
        val targetMs = runCatching { java.time.Instant.parse(expiresAt).toEpochMilli() }.getOrNull() ?: return 0L
        val diffMs = targetMs - nowEpochMs
        if (diffMs <= 0L) return 0L
        return (diffMs + 3_599_999L) / 3_600_000L
    }
}

@Serializable
data class ResolveStormResponse(
    @SerialName("storm_id") val stormId: String,
    val title: String,
    @SerialName("calamity_kind") val calamityKind: String = "polder_storm",
    @SerialName("resolution_message") val resolutionMessage: String = "",
    @SerialName("coins_gained") val coinsGained: Int = 0,
    @SerialName("era_score_gained") val eraScoreGained: Int = 0,
    @SerialName("steward_bonus_food") val stewardBonusFood: Int = 0,
    val player: PlayerProfile,
)

fun calamityIconKey(calamityKind: String?): String = when (calamityKind) {
    "lice_outbreak" -> "calamity_lice"
    "ink_gremlins" -> "calamity_gremlins"
    "locust_swarm" -> "calamity_locusts"
    "cabbage_gnomes" -> "calamity_gnomes"
    "beaver_dam" -> "calamity_beaver"
    "gale_sails" -> "calamity_gale"
    "duck_blockade" -> "calamity_ducks"
    "driftwood_jam" -> "calamity_driftwood"
    "lightning_gremlins", "boiler_jam" -> "calamity_lightning"
    else -> "calamity_storm"
}

@Serializable
data class ActiveTechResearchDto(
    @SerialName("tech_id") val techId: String,
    val title: String = "",
    @SerialName("sprite_key") val spriteKey: String = "hud_tech",
    val era: Int = 1,
    @SerialName("required_meters") val requiredMeters: Double = 3000.0,
    @SerialName("walked_meters") val walkedMeters: Double = 0.0,
    @SerialName("paid_science") val paidScience: Int = 0,
    @SerialName("paid_coins") val paidCoins: Int = 0,
    @SerialName("paid_food") val paidFood: Int = 0,
    @SerialName("started_at") val startedAt: String = "",
)

@Serializable
data class TechNodeDto(
    val id: String,
    val era: Int,
    @SerialName("era_name") val eraName: String,
    val title: String,
    val subtitle: String = "",
    val description: String = "",
    @SerialName("sprite_key") val spriteKey: String = "hud_tech",
    @SerialName("science_cost") val scienceCost: Int = 0,
    @SerialName("coin_cost") val coinCost: Int = 0,
    @SerialName("food_cost") val foodCost: Int = 0,
    @SerialName("required_walk_meters") val requiredWalkMeters: Double = 3000.0,
    @SerialName("saved_walked_meters") val savedWalkedMeters: Double = 0.0,
    val prereqs: List<String> = emptyList(),
    @SerialName("unlocks_structure") val unlocksStructure: String = "",
    val repeatable: Boolean = false,
    val unlocked: Boolean = false,
    @SerialName("in_progress") val inProgress: Boolean = false,
    @SerialName("era_met") val eraMet: Boolean = false,
    @SerialName("prereqs_met") val prereqsMet: Boolean = false,
    val affordable: Boolean = false,
    @SerialName("can_research") val canResearch: Boolean = false,
)

@Serializable
data class TechTreeDto(
    @SerialName("current_era") val currentEra: Int = 1,
    @SerialName("current_era_name") val currentEraName: String = "Settler",
    @SerialName("active_research") val activeResearch: ActiveTechResearchDto? = null,
    @SerialName("golden_age_expires_at") val goldenAgeExpiresAt: String? = null,
    @SerialName("future_tech_rank") val futureTechRank: Int = 0,
    @SerialName("unlocked_count") val unlockedCount: Int = 0,
    @SerialName("total_unique_count") val totalUniqueCount: Int = 0,
    val techs: List<TechNodeDto> = emptyList(),
)

@Serializable
data class ResearchTechResponse(
    @SerialName("tech_id") val techId: String,
    val started: Boolean = false,
    val completed: Boolean = false,
    @SerialName("era_score_gained") val eraScoreGained: Int = 0,
    @SerialName("golden_age_expires_at") val goldenAgeExpiresAt: String? = null,
    @SerialName("future_tech_rank") val futureTechRank: Int = 0,
    val tree: TechTreeDto,
    val player: PlayerProfile,
)

@Serializable
data class ContributeUpgradeRequest(
    val resources: Resources = Resources(),
    val coins: Int = 0,
)

@Serializable
data class ContributeUpgradeResponse(
    val structure: StructureDto,
    val applied: Resources = Resources(),
    @SerialName("coins_applied") val coinsApplied: Int = 0,
    val completed: Boolean = false,
    @SerialName("era_score_gained") val eraScoreGained: Int = 0,
    val player: PlayerProfile,
)

@Serializable
data class UpgradeStructureResponse(
    val structure: StructureDto,
    val title: String,
    @SerialName("era_score_gained") val eraScoreGained: Int = 0,
    val player: PlayerProfile,
)

@Serializable
data class CollectStructureResponse(
    val structure: StructureDto,
    val collected: Resources = Resources(),
    @SerialName("coins_gained") val coinsGained: Int = 0,
    @SerialName("owners_delivered") val ownersDelivered: Resources = Resources(),
    @SerialName("owners_coins_delivered") val ownersCoinsDelivered: Int = 0,
    @SerialName("courier_fee_applied") val courierFeeApplied: Boolean = false,
    @SerialName("era_score_gained") val eraScoreGained: Int = 0,
    val player: PlayerProfile,
)

@Serializable
data class SetAutopilotRequest(val enabled: Boolean)

@Serializable
data class AutopilotSummaryDto(
    @SerialName("harvested_nodes") val harvestedNodes: Int = 0,
    @SerialName("claimed_caches") val claimedCaches: Int = 0,
    @SerialName("claimed_wandering") val claimedWandering: Int = 0,
    @SerialName("collected_structs") val collectedStructs: Int = 0,
    @SerialName("skipped_full_pack") val skippedFullPack: Int = 0,
    @SerialName("resources_gained") val resourcesGained: Resources = Resources(),
    @SerialName("coins_gained") val coinsGained: Int = 0,
    @SerialName("era_score_gained") val eraScoreGained: Int = 0,
) {
    val totalActions: Int
        get() = harvestedNodes + claimedCaches + claimedWandering + collectedStructs
}

@Serializable
data class WarehouseTransferRequest(val resources: Resources)

@Serializable
data class WarehouseTransferResponse(
    val structure: StructureDto,
    val transferred: Resources = Resources(),
    val player: PlayerProfile,
)

@Serializable
data class PlayerPowerGridDto(
    val supply: Double = 0.0,
    val demand: Double = 0.0,
    @SerialName("battery_charge_wh") val batteryChargeWh: Double = 0.0,
    @SerialName("battery_cap_wh") val batteryCapWh: Double = 0.0,
    @SerialName("solar_pct") val solarPct: Int = 0,
    @SerialName("is_daytime") val isDaytime: Boolean = false,
    @SerialName("powered_count") val poweredCount: Int = 0,
    @SerialName("unpowered_count") val unpoweredCount: Int = 0,
)

@Serializable
data class RefuelPowerPlantRequest(
    val wood: Int = 0,
    val coal: Int = 0,
)

@Serializable
data class RefuelPowerPlantResponse(
    val structure: StructureDto,
    @SerialName("wood_added") val woodAdded: Int = 0,
    @SerialName("coal_added") val coalAdded: Int = 0,
    @SerialName("era_score_gained") val eraScoreGained: Int = 0,
    val player: PlayerProfile,
)

fun Resources.physicalTotal(): Int = food.coerceAtLeast(0) + wood.coerceAtLeast(0) + stone.coerceAtLeast(0) + coal.coerceAtLeast(0)

fun backpackCapForHomeLevel(homeLevel: Int): Int = when {
    homeLevel >= 4 -> 600
    homeLevel == 3 -> 450
    homeLevel == 2 -> 350
    else -> 250
}

fun PlayerProfile.resolvedBackpackCap(): Int =
    if (backpackCap > 0) backpackCap else backpackCapForHomeLevel(homeLevel)

fun PlayerProfile.resolvedBackpackUsed(): Int =
    if (backpackCap > 0) backpackUsed else resources.physicalTotal()

fun PlayerProfile.formatBackpackCompact(): String = "${resolvedBackpackUsed()}/${resolvedBackpackCap()}"

@Serializable
data class RemoteMarketListingDto(
    val id: Long,
    @SerialName("structure_id") val structureId: String,
    @SerialName("seller_id") val sellerId: String,
    @SerialName("seller_username") val sellerUsername: String = "",
    val resource: String,
    val qty: Int,
    @SerialName("price_coins") val priceCoins: Int,
    @SerialName("finding_claim_id") val findingClaimId: String? = null,
    @SerialName("relic_title") val relicTitle: String = "",
    @SerialName("relic_sprite_key") val relicSpriteKey: String = "",
    @SerialName("market_level") val marketLevel: Int = 1,
    @SerialName("is_mine") val isMine: Boolean = false,
)

@Serializable
data class HarvestFestivalResponse(
    @SerialName("festival_expires_at") val festivalExpiresAt: String,
    @SerialName("granary_food") val granaryFood: Double = 0.0,
    @SerialName("era_score_gained") val eraScoreGained: Int = 0,
    val player: PlayerProfile,
)

@Serializable
data class SynthesizeRelicResponse(
    @SerialName("finding_claim_id") val findingClaimId: String,
    @SerialName("sprite_key") val spriteKey: String = "",
    @SerialName("relic_title") val relicTitle: String = "",
    @SerialName("landmark_name") val landmarkName: String = "",
    @SerialName("era_score_gained") val eraScoreGained: Int = 0,
    val player: PlayerProfile,
)

@Serializable
data class FactionWonderDto(
    val id: String,
    val slug: String,
    val title: String,
    val description: String = "",
    @SerialName("sprite_key") val spriteKey: String = "",
    @SerialName("perk_summary") val perkSummary: String = "",
    @SerialName("wood_target") val woodTarget: Int = 0,
    @SerialName("wood_progress") val woodProgress: Int = 0,
    @SerialName("stone_target") val stoneTarget: Int = 0,
    @SerialName("stone_progress") val stoneProgress: Int = 0,
    @SerialName("food_target") val foodTarget: Int = 0,
    @SerialName("food_progress") val foodProgress: Int = 0,
    @SerialName("science_target") val scienceTarget: Int = 0,
    @SerialName("science_progress") val scienceProgress: Int = 0,
    @SerialName("coins_target") val coinsTarget: Int = 0,
    @SerialName("coins_progress") val coinsProgress: Int = 0,
    @SerialName("completed_at") val completedAt: String? = null,
    @SerialName("my_contribution") val myContribution: Int = 0,
)

@Serializable
data class ContributeWonderRequest(
    val wood: Int = 0,
    val stone: Int = 0,
    val food: Int = 0,
    val science: Int = 0,
    val coins: Int = 0,
)

@Serializable
data class ContributeWonderResponse(
    val wonder: FactionWonderDto,
    val completed: Boolean = false,
    @SerialName("era_score_gained") val eraScoreGained: Int = 0,
    val player: PlayerProfile,
)

const val PASSIVE_COLLECT_CAP_HOURS = 72.0
const val COURIER_THRESHOLD_HOURS = 36.0

data class PassiveOutputPreview(
    val resources: Resources = Resources(),
    val coins: Int = 0,
    val elapsedHours: Double = 0.0,
    val fillPercent: Int = 0,
    val isOwner: Boolean = true,
    val isSoleOwner: Boolean = true,
    val mySharePercent: Double = 100.0,
    val myPayout: Resources = resources,
    val myPayoutCoins: Int = coins,
    val courierUnlocked: Boolean = true,
    val hoursUntilCourier: Double = 0.0,
) {
    val hasAny: Boolean
        get() = resources.food > 0 || resources.wood > 0 || resources.stone > 0 || resources.science > 0 || coins > 0

    val hasMyPayout: Boolean
        get() = myPayout.food > 0 || myPayout.wood > 0 || myPayout.stone > 0 || myPayout.science > 0 || myPayoutCoins > 0

    val canCollectNow: Boolean
        get() = hasAny && (isOwner || courierUnlocked)

    fun formatLabel(): String = formatOutputParts(resources, coins)

    fun formatMyPayoutLabel(): String = formatOutputParts(myPayout, myPayoutCoins)
}

private fun formatOutputParts(resources: Resources, coins: Int): String = buildList {
    if (resources.food > 0) add("${resources.food} Food")
    if (resources.wood > 0) add("${resources.wood} Wood")
    if (resources.stone > 0) add("${resources.stone} Stone")
    if (resources.science > 0) add("${resources.science} Science")
    if (coins > 0) add("$coins Coins")
}.joinToString(", ")

fun splitPassiveAmount(total: Int): Pair<Int, Int> {
    if (total <= 0) return 0 to 0
    if (total == 1) return 0 to 1
    val fee = kotlin.math.floor(total * 0.25).toInt().coerceAtLeast(1)
    return fee to (total - fee)
}

fun structureLevelMultiplier(level: Int): Double = when {
    level >= 3 -> 2.3
    level == 2 -> 1.6
    else -> 1.0
}

fun StructureDto.estimatePassiveOutput(
    nowEpochMs: Long = System.currentTimeMillis(),
    viewerPlayerId: String? = null,
): PassiveOutputPreview {
    if (status != "active" || kind !in setOf("workshop", "academy", "harbor")) {
        return PassiveOutputPreview()
    }
    val baseIso = lastProducedAt ?: completedAt ?: createdAt
    val baseMs = runCatching { java.time.Instant.parse(baseIso).toEpochMilli() }.getOrNull()
        ?: return PassiveOutputPreview()
    val elapsedHours = ((nowEpochMs - baseMs) / 3_600_000.0).coerceIn(0.0, PASSIVE_COLLECT_CAP_HOURS)
    val fillPercent = kotlin.math.floor((elapsedHours / PASSIVE_COLLECT_CAP_HOURS) * 100.0).toInt().coerceIn(0, 100)
    val mult = structureLevelMultiplier(level)
    val totalRes = when (kind) {
        "workshop" -> Resources(
            wood = kotlin.math.floor(elapsedHours * 1.5 * mult).toInt(),
            stone = kotlin.math.floor(elapsedHours * 1.0 * mult).toInt(),
        )
        "academy" -> Resources(
            science = kotlin.math.floor(elapsedHours * 0.8 * mult).toInt(),
        )
        "harbor" -> Resources(
            food = kotlin.math.floor(elapsedHours * 1.2 * mult).toInt(),
        )
        else -> Resources()
    }
    val totalCoins = if (kind == "harbor") kotlin.math.floor(elapsedHours * 0.4 * mult).toInt() else 0

    val isOwner = viewerPlayerId == null || myShareScore > 0.0 || builderId == viewerPlayerId
    val isSoleOwner = when {
        viewerPlayerId == null -> contributors.size <= 1
        contributors.isNotEmpty() -> contributors.size == 1 && contributors.first().playerId == viewerPlayerId
        else -> builderId == viewerPlayerId
    }
    val effectiveSharePct = when {
        isSoleOwner -> 100.0
        mySharePercent > 0.0 -> mySharePercent
        isOwner && contributors.isEmpty() -> 100.0
        else -> 0.0
    }
    val courierUnlocked = elapsedHours >= COURIER_THRESHOLD_HOURS
    val hoursUntilCourier = (COURIER_THRESHOLD_HOURS - elapsedHours).coerceAtLeast(0.0)

    fun myCut(total: Int): Int {
        if (total <= 0) return 0
        if (isSoleOwner) return total
        val (fee, ownerPool) = splitPassiveAmount(total)
        val ownerPart = if (isOwner && effectiveSharePct > 0.0) {
            kotlin.math.floor(ownerPool * (effectiveSharePct / 100.0)).toInt()
        } else {
            0
        }
        return fee + ownerPart
    }

    val myPayout = Resources(
        food = myCut(totalRes.food),
        wood = myCut(totalRes.wood),
        stone = myCut(totalRes.stone),
        science = myCut(totalRes.science),
    )
    val myPayoutCoins = myCut(totalCoins)

    return PassiveOutputPreview(
        resources = totalRes,
        coins = totalCoins,
        elapsedHours = elapsedHours,
        fillPercent = fillPercent,
        isOwner = isOwner,
        isSoleOwner = isSoleOwner,
        mySharePercent = effectiveSharePct,
        myPayout = myPayout,
        myPayoutCoins = myPayoutCoins,
        courierUnlocked = courierUnlocked,
        hoursUntilCourier = hoursUntilCourier,
    )
}

fun StructureDto.hasCollectibleOutput(
    nowEpochMs: Long = System.currentTimeMillis(),
    viewerPlayerId: String? = null,
): Boolean {
    if (status != "active") return false
    return when (kind) {
        "farm" -> storedFood >= 1.0
        "tavern" -> taxCoinsPending > 0 && (viewerPlayerId == null || stewardId == viewerPlayerId || (stewardId.isNullOrBlank() && builderId == viewerPlayerId))
        "workshop", "academy", "harbor" -> estimatePassiveOutput(nowEpochMs, viewerPlayerId).canCollectNow
        else -> false
    }
}
