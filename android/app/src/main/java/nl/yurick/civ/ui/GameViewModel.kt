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
import nl.yurick.civ.R
import nl.yurick.civ.audio.CivSound
import nl.yurick.civ.audio.SoundEffects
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
import nl.yurick.civ.data.MapLibreAuth
import nl.yurick.civ.data.MarketDetailsResponse
import nl.yurick.civ.data.NearbyPlayerDto
import nl.yurick.civ.data.PlayerProfile
import nl.yurick.civ.data.RelicItemDto
import nl.yurick.civ.data.Resources
import nl.yurick.civ.data.SessionStore
import nl.yurick.civ.data.SlottedRelicDto
import nl.yurick.civ.data.StructureDto
import nl.yurick.civ.data.TerritoryDto
import nl.yurick.civ.data.hasCollectibleOutput
import nl.yurick.civ.location.AlertNotifier
import nl.yurick.civ.location.ExplorationBus
import nl.yurick.civ.location.ExplorationForegroundService

enum class GpsStatus { VERIFIED, REANCHORING, LOST }

data class FloatingRewardVfx(
    val id: Long,
    val iconRes: Int,
    val label: String,
)

data class TrailCompletionReward(
    val coins: Int,
    val science: Int,
    val resourcesEach: Int,
    val era: Int,
)

data class CalamityClearedCelebration(
    val title: String,
    val calamityKind: String,
    val resolutionMessage: String,
    val coinsGained: Int,
    val eraScoreGained: Int,
    val stewardBonusFood: Int,
)

sealed interface SelectedSheet {
    data class Finding(val finding: FindingDto) : SelectedSheet
    data class Wandering(val spawn: nl.yurick.civ.data.WanderingSpawnDto) : SelectedSheet
    data class Storm(val storm: nl.yurick.civ.data.PolderStormDto) : SelectedSheet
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
    val inRangeH3: Set<String> = emptySet(),
    val homePlaceH3: Set<String> = emptySet(),
    val relocatingStructureId: String? = null,
    val hexesById: Map<String, HexDto> = emptyMap(),
    val findingsById: Map<String, FindingDto> = emptyMap(),
    val wanderingSpawnsById: Map<String, nl.yurick.civ.data.WanderingSpawnDto> = emptyMap(),
    val activeTrail: nl.yurick.civ.data.ExpeditionTrailDto? = null,
    val activeStormsById: Map<String, nl.yurick.civ.data.PolderStormDto> = emptyMap(),
    val socialHub: nl.yurick.civ.data.SocialHubResponse? = null,
    val isSocialLoading: Boolean = false,
    val socialError: String? = null,
    val techTree: nl.yurick.civ.data.TechTreeDto? = null,
    val isTechLoading: Boolean = false,
    val techError: String? = null,
    val wonders: List<nl.yurick.civ.data.FactionWonderDto> = emptyList(),
    val remoteListings: List<nl.yurick.civ.data.RemoteMarketListingDto> = emptyList(),
    val structuresById: Map<String, StructureDto> = emptyMap(),
    val territory: TerritoryDto = TerritoryDto(),
    val factionEconomy: FactionEconomyDto? = null,
    val availableRelics: List<RelicItemDto> = emptyList(),
    val slottedRelics: List<SlottedRelicDto> = emptyList(),
    val collectedRelics: List<CollectedRelicDto> = emptyList(),
    val claimedRareRelics: List<ClaimedRareRelicDto> = emptyList(),
    val homeTier: HomeTierInfoDto? = null,
    val seasonTheme: String = "",
    val marketDetails: MarketDetailsResponse? = null,
    val isMarketLoading: Boolean = false,
    val marketError: String? = null,
    val pendingClaimCelebration: ClaimFindingResponse? = null,
    val pendingTrailCompletion: TrailCompletionReward? = null,
    val pendingCalamityCelebration: CalamityClearedCelebration? = null,
    val floatingRewards: List<FloatingRewardVfx> = emptyList(),
    val showSafetyDisclaimer: Boolean = false,
    val nearbyPlayers: List<NearbyPlayerDto> = emptyList(),
    val currentH3: String? = null,
    val gpsLat: Double? = null,
    val gpsLon: Double? = null,
    val lastAccuracyM: Float? = null,
    val gpsStatus: GpsStatus = GpsStatus.VERIFIED,
    val gpsStatusDetail: String = "GPS verified",
    val cameraLat: Double? = null,
    val cameraLon: Double? = null,
    val cameraZoom: Double = 15.8,
    val cameraTilt: Double = 35.0,
    val cameraBearing: Double = 0.0,
    val hasCenteredOnBootstrap: Boolean = false,
    val hasCenteredOnLiveGps: Boolean = false,
    val headingDeg: Float = 0f,
    val latestSeq: Long = 0L,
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
    val displayLat: Double? get() = gpsLat ?: player?.lastLat
    val displayLon: Double? get() = gpsLon ?: player?.lastLon
}

class GameViewModel(application: Application) : AndroidViewModel(application) {
    private val sessionStore = SessionStore(application)
    private val api = CivApiClient()
    private val alertedFindingIds = mutableSetOf<String>()
    private val notifiedReachableKeys = mutableSetOf<String>()
    private var nextFloatingRewardId = 1L
    private var authAttempt = 0L
    private var latestLocationReqSeq = 0L
    private var latestAppliedLocationSeq = 0L
    private var isAutopilotBusy = false

    private val _state = MutableStateFlow(loadInitialState())
    val state: StateFlow<GameUiState> = _state.asStateFlow()

