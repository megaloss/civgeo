package nl.yurick.civ.data

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.Json
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import java.io.IOException
import java.util.concurrent.TimeUnit

class ApiException(
    val status: Int,
    val code: String,
    override val message: String,
) : IOException("$code ($status): $message")

class CivApiClient(
    private val http: OkHttpClient = OkHttpClient.Builder()
        .connectTimeout(12, TimeUnit.SECONDS)
        .readTimeout(15, TimeUnit.SECONDS)
        .build(),
) {
    private val json = Json {
        ignoreUnknownKeys = true
        encodeDefaults = true
    }

    private val jsonMediaType = "application/json; charset=utf-8".toMediaType()

    suspend fun fetchAppVersion(baseUrl: String): AppVersionDto =
        get(baseUrl, "/api/v1/app/version")

    suspend fun register(baseUrl: String, username: String, password: String, kin: String? = null): AuthResponse =
        post(baseUrl, "/api/v1/auth/register", AuthRequest(username, password, kin))

    suspend fun chooseKin(baseUrl: String, token: String, kin: String): PlayerProfile =
        post(baseUrl, "/api/v1/account/kin", ChooseKinRequest(kin), token)

    suspend fun login(baseUrl: String, username: String, password: String): AuthResponse =
        post(baseUrl, "/api/v1/auth/login", AuthRequest(username, password))

    suspend fun bootstrap(baseUrl: String, token: String): BootstrapResponse =
        get(baseUrl, "/api/v1/world/bootstrap", token)

    suspend fun updateLocation(baseUrl: String, token: String, req: LocationRequest): LocationResponse =
        post(baseUrl, "/api/v1/location", req, token)

    suspend fun claimFinding(baseUrl: String, token: String, findingId: String): ClaimFindingResponse =
        postEmpty(baseUrl, "/api/v1/findings/$findingId/claim", token)

    suspend fun harvestHex(baseUrl: String, token: String, h3Index: String): HarvestHexResponse =
        postEmpty(baseUrl, "/api/v1/hexes/$h3Index/harvest", token)

    suspend fun createStructure(baseUrl: String, token: String, h3Index: String, kind: String): StructureDto =
        post(baseUrl, "/api/v1/structures", CreateStructureRequest(h3Index, kind), token)

    suspend fun contributeStructure(
        baseUrl: String,
        token: String,
        structureId: String,
        resources: Resources,
    ): ContributeStructureResponse =
        post(baseUrl, "/api/v1/structures/$structureId/contribute", ContributeStructureRequest(resources), token)

    suspend fun harvestFarm(
        baseUrl: String,
        token: String,
        structureId: String,
    ): HarvestFarmResponse =
        postEmpty(baseUrl, "/api/v1/structures/$structureId/harvest", token)

    suspend fun depositFood(
        baseUrl: String,
        token: String,
        structureId: String,
        amount: Int,
    ): DepositFoodResponse =
        post(baseUrl, "/api/v1/structures/$structureId/deposit", DepositFoodRequest(amount), token)

    suspend fun getMarket(
        baseUrl: String,
        token: String,
        structureId: String,
    ): MarketDetailsResponse =
        get(baseUrl, "/api/v1/markets/$structureId", token)

    suspend fun createMarketListing(
        baseUrl: String,
        token: String,
        structureId: String,
        resource: String,
        qty: Int,
        priceCoins: Int,
    ): CreateMarketListingResponse =
        post(
            baseUrl,
            "/api/v1/markets/$structureId/listings",
            CreateMarketListingRequest(resource, qty, priceCoins),
            token,
        )

    suspend fun buyMarketListing(
        baseUrl: String,
        token: String,
        structureId: String,
        listingId: Long,
    ): BuyMarketListingResponse =
        postEmpty(baseUrl, "/api/v1/markets/$structureId/listings/$listingId/buy", token)

    suspend fun cancelMarketListing(
        baseUrl: String,
        token: String,
        structureId: String,
        listingId: Long,
    ): CancelMarketListingResponse =
        postEmpty(baseUrl, "/api/v1/markets/$structureId/listings/$listingId/cancel", token)

    suspend fun collectMarketTax(
        baseUrl: String,
        token: String,
        structureId: String,
    ): CollectTaxResponse =
        postEmpty(baseUrl, "/api/v1/markets/$structureId/collect-tax", token)

    suspend fun npcSell(
        baseUrl: String,
        token: String,
        structureId: String,
        resource: String,
        batches: Int = 1,
    ): NPCTradeResponse =
        post(baseUrl, "/api/v1/markets/$structureId/npc/sell", NPCTradeRequest(resource, batches), token)

    suspend fun npcBuy(
        baseUrl: String,
        token: String,
        structureId: String,
        resource: String,
        batches: Int = 1,
    ): NPCTradeResponse =
        post(baseUrl, "/api/v1/markets/$structureId/npc/buy", NPCTradeRequest(resource, batches), token)

    suspend fun buyMarketBoost(
        baseUrl: String,
        token: String,
        structureId: String,
        boostKind: String,
    ): BuyMarketBoostResponse =
        post(baseUrl, "/api/v1/markets/$structureId/boosts/buy", BuyMarketBoostRequest(boostKind), token)

    suspend fun claimMarketSpecial(
        baseUrl: String,
        token: String,
        structureId: String,
        offerId: String,
    ): ClaimMarketSpecialResponse =
        post(baseUrl, "/api/v1/markets/$structureId/specials/claim", ClaimMarketSpecialRequest(offerId), token)

    suspend fun createBuyOrder(
        baseUrl: String,
        token: String,
        structureId: String,
        resource: String,
        qty: Int,
        priceCoins: Int,
    ): BuyOrderResponse =
        post(baseUrl, "/api/v1/markets/$structureId/orders", CreateBuyOrderRequest(resource, qty, priceCoins), token)

    suspend fun fulfillBuyOrder(
        baseUrl: String,
        token: String,
        structureId: String,
        orderId: Long,
    ): BuyOrderResponse =
        postEmpty(baseUrl, "/api/v1/markets/$structureId/orders/$orderId/fulfill", token)

    suspend fun cancelBuyOrder(
        baseUrl: String,
        token: String,
        structureId: String,
        orderId: Long,
    ): BuyOrderResponse =
        postEmpty(baseUrl, "/api/v1/markets/$structureId/orders/$orderId/cancel", token)

    suspend fun placeHome(
        baseUrl: String,
        token: String,
        h3Index: String,
    ): StructureDto =
        post(baseUrl, "/api/v1/home/place", PlaceHomeRequest(h3Index), token)

    suspend fun cancelBlueprint(
        baseUrl: String,
        token: String,
        structureId: String,
    ): CancelBlueprintResponse =
        postEmpty(baseUrl, "/api/v1/structures/$structureId/cancel-blueprint", token)

    suspend fun demolishStructure(
        baseUrl: String,
        token: String,
        structureId: String,
    ): DemolishStructureResponse =
        postEmpty(baseUrl, "/api/v1/structures/$structureId/demolish", token)

    suspend fun putStructureForSale(
        baseUrl: String,
        token: String,
        structureId: String,
    ): StructureDto =
        postEmpty(baseUrl, "/api/v1/structures/$structureId/for-sale", token)

    suspend fun cancelStructureSale(
        baseUrl: String,
        token: String,
        structureId: String,
    ): StructureDto =
        postEmpty(baseUrl, "/api/v1/structures/$structureId/cancel-sale", token)

    suspend fun buyStructure(
        baseUrl: String,
        token: String,
        structureId: String,
    ): BuyStructureResponse =
        postEmpty(baseUrl, "/api/v1/structures/$structureId/buy-structure", token)

    suspend fun relocateStructure(
        baseUrl: String,
        token: String,
        structureId: String,
        newH3Index: String,
    ): RelocateStructureResponse =
        post(baseUrl, "/api/v1/structures/$structureId/relocate", RelocateStructureRequest(newH3Index), token)

    suspend fun upgradeHome(
        baseUrl: String,
        token: String,
    ): UpgradeHomeResponse =
        postEmpty(baseUrl, "/api/v1/home/upgrade", token)

    suspend fun slotRelic(
        baseUrl: String,
        token: String,
        slotIndex: Int,
        findingClaimId: String,
    ): SlotRelicResponse =
        post(baseUrl, "/api/v1/home/relics/slot", SlotRelicRequest(slotIndex, findingClaimId), token)

    suspend fun changePassword(
        baseUrl: String,
        token: String,
        currentPassword: String,
        newPassword: String,
    ): AuthResponse =
        post(baseUrl, "/api/v1/account/password", ChangePasswordRequest(currentPassword, newPassword), token)

    suspend fun recoverLocation(
        baseUrl: String,
        token: String,
        currentPassword: String,
    ): StatusResponse =
        post(baseUrl, "/api/v1/account/location-recovery", LocationRecoveryRequest(currentPassword), token)

    suspend fun resetProgress(
        baseUrl: String,
        token: String,
        resetStructures: Boolean,
    ): BootstrapResponse =
        post(baseUrl, "/api/v1/account/reset", ResetProgressRequest(resetStructures), token)

    private suspend inline fun <reified TResp> get(
        baseUrl: String,
        path: String,
        token: String? = null,
    ): TResp = execute(baseUrl, path, "GET", null, token)

    private suspend inline fun <reified TReq, reified TResp> post(
        baseUrl: String,
        path: String,
        body: TReq,
        token: String? = null,
    ): TResp = execute(baseUrl, path, "POST", json.encodeToString(body), token)

    suspend fun fetchSocialHub(baseUrl: String, token: String): SocialHubResponse =
        get(baseUrl, "/api/v1/social/hub", token)

    suspend fun claimWanderingSpawn(baseUrl: String, token: String, spawnId: String): ClaimWanderingResponse =
        postEmpty(baseUrl, "/api/v1/wandering/$spawnId/claim", token)

    suspend fun claimDailyContract(baseUrl: String, token: String, contractId: String): ClaimContractResponse =
        postEmpty(baseUrl, "/api/v1/contracts/$contractId/claim", token)

    suspend fun contributeWeeklyProject(
        baseUrl: String,
        token: String,
        wood: Int,
        stone: Int,
        food: Int,
    ): ContributeProjectResponse =
        post(baseUrl, "/api/v1/faction/project/contribute", ContributeProjectRequest(wood, stone, food), token)

    suspend fun startTrail(baseUrl: String, token: String): ExpeditionTrailDto =
        postEmpty(baseUrl, "/api/v1/trails/start", token)

    suspend fun cancelTrail(baseUrl: String, token: String): StatusResponse =
        postEmpty(baseUrl, "/api/v1/trails/cancel", token)

    suspend fun resolveStorm(baseUrl: String, token: String, stormId: String): ResolveStormResponse =
        postEmpty(baseUrl, "/api/v1/storms/$stormId/resolve", token)

    suspend fun fetchTechTree(baseUrl: String, token: String): TechTreeDto =
        get(baseUrl, "/api/v1/tech", token)

    suspend fun researchTech(baseUrl: String, token: String, techId: String): ResearchTechResponse =
        postEmpty(baseUrl, "/api/v1/tech/$techId/research", token)

    suspend fun cancelTechResearch(baseUrl: String, token: String): ResearchTechResponse =
        postEmpty(baseUrl, "/api/v1/tech/cancel", token)

    suspend fun upgradeStructure(baseUrl: String, token: String, structureId: String): UpgradeStructureResponse =
        postEmpty(baseUrl, "/api/v1/structures/$structureId/upgrade/start", token)

    suspend fun contributeStructureUpgrade(
        baseUrl: String,
        token: String,
        structureId: String,
        resources: Resources,
        coins: Int,
    ): ContributeUpgradeResponse =
        post(baseUrl, "/api/v1/structures/$structureId/upgrade/contribute", ContributeUpgradeRequest(resources, coins), token)

    suspend fun cancelStructureUpgrade(baseUrl: String, token: String, structureId: String): UpgradeStructureResponse =
        postEmpty(baseUrl, "/api/v1/structures/$structureId/upgrade/cancel", token)

    suspend fun collectStructure(baseUrl: String, token: String, structureId: String): CollectStructureResponse =
        postEmpty(baseUrl, "/api/v1/structures/$structureId/collect", token)

    suspend fun setAutopilot(baseUrl: String, token: String, enabled: Boolean): PlayerProfile =
        post(baseUrl, "/api/v1/account/autopilot", SetAutopilotRequest(enabled), token)

    suspend fun depositWarehouse(
        baseUrl: String,
        token: String,
        structureId: String,
        resources: Resources,
    ): WarehouseTransferResponse =
        post(baseUrl, "/api/v1/structures/$structureId/warehouse/deposit", WarehouseTransferRequest(resources), token)

    suspend fun withdrawWarehouse(
        baseUrl: String,
        token: String,
        structureId: String,
        resources: Resources,
    ): WarehouseTransferResponse =
        post(baseUrl, "/api/v1/structures/$structureId/warehouse/withdraw", WarehouseTransferRequest(resources), token)

    suspend fun refuelPowerPlant(
        baseUrl: String,
        token: String,
        structureId: String,
        wood: Int,
        coal: Int,
    ): RefuelPowerPlantResponse =
        post(baseUrl, "/api/v1/structures/$structureId/power/refuel", RefuelPowerPlantRequest(wood, coal), token)

    suspend fun browseMarkets(baseUrl: String, token: String): List<RemoteMarketListingDto> =
        get(baseUrl, "/api/v1/markets/browse", token)

    suspend fun startHarvestFestival(baseUrl: String, token: String): HarvestFestivalResponse =
        postEmpty(baseUrl, "/api/v1/faction/festival", token)

    suspend fun synthesizeRelic(baseUrl: String, token: String): SynthesizeRelicResponse =
        postEmpty(baseUrl, "/api/v1/tech/synthesize-relic", token)

    suspend fun fetchWonders(baseUrl: String, token: String): List<FactionWonderDto> =
        get(baseUrl, "/api/v1/wonders", token)

    suspend fun contributeWonder(
        baseUrl: String,
        token: String,
        slug: String,
        req: ContributeWonderRequest,
    ): ContributeWonderResponse =
        post(baseUrl, "/api/v1/wonders/$slug/contribute", req, token)

    suspend fun submitFeedback(
        baseUrl: String,
        token: String,
        req: FeedbackRequest,
    ): FeedbackResponse =
        post(baseUrl, "/api/v1/feedback", req, token)

    private suspend inline fun <reified TResp> postEmpty(
        baseUrl: String,
        path: String,
        token: String? = null,
    ): TResp = execute(baseUrl, path, "POST", "{}", token)

    private suspend inline fun <reified TResp> execute(
        baseUrl: String,
        path: String,
        method: String,
        jsonBody: String?,
        token: String?,
    ): TResp = withContext(Dispatchers.IO) {
        val cleanBase = baseUrl.trim().trimEnd('/')
        val builder = Request.Builder().url("$cleanBase$path")
        if (token != null) {
            builder.header("Authorization", "Bearer $token")
        }
        if (method == "POST") {
            builder.post((jsonBody ?: "{}").toRequestBody(jsonMediaType))
        } else {
            builder.get()
        }

        http.newCall(builder.build()).execute().use { resp ->
            val raw = resp.body?.string().orEmpty()
            if (!resp.isSuccessful) {
                val parsed = runCatching { json.decodeFromString<ApiErrorEnvelope>(raw) }.getOrNull()
                if (parsed != null) {
                    throw ApiException(resp.code, parsed.error.code, parsed.error.message)
                }
                throw ApiException(resp.code, "http_${resp.code}", raw.ifBlank { "HTTP ${resp.code}" })
            }
            json.decodeFromString<TResp>(raw)
        }
    }
}
