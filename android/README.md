# Android Client (`android/`)

Native Kotlin + Jetpack Compose + MapLibre Native SDK client for **CivGeo**, configured by default to connect to `https://civ.example.com` (override with `CIV_API_BASE_URL` in `android/local.properties` or `-PCIV_API_BASE_URL=...`).

See [docs/VISUAL_STYLE.md](../docs/VISUAL_STYLE.md) for the **"Acrylic on Primed Canvas"** palette, icon silhouettes, and planned map asset specs.

## Architecture

* `CivApp.kt` — Initializes `MapLibre.getInstance(this)`.
* `MainActivity.kt` — Switches between `AuthScreen`, `WorldMapScreen`, and `SettingsScreen` via `GameViewModel`, configures edge-to-edge light status bar styling, renders an in-app **Update Available** dialog with a one-tap **Download Update** action, and handles foreground/background location & notification permissions.
* `data/`
  * `ApiModels.kt` — `@Serializable` DTOs matching the Go API JSON contract (including `AppVersionDto`, `StructureShareDto`, `RelicItemDto`, `SlottedRelicDto`, `HomeTierInfoDto`, `UpgradeHomeResponse`, `SlotRelicResponse`, Steward/equity & Home tier fields, `relic_bonus_applied`, `steward_bonus_applied`, password change & progress reset payloads).
  * `CivApiClient.kt` — OkHttp + `kotlinx.serialization` client with structured `ApiException`, `fetchAppVersion`, `upgradeHome`, and `slotRelic`.
  * `SessionStore.kt` — `SharedPreferences` persistence for JWT, username, editable Server URL, and `GameSettings` (background tracking, GPS interval mode, heading-up camera, finding/milestone alert & vibration filters).
* `location/`
  * `LocationTracker.kt` — Foreground `FusedLocationProviderClient` updates with configurable **High (6s)**, **Balanced (12s)**, and **Saver (25s)** profiles.
  * `CompassTracker.kt` — Tilt-compensated, display-rotation-aware Rotation Vector / Magnetometer compass heading (`[0°, 360°)`) without 90° pitch gimbal-lock flips.
  * `AlertNotifier.kt` — Notification channels and vibration/sound alert dispatching filtered by player preferences for nearby Findings and Walk/Cycle milestones.
  * `ExplorationBus.kt` — Process-local `SharedFlow` syncing background GPS location updates and stop signals with `GameViewModel`.
  * `ExplorationForegroundService.kt` — TargetSDK 35–safe `FOREGROUND_SERVICE_LOCATION` service maintaining live exploration while backgrounded or screen-off with an ongoing notification and `"Stop"` action.
