package nl.yurick.civ.ui

import android.Manifest
import android.content.Context
import android.content.pm.PackageManager
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.Canvas
import android.graphics.Paint
import android.graphics.Path
import android.util.DisplayMetrics
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.Image
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.DirectionsWalk
import androidx.compose.material.icons.filled.KeyboardArrowDown
import androidx.compose.material.icons.filled.KeyboardArrowUp
import androidx.compose.material.icons.filled.MyLocation
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.FloatingActionButton
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.SmallFloatingActionButton
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.Path as ComposePath
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.core.content.ContextCompat
import androidx.core.view.ViewCompat
import androidx.core.view.WindowInsetsCompat
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import nl.yurick.civ.BuildConfig
import nl.yurick.civ.R
import nl.yurick.civ.data.LatLngDto
import nl.yurick.civ.data.MapLibreAuth
import nl.yurick.civ.data.StructureBlueprints
import nl.yurick.civ.data.resolvedBackpackCap
import nl.yurick.civ.data.resolvedBackpackUsed
import nl.yurick.civ.location.CompassTracker
import nl.yurick.civ.location.ExplorationForegroundService
import nl.yurick.civ.location.LocationTracker
import nl.yurick.civ.map.GeoJsonBuilder
import org.maplibre.android.camera.CameraPosition
import org.maplibre.android.camera.CameraUpdateFactory
import org.maplibre.android.geometry.LatLng
import org.maplibre.android.maps.MapLibreMap
import org.maplibre.android.maps.MapView
import org.maplibre.android.maps.Style
import org.maplibre.android.style.expressions.Expression
import org.maplibre.android.style.layers.CircleLayer
import org.maplibre.android.style.layers.FillLayer
import org.maplibre.android.style.layers.LineLayer
import org.maplibre.android.style.layers.Property
import org.maplibre.android.style.layers.PropertyFactory.circleBlur
import org.maplibre.android.style.layers.PropertyFactory.circleColor
import org.maplibre.android.style.layers.PropertyFactory.circleOpacity
import org.maplibre.android.style.layers.PropertyFactory.circlePitchAlignment
import org.maplibre.android.style.layers.PropertyFactory.circleRadius
import org.maplibre.android.style.layers.PropertyFactory.circleStrokeColor
import org.maplibre.android.style.layers.PropertyFactory.circleStrokeOpacity
import org.maplibre.android.style.layers.PropertyFactory.circleStrokeWidth
import org.maplibre.android.style.layers.PropertyFactory.circleTranslate
import org.maplibre.android.style.layers.PropertyFactory.fillColor
import org.maplibre.android.style.layers.PropertyFactory.fillOpacity
import org.maplibre.android.style.layers.PropertyFactory.fillPattern
import org.maplibre.android.style.layers.PropertyFactory.iconAllowOverlap
import org.maplibre.android.style.layers.PropertyFactory.iconAnchor
import org.maplibre.android.style.layers.PropertyFactory.iconIgnorePlacement
import org.maplibre.android.style.layers.PropertyFactory.iconImage
import org.maplibre.android.style.layers.PropertyFactory.iconOffset
import org.maplibre.android.style.layers.PropertyFactory.iconOpacity
import org.maplibre.android.style.layers.PropertyFactory.iconRotate
import org.maplibre.android.style.layers.PropertyFactory.iconRotationAlignment
import org.maplibre.android.style.layers.PropertyFactory.iconSize
import org.maplibre.android.style.layers.PropertyFactory.iconTranslate
import org.maplibre.android.style.layers.PropertyFactory.lineBlur
import org.maplibre.android.style.layers.PropertyFactory.lineCap
import org.maplibre.android.style.layers.PropertyFactory.lineColor
import org.maplibre.android.style.layers.PropertyFactory.lineDasharray
import org.maplibre.android.style.layers.PropertyFactory.lineJoin
import org.maplibre.android.style.layers.PropertyFactory.lineOpacity
import org.maplibre.android.style.layers.PropertyFactory.lineWidth
import org.maplibre.android.style.layers.PropertyFactory.textColor
import org.maplibre.android.style.layers.PropertyFactory.textField
import org.maplibre.android.style.layers.PropertyFactory.textFont
import org.maplibre.android.style.layers.PropertyFactory.textHaloColor
import org.maplibre.android.style.layers.PropertyFactory.textHaloWidth
import org.maplibre.android.style.layers.PropertyFactory.textOptional
import org.maplibre.android.style.layers.PropertyFactory.textSize
import org.maplibre.android.style.layers.SymbolLayer
import org.maplibre.android.style.sources.GeoJsonSource
import java.net.URI
import java.util.Locale
import kotlin.math.abs
import kotlin.math.roundToInt

private const val SRC_HEXES = "civ-hexes-src"
private const val SRC_TERRITORY = "civ-territory-src"
private const val SRC_TERRITORY_ORPHANS = "civ-territory-orphans-src"
private const val SRC_TERRITORY_PREVIEW = "civ-territory-preview-src"
private const val SRC_MARKET_VALID = "civ-market-valid-src"
private const val SRC_HOME_PLACE_RING = "civ-home-place-ring-src"
private const val SRC_RELOCATE_RING = "civ-relocate-ring-src"
private const val SRC_PLACES = "civ-places-src"
private const val SRC_RESOURCES = "civ-resources-src"
private const val SRC_SHROUD = "civ-shroud-src"
private const val SRC_FOG = "civ-fog-src"
private const val SRC_HARVEST_PIPS = "civ-harvest-pips-src"
private const val SRC_CLAIMED_RELICS = "civ-claimed-relics-src"
private const val SRC_FINDINGS = "civ-findings-src"
private const val SRC_WANDERING = "civ-wandering-src"
private const val SRC_TRAIL_LINE = "civ-trail-line-src"
private const val SRC_TRAIL_POINTS = "civ-trail-points-src"
private const val SRC_STORMS = "civ-storms-src"
private const val SRC_STRUCTURES = "civ-structures-src"
private const val SRC_PLAYERS = "civ-players-src"
private const val SRC_SELF = "civ-self-src"
private const val IMG_HEADING = "civ-player-heading"
private const val IMG_FOG_PATTERN = "civ-fog-pattern"
private const val IMG_FOG_WISPS = "civ-fog-wisps"

private val RESOURCE_OVERLAY_SPRITES: Map<String, Int> = mapOf(
    "res_tree_oak" to R.drawable.res_tree_oak,
    "res_tree_pine" to R.drawable.res_tree_pine,
    "res_rock_boulder" to R.drawable.res_rock_boulder,
    "res_rock_quarry" to R.drawable.res_rock_quarry,
    "res_ore_coal" to R.drawable.res_ore_coal,
    "res_food_wheat" to R.drawable.res_food_wheat,
    "res_food_berries" to R.drawable.res_food_berries,
    "res_food_cow" to R.drawable.res_food_cow,
    "res_food_fish" to R.drawable.res_food_fish,
    "res_science_study" to R.drawable.res_science_study,
)

private fun hasAnyLocationPermission(context: Context): Boolean =
    ContextCompat.checkSelfPermission(context, Manifest.permission.ACCESS_FINE_LOCATION) ==
        PackageManager.PERMISSION_GRANTED ||
        ContextCompat.checkSelfPermission(context, Manifest.permission.ACCESS_COARSE_LOCATION) ==
        PackageManager.PERMISSION_GRANTED

