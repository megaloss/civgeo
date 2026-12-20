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
    val science: Int = 0,
) {
    fun clampToRemaining(cost: Resources, progress: Resources): Resources = Resources(
        food = minOf(food, (cost.food - progress.food).coerceAtLeast(0)),
        wood = minOf(wood, (cost.wood - progress.wood).coerceAtLeast(0)),
        stone = minOf(stone, (cost.stone - progress.stone).coerceAtLeast(0)),
        science = minOf(science, (cost.science - progress.science).coerceAtLeast(0)),
    )

    fun hasPositive(): Boolean = food > 0 || wood > 0 || stone > 0 || science > 0

    fun canAfford(cost: Resources): Boolean =
        food >= cost.food && wood >= cost.wood && stone >= cost.stone && science >= cost.science
}

@Serializable
data class LatLngDto(
    val lat: Double,
    val lon: Double,
)

@Serializable
data class RegionDto(
    val id: String,
    val name: String,
    @SerialName("min_lat") val minLat: Double,
    @SerialName("max_lat") val maxLat: Double,
    @SerialName("min_lon") val minLon: Double,
    @SerialName("max_lon") val maxLon: Double,
    @SerialName("h3_resolution") val h3Resolution: Int = 10,
)

@Serializable
data class PlayerProfile(
    val id: String,
    val username: String,
    @SerialName("faction_id") val factionId: String,
    @SerialName("faction_name") val factionName: String,
    val resources: Resources,
    val coins: Int = 0,
    @SerialName("era_score") val eraScore: Int,
    @SerialName("walked_meters") val walkedMeters: Double = 0.0,
    @SerialName("home_structure_id") val homeStructureId: String? = null,
    @SerialName("home_level") val homeLevel: Int = 0,
    @SerialName("beacon_buff_expires_at") val beaconBuffExpiresAt: String? = null,
    @SerialName("last_h3") val lastH3: String? = null,
    @SerialName("last_lat") val lastLat: Double? = null,
    @SerialName("last_lon") val lastLon: Double? = null,
) {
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
    @SerialName("parent_h3") val parentH3: String,
    @SerialName("region_id") val regionId: String,
    @SerialName("terrain_type") val terrainType: String,
    @SerialName("base_yields") val baseYields: Resources,
    @SerialName("resource_node") val resourceNode: String? = null,
    @SerialName("owner_faction_id") val ownerFactionId: String? = null,
    @SerialName("first_discovered_by") val firstDiscoveredBy: String? = null,
    val visibility: String = "active",
    @SerialName("in_territory") val inTerritory: Boolean = false,
    @SerialName("is_frontier") val isFrontier: Boolean = false,
    @SerialName("is_commercial") val isCommercial: Boolean = false,
    @SerialName("market_commercial_ok") val marketCommercialOk: Boolean = false,
    @SerialName("market_spacing_blocked") val marketSpacingBlocked: Boolean = false,
    @SerialName("next_harvest_at") val nextHarvestAt: String? = null,
    val center: LatLngDto,
    val boundary: List<LatLngDto> = emptyList(),
) {
    fun remainingCooldownMinutes(nowEpochMs: Long = System.currentTimeMillis()): Long {
        val raw = nextHarvestAt ?: return 0L
        val targetMs = runCatching { java.time.Instant.parse(raw).toEpochMilli() }.getOrNull() ?: return 0L
        val diffMs = targetMs - nowEpochMs
        if (diffMs <= 0L) return 0L
        return (diffMs + 59_999L) / 60_000L
    }

    fun isHarvestOnCooldown(nowEpochMs: Long = System.currentTimeMillis()): Boolean =
        remainingCooldownMinutes(nowEpochMs) > 0L

    val isHarvestable: Boolean get() = !resourceNode.isNullOrBlank()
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
    @SerialName("can_swap_at") val canSwapAt: String,
) {
    fun remainingSwapCooldownMinutes(nowEpochMs: Long = System.currentTimeMillis()): Long {
        val targetMs = runCatching { java.time.Instant.parse(canSwapAt).toEpochMilli() }.getOrNull() ?: return 0L
        val diffMs = targetMs - nowEpochMs
        if (diffMs <= 0L) return 0L
        return (diffMs + 59_999L) / 60_000L
    }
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
    @SerialName("next_relic_count") val nextRelicCount: Int = 0,
    @SerialName("next_min_rare_relics") val nextMinRareRelics: Int = 0,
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
)

@Serializable
data class RegionEventDto(
    val seq: Long,
    @SerialName("parent_h3") val parentH3: String,
    @SerialName("event_type") val eventType: String,
    val payload: JsonObject? = null,
    @SerialName("created_at") val createdAt: String,
)

@Serializable
data class AuthRequest(
    val username: String,
    val password: String,
)

