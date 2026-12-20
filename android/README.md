# Android Client (`android/`)

Native Kotlin + Jetpack Compose + MapLibre Native SDK client for **CivGeo**, configured by default to connect to `https://civ.example.com` (override with `CIV_API_BASE_URL` in `android/local.properties` or `-PCIV_API_BASE_URL=...`).

See [docs/VISUAL_STYLE.md](../docs/VISUAL_STYLE.md) for the **"Acrylic on Primed Canvas"** palette, icon silhouettes, and planned map asset specs.

## Architecture

* `CivApp.kt` — Initializes `MapLibre.getInstance(this)`.
* `MainActivity.kt` — Switches between `AuthScreen`, `WorldMapScreen`, and `SettingsScreen` via `GameViewModel`, configures edge-to-edge light status bar styling, renders an in-app **Update Available** dialog with a one-tap **Download Update** action, and handles foreground/background location & notification permissions.
* `data/`
  * `ApiModels.kt` — `@Serializable` DTOs matching the Go API JSON contract (including `coins`, `isCommercial`/`marketCommercialOk`/`marketSpacingBlocked`, `taxCoinsPending`, `MarketListingDto`, `MarketDetailsResponse`, `NPCTradeResponse`, `AppVersionDto`, `StructureShareDto`, `RelicItemDto`, `SlottedRelicDto`, `CollectedRelicDto`, `ClaimedRareRelicDto`, `HomeTierInfoDto`, `ClaimFindingResponse` with `sprite_key`/`relic_title`/`landmark_name`/`coins_gained`, `UpgradeHomeResponse`, `SlotRelicResponse`, password change & progress reset payloads).
  * `CivApiClient.kt` — OkHttp + `kotlinx.serialization` client with structured `ApiException`, `fetchAppVersion`, `upgradeHome`, `slotRelic`, and Market P2P / NPC / Steward tax endpoints.
  * `SessionStore.kt` — `SharedPreferences` persistence for JWT, username, editable Server URL, and `GameSettings` (background tracking, GPS interval mode, heading-up camera, finding/milestone alert & vibration filters).
* `location/`
  * `LocationTracker.kt` — Foreground `FusedLocationProviderClient` updates with configurable **High (6s)**, **Balanced (12s)**, and **Saver (25s)** profiles.
  * `CompassTracker.kt` — Tilt-compensated, display-rotation-aware Rotation Vector / Magnetometer compass heading (`[0°, 360°)`) without 90° pitch gimbal-lock flips.
  * `AlertNotifier.kt` — Notification channels and vibration/sound alert dispatching filtered by player preferences for nearby Findings and Walk/Cycle milestones.
  * `ExplorationBus.kt` — Process-local `SharedFlow` syncing background GPS location updates and stop signals with `GameViewModel`.
  * `ExplorationForegroundService.kt` — TargetSDK 35–safe `FOREGROUND_SERVICE_LOCATION` service maintaining live exploration while backgrounded or screen-off with an ongoing notification and `"Stop"` action.