@Composable
fun WorldMapScreen(
    state: GameUiState,
    viewModel: GameViewModel,
) {
    val context = LocalContext.current
    val lifecycleOwner = LocalLifecycleOwner.current
    val snackbarHostState = remember { SnackbarHostState() }

    val latestState by rememberUpdatedState(state)
    var mapStyleReady by remember { mutableStateOf<Style?>(null) }
    var mapRef by remember { mutableStateOf<MapLibreMap?>(null) }

    var hasLocationPermission by remember {
        mutableStateOf(hasAnyLocationPermission(context))
    }
    val permissionLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.RequestMultiplePermissions(),
    ) { perms ->
        hasLocationPermission = perms[Manifest.permission.ACCESS_FINE_LOCATION] == true ||
            perms[Manifest.permission.ACCESS_COARSE_LOCATION] == true
    }

    LaunchedEffect(Unit) {
        if (!hasLocationPermission) {
            permissionLauncher.launch(
                arrayOf(
                    Manifest.permission.ACCESS_FINE_LOCATION,
                    Manifest.permission.ACCESS_COARSE_LOCATION,
                ),
            )
        }
    }

    val tracker = remember { LocationTracker(context) }
    LaunchedEffect(
        hasLocationPermission,
        state.settings.backgroundTrackingEnabled,
        state.isBackgroundRunning,
    ) {
        if (hasLocationPermission && state.settings.backgroundTrackingEnabled && !state.isBackgroundRunning) {
            ExplorationForegroundService.start(context)
        }
    }

    DisposableEffect(
        hasLocationPermission,
        state.isBackgroundRunning,
        state.settings.gpsIntervalMode,
    ) {
        if (hasLocationPermission && !state.isBackgroundRunning) {
            tracker.start(intervalMode = state.settings.gpsIntervalMode) { loc ->
                viewModel.reportLocation(loc.latitude, loc.longitude, loc.accuracy)
            }
        } else {
            tracker.stop()
        }
        onDispose { tracker.stop() }
    }

    LaunchedEffect(
        mapRef,
        state.gpsLat,
        state.gpsLon,
        state.hasCenteredOnLiveGps,
    ) {
        val map = mapRef ?: return@LaunchedEffect
        if (state.hasCenteredOnLiveGps) return@LaunchedEffect
        val lat = state.gpsLat ?: return@LaunchedEffect
        val lon = state.gpsLon ?: return@LaunchedEffect
        viewModel.markCenteredOnLiveGps()
        map.animateCamera(
            CameraUpdateFactory.newCameraPosition(
                CameraPosition.Builder()
                    .target(LatLng(lat, lon))
                    .zoom(15.8)
                    .tilt(state.cameraTilt)
                    .bearing(state.cameraBearing)
                    .build(),
            ),
            500,
        )
    }

    var lastHeadingCamera by remember { mutableStateOf<Float?>(null) }
    LaunchedEffect(mapRef, state.headingDeg, state.settings.headingUpCamera) {
        val map = mapRef ?: return@LaunchedEffect
        if (!state.settings.headingUpCamera) {
            lastHeadingCamera = null
            return@LaunchedEffect
        }
        val prev = lastHeadingCamera
        val diff = if (prev == null) 180f else {
            abs(((state.headingDeg - prev + 540f) % 360f) - 180f)
        }
        if (diff >= 4f) {
            lastHeadingCamera = state.headingDeg
            map.animateCamera(CameraUpdateFactory.bearingTo(state.headingDeg.toDouble()), 200)
        }
    }

    LaunchedEffect(
        mapRef,
        state.displayLat,
        state.displayLon,
        state.hasCenteredOnLiveGps,
        state.hasCenteredOnBootstrap,
    ) {
        val map = mapRef ?: return@LaunchedEffect
        val lat = state.displayLat ?: return@LaunchedEffect
        val lon = state.displayLon ?: return@LaunchedEffect
        if (!state.hasCenteredOnLiveGps && !state.hasCenteredOnBootstrap && state.cameraLat == null) {
            viewModel.markCenteredOnBootstrap()
            map.moveCamera(
                CameraUpdateFactory.newCameraPosition(
                    CameraPosition.Builder()
                        .target(LatLng(lat, lon))
                        .zoom(15.8)
                        .tilt(state.cameraTilt)
                        .bearing(state.cameraBearing)
                        .build(),
                ),
            )
        }
    }

    val compass = remember { CompassTracker(context) }
    DisposableEffect(Unit) {
        compass.start { deg ->
            viewModel.updateHeading(deg)
        }
        onDispose { compass.stop() }
    }

    LaunchedEffect(state.token) {
        if (state.token == null) return@LaunchedEffect
        while (true) {
            kotlinx.coroutines.delay(60_000)
            viewModel.refreshBootstrap()
        }
    }

    LaunchedEffect(state.bannerMessage) {
        val msg = state.bannerMessage ?: return@LaunchedEffect
        snackbarHostState.showSnackbar(msg)
        viewModel.clearBanner()
    }

    val mapView = remember {
        MapView(context).apply { onCreate(null) }
    }

    DisposableEffect(lifecycleOwner, mapView) {
        val observer = LifecycleEventObserver { _, event ->
            when (event) {
                Lifecycle.Event.ON_START -> mapView.onStart()
                Lifecycle.Event.ON_RESUME -> {
                    mapView.onResume()
                    val granted = hasAnyLocationPermission(context)
                    hasLocationPermission = granted
                    if (granted && !latestState.isBackgroundRunning) {
                        tracker.requestImmediateFix { loc ->
                            viewModel.reportLocation(loc.latitude, loc.longitude, loc.accuracy)
                        }
                    }
                    viewModel.refreshBootstrap()
                }
                Lifecycle.Event.ON_PAUSE -> mapView.onPause()
                Lifecycle.Event.ON_STOP -> mapView.onStop()
                Lifecycle.Event.ON_DESTROY -> mapView.onDestroy()
                else -> Unit
            }
        }
        lifecycleOwner.lifecycle.addObserver(observer)
        onDispose {
            lifecycleOwner.lifecycle.removeObserver(observer)
        }
    }

    val activeCellsKey = remember(state.hexesById) {
        state.hexesById.values
            .asSequence()
            .filter { it.isActive }
            .map { it.h3Index }
            .sorted()
            .joinToString(",")
    }
    var tileRefreshNonce by remember { mutableIntStateOf(0) }
    var lastActiveCellsKey by remember { mutableStateOf<String?>(null) }
    LaunchedEffect(state.serverUrl, state.token) {
        MapLibreAuth.setCredentials(state.serverUrl, state.token)
    }
    LaunchedEffect(activeCellsKey) {
        if (lastActiveCellsKey != null && lastActiveCellsKey != activeCellsKey) {
            tileRefreshNonce++
        }
        lastActiveCellsKey = activeCellsKey
    }
    LaunchedEffect(mapRef, tileRefreshNonce, state.serverUrl, state.token) {
        val map = mapRef ?: return@LaunchedEffect
        if (tileRefreshNonce <= 0) return@LaunchedEffect
        val tileBase = latestState.serverUrl.trimEnd('/').ifBlank { BuildConfig.DEFAULT_API_BASE_URL }
        MapLibreAuth.setCredentials(tileBase, latestState.token)
        val styleJson = context.assets.open("civ_map_style.json").bufferedReader().use { it.readText() }
            .replace("__TILE_BASE_URL__", tileBase)
            .replace("__TILE_NONCE__", tileRefreshNonce.toString())
        map.setStyle(Style.Builder().fromJson(styleJson)) { style ->
            initLayers(context, style, latestState, tileBase, tileRefreshNonce)
            mapStyleReady = style
        }
    }

    LaunchedEffect(
        mapStyleReady,
        state.inRangeH3,
        state.hexesById,
        state.findingsById,
        state.wanderingSpawnsById,
        state.activeTrail,
        state.activeStormsById,
        state.claimedRareRelics,
        state.structuresById,
        state.territory,
        state.selectedSheet,
        state.previewBuildKind,
        state.relocatingStructureId,
        state.nearbyPlayers,
        state.currentH3,
        state.player,
        state.homePlaceH3,
        state.seasonTheme,
    ) {
        val style = mapStyleReady ?: return@LaunchedEffect
        syncWorldSources(style, state)
    }

    LaunchedEffect(
        mapStyleReady,
        state.displayLat,
        state.displayLon,
        state.headingDeg,
        state.player?.avatarSpriteKey,
        state.currentH3,
        state.nearbyPlayers,
    ) {
        val style = mapStyleReady ?: return@LaunchedEffect
        val hasCoLocatedAlly = state.currentH3 != null && state.nearbyPlayers.any { it.h3Index == state.currentH3 }
        style.getSourceAs<GeoJsonSource>(SRC_SELF)
            ?.setGeoJson(
                GeoJsonBuilder.buildSelfMarkerGeoJson(
                    state.displayLat,
                    state.displayLon,
                    state.headingDeg,
                    state.player?.avatarSpriteKey.orEmpty(),
                    hasCoLocatedAlly = hasCoLocatedAlly,
                ),
            )
    }

    val pulseTransition = rememberInfiniteTransition(label = "selfBeaconPulse")
    val pulseProgress by pulseTransition.animateFloat(
        initialValue = 0f,
        targetValue = 1f,
        animationSpec = infiniteRepeatable(
            animation = tween(durationMillis = 1800, easing = FastOutSlowInEasing),
            repeatMode = RepeatMode.Restart,
        ),
        label = "selfPulseProgress",
    )
    LaunchedEffect(mapStyleReady, pulseProgress) {
        val style = mapStyleReady ?: return@LaunchedEffect
        style.getLayerAs<CircleLayer>("self-pulse-ring")?.setProperties(
            circleRadius(11.0f + pulseProgress * 15.0f),
            circleOpacity((1f - pulseProgress) * 0.36f),
            circleStrokeOpacity((1f - pulseProgress) * 0.65f),
        )
    }

    var showRelicVault by rememberSaveable { mutableStateOf(false) }
    var showSocialHub by rememberSaveable { mutableStateOf(false) }
    var showTechTree by rememberSaveable { mutableStateOf(false) }
    var hudExpanded by rememberSaveable { mutableStateOf(false) }

    val haptic = LocalHapticFeedback.current
    val homeId = state.player?.homeStructureId ?: state.territory.homeStructureId
    val homeStruct = homeId?.let { state.structuresById[it] }
    val homeCenter = homeStruct?.let { state.hexesById[it.h3Index]?.takeIf { hex -> hex.isActive }?.center }
    val techHasBadge = state.techTree?.techs?.any { it.canResearch } == true
    val hubHasBadge = (state.socialHub?.contracts?.any { it.progress >= it.target && !it.claimed } == true) ||
        state.activeStormsById.isNotEmpty()
    val showFooterStatus = LocalConfiguration.current.screenHeightDp >= 520

    Box(modifier = Modifier.fillMaxSize()) {
        Column(modifier = Modifier.fillMaxSize()) {
            // 1. Docked warm-parchment Top Bar (extends cleanly behind status bar)
            TopHudBar(
                state = state,
                hudExpanded = hudExpanded,
                showCompactSummaryInDrawer = !showFooterStatus,
                onToggleExpanded = { hudExpanded = !hudExpanded },
                onRefresh = viewModel::refreshBootstrap,
                onRefreshGps = {
                    if (hasLocationPermission) {
                        tracker.requestImmediateFix { loc ->
                            viewModel.reportLocation(loc.latitude, loc.longitude, loc.accuracy)
                        }
                    }
                },
                onOpenSettings = viewModel::openSettings,
                onOpenRelicVault = { showRelicVault = true },
            )

            // 2. Unobstructed Framed Center Map Viewport
            Box(
                modifier = Modifier
                    .weight(1f)
                    .fillMaxWidth(),
            ) {
                AndroidView(
                    modifier = Modifier.fillMaxSize(),
                    factory = {
                        mapView.getMapAsync { map ->
                            mapRef = map
                            map.setMinZoomPreference(8.0)
                            map.uiSettings.isCompassEnabled = false
                            val density = context.resources.displayMetrics.density
                            val padPx = (8 * density).roundToInt()
                            map.uiSettings.setLogoMargins(padPx, 0, 0, padPx)
                            map.uiSettings.setAttributionMargins(
                                padPx + (92 * density).roundToInt(),
                                0,
                                0,
                                padPx,
                            )

                            val initLat = latestState.cameraLat ?: latestState.displayLat ?: 52.016
                            val initLon = latestState.cameraLon ?: latestState.displayLon ?: 4.395
                            val initZoom = when {
                                latestState.cameraLat != null -> latestState.cameraZoom
                                latestState.displayLat != null -> 15.8
                                else -> 14.5
                            }
                            map.cameraPosition = CameraPosition.Builder()
                                .target(LatLng(initLat, initLon))
                                .zoom(initZoom)
                                .tilt(latestState.cameraTilt)
                                .bearing(latestState.cameraBearing)
                                .build()
                            if (latestState.displayLat != null && !latestState.hasCenteredOnBootstrap) {
                                viewModel.markCenteredOnBootstrap()
                            }

                            map.addOnCameraIdleListener {
                                val pos = map.cameraPosition
                                val target = pos.target ?: return@addOnCameraIdleListener
                                val prevLat = latestState.cameraLat
                                val prevLon = latestState.cameraLon
                                if (prevLat == null || prevLon == null ||
                                    abs(target.latitude - prevLat) > 1e-6 ||
                                    abs(target.longitude - prevLon) > 1e-6 ||
                                    abs(pos.zoom - latestState.cameraZoom) > 1e-3 ||
                                    abs(pos.tilt - latestState.cameraTilt) > 0.1 ||
                                    abs(pos.bearing - latestState.cameraBearing) > 0.1
                                ) {
                                    viewModel.updateCameraPosition(
                                        lat = target.latitude,
                                        lon = target.longitude,
                                        zoom = pos.zoom,
                                        tilt = pos.tilt,
                                        bearing = pos.bearing,
                                    )
                                }
                            }

                            val tileBase = latestState.serverUrl.trimEnd('/').ifBlank { BuildConfig.DEFAULT_API_BASE_URL }
                            MapLibreAuth.setCredentials(tileBase, latestState.token)
                            val styleJson = context.assets.open("civ_map_style.json").bufferedReader().use { it.readText() }
                                .replace("__TILE_BASE_URL__", tileBase)
                                .replace("__TILE_NONCE__", tileRefreshNonce.toString())
                            map.setStyle(Style.Builder().fromJson(styleJson)) { style ->
                                initLayers(context, style, latestState, tileBase, tileRefreshNonce)
                                mapStyleReady = style
                            }

                            map.addOnMapClickListener { latLng ->
                                val relocId = latestState.relocatingStructureId
                                if (relocId != null) {
                                    val pt = map.projection.toScreenLocation(latLng)
                                    val hex = map.queryRenderedFeatures(pt, "hex-hit-layer").firstOrNull()
                                    if (hex != null && hex.hasProperty("h3_index")) {
                                        viewModel.relocateStructure(relocId, hex.getStringProperty("h3_index"))
                                    }
                                } else {
                                    handleMapFeatureTap(map, latLng, viewModel)
                                }
                                true
                            }
                        }
                        mapView
                    },
                )

                // Single map-contextual Compass pill (bottom-right)
                SmallFloatingActionButton(
                    onClick = {
                        val map = mapRef
                        if (!state.settings.headingUpCamera && map != null && abs(state.cameraBearing) > 2.0) {
                            map.animateCamera(CameraUpdateFactory.bearingTo(0.0), 250)
                        } else {
                            viewModel.toggleHeadingUpCamera()
                        }
                    },
                    containerColor = if (state.settings.headingUpCamera) {
                        MaterialTheme.colorScheme.primaryContainer
                    } else {
                        Color(0xFFF6F0E2).copy(alpha = 0.94f)
                    },
                    contentColor = Color(0xFF3E2A1A),
                    modifier = Modifier
                        .align(Alignment.BottomEnd)
                        .padding(end = 12.dp, bottom = 12.dp),
                ) {
                    Column(
                        horizontalAlignment = Alignment.CenterHorizontally,
                        verticalArrangement = Arrangement.Center,
                    ) {
                        Canvas(modifier = Modifier.size(width = 10.dp, height = 6.dp)) {
                            val tri = ComposePath().apply {
                                moveTo(size.width / 2f, 0f)
                                lineTo(size.width, size.height)
                                lineTo(0f, size.height)
                                close()
                            }
                            drawPath(tri, color = Color(0xFFD32F2F))
                        }
                        Text(
                            text = compassShortLabel(state.headingDeg),
                            style = MaterialTheme.typography.labelMedium,
                            fontWeight = FontWeight.Bold,
                        )
                    }
                }

                // Centered contextual Quick-Action pill / Relocate banner + Snackbars
                val quickAction = remember(
                    state.selectedSheet,
                    state.isSyncing,
                    state.inRangeH3,
                    state.findingsById,
                    state.structuresById,
                    state.hexesById,
                ) {
                    resolveQuickFieldAction(state)
                }
                Column(
                    modifier = Modifier
                        .align(Alignment.BottomCenter)
                        .padding(start = 16.dp, end = 68.dp, bottom = 12.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                    horizontalAlignment = Alignment.CenterHorizontally,
                ) {
                    SnackbarHost(hostState = snackbarHostState)
                    if (state.relocatingStructureId != null) {
                        Surface(
                            color = Color(0xFFFFF3C4),
                            shape = MaterialTheme.shapes.large,
                            border = BorderStroke(1.dp, Color(0xFF3E2A1A)),
                        ) {
                            Row(
                                modifier = Modifier.padding(horizontal = 12.dp, vertical = 6.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(8.dp),
                            ) {
                                Text(
                                    text = "Tap a hex inside ring (k<=2) to relocate (15c)",
                                    style = MaterialTheme.typography.labelMedium,
                                    fontWeight = FontWeight.Bold,
                                    color = Color(0xFF5D3A00),
                                    modifier = Modifier.weight(1f, fill = false),
                                )
                                TextButton(onClick = viewModel::cancelRelocate) {
                                    Text("Cancel", fontWeight = FontWeight.Bold)
                                }
                            }
                        }
                    } else if (quickAction != null) {
                        Button(
                            onClick = {
                                haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                                when (quickAction) {
                                    is QuickFieldAction.ClaimFinding -> viewModel.claimFinding(quickAction.findingId)
                                    is QuickFieldAction.ClaimWandering -> viewModel.claimWanderingSpawn(quickAction.spawnId)
                                    is QuickFieldAction.ResolveStorm -> viewModel.resolveStorm(quickAction.stormId)
                                    is QuickFieldAction.HarvestFarm -> viewModel.harvestFarm(quickAction.structureId)
                                    is QuickFieldAction.HarvestHex -> viewModel.harvestHex(quickAction.h3Index)
                                }
                            },
                            shape = MaterialTheme.shapes.extraLarge,
                        ) {
                            Image(
                                painter = painterResource(quickAction.iconRes),
                                contentDescription = null,
                                modifier = Modifier.size(22.dp),
                            )
                            Spacer(modifier = Modifier.width(8.dp))
                            Text(
                                text = quickAction.label,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                fontWeight = FontWeight.Bold,
                            )
                        }
                    }
                }

                state.activeTrail?.let { trail ->
                    val currentWp = trail.waypoints.getOrNull(trail.currentStep)
                    Surface(
                        color = Color(0xFF0B3D38),
                        shape = MaterialTheme.shapes.large,
                        border = BorderStroke(1.5.dp, Color(0xFF00E5FF)),
                        shadowElevation = 6.dp,
                        modifier = Modifier
                            .align(Alignment.TopStart)
                            .padding(start = 12.dp, top = 10.dp),
                    ) {
                        Row(
                            modifier = Modifier.padding(horizontal = 12.dp, vertical = 8.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(10.dp),
                        ) {
                            Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(5.dp),
                                ) {
                                    for (i in 0 until trail.waypoints.size) {
                                        val dotColor = when {
                                            i < trail.currentStep -> Color(0xFF66BB6A)
                                            i == trail.currentStep -> Color(0xFFFFD54F)
                                            else -> Color(0xFF00E5FF)
                                        }
                                        Box(
                                            modifier = Modifier
                                                .size(9.dp)
                                                .background(dotColor, androidx.compose.foundation.shape.CircleShape),
                                        )
                                    }
                                    Text(
                                        text = "Beacon ${minOf(trail.currentStep + 1, trail.waypoints.size)}/${trail.waypoints.size}" +
                                            (currentWp?.let { " • ${it.label}" } ?: "") +
                                            " • ${trail.remainingMinutes()}m",
                                        color = Color.White,
                                        style = MaterialTheme.typography.labelMedium,
                                        fontWeight = FontWeight.Bold,
                                    )
                                }
                                Text(
                                    text = "Step onto hex • Reward: +${trail.rewardCoins}c +${trail.rewardScience} Sci +10 F/W/S +${trail.rewardEra} Era",
                                    color = Color(0xFFB2EBF2),
                                    style = MaterialTheme.typography.labelSmall,
                                )
                            }
                            TextButton(
                                onClick = viewModel::cancelTrail,
                                enabled = !state.isSyncing,
                            ) {
                                Text("Stop", color = Color(0xFFFFE082), fontWeight = FontWeight.Bold)
                            }
                        }
                    }
                }

                if (state.floatingRewards.isNotEmpty()) {
                    FloatingRewardsOverlay(
                        rewards = state.floatingRewards,
                        modifier = Modifier
                            .align(Alignment.Center)
                            .padding(bottom = 40.dp),
                    )
                }

                if (state.seasonTheme == "christmas") {
                    ChristmasSnowOverlay(modifier = Modifier.fillMaxSize())
                }
            }

            // 3. Docked warm-parchment Bottom Footer (extends cleanly behind system nav bar)
            BottomGameFooter(
                state = state,
                showStatusStrip = showFooterStatus,
                hubHasBadge = hubHasBadge,
                techHasBadge = techHasBadge,
                homeStruct = homeStruct,
                onToggleExpanded = { hudExpanded = !hudExpanded },
                onBuildHome = {
                    val h3 = state.currentH3
                    if (!h3.isNullOrBlank()) {
                        viewModel.selectHex(h3)
                    } else {
                        viewModel.refreshBootstrap()
                    }
                },
                onOpenSocialHub = {
                    showSocialHub = true
                    viewModel.loadSocialHub()
                },
                onOpenTechTree = {
                    showTechTree = true
                    viewModel.loadTechTree()
                },
                onToggleAutopilot = viewModel::toggleAutopilot,
                onJumpHome = {
                    if (homeStruct != null && homeCenter != null) {
                        mapRef?.animateCamera(
                            CameraUpdateFactory.newCameraPosition(
                                CameraPosition.Builder()
                                    .target(LatLng(homeCenter.lat, homeCenter.lon))
                                    .zoom(16.0)
                                    .tilt(35.0)
                                    .build(),
                            ),
                            500,
                        )
                        viewModel.selectStructure(homeStruct.id)
                    } else {
                        val h3 = state.currentH3
                        if (!h3.isNullOrBlank()) {
                            viewModel.selectHex(h3)
                        }
                    }
                },
                onLocateMe = {
                    if (hasLocationPermission) {
                        tracker.requestImmediateFix { loc ->
                            viewModel.reportLocation(loc.latitude, loc.longitude, loc.accuracy)
                        }
                    }
                    val targetLat = latestState.displayLat ?: 52.016
                    val targetLon = latestState.displayLon ?: 4.395
                    val targetZoom = if (latestState.displayLat != null) 15.8 else 14.5
                    mapRef?.animateCamera(
                        CameraUpdateFactory.newCameraPosition(
                            CameraPosition.Builder()
                                .target(LatLng(targetLat, targetLon))
                                .zoom(targetZoom)
                                .tilt(35.0)
                                .build(),
                        ),
                        500,
                    )
                },
            )
        }

        ActionSheetHost(
            sheet = state.selectedSheet,
            player = state.player,
            inRangeH3 = state.inRangeH3,
            homePlaceH3 = state.homePlaceH3,
            structuresOnHex = state.structuresById,
            hexesById = state.hexesById,
            territory = state.territory,
            factionEconomy = state.factionEconomy,
            availableRelics = state.availableRelics,
            slottedRelics = state.slottedRelics,
            homeTier = state.homeTier,
            marketDetails = state.marketDetails,
            isMarketLoading = state.isMarketLoading,
            marketError = state.marketError,
            previewBuildKind = state.previewBuildKind,
            isBusy = state.isSyncing,
            bannerMessage = state.bannerMessage,
            onDismiss = viewModel::dismissSheet,
            onPreviewBuildKind = viewModel::setPreviewBuildKind,
            onClaimFinding = viewModel::claimFinding,
            onClaimWandering = viewModel::claimWanderingSpawn,
            onResolveStorm = viewModel::resolveStorm,
            onHarvestHex = viewModel::harvestHex,
            onPlaceHome = viewModel::placeHome,
            onCreateStructure = viewModel::createStructure,
            onContributeStructure = viewModel::contributeToStructure,
            onContributeUpgrade = viewModel::contributeStructureUpgrade,
            onCancelUpgrade = viewModel::cancelStructureUpgrade,
            onSelectStructure = viewModel::selectStructure,
            onHarvestFarm = viewModel::harvestFarm,
            onDepositFood = viewModel::depositFood,
            onUpgradeHome = viewModel::upgradeHome,
            onSlotRelic = viewModel::slotRelic,
            onCancelBlueprint = viewModel::cancelBlueprint,
            onDemolishStructure = viewModel::demolishStructure,
            onPutForSale = viewModel::putStructureForSale,
            onCancelSale = viewModel::cancelStructureSale,
            onBuyStructure = viewModel::buyStructure,
            onStartRelocate = viewModel::startRelocate,
            onRefreshMarket = viewModel::loadMarket,
            onCreateMarketListing = viewModel::createMarketListing,
            onBuyMarketListing = viewModel::buyMarketListing,
            onCancelMarketListing = viewModel::cancelMarketListing,
            onCollectMarketTax = viewModel::collectMarketTax,
            onNpcSell = viewModel::npcSell,
            onNpcBuy = viewModel::npcBuy,
            onBuyMarketBoost = viewModel::buyMarketBoost,
            onClaimMarketSpecial = viewModel::claimMarketSpecial,
            onCreateBuyOrder = viewModel::createBuyOrder,
            onFulfillBuyOrder = viewModel::fulfillBuyOrder,
            onCancelBuyOrder = viewModel::cancelBuyOrder,
            onOpenTechTree = {
                viewModel.dismissSheet()
                showTechTree = true
                viewModel.loadTechTree()
            },
            onUpgradeStructure = viewModel::upgradeStructure,
            onCollectStructure = viewModel::collectStructure,
            onDepositWarehouse = viewModel::depositWarehouse,
            onWithdrawWarehouse = viewModel::withdrawWarehouse,
            onRefuelPowerPlant = viewModel::refuelPowerPlant,
        )

        if (showTechTree) {
            TechTreeSheet(
                tree = state.techTree,
                player = state.player,
                isLoading = state.isTechLoading,
                error = state.techError,
                isBusy = state.isSyncing,
                onRefresh = viewModel::loadTechTree,
                onResearch = viewModel::researchTech,
                onCancelResearch = viewModel::cancelTechResearch,
                onDismiss = { showTechTree = false },
            )
        }

        if (showRelicVault) {
            RelicVaultSheet(
                collectedRelics = state.collectedRelics,
                onDismiss = { showRelicVault = false },
            )
        }

        if (showSocialHub) {
            SocialHubSheet(
                hub = state.socialHub,
                player = state.player,
                activeTrail = state.activeTrail,
                isLoading = state.isSocialLoading,
                error = state.socialError,
                isBusy = state.isSyncing,
                onRefresh = viewModel::loadSocialHub,
                onStartTrail = viewModel::startTrail,
                onCancelTrail = viewModel::cancelTrail,
                onClaimContract = viewModel::claimDailyContract,
                onContributeProject = viewModel::contributeWeeklyProject,
                wonders = state.wonders,
                remoteListings = state.remoteListings,
                onStartFestival = viewModel::startHarvestFestival,
                onSynthesizeRelic = viewModel::synthesizeRelic,
                onContributeWonder = viewModel::contributeWonder,
                onDismiss = { showSocialHub = false },
            )
        }

        state.pendingTrailCompletion?.let { reward ->
            TrailCompleteDialog(
                reward = reward,
                onDismiss = viewModel::dismissTrailCompletion,
            )
        }

        state.pendingCalamityCelebration?.let { celebration ->
            CalamityClearedDialog(
                celebration = celebration,
                onDismiss = viewModel::dismissCalamityCelebration,
            )
        }

        if (state.showSafetyDisclaimer && state.player != null) {
            FairyTaleDisclaimerDialog(onAccept = viewModel::dismissSafetyDisclaimer)
        }

        state.pendingClaimCelebration?.let { celebration ->
            ClaimCelebrationDialog(
                claim = celebration,
                onDismiss = viewModel::dismissClaimCelebration,
            )
        }

        if (state.player != null && state.player.kin.isNullOrBlank()) {
            OneTimeKinPickerDialog(
                isBusy = state.isSyncing,
                errorText = state.bannerMessage,
                onConfirm = viewModel::chooseKin,
            )
        }
    }
}

