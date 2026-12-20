package nl.yurick.civ.ui

import android.app.Application
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.jsonPrimitive
import nl.yurick.civ.BuildConfig
import nl.yurick.civ.data.ApiException
import nl.yurick.civ.data.AppVersionDto
import nl.yurick.civ.data.CivApiClient
import nl.yurick.civ.data.ClaimFindingResponse
import nl.yurick.civ.data.ClaimedRareRelicDto
import nl.yurick.civ.data.CollectedRelicDto
import nl.yurick.civ.data.FactionEconomyDto
import nl.yurick.civ.data.FindingDto
import nl.yurick.civ.data.GameSettings
import nl.yurick.civ.data.HexDto
import nl.yurick.civ.data.HomeTierInfoDto
import nl.yurick.civ.data.LocationRequest
import nl.yurick.civ.data.LocationResponse
import nl.yurick.civ.data.MarketDetailsResponse
import nl.yurick.civ.data.NearbyPlayerDto
import nl.yurick.civ.data.PlayerProfile
import nl.yurick.civ.data.RegionDto
import nl.yurick.civ.data.RelicItemDto
import nl.yurick.civ.data.SessionStore
import nl.yurick.civ.data.SlottedRelicDto
import nl.yurick.civ.data.StructureDto
import nl.yurick.civ.data.TerritoryDto
import nl.yurick.civ.location.AlertNotifier
import nl.yurick.civ.location.ExplorationBus
import nl.yurick.civ.location.ExplorationForegroundService

sealed interface SelectedSheet {
    data class Finding(val finding: FindingDto) : SelectedSheet
    data class Structure(val structure: StructureDto) : SelectedSheet
    data class Hex(val hex: HexDto) : SelectedSheet
}

data class GameUiState(
    val serverUrl: String = "",
    val token: String? = null,
    val isAuthBusy: Boolean = false,
    val authError: String? = null,
    val isSyncing: Boolean = false,
    val player: PlayerProfile? = null,
    val regions: List<RegionDto> = emptyList(),
    val inRangeH3: Set<String> = emptySet(),
    val homePlaceH3: Set<String> = emptySet(),
    val relocatingStructureId: String? = null,
    val hexesById: Map<String, HexDto> = emptyMap(),
    val findingsById: Map<String, FindingDto> = emptyMap(),
    val structuresById: Map<String, StructureDto> = emptyMap(),
    val territory: TerritoryDto = TerritoryDto(),
    val factionEconomy: FactionEconomyDto? = null,
    val availableRelics: List<RelicItemDto> = emptyList(),
    val slottedRelics: List<SlottedRelicDto> = emptyList(),
    val collectedRelics: List<CollectedRelicDto> = emptyList(),
    val claimedRareRelics: List<ClaimedRareRelicDto> = emptyList(),
    val homeTier: HomeTierInfoDto? = null,
    val marketDetails: MarketDetailsResponse? = null,
    val isMarketLoading: Boolean = false,
    val marketError: String? = null,
    val pendingClaimCelebration: ClaimFindingResponse? = null,
    val nearbyPlayers: List<NearbyPlayerDto> = emptyList(),
    val currentH3: String? = null,
    val currentLat: Double? = null,
    val currentLon: Double? = null,
    val cameraLat: Double? = null,
    val cameraLon: Double? = null,
    val cameraZoom: Double = 15.8,
    val cameraTilt: Double = 35.0,
    val cameraBearing: Double = 0.0,
    val hasCenteredOnBootstrap: Boolean = false,
    val hasCenteredOnLiveGps: Boolean = false,
    val headingDeg: Float = 0f,
    val latestSeq: Long = 0L,
    val tileRefreshNonce: Int = 0,
    val settings: GameSettings = GameSettings(),
    val showSettings: Boolean = false,
    val isSettingsBusy: Boolean = false,
    val settingsFeedback: String? = null,
    val isBackgroundRunning: Boolean = false,
    val availableUpdate: AppVersionDto? = null,
    val previewBuildKind: String? = null,
    val selectedSheet: SelectedSheet? = null,
    val bannerMessage: String? = null,
) {
    val isLoggedIn: Boolean get() = !token.isNullOrBlank()
}

class GameViewModel(application: Application) : AndroidViewModel(application) {
    private val sessionStore = SessionStore(application)
    private val api = CivApiClient()
    private val alertedFindingIds = mutableSetOf<String>()

    private val _state = MutableStateFlow(loadInitialState())
    val state: StateFlow<GameUiState> = _state.asStateFlow()