* `map/GeoJsonBuilder.kt` — Pure Kotlin GeoJSON generator for Fog-of-War continental polygon holes, connected territory boundary (`buildTerritoryGeoJson`), disconnected orphan radius rings (`buildOrphanRingsGeoJson`), placement radius previews (`buildPlacementPreviewGeoJson`), interactive Wood/Stone/Food harvest overlays (`buildResourceNodesGeoJson` hiding hexes on cooldown), active-only category findings (`relic_golden_crown_pin`, `relic_ancient_ruin_pedestal`, `relic_treasure_chest` hidden in shrouded hexes), faded First Discoverer `claimed_rare_relics` plaques (`buildClaimedRareRelicsGeoJson`), tier-specific structures (`struct_hut`, `struct_hut_lv2`, `struct_hut_lv3`, `struct_hut_lv4` with Lv.1–Lv.4 tier labels & Level 4 `is_beacon` aura flag, `struct_farm` with live silo Food badges, `struct_*`), nearby players, and self marker with `bearing`.
* `ui/`
  * `RelicCatalog.kt` & `RelicModals.kt` — Canonical 31-relic drawable mapping (`R.drawable.relic_*` + category pins), spring-animated `ClaimCelebrationDialog` (`0.6x → 1.1x → 1.0x` + `CONFIRM` haptic + gold First Discoverer badge), and 3-column `RelicVaultSheet` + `RelicDetailDialog`.
  * `GameViewModel.kt` — `StateFlow<GameUiState>` managing auth, bootstrap, connected territory, faction economy, Home tier & Relic Vault (`collectedRelics`, `claimedRareRelics`, `pendingClaimCelebration`), placement preview state, foreground/background location sync (including Wayfarer's Beacon alerts and `FrontierChartingStarted` / `FrontierExpanded` tile cache invalidation via `tileRefreshNonce`), camera & orientation state persistence, auto-center on first GPS fix, Heading-Up compass quick toggle, hex & Farm silo harvesting, Granary deposits, claims triggering celebration modals, co-op structure building, Home upgrades & Relic slotting, password change, and gameplay reset.
  * `WorldMapScreen.kt` — MapLibre `MapView` rendering muted self-hosted Minish Cap raster tiles (`assets/civ_map_style.json` pointing at `<serverUrl>/tiles/{z}/{x}/{y}.png?v=minish4` with `raster-saturation: -0.15`, `raster-brightness-max: 0.96`, and `tileRefreshNonce` reload on `FrontierExpanded`), normalized `256×256` sprites with soft drop shadows and aligned map-pitched ground halos (`iconOffset`), warm parchment pedestals behind ready resource nodes, warm gold territory polygon + cool outside-territory contrast mask + dashed orphan/preview rings + dark-brown-cased `k=1` / current hex outlines + dashed teal `hex-frontier-outline`, golden Level 4 `structures-beacon-ring-layer`, pulsing `self-pulse-ring` beacon over structures, `player_ally` teammate sprites, faded `claimed-relics-symbol` plaques, feathered seamless `fog_canvas` (`512×512`) + `fog_wisps` (`384×384`) Fog of War & 3-day shroud (`0.84` opacity) hiding shrouded findings, compact collapsible top HUD (`hud_*` resources, clickable **Relic Vault** counter chip, Era badge, `cap/cap (+overflow)` Granary surplus formatting, expandable Supply Cart + 2 km Expedition + economy + active Relics & Beacon countdown), bottom-right **Compass** pill with red North triangle, **Home Quick-Jump**, and **Center on Me** FAB stack, plus a bottom-center **One-Tap Reachable Action Pill**.
  * `SettingsScreen.kt` — Full in-app Settings UI for Background/Screen-Off Exploration Mode + Allow-All-The-Time permission shortcut, GPS profile selector, Heading-Up compass camera, Finding/Milestone alert toggles, Server URL, Change Password, Restart Gameplay confirmation dialog (with optional structure reset), App Version display + manual **Check for Updates**, and Log Out.
  * `MarketSheet.kt` — 2-tab Market Exchange section (**P2P Listings** with escrow post/buy/cancel + **Town Vendor** 10-unit NPC buy/sell with diegetic empty/low-till messaging) and Steward-only **Collect Tax** card.
  * `ActionSheets.kt` — Illustrated scrollable bottom sheets with Minish Cap header sprites, `hud_*` icon resource cost/reward pills, haptic feedback, construction progress bar with Lv.2+ **Remote Logistics** indicator, **Cancel Blueprint (100% Refund)**, **Relocate (15c)** / **Sell (50%)** / **Buy Structure** / **Demolish (25% Refund)** lifecycle controls, flexible onboarding **Set Home Here** with shared-building notice, claiming findings (`k <= 1`), harvesting fixed resource nodes, Frontier Edge expansion callouts, blueprint picker including **Market** charter validation (`k<=2` commercial, `k>3` spacing, `50W/40S/50c`), **Upgrade HQ** & **Relic Display Slots**, Stewardship plaque, active Farm Silo harvesting, and Faction Granary Food deposits.

## Map Layer Stack (Bottom → Top)

1. `minish-base` (`GET <serverUrl>/tiles/{z}/{x}/{y}.png?v=minish4`, `raster-saturation: -0.15`, `raster-brightness-max: 0.96`, fallback `#6EC64A`) — muted Minish Cap overworld tiles baked with open-spaced front-up houses, courtyard-anchored civic/market/farm landmarks, and tile greenery
2. `hex-hit-layer` (near-invisible tap hit area), `hex-harvested-tint`, `hex-outside-territory-tint` (`#2C405A` outer contrast), `territory-fill`/`border-glow`/`border-line` (warm gold connected territory), `territory-orphan-ring` (grey dashed ring), `territory-preview-fill`/`line` (orange dashed blueprint radius preview), and hex outlines (`hex-outline`, `hex-frontier-outline` dashed teal boundary rim, `hex-inrange-casing` + `hex-inrange-outline`, `hex-current-casing` + `hex-current-outline`)
3. `places-label` (`GET <serverUrl>/tiles/places.geojson` rendered below feathered Fog of War)
4. `resource-nodes-pedestal` (`#FFF8E7` / `#4A3E2D` ground circles) → `resource-nodes-symbol` (`res_*` drop-shadowed `256×256` RGBA scaling exponentially with `Expression.exponential(2.0f)`, `minzoom: 13.5`)
5. `shroud-fill` + `shroud-edge-feather` (seamless `fog_canvas` at `0.84` opacity + blurred cloud edge over hexes > 3 days old without nearby active structure coverage; findings hidden)
6. `fog-edge-shadow` → `fog-fill` (`512×512` `fog_canvas` at `1.0`) → `fog-wisps-fill` (`384×384` `fog_wisps` at `0.58`) → `fog-edge-feather` (blurred atmospheric cloud rim)
7. Zoom-scaled hero tokens, map-pitched aligned halos & labels: `harvest-pip-symbol` (`res_harvest_ready`) → `structures-beacon-ring-layer` + `structures-halo-layer` + `structures-symbol` (`struct_hut`, `struct_hut_lv2..lv4`, `struct_farm`, `struct_*`, bottom-anchored with `iconOffset` centered on halo) → `claimed-relics-symbol` (faded `42%` `relic_golden_crown_pin` + `★ <username>` First Discoverer plaques) → `findings-halo-layer` + `findings-ring-layer` + `findings-symbol` (`relic_golden_crown_pin`, `relic_ancient_ruin_pedestal`, `relic_treasure_chest` centered on halo)
8. `players-symbol` (`player_ally` hooded pawns + username snapped to hex center)
9. `self-pulse-ring` + `self-circle` + `self-heading-symbol` (pulsing cobalt locator beacon & compass arrow rendered above structures)

## Building & Running Tests

### Via Docker (No local Android SDK needed)

```bash
docker run --rm -v "$PWD/android:/project" -v civ_gradle_cache:/root/.gradle -w /project \
  ghcr.io/cirruslabs/android-sdk:35 ./gradlew testDebugUnitTest assembleDebug --no-daemon
```

The debug APK is written to `android/app/build/outputs/apk/debug/app-debug.apk`. If `android/signing/debug.keystore` exists locally (gitignored), `app/build.gradle.kts` automatically uses it so debug builds keep a consistent signing certificate for in-place Android upgrades.

### In Android Studio

Open `android/` directly in Android Studio (JDK 17, Android SDK 35) and run on a physical Android phone or emulator.