@Composable
private fun FloatingRewardsOverlay(
    rewards: List<FloatingRewardVfx>,
    modifier: Modifier = Modifier,
) {
    Column(
        modifier = modifier,
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        for (item in rewards) {
            key(item.id) {
                val anim = remember { androidx.compose.animation.core.Animatable(0f) }
                LaunchedEffect(item.id) {
                    anim.animateTo(1f, animationSpec = tween(durationMillis = 850))
                }
                val offsetY = (-90f * anim.value)
                val alpha = (1f - anim.value * 0.9f).coerceIn(0f, 1f)
                Surface(
                    color = Color(0xFFFFF8E8).copy(alpha = alpha * 0.95f),
                    shape = MaterialTheme.shapes.extraLarge,
                    border = BorderStroke(1.dp, Color(0xFFD4A359).copy(alpha = alpha)),
                    modifier = Modifier.graphicsLayer {
                        translationY = offsetY
                        this.alpha = alpha
                    },
                ) {
                    Row(
                        modifier = Modifier.padding(horizontal = 10.dp, vertical = 4.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(4.dp),
                    ) {
                        Image(
                            painter = painterResource(item.iconRes),
                            contentDescription = item.label,
                            modifier = Modifier.size(18.dp),
                        )
                        Text(
                            text = item.label,
                            style = MaterialTheme.typography.labelMedium,
                            fontWeight = FontWeight.Bold,
                            color = Color(0xFF3E2A1A),
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun TrailCompleteDialog(
    reward: TrailCompletionReward,
    onDismiss: () -> Unit,
) {
    AlertDialog(
        onDismissRequest = onDismiss,
        containerColor = Color(0xFFFFF8E8),
        title = {
            Column(
                horizontalAlignment = Alignment.CenterHorizontally,
                modifier = Modifier.fillMaxWidth(),
            ) {
                Image(
                    painter = painterResource(R.drawable.relic_treasure_chest),
                    contentDescription = "Trail Chest",
                    modifier = Modifier.size(72.dp),
                )
                Text(
                    text = "Trail Complete!",
                    style = MaterialTheme.typography.titleLarge,
                    fontWeight = FontWeight.Bold,
                    color = Color(0xFF00695C),
                )
            }
        },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Text(
                    text = "You conquered all 3 Beacons and unlocked the Wayfarer's Chest:",
                    style = MaterialTheme.typography.bodyMedium,
                    color = Color(0xFF3E2A1A),
                )
                Text("• +${reward.coins} Coins", fontWeight = FontWeight.Bold)
                Text("• +${reward.science} Science", fontWeight = FontWeight.Bold)
                Text("• +${reward.resourcesEach} Food, +${reward.resourcesEach} Wood, +${reward.resourcesEach} Stone", fontWeight = FontWeight.Bold)
                Text("• +${reward.era} Era Score", fontWeight = FontWeight.Bold, color = Color(0xFF2E7D32))
            }
        },
        confirmButton = {
            Button(onClick = onDismiss) {
                Text("Huzzah!")
            }
        },
    )
}

private fun calamityDrawableRes(calamityKind: String): Int = when (calamityKind) {
    "lice_outbreak" -> R.drawable.calamity_lice
    "ink_gremlins" -> R.drawable.calamity_gremlins
    "locust_swarm" -> R.drawable.calamity_locusts
    "cabbage_gnomes" -> R.drawable.calamity_gnomes
    "beaver_dam" -> R.drawable.calamity_beaver
    "gale_sails" -> R.drawable.calamity_gale
    "duck_blockade" -> R.drawable.calamity_ducks
    "driftwood_jam" -> R.drawable.calamity_driftwood
    "lightning_gremlins", "boiler_jam" -> R.drawable.calamity_lightning
    else -> R.drawable.calamity_storm
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun CalamityClearedDialog(
    celebration: CalamityClearedCelebration,
    onDismiss: () -> Unit,
) {
    AlertDialog(
        onDismissRequest = onDismiss,
        containerColor = Color(0xFFFFF8E8),
        title = {
            Column(
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.spacedBy(6.dp),
                modifier = Modifier.fillMaxWidth(),
            ) {
                Surface(
                    shape = androidx.compose.foundation.shape.CircleShape,
                    color = Color(0xFFFFF3C4),
                    border = BorderStroke(2.dp, Color(0xFFD4A359)),
                    modifier = Modifier.size(92.dp),
                ) {
                    Box(contentAlignment = Alignment.Center) {
                        Image(
                            painter = painterResource(calamityDrawableRes(celebration.calamityKind)),
                            contentDescription = celebration.title,
                            modifier = Modifier.size(72.dp),
                        )
                    }
                }
                Text(
                    text = "Calamity Cleared!",
                    style = MaterialTheme.typography.titleLarge,
                    fontWeight = FontWeight.Bold,
                    color = Color(0xFF2E7D32),
                )
                Text(
                    text = celebration.title,
                    style = MaterialTheme.typography.titleSmall,
                    fontWeight = FontWeight.SemiBold,
                    color = Color(0xFF3E2A1A),
                )
            }
        },
        text = {
            Column(
                verticalArrangement = Arrangement.spacedBy(10.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
                modifier = Modifier.fillMaxWidth(),
            ) {
                Surface(
                    shape = androidx.compose.foundation.shape.RoundedCornerShape(12.dp),
                    color = Color(0xFFF3E9D2),
                    border = BorderStroke(1.dp, Color(0xFFD9C7A3)),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Text(
                        text = celebration.resolutionMessage,
                        style = MaterialTheme.typography.bodyMedium,
                        color = Color(0xFF3E2A1A),
                        modifier = Modifier.padding(12.dp),
                    )
                }
                FlowRow(
                    horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.CenterHorizontally),
                    verticalArrangement = Arrangement.spacedBy(6.dp),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    if (celebration.coinsGained > 0) {
                        Surface(
                            shape = androidx.compose.foundation.shape.RoundedCornerShape(999.dp),
                            color = Color(0xFFFFF3C4),
                            border = BorderStroke(1.dp, Color(0xFFD4A359)),
                        ) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(4.dp),
                                modifier = Modifier.padding(horizontal = 10.dp, vertical = 5.dp),
                            ) {
                                Image(painterResource(R.drawable.hud_coin), null, Modifier.size(16.dp))
                                Text(
                                    "+${celebration.coinsGained}c",
                                    style = MaterialTheme.typography.labelMedium,
                                    fontWeight = FontWeight.Bold,
                                    color = Color(0xFF3E2A1A),
                                )
                            }
                        }
                    }
                    if (celebration.eraScoreGained > 0) {
                        Surface(
                            shape = androidx.compose.foundation.shape.RoundedCornerShape(999.dp),
                            color = Color(0xFFE8F5E9),
                            border = BorderStroke(1.dp, Color(0xFF66BB6A)),
                        ) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(4.dp),
                                modifier = Modifier.padding(horizontal = 10.dp, vertical = 5.dp),
                            ) {
                                Image(painterResource(R.drawable.hud_era), null, Modifier.size(16.dp))
                                Text(
                                    "+${celebration.eraScoreGained} Era",
                                    style = MaterialTheme.typography.labelMedium,
                                    fontWeight = FontWeight.Bold,
                                    color = Color(0xFF2E7D32),
                                )
                            }
                        }
                    }
                    if (celebration.stewardBonusFood > 0) {
                        Surface(
                            shape = androidx.compose.foundation.shape.RoundedCornerShape(999.dp),
                            color = Color(0xFFE0F2F1),
                            border = BorderStroke(1.dp, Color(0xFF2B8A9C)),
                        ) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(4.dp),
                                modifier = Modifier.padding(horizontal = 10.dp, vertical = 5.dp),
                            ) {
                                Image(painterResource(R.drawable.hud_food), null, Modifier.size(16.dp))
                                Text(
                                    "+${celebration.stewardBonusFood} Equity",
                                    style = MaterialTheme.typography.labelMedium,
                                    fontWeight = FontWeight.Bold,
                                    color = Color(0xFF00695C),
                                )
                            }
                        }
                    }
                }
            }
        },
        confirmButton = {
            Button(onClick = onDismiss) {
                Text("Huzzah!")
            }
        },
    )
}

// Update these 2-4 plain-language player-facing bullets on every Android APK version bump.
internal val CURRENT_VERSION_WHATS_NEW: List<String> = listOf(
    "New Roadside Inn building (Era III): place along public paths away from Home Huts to earn Coins when teammates walk past — and passing walkers earn a cozy bonus too!",
    "Town Hub Co-op now shows a Monday reset countdown and a Past Weekly Projects history with Completed & Expired status.",
    "Unfinished weekly projects now automatically salvage 66% of donated supplies on rollover, and targets scale to active players.",
)

@Composable
private fun FairyTaleDisclaimerDialog(
    onAccept: () -> Unit,
) {
    AlertDialog(
        onDismissRequest = onAccept,
        containerColor = Color(0xFFFFF8E8),
        title = {
            Column(
                horizontalAlignment = Alignment.CenterHorizontally,
                modifier = Modifier.fillMaxWidth(),
            ) {
                Image(
                    painter = painterResource(R.drawable.hud_hub),
                    contentDescription = "Traveler's Scroll",
                    modifier = Modifier.size(56.dp),
                )
                Text(
                    text = "A Quick Herald's Warning!",
                    style = MaterialTheme.typography.titleLarge,
                    fontWeight = FontWeight.Bold,
                    color = Color(0xFF3E2A1A),
                )
            }
        },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                if (CURRENT_VERSION_WHATS_NEW.isNotEmpty()) {
                    Surface(
                        color = Color(0xFFFFF1D0),
                        shape = MaterialTheme.shapes.medium,
                        border = BorderStroke(1.dp, Color(0xFFD4A359)),
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Column(
                            modifier = Modifier.padding(10.dp),
                            verticalArrangement = Arrangement.spacedBy(4.dp),
                        ) {
                            Text(
                                text = "What's New in v${BuildConfig.VERSION_NAME}",
                                style = MaterialTheme.typography.labelLarge,
                                fontWeight = FontWeight.Bold,
                                color = Color(0xFF3E2A1A),
                            )
                            CURRENT_VERSION_WHATS_NEW.forEach { bullet ->
                                Text(
                                    text = "• $bullet",
                                    style = MaterialTheme.typography.bodySmall,
                                    color = Color(0xFF3E2A1A),
                                )
                            }
                        }
                    }
                }
                Text(
                    text = "Privacy Promise: Our kingdom's scribes are terribly boring—we do not collect, sell, or store personal data or raw GPS breadcrumb trails. Only your username, game progress, and coarse hex position stay in the castle ledger.",
                    style = MaterialTheme.typography.bodySmall,
                    color = Color(0xFF3E2A1A),
                )
                Text(
                    text = "Dragon Safety: Real-world iron carriages (cars), speedy Dutch cyclists, and sneaky canals hurt far more than Polder Storms! Keep your eyes off the parchment when crossing streets, stick to public paths, and never play while riding or driving.",
                    style = MaterialTheme.typography.bodySmall,
                    color = Color(0xFF3E2A1A),
                )
            }
        },
        confirmButton = {
            Button(onClick = onAccept) {
                Text("I Shall Watch for Dragons!")
            }
        },
    )
}