    init {
        viewModelScope.launch {
            ExplorationBus.events.collect { sync ->
                _state.update { prev ->
                    applyLocationSync(prev, sync.lat, sync.lon, sync.response)
                }
                if (sync.response.events.any { it.eventType == "FrontierExpanded" }) {
                    refreshBootstrap()
                }
            }
        }
        viewModelScope.launch {
            ExplorationBus.isServiceRunning.collect { running ->
                val latestSettings = sessionStore.loadSettings()
                _state.update { it.copy(isBackgroundRunning = running, settings = latestSettings) }
            }
        }
        checkForAppUpdate(userInitiated = false)
        if (_state.value.isLoggedIn) {
            refreshBootstrap()
        }
    }

    fun checkForAppUpdate(userInitiated: Boolean = false) {
        val url = _state.value.serverUrl
        if (url.isBlank()) return
        viewModelScope.launch {
            try {
                val remote = api.fetchAppVersion(url)
                if (remote.isNewerThan(BuildConfig.VERSION_CODE)) {
                    _state.update {
                        it.copy(
                            availableUpdate = remote,
                            settingsFeedback = if (userInitiated) null else it.settingsFeedback,
                        )
                    }
                } else {
                    _state.update {
                        it.copy(
                            availableUpdate = null,
                            settingsFeedback = if (userInitiated) {
                                "You're on the latest version (v${BuildConfig.VERSION_NAME})."
                            } else {
                                it.settingsFeedback
                            },
                        )
                    }
                }
            } catch (err: Exception) {
                if (userInitiated) {
                    _state.update { it.copy(settingsFeedback = formatError(err)) }
                }
            }
        }
    }

    fun dismissUpdateDialog() {
        _state.update { it.copy(availableUpdate = null) }
    }

    private fun loadInitialState(): GameUiState {
        val stored = sessionStore.load()
        return GameUiState(
            serverUrl = stored.serverUrl,
            token = stored.token,
            settings = sessionStore.loadSettings(),
        )
    }

    fun authenticate(serverUrl: String, username: String, password: String, isRegister: Boolean) {
        val cleanUrl = serverUrl.trim().trimEnd('/')
        if (cleanUrl.isBlank() || username.isBlank() || password.isBlank()) {
            _state.update { it.copy(authError = "Server URL, username, and password are required") }
            return
        }

        viewModelScope.launch {
            _state.update { it.copy(isAuthBusy = true, authError = null) }
            try {
                val res = if (isRegister) {
                    api.register(cleanUrl, username.trim(), password)
                } else {
                    api.login(cleanUrl, username.trim(), password)
                }
                sessionStore.saveAuth(cleanUrl, res.token, res.player.username)
                _state.update {
                    it.copy(
                        serverUrl = cleanUrl,
                        token = res.token,
                        player = res.player,
                        isAuthBusy = false,
                        authError = null,
                    )
                }
                refreshBootstrap()
            } catch (err: Exception) {
                _state.update {
                    it.copy(
                        isAuthBusy = false,
                        authError = formatError(err),
                    )
                }
            }
        }
    }

    fun logout() {
        ExplorationForegroundService.stop(getApplication())
        alertedFindingIds.clear()
        sessionStore.clearAuth()
        _state.update {
            GameUiState(
                serverUrl = it.serverUrl,
                settings = sessionStore.loadSettings(),
            )
        }
    }