* `map/GeoJsonBuilder.kt` — Pure Kotlin GeoJSON generator for Fog-of-War continental polygon holes, connected territory boundary (`buildTerritoryGeoJson`), disconnected orphan radius rings (`buildOrphanRingsGeoJson`), placement radius previews (`buildPlacementPreviewGeoJson`), interactive Wood/Stone/Food harvest overlays (`buildResourceNodesGeoJson` hiding hexes on cooldown), active-only findings (`find_*` hidden in shrouded hexes), tier-specific structures (`struct_hut`, `struct_hut_lv2`, `struct_hut_lv3`, `struct_hut_lv4` with Lv.1–Lv.4 tier labels & Level 4 `is_beacon` aura flag, `struct_farm` with live silo Food badges, `struct_*`), nearby players, and self marker with `bearing`.
* `ui/`
  * `GameViewModel.kt` — `StateFlow<GameUiState>` managing auth, bootstrap, connected territory, faction economy, Home tier & Relic inventory state, placement preview state, foreground/background location sync (including Wayfarer's Beacon alerts and `FrontierChartingStarted` / `FrontierExpanded` tile cache invalidation via `tileRefreshNonce`), camera & orientation state persistence, auto-center on first GPS fix, Heading-Up compass quick toggle, hex & Farm silo harvesting (including `+20% Steward Bonus!` & `+Relic Buff!` banners), Granary deposits (with bootstrap refresh), claims, co-op structure building, Home upgrades & Relic slotting, password change, and gameplay reset.
  * `WorldMapScreen.kt` — MapLibre `MapView` rendering self-hosted Minish Cap raster tiles (`assets/civ_map_style.json` pointing at `<serverUrl>/tiles/{z}/{x}/{y}.png?v=minish4` with `tileRefreshNonce` reload on `FrontierExpanded`), normalized `DENSITY_XHIGH` `256×256` sprites with exponential zoom scaling, warm gold territory polygon + cool outside-territory contrast mask + dashed orphan/preview rings + dashed teal `hex-frontier-outline`, golden Level 4 `structures-beacon-ring-layer` & ground beacon halos behind larger bottom-anchored findings & 4-tier Home Hut structures, `player_ally` teammate sprites, interactive fixed-node overlays, `fog_canvas` 100% opaque Fog of War, 3-day `fog_canvas` (`0.84` opacity) shroud layer hiding shrouded findings, corner harvest pips, collapsible top HUD (`hud_*` resources, Era badge, compact Granary status, expandable Supply Cart + 2 km Expedition + economy + active Relics & Beacon countdown), bottom-right **Compass**, **Home Quick-Jump**, and **Center on Me** FAB stack, plus a bottom-center **One-Tap Reachable Action Pill**.
  * `SettingsScreen.kt` — Full in-app Settings UI for Background/Screen-Off Exploration Mode + Allow-All-The-Time permission shortcut, GPS profile selector, Heading-Up compass camera, Finding/Milestone alert toggles, Server URL, Change Password, Restart Gameplay confirmation dialog (with optional structure reset), App Version display + manual **Check for Updates**, and Log Out.
  * `ActionSheets.kt` — Illustrated scrollable bottom sheets with Minish Cap header sprites, `hud_*` icon resource cost/reward pills, haptic feedback, construction progress bar with Lv.2+ **Remote Logistics** indicator, claiming findings (`k <= 1`), harvesting fixed resource nodes (node-specific verbs, random luck prompt on `food_fish`, and clean non-harvestable state on plain hexes), Frontier Edge expansion callouts, building Home Hut (`wood: 15, stone: 5`), 2×2 blueprint grid with live radius preview rings, side-by-side **Upgrade HQ** tier sprite preview & **Relic Display Slots** picker with live 24h swap cooldown countdown, Stewardship & Equity plaque (`Steward`, `Your Equity %`, Perk Status / orphaned suspension note, top-3 Contributors), active Farm Silo harvesting (`k <= 1`), and Faction Granary Food deposits (`+10` / `+25` / `All` within `k <= 1`).

## Map Layer Stack (Bottom → Top)

1. `minish-base` (`GET <serverUrl>/tiles/{z}/{x}/{y}.png?v=minish4`, fallback `#6EC64A`) — self-hosted Minish Cap overworld tiles baked with open-spaced front-up houses, ~2× larger courtyard-anchored civic/market/farm landmarks, and tile greenery
2. `hex-hit-layer` (near-invisible tap hit area), `hex-harvested-tint`, `hex-outside-territory-tint` (`#2C405A` outer contrast), `territory-fill`/`border-glow`/`border-line` (warm gold connected territory), `territory-orphan-ring` (grey dashed ring), `territory-preview-fill`/`line` (orange dashed blueprint radius preview), and whisper-quiet hex outlines (`hex-outline`, `hex-frontier-outline` dashed teal boundary rim, `hex-inrange-outline`, `hex-current-outline`)
3. `places-label` (`GET <serverUrl>/tiles/places.geojson` rendered below Fog of War)
4. `resource-nodes-symbol` (`res_tree_oak`, `res_tree_pine`, `res_rock_boulder`, `res_rock_quarry`, `res_food_wheat`, `res_food_berries`, `res_food_cow`, `res_food_fish`, `res_science_study` at `256×256` RGBA scaling exponentially with `Expression.exponential(2.0f)`, `minzoom: 13.5`; shown only on DB-assigned nodes and hidden while hex is on cooldown)
5. `shroud-fill` (`fog_canvas` barely transparent `0.84` opacity over hexes > 3 days old without nearby active structure coverage; findings hidden)
6. `fog-fill` (`fog_canvas` painted acrylic clouds at **100% opacity** across continental mask)
7. Zoom-scaled hero tokens, ground halos & labels: `harvest-pip-symbol` (`res_harvest_ready`) → `structures-halo-layer` + `structures-symbol` (`struct_hut`, `struct_hut_lv2..lv4`, `struct_farm`, `struct_*`, bottom-anchored at `0.24..1.32` scale, labels at `zoom >= 14.5`) → `findings-halo-layer` + `findings-ring-layer` + `findings-symbol` (`find_*` 3D pins & sunbeam chests, active vision only, bottom-anchored at `0.22..1.18` scale)
8. `players-symbol` (`player_ally` hooded pawns + username snapped to hex center)
9. `self-beacon-symbol` (`player_self` cobalt orb + golden compass chevron & vision wedge)

## Building & Running Tests

### Via Docker (No local Android SDK needed)

```bash
docker run --rm -v "$PWD/android:/project" -v civ_gradle_cache:/root/.gradle -w /project \
  ghcr.io/cirruslabs/android-sdk:35 ./gradlew testDebugUnitTest assembleDebug --no-daemon
```

The debug APK is written to `android/app/build/outputs/apk/debug/app-debug.apk`. If `android/signing/debug.keystore` exists locally (gitignored), `app/build.gradle.kts` automatically uses it so debug builds keep a consistent signing certificate for in-place Android upgrades.

### In Android Studio

Open `android/` directly in Android Studio (JDK 17, Android SDK 35) and run on a physical Android phone or emulator.