@Composable
private fun ChristmasSnowOverlay(modifier: Modifier = Modifier) {
    val transition = rememberInfiniteTransition(label = "xmasSnow")
    val progress by transition.animateFloat(
        initialValue = 0f,
        targetValue = 1f,
        animationSpec = infiniteRepeatable(
            animation = tween(durationMillis = 12000, easing = androidx.compose.animation.core.LinearEasing),
            repeatMode = RepeatMode.Restart,
        ),
        label = "xmasSnowProgress",
    )
    androidx.compose.foundation.Canvas(modifier = modifier) {
        val w = size.width
        val h = size.height
        if (w <= 0f || h <= 0f) return@Canvas
        for (i in 0 until 36) {
            val seedX = ((i * 73) % 100) / 100f
            val seedY = ((i * 41) % 100) / 100f
            val speed = 1f + (i % 3)
            val sway = kotlin.math.sin(((progress * 2f * kotlin.math.PI) + i * 0.9).toDouble()).toFloat() * 14f
            val x = (seedX * w + sway + w) % w
            val y = ((seedY + progress * speed) % 1f) * h
            val r = 2.2f + (i % 4) * 1.1f
            drawCircle(
                color = Color.White.copy(alpha = 0.36f + (i % 3) * 0.14f),
                radius = r,
                center = androidx.compose.ui.geometry.Offset(x, y),
            )
        }
    }
}

private sealed interface QuickFieldAction {
    val iconRes: Int
    val label: String

    data class ClaimFinding(val findingId: String, override val iconRes: Int, override val label: String) : QuickFieldAction
    data class ClaimWandering(val spawnId: String, override val iconRes: Int, override val label: String) : QuickFieldAction
    data class ResolveStorm(val stormId: String, override val iconRes: Int, override val label: String) : QuickFieldAction
    data class HarvestFarm(val structureId: String, override val iconRes: Int, override val label: String) : QuickFieldAction
    data class HarvestHex(val h3Index: String, override val iconRes: Int, override val label: String) : QuickFieldAction
}

private fun resolveQuickFieldAction(state: GameUiState): QuickFieldAction? {
    if (state.selectedSheet != null || state.isSyncing || state.inRangeH3.isEmpty()) return null

    val finding = state.findingsById.values.firstOrNull { f ->
        f.h3Index in state.inRangeH3 && state.hexesById[f.h3Index]?.isActive == true
    }
    if (finding != null) {
        return QuickFieldAction.ClaimFinding(
            findingId = finding.id,
            iconRes = findingDrawableRes(finding.kind),
            label = "Claim ${finding.title}",
        )
    }

    val wandering = state.wanderingSpawnsById.values.firstOrNull { w ->
        w.h3Index in state.inRangeH3 && state.hexesById[w.h3Index]?.isActive == true
    }
    if (wandering != null) {
        val icon = when (wandering.kind) {
            "storm_driftwood" -> R.drawable.res_tree_oak
            "wandering_scholar" -> R.drawable.res_science_study
            else -> R.drawable.relic_treasure_chest
        }
        return QuickFieldAction.ClaimWandering(
            spawnId = wandering.id,
            iconRes = icon,
            label = "Meet ${wandering.title}",
        )
    }

    val storm = state.activeStormsById.values.firstOrNull { st ->
        st.h3Index in state.inRangeH3 && state.hexesById[st.h3Index]?.isActive == true
    }
    if (storm != null) {
        return QuickFieldAction.ResolveStorm(
            stormId = storm.id,
            iconRes = R.drawable.struct_watchtower,
            label = "Clear ${storm.title}",
        )
    }

    val farm = state.structuresById.values.firstOrNull { s ->
        s.kind == "farm" && s.status == "active" && s.h3Index in state.inRangeH3 && s.storedFood.toInt() >= 1
    }
    if (farm != null) {
        return QuickFieldAction.HarvestFarm(
            structureId = farm.id,
            iconRes = R.drawable.struct_farm,
            label = "Harvest Farm (+${farm.storedFood.toInt()}F)",
        )
    }

    val occupied = state.occupiedH3()
    val nowMs = System.currentTimeMillis()
    val nodeHex = state.inRangeH3
        .mapNotNull { state.hexesById[it] }
        .firstOrNull { hex ->
            hex.isActive &&
                hex.h3Index !in occupied &&
                !hex.resourceNode.isNullOrBlank() &&
                !hex.isHarvestOnCooldown(nowMs)
        }
    if (nodeHex != null) {
        return QuickFieldAction.HarvestHex(
            h3Index = nodeHex.h3Index,
            iconRes = resourceNodeDrawableRes(nodeHex.resourceNode),
            label = resourceNodeVerb(nodeHex.resourceNode),
        )
    }
    return null
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun TopHudBar(
    state: GameUiState,
    hudExpanded: Boolean,
    showCompactSummaryInDrawer: Boolean,
    onToggleExpanded: () -> Unit,
    onRefresh: () -> Unit,
    onRefreshGps: () -> Unit,
    onOpenSettings: () -> Unit,
    onOpenRelicVault: () -> Unit,
) {
    val player = state.player
    val eraProgress = player?.eraProgressOrDerived()

    Surface(
        color = Color(0xFFF6F0E2),
        shadowElevation = 3.dp,
        modifier = Modifier.fillMaxWidth(),
    ) {
        Column(modifier = Modifier.fillMaxWidth()) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .statusBarsPadding()
                    .padding(horizontal = 10.dp, vertical = 4.dp),
            ) {
                // Row 1: Identity, GPS dot, Era pill (toggles drawer) & compact right actions
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Row(
                        modifier = Modifier
                            .weight(1f)
                            .clickable { onToggleExpanded() },
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(5.dp),
                    ) {
                        player?.avatarSpriteKey?.takeIf { it.isNotBlank() }?.let { spriteKey ->
                            Image(
                                painter = painterResource(KinCatalog.drawableRes(spriteKey)),
                                contentDescription = player.kinName ?: "Kin avatar",
                                modifier = Modifier.size(24.dp),
                            )
                        }
                        Text(
                            text = player?.username ?: "Settler",
                            style = MaterialTheme.typography.titleSmall,
                            fontWeight = FontWeight.Bold,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            color = Color(0xFF241E18),
                            modifier = Modifier.weight(1f, fill = false),
                        )
                        var showGpsDetail by remember { mutableStateOf(false) }
                        val gpsDotColor = when (state.gpsStatus) {
                            GpsStatus.VERIFIED -> Color(0xFF43A047)
                            GpsStatus.REANCHORING -> Color(0xFFFFB300)
                            GpsStatus.LOST -> Color(0xFFE53935)
                        }
                        Box(
                            modifier = Modifier
                                .size(11.dp)
                                .background(gpsDotColor, androidx.compose.foundation.shape.CircleShape)
                                .border(1.dp, Color(0xFF3E2A1A), androidx.compose.foundation.shape.CircleShape)
                                .clickable { showGpsDetail = !showGpsDetail },
                        )
                        DropdownMenu(
                            expanded = showGpsDetail,
                            onDismissRequest = { showGpsDetail = false },
                        ) {
                            DropdownMenuItem(
                                text = {
                                    Text(
                                        text = state.gpsStatusDetail,
                                        style = MaterialTheme.typography.bodySmall,
                                    )
                                },
                                onClick = { showGpsDetail = false },
                            )
                            if (state.gpsStatus != GpsStatus.VERIFIED) {
                                DropdownMenuItem(
                                    text = {
                                        Text(
                                            text = "Refresh GPS now",
                                            style = MaterialTheme.typography.bodySmall,
                                            fontWeight = FontWeight.Bold,
                                            color = MaterialTheme.colorScheme.primary,
                                        )
                                    },
                                    onClick = {
                                        showGpsDetail = false
                                        onRefreshGps()
                                    },
                                )
                            }
                        }
                        if (state.isBackgroundRunning) {
                            Surface(
                                color = MaterialTheme.colorScheme.primaryContainer,
                                shape = MaterialTheme.shapes.extraSmall,
                            ) {
                                Text(
                                    text = "BG",
                                    style = MaterialTheme.typography.labelSmall,
                                    fontWeight = FontWeight.Bold,
                                    maxLines = 1,
                                    softWrap = false,
                                    modifier = Modifier.padding(horizontal = 4.dp, vertical = 1.dp),
                                )
                            }
                        }
                        Surface(
                            color = Color(0xFFFFF3D1),
                            shape = MaterialTheme.shapes.small,
                            border = BorderStroke(1.dp, Color(0xFFC89B3C)),
                            modifier = Modifier.clickable { onToggleExpanded() },
                        ) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(3.dp),
                                modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
                            ) {
                                Image(
                                    painter = painterResource(R.drawable.hud_era),
                                    contentDescription = "Era Progress",
                                    modifier = Modifier.size(13.dp),
                                )
                                Text(
                                    text = eraProgress?.name ?: "Settler",
                                    style = MaterialTheme.typography.labelSmall,
                                    fontWeight = FontWeight.Bold,
                                    color = Color(0xFF3E2A1A),
                                    maxLines = 1,
                                    softWrap = false,
                                )
                                Text(
                                    text = formatHudCount(player?.eraScore ?: 0),
                                    style = MaterialTheme.typography.labelSmall,
                                    fontWeight = FontWeight.Bold,
                                    color = MaterialTheme.colorScheme.primary,
                                    maxLines = 1,
                                    softWrap = false,
                                )
                            }
                        }
                    }
                    Row(
                        horizontalArrangement = Arrangement.spacedBy(0.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        IconButton(
                            onClick = onToggleExpanded,
                            modifier = Modifier.size(34.dp),
                        ) {
                            Icon(
                                imageVector = if (hudExpanded) Icons.Default.KeyboardArrowUp else Icons.Default.KeyboardArrowDown,
                                contentDescription = if (hudExpanded) "Collapse HUD" else "Expand HUD",
                                tint = Color(0xFF3E2A1A),
                            )
                        }
                        IconButton(
                            onClick = onRefresh,
                            modifier = Modifier.size(34.dp),
                        ) {
                            Icon(
                                imageVector = Icons.Default.Refresh,
                                contentDescription = "Sync map",
                                tint = Color(0xFF3E2A1A),
                            )
                        }
                        IconButton(
                            onClick = onOpenSettings,
                            modifier = Modifier.size(34.dp),
                        ) {
                            Icon(
                                imageVector = Icons.Default.Settings,
                                contentDescription = "Settings",
                                tint = Color(0xFF3E2A1A),
                            )
                        }
                    }
                }

                // Thin 2.5dp gold Era progress bar
                if (eraProgress != null) {
                    LinearProgressIndicator(
                        progress = { (eraProgress.progressPercent / 100.0).toFloat().coerceIn(0f, 1f) },
                        color = Color(0xFFC89B3C),
                        trackColor = Color(0xFFE3D7BC),
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(top = 2.dp, bottom = 3.dp)
                            .height(2.5.dp),
                    )
                }

                // Row 2: Single-line adaptive resources strip
                if (player != null) {
                    Surface(
                        color = Color(0xFFECE2CC),
                        shape = MaterialTheme.shapes.small,
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        BoxWithConstraints(modifier = Modifier.fillMaxWidth()) {
                            val isCompact = maxWidth < 380.dp || LocalDensity.current.fontScale > 1.1f
                            val chipIconSize = if (isCompact) 13.dp else 15.dp
                            val chipTextStyle = if (isCompact) {
                                MaterialTheme.typography.labelSmall
                            } else {
                                MaterialTheme.typography.labelMedium
                            }
                            val chipGap = if (isCompact) 1.5.dp else 3.dp
                            FlowRow(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(horizontal = 5.dp, vertical = 3.dp),
                                horizontalArrangement = Arrangement.SpaceBetween,
                                verticalArrangement = Arrangement.spacedBy(3.dp),
                            ) {
                                val r = player.resources
                                ResourceChip(R.drawable.hud_food, "Food", r.food, chipIconSize, chipTextStyle, chipGap)
                                ResourceChip(R.drawable.hud_wood, "Wood", r.wood, chipIconSize, chipTextStyle, chipGap)
                                ResourceChip(R.drawable.hud_stone, "Stone", r.stone, chipIconSize, chipTextStyle, chipGap)
                                if (player.isCoalUnlocked()) {
                                    ResourceChip(R.drawable.hud_coal, "Coal", r.coal, chipIconSize, chipTextStyle, chipGap)
                                }
                                ResourceChip(R.drawable.hud_science, "Science", r.science, chipIconSize, chipTextStyle, chipGap)
                                ResourceChip(R.drawable.hud_coin, "Coins", player.coins, chipIconSize, chipTextStyle, chipGap)
                                Surface(
                                    onClick = onOpenRelicVault,
                                    color = Color(0xFFE0D2B4),
                                    shape = MaterialTheme.shapes.small,
                                ) {
                                    Box(modifier = Modifier.padding(horizontal = 4.dp, vertical = 1.dp)) {
                                        ResourceChip(
                                            drawableRes = R.drawable.relic_golden_crown_pin,
                                            label = "Relic Vault",
                                            amount = state.collectedRelics.size,
                                            iconSize = chipIconSize,
                                            textStyle = chipTextStyle,
                                            gap = chipGap,
                                        )
                                    }
                                }
                            }
                        }
                    }

                    AnimatedVisibility(visible = hudExpanded) {
                        Column(
                            modifier = Modifier.padding(top = 6.dp, bottom = 2.dp),
                            verticalArrangement = Arrangement.spacedBy(6.dp),
                        ) {
                            if (showCompactSummaryInDrawer) {
                                Text(
                                    text = buildCompactFooterStatus(state),
                                    style = MaterialTheme.typography.labelSmall,
                                    color = Color(0xFF3E2A1A),
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                            }
                            val expandedEra = player.eraProgressOrDerived()
                            Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                                Text(
                                    text = if (expandedEra.nextEra > 0) {
                                        "Era ${expandedEra.era} — ${expandedEra.name}: ${expandedEra.eraScore} score • Next: ${expandedEra.nextEraName} at ${expandedEra.nextThreshold} (${expandedEra.scoreToNext} to go)"
                                    } else {
                                        "Era ${expandedEra.era} — ${expandedEra.name}: ${expandedEra.eraScore} score • Highest era reached"
                                    },
                                    style = MaterialTheme.typography.labelMedium,
                                    fontWeight = FontWeight.SemiBold,
                                )
                                LinearProgressIndicator(
                                    progress = { (expandedEra.progressPercent / 100.0).toFloat().coerceIn(0f, 1f) },
                                    modifier = Modifier.fillMaxWidth(),
                                )
                                expandedEra.nextEraRewardText()?.let { rewardText ->
                                    Text(
                                        text = rewardText,
                                        style = MaterialTheme.typography.labelSmall,
                                    )
                                }
                            }

                            val cartProgressM = (player.walkedMeters % 500.0).toInt()
                            val expProgressM = (player.walkedMeters % 2000.0).toInt()
                            val totalKm = String.format(Locale.US, "%.2f", player.walkedMeters / 1000.0)
                            Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                ) {
                                    Text(
                                        text = "Supply Cart: $cartProgressM / 500 m",
                                        style = MaterialTheme.typography.labelSmall,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                        modifier = Modifier.weight(1f),
                                    )
                                    Text(
                                        text = "Total: $totalKm km",
                                        style = MaterialTheme.typography.labelSmall,
                                        maxLines = 1,
                                        softWrap = false,
                                    )
                                }
                                LinearProgressIndicator(
                                    progress = { (cartProgressM / 500f).coerceIn(0f, 1f) },
                                    modifier = Modifier.fillMaxWidth(),
                                )
                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                ) {
                                    Text(
                                        text = "2 km Expedition: $expProgressM / 2000 m",
                                        style = MaterialTheme.typography.labelSmall,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                        modifier = Modifier.weight(1f),
                                    )
                                    Text(
                                        text = "+10 Sci • +20 Era • +5c",
                                        style = MaterialTheme.typography.labelSmall,
                                        color = MaterialTheme.colorScheme.primary,
                                        maxLines = 1,
                                        softWrap = false,
                                    )
                                }
                                LinearProgressIndicator(
                                    progress = { (expProgressM / 2000f).coerceIn(0f, 1f) },
                                    modifier = Modifier.fillMaxWidth(),
                                )
                            }

                            state.factionEconomy?.let { econ ->
                                val granaryPct = if (econ.granaryCap > 0) {
                                    (econ.granaryFood.toFloat() / econ.granaryCap.toFloat()).coerceIn(0f, 1f)
                                } else {
                                    0f
                                }
                                val barColor = when {
                                    econ.inFamine -> Color(0xFFC62828)
                                    (econ.hoursUntilEmpty ?: 999.0) <= 24.0 -> Color(0xFFEF6C00)
                                    else -> Color(0xFF2E7D32)
                                }
                                Surface(
                                    color = if (econ.inFamine) Color(0xFFFFEBEE) else Color(0xFFE7DFC8),
                                    shape = MaterialTheme.shapes.small,
                                    modifier = Modifier.fillMaxWidth(),
                                ) {
                                    Column(modifier = Modifier.padding(horizontal = 10.dp, vertical = 5.dp)) {
                                        FlowRow(
                                            modifier = Modifier.fillMaxWidth(),
                                            horizontalArrangement = Arrangement.SpaceBetween,
                                            verticalArrangement = Arrangement.spacedBy(2.dp),
                                        ) {
                                            val hoursNote = if (!econ.inFamine && econ.hoursUntilEmpty != null) {
                                                " (~${econ.hoursUntilEmpty.roundToInt()}h)"
                                            } else {
                                                ""
                                            }
                                            Text(
                                                text = "Granary ${econ.formatGranaryCompact()}$hoursNote",
                                                style = MaterialTheme.typography.labelSmall,
                                                fontWeight = FontWeight.SemiBold,
                                                maxLines = 1,
                                                softWrap = false,
                                                color = when {
                                                    econ.inFamine -> Color(0xFFB71C1C)
                                                    econ.isOverCap -> Color(0xFF2E7D32)
                                                    else -> MaterialTheme.colorScheme.onSurface
                                                },
                                            )
                                            Text(
                                                text = "+${String.format(Locale.US, "%.1f", econ.sciencePerHour)}Sci • +${String.format(Locale.US, "%.1f", econ.eraPerHour)}Era • -${String.format(Locale.US, "%.1f", econ.upkeepPerHour)}F/h",
                                                style = MaterialTheme.typography.labelSmall,
                                                maxLines = 1,
                                                softWrap = false,
                                                color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.78f),
                                            )
                                        }
                                        Text(
                                            text = "Pop ${econ.population}: ${econ.housingPopulation} Housing + ${econ.territoryPopulation} Territory (${econ.uniqueVisionHexes} hexes)",
                                            style = MaterialTheme.typography.labelSmall,
                                            color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.86f),
                                        )
                                        Text(
                                            text = "Upgrade buildings for Housing • +1 Pop per 20 unique vision hexes • 0.12 F/Citizen/h",
                                            style = MaterialTheme.typography.labelSmall,
                                            color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.66f),
                                        )
                                        LinearProgressIndicator(
                                            progress = { granaryPct },
                                            color = barColor,
                                            trackColor = Color(0x33000000),
                                            modifier = Modifier
                                                .fillMaxWidth()
                                                .padding(top = 3.dp),
                                        )
                                    }
                                }
                            }

                            val beaconMins = player.remainingBeaconMinutes()
                            val activeBoosts = player.activeBoosts.filter { it.remainingMinutes() > 0L }
                            val pg = player.powerGrid?.takeIf { it.supply > 0.0 || it.demand > 0.0 || it.batteryCapWh > 0.0 }
                            if (state.slottedRelics.isNotEmpty() || beaconMins > 0L || activeBoosts.isNotEmpty() || pg != null) {
                                FlowRow(
                                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                                    verticalArrangement = Arrangement.spacedBy(4.dp),
                                ) {
                                    if (pg != null) {
                                        val unpow = pg.unpoweredCount > 0
                                        Surface(
                                            color = if (unpow) Color(0xFFFFEBEE) else Color(0xFFE8F5E9),
                                            shape = MaterialTheme.shapes.extraSmall,
                                        ) {
                                            val battText = if (pg.batteryCapWh > 0) " • Bat ${pg.batteryChargeWh.toInt()}/${pg.batteryCapWh.toInt()}" else ""
                                            val sunText = if (pg.isDaytime) " ☀" else " ☾"
                                            Text(
                                                text = "⚡ ${pg.supply.toInt()}/${pg.demand.toInt()}$battText$sunText",
                                                style = MaterialTheme.typography.labelSmall,
                                                fontWeight = FontWeight.Bold,
                                                color = if (unpow) Color(0xFFB71C1C) else Color(0xFF1B5E20),
                                                modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
                                            )
                                        }
                                    }
                                    for (boost in activeBoosts) {
                                        val mins = boost.remainingMinutes()
                                        val label = if (mins >= 60L) "${mins / 60}h ${mins % 60}m" else "${mins}m"
                                        Surface(
                                            color = Color(0xFFEDE7F6),
                                            shape = MaterialTheme.shapes.extraSmall,
                                        ) {
                                            Text(
                                                text = "${boost.title} ($label)",
                                                style = MaterialTheme.typography.labelSmall,
                                                fontWeight = FontWeight.SemiBold,
                                                color = Color(0xFF4A148C),
                                                modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
                                            )
                                        }
                                    }
                                    for (relic in state.slottedRelics) {
                                        Surface(
                                            color = Color(0xFFE0F2F1),
                                            shape = MaterialTheme.shapes.extraSmall,
                                        ) {
                                            Text(
                                                text = relic.buffName,
                                                style = MaterialTheme.typography.labelSmall,
                                                fontWeight = FontWeight.SemiBold,
                                                color = Color(0xFF00695C),
                                                modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
                                            )
                                        }
                                    }
                                    if (beaconMins > 0L) {
                                        Surface(
                                            color = Color(0xFFFFF3C4),
                                            shape = MaterialTheme.shapes.extraSmall,
                                        ) {
                                            Text(
                                                text = "Beacon +10% Era (${beaconMins}m)",
                                                style = MaterialTheme.typography.labelSmall,
                                                fontWeight = FontWeight.Bold,
                                                color = Color(0xFF7A4F01),
                                                modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
                                            )
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
            }
            HorizontalDivider(thickness = 1.5.dp, color = Color(0xFF3E2A1A))
        }
    }
}