    init {
        SoundEffects.ensureInitialized(application)
        viewModelScope.launch {
            ExplorationBus.rawLocations.collect { fix ->
                _state.update { prev ->
                    if (prev.token != fix.token || prev.serverUrl != fix.serverUrl) prev
                    else prev.copy(
                        gpsLat = fix.lat,
                        gpsLon = fix.lon,
                        lastAccuracyM = fix.accuracyM,
                    )
                }
            }
        }
        viewModelScope.launch {
            ExplorationBus.events.collect { sync ->
                val current = _state.value
                if (current.token != sync.token || current.serverUrl != sync.serverUrl) return@collect
                _state.update { prev ->
                    if (prev.token != sync.token || prev.serverUrl != sync.serverUrl) prev
                    else applyLocationSync(prev, sync.lat, sync.lon, sync.response, sync.accuracyM)
                }
                if (sync.response.events.any { it.eventType == "FrontierExpanded" }) {
                    refreshBootstrap()
                }
            }
        }
        viewModelScope.launch {
            ExplorationBus.errors.collect { err ->
                _state.update { prev ->
                    if (prev.token != err.token || prev.serverUrl != err.serverUrl) {
                        prev
                    } else if (err.errorCode == "impossible_movement") {
                        prev.copy(
                            gpsStatus = GpsStatus.REANCHORING,
                            gpsStatusDetail = "GPS spike ignored — waiting for steady fix",
                        )
                    } else if (err.errorCode == "low_gps_accuracy") {
                        prev.copy(
                            gpsStatus = GpsStatus.REANCHORING,
                            gpsStatusDetail = "Low GPS signal (±${err.accuracyM.toInt()}m) — move outdoors",
                        )
                    } else {
                        prev.copy(
                            gpsStatus = GpsStatus.LOST,
                            gpsStatusDetail = "GPS sync issue: ${err.message}",
                        )
                    }
                }
            }
        }
        viewModelScope.launch {
            ExplorationBus.isServiceRunning.collect { running ->
                val storedBg = sessionStore.loadSettings().backgroundTrackingEnabled
                _state.update { prev ->
                    prev.copy(
                        isBackgroundRunning = running,
                        settings = prev.settings.copy(backgroundTrackingEnabled = storedBg),
                    )
                }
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
        val settings = sessionStore.loadSettings()
        MapLibreAuth.setCredentials(stored.serverUrl, stored.token)
        return GameUiState(
            serverUrl = stored.serverUrl,
            token = stored.token,
            settings = settings,
            showSafetyDisclaimer = !stored.token.isNullOrBlank() && settings.lastSeenDisclaimerVersion < BuildConfig.VERSION_CODE,
        )
    }

    fun authenticate(serverUrl: String, username: String, password: String, isRegister: Boolean, kin: String? = null) {
        val cleanUrl = serverUrl.trim().trimEnd('/')
        if (cleanUrl.isBlank() || username.isBlank() || password.isBlank()) {
            _state.update { it.copy(authError = "Server URL, username, and password are required") }
            return
        }
        val attempt = ++authAttempt
        latestLocationReqSeq = 0L
        latestAppliedLocationSeq = 0L
        ExplorationForegroundService.stop(getApplication())
        alertedFindingIds.clear()
        _state.update {
            GameUiState(
                serverUrl = cleanUrl,
                settings = it.settings,
                isAuthBusy = true,
            )
        }
        viewModelScope.launch {
            try {
                val res = if (isRegister) {
                    api.register(cleanUrl, username.trim(), password, kin)
                } else {
                    api.login(cleanUrl, username.trim(), password)
                }
                if (attempt != authAttempt) return@launch
                sessionStore.saveAuth(cleanUrl, res.token, res.player.username)
                MapLibreAuth.setCredentials(cleanUrl, res.token)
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
                if (attempt != authAttempt) return@launch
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
        authAttempt++
        latestLocationReqSeq = 0L
        latestAppliedLocationSeq = 0L
        ExplorationForegroundService.stop(getApplication())
        alertedFindingIds.clear()
        sessionStore.clearAuth()
        MapLibreAuth.clear()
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
                    if (prev.token != token || prev.serverUrl != url) return@update prev
                    val hexMap = boot.discoveredHexes.associateBy { it.h3Index }
                    val activeFindings = boot.findings
                        .filter { hexMap[it.h3Index]?.isActive == true }
                        .associateBy { it.id }
                    val updatedStructs = boot.structures
                        .filter { hexMap[it.h3Index]?.isActive == true }
                        .associateBy { it.id }
                    val activeWandering = boot.wanderingSpawns
                        .filter { hexMap[it.h3Index]?.isActive == true }
                        .associateBy { it.id }
                    val activeStorms = boot.activeStorms
                        .filter { hexMap[it.h3Index]?.isActive == true }
                        .associateBy { it.id }
                    val refreshedSheet = when (val sheet = prev.selectedSheet) {
                        is SelectedSheet.Structure ->
                            updatedStructs[sheet.structure.id]?.let { SelectedSheet.Structure(it) }
                        is SelectedSheet.Finding ->
                            activeFindings[sheet.finding.id]?.let { SelectedSheet.Finding(it) }
                        is SelectedSheet.Wandering ->
                            activeWandering[sheet.spawn.id]?.let { SelectedSheet.Wandering(it) }
                        is SelectedSheet.Storm ->
                            activeStorms[sheet.storm.id]?.let { SelectedSheet.Storm(it) }
                        is SelectedSheet.Hex -> hexMap[sheet.hex.h3Index]
                            ?.takeIf { it.isActive }
                            ?.let { SelectedSheet.Hex(it) }
                        null -> null
                    }
                    val hiddenSheet = refreshedSheet == null && prev.selectedSheet != null
                    prev.copy(
                        isSyncing = false,
                        player = boot.player,
                        inRangeH3 = boot.inRangeH3.toSet(),
                        seasonTheme = boot.seasonTheme,
                        homePlaceH3 = boot.homePlaceH3.toSet(),
                        hexesById = hexMap,
                        findingsById = activeFindings,
                        wanderingSpawnsById = activeWandering,
                        activeTrail = boot.activeTrail,
                        activeStormsById = activeStorms,
                        claimedRareRelics = boot.claimedRareRelics.filter {
                            hexMap[it.h3Index]?.isActive == true
                        },
                        structuresById = updatedStructs,
                        territory = boot.territory,
                        factionEconomy = boot.factionEconomy,
                        availableRelics = boot.availableRelics,
                        slottedRelics = boot.slottedRelics,
                        collectedRelics = boot.collectedRelics,
                        homeTier = boot.homeTier,
                        selectedSheet = refreshedSheet,
                        currentH3 = boot.player.lastH3,
                        gpsLat = prev.gpsLat ?: boot.player.lastLat,
                        gpsLon = prev.gpsLon ?: boot.player.lastLon,
                        latestSeq = maxOf(prev.latestSeq, boot.latestSeq),
                        nearbyPlayers = boot.nearbyPlayers.filter { hexMap[it.h3Index]?.isActive == true },
                        relocatingStructureId = prev.relocatingStructureId?.takeIf {
                            updatedStructs.containsKey(it)
                        },
                        previewBuildKind = if (hiddenSheet) null else prev.previewBuildKind,
                        marketDetails = if (hiddenSheet) null else prev.marketDetails,
                        marketError = if (hiddenSheet) null else prev.marketError,
                        isMarketLoading = false,
                    )
                }
            } catch (err: ApiException) {
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                if (err.status == 401) {
                    logout()
                    _state.update { it.copy(authError = "Session expired, please sign in again") }
                } else {
                    _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
                }
            } catch (err: Exception) {
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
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

    fun reportLocation(lat: Double, lon: Double, accuracyM: Float) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        val sinceSeq = _state.value.latestSeq
        val reqSeq = ++latestLocationReqSeq
        viewModelScope.launch {
            _state.update { it.copy(gpsLat = lat, gpsLon = lon) }
            try {
                val res = api.updateLocation(
                    url,
                    token,
                    LocationRequest(
                        lat = lat,
                        lon = lon,
                        accuracyM = accuracyM,
                        sinceSeq = sinceSeq,
                    ),
                )
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                if (reqSeq < latestAppliedLocationSeq) return@launch
                latestAppliedLocationSeq = reqSeq
                val curSettings = _state.value.settings
                val visibleHexIds = res.hexes.map { it.h3Index }.toSet()
                var alertedAny = false
                for (f in res.findings) {
                    if (f.h3Index in visibleHexIds &&
                        f.h3Index in res.inRangeH3 &&
                        alertedFindingIds.add(f.id) &&
                        AlertNotifier.shouldAlertFinding(f.kind, curSettings)
                    ) {
                        alertedAny = true
                        AlertNotifier.notifyFindingInRange(getApplication(), f, curSettings)
                    }
                }
                if (alertedAny || (res.milestonesUnlocked.isNotEmpty() && curSettings.alertMilestones)) {
                    AlertNotifier.triggerVibration(getApplication(), curSettings)
                }
                if (res.techCompletedTitle.isNotBlank()) {
                    SoundEffects.play(getApplication(), CivSound.MILESTONE_FANFARE, curSettings.soundEffectsEnabled, curSettings.sfxVolume)
                    AlertNotifier.notifyTechUnlocked(getApplication(), res.techCompletedTitle, curSettings)
                }
                val updated = applyLocationSync(_state.value, lat, lon, res, accuracyM)
                _state.update { prev ->
                    if (prev.token != token || prev.serverUrl != url) return@update prev
                    applyLocationSync(prev, lat, lon, res, accuracyM)
                }
                playProximityCueIfNeeded(updated, res, System.currentTimeMillis())
                if (_state.value.token == token && _state.value.serverUrl == url &&
                    res.events.any { it.eventType == "FrontierExpanded" }
                ) {
                    refreshBootstrap()
                }
                res.autopilot?.takeIf { it.totalActions > 0 }?.let { ap ->
                    emitFloatingResources(ap.resourcesGained, ap.coinsGained, ap.eraScoreGained)
                    val cue = if (ap.claimedCaches > 0 || ap.claimedWandering > 0 || ap.collectedStructs > 0) {
                        CivSound.TREASURE_SPARKLE
                    } else {
                        CivSound.WOOD_CHOP
                    }
                    SoundEffects.play(getApplication(), cue, curSettings.soundEffectsEnabled, curSettings.sfxVolume)
                    AlertNotifier.triggerVibration(getApplication(), curSettings)
                    if (_state.value.isBackgroundRunning) {
                        val g = ap.resourcesGained
                        val summary = buildList {
                            if (g.food > 0) add("+${g.food}F")
                            if (g.wood > 0) add("+${g.wood}W")
                            if (g.stone > 0) add("+${g.stone}S")
                            if (g.science > 0) add("+${g.science} Sci")
                            if (ap.coinsGained > 0) add("+${ap.coinsGained}c")
                        }.joinToString(" ")
                        AlertNotifier.notifyAutopilotSummary(
                            getApplication(),
                            "Autopilot: ${ap.totalActions} action(s)",
                            summary.ifBlank { "Collected supplies during your walk!" },
                            curSettings,
                        )
                    }
                }
            } catch (err: Exception) {
                _state.update { prev ->
                    if (prev.token != token || prev.serverUrl != url) {
                        prev
                    } else if (err is ApiException && err.code == "impossible_movement") {
                        prev.copy(
                            gpsStatus = GpsStatus.REANCHORING,
                            gpsStatusDetail = "GPS spike ignored — waiting for steady fix",
                        )
                    } else if (err is ApiException && err.code == "low_gps_accuracy") {
                        prev.copy(
                            gpsStatus = GpsStatus.REANCHORING,
                            gpsStatusDetail = "Low GPS signal (±${accuracyM.toInt()}m) — move outdoors",
                        )
                    } else {
                        prev.copy(
                            gpsStatus = GpsStatus.LOST,
                            gpsStatusDetail = "GPS sync issue: ${formatError(err)}",
                        )
                    }
                }
            }
        }
    }

    private fun applyLocationSync(
        prev: GameUiState,
        lat: Double,
        lon: Double,
        res: LocationResponse,
        accuracyM: Float? = null,
    ): GameUiState {
        val cache = reduceLocationMapCache(
            MapDetailCache(
                hexesById = prev.hexesById,
                findingsById = prev.findingsById,
                structuresById = prev.structuresById,
                claimedRareRelics = prev.claimedRareRelics,
                nearbyPlayers = prev.nearbyPlayers,
            ),
            res,
        )
        val mergedHexes = cache.hexesById
        val mergedFindings = cache.findingsById
        val mergedStructures = cache.structuresById
        val mergedClaimedRelics = cache.claimedRareRelics
        val visibleNearby = cache.nearbyPlayers
        val activeWandering = res.wanderingSpawns
            .filter { mergedHexes[it.h3Index]?.isActive == true }
            .associateBy { it.id }
        val activeStorms = res.activeStorms
            .filter { mergedHexes[it.h3Index]?.isActive == true }
            .associateBy { it.id }
        val refreshedSheet = when (val sheet = prev.selectedSheet) {
            is SelectedSheet.Hex -> mergedHexes[sheet.hex.h3Index]
                ?.takeIf { it.isActive }
                ?.let { SelectedSheet.Hex(it) }
            is SelectedSheet.Finding -> mergedFindings[sheet.finding.id]
                ?.let { SelectedSheet.Finding(it) }
            is SelectedSheet.Wandering -> activeWandering[sheet.spawn.id]
                ?.let { SelectedSheet.Wandering(it) }
            is SelectedSheet.Storm -> activeStorms[sheet.storm.id]
                ?.let { SelectedSheet.Storm(it) }
            is SelectedSheet.Structure -> mergedStructures[sheet.structure.id]
                ?.let { SelectedSheet.Structure(it) }
            null -> null
        }
        val hiddenSheet = refreshedSheet == null && prev.selectedSheet != null
        val expandedEv = res.events.lastOrNull { it.eventType == "FrontierExpanded" }
        val chartingEv = res.events.lastOrNull { it.eventType == "FrontierChartingStarted" }
        val expandedDir = expandedEv?.payload?.get("direction")?.jsonPrimitive?.contentOrNull?.takeIf { it.isNotBlank() }
        val chartingDir = chartingEv?.payload?.get("direction")?.jsonPrimitive?.contentOrNull?.takeIf { it.isNotBlank() }
                val banner = when {
                    res.techCompletedTitle.isNotBlank() ->
                        "Research complete: ${res.techCompletedTitle} unlocked! (+15 Era)"
                    res.autopilot != null && res.autopilot.totalActions > 0 -> {
                        val a = res.autopilot
                        val g = a.resourcesGained
                        val parts = buildList {
                            if (g.food > 0) add("+${g.food}F")
                            if (g.wood > 0) add("+${g.wood}W")
                            if (g.stone > 0) add("+${g.stone}S")
                            if (g.coal > 0) add("+${g.coal} Coal")
                            if (g.science > 0) add("+${g.science} Sci")
                            if (a.coinsGained > 0) add("+${a.coinsGained}c")
                        }.joinToString(" ")
                        val skipNote = if (a.skippedFullPack > 0) " • ${a.skippedFullPack} skipped (pack full)" else ""
                        "Autopilot: ${a.totalActions} action(s) ($parts)$skipNote"
                    }
                    res.autopilot != null && res.autopilot.skippedFullPack > 0 ->
                        "Autopilot paused — backpack full (${res.autopilot.skippedFullPack} skipped)"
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
            res.tavernVisitMessage.isNotBlank() ->
                res.tavernVisitMessage
            chartingEv != null ->
                if (chartingDir != null) "Charting new lands to the $chartingDir..."
                else "Charting new lands beyond the frontier..."
            res.newlyDiscoveredH3.isNotEmpty() ->
                "Explored ${res.newlyDiscoveredH3.size} new hex(es)!"
            res.events.isNotEmpty() ->
                "${res.events.last().eventType} nearby"
            else -> prev.bannerMessage
        }
        val nextBanner = resolveLocationBanner(res, banner, prev.bannerMessage)
        val (gpsStatus, gpsDetail) = resolveGpsStatus(res, accuracyM ?: prev.lastAccuracyM)
        val trailDoneEv = res.events.lastOrNull { it.eventType == "TrailCompleted" }
        val newTrailCompletion = if (trailDoneEv != null) {
            TrailCompletionReward(
                coins = trailDoneEv.payload?.get("coins_gained")?.jsonPrimitive?.contentOrNull?.toIntOrNull() ?: 20,
                science = trailDoneEv.payload?.get("science_gained")?.jsonPrimitive?.contentOrNull?.toIntOrNull() ?: 12,
                resourcesEach = trailDoneEv.payload?.get("resources_each")?.jsonPrimitive?.contentOrNull?.toIntOrNull() ?: 10,
                era = trailDoneEv.payload?.get("era_gained")?.jsonPrimitive?.contentOrNull?.toIntOrNull() ?: 20,
            )
        } else {
            prev.pendingTrailCompletion
        }
        return prev.copy(
            player = res.player,
            currentH3 = res.currentH3?.takeIf { it.isNotBlank() },
            gpsLat = lat,
            gpsLon = lon,
            lastAccuracyM = accuracyM ?: prev.lastAccuracyM,
            gpsStatus = gpsStatus,
            gpsStatusDetail = gpsDetail,
            pendingTrailCompletion = newTrailCompletion,
            inRangeH3 = res.inRangeH3.toSet(),
            homePlaceH3 = res.homePlaceH3.toSet(),
            hexesById = mergedHexes,
            findingsById = mergedFindings,
            wanderingSpawnsById = res.wanderingSpawns
                .filter { mergedHexes[it.h3Index]?.isActive == true }
                .associateBy { it.id },
            activeTrail = res.activeTrail,
            activeStormsById = activeStorms,
            structuresById = mergedStructures,
            territory = if (res.movementAccepted) res.territory else prev.territory,
            factionEconomy = res.factionEconomy ?: prev.factionEconomy,
            nearbyPlayers = visibleNearby,
            claimedRareRelics = mergedClaimedRelics,
            selectedSheet = refreshedSheet,
            previewBuildKind = if (hiddenSheet) null else prev.previewBuildKind,
            marketDetails = if (hiddenSheet) null else prev.marketDetails,
            marketError = if (hiddenSheet) null else prev.marketError,
            latestSeq = maxOf(prev.latestSeq, res.latestSeq),
            bannerMessage = nextBanner,
        )
    }

    fun harvestHex(h3Index: String) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val res = api.harvestHex(url, token, h3Index)
                val nodeKind = _state.value.hexesById[h3Index]?.resourceNode
                SoundEffects.soundForResourceNode(nodeKind)?.let {
                    SoundEffects.play(getApplication(), it, _state.value.settings.soundEffectsEnabled, _state.value.settings.sfxVolume)
                }
                emitFloatingResources(res.yields, 0, res.eraScoreGained)
                notifiedReachableKeys.remove("hex:$h3Index")
                _state.update { prev ->
                    if (prev.token != token || prev.serverUrl != url) return@update prev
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
                SoundEffects.play(getApplication(), CivSound.TREASURE_SPARKLE, _state.value.settings.soundEffectsEnabled, _state.value.settings.sfxVolume)
                emitFloatingResources(res.reward, 0, res.eraScoreGained)
                notifiedReachableKeys.remove("finding:$findingId")
                _state.update { prev ->
                    if (prev.token != token || prev.serverUrl != url) return@update prev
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
                    if (prev.token != token || prev.serverUrl != url) return@update prev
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
                    if (prev.token != token || prev.serverUrl != url) return@update prev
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

    fun contributeToStructure(structureId: String, customOffer: Resources? = null) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        val st = _state.value.structuresById[structureId] ?: return
        val player = _state.value.player ?: return
        val offer = (customOffer ?: player.resources).clampToRemaining(st.cost, st.progress)
        if (!offer.hasPositive()) {
            _state.update { it.copy(bannerMessage = "No matching resources available to contribute") }
            return
        }

        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val res = api.contributeStructure(url, token, structureId, offer)
                val updatedStructure = res.structure
                val updatedPlayer = res.player
                if (updatedStructure == null || updatedPlayer == null) {
                    // Hidden Remote Logistics target: mutation succeeded, but the
                    // server returned no site, actor, reward, or profile details.
                    _state.update {
                        if (_state.value.token != token || _state.value.serverUrl != url) return@update it
                        it.copy(
                            isSyncing = false,
                            selectedSheet = null,
                            structuresById = it.structuresById - structureId,
                            marketDetails = null,
                            marketError = null,
                            bannerMessage = "Resources delivered. Site details remain outside active vision.",
                        )
                    }
                    refreshBootstrap()
                    return@launch
                }
                _state.update { prev ->
                    if (prev.token != token || prev.serverUrl != url) return@update prev
                    val msg = if (res.completed == true) {
                        val coinPart = if (res.coinsGained > 0) ", +${res.coinsGained} Coins" else ""
                        "${updatedStructure.kind.replaceFirstChar { it.uppercase() }} completed! (+25 Era$coinPart)"
                    } else {
                        "Contributed resources to ${updatedStructure.kind}"
                    }
                    prev.copy(
                        isSyncing = false,
                        player = updatedPlayer,
                        structuresById = prev.structuresById + (updatedStructure.id to updatedStructure),
                        selectedSheet = SelectedSheet.Structure(updatedStructure),
                        bannerMessage = msg,
                    )
                }
                if (res.completed == true) {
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
                SoundEffects.play(getApplication(), CivSound.FOOD_HARVEST, _state.value.settings.soundEffectsEnabled, _state.value.settings.sfxVolume)
                emitFloatingResources(nl.yurick.civ.data.Resources(food = res.foodHarvested), 0, 0)
                notifiedReachableKeys.remove("struct:$structureId")
                val bonusTag = buildString {
                    if (res.stewardBonusApplied) append(" (+20% Steward Bonus!)")
                    if (res.relicBonusApplied) append(" (+Relic Buff!)")
                }
                _state.update { prev ->
                    if (prev.token != token || prev.serverUrl != url) return@update prev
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
                    if (prev.token != token || prev.serverUrl != url) return@update prev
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
                    if (prev.token != token || prev.serverUrl != url) return@update prev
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
                    if (prev.token != token || prev.serverUrl != url) return@update prev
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
        val prev = _state.value.settings
        sessionStore.saveSettings(newSettings)
        _state.update { it.copy(settings = newSettings) }
        val bgToggled = newSettings.backgroundTrackingEnabled != prev.backgroundTrackingEnabled
        val bgIntervalChanged = newSettings.backgroundTrackingEnabled &&
            newSettings.gpsIntervalMode != prev.gpsIntervalMode
        if (bgToggled || bgIntervalChanged) {
            if (newSettings.backgroundTrackingEnabled) {
                ExplorationForegroundService.start(getApplication())
            } else {
                ExplorationForegroundService.stop(getApplication())
            }
        }
    }

    fun updateServerUrl(newUrl: String) {
        val clean = newUrl.trim().trimEnd('/')
        if (clean.isBlank()) {
            _state.update { it.copy(settingsFeedback = "Server URL cannot be empty") }
            return
        }
        authAttempt++
        ExplorationForegroundService.stop(getApplication())
        sessionStore.saveServerUrl(clean)
        sessionStore.clearAuth()
        MapLibreAuth.setCredentials(clean, null)
        _state.update {
            GameUiState(
                serverUrl = clean,
                settings = it.settings,
                settingsFeedback = "Server URL changed. Sign in again.",
            )
        }
    }

    fun chooseKin(kin: String) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val profile = api.chooseKin(url, token, kin)
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                val label = profile.kinName?.takeIf { it.isNotBlank() } ?: (KinCatalog.specById(kin)?.name ?: kin)
                _state.update {
                    it.copy(
                        player = profile,
                        isSyncing = false,
                        bannerMessage = "Kin chosen: $label!",
                    )
                }
                refreshBootstrap()
            } catch (err: Exception) {
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                _state.update {
                    it.copy(
                        isSyncing = false,
                        bannerMessage = formatError(err),
                    )
                }
            }
        }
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
                val res = api.changePassword(url, token, currentPass, newPass)
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                sessionStore.saveAuth(url, res.token, res.player.username)
                MapLibreAuth.setCredentials(url, res.token)
                _state.update {
                    if (_state.value.token != token || _state.value.serverUrl != url) return@update it
                    it.copy(
                        token = res.token,
                        player = res.player,
                        isSettingsBusy = false,
                        settingsFeedback = "Password updated. Other sessions were signed out.",
                    )
                }
                refreshBootstrap()
            } catch (err: Exception) {
                _state.update {
                    if (_state.value.token != token || _state.value.serverUrl != url) return@update it
                    it.copy(isSettingsBusy = false, settingsFeedback = formatError(err))
                }
            }
        }
    }

    fun recoverLocation(currentPassword: String) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        if (currentPassword.isBlank()) {
            _state.update { it.copy(settingsFeedback = "Enter your current password") }
            return
        }
        viewModelScope.launch {
            _state.update { it.copy(isSettingsBusy = true, settingsFeedback = null) }
            try {
                api.recoverLocation(url, token, currentPassword)
                _state.update { prev ->
                    if (prev.token != token || prev.serverUrl != url) return@update prev
                    prev.copy(
                        isSettingsBusy = false,
                        player = prev.player?.copy(lastH3 = null, lastLat = null, lastLon = null),
                        currentH3 = null,
                        gpsLat = null,
                        gpsLon = null,
                        inRangeH3 = emptySet(),
                        homePlaceH3 = emptySet(),
                        nearbyPlayers = emptyList(),
                        showSettings = false,
                        bannerMessage = "Location verification restarted. Keep the map open and walk a short distance for two credible reports. Your gameplay progress is unchanged.",
                    )
                }
                refreshBootstrap()
            } catch (err: Exception) {
                _state.update { it.copy(isSettingsBusy = false, settingsFeedback = formatError(err)) }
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
                latestLocationReqSeq = 0L
                latestAppliedLocationSeq = 0L
                alertedFindingIds.clear()
                _state.update { prev ->
                    if (prev.token != token || prev.serverUrl != url) return@update prev
                    prev.copy(
                        isSettingsBusy = false,
                        showSettings = false,
                        player = boot.player,
                        inRangeH3 = emptySet(),
                        hexesById = boot.discoveredHexes.associateBy { it.h3Index },
                        findingsById = boot.findings.filter {
                            boot.discoveredHexes.firstOrNull { hex -> hex.h3Index == it.h3Index }?.isActive == true
                        }.associateBy { it.id },
                        claimedRareRelics = boot.claimedRareRelics.filter {
                            boot.discoveredHexes.firstOrNull { hex -> hex.h3Index == it.h3Index }?.isActive == true
                        },
                        structuresById = boot.structures.filter {
                            boot.discoveredHexes.firstOrNull { hex -> hex.h3Index == it.h3Index }?.isActive == true
                        }.associateBy { it.id },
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
                        currentH3 = boot.player.lastH3,
                        gpsLat = null,
                        gpsLon = null,
                        homePlaceH3 = boot.homePlaceH3.toSet(),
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
                    if (_state.value.token != token || _state.value.serverUrl != url) return@update it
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
                    if (prev.token != token || prev.serverUrl != url) return@update prev
                    val currentStruct = (prev.selectedSheet as? SelectedSheet.Structure)?.structure
                    if (currentStruct?.id == structureId) {
                        prev.copy(marketDetails = details, isMarketLoading = false, marketError = null)
                    } else {
                        prev.copy(isMarketLoading = false)
                    }
                }
            } catch (err: Exception) {
                _state.update {
                    if (_state.value.token != token || _state.value.serverUrl != url) return@update it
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
                    if (prev.token != token || prev.serverUrl != url) return@update prev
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
                    if (prev.token != token || prev.serverUrl != url) return@update prev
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
                    if (prev.token != token || prev.serverUrl != url) return@update prev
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
                    if (prev.token != token || prev.serverUrl != url) return@update prev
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
                    if (prev.token != token || prev.serverUrl != url) return@update prev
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
                    if (prev.token != token || prev.serverUrl != url) return@update prev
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

    fun buyMarketBoost(structureId: String, boostKind: String) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val res = api.buyMarketBoost(url, token, structureId, boostKind)
                _state.update { prev ->
                    if (prev.token != token || prev.serverUrl != url) return@update prev
                    prev.copy(
                        isSyncing = false,
                        player = res.player,
                        bannerMessage = res.message.ifBlank { "Activated ${res.boost.title}!" },
                    )
                }
                loadMarket(structureId)
            } catch (err: Exception) {
                _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
            }
        }
    }

    fun claimMarketSpecial(structureId: String, offerId: String) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val res = api.claimMarketSpecial(url, token, structureId, offerId)
                _state.update { prev ->
                    if (prev.token != token || prev.serverUrl != url) return@update prev
                    prev.copy(
                        isSyncing = false,
                        player = res.player,
                        bannerMessage = res.summary.ifBlank { "Daily deal claimed!" },
                    )
                }
                loadMarket(structureId)
            } catch (err: Exception) {
                _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
            }
        }
    }

    fun createBuyOrder(structureId: String, resource: String, qty: Int, priceCoins: Int) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val res = api.createBuyOrder(url, token, structureId, resource, qty, priceCoins)
                _state.update { prev ->
                    if (prev.token != token || prev.serverUrl != url) return@update prev
                    prev.copy(
                        isSyncing = false,
                        player = res.player,
                        bannerMessage = "Posted Wanted: ${res.order.qty} ${res.order.resource} for ${res.order.priceCoins}c.",
                    )
                }
                loadMarket(structureId)
            } catch (err: Exception) {
                _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
            }
        }
    }

    fun fulfillBuyOrder(structureId: String, orderId: Long) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val res = api.fulfillBuyOrder(url, token, structureId, orderId)
                _state.update { prev ->
                    if (prev.token != token || prev.serverUrl != url) return@update prev
                    prev.copy(
                        isSyncing = false,
                        player = res.player,
                        bannerMessage = "Delivered ${res.order.qty} ${res.order.resource} (+${res.order.priceCoins - res.taxPaid}c).",
                    )
                }
                loadMarket(structureId)
            } catch (err: Exception) {
                _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
            }
        }
    }

    fun cancelBuyOrder(structureId: String, orderId: Long) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val res = api.cancelBuyOrder(url, token, structureId, orderId)
                _state.update { prev ->
                    if (prev.token != token || prev.serverUrl != url) return@update prev
                    prev.copy(
                        isSyncing = false,
                        player = res.player,
                        bannerMessage = "Cancelled Wanted order (${res.order.priceCoins}c refunded).",
                    )
                }
                loadMarket(structureId)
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
                    if (prev.token != token || prev.serverUrl != url) return@update prev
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
                    if (prev.token != token || prev.serverUrl != url) return@update prev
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
                    if (prev.token != token || prev.serverUrl != url) return@update prev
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
                    if (prev.token != token || prev.serverUrl != url) return@update prev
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
                    if (prev.token != token || prev.serverUrl != url) return@update prev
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
                    if (prev.token != token || prev.serverUrl != url) return@update prev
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
                    if (prev.token != token || prev.serverUrl != url) return@update prev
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

    fun selectStorm(stormId: String) {
        _state.update { prev ->
            val st = prev.activeStormsById[stormId] ?: return@update prev
            if (prev.hexesById[st.h3Index]?.isActive != true) return@update prev
            prev.copy(selectedSheet = SelectedSheet.Storm(st), previewBuildKind = null)
        }
    }

    fun startTrail() {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val trail = api.startTrail(url, token)
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                _state.update {
                    it.copy(
                        isSyncing = false,
                        activeTrail = trail,
                        bannerMessage = "3-Beacon Trail started! Visit all 3 beacons within 60m.",
                    )
                }
            } catch (err: Exception) {
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
            }
        }
    }

    fun cancelTrail() {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                api.cancelTrail(url, token)
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                _state.update { it.copy(isSyncing = false, activeTrail = null, bannerMessage = "Expedition trail cancelled.") }
            } catch (err: Exception) {
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
            }
        }
    }

    fun resolveStorm(stormId: String) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val res = api.resolveStorm(url, token, stormId)
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                SoundEffects.play(getApplication(), CivSound.MILESTONE_FANFARE, _state.value.settings.soundEffectsEnabled, _state.value.settings.sfxVolume)
                val story = res.resolutionMessage.takeIf { it.isNotBlank() } ?: "Cleared ${res.title}!"
                emitFloatingResources(Resources(), res.coinsGained, res.eraScoreGained)
                _state.update { prev ->
                    prev.copy(
                        isSyncing = false,
                        player = res.player,
                        activeStormsById = prev.activeStormsById - stormId,
                        selectedSheet = null,
                        pendingCalamityCelebration = CalamityClearedCelebration(
                            title = res.title,
                            calamityKind = res.calamityKind,
                            resolutionMessage = story,
                            coinsGained = res.coinsGained,
                            eraScoreGained = res.eraScoreGained,
                            stewardBonusFood = res.stewardBonusFood,
                        ),
                        bannerMessage = "$story (+${res.coinsGained}c, +${res.eraScoreGained} Era)",
                    )
                }
                refreshBootstrap()
            } catch (err: Exception) {
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
            }
        }
    }

    fun selectWandering(spawnId: String) {
        _state.update { prev ->
            val s = prev.wanderingSpawnsById[spawnId] ?: return@update prev
            if (prev.hexesById[s.h3Index]?.isActive != true) return@update prev
            prev.copy(selectedSheet = SelectedSheet.Wandering(s), previewBuildKind = null)
        }
    }

    fun loadSocialHub() {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSocialLoading = true, socialError = null) }
            try {
                val hub = api.fetchSocialHub(url, token)
                val wonders = runCatching { api.fetchWonders(url, token) }.getOrDefault(emptyList())
                val remote = runCatching { api.browseMarkets(url, token) }.getOrDefault(emptyList())
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                _state.update { it.copy(socialHub = hub, wonders = wonders, remoteListings = remote, isSocialLoading = false, socialError = null) }
            } catch (err: Exception) {
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                _state.update { it.copy(isSocialLoading = false, socialError = formatError(err)) }
            }
        }
    }

    fun startHarvestFestival() {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val res = api.startHarvestFestival(url, token)
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                _state.update { it.copy(isSyncing = false, player = res.player, bannerMessage = "Harvest Festival started! (+25% Era & Coins for 24h)") }
                loadSocialHub()
            } catch (err: Exception) {
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
            }
        }
    }

    fun synthesizeRelic() {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val res = api.synthesizeRelic(url, token)
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                _state.update { it.copy(isSyncing = false, player = res.player, bannerMessage = "Synthesized ${res.relicTitle}! (+${res.eraScoreGained} Era)") }
                refreshBootstrap()
            } catch (err: Exception) {
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
            }
        }
    }

    fun contributeWonder(slug: String, req: nl.yurick.civ.data.ContributeWonderRequest) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val res = api.contributeWonder(url, token, slug, req)
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                _state.update { prev ->
                    prev.copy(
                        isSyncing = false,
                        player = res.player,
                        wonders = prev.wonders.map { if (it.slug == slug) res.wonder else it },
                        bannerMessage = if (res.completed) {
                            "Wonder Completed: ${res.wonder.title}! (+${res.eraScoreGained} Era & +50c)"
                        } else {
                            "Contributed to ${res.wonder.title}! (+${res.eraScoreGained} Era)"
                        },
                    )
                }
            } catch (err: Exception) {
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
            }
        }
    }

    fun claimWanderingSpawn(spawnId: String) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val res = api.claimWanderingSpawn(url, token, spawnId)
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                SoundEffects.play(getApplication(), CivSound.TREASURE_SPARKLE, _state.value.settings.soundEffectsEnabled, _state.value.settings.sfxVolume)
                emitFloatingResources(res.resourcesGained, res.coinsGained, res.eraScoreGained)
                notifiedReachableKeys.remove("wandering:$spawnId")
                _state.update { prev ->
                    prev.copy(
                        isSyncing = false,
                        player = res.player,
                        wanderingSpawnsById = prev.wanderingSpawnsById - spawnId,
                        selectedSheet = null,
                        bannerMessage = "Claimed ${res.title}! (+${res.coinsGained}c, +${res.eraScoreGained} Era)",
                    )
                }
                loadSocialHub()
            } catch (err: Exception) {
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
            }
        }
    }

    fun claimDailyContract(contractId: String) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val res = api.claimDailyContract(url, token, contractId)
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                _state.update { prev ->
                    prev.copy(
                        isSyncing = false,
                        player = res.player,
                        bannerMessage = "Contract claimed: ${res.title}! (+${res.coinsGained}c, +${res.eraScoreGained} Era)",
                    )
                }
                loadSocialHub()
            } catch (err: Exception) {
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
            }
        }
    }

    fun contributeWeeklyProject(wood: Int, stone: Int, food: Int) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val res = api.contributeWeeklyProject(url, token, wood, stone, food)
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                _state.update { prev ->
                    prev.copy(
                        isSyncing = false,
                        player = res.player,
                        socialHub = prev.socialHub?.copy(weeklyProject = res.weeklyProject),
                        bannerMessage = if (res.completed) {
                            "Weekly Project completed! +25% harvests for 7 days!"
                        } else {
                            "Contributed to ${res.weeklyProject.title}!"
                        },
                    )
                }
                loadSocialHub()
            } catch (err: Exception) {
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
            }
        }
    }

    fun selectHex(h3Index: String) {
        _state.update { prev ->
            val h = prev.hexesById[h3Index]?.takeIf { it.isActive } ?: return@update prev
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

    fun loadTechTree() {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isTechLoading = true, techError = null) }
            try {
                val tree = api.fetchTechTree(url, token)
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                _state.update { it.copy(techTree = tree, isTechLoading = false, techError = null) }
            } catch (err: Exception) {
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                _state.update { it.copy(isTechLoading = false, techError = formatError(err)) }
            }
        }
    }

    fun researchTech(techId: String) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val res = api.researchTech(url, token, techId)
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                val title = res.tree.techs.firstOrNull { it.id == techId }?.title ?: techId
                val msg = if (res.completed) {
                    "Researched $title! (+${res.eraScoreGained} Era)"
                } else {
                    val reqKm = ((res.player.activeResearch?.requiredMeters ?: 3000.0) / 1000.0).toInt()
                    "Started researching $title — walk $reqKm km to unlock!"
                }
                _state.update { prev ->
                    prev.copy(
                        isSyncing = false,
                        player = res.player,
                        techTree = res.tree,
                        bannerMessage = msg,
                    )
                }
            } catch (err: Exception) {
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
            }
        }
    }

    fun cancelTechResearch() {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val res = api.cancelTechResearch(url, token)
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                _state.update { prev ->
                    prev.copy(
                        isSyncing = false,
                        player = res.player,
                        techTree = res.tree,
                        bannerMessage = "Research cancelled — 100% refunded (walk progress saved!)",
                    )
                }
            } catch (err: Exception) {
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
            }
        }
    }

    fun contributeStructureUpgrade(structureId: String, resources: Resources, coins: Int) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val res = api.contributeStructureUpgrade(url, token, structureId, resources, coins)
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                val msg = if (res.completed) {
                    "Upgrade complete! Lv.${res.structure.level} (+${res.eraScoreGained} Era)"
                } else {
                    "Contributed to upgrade scaffolding!"
                }
                _state.update { prev ->
                    prev.copy(
                        isSyncing = false,
                        player = res.player,
                        structuresById = prev.structuresById + (res.structure.id to res.structure),
                        selectedSheet = SelectedSheet.Structure(res.structure),
                        bannerMessage = msg,
                    )
                }
            } catch (err: Exception) {
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
            }
        }
    }

    fun cancelStructureUpgrade(structureId: String) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val res = api.cancelStructureUpgrade(url, token, structureId)
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                _state.update { prev ->
                    prev.copy(
                        isSyncing = false,
                        player = res.player,
                        structuresById = prev.structuresById + (res.structure.id to res.structure),
                        selectedSheet = SelectedSheet.Structure(res.structure),
                        bannerMessage = "Upgrade cancelled — 100% refunded to all contributors!",
                    )
                }
            } catch (err: Exception) {
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
            }
        }
    }

    fun upgradeStructure(structureId: String) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val res = api.upgradeStructure(url, token, structureId)
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                _state.update { prev ->
                    prev.copy(
                        isSyncing = false,
                        player = res.player,
                        structuresById = prev.structuresById + (res.structure.id to res.structure),
                        selectedSheet = SelectedSheet.Structure(res.structure),
                        bannerMessage = "Placed scaffolding for Lv.${res.structure.upgradeTargetLevel ?: (res.structure.level + 1)} ${res.title} — contribute to finish!",
                    )
                }
                refreshBootstrap()
            } catch (err: Exception) {
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
            }
        }
    }

    fun toggleAutopilot() {
        if (isAutopilotBusy) return
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        val current = _state.value.player?.autopilotEnabled ?: false
        val target = !current
        isAutopilotBusy = true
        viewModelScope.launch {
            try {
                val updated = api.setAutopilot(url, token, target)
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                _state.update {
                    it.copy(
                        player = updated,
                        bannerMessage = if (updated.autopilotEnabled) {
                            "Pocket Autopilot ON (60% yield on movement; skips Relics)"
                        } else {
                            "Pocket Autopilot OFF"
                        },
                    )
                }
            } catch (err: Exception) {
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                _state.update { it.copy(bannerMessage = formatError(err)) }
            } finally {
                isAutopilotBusy = false
            }
        }
    }

    fun submitFeedback(
        kind: String,
        message: String,
        includeHex: Boolean,
        onDone: (Boolean, String) -> Unit,
    ) {
        val token = _state.value.token ?: return onDone(false, "Not signed in")
        val url = _state.value.serverUrl
        val gps = _state.value.gpsStatus.name.lowercase()
        viewModelScope.launch {
            _state.update { it.copy(isSettingsBusy = true, settingsFeedback = null) }
            try {
                val res = api.submitFeedback(
                    url,
                    token,
                    nl.yurick.civ.data.FeedbackRequest(
                        kind = kind,
                        message = message.trim(),
                        appVersion = BuildConfig.VERSION_NAME,
                        appBuild = BuildConfig.VERSION_CODE,
                        gpsStatus = gps,
                        includeHex = includeHex,
                    ),
                )
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                _state.update {
                    it.copy(
                        isSettingsBusy = false,
                        settingsFeedback = res.message.ifBlank { "Feedback saved — thanks!" },
                    )
                }
                onDone(true, res.message.ifBlank { "Feedback saved — thanks!" })
            } catch (err: Exception) {
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                val msg = formatError(err)
                _state.update { it.copy(isSettingsBusy = false, settingsFeedback = msg) }
                onDone(false, msg)
            }
        }
    }

    fun depositWarehouse(structureId: String, amount: Resources) {
        transferWarehouse(structureId, amount, isDeposit = true)
    }

    fun withdrawWarehouse(structureId: String, amount: Resources) {
        transferWarehouse(structureId, amount, isDeposit = false)
    }

    fun refuelPowerPlant(structureId: String, wood: Int, coal: Int) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val res = api.refuelPowerPlant(url, token, structureId, wood, coal)
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                val parts = buildList {
                    if (res.woodAdded > 0) add("${res.woodAdded}W")
                    if (res.coalAdded > 0) add("${res.coalAdded}C")
                }.joinToString(" + ")
                _state.update { prev ->
                    prev.copy(
                        isSyncing = false,
                        player = res.player,
                        structuresById = prev.structuresById + (res.structure.id to res.structure),
                        selectedSheet = if (prev.selectedSheet is SelectedSheet.Structure && prev.selectedSheet.structure.id == res.structure.id) {
                            SelectedSheet.Structure(res.structure)
                        } else prev.selectedSheet,
                        bannerMessage = "Refueled Power Plant ($parts, +${res.eraScoreGained} Era)!",
                    )
                }
            } catch (err: Exception) {
                _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
            }
        }
    }

    private fun transferWarehouse(structureId: String, amount: Resources, isDeposit: Boolean) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val res = if (isDeposit) {
                    api.depositWarehouse(url, token, structureId, amount)
                } else {
                    api.withdrawWarehouse(url, token, structureId, amount)
                }
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                val verb = if (isDeposit) "Stored" else "Withdrew"
                val t = res.transferred
                val parts = buildList {
                    if (t.food > 0) add("${t.food}F")
                    if (t.wood > 0) add("${t.wood}W")
                    if (t.stone > 0) add("${t.stone}S")
                }.joinToString(" ")
                _state.update { prev ->
                    prev.copy(
                        isSyncing = false,
                        player = res.player,
                        structuresById = prev.structuresById + (res.structure.id to res.structure),
                        selectedSheet = SelectedSheet.Structure(res.structure),
                        bannerMessage = "$verb $parts in your Warehouse locker",
                    )
                }
            } catch (err: Exception) {
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
            }
        }
    }

    fun collectStructure(structureId: String) {
        val token = _state.value.token ?: return
        val url = _state.value.serverUrl
        viewModelScope.launch {
            _state.update { it.copy(isSyncing = true) }
            try {
                val res = api.collectStructure(url, token, structureId)
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                SoundEffects.soundForStructureKind(res.structure.kind)?.let {
                    SoundEffects.play(getApplication(), it, _state.value.settings.soundEffectsEnabled, _state.value.settings.sfxVolume)
                }
                emitFloatingResources(res.collected, res.coinsGained, res.eraScoreGained)
                notifiedReachableKeys.remove("struct:$structureId")
                val c = res.collected
                val parts = buildList {
                    if (c.food > 0) add("+${c.food}F")
                    if (c.wood > 0) add("+${c.wood}W")
                    if (c.stone > 0) add("+${c.stone}S")
                    if (c.science > 0) add("+${c.science} Sci")
                    if (res.coinsGained > 0) add("+${res.coinsGained}c")
                }.joinToString(" ")
                val o = res.ownersDelivered
                val ownerParts = buildList {
                    if (o.food > 0) add("${o.food}F")
                    if (o.wood > 0) add("${o.wood}W")
                    if (o.stone > 0) add("${o.stone}S")
                    if (o.science > 0) add("${o.science} Sci")
                    if (res.ownersCoinsDelivered > 0) add("${res.ownersCoinsDelivered}c")
                }.joinToString(" ")
                val courierNote = if (ownerParts.isNotBlank()) " • Delivered $ownerParts to owners" else ""
                _state.update { prev ->
                    prev.copy(
                        isSyncing = false,
                        player = res.player,
                        structuresById = prev.structuresById + (res.structure.id to res.structure),
                        selectedSheet = SelectedSheet.Structure(res.structure),
                        bannerMessage = "Collected $parts (+${res.eraScoreGained} Era)$courierNote",
                    )
                }
            } catch (err: Exception) {
                if (_state.value.token != token || _state.value.serverUrl != url) return@launch
                _state.update { it.copy(isSyncing = false, bannerMessage = formatError(err)) }
            }
        }
    }

    fun dismissClaimCelebration() {
        _state.update { it.copy(pendingClaimCelebration = null) }
    }

    fun dismissTrailCompletion() {
        _state.update { it.copy(pendingTrailCompletion = null) }
    }

    fun dismissCalamityCelebration() {
        _state.update { it.copy(pendingCalamityCelebration = null) }
    }

    fun dismissSafetyDisclaimer() {
        val updated = _state.value.settings.copy(lastSeenDisclaimerVersion = BuildConfig.VERSION_CODE)
        sessionStore.saveSettings(updated)
        _state.update { it.copy(settings = updated, showSafetyDisclaimer = false) }
    }

    private fun emitFloatingResources(
        res: nl.yurick.civ.data.Resources,
        coins: Int,
        era: Int,
    ) {
        val items = buildList {
            if (res.food > 0) add(R.drawable.hud_food to "+${res.food}")
            if (res.wood > 0) add(R.drawable.hud_wood to "+${res.wood}")
            if (res.stone > 0) add(R.drawable.hud_stone to "+${res.stone}")
            if (res.coal > 0) add(R.drawable.hud_coal to "+${res.coal}")
            if (res.science > 0) add(R.drawable.hud_science to "+${res.science}")
            if (coins > 0) add(R.drawable.hud_coin to "+${coins}c")
            if (era > 0) add(R.drawable.hud_era to "+${era}")
        }.take(4).map { (icon, lbl) -> FloatingRewardVfx(id = nextFloatingRewardId++, iconRes = icon, label = lbl) }
        if (items.isEmpty()) return
        val ids = items.map { it.id }.toSet()
        _state.update { prev -> prev.copy(floatingRewards = prev.floatingRewards + items) }
        viewModelScope.launch {
            kotlinx.coroutines.delay(950L)
            _state.update { prev -> prev.copy(floatingRewards = prev.floatingRewards.filterNot { it.id in ids }) }
        }
    }

    fun clearBanner() {
        _state.update { it.copy(bannerMessage = null) }
    }

    private fun playProximityCueIfNeeded(state: GameUiState, res: LocationResponse, nowMs: Long) {
        if (!state.settings.soundEffectsEnabled) return
        val inRange = state.inRangeH3
        val currentKeys = mutableSetOf<String>()
        var chosenSound: CivSound? = null

        if (res.milestonesUnlocked.isNotEmpty() || res.events.any { it.eventType == "TrailCompleted" }) {
            chosenSound = CivSound.MILESTONE_FANFARE
        }

        if (inRange.isNotEmpty()) {
            for (f in state.findingsById.values) {
                if (f.h3Index !in inRange) continue
                val key = "finding:${f.id}"
                currentKeys.add(key)
                if (key !in notifiedReachableKeys && chosenSound == null) {
                    chosenSound = CivSound.TREASURE_SPARKLE
                }
            }
            for (w in state.wanderingSpawnsById.values) {
                if (w.h3Index !in inRange) continue
                val key = "wandering:${w.id}"
                currentKeys.add(key)
                if (key !in notifiedReachableKeys && chosenSound == null) {
                    chosenSound = CivSound.TREASURE_SPARKLE
                }
            }
            val trail = state.activeTrail
            if (trail != null && trail.currentStep < trail.waypoints.size) {
                val wp = trail.waypoints[trail.currentStep]
                if (wp.h3Index in inRange) {
                    val key = "trail:${trail.id}:${trail.currentStep}"
                    currentKeys.add(key)
                    if (key !in notifiedReachableKeys && chosenSound == null) {
                        chosenSound = CivSound.TREASURE_SPARKLE
                    }
                }
            }
            for (s in state.structuresById.values) {
                if (s.h3Index !in inRange || !s.hasCollectibleOutput(nowMs, state.player?.id)) continue
                val key = "struct:${s.id}"
                currentKeys.add(key)
                if (key !in notifiedReachableKeys && chosenSound == null) {
                    chosenSound = SoundEffects.soundForStructureKind(s.kind)
                }
            }
            for (h in state.hexesById.values) {
                if (h.h3Index !in inRange || !h.isActive || h.resourceNode == null) continue
                val ready = h.nextHarvestAt.isNullOrBlank() ||
                    (runCatching { java.time.Instant.parse(h.nextHarvestAt).toEpochMilli() }.getOrDefault(0L) <= nowMs)
                if (!ready) continue
                val key = "hex:${h.h3Index}"
                currentKeys.add(key)
                if (key !in notifiedReachableKeys && chosenSound == null) {
                    chosenSound = SoundEffects.soundForResourceNode(h.resourceNode)
                }
            }
        }

        notifiedReachableKeys.retainAll(currentKeys)
        notifiedReachableKeys.addAll(currentKeys)
        chosenSound?.let { SoundEffects.play(getApplication(), it, true, state.settings.sfxVolume) }
    }

    private fun formatError(err: Exception): String = when (err) {
        is ApiException -> err.message
        else -> err.message ?: "Network error"
    }
}

internal fun resolveGpsStatus(
    res: LocationResponse,
    accuracyM: Float? = null,
): Pair<GpsStatus, String> {
    val accTag = accuracyM?.let { " (±${it.toInt()}m)" } ?: ""
    return when {
        res.movementAccepted || res.locationRevalidated ->
            GpsStatus.VERIFIED to "GPS verified$accTag"
        res.player.lastH3.isNullOrBlank() ->
            GpsStatus.REANCHORING to "Re-anchoring — walk ~15m to verify$accTag"
        else ->
            GpsStatus.REANCHORING to "Re-anchoring GPS$accTag"
    }
}

internal fun resolveLocationBanner(
    res: LocationResponse,
    movementBanner: String?,
    prevBanner: String?,
): String? = if (res.movementAccepted) movementBanner else prevBanner
