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
import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.MyLocation
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.FilterChip
import androidx.compose.material3.FloatingActionButton
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.font.FontWeight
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
import nl.yurick.civ.data.StructureBlueprints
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
import org.maplibre.android.style.layers.PropertyFactory.circleRadius
import org.maplibre.android.style.layers.PropertyFactory.circleStrokeColor
import org.maplibre.android.style.layers.PropertyFactory.circleStrokeWidth
import org.maplibre.android.style.layers.PropertyFactory.fillColor
import org.maplibre.android.style.layers.PropertyFactory.fillOpacity
import org.maplibre.android.style.layers.PropertyFactory.fillPattern
import org.maplibre.android.style.layers.PropertyFactory.iconAllowOverlap
import org.maplibre.android.style.layers.PropertyFactory.iconAnchor
import org.maplibre.android.style.layers.PropertyFactory.iconIgnorePlacement
import org.maplibre.android.style.layers.PropertyFactory.iconImage
import org.maplibre.android.style.layers.PropertyFactory.iconRotate
import org.maplibre.android.style.layers.PropertyFactory.iconRotationAlignment
import org.maplibre.android.style.layers.PropertyFactory.iconSize
import org.maplibre.android.style.layers.PropertyFactory.lineBlur
import org.maplibre.android.style.layers.PropertyFactory.lineColor
import org.maplibre.android.style.layers.PropertyFactory.lineDasharray
import org.maplibre.android.style.layers.PropertyFactory.lineOpacity
import org.maplibre.android.style.layers.PropertyFactory.lineWidth
import org.maplibre.android.style.layers.PropertyFactory.textAllowOverlap
import org.maplibre.android.style.layers.PropertyFactory.textAnchor
import org.maplibre.android.style.layers.PropertyFactory.textColor
import org.maplibre.android.style.layers.PropertyFactory.textField
import org.maplibre.android.style.layers.PropertyFactory.textFont
import org.maplibre.android.style.layers.PropertyFactory.textHaloColor
import org.maplibre.android.style.layers.PropertyFactory.textHaloWidth
import org.maplibre.android.style.layers.PropertyFactory.textMaxWidth
import org.maplibre.android.style.layers.PropertyFactory.textOffset
import org.maplibre.android.style.layers.PropertyFactory.textOptional
import org.maplibre.android.style.layers.PropertyFactory.textSize
import org.maplibre.android.style.layers.SymbolLayer
import org.maplibre.android.style.sources.GeoJsonSource
import java.net.URI
import kotlin.math.abs
import kotlin.math.roundToInt

private const val SRC_HEXES = "civ-hexes-src"
private const val SRC_TERRITORY = "civ-territory-src"
private const val SRC_TERRITORY_ORPHANS = "civ-territory-orphans-src"
private const val SRC_TERRITORY_PREVIEW = "civ-territory-preview-src"
private const val SRC_PLACES = "civ-places-src"
private const val SRC_RESOURCES = "civ-resources-src"
private const val SRC_SHROUD = "civ-shroud-src"
private const val SRC_FOG = "civ-fog-src"
private const val SRC_HARVEST_PIPS = "civ-harvest-pips-src"
private const val SRC_FINDINGS = "civ-findings-src"
private const val SRC_STRUCTURES = "civ-structures-src"
private const val SRC_PLAYERS = "civ-players-src"
private const val SRC_SELF = "civ-self-src"
private const val IMG_HEADING = "civ-player-heading"
private const val IMG_FOG_PATTERN = "civ-fog-pattern"