private fun buildCompactFooterStatus(state: GameUiState) = buildAnnotatedString {
    val player = state.player
    if (player != null) {
        val used = player.resolvedBackpackUsed()
        val cap = player.resolvedBackpackCap()
        val pct = if (cap > 0) (used * 100) / cap else 0
        val packStyle = when {
            pct >= 100 -> SpanStyle(color = Color(0xFFC62828), fontWeight = FontWeight.Bold)
            pct >= 85 -> SpanStyle(color = Color(0xFFE65100), fontWeight = FontWeight.Bold)
            else -> SpanStyle(fontWeight = FontWeight.SemiBold)
        }
        withStyle(packStyle) {
            append("Pack $used/$cap")
        }
    }
    state.factionEconomy?.let { econ ->
        if (player != null) append(" • ")
        withStyle(SpanStyle(fontWeight = FontWeight.SemiBold)) {
            append("Pop ${econ.population}")
        }
        append(" • Granary ")
        val granaryStyle = when {
            econ.inFamine -> SpanStyle(color = Color(0xFFC62828), fontWeight = FontWeight.Bold)
            econ.isOverCap -> SpanStyle(color = Color(0xFF2E7D32), fontWeight = FontWeight.Bold)
            else -> SpanStyle()
        }
        withStyle(granaryStyle) {
            append(econ.formatGranaryCompact())
        }
        append(" (-${String.format(Locale.US, "%.1f", econ.upkeepPerHour)}F/h)")
    }
}

@Composable
private fun BottomGameFooter(
    state: GameUiState,
    showStatusStrip: Boolean,
    hubHasBadge: Boolean,
    techHasBadge: Boolean,
    homeStruct: nl.yurick.civ.data.StructureDto?,
    onToggleExpanded: () -> Unit,
    onBuildHome: () -> Unit,
    onOpenSocialHub: () -> Unit,
    onOpenTechTree: () -> Unit,
    onToggleAutopilot: () -> Unit,
    onJumpHome: () -> Unit,
    onLocateMe: () -> Unit,
) {
    val player = state.player
    val econ = state.factionEconomy
    val needsHome = !state.territory.hasHome && !state.currentH3.isNullOrBlank() && state.homePlaceH3.isNotEmpty()

    Surface(
        color = Color(0xFFF6F0E2),
        shadowElevation = 4.dp,
        modifier = Modifier.fillMaxWidth(),
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .navigationBarsPadding(),
        ) {
            HorizontalDivider(thickness = 1.5.dp, color = Color(0xFF3E2A1A))

            // 1-line docked status strip (hidden on very short / landscape screens)
            if (showStatusStrip && player != null) {
                when {
                    econ != null && econ.inFamine -> {
                        val graceMins = econ.remainingGraceMinutes()
                        val famineText = if (graceMins > 0L) {
                            val hrs = graceMins / 60L
                            val mins = graceMins % 60L
                            "FAMINE: ${hrs}h ${mins}m before decay — deposit Food!"
                        } else {
                            "FAMINE DECAY ACTIVE — deposit Food!"
                        }
                        Surface(
                            color = Color(0xFFFFEBEE),
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            Text(
                                text = famineText,
                                style = MaterialTheme.typography.labelSmall,
                                fontWeight = FontWeight.Bold,
                                color = Color(0xFFB71C1C),
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.padding(horizontal = 10.dp, vertical = 4.dp),
                            )
                        }
                    }
                    needsHome -> {
                        Surface(
                            color = Color(0xFFFFF3C4),
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(horizontal = 10.dp, vertical = 2.dp),
                                horizontalArrangement = Arrangement.SpaceBetween,
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Text(
                                    text = "Tap inside 150m ring to set Home (W:15 S:5)",
                                    style = MaterialTheme.typography.labelSmall,
                                    fontWeight = FontWeight.SemiBold,
                                    color = Color(0xFF5D4010),
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    modifier = Modifier.weight(1f),
                                )
                                TextButton(onClick = onBuildHome) {
                                    Text("Build Home", fontWeight = FontWeight.Bold, style = MaterialTheme.typography.labelSmall)
                                }
                            }
                        }
                    }
                    else -> {
                        Surface(
                            color = Color(0xFFECE2CC),
                            modifier = Modifier
                                .fillMaxWidth()
                                .clickable { onToggleExpanded() },
                        ) {
                            Box(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(horizontal = 10.dp, vertical = 3.dp),
                                contentAlignment = Alignment.Center,
                            ) {
                                Text(
                                    text = buildCompactFooterStatus(state),
                                    style = MaterialTheme.typography.labelSmall,
                                    color = Color(0xFF241E18),
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                            }
                        }
                    }
                }
                HorizontalDivider(thickness = 1.dp, color = Color(0xFFD5C7AD))
            }

            // 5 evenly spaced thumb-zone action buttons
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 6.dp, vertical = 5.dp),
                horizontalArrangement = Arrangement.SpaceEvenly,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                FooterIconButton(
                    label = "Hub",
                    badgeColor = if (hubHasBadge) Color(0xFFD32F2F) else null,
                    onClick = onOpenSocialHub,
                ) {
                    Image(
                        painter = painterResource(R.drawable.hud_hub),
                        contentDescription = "Town Hub",
                        modifier = Modifier.size(24.dp),
                    )
                }

                FooterIconButton(
                    label = "Tech",
                    badgeColor = if (techHasBadge) Color(0xFF2E7D32) else null,
                    onClick = onOpenTechTree,
                ) {
                    Image(
                        painter = painterResource(R.drawable.hud_tech),
                        contentDescription = "Tech Tree",
                        modifier = Modifier.size(24.dp),
                    )
                }

                val autoOn = player?.autopilotEnabled == true
                Surface(
                    onClick = onToggleAutopilot,
                    enabled = player != null,
                    color = if (autoOn) Color(0xFF2E7D32) else Color(0xFFE6DDD0),
                    shape = MaterialTheme.shapes.medium,
                    border = BorderStroke(1.5.dp, if (autoOn) Color(0xFF1B5E20) else Color(0xFF3E2A1A)),
                ) {
                    Row(
                        modifier = Modifier.padding(horizontal = 12.dp, vertical = 8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(4.dp),
                    ) {
                        Icon(
                            imageVector = Icons.Default.DirectionsWalk,
                            contentDescription = "Pocket Autopilot",
                            tint = if (autoOn) Color.White else Color(0xFF3E2A1A),
                            modifier = Modifier.size(16.dp),
                        )
                        Text(
                            text = if (autoOn) "Auto ON" else "Auto",
                            style = MaterialTheme.typography.labelMedium,
                            fontWeight = FontWeight.Bold,
                            color = if (autoOn) Color.White else Color(0xFF3E2A1A),
                            maxLines = 1,
                            softWrap = false,
                        )
                    }
                }

                FooterIconButton(
                    label = "Home",
                    enabled = homeStruct != null,
                    onClick = onJumpHome,
                ) {
                    Image(
                        painter = painterResource(
                            structureDrawableRes("hut", homeStruct?.status ?: "active", homeStruct?.level ?: 1),
                        ),
                        contentDescription = "Home Hut",
                        modifier = Modifier
                            .size(24.dp)
                            .graphicsLayer { alpha = if (homeStruct != null) 1f else 0.45f },
                    )
                }

                FooterIconButton(
                    label = "Locate",
                    onClick = onLocateMe,
                ) {
                    Icon(
                        imageVector = Icons.Default.MyLocation,
                        contentDescription = "Center on my location",
                        tint = Color(0xFF2E7D32),
                        modifier = Modifier.size(22.dp),
                    )
                }
            }
        }
    }
}

@Composable
private fun FooterIconButton(
    label: String,
    badgeColor: Color? = null,
    enabled: Boolean = true,
    onClick: () -> Unit,
    icon: @Composable () -> Unit,
) {
    Column(
        modifier = Modifier
            .clickable(enabled = enabled, onClick = onClick)
            .padding(horizontal = 8.dp, vertical = 2.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(2.dp),
    ) {
        Box(modifier = Modifier.size(28.dp), contentAlignment = Alignment.Center) {
            icon()
            if (badgeColor != null) {
                Box(
                    modifier = Modifier
                        .align(Alignment.TopEnd)
                        .size(9.dp)
                        .background(badgeColor, androidx.compose.foundation.shape.CircleShape)
                        .border(1.dp, Color(0xFFF6F0E2), androidx.compose.foundation.shape.CircleShape),
                )
            }
        }
        Text(
            text = label,
            style = MaterialTheme.typography.labelSmall,
            fontWeight = FontWeight.SemiBold,
            color = if (enabled) Color(0xFF3E2A1A) else Color(0xFF3E2A1A).copy(alpha = 0.4f),
            maxLines = 1,
            softWrap = false,
        )
    }
}

private fun compassShortLabel(deg: Float): String {
    val dirs = arrayOf("N", "NE", "E", "SE", "S", "SW", "W", "NW")
    val normalized = ((deg % 360f) + 360f) % 360f
    val idx = ((normalized + 22.5f) / 45f).toInt() % 8
    return dirs[idx]
}

internal fun formatHudCount(amount: Int): String = when {
    amount >= 1_000_000 -> {
        val m = amount / 1_000_000.0
        val s = String.format(Locale.US, "%.1f", m).removeSuffix(".0")
        "${s}M"
    }
    amount >= 10_000 -> {
        val k = amount / 1_000.0
        val s = if (amount >= 100_000) "${amount / 1_000}" else String.format(Locale.US, "%.1f", k).removeSuffix(".0")
        "${s}k"
    }
    else -> amount.toString()
}

@Composable
private fun ResourceChip(
    drawableRes: Int,
    label: String,
    amount: Int,
    iconSize: Dp = 16.dp,
    textStyle: TextStyle = MaterialTheme.typography.labelMedium,
    gap: Dp = 3.dp,
) {
    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(gap),
    ) {
        Image(
            painter = painterResource(drawableRes),
            contentDescription = label,
            modifier = Modifier.size(iconSize),
        )
        Text(
            text = formatHudCount(amount),
            style = textStyle,
            fontWeight = FontWeight.SemiBold,
            maxLines = 1,
            softWrap = false,
        )
    }
}