@Serializable
data class AuthResponse(
    val token: String,
    val player: PlayerProfile,
)

@Serializable
data class BootstrapResponse(
    val regions: List<RegionDto>,
    val player: PlayerProfile,
    @SerialName("in_range_h3") val inRangeH3: List<String> = emptyList(),
    @SerialName("home_place_h3") val homePlaceH3: List<String> = emptyList(),
    @SerialName("discovered_hexes") val discoveredHexes: List<HexDto>,
    val findings: List<FindingDto>,
    @SerialName("claimed_rare_relics") val claimedRareRelics: List<ClaimedRareRelicDto> = emptyList(),
    val structures: List<StructureDto>,
    val territory: TerritoryDto = TerritoryDto(),
    @SerialName("faction_economy") val factionEconomy: FactionEconomyDto? = null,
    @SerialName("available_relics") val availableRelics: List<RelicItemDto> = emptyList(),
    @SerialName("slotted_relics") val slottedRelics: List<SlottedRelicDto> = emptyList(),
    @SerialName("collected_relics") val collectedRelics: List<CollectedRelicDto> = emptyList(),
    @SerialName("home_tier") val homeTier: HomeTierInfoDto? = null,
    @SerialName("latest_seq") val latestSeq: Long,
)

@Serializable
data class LocationRequest(
    val lat: Double,
    val lon: Double,
    @SerialName("accuracy_m") val accuracyM: Float,
    @SerialName("since_seq") val sinceSeq: Long,
    val simulated: Boolean = false,
)

@Serializable
data class LocationResponse(
    val player: PlayerProfile,
    @SerialName("current_h3") val currentH3: String,
    @SerialName("in_range_h3") val inRangeH3: List<String> = emptyList(),
    @SerialName("home_place_h3") val homePlaceH3: List<String> = emptyList(),
    @SerialName("newly_discovered_h3") val newlyDiscoveredH3: List<String>,
    @SerialName("distance_gained_m") val distanceGainedM: Double = 0.0,
    @SerialName("milestones_unlocked") val milestonesUnlocked: List<String> = emptyList(),
    @SerialName("coins_gained") val coinsGained: Int = 0,
    @SerialName("beacon_activated") val beaconActivated: Boolean = false,
    val hexes: List<HexDto>,
    val findings: List<FindingDto>,
    val structures: List<StructureDto>,
    val territory: TerritoryDto = TerritoryDto(),
    @SerialName("faction_economy") val factionEconomy: FactionEconomyDto? = null,
    @SerialName("nearby_players") val nearbyPlayers: List<NearbyPlayerDto>,
    val events: List<RegionEventDto>,
    @SerialName("latest_seq") val latestSeq: Long,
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
    val structure: StructureDto,
    val applied: Resources,
    val completed: Boolean,
    @SerialName("coins_gained") val coinsGained: Int = 0,
    val player: PlayerProfile,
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
    @SerialName("steward_username") val stewardUsername: String? = null,
    @SerialName("is_steward") val isSteward: Boolean = false,
    @SerialName("tax_coins_pending") val taxCoinsPending: Int = 0,
    @SerialName("market_tax_pct") val marketTaxPct: Double = 0.10,
    @SerialName("listing_ttl_hours") val listingTtlHours: Int = 72,
    @SerialName("npc_sell_rate") val npcSellRate: Int = 8,
    @SerialName("npc_buy_rate") val npcBuyRate: Int = 15,
    @SerialName("npc_daily_till_cap") val npcDailyTillCap: Int = 60,
    @SerialName("npc_till_remaining") val npcTillRemaining: Int = 0,
    val listings: List<MarketListingDto> = emptyList(),
)

@Serializable
data class CreateMarketListingRequest(
    val resource: String,
    val qty: Int,
    @SerialName("price_coins") val priceCoins: Int,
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
data class StatusResponse(
    val status: String,
)

@Serializable
data class ResetProgressRequest(
    @SerialName("reset_structures") val resetStructures: Boolean = true,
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
        "market" to Spec("market", "Market", Resources(wood = 50, stone = 40), visionRadius = 2, buildRadius = 4, coinCost = 50),
        "watchtower" to Spec("watchtower", "Watchtower", Resources(wood = 30, stone = 15), visionRadius = 2, buildRadius = 8),
        "outpost" to Spec("outpost", "Outpost", Resources(food = 30, wood = 50, stone = 40), visionRadius = 3, buildRadius = 12),
        "monument" to Spec("monument", "Monument", Resources(food = 40, wood = 60, stone = 80), visionRadius = 2, buildRadius = 25),
    )

    val costs: Map<String, Resources> = specs.mapValues { it.value.cost }

    fun buildRadiusFor(kind: String?): Int = specs[kind]?.buildRadius ?: 0
}