    fun refreshBootstrap() {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val boot = api.bootstrap(url, token)
                _state.update { prev ->
                    val hexMap = boot.discoveredHexes.associateBy { it.h3Index }
                    val activeFindings = boot.findings
                        .filter { hexMap[it.h3Index]?.visibility == "active" }
                        .associateBy { it.id }
                    val updatedStructs = boot.structures.associateBy { it.id }
                    val refreshedSheet = (prev.selectedSheet as? SelectedSheet.Structure)?.let { s ->
                        updatedStructs[s.structure.id]?.let { SelectedSheet.Structure(it) }
                    } ?: prev.selectedSheet
                    prev.copy(
                        isSyncing = false,
                        player = boot.player,
                        regions = boot.regions,
                        inRangeH3 = boot.inRangeH3.toSet(),
                        homePlaceH3 = boot.homePlaceH3.toSet(),
                        hexesById = hexMap,
                        findingsById = activeFindings,
                        claimedRareRelics = boot.claimedRareRelics,
                        structuresById = updatedStructs,
                        territory = boot.territory,
                        factionEconomy = boot.factionEconomy,
                        availableRelics = boot.availableRelics,
                        slottedRelics = boot.slottedRelics,
                        collectedRelics = boot.collectedRelics,
                        homeTier = boot.homeTier,
                        selectedSheet = refreshedSheet,
                        currentH3 = boot.player.lastH3 ?: prev.currentH3,
                        currentLat = boot.player.lastLat ?: prev.currentLat,
                        currentLon = boot.player.lastLon ?: prev.currentLon,
                        latestSeq = maxOf(prev.latestSeq, boot.latestSeq),
                    )
                }
            } catch (err: ApiException) {
                if (err.status == 401) {
                    logout()
                    _state.update { it.copy(authError = "Session expired, please sign in again") }
                } else {
                    _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
                }
            } catch (err: Exception) {
                _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
            }
        }
    }

    fun updateHeading(deg: Float) {
        _state.update { it.copy(headingDeg = deg) }
    }

    fun updateCameraPosition(
        lat: Double,
        lon: Double,
        zoom: Double,
        tilt: Double,
        bearing: Double,
    ) {
        _state.update {
            it.copy(
                cameraLat = lat,
                cameraLon = lon,
                cameraZoom = zoom,
                cameraTilt = tilt,
                cameraBearing = bearing,
            )
        }
    }

    fun markCenteredOnBootstrap() {
        _state.update { it.copy(hasCenteredOnBootstrap = true) }
    }

    fun markCenteredOnLiveGps() {
        _state.update { it.copy(hasCenteredOnLiveGps = true, hasCenteredOnBootstrap = true) }
    }

    fun reportLocation(lat: Double, lon: Double, accuracyM: Float, simulated: Boolean = false) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        val sinceSeq = _state.value.latestSeq
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true, currentLat = lat, currentLon = lon) }
            try {
                val res = api.updateLocation(
                    url,
                    token,
                    LocationRequest(
                        lat = lat,
                        lon = lon,
                        accuracyM = accuracyM,
                        sinceSeq = sinceSeq,
                        simulated = simulated,
                    ),
                )
                val curSettings = _state.value.settings
                val visibleHexIds = res.hexes.map { it.h3Index }.toSet()
                var alertedAny = false
                for (f in res.findings) {
                    if (f.h3Index in visibleHexIds &&
                        alertedFindingIds.add(f.id) &&
                        AlertNotifier.shouldAlertFinding(f.kind, curSettings)
                    ) {
                        alertedAny = true
                    }
                }
                if (alertedAny || (res.milestonesUnlocked.isNotEmpty() && curSettings.alertMilestones)) {
                    AlertNotifier.triggerVibration(getApplication(), curSettings)
                }
                _state.update { prev ->
                    applyLocationSync(prev, lat, lon, res)
                }
                if (res.events.any { it.eventType == "FrontierExpanded" }) {
                    refreshBootstrap()
                }
            } catch (err: Exception) {
                _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
            }
        }
    }

    private fun applyLocationSync(
        prev: GameUiState,
        lat: Double,
        lon: Double,
        res: LocationResponse,
    ): GameUiState {
        val mergedHexes = prev.hexesById.toMutableMap().apply {
            for (h in res.hexes) put(h.h3Index, h)
        }
        val visibleHexIds = res.hexes.map { it.h3Index }.toSet()
        val mergedFindings = prev.findingsById.toMutableMap().apply {
            entries.removeAll { (_, f) ->
                f.h3Index in visibleHexIds || mergedHexes[f.h3Index]?.visibility != "active"
            }
            for (f in res.findings) {
                if (mergedHexes[f.h3Index]?.visibility == "active") {
                    put(f.id, f)
                }
            }
        }
        val mergedStructures = prev.structuresById.toMutableMap().apply {
            for (s in res.structures) put(s.id, s)
        }
        val expandedEv = res.events.lastOrNull { it.eventType == "FrontierExpanded" }
        val chartingEv = res.events.lastOrNull { it.eventType == "FrontierChartingStarted" }
        val expandedDir = expandedEv?.payload?.get("direction")?.jsonPrimitive?.contentOrNull?.takeIf { it.isNotBlank() }
        val chartingDir = chartingEv?.payload?.get("direction")?.jsonPrimitive?.contentOrNull?.takeIf { it.isNotBlank() }
        val banner = when {
            expandedEv != null ->
                if (expandedDir != null) "New lands charted to the $expandedDir! (+50 Era Score)"
                else "New lands charted beyond the frontier! (+50 Era Score)"
            res.milestonesUnlocked.contains("expedition_2km") ->
                if (res.coinsGained > 0) "Expedition 2 km milestone! (+10 Science, +20 Era, +${res.coinsGained} Coins)"
                else "Expedition 2 km milestone! (+10 Science, +20 Era Score)"
            res.milestonesUnlocked.contains("supply_cart_500m") ->
                "Supply Cart arrived! (+5 Food, +5 Wood, +3 Stone)"
            res.beaconActivated ->
                "Wayfarer's Beacon! Shroud refreshed & +10% Era Score for 30m"
            chartingEv != null ->
                if (chartingDir != null) "Charting new lands to the $chartingDir..."
                else "Charting new lands beyond the frontier..."
            res.newlyDiscoveredH3.isNotEmpty() ->
                "Explored ${res.newlyDiscoveredH3.size} new hex(es)!"
            res.events.isNotEmpty() ->
                "${res.events.last().eventType} nearby"
            else -> prev.bannerMessage
        }
        return prev.copy(
            isSyncing = false,
            player = res.player,
            currentH3 = res.currentH3,
            currentLat = lat,
            currentLon = lon,
            inRangeH3 = res.inRangeH3.ifEmpty { visibleHexIds }.toSet(),
            homePlaceH3 = res.homePlaceH3.toSet(),
            hexesById = mergedHexes,
            findingsById = mergedFindings,
            structuresById = mergedStructures,
            territory = res.territory,
            factionEconomy = res.factionEconomy ?: prev.factionEconomy,
            nearbyPlayers = res.nearbyPlayers,
            latestSeq = maxOf(prev.latestSeq, res.latestSeq),
            tileRefreshNonce = if (expandedEv != null) prev.tileRefreshNonce + 1 else prev.tileRefreshNonce,
            bannerMessage = banner,
        )
    }

    fun harvestHex(h3Index: String) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val res = api.harvestHex(url, token, h3Index)
                _state.update { prev ->
                    val updatedHex = prev.hexesById[h3Index]?.copy(nextHarvestAt = res.nextHarvestAt)
                    val updatedMap = if (updatedHex != null) {
                        prev.hexesById + (h3Index to updatedHex)
                    } else {
                        prev.hexesById
                    }
                    prev.copy(
                        isSyncing = false,
                        player = res.player,
                        hexesById = updatedMap,
                        selectedSheet = null,
                        bannerMessage = res.outcomeMessage?.takeIf { it.isNotBlank() }
                            ?: "Harvested ${res.terrainType} hex! (+${res.eraScoreGained} Era Score)",
                    )
                }
            } catch (err: Exception) {
                _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
            }
        }
    }

    fun claimFinding(findingId: String) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val res = api.claimFinding(url, token, findingId)
                _state.update { prev ->
                    prev.copy(
                        isSyncing = false,
                        player = res.player,
                        findingsById = prev.findingsById - findingId,
                        selectedSheet = null,
                        pendingClaimCelebration = res,
                        bannerMessage = "Claimed ${res.relicTitle.ifBlank { res.title }}! (+${res.eraScoreGained} Era Score)",
                    )
                }
                refreshBootstrap()
            } catch (err: ApiException) {
                _state.update { prev ->
                    val cleanedFindings = if (err.code == "already_claimed") {
                        prev.findingsById - findingId
                    } else {
                        prev.findingsById
                    }
                    prev.copy(
                        isSyncing = false,
                        findingsById = cleanedFindings,
                        selectedSheet = if (err.code == "already_claimed") null else prev.selectedSheet,
                        bannerMessage = formatError(err),
                    )
                }
            } catch (err: Exception) {
                _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
            }
        }
    }

    fun createStructure(h3Index: String, kind: String) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val created = api.createStructure(url, token, h3Index, kind)
                _state.update { prev ->
                    val msg = when {
                        created.kind == "hut" && created.status == "active" ->
                            "Home Hut built! 5-hex vision & 8-hex territory unlocked."
                        created.kind == "market" && created.status == "active" ->
                            "Market chartered! P2P Listings & Town Vendor are now open."
                        else ->
                            "Started ${created.kind}! Contribute resources to finish it."
                    }
                    prev.copy(
                        isSyncing = false,
                        structuresById = prev.structuresById + (created.id to created),
                        previewBuildKind = null,
                        selectedSheet = SelectedSheet.Structure(created),
                        bannerMessage = msg,
                    )
                }
                if (created.status == "active") {
                    refreshBootstrap()
                    if (created.kind == "market") {
                        loadMarket(created.id)
                    }
                }
            } catch (err: Exception) {
                _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
            }
        }
    }

    fun contributeToStructure(structureId: String) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        val st = _state.value.structuresById[structureId] ?: return
        val player = _state.value.player ?: return
        val offer = player.resources.clampToRemaining(st.cost, st.progress)
        if (!offer.hasPositive()) {
            _state.update { it.copy(bannerMessage = "No matching resources available to contribute") }
            return
        }

        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val res = api.contributeStructure(url, token, structureId, offer)
                _state.update { prev ->
                    val msg = if (res.completed) {
                        val coinPart = if (res.coinsGained > 0) ", +${res.coinsGained} Coins" else ""
                        "${res.structure.kind.replaceFirstChar { it.uppercase() }} completed! (+25 Era$coinPart)"
                    } else {
                        "Contributed resources to ${res.structure.kind}"
                    }
                    prev.copy(
                        isSyncing = false,
                        player = res.player,
                        structuresById = prev.structuresById + (res.structure.id to res.structure),
                        selectedSheet = SelectedSheet.Structure(res.structure),
                        bannerMessage = msg,
                    )
                }
                if (res.completed) {
                    refreshBootstrap()
                }
            } catch (err: Exception) {
                _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
            }
        }
    }

    fun harvestFarm(structureId: String) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val res = api.harvestFarm(url, token, structureId)
                val bonusTag = buildString {
                    if (res.stewardBonusApplied) append(" (+20% Steward Bonus!)")
                    if (res.relicBonusApplied) append(" (+Relic Buff!)")
                }
                _state.update { prev ->
                    prev.copy(
                        isSyncing = false,
                        player = res.player,
                        structuresById = prev.structuresById + (res.structure.id to res.structure),
                        selectedSheet = SelectedSheet.Structure(res.structure),
                        bannerMessage = "Harvested +${res.foodHarvested} Food from Polder Farm!$bonusTag",
                    )
                }
            } catch (err: Exception) {
                _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
            }
        }
    }

    fun depositFood(structureId: String, amount: Int) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val res = api.depositFood(url, token, structureId, amount)
                val depositMsg = when {
                    res.coinsGained > 0 ->
                        "Deposited ${res.foodDeposited} Food! (+${res.eraScoreGained} Era, +${res.coinsGained} Coins)"
                    res.coinTaperExhausted ->
                        "Deposited ${res.foodDeposited} Food (+${res.eraScoreGained} Era). The Granary is well-stocked today—extra Food still earns Era & Stewardship."
                    else ->
                        "Deposited ${res.foodDeposited} Food to Granary! (+${res.eraScoreGained} Era Score)"
                }
                _state.update { prev ->
                    prev.copy(
                        isSyncing = false,
                        player = res.player,
                        factionEconomy = res.factionEconomy,
                        bannerMessage = depositMsg,
                    )
                }
                refreshBootstrap()
            } catch (err: Exception) {
                _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
            }
        }
    }

    fun upgradeHome() {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val res = api.upgradeHome(url, token)
                _state.update { prev ->
                    prev.copy(
                        isSyncing = false,
                        player = res.player,
                        structuresById = prev.structuresById + (res.homeStructure.id to res.homeStructure),
                        availableRelics = res.availableRelics,
                        homeTier = res.homeTier,
                        selectedSheet = SelectedSheet.Structure(res.homeStructure),
                        bannerMessage = "Upgraded Home to Lv.${res.homeTier.level} ${res.homeTier.title}! (+${res.eraScoreGained} Era Score)",
                    )
                }
                refreshBootstrap()
            } catch (err: Exception) {
                _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
            }
        }
    }

    fun slotRelic(slotIndex: Int, findingClaimId: String) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val res = api.slotRelic(url, token, slotIndex, findingClaimId)
                _state.update { prev ->
                    prev.copy(
                        isSyncing = false,
                        player = res.player,
                        slottedRelics = res.slottedRelics,
                        availableRelics = res.availableRelics,
                        bannerMessage = "Mounted Relic into Display Slot #$slotIndex!",
                    )
                }
                refreshBootstrap()
            } catch (err: Exception) {
                _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
            }
        }
    }

    fun toggleHeadingUpCamera() {
        val cur = _state.value.settings
        updateSettings(cur.copy(headingUpCamera = !cur.headingUpCamera))
    }

    fun openSettings() {
        _state.update { it.copy(showSettings = true, settingsFeedback = null) }
    }

    fun closeSettings() {
        _state.update { it.copy(showSettings = false, settingsFeedback = null) }
    }

    fun updateSettings(newSettings: GameSettings) {
        sessionStore.saveSettings(newSettings)
        _state.update { it.copy(settings = newSettings) }
        if (newSettings.backgroundTrackingEnabled) {
            ExplorationForegroundService.start(getApplication())
        } else {
            ExplorationForegroundService.stop(getApplication())
        }
    }

    fun updateServerUrl(newUrl: String) {
        val clean = newUrl.trim().trimEnd('/')
        if (clean.isBlank()) {
            _state.update { it.copy(settingsFeedback = "Server URL cannot be empty") }
            return
        }
        sessionStore.saveServerUrl(clean)
        _state.update { it.copy(serverUrl = clean, settingsFeedback = "Saved server URL") }
        refreshBootstrap()
    }

    fun changePassword(currentPass: String, newPass: String, confirmPass: String) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        if (currentPass.isBlank() || newPass.isBlank()) {
            _state.update { it.copy(settingsFeedback = "Enter current and new password") }
            return
        }
        if (newPass.length < 6) {
            _state.update { it.copy(settingsFeedback = "New password must be at least 6 characters") }
            return
        }
        if (newPass != confirmPass) {
            _state.update { it.copy(settingsFeedback = "New passwords do not match") }
            return
        }
        viewModelScope.launch {
            _state.update { it.copy(isSettingsBusy = true, settingsFeedback = null) }
            try {
                api.changePassword(url, token, currentPass, newPass)
                _state.update {
                    it.copy(
                        isSettingsBusy = false,
                        settingsFeedback = "Password updated successfully.",
                    )
                }
            } catch (err: Exception) {
                _state.update {
                    it.copy(isSettingsBusy = false, settingsFeedback = formatError(err))
                }
            }
        }
    }

    fun resetGameplay(resetStructures: Boolean) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSettingsBusy = true, settingsFeedback = null) }
            try {
                val boot = api.resetProgress(url, token, resetStructures)
                alertedFindingIds.clear()
                _state.update { prev ->
                    prev.copy(
                        isSettingsBusy = false,
                        showSettings = false,
                        player = boot.player,
                        regions = boot.regions,
                        inRangeH3 = emptySet(),
                        hexesById = boot.discoveredHexes.associateBy { it.h3Index },
                        findingsById = boot.findings.associateBy { it.id },
                        claimedRareRelics = boot.claimedRareRelics,
                        structuresById = boot.structures.associateBy { it.id },
                        territory = boot.territory,
                        factionEconomy = boot.factionEconomy,
                        availableRelics = boot.availableRelics,
                        slottedRelics = boot.slottedRelics,
                        collectedRelics = boot.collectedRelics,
                        homeTier = boot.homeTier,
                        pendingClaimCelebration = null,
                        previewBuildKind = null,
                        selectedSheet = null,
                        nearbyPlayers = emptyList(),
                        currentH3 = null,
                        currentLat = null,
                        currentLon = null,
                        cameraLat = null,
                        cameraLon = null,
                        hasCenteredOnBootstrap = false,
                        hasCenteredOnLiveGps = false,
                        latestSeq = boot.latestSeq,
                        bannerMessage = "Gameplay reset! Fresh world ready.",
                    )
                }
            } catch (err: Exception) {
                _state.update {
                    it.copy(isSettingsBusy = false, settingsFeedback = formatError(err))
                }
            }
        }
    }

    fun selectFinding(id: String) {
        _state.value.findingsById[id]?.let { f ->
            _state.update { it.copy(selectedSheet = SelectedSheet.Finding(f)) }
        }
    }

    fun loadMarket(structureId: String) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isMarketLoading = true, marketError = null) }
            try {
                val details = api.getMarket(url, token, structureId)
                _state.update { prev ->
                    val currentStruct = (prev.selectedSheet as? SelectedSheet.Structure)?.structure
                    if (currentStruct?.id == structureId) {
                        prev.copy(marketDetails = details, isMarketLoading = false, marketError = null)
                    } else {
                        prev.copy(isMarketLoading = false)
                    }
                }
            } catch (err: Exception) {
                _state.update {
                    it.copy(isMarketLoading = false, marketError = formatError(err))
                }
            }
        }
    }

    fun createMarketListing(structureId: String, resource: String, qty: Int, priceCoins: Int) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val res = api.createMarketListing(url, token, structureId, resource, qty, priceCoins)
                _state.update { prev ->
                    prev.copy(
                        isSyncing = false,
                        player = res.player,
                        bannerMessage = "Listed ${res.listing.qty} ${res.listing.resource} for ${res.listing.priceCoins} Coins.",
                    )
                }
                loadMarket(structureId)
            } catch (err: Exception) {
                _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
            }
        }
    }

    fun buyMarketListing(structureId: String, listingId: Long) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val res = api.buyMarketListing(url, token, structureId, listingId)
                _state.update { prev ->
                    prev.copy(
                        isSyncing = false,
                        player = res.player,
                        bannerMessage = "Bought ${res.listing.qty} ${res.listing.resource} for ${res.listing.priceCoins} Coins (tax: ${res.taxCoins}c).",
                    )
                }
                loadMarket(structureId)
            } catch (err: Exception) {
                _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
            }
        }
    }

    fun cancelMarketListing(structureId: String, listingId: Long) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val res = api.cancelMarketListing(url, token, structureId, listingId)
                _state.update { prev ->
                    prev.copy(
                        isSyncing = false,
                        player = res.player,
                        bannerMessage = "Cancelled listing — ${res.listing.qty} ${res.listing.resource} refunded.",
                    )
                }
                loadMarket(structureId)
            } catch (err: Exception) {
                _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
            }
        }
    }

    fun collectMarketTax(structureId: String) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val res = api.collectMarketTax(url, token, structureId)
                _state.update { prev ->
                    prev.copy(
                        isSyncing = false,
                        player = res.player,
                        bannerMessage = "Collected ${res.coinsCollected} tax Coins!",
                    )
                }
                loadMarket(structureId)
            } catch (err: Exception) {
                _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
            }
        }
    }

    fun npcSell(structureId: String, resource: String, batches: Int) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val res = api.npcSell(url, token, structureId, resource, batches)
                val msg = when {
                    !res.message.isNullOrBlank() && res.unitsTraded == 0 -> res.message
                    !res.message.isNullOrBlank() -> "Sold ${res.unitsTraded} ${res.resource} for +${res.coinsDelta} Coins. ${res.message}"
                    else -> "Sold ${res.unitsTraded} ${res.resource} for +${res.coinsDelta} Coins."
                }
                _state.update { prev ->
                    prev.copy(
                        isSyncing = false,
                        player = res.player,
                        marketDetails = prev.marketDetails?.copy(npcTillRemaining = res.tillRemaining),
                        bannerMessage = msg,
                    )
                }
            } catch (err: Exception) {
                _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
            }
        }
    }

    fun npcBuy(structureId: String, resource: String, batches: Int) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val res = api.npcBuy(url, token, structureId, resource, batches)
                _state.update { prev ->
                    prev.copy(
                        isSyncing = false,
                        player = res.player,
                        marketDetails = prev.marketDetails?.copy(npcTillRemaining = res.tillRemaining),
                        bannerMessage = "Bought ${res.unitsTraded} ${res.resource} for ${-res.coinsDelta} Coins.",
                    )
                }
            } catch (err: Exception) {
                _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
            }
        }
    }

    fun selectStructure(id: String) {
        _state.value.structuresById[id]?.let { s ->
            val inRange = s.h3Index in _state.value.inRangeH3
            _state.update {
                it.copy(
                    selectedSheet = SelectedSheet.Structure(s),
                    marketDetails = null,
                    marketError = null,
                    isMarketLoading = false,
                )
            }
            if (s.kind == "market" && s.status == "active" && inRange) {
                loadMarket(s.id)
            }
        }
    }

    fun placeHome(h3Index: String) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val created = api.placeHome(url, token, h3Index)
                _state.update { prev ->
                    prev.copy(
                        isSyncing = false,
                        structuresById = prev.structuresById + (created.id to created),
                        homePlaceH3 = emptySet(),
                        previewBuildKind = null,
                        selectedSheet = SelectedSheet.Structure(created),
                        bannerMessage = "Home Hut placed! 5-hex vision & 8-hex territory unlocked.",
                    )
                }
                refreshBootstrap()
            } catch (err: Exception) {
                _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
            }
        }
    }

    fun cancelBlueprint(structureId: String) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val res = api.cancelBlueprint(url, token, structureId)
                _state.update { prev ->
                    prev.copy(
                        isSyncing = false,
                        player = res.player,
                        structuresById = prev.structuresById - structureId,
                        selectedSheet = null,
                        bannerMessage = "Blueprint cancelled — 100% of resources refunded to contributors.",
                    )
                }
                refreshBootstrap()
            } catch (err: Exception) {
                _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
            }
        }
    }

    fun demolishStructure(structureId: String) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val res = api.demolishStructure(url, token, structureId)
                val coinNote = if (res.coinsRefund > 0) ", +${res.coinsRefund} Coins" else ""
                val relicNote = if (res.relicsReturned > 0) " (${res.relicsReturned} Relic(s) returned to Vault)" else ""
                _state.update { prev ->
                    prev.copy(
                        isSyncing = false,
                        player = res.player,
                        structuresById = prev.structuresById - structureId,
                        selectedSheet = null,
                        bannerMessage = "Demolished structure (25% refund$coinNote)$relicNote.",
                    )
                }
                refreshBootstrap()
            } catch (err: Exception) {
                _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
            }
        }
    }

    fun putStructureForSale(structureId: String) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val updated = api.putStructureForSale(url, token, structureId)
                _state.update { prev ->
                    prev.copy(
                        isSyncing = false,
                        structuresById = prev.structuresById + (updated.id to updated),
                        selectedSheet = SelectedSheet.Structure(updated),
                        bannerMessage = "Structure listed for sale at 50% buyout!",
                    )
                }
            } catch (err: Exception) {
                _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
            }
        }
    }

    fun cancelStructureSale(structureId: String) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val updated = api.cancelStructureSale(url, token, structureId)
                _state.update { prev ->
                    prev.copy(
                        isSyncing = false,
                        structuresById = prev.structuresById + (updated.id to updated),
                        selectedSheet = SelectedSheet.Structure(updated),
                        bannerMessage = "Sale listing cancelled.",
                    )
                }
            } catch (err: Exception) {
                _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
            }
        }
    }

    fun buyStructure(structureId: String) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val res = api.buyStructure(url, token, structureId)
                _state.update { prev ->
                    prev.copy(
                        isSyncing = false,
                        player = res.player,
                        structuresById = prev.structuresById + (res.structure.id to res.structure),
                        selectedSheet = SelectedSheet.Structure(res.structure),
                        bannerMessage = "Purchased ${res.structure.kind}! You are now its Steward.",
                    )
                }
                refreshBootstrap()
            } catch (err: Exception) {
                _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
            }
        }
    }

    fun startRelocate(structureId: String) {
        _state.update {
            it.copy(
                relocatingStructureId = structureId,
                selectedSheet = null,
                previewBuildKind = null,
                bannerMessage = "Tap a hex inside the ring (k <= 2) to relocate (15 Coins).",
            )
        }
    }

    fun cancelRelocate() {
        _state.update { it.copy(relocatingStructureId = null) }
    }

    fun relocateStructure(structureId: String, newH3Index: String) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val res = api.relocateStructure(url, token, structureId, newH3Index)
                _state.update { prev ->
                    prev.copy(
                        isSyncing = false,
                        player = res.player,
                        relocatingStructureId = null,
                        structuresById = prev.structuresById + (res.structure.id to res.structure),
                        selectedSheet = SelectedSheet.Structure(res.structure),
                        bannerMessage = "Relocated ${res.structure.kind}! (-${res.feeCoins} Coins)",
                    )
                }
                refreshBootstrap()
            } catch (err: Exception) {
                _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
            }
        }
    }

    fun selectHex(h3Index: String) {
        _state.update { prev ->
            val h = prev.hexesById[h3Index] ?: return@update prev
            val hasNonHut = prev.structuresById.values.any { it.h3Index == h3Index && it.kind != "hut" }
            val autoPreview = when {
                h.terrainType == "water" || hasNonHut -> null
                !prev.territory.hasHome -> "hut"
                h.inTerritory -> if (h.terrainType == "farmland") "farm" else "watchtower"
                else -> null
            }
            prev.copy(selectedSheet = SelectedSheet.Hex(h), previewBuildKind = autoPreview)
        }
    }

    fun setPreviewBuildKind(kind: String?) {
        _state.update { it.copy(previewBuildKind = kind) }
    }

    fun dismissSheet() {
        _state.update {
            it.copy(
                selectedSheet = null,
                previewBuildKind = null,
                marketDetails = null,
                marketError = null,
                isMarketLoading = false,
            )
        }
    }

    fun dismissClaimCelebration() {
        _state.update { it.copy(pendingClaimCelebration = null) }
    }

    fun clearBanner() {
        _state.update { it.copy(bannerMessage = null) }
    }

    private fun formatError(err: Exception): String = when (err) {
        is ApiException -> err.message
        else -> err.message ?: "Network error"
    }
}