private fun compassLabel(deg: Float): String {
    val dirs = arrayOf("N", "NE", "E", "SE", "S", "SW", "W", "NW")
    val normalized = ((deg % 360f) + 360f) % 360f
    val idx = ((normalized + 22.5f) / 45f).toInt() % 8
    return "${dirs[idx]} ${normalized.roundToInt()}°"
}

private fun decodeSprite(
    context: Context,
    resId: Int,
    targetDensity: Int = DisplayMetrics.DENSITY_XHIGH,
): Bitmap =
    BitmapFactory.decodeResource(
        context.resources,
        resId,
        BitmapFactory.Options().apply { inScaled = false },
    ).apply {
        density = targetDensity
    }

private fun createPlayerHeadingBitmap(): Bitmap {
    val size = 128
    val bmp = Bitmap.createBitmap(size, size, Bitmap.Config.ARGB_8888).apply {
        density = DisplayMetrics.DENSITY_XHIGH
    }
    val canvas = Canvas(bmp)

    val conePaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        color = android.graphics.Color.argb(120, 30, 136, 229)
        style = Paint.Style.FILL
    }
    val cone = Path().apply {
        moveTo(64f, 64f)
        lineTo(28f, 8f)
        lineTo(100f, 8f)
        close()
    }
    canvas.drawPath(cone, conePaint)

    val arrowPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        color = android.graphics.Color.rgb(255, 179, 0)
        style = Paint.Style.FILL
    }
    val strokePaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        color = android.graphics.Color.WHITE
        style = Paint.Style.STROKE
        strokeWidth = 4.5f
    }
    val arrow = Path().apply {
        moveTo(64f, 12f)
        lineTo(82f, 48f)
        lineTo(64f, 40f)
        lineTo(46f, 48f)
        close()
    }
    canvas.drawPath(arrow, arrowPaint)
    canvas.drawPath(arrow, strokePaint)
    return bmp
}

