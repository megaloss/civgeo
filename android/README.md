# Android Client (`android/`)

Native Kotlin + Jetpack Compose + MapLibre Native SDK client for **CivGeo**, configured by default to connect to `https://civ.example.com` (override with `CIV_API_BASE_URL` in `android/local.properties` or `-PCIV_API_BASE_URL=...`).

See [docs/VISUAL_STYLE.md](../docs/VISUAL_STYLE.md) for the **"Acrylic on Primed Canvas"** palette, icon silhouettes, and strict-fog map rules.

## Architecture

* `CivApp.kt` — Initializes `MapLibre.getInstance(this)` and installs `MapLibreAuth.createOkHttpClient()` so tile/place requests attach JWT auth only to the configured API origin.
* `MainActivity.kt` — Switches between `AuthScreen`, `WorldMapScreen`, and `SettingsScreen` via `GameViewModel`, configures edge-to-edge light status bar styling, renders an in-app **Update Available** dialog with a one-tap **Download Update** action, and handles foreground/background location & notification permissions.
* `data/`
  * `ApiModels.kt` — `@Serializable` DTOs matching the Go API JSON contract, including strict active/fog hex data, resources, Market/NPC payloads, Relics, Home upgrades, password change, location recovery, and reset responses. Fog-only responses contain no terrain or center fields.
  * `CivApiClient.kt` — OkHttp + `kotlinx.serialization` client with structured `ApiException`, authenticated bootstrap/location/game actions, app-version metadata, and APK download.
  * `MapLibreAuth.kt` — Origin-scoped OkHttp interceptor attaching the active Bearer JWT only to MapLibre requests targeting the configured CivGeo API base URL (never to third-party glyph CDNs).
  * `SessionStore.kt` — `SharedPreferences` persistence for JWT, username, editable Server URL, and `GameSettings`. It stores no map-detail cache.
* `location/`
  * `LocationTracker.kt` — Foreground `FusedLocationProviderClient` updates with configurable **High (6s)**, **Balanced (12s)**, and **Saver (25s)** profiles, immediate high-accuracy fix requests (`requestImmediateFix`), and fresh `lastLocation` filtering.
  * `CompassTracker.kt` — Tilt-compensated, display-rotation-aware compass heading without 90° pitch gimbal-lock flips.
  * `AlertNotifier.kt` — Notification channels and vibration/sound alerts filtered by player preferences.
  * `ExplorationBus.kt` — Process-local `SharedFlow` syncing raw GPS fixes, background GPS responses, error states, and service running state with `GameViewModel`; events carry session identity.
  * `ExplorationForegroundService.kt` — TargetSDK 35-safe foreground location service with ongoing notification, **Stop** action, idempotent start/stop lifecycle, sequence ordering, and background finding/tech/autopilot alerts.
* `map/GeoJsonBuilder.kt` — Pure Kotlin GeoJSON generator for authenticated fog/active H3 boundaries, territory, placement previews, and active-only findings, claimed relics, structures, nearby players, and self marker. Non-active hexes cannot emit terrain or gameplay overlays.
* `ui/`
  * `MapStateReducer.kt` — Pure cache rules: location replaces whole hex objects; active-to-shrouded transitions purge terrain-dependent findings, structures, claimed relics, nearby players, and selections. Bootstrap replaces the complete hex map.
  * `RelicCatalog.kt` & `RelicModals.kt` — Canonical Relic drawable mapping, claim celebration, Relic Vault, and Relic details.
  * `GameViewModel.kt` — `StateFlow<GameUiState>` managing auth, bootstrap, location sync, faction economy, Home/Relics, placement, foreground/background exploration, claims, structures, Markets, password rotation, and reset. Responses and background events are guarded by captured token/server identity. Login/logout/server changes clear map state and stop tracking.
  * `WorldMapScreen.kt` — Framed 3-zone walking layout: docked warm-parchment Top Bar (`statusBarsPadding`, identity, GPS dot with Refresh GPS, antique-gold Era pill + 2.5dp progress bar, single-line adaptive resource strip, expandable drawer), unobstructed MapLibre `MapView` (`weight(1f)`, authenticated fog-masked cel-art tiles with calmer saturation/contrast, opaque ivory resource medallions with gold in-range rims, rounded soft cloud fog/shroud edges, single Compass pill & centered Quick-Action pill), and docked Bottom Footer (`navigationBarsPadding`, Pack/Pop/Granary or Famine/Build-Home status strip + `Hub`, `Tech`, `Auto`, `Home`, `Locate` buttons).
  * `SettingsScreen.kt` — Background exploration, GPS profile, Heading-Up camera, alerts, allowlisted **Tester Feedback** dialog (**Bug Report** / **Idea** with opt-in hex), Server URL, password change, location recovery, away-rule help, gameplay reset, app version, and logout.
  * `MarketSheet.kt` — P2P listings, NPC buy/sell, and Steward tax collection.
  * `ActionSheets.kt` — Existing illustrated building, contribution, harvesting, claiming, wandering-event, lifecycle, Home, Relic (daily `06:00 CET` expiry countdown & 31 unique perks), Granary, **Ready to Collect** passive output preview (25%/75% split & 50% non-owner gate), and private per-player **Warehouse Locker** deposit/withdraw controls.
  * `WorldMapScreen.kt` — Also houses automatic foreground/background GPS fallback and the expandable economy/expedition/boost/power-grid drawer.
  * `SocialHubSheet.kt` & `StatsShareCard.kt` — 5-tab **Town Hub** bottom sheet (**Daily**, **Co-op**, **Feed**, **Ranks**, **Stats** with player/faction stats & `1080×1350` parchment PNG share card via `FileProvider`).

## Protected painted cel-art map stack (bottom → top)

1. Neutral `#D8D2C4` backdrop + authenticated, server-side fog-masked painted cel-art raster tiles (`GET /api/v1/tiles/{z}/{x}/{y}.png`, `Cache-Control: private, no-store`).
2. Invisible interactive hex hit areas (`hex-hit-layer`) and active-only territory, frontier, and `places-label` (`GET /api/v1/tiles/places.geojson` filtered to active cells).
3. Active-only harvest, finding, claimed-relic, structure, and nearby-player overlays.
4. **100%-opaque** fog and shroud polygons built from authenticated H3 boundaries using existing `fog_canvas.png` and `fog_wisps.png`.
5. Existing hero tokens, labels, self beacon, compass, HUD, and action sheets.

Public `GET /tiles/{z}/{x}/{y}` and `/tiles/places.geojson` endpoints remain removed (`404`).

## Building & Running Tests

```bash
./gradlew testDebugUnitTest assembleDebug --no-daemon
```

The debug APK is written to `android/app/build/outputs/apk/debug/app-debug.apk`. If `android/signing/debug.keystore` exists locally (gitignored), `app/build.gradle.kts` automatically uses it so debug builds keep a consistent signing certificate for in-place Android upgrades.

Open `android/` directly in Android Studio (JDK 17, Android SDK 35) to run on a physical Android phone or emulator.