private val RESOURCE_OVERLAY_SPRITES: Map<String, Int> = mapOf(
    "res_tree_oak" to R.drawable.res_tree_oak,
    "res_tree_pine" to R.drawable.res_tree_pine,
    "res_rock_boulder" to R.drawable.res_rock_boulder,
    "res_rock_quarry" to R.drawable.res_rock_quarry,
    "res_food_wheat" to R.drawable.res_food_wheat,
    "res_food_berries" to R.drawable.res_food_berries,
    "res_food_cow" to R.drawable.res_food_cow,
    "res_food_fish" to R.drawable.res_food_fish,
    "res_science_study" to R.drawable.res_science_study,
)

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
        mutableStateOf(
            ContextCompat.checkSelfPermission(context, Manifest.permission.ACCESS_FINE_LOCATION) ==
                PackageManager.PERMISSION_GRANTED,
        )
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
    DisposableEffect(
        hasLocationPermission,
        state.debugWalkMode,
        state.settings.backgroundTrackingEnabled,
        state.settings.gpsIntervalMode,
    ) {
        if (hasLocationPermission && !state.debugWalkMode) {
            if (state.settings.backgroundTrackingEnabled) {
                tracker.stop()
                ExplorationForegroundService.start(context)
            } else {
                tracker.start(intervalMode = state.settings.gpsIntervalMode) { loc ->
                    viewModel.reportLocation(loc.latitude, loc.longitude, loc.accuracy, simulated = false)
                    val map = mapRef
                    if (map != null && !latestState.hasCenteredOnLiveGps) {
                        viewModel.markCenteredOnLiveGps()
                        map.animateCamera(
                            CameraUpdateFactory.newCameraPosition(
                                CameraPosition.Builder()
                                    .target(LatLng(loc.latitude, loc.longitude))
                                    .zoom(15.8)
                                    .tilt(latestState.cameraTilt)
                                    .bearing(latestState.cameraBearing)
                                    .build(),
                            ),
                            500,
                        )
                    }
                }
            }
        } else {
            tracker.stop()
        }
        onDispose { tracker.stop() }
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
        state.currentLat,
        state.currentLon,
        state.hasCenteredOnLiveGps,
        state.hasCenteredOnBootstrap,
    ) {
        val map = mapRef ?: return@LaunchedEffect
        val lat = state.currentLat ?: return@LaunchedEffect
        val lon = state.currentLon ?: return@LaunchedEffect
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
                Lifecycle.Event.ON_RESUME -> mapView.onResume()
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

    LaunchedEffect(mapRef, state.tileRefreshNonce) {
        val map = mapRef ?: return@LaunchedEffect
        if (state.tileRefreshNonce <= 0) return@LaunchedEffect
        val tileBase = latestState.serverUrl.trimEnd('/').ifBlank { BuildConfig.DEFAULT_API_BASE_URL }
        val styleJson = context.assets.open("civ_map_style.json").bufferedReader().use { it.readText() }
            .replace("?v=minish4", "?v=minish4&r=${state.tileRefreshNonce}")
            .replace("__TILE_BASE_URL__", tileBase)
        map.setStyle(Style.Builder().fromJson(styleJson)) { style ->
            initLayers(context, style, latestState, tileBase)
            mapStyleReady = style
        }
    }

    LaunchedEffect(
        mapStyleReady,
        state.regions,
        state.inRangeH3,
        state.hexesById,
        state.findingsById,
        state.structuresById,
        state.territory,
        state.selectedSheet,
        state.previewBuildKind,
        state.nearbyPlayers,
        state.currentH3,
    ) {
        val style = mapStyleReady ?: return@LaunchedEffect
        syncWorldSources(style, state)
    }

    LaunchedEffect(mapRef, state.tileRefreshNonce) {
        val map = mapRef ?: return@LaunchedEffect
        if (state.tileRefreshNonce <= 0) return@LaunchedEffect
        val tileBase = latestState.serverUrl.trimEnd('/').ifBlank { BuildConfig.DEFAULT_API_BASE_URL }
        val styleJson = context.assets.open("civ_map_style.json").bufferedReader().use { it.readText() }
            .replace("?v=minish4", "?v=minish4&r=${state.tileRefreshNonce}")
            .replace("__TILE_BASE_URL__", tileBase)
        map.setStyle(Style.Builder().fromJson(styleJson)) { style ->
            initLayers(context, style, latestState, tileBase)
            mapStyleReady = style
        }
    }

    LaunchedEffect(
        mapStyleReady,
        state.currentLat,
        state.currentLon,
        state.headingDeg,
    ) {
        val style = mapStyleReady ?: return@LaunchedEffect
        style.getSourceAs<GeoJsonSource>(SRC_SELF)
            ?.setGeoJson(GeoJsonBuilder.buildSelfMarkerGeoJson(state.currentLat, state.currentLon, state.headingDeg))
    }

    Box(modifier = Modifier.fillMaxSize()) {
        AndroidView(
            modifier = Modifier.fillMaxSize(),
            factory = {
                mapView.getMapAsync { map ->
                    mapRef = map
                    map.setMinZoomPreference(8.0)
                    map.uiSettings.isCompassEnabled = false
                    ViewCompat.setOnApplyWindowInsetsListener(mapView) { _, insets ->
                        val navBar = insets.getInsets(WindowInsetsCompat.Type.navigationBars())
                        val density = context.resources.displayMetrics.density
                        val padPx = (12 * density).roundToInt()
                        map.uiSettings.setLogoMargins(padPx + navBar.left, 0, 0, padPx + navBar.bottom)
                        map.uiSettings.setAttributionMargins(
                            padPx + navBar.left + (92 * density).roundToInt(),
                            0,
                            0,
                            padPx + navBar.bottom,
                        )
                        insets
                    }
                    ViewCompat.requestApplyInsets(mapView)

                    val initLat = latestState.cameraLat ?: latestState.currentLat ?: 52.016
                    val initLon = latestState.cameraLon ?: latestState.currentLon ?: 4.395
                    val initZoom = when {
                        latestState.cameraLat != null -> latestState.cameraZoom
                        latestState.currentLat != null -> 15.8
                        else -> 14.5
                    }
                    map.cameraPosition = CameraPosition.Builder()
                        .target(LatLng(initLat, initLon))
                        .zoom(initZoom)
                        .tilt(latestState.cameraTilt)
                        .bearing(latestState.cameraBearing)
                        .build()
                    if (latestState.currentLat != null && !latestState.hasCenteredOnBootstrap) {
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
                    val styleJson = context.assets.open("civ_map_style.json").bufferedReader().use { it.readText() }
                        .replace("__TILE_BASE_URL__", tileBase)
                    map.setStyle(Style.Builder().fromJson(styleJson)) { style ->
                        initLayers(context, style, latestState, tileBase)
                        mapStyleReady = style
                    }

                    map.addOnMapClickListener { latLng ->
                        if (latestState.debugWalkMode) {
                            viewModel.reportLocation(latLng.latitude, latLng.longitude, 5.0f, simulated = true)
                        } else {
                            handleMapFeatureTap(map, latLng, viewModel)
                        }
                        true
                    }
                }
                mapView
            },
        )

        Column(
            modifier = Modifier
                .align(Alignment.TopCenter)
                .fillMaxWidth()
                .statusBarsPadding()
                .padding(12.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            HudCard(
                state = state,
                onToggleWalkSim = viewModel::toggleDebugWalkMode,
                onRefresh = viewModel::refreshBootstrap,
                onOpenSettings = viewModel::openSettings,
                onBuildHome = {
                    val h3 = state.currentH3
                    if (h3 != null) {
                        viewModel.selectHex(h3)
                    } else {
                        viewModel.refreshBootstrap()
                    }
                },
            )
        }

        FloatingActionButton(
            onClick = {
                val targetLat = latestState.currentLat ?: 52.016
                val targetLon = latestState.currentLon ?: 4.395
                val targetZoom = if (latestState.currentLat != null) 15.8 else 14.5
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
            containerColor = MaterialTheme.colorScheme.surface,
            contentColor = MaterialTheme.colorScheme.primary,
            modifier = Modifier
                .align(Alignment.BottomEnd)
                .navigationBarsPadding()
                .padding(end = 16.dp, bottom = 20.dp),
        ) {
            Icon(
                imageVector = Icons.Default.MyLocation,
                contentDescription = "Center on my location",
            )
        }

        SnackbarHost(
            hostState = snackbarHostState,
            modifier = Modifier
                .align(Alignment.BottomCenter)
                .navigationBarsPadding()
                .padding(start = 16.dp, end = 88.dp, bottom = 20.dp),
        )

        ActionSheetHost(
            sheet = state.selectedSheet,
            player = state.player,
            inRangeH3 = state.inRangeH3,
            structuresOnHex = state.structuresById,
            territory = state.territory,
            factionEconomy = state.factionEconomy,
            availableRelics = state.availableRelics,
            slottedRelics = state.slottedRelics,
            homeTier = state.homeTier,
            previewBuildKind = state.previewBuildKind,
            isBusy = state.isSyncing,
            onDismiss = viewModel::dismissSheet,
            onPreviewBuildKind = viewModel::setPreviewBuildKind,
            onClaimFinding = viewModel::claimFinding,
            onHarvestHex = viewModel::harvestHex,
            onCreateStructure = viewModel::createStructure,
            onContributeStructure = viewModel::contributeToStructure,
            onHarvestFarm = viewModel::harvestFarm,
            onDepositFood = viewModel::depositFood,
            onUpgradeHome = viewModel::upgradeHome,
            onSlotRelic = viewModel::slotRelic,
        )
    }
}

@Composable
private fun HudCard(
    state: GameUiState,
    onToggleWalkSim: () -> Unit,
    onRefresh: () -> Unit,
    onOpenSettings: () -> Unit,
    onBuildHome: () -> Unit,
) {
    val player = state.player
    Card(
        colors = CardDefaults.cardColors(
            containerColor = MaterialTheme.colorScheme.surface.copy(alpha = 0.94f),
        ),
    ) {
        Column(modifier = Modifier.padding(horizontal = 14.dp, vertical = 10.dp)) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = player?.username ?: "Settler",
                        style = MaterialTheme.typography.titleMedium,
                        fontWeight = FontWeight.Bold,
                    )
                    val bgBadge = if (state.isBackgroundRunning) " • BG" else ""
                    Text(
                        text = "Era ${player?.eraScore ?: 0} • ${compassLabel(state.headingDeg)}$bgBadge",
                        style = MaterialTheme.typography.labelMedium,
                        color = MaterialTheme.colorScheme.primary,
                    )
                }
                Row(
                    horizontalArrangement = Arrangement.spacedBy(2.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    FilterChip(
                        selected = state.debugWalkMode,
                        onClick = onToggleWalkSim,
                        label = { Text("Walk Sim") },
                    )
                    IconButton(onClick = onRefresh) {
                        Icon(
                            imageVector = Icons.Default.Refresh,
                            contentDescription = "Sync map",
                            tint = MaterialTheme.colorScheme.primary,
                        )
                    }
                    IconButton(onClick = onOpenSettings) {
                        Icon(
                            imageVector = Icons.Default.Settings,
                            contentDescription = "Settings",
                            tint = MaterialTheme.colorScheme.primary,
                        )
                    }
                }
            }

            if (player != null) {
                Surface(
                    color = Color(0xFFECE2CC),
                    shape = MaterialTheme.shapes.small,
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(top = 6.dp),
                ) {
                    Row(
                        modifier = Modifier.padding(horizontal = 10.dp, vertical = 6.dp),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        val r = player.resources
                        ResourceChip(R.drawable.hud_food, "Food", r.food)
                        ResourceChip(R.drawable.hud_wood, "Wood", r.wood)
                        ResourceChip(R.drawable.hud_stone, "Stone", r.stone)
                        ResourceChip(R.drawable.hud_science, "Science", r.science)
                    }
                }

                val cartProgressM = (player.walkedMeters % 500.0).toInt()
                val totalKm = String.format("%.2f", player.walkedMeters / 1000.0)
                Column(modifier = Modifier.padding(top = 6.dp)) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                    ) {
                        Text(
                            text = "Supply Cart: $cartProgressM / 500 m",
                            style = MaterialTheme.typography.labelSmall,
                        )
                        Text(
                            text = "Total: $totalKm km",
                            style = MaterialTheme.typography.labelSmall,
                        )
                    }
                    LinearProgressIndicator(
                        progress = { (cartProgressM / 500f).coerceIn(0f, 1f) },
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(top = 2.dp),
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
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(top = 6.dp),
                    ) {
                        Column(modifier = Modifier.padding(horizontal = 10.dp, vertical = 5.dp)) {
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                horizontalArrangement = Arrangement.SpaceBetween,
                            ) {
                                Text(
                                    text = "Pop ${econ.population} • Granary ${econ.granaryFood.toInt()}/${econ.granaryCap}",
                                    style = MaterialTheme.typography.labelSmall,
                                    fontWeight = FontWeight.SemiBold,
                                    color = if (econ.inFamine) Color(0xFFB71C1C) else MaterialTheme.colorScheme.onSurface,
                                )
                                Text(
                                    text = "+${String.format("%.1f", econ.sciencePerHour)} Sci/h • -${String.format("%.1f", econ.upkeepPerHour)} F/h",
                                    style = MaterialTheme.typography.labelSmall,
                                    color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.78f),
                                )
                            }
                            LinearProgressIndicator(
                                progress = { granaryPct },
                                color = barColor,
                                trackColor = Color(0x33000000),
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(top = 3.dp),
                            )
                            if (econ.inFamine) {
                                val graceMins = econ.remainingGraceMinutes()
                                val famineText = if (graceMins > 0L) {
                                    val hrs = graceMins / 60L
                                    val mins = graceMins % 60L
                                    "FAMINE: ${hrs}h ${mins}m grace before outer decay — deposit Food!"
                                } else {
                                    "FAMINE DECAY ACTIVE — deposit Food at any active structure!"
                                }
                                Text(
                                    text = famineText,
                                    style = MaterialTheme.typography.labelSmall,
                                    fontWeight = FontWeight.Bold,
                                    color = Color(0xFFB71C1C),
                                    modifier = Modifier.padding(top = 3.dp),
                                )
                            }
                        }
                    }
                }

                if (!state.territory.hasHome && !state.currentH3.isNullOrBlank()) {
                    Surface(
                        color = Color(0xFFFFF3C4),
                        shape = MaterialTheme.shapes.small,
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(top = 6.dp),
                    ) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(horizontal = 10.dp, vertical = 4.dp),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Text(
                                text = "Build Home Hut (W:15 S:5) to unlock territory",
                                style = MaterialTheme.typography.labelSmall,
                                fontWeight = FontWeight.SemiBold,
                                color = Color(0xFF5D4010),
                                modifier = Modifier.weight(1f),
                            )
                            TextButton(onClick = onBuildHome) {
                                Text("Build Home", fontWeight = FontWeight.Bold)
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun ResourceChip(drawableRes: Int, label: String, amount: Int) {
    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        Image(
            painter = painterResource(drawableRes),
            contentDescription = label,
            modifier = Modifier.size(18.dp),
        )
        Text(
            text = amount.toString(),
            style = MaterialTheme.typography.labelLarge,
            fontWeight = FontWeight.SemiBold,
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

private fun initLayers(context: Context, style: Style, state: GameUiState, tileBaseUrl: String) {
    style.addImage(IMG_HEADING, createPlayerHeadingBitmap())
    style.addImage(IMG_FOG_PATTERN, decodeSprite(context, R.drawable.fog_canvas))

    for ((name, resId) in RESOURCE_OVERLAY_SPRITES) {
        style.addImage(name, decodeSprite(context, resId))
    }

    style.addImage("find_rare_relic", decodeSprite(context, R.drawable.find_rare_relic))
    style.addImage("find_ancient_ruin", decodeSprite(context, R.drawable.find_ancient_ruin))
    style.addImage("find_resource_cache", decodeSprite(context, R.drawable.find_resource_cache))
    style.addImage("struct_hut", decodeSprite(context, R.drawable.struct_hut))
    style.addImage("struct_farm", decodeSprite(context, R.drawable.struct_farm))
    style.addImage("struct_watchtower", decodeSprite(context, R.drawable.struct_watchtower))
    style.addImage("struct_outpost", decodeSprite(context, R.drawable.struct_outpost))
    style.addImage("struct_monument", decodeSprite(context, R.drawable.struct_monument))
    style.addImage("struct_building", decodeSprite(context, R.drawable.struct_building))
    style.addImage("res_harvest_ready", decodeSprite(context, R.drawable.res_harvest_ready))

    val now = System.currentTimeMillis()
    val occupiedH3 = state.occupiedH3()
    val (previewCenter, previewRadius) = state.previewTarget()
    style.addSource(GeoJsonSource(SRC_HEXES, GeoJsonBuilder.buildHexesGeoJson(state.hexesById.values, state.currentH3, state.inRangeH3, now, state.territory.hasHome)))
    style.addSource(GeoJsonSource(SRC_TERRITORY, GeoJsonBuilder.buildTerritoryGeoJson(state.territory)))
    style.addSource(GeoJsonSource(SRC_TERRITORY_ORPHANS, GeoJsonBuilder.buildOrphanRingsGeoJson(state.territory)))
    style.addSource(GeoJsonSource(SRC_TERRITORY_PREVIEW, GeoJsonBuilder.buildPlacementPreviewGeoJson(previewCenter, previewRadius)))
    style.addSource(GeoJsonSource(SRC_PLACES, URI("$tileBaseUrl/tiles/places.geojson")))
    style.addSource(GeoJsonSource(SRC_RESOURCES, GeoJsonBuilder.buildResourceNodesGeoJson(state.hexesById.values, occupiedH3, now)))
    style.addSource(GeoJsonSource(SRC_SHROUD, GeoJsonBuilder.buildShroudGeoJson(state.hexesById.values)))
    style.addSource(GeoJsonSource(SRC_FOG, GeoJsonBuilder.buildFogGeoJson(state.regions, state.hexesById.values)))
    style.addSource(GeoJsonSource(SRC_HARVEST_PIPS, GeoJsonBuilder.buildHarvestPipsGeoJson(state.hexesById.values, state.inRangeH3, now)))
    style.addSource(GeoJsonSource(SRC_STRUCTURES, GeoJsonBuilder.buildStructuresGeoJson(state.structuresById.values, state.hexesById)))
    style.addSource(GeoJsonSource(SRC_FINDINGS, GeoJsonBuilder.buildFindingsGeoJson(state.findingsById.values)))
    style.addSource(GeoJsonSource(SRC_PLAYERS, GeoJsonBuilder.buildNearbyPlayersGeoJson(state.nearbyPlayers)))
    style.addSource(GeoJsonSource(SRC_SELF, GeoJsonBuilder.buildSelfMarkerGeoJson(state.currentLat, state.currentLon, state.headingDeg)))

    // Invisible hex hit-test layer over Minish Cap base raster tiles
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
        LineLayer("hex-outline", SRC_HEXES).withProperties(
            lineColor("#FFF3C4"),
            lineWidth(1.0f),
            lineOpacity(0.24f),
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
        LineLayer("hex-inrange-outline", SRC_HEXES)
            .withFilter(Expression.eq(Expression.get("is_in_range"), Expression.literal(true)))
            .withProperties(
                lineColor("#FFE066"),
                lineWidth(2.2f),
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
        SymbolLayer("resource-nodes-symbol", SRC_RESOURCES).apply {
            minZoom = 13.5f
            setProperties(
                iconImage(Expression.get("sprite")),
                iconSize(
                    Expression.interpolate(
                        Expression.exponential(2.0f),
                        Expression.zoom(),
                        Expression.stop(13.5, 0.13f),
                        Expression.stop(17.0, 1.35f),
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
            fillColor("#4A3E2D"),
            fillOpacity(0.56f),
        ),
    )
    style.addLayer(
        FillLayer("fog-fill", SRC_FOG).withProperties(
            fillPattern(IMG_FOG_PATTERN),
            fillOpacity(1.0f),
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
            circleOpacity(0.28f),
            circleStrokeColor("#FFFDF4"),
            circleStrokeWidth(2.2f),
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
            textField(Expression.get("label")),
            textFont(arrayOf("Noto Sans Bold")),
            textSize(
                Expression.interpolate(
                    Expression.linear(),
                    Expression.zoom(),
                    Expression.stop(14.0, 0.0f),
                    Expression.stop(14.5, 11.5f),
                    Expression.stop(17.0, 13.5f),
                ),
            ),
            textColor("#241E18"),
            textHaloColor("#FAF2E1"),
            textHaloWidth(1.8f),
            textOffset(arrayOf(0f, 0.55f)),
            textAnchor(Property.TEXT_ANCHOR_TOP),
            textMaxWidth(10.0f),
            textAllowOverlap(false),
            textOptional(true),
        ),
    )
    style.addLayer(
        CircleLayer("findings-halo-layer", SRC_FINDINGS).withProperties(
            circleColor(Expression.get("color")),
            circleOpacity(0.45f),
            circleBlur(0.65f),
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
            textField(Expression.get("title")),
            textFont(arrayOf("Noto Sans Bold")),
            textSize(
                Expression.interpolate(
                    Expression.linear(),
                    Expression.zoom(),
                    Expression.stop(14.8, 0.0f),
                    Expression.stop(15.2, 10.5f),
                    Expression.stop(17.0, 12.5f),
                ),
            ),
            textColor("#241E18"),
            textHaloColor("#FAF2E1"),
            textHaloWidth(1.8f),
            textOffset(arrayOf(0f, 0.55f)),
            textAnchor(Property.TEXT_ANCHOR_TOP),
            textMaxWidth(10.0f),
            textAllowOverlap(false),
            textOptional(true),
        ),
    )
    style.addLayer(
        CircleLayer("players-circle", SRC_PLAYERS).withProperties(
            circleColor("#00897B"),
            circleRadius(7.0f),
            circleStrokeColor("#FFFFFF"),
            circleStrokeWidth(1.8f),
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
    val hex = (selectedSheet as? SelectedSheet.Hex)?.hex ?: return null to 0
    val radius = StructureBlueprints.buildRadiusFor(previewBuildKind)
    if (radius <= 0) return null to 0
    return hex.center to radius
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
    style.getSourceAs<GeoJsonSource>(SRC_RESOURCES)
        ?.setGeoJson(GeoJsonBuilder.buildResourceNodesGeoJson(state.hexesById.values, occupiedH3, now))
    style.getSourceAs<GeoJsonSource>(SRC_SHROUD)
        ?.setGeoJson(GeoJsonBuilder.buildShroudGeoJson(state.hexesById.values))
    style.getSourceAs<GeoJsonSource>(SRC_FOG)
        ?.setGeoJson(GeoJsonBuilder.buildFogGeoJson(state.regions, state.hexesById.values))
    style.getSourceAs<GeoJsonSource>(SRC_HARVEST_PIPS)
        ?.setGeoJson(GeoJsonBuilder.buildHarvestPipsGeoJson(state.hexesById.values, state.inRangeH3, now))
    style.getSourceAs<GeoJsonSource>(SRC_STRUCTURES)
        ?.setGeoJson(GeoJsonBuilder.buildStructuresGeoJson(state.structuresById.values, state.hexesById))
    style.getSourceAs<GeoJsonSource>(SRC_FINDINGS)
        ?.setGeoJson(GeoJsonBuilder.buildFindingsGeoJson(state.findingsById.values))
    style.getSourceAs<GeoJsonSource>(SRC_PLAYERS)
        ?.setGeoJson(GeoJsonBuilder.buildNearbyPlayersGeoJson(state.nearbyPlayers))
}

private fun handleMapFeatureTap(
    map: MapLibreMap,
    latLng: LatLng,
    viewModel: GameViewModel,
) {
    val pt = map.projection.toScreenLocation(latLng)

    val finding = map.queryRenderedFeatures(pt, "findings-symbol", "findings-ring-layer", "findings-halo-layer").firstOrNull()
    if (finding != null && finding.hasProperty("id")) {
        viewModel.selectFinding(finding.getStringProperty("id"))
        return
    }

    val structure = map.queryRenderedFeatures(pt, "structures-symbol", "structures-halo-layer").firstOrNull()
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