private fun initLayers(context: Context, style: Style, state: GameUiState, tileBaseUrl: String, tileNonce: Int) {
    style.addImage(IMG_HEADING, createPlayerHeadingBitmap())
    style.addImage(IMG_FOG_PATTERN, decodeSprite(context, R.drawable.fog_canvas, DisplayMetrics.DENSITY_MEDIUM))
    style.addImage(IMG_FOG_WISPS, decodeSprite(context, R.drawable.fog_wisps, DisplayMetrics.DENSITY_MEDIUM))

    for ((name, resId) in RESOURCE_OVERLAY_SPRITES) {
        style.addImage(name, decodeSprite(context, resId))
    }

    style.addImage("relic_rare_relic", decodeSprite(context, R.drawable.relic_golden_crown_pin))
    style.addImage("relic_golden_crown_pin", decodeSprite(context, R.drawable.relic_golden_crown_pin))
    style.addImage("relic_ancient_ruin_pedestal", decodeSprite(context, R.drawable.relic_ancient_ruin_pedestal))
    style.addImage("relic_treasure_chest", decodeSprite(context, R.drawable.relic_treasure_chest))
    style.addImage("struct_hut", decodeSprite(context, R.drawable.struct_hut))
    style.addImage("struct_hut_lv2", decodeSprite(context, R.drawable.struct_hut_lv2))
    style.addImage("struct_hut_lv3", decodeSprite(context, R.drawable.struct_hut_lv3))
    style.addImage("struct_hut_lv4", decodeSprite(context, R.drawable.struct_hut_lv4))
    style.addImage("struct_hut_lv5", decodeSprite(context, R.drawable.struct_hut_lv5))
    style.addImage("struct_hut_lv6", decodeSprite(context, R.drawable.struct_hut_lv6))
    style.addImage("struct_farm", decodeSprite(context, R.drawable.struct_farm))
    style.addImage("struct_farm_lv2", decodeSprite(context, R.drawable.struct_farm_lv2))
    style.addImage("struct_farm_lv3", decodeSprite(context, R.drawable.struct_farm_lv3))
    style.addImage("struct_workshop_lv1", decodeSprite(context, R.drawable.struct_workshop_lv1))
    style.addImage("struct_workshop_lv2", decodeSprite(context, R.drawable.struct_workshop_lv2))
    style.addImage("struct_workshop_lv3", decodeSprite(context, R.drawable.struct_workshop_lv3))
    style.addImage("struct_warehouse_lv1", decodeSprite(context, R.drawable.struct_warehouse_lv1))
    style.addImage("struct_warehouse_lv2", decodeSprite(context, R.drawable.struct_warehouse_lv2))
    style.addImage("struct_power_lv1", decodeSprite(context, R.drawable.struct_power_lv1))
    style.addImage("struct_power_lv2", decodeSprite(context, R.drawable.struct_power_lv2))
    style.addImage("struct_power_lv3", decodeSprite(context, R.drawable.struct_power_lv3))
    style.addImage("struct_power_lv4", decodeSprite(context, R.drawable.struct_power_lv4))
    style.addImage("struct_academy_lv1", decodeSprite(context, R.drawable.struct_academy_lv1))
    style.addImage("struct_academy_lv2", decodeSprite(context, R.drawable.struct_academy_lv2))
    style.addImage("struct_academy_lv3", decodeSprite(context, R.drawable.struct_academy_lv3))
    style.addImage("struct_harbor_lv1", decodeSprite(context, R.drawable.struct_harbor_lv1))
    style.addImage("struct_harbor_lv2", decodeSprite(context, R.drawable.struct_harbor_lv2))
    style.addImage("struct_harbor_lv3", decodeSprite(context, R.drawable.struct_harbor_lv3))
    style.addImage("struct_market", decodeSprite(context, R.drawable.struct_market))
    style.addImage("struct_market_lv2", decodeSprite(context, R.drawable.struct_market_lv2))
    style.addImage("struct_market_lv3", decodeSprite(context, R.drawable.struct_market_lv3))
    style.addImage("struct_tavern_lv1", decodeSprite(context, R.drawable.struct_tavern_lv1))
    style.addImage("struct_tavern_lv2", decodeSprite(context, R.drawable.struct_tavern_lv2))
    style.addImage("struct_tavern_lv3", decodeSprite(context, R.drawable.struct_tavern_lv3))
    style.addImage("struct_watchtower", decodeSprite(context, R.drawable.struct_watchtower))
    style.addImage("struct_watchtower_lv2", decodeSprite(context, R.drawable.struct_watchtower_lv2))
    style.addImage("struct_watchtower_lv3", decodeSprite(context, R.drawable.struct_watchtower_lv3))
    style.addImage("struct_outpost", decodeSprite(context, R.drawable.struct_outpost))
    style.addImage("struct_outpost_lv2", decodeSprite(context, R.drawable.struct_outpost_lv2))
    style.addImage("struct_outpost_lv3", decodeSprite(context, R.drawable.struct_outpost_lv3))
    style.addImage("struct_monument", decodeSprite(context, R.drawable.struct_monument))
    style.addImage("struct_monument_lv2", decodeSprite(context, R.drawable.struct_monument_lv2))
    style.addImage("struct_monument_lv3", decodeSprite(context, R.drawable.struct_monument_lv3))
    style.addImage("struct_building", decodeSprite(context, R.drawable.struct_building))
    style.addImage("res_harvest_ready", decodeSprite(context, R.drawable.res_harvest_ready))
    style.addImage("hud_food", decodeSprite(context, R.drawable.hud_food))
    style.addImage("hud_wood", decodeSprite(context, R.drawable.hud_wood))
    style.addImage("hud_science", decodeSprite(context, R.drawable.hud_science))
    style.addImage("hud_coin", decodeSprite(context, R.drawable.hud_coin))
    style.addImage("calamity_lice", decodeSprite(context, R.drawable.calamity_lice))
    style.addImage("calamity_gremlins", decodeSprite(context, R.drawable.calamity_gremlins))
    style.addImage("calamity_locusts", decodeSprite(context, R.drawable.calamity_locusts))
    style.addImage("calamity_gnomes", decodeSprite(context, R.drawable.calamity_gnomes))
    style.addImage("calamity_beaver", decodeSprite(context, R.drawable.calamity_beaver))
    style.addImage("calamity_gale", decodeSprite(context, R.drawable.calamity_gale))
    style.addImage("calamity_ducks", decodeSprite(context, R.drawable.calamity_ducks))
    style.addImage("calamity_driftwood", decodeSprite(context, R.drawable.calamity_driftwood))
    style.addImage("calamity_storm", decodeSprite(context, R.drawable.calamity_storm))
    style.addImage("calamity_lightning", decodeSprite(context, R.drawable.calamity_lightning))
    style.addImage("player_ally", decodeSprite(context, R.drawable.player_ally))
    for (key in KinCatalog.ALL_SPRITE_KEYS) {
        style.addImage(key, decodeSprite(context, KinCatalog.drawableRes(key)))
    }
    // Reversible Christmas sprite variants (registered alongside untouched originals).
    style.addImage("xmas_res_tree_pine", decodeSprite(context, R.drawable.xmas_res_tree_pine))
    style.addImage("xmas_res_tree_oak", decodeSprite(context, R.drawable.xmas_res_tree_oak))
    style.addImage("xmas_struct_hut", decodeSprite(context, R.drawable.xmas_struct_hut))
    style.addImage("xmas_struct_hut_lv2", decodeSprite(context, R.drawable.xmas_struct_hut_lv2))
    style.addImage("xmas_struct_hut_lv3", decodeSprite(context, R.drawable.xmas_struct_hut_lv3))
    style.addImage("xmas_struct_hut_lv4", decodeSprite(context, R.drawable.xmas_struct_hut_lv4))
    style.addImage("xmas_struct_farm", decodeSprite(context, R.drawable.xmas_struct_farm))
    style.addImage("xmas_struct_farm_lv2", decodeSprite(context, R.drawable.xmas_struct_farm_lv2))
    style.addImage("xmas_struct_market", decodeSprite(context, R.drawable.xmas_struct_market))
    style.addImage("xmas_struct_watchtower", decodeSprite(context, R.drawable.xmas_struct_watchtower))
    style.addImage("xmas_struct_watchtower_lv2", decodeSprite(context, R.drawable.xmas_struct_watchtower_lv2))
    style.addImage("xmas_struct_outpost", decodeSprite(context, R.drawable.xmas_struct_outpost))
    style.addImage("xmas_struct_outpost_lv2", decodeSprite(context, R.drawable.xmas_struct_outpost_lv2))
    style.addImage("xmas_struct_monument", decodeSprite(context, R.drawable.xmas_struct_monument))
    style.addImage("xmas_struct_monument_lv2", decodeSprite(context, R.drawable.xmas_struct_monument_lv2))
    style.addImage("xmas_struct_warehouse_lv1", decodeSprite(context, R.drawable.xmas_struct_warehouse_lv1))
    style.addImage("xmas_struct_warehouse_lv2", decodeSprite(context, R.drawable.xmas_struct_warehouse_lv2))
    style.addImage("xmas_relic_treasure_chest", decodeSprite(context, R.drawable.xmas_relic_treasure_chest))

    val now = System.currentTimeMillis()
    val occupiedH3 = state.occupiedH3()
    val (previewCenter, previewRadius) = state.previewTarget()
    style.addSource(GeoJsonSource(SRC_HEXES, GeoJsonBuilder.buildHexesGeoJson(state.hexesById.values, state.currentH3, state.inRangeH3, now, state.territory.hasHome)))
    style.addSource(GeoJsonSource(SRC_TERRITORY, GeoJsonBuilder.buildTerritoryGeoJson(state.territory)))
    style.addSource(GeoJsonSource(SRC_TERRITORY_ORPHANS, GeoJsonBuilder.buildOrphanRingsGeoJson(state.territory)))
    style.addSource(GeoJsonSource(SRC_TERRITORY_PREVIEW, GeoJsonBuilder.buildPlacementPreviewGeoJson(previewCenter, previewRadius)))
    style.addSource(GeoJsonSource(SRC_MARKET_VALID, GeoJsonBuilder.buildMarketPlacementGeoJson(state.hexesById.values, occupiedH3, state.previewBuildKind == "market" || state.previewBuildKind == "harbor", state.previewBuildKind)))
    val relocCenter = state.relocatingStructureId?.let { id -> state.structuresById[id]?.let { state.hexesById[it.h3Index]?.takeIf { hex -> hex.isActive }?.center } }
    style.addSource(GeoJsonSource(SRC_HOME_PLACE_RING, buildVerifiedHomePlacementRingGeoJson(state.player, state.currentH3, state.territory.hasHome, state.homePlaceH3)))
    style.addSource(GeoJsonSource(SRC_RELOCATE_RING, GeoJsonBuilder.buildRelocateRingGeoJson(relocCenter, state.relocatingStructureId != null)))
    style.addSource(GeoJsonSource(SRC_PLACES, URI("$tileBaseUrl/api/v1/tiles/places.geojson?r=$tileNonce")))
    style.addSource(GeoJsonSource(SRC_RESOURCES, GeoJsonBuilder.buildResourceNodesGeoJson(state.hexesById.values, occupiedH3, now, state.seasonTheme, state.inRangeH3)))
    style.addSource(GeoJsonSource(SRC_SHROUD, GeoJsonBuilder.buildShroudGeoJson(state.hexesById.values)))
    style.addSource(GeoJsonSource(SRC_FOG, GeoJsonBuilder.buildFogGeoJson(state.hexesById.values)))
    style.addSource(GeoJsonSource(SRC_HARVEST_PIPS, GeoJsonBuilder.buildHarvestPipsGeoJson(state.hexesById.values, state.inRangeH3, now)))
    style.addSource(GeoJsonSource(SRC_STRUCTURES, GeoJsonBuilder.buildStructuresGeoJson(state.structuresById.values, state.hexesById, state.seasonTheme, now, state.player?.id)))
    style.addSource(GeoJsonSource(SRC_CLAIMED_RELICS, GeoJsonBuilder.buildClaimedRareRelicsGeoJson(state.claimedRareRelics, state.hexesById)))
    style.addSource(GeoJsonSource(SRC_FINDINGS, GeoJsonBuilder.buildFindingsGeoJson(state.findingsById.values, state.hexesById, state.seasonTheme)))
    style.addSource(GeoJsonSource(SRC_WANDERING, GeoJsonBuilder.buildWanderingSpawnsGeoJson(state.wanderingSpawnsById.values, state.hexesById)))
    style.addSource(GeoJsonSource(SRC_TRAIL_LINE, GeoJsonBuilder.buildTrailRouteGeoJson(state.activeTrail)))
    style.addSource(GeoJsonSource(SRC_TRAIL_POINTS, GeoJsonBuilder.buildTrailWaypointsGeoJson(state.activeTrail)))
    style.addSource(GeoJsonSource(SRC_STORMS, GeoJsonBuilder.buildPolderStormsGeoJson(state.activeStormsById.values, state.hexesById, state.structuresById.values)))
    style.addSource(GeoJsonSource(SRC_PLAYERS, GeoJsonBuilder.buildNearbyPlayersGeoJson(state.nearbyPlayers, state.hexesById, selfH3 = state.currentH3)))
    val initHasCoLocatedAlly = state.currentH3 != null && state.nearbyPlayers.any { it.h3Index == state.currentH3 }
    style.addSource(
        GeoJsonSource(
            SRC_SELF,
            GeoJsonBuilder.buildSelfMarkerGeoJson(
                state.displayLat,
                state.displayLon,
                state.headingDeg,
                state.player?.avatarSpriteKey.orEmpty(),
                hasCoLocatedAlly = initHasCoLocatedAlly,
            ),
        ),
    )

    // Invisible hex hit-test layer over authenticated server-masked painted cel-art raster tiles.
    style.addLayer(
        FillLayer("hex-hit-layer", SRC_HEXES).withProperties(
            fillColor("#6EC64A"),
            fillOpacity(0.01f),
        ),
    )
    style.addLayer(
        FillLayer("hex-harvested-tint", SRC_HEXES)
            .withFilter(Expression.eq(Expression.get("is_harvested"), Expression.literal(true)))
            .withProperties(
                fillColor("#5A4E36"),
                fillOpacity(0.18f),
            ),
    )
    style.addLayer(
        FillLayer("hex-outside-territory-tint", SRC_HEXES)
            .withFilter(Expression.eq(Expression.get("outside_territory"), Expression.literal(true)))
            .withProperties(
                fillColor("#2C405A"),
                fillOpacity(0.16f),
            ),
    )
    style.addLayer(
        FillLayer("territory-fill", SRC_TERRITORY).withProperties(
            fillColor("#FFB830"),
            fillOpacity(0.14f),
        ),
    )
    style.addLayer(
        LineLayer("territory-border-glow", SRC_TERRITORY).withProperties(
            lineColor("#FFD54F"),
            lineWidth(6.0f),
            lineOpacity(0.35f),
            lineBlur(3.0f),
        ),
    )
    style.addLayer(
        LineLayer("territory-border-line", SRC_TERRITORY).withProperties(
            lineColor("#F4A618"),
            lineWidth(2.6f),
            lineOpacity(0.92f),
        ),
    )
    style.addLayer(
        LineLayer("territory-orphan-ring", SRC_TERRITORY_ORPHANS).withProperties(
            lineColor("#788696"),
            lineWidth(2.4f),
            lineDasharray(arrayOf(3.0f, 2.5f)),
            lineOpacity(0.85f),
        ),
    )
    style.addLayer(
        FillLayer("territory-preview-fill", SRC_TERRITORY_PREVIEW).withProperties(
            fillColor("#FFE066"),
            fillOpacity(0.14f),
        ),
    )
    style.addLayer(
        LineLayer("territory-preview-line", SRC_TERRITORY_PREVIEW).withProperties(
            lineColor("#FF9800"),
            lineWidth(2.6f),
            lineDasharray(arrayOf(2.5f, 2.0f)),
            lineOpacity(0.92f),
        ),
    )
    style.addLayer(
        FillLayer("market-valid-fill", SRC_MARKET_VALID).withProperties(
            fillColor("#26A69A"),
            fillOpacity(0.24f),
        ),
    )
    style.addLayer(
        LineLayer("market-valid-line", SRC_MARKET_VALID).withProperties(
            lineColor("#FFD54F"),
            lineWidth(2.2f),
            lineOpacity(0.90f),
        ),
    )
    style.addLayer(
        FillLayer("home-place-ring-fill", SRC_HOME_PLACE_RING).withProperties(
            fillColor("#26A69A"),
            fillOpacity(0.14f),
        ),
    )
    style.addLayer(
        LineLayer("home-place-ring-line", SRC_HOME_PLACE_RING).withProperties(
            lineColor("#FFD54F"),
            lineWidth(2.6f),
            lineDasharray(arrayOf(3.0f, 2.0f)),
            lineOpacity(0.92f),
        ),
    )
    style.addLayer(
        FillLayer("relocate-ring-fill", SRC_RELOCATE_RING).withProperties(
            fillColor("#FFB300"),
            fillOpacity(0.16f),
        ),
    )
    style.addLayer(
        LineLayer("relocate-ring-line", SRC_RELOCATE_RING).withProperties(
            lineColor("#FF6F00"),
            lineWidth(2.6f),
            lineDasharray(arrayOf(2.5f, 2.0f)),
            lineOpacity(0.92f),
        ),
    )
    style.addLayer(
        LineLayer("hex-outline", SRC_HEXES).withProperties(
            lineColor("#FFF3C4"),
            lineWidth(1.0f),
            lineOpacity(0.12f),
        ),
    )
    style.addLayer(
        LineLayer("hex-frontier-outline", SRC_HEXES)
            .withFilter(Expression.eq(Expression.get("is_frontier"), Expression.literal(true)))
            .withProperties(
                lineColor("#26A69A"),
                lineWidth(2.4f),
                lineDasharray(arrayOf(3.0f, 2.0f)),
                lineOpacity(0.88f),
            ),
    )
    style.addLayer(
        LineLayer("hex-inrange-casing", SRC_HEXES)
            .withFilter(Expression.eq(Expression.get("is_in_range"), Expression.literal(true)))
            .withProperties(
                lineColor("#4A3E2D"),
                lineWidth(4.0f),
                lineOpacity(0.62f),
            ),
    )
    style.addLayer(
        LineLayer("hex-inrange-outline", SRC_HEXES)
            .withFilter(Expression.eq(Expression.get("is_in_range"), Expression.literal(true)))
            .withProperties(
                lineColor("#FFE066"),
                lineWidth(2.4f),
            ),
    )
    style.addLayer(
        LineLayer("hex-current-casing", SRC_HEXES)
            .withFilter(Expression.eq(Expression.get("is_current"), Expression.literal(true)))
            .withProperties(
                lineColor("#4A3E2D"),
                lineWidth(5.4f),
                lineOpacity(0.68f),
            ),
    )
    style.addLayer(
        LineLayer("hex-current-outline", SRC_HEXES)
            .withFilter(Expression.eq(Expression.get("is_current"), Expression.literal(true)))
            .withProperties(
                lineColor("#FFB300"),
                lineWidth(3.6f),
            ),
    )
    style.addLayer(
        SymbolLayer("places-label", SRC_PLACES).withProperties(
            textField(Expression.get("name")),
            textFont(arrayOf("Noto Sans Bold")),
            textSize(
                Expression.interpolate(
                    Expression.linear(),
                    Expression.zoom(),
                    Expression.stop(11.0, 12.0f),
                    Expression.stop(14.5, 16.0f),
                ),
            ),
            textColor("#3A2614"),
            textHaloColor("#FFF8DC"),
            textHaloWidth(2.0f),
            textOptional(true),
        ),
    )
    style.addLayer(
        CircleLayer("resource-nodes-shadow", SRC_RESOURCES).apply {
            minZoom = 13.5f
            setProperties(
                circleColor("#2A1D12"),
                circleOpacity(0.32f),
                circleBlur(0.6f),
                circlePitchAlignment(Property.CIRCLE_PITCH_ALIGNMENT_MAP),
                circleRadius(
                    Expression.interpolate(
                        Expression.exponential(1.75f),
                        Expression.zoom(),
                        Expression.stop(13.5, 8.5f),
                        Expression.stop(15.5, 18.0f),
                        Expression.stop(17.0, 28.5f),
                        Expression.stop(19.0, 45.0f),
                    ),
                ),
            )
        },
    )
    style.addLayer(
        CircleLayer("resource-nodes-pedestal", SRC_RESOURCES).apply {
            minZoom = 13.5f
            setProperties(
                circleColor("#FFFDF4"),
                circleOpacity(0.95f),
                circleStrokeColor(
                    Expression.switchCase(
                        Expression.eq(Expression.get("is_in_range"), Expression.literal(true)),
                        Expression.color(android.graphics.Color.parseColor("#C89B3C")),
                        Expression.color(android.graphics.Color.parseColor("#3E2A1A")),
                    ),
                ),
                circleStrokeWidth(2.2f),
                circleStrokeOpacity(0.95f),
                circlePitchAlignment(Property.CIRCLE_PITCH_ALIGNMENT_MAP),
                circleRadius(
                    Expression.interpolate(
                        Expression.exponential(1.75f),
                        Expression.zoom(),
                        Expression.stop(13.5, 7.0f),
                        Expression.stop(15.5, 16.0f),
                        Expression.stop(17.0, 26.0f),
                        Expression.stop(19.0, 42.0f),
                    ),
                ),
            )
        },
    )
    style.addLayer(
        SymbolLayer("resource-nodes-symbol", SRC_RESOURCES).apply {
            minZoom = 13.5f
            setProperties(
                iconImage(Expression.get("sprite")),
                iconSize(
                    Expression.interpolate(
                        Expression.exponential(1.6f),
                        Expression.zoom(),
                        Expression.stop(13.5, 0.16f),
                        Expression.stop(15.5, 0.58f),
                        Expression.stop(17.0, 1.38f),
                        Expression.stop(19.0, 2.75f),
                    ),
                ),
                iconAllowOverlap(true),
                iconIgnorePlacement(true),
            )
        },
    )
    style.addLayer(
        FillLayer("shroud-fill", SRC_SHROUD).withProperties(
            fillPattern(IMG_FOG_PATTERN),
            fillOpacity(1.0f),
        ),
    )
    style.addLayer(
        LineLayer("shroud-edge-feather", SRC_SHROUD).withProperties(
            lineColor("#E6DFCE"),
            lineWidth(36.0f),
            lineBlur(26.0f),
            lineJoin(Property.LINE_JOIN_ROUND),
            lineCap(Property.LINE_CAP_ROUND),
            lineOpacity(1.0f),
        ),
    )
    style.addLayer(
        LineLayer("fog-edge-shadow", SRC_FOG).withProperties(
            lineColor("#EAE4D4"),
            lineWidth(62.0f),
            lineBlur(44.0f),
            lineJoin(Property.LINE_JOIN_ROUND),
            lineCap(Property.LINE_CAP_ROUND),
            lineOpacity(1.0f),
        ),
    )
    style.addLayer(
        FillLayer("fog-fill", SRC_FOG).withProperties(
            fillPattern(IMG_FOG_PATTERN),
            fillOpacity(1.0f),
        ),
    )
    style.addLayer(
        FillLayer("fog-wisps-fill", SRC_FOG).withProperties(
            fillPattern(IMG_FOG_WISPS),
            fillOpacity(1.0f),
        ),
    )
    style.addLayer(
        LineLayer("fog-edge-feather", SRC_FOG).withProperties(
            lineColor("#E6DFCE"),
            lineWidth(48.0f),
            lineBlur(34.0f),
            lineJoin(Property.LINE_JOIN_ROUND),
            lineCap(Property.LINE_CAP_ROUND),
            lineOpacity(1.0f),
        ),
    )
    style.addLayer(
        SymbolLayer("harvest-pip-symbol", SRC_HARVEST_PIPS).withProperties(
            iconImage("res_harvest_ready"),
            iconSize(
                Expression.interpolate(
                    Expression.exponential(1.7f),
                    Expression.zoom(),
                    Expression.stop(13.0, 0.14f),
                    Expression.stop(15.0, 0.28f),
                    Expression.stop(17.0, 0.56f),
                    Expression.stop(19.0, 0.95f),
                ),
            ),
            iconAllowOverlap(true),
            iconIgnorePlacement(true),
        ),
    )
    style.addLayer(
        CircleLayer("structures-beacon-ring-layer", SRC_STRUCTURES)
            .withFilter(Expression.eq(Expression.get("is_beacon"), Expression.literal(true)))
            .withProperties(
                circleColor("#FFB300"),
                circleOpacity(0.14f),
                circleStrokeColor("#FFD54F"),
                circleStrokeWidth(2.6f),
                circlePitchAlignment(Property.CIRCLE_PITCH_ALIGNMENT_MAP),
                circleRadius(
                    Expression.interpolate(
                        Expression.exponential(1.5f),
                        Expression.zoom(),
                        Expression.stop(13.0, 14.0f),
                        Expression.stop(16.0, 32.0f),
                        Expression.stop(18.0, 52.0f),
                    ),
                ),
            ),
    )
    style.addLayer(
        CircleLayer("structures-halo-layer", SRC_STRUCTURES).withProperties(
            circleColor(Expression.get("color")),
            circleOpacity(Expression.get("ring_opacity")),
            circleStrokeColor(Expression.get("ring_color")),
            circleStrokeWidth(Expression.get("ring_width")),
            circlePitchAlignment(Property.CIRCLE_PITCH_ALIGNMENT_MAP),
            circleRadius(
                Expression.interpolate(
                    Expression.exponential(1.5f),
                    Expression.zoom(),
                    Expression.stop(13.0, 8.0f),
                    Expression.stop(16.0, 22.0f),
                    Expression.stop(18.0, 36.0f),
                ),
            ),
        ),
    )
    style.addLayer(
        SymbolLayer("structures-symbol", SRC_STRUCTURES).withProperties(
            iconImage(Expression.get("icon")),
            iconAnchor(Property.ICON_ANCHOR_BOTTOM),
            iconOffset(arrayOf(0f, 22f)),
            iconSize(
                Expression.interpolate(
                    Expression.exponential(1.65f),
                    Expression.zoom(),
                    Expression.stop(12.0, 0.24f),
                    Expression.stop(14.0, 0.46f),
                    Expression.stop(16.0, 0.82f),
                    Expression.stop(18.0, 1.32f),
                ),
            ),
            iconAllowOverlap(true),
            iconIgnorePlacement(true),
        ),
    )
    style.addLayer(
        CircleLayer("structures-collect-badge-bg", SRC_STRUCTURES)
            .withFilter(Expression.eq(Expression.get("collect_ready"), Expression.literal(true)))
            .withProperties(
                circleColor("#FFF8E7"),
                circleOpacity(0.95f),
                circleStrokeColor("#E6A817"),
                circleStrokeWidth(2.0f),
                circleTranslate(arrayOf(0f, -28f)),
                circleRadius(
                    Expression.interpolate(
                        Expression.exponential(1.5f),
                        Expression.zoom(),
                        Expression.stop(12.0, 7.0f),
                        Expression.stop(14.0, 9.0f),
                        Expression.stop(16.0, 12.0f),
                        Expression.stop(18.0, 15.0f),
                    ),
                ),
            ),
    )
    style.addLayer(
        SymbolLayer("structures-collect-badge-icon", SRC_STRUCTURES)
            .withFilter(Expression.eq(Expression.get("collect_ready"), Expression.literal(true)))
            .withProperties(
                iconImage(Expression.get("collect_icon")),
                iconAnchor(Property.ICON_ANCHOR_CENTER),
                iconTranslate(arrayOf(0f, -28f)),
                iconSize(
                    Expression.interpolate(
                        Expression.exponential(1.5f),
                        Expression.zoom(),
                        Expression.stop(12.0, 0.11f),
                        Expression.stop(14.0, 0.16f),
                        Expression.stop(16.0, 0.24f),
                        Expression.stop(18.0, 0.34f),
                    ),
                ),
                iconAllowOverlap(true),
                iconIgnorePlacement(true),
            ),
    )
    style.addLayer(
        SymbolLayer("claimed-relics-symbol", SRC_CLAIMED_RELICS).withProperties(
            iconImage(Expression.get("icon")),
            iconAnchor(Property.ICON_ANCHOR_BOTTOM),
            iconOffset(arrayOf(0f, 16f)),
            iconOpacity(0.42f),
            iconSize(
                Expression.interpolate(
                    Expression.exponential(1.65f),
                    Expression.zoom(),
                    Expression.stop(12.0, 0.16f),
                    Expression.stop(14.0, 0.30f),
                    Expression.stop(16.0, 0.50f),
                    Expression.stop(18.0, 0.80f),
                ),
            ),
            iconAllowOverlap(true),
            iconIgnorePlacement(true),
        ),
    )
    style.addLayer(
        LineLayer("trail-route-casing", SRC_TRAIL_LINE).withProperties(
            lineColor("#1A2B2A"),
            lineWidth(7.5f),
            lineOpacity(0.92f),
        ),
    )
    style.addLayer(
        LineLayer("trail-route-line", SRC_TRAIL_LINE).withProperties(
            lineColor("#00E5FF"),
            lineWidth(4.5f),
            lineDasharray(arrayOf(2.0f, 1.2f)),
            lineOpacity(1.0f),
        ),
    )
    style.addLayer(
        CircleLayer("trail-beacon-circle", SRC_TRAIL_POINTS).withProperties(
            circleColor(Expression.get("color")),
            circleRadius(13.0f),
            circleStrokeColor("#FFFFFF"),
            circleStrokeWidth(3.0f),
            circleOpacity(0.98f),
        ),
    )
    style.addLayer(
        CircleLayer("storm-halo-layer", SRC_STORMS).withProperties(
            circleColor("#7C4DFF"),
            circleOpacity(0.40f),
            circleStrokeColor("#EDE7F6"),
            circleStrokeWidth(3.0f),
            circlePitchAlignment(Property.CIRCLE_PITCH_ALIGNMENT_MAP),
            circleRadius(
                Expression.interpolate(
                    Expression.exponential(1.5f),
                    Expression.zoom(),
                    Expression.stop(13.0, 12.0f),
                    Expression.stop(16.0, 28.0f),
                    Expression.stop(18.0, 44.0f),
                ),
            ),
        ),
    )
    style.addLayer(
        SymbolLayer("storm-calamity-icon", SRC_STORMS).withProperties(
            iconImage(Expression.get("icon")),
            iconAnchor(Property.ICON_ANCHOR_CENTER),
            iconTranslate(arrayOf(0f, -30f)),
            iconSize(
                Expression.interpolate(
                    Expression.exponential(1.5f),
                    Expression.zoom(),
                    Expression.stop(12.0, 0.16f),
                    Expression.stop(14.0, 0.24f),
                    Expression.stop(16.0, 0.36f),
                    Expression.stop(18.0, 0.48f),
                ),
            ),
            iconAllowOverlap(true),
            iconIgnorePlacement(true),
        ),
    )
    style.addLayer(
        CircleLayer("wandering-halo-layer", SRC_WANDERING).withProperties(
            circleColor("#FF6D00"),
            circleOpacity(0.32f),
            circleStrokeColor("#FFF3E0"),
            circleStrokeWidth(2.4f),
            circlePitchAlignment(Property.CIRCLE_PITCH_ALIGNMENT_MAP),
            circleRadius(
                Expression.interpolate(
                    Expression.exponential(1.5f),
                    Expression.zoom(),
                    Expression.stop(13.0, 9.0f),
                    Expression.stop(16.0, 22.0f),
                    Expression.stop(18.0, 36.0f),
                ),
            ),
        ),
    )
    style.addLayer(
        SymbolLayer("wandering-symbol", SRC_WANDERING).withProperties(
            iconImage(Expression.get("icon")),
            iconAnchor(Property.ICON_ANCHOR_BOTTOM),
            iconOffset(arrayOf(0f, 18f)),
            iconSize(
                Expression.interpolate(
                    Expression.exponential(1.65f),
                    Expression.zoom(),
                    Expression.stop(12.0, 0.22f),
                    Expression.stop(14.0, 0.42f),
                    Expression.stop(16.0, 0.72f),
                    Expression.stop(18.0, 1.12f),
                ),
            ),
            iconAllowOverlap(true),
            iconIgnorePlacement(true),
        ),
    )
    style.addLayer(
        CircleLayer("findings-halo-layer", SRC_FINDINGS).withProperties(
            circleColor(Expression.get("color")),
            circleOpacity(0.45f),
            circleBlur(0.65f),
            circlePitchAlignment(Property.CIRCLE_PITCH_ALIGNMENT_MAP),
            circleRadius(
                Expression.interpolate(
                    Expression.exponential(1.5f),
                    Expression.zoom(),
                    Expression.stop(13.0, 12.0f),
                    Expression.stop(16.0, 28.0f),
                    Expression.stop(18.0, 44.0f),
                ),
            ),
        ),
    )
    style.addLayer(
        CircleLayer("findings-ring-layer", SRC_FINDINGS).withProperties(
            circleColor(Expression.get("color")),
            circleOpacity(0.18f),
            circleStrokeColor("#FFFDF4"),
            circleStrokeWidth(2.0f),
            circlePitchAlignment(Property.CIRCLE_PITCH_ALIGNMENT_MAP),
            circleRadius(
                Expression.interpolate(
                    Expression.exponential(1.5f),
                    Expression.zoom(),
                    Expression.stop(13.0, 8.0f),
                    Expression.stop(16.0, 19.0f),
                    Expression.stop(18.0, 30.0f),
                ),
            ),
        ),
    )
    style.addLayer(
        SymbolLayer("findings-symbol", SRC_FINDINGS).withProperties(
            iconImage(Expression.get("icon")),
            iconAnchor(Property.ICON_ANCHOR_BOTTOM),
            iconOffset(arrayOf(0f, 16f)),
            iconSize(
                Expression.interpolate(
                    Expression.exponential(1.65f),
                    Expression.zoom(),
                    Expression.stop(12.0, 0.22f),
                    Expression.stop(14.0, 0.42f),
                    Expression.stop(16.0, 0.72f),
                    Expression.stop(18.0, 1.18f),
                ),
            ),
            iconAllowOverlap(true),
            iconIgnorePlacement(true),
        ),
    )
    style.addLayer(
        SymbolLayer("players-symbol", SRC_PLAYERS).withProperties(
            iconImage(Expression.get("icon")),
            iconOpacity(Expression.get("opacity")),
            iconAnchor(Property.ICON_ANCHOR_BOTTOM),
            iconSize(
                Expression.interpolate(
                    Expression.exponential(1.5f),
                    Expression.zoom(),
                    Expression.stop(12.0, 0.20f),
                    Expression.stop(15.0, 0.45f),
                    Expression.stop(18.0, 0.85f),
                ),
            ),
            iconAllowOverlap(true),
            iconIgnorePlacement(true),
        ),
    )
    style.addLayer(
        CircleLayer("self-pulse-ring", SRC_SELF).withProperties(
            circleColor("#42A5F5"),
            circleOpacity(0.32f),
            circleRadius(14.0f),
            circleStrokeColor("#90CAF9"),
            circleStrokeWidth(2.0f),
            circleStrokeOpacity(0.55f),
            circlePitchAlignment(Property.CIRCLE_PITCH_ALIGNMENT_MAP),
        ),
    )
    style.addLayer(
        CircleLayer("self-circle", SRC_SELF).withProperties(
            circleColor("#1E88E5"),
            circleRadius(8.0f),
            circleStrokeColor("#FFFFFF"),
            circleStrokeWidth(2.5f),
        ),
    )
    style.addLayer(
        SymbolLayer("self-avatar-symbol", SRC_SELF)
            .withFilter(Expression.neq(Expression.get("icon"), Expression.literal("")))
            .withProperties(
                iconImage(Expression.get("icon")),
                iconOpacity(Expression.get("opacity")),
                iconAnchor(Property.ICON_ANCHOR_BOTTOM),
                iconOffset(arrayOf(0f, -6f)),
                iconSize(
                    Expression.interpolate(
                        Expression.exponential(1.5f),
                        Expression.zoom(),
                        Expression.stop(12.0, 0.20f),
                        Expression.stop(15.0, 0.42f),
                        Expression.stop(18.0, 0.78f),
                    ),
                ),
                iconAllowOverlap(true),
                iconIgnorePlacement(true),
            ),
    )
    style.addLayer(
        SymbolLayer("self-heading-symbol", SRC_SELF).withProperties(
            iconImage(IMG_HEADING),
            iconSize(
                Expression.interpolate(
                    Expression.linear(),
                    Expression.zoom(),
                    Expression.stop(12.0, 0.75f),
                    Expression.stop(15.0, 1.10f),
                    Expression.stop(18.0, 1.50f),
                ),
            ),
            iconRotate(Expression.get("bearing")),
            iconRotationAlignment(Property.ICON_ROTATION_ALIGNMENT_MAP),
            iconAllowOverlap(true),
            iconIgnorePlacement(true),
        ),
    )
}

private fun GameUiState.occupiedH3(): Set<String> =
    findingsById.values.map { it.h3Index }.toSet() + structuresById.values.map { it.h3Index }.toSet()

private fun GameUiState.previewTarget(): Pair<LatLngDto?, Int> {
    val hex = (selectedSheet as? SelectedSheet.Hex)?.hex?.takeIf { it.isActive } ?: return null to 0
    val radius = StructureBlueprints.buildRadiusFor(previewBuildKind)
    if (radius <= 0) return null to 0
    return hex.center?.let { it to radius } ?: (null to 0)
}

private fun syncWorldSources(style: Style, state: GameUiState) {
    val now = System.currentTimeMillis()
    val occupiedH3 = state.occupiedH3()
    val (previewCenter, previewRadius) = state.previewTarget()
    style.getSourceAs<GeoJsonSource>(SRC_HEXES)
        ?.setGeoJson(GeoJsonBuilder.buildHexesGeoJson(state.hexesById.values, state.currentH3, state.inRangeH3, now, state.territory.hasHome))
    style.getSourceAs<GeoJsonSource>(SRC_TERRITORY)
        ?.setGeoJson(GeoJsonBuilder.buildTerritoryGeoJson(state.territory))
    style.getSourceAs<GeoJsonSource>(SRC_TERRITORY_ORPHANS)
        ?.setGeoJson(GeoJsonBuilder.buildOrphanRingsGeoJson(state.territory))
    style.getSourceAs<GeoJsonSource>(SRC_TERRITORY_PREVIEW)
        ?.setGeoJson(GeoJsonBuilder.buildPlacementPreviewGeoJson(previewCenter, previewRadius))
    style.getSourceAs<GeoJsonSource>(SRC_MARKET_VALID)
        ?.setGeoJson(GeoJsonBuilder.buildMarketPlacementGeoJson(state.hexesById.values, occupiedH3, state.previewBuildKind == "market" || state.previewBuildKind == "harbor", state.previewBuildKind))
    val relocCenter = state.relocatingStructureId?.let { id -> state.structuresById[id]?.let { state.hexesById[it.h3Index]?.takeIf { hex -> hex.isActive }?.center } }
    style.getSourceAs<GeoJsonSource>(SRC_HOME_PLACE_RING)
        ?.setGeoJson(buildVerifiedHomePlacementRingGeoJson(state.player, state.currentH3, state.territory.hasHome, state.homePlaceH3))
    style.getSourceAs<GeoJsonSource>(SRC_RELOCATE_RING)
        ?.setGeoJson(GeoJsonBuilder.buildRelocateRingGeoJson(relocCenter, state.relocatingStructureId != null))
    style.getSourceAs<GeoJsonSource>(SRC_RESOURCES)
        ?.setGeoJson(GeoJsonBuilder.buildResourceNodesGeoJson(state.hexesById.values, occupiedH3, now, state.seasonTheme, state.inRangeH3))
    style.getSourceAs<GeoJsonSource>(SRC_SHROUD)
        ?.setGeoJson(GeoJsonBuilder.buildShroudGeoJson(state.hexesById.values))
    style.getSourceAs<GeoJsonSource>(SRC_FOG)
        ?.setGeoJson(GeoJsonBuilder.buildFogGeoJson(state.hexesById.values))
    style.getSourceAs<GeoJsonSource>(SRC_HARVEST_PIPS)
        ?.setGeoJson(GeoJsonBuilder.buildHarvestPipsGeoJson(state.hexesById.values, state.inRangeH3, now))
    style.getSourceAs<GeoJsonSource>(SRC_STRUCTURES)
        ?.setGeoJson(GeoJsonBuilder.buildStructuresGeoJson(state.structuresById.values, state.hexesById, state.seasonTheme, now, state.player?.id))
    style.getSourceAs<GeoJsonSource>(SRC_CLAIMED_RELICS)
        ?.setGeoJson(GeoJsonBuilder.buildClaimedRareRelicsGeoJson(state.claimedRareRelics, state.hexesById))
    style.getSourceAs<GeoJsonSource>(SRC_FINDINGS)
        ?.setGeoJson(GeoJsonBuilder.buildFindingsGeoJson(state.findingsById.values, state.hexesById, state.seasonTheme))
    style.getSourceAs<GeoJsonSource>(SRC_WANDERING)
        ?.setGeoJson(GeoJsonBuilder.buildWanderingSpawnsGeoJson(state.wanderingSpawnsById.values, state.hexesById))
    style.getSourceAs<GeoJsonSource>(SRC_TRAIL_LINE)
        ?.setGeoJson(GeoJsonBuilder.buildTrailRouteGeoJson(state.activeTrail))
    style.getSourceAs<GeoJsonSource>(SRC_TRAIL_POINTS)
        ?.setGeoJson(GeoJsonBuilder.buildTrailWaypointsGeoJson(state.activeTrail))
    style.getSourceAs<GeoJsonSource>(SRC_STORMS)
        ?.setGeoJson(GeoJsonBuilder.buildPolderStormsGeoJson(state.activeStormsById.values, state.hexesById, state.structuresById.values))
    style.getSourceAs<GeoJsonSource>(SRC_PLAYERS)
        ?.setGeoJson(GeoJsonBuilder.buildNearbyPlayersGeoJson(state.nearbyPlayers, state.hexesById, selfH3 = state.currentH3))
}

private fun handleMapFeatureTap(
    map: MapLibreMap,
    latLng: LatLng,
    viewModel: GameViewModel,
) {
    val pt = map.projection.toScreenLocation(latLng)

    val storm = map.queryRenderedFeatures(pt, "storm-calamity-icon", "storm-halo-layer").firstOrNull()
    if (storm != null && storm.hasProperty("id")) {
        viewModel.selectStorm(storm.getStringProperty("id"))
        return
    }

    val wandering = map.queryRenderedFeatures(pt, "wandering-symbol", "wandering-halo-layer").firstOrNull()
    if (wandering != null && wandering.hasProperty("id")) {
        viewModel.selectWandering(wandering.getStringProperty("id"))
        return
    }

    val finding = map.queryRenderedFeatures(pt, "findings-symbol", "findings-ring-layer", "findings-halo-layer").firstOrNull()
    if (finding != null && finding.hasProperty("id")) {
        viewModel.selectFinding(finding.getStringProperty("id"))
        return
    }

    val structure = map.queryRenderedFeatures(pt, "structures-collect-badge-icon", "structures-symbol", "structures-halo-layer").firstOrNull()
    if (structure != null && structure.hasProperty("id")) {
        viewModel.selectStructure(structure.getStringProperty("id"))
        return
    }

    val resourceNode = map.queryRenderedFeatures(pt, "resource-nodes-symbol").firstOrNull()
    if (resourceNode != null && resourceNode.hasProperty("h3_index")) {
        viewModel.selectHex(resourceNode.getStringProperty("h3_index"))
        return
    }

    val hex = map.queryRenderedFeatures(pt, "hex-hit-layer").firstOrNull()
    if (hex != null && hex.hasProperty("h3_index")) {
        viewModel.selectHex(hex.getStringProperty("h3_index"))
    }
}
