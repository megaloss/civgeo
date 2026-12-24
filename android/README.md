# Android Client (`android/`)

Native Kotlin + Jetpack Compose + MapLibre Native SDK client for **CivGeo**, configured by default to connect to `https://civ.example.com` (override with `CIV_API_BASE_URL` in `android/local.properties` or `-PCIV_API_BASE_URL=...`).

See [docs/VISUAL_STYLE.md](../docs/VISUAL_STYLE.md) for the **"Acrylic on Primed Canvas"** palette, icon silhouettes, and strict-fog map rules.

## Architecture

* `CivApp.kt` — Initializes `MapLibre.getInstance(this)`.
* `MainActivity.kt` — Switches between `AuthScreen`, `WorldMapScreen`, and `SettingsScreen` via `GameViewModel`, configures edge-to-edge light status bar styling, renders an in-app **Update Available** dialog with a one-tap **Download Update** action, and handles foreground/background location & notification permissions.
* `data/`
  * `ApiModels.kt` — `@Serializable` DTOs matching the Go API JSON contract, including strict active/fog hex data, resources, Market/NPC payloads, Relics, Home upgrades, password change, location recovery, and reset responses. Fog-only responses contain no terrain or center fields.
  * `CivApiClient.kt` — OkHttp + `kotlinx.serialization` client with structured `ApiException`, authenticated bootstrap/location/game actions, app-version metadata, and APK download. There are no tile or place requests.
  * `SessionStore.kt` — `SharedPreferences` persistence for JWT, username, editable Server URL, and `GameSettings`. It stores no map-detail cache.
* `location/`
  * `LocationTracker.kt` — Foreground `FusedLocationProviderClient` updates with configurable **High (6s)**, **Balanced (12s)**, and **Saver (25s)** profiles.
  * `CompassTracker.kt` — Tilt-compensated, display-rotation-aware compass heading without 90° pitch gimbal-lock flips.
  * `AlertNotifier.kt` — Notification channels and vibration/sound alerts filtered by player preferences.
  * `ExplorationBus.kt` — Process-local `SharedFlow` syncing background GPS updates and stop signals with `GameViewModel`; events carry session identity.
  * `ExplorationForegroundService.kt` — TargetSDK 35-safe foreground location service with ongoing notification and **Stop** action.
* `map/GeoJsonBuilder.kt` — Pure Kotlin GeoJSON generator for authenticated fog/active H3 boundaries, territory, placement previews, and active-only findings, claimed relics, structures, nearby players, and self marker. Non-active hexes cannot emit terrain or gameplay overlays.
* `ui/`
  * `MapStateReducer.kt` — Pure cache rules: location replaces whole hex objects; active-to-shrouded transitions purge terrain-dependent findings, structures, claimed relics, nearby players, and selections. Bootstrap replaces the complete hex map.
  * `RelicCatalog.kt` & `RelicModals.kt` — Canonical Relic drawable mapping, claim celebration, Relic Vault, and Relic details.
  * `GameViewModel.kt` — `StateFlow<GameUiState>` managing auth, bootstrap, location sync, faction economy, Home/Relics, placement, foreground/background exploration, claims, structures, Markets, password rotation, and reset. Responses and background events are guarded by captured token/server identity. Login/logout/server changes clear map state and stop tracking.
  * `WorldMapScreen.kt` — MapLibre `MapView` rendering a neutral local style, active-only hex fills, opaque fog/shroud polygons, existing gameplay sprites, territory, nearby players, HUD, and action controls. It refreshes bootstrap on resume and every 60 seconds while visible. No raster source/layer, place labels, tile refresh nonce, or remote map-data URL exists.
  * `SettingsScreen.kt` — Background exploration, GPS profile, Heading-Up camera, alerts, Server URL, password change, location recovery, away-rule help, gameplay reset, app version, and logout.
  * `MarketSheet.kt` — P2P listings, NPC buy/sell, and Steward tax collection.
  * `ActionSheets.kt` — Existing illustrated building, contribution, harvesting, claiming, lifecycle, Home, Relic, and Granary controls.

## Strict-fog map stack (bottom → top)

1. Neutral fixed background from local `assets/civ_map_style.json`; no sources or remote URLs in the style manifest.
2. Active-only H3 terrain fills and interactive hex hit areas. Fog-only DTOs have exactly `h3_index`, `boundary`, and `visibility` on the server.
3. Active-only territory, frontier, harvest, finding, claimed-relic, structure, and nearby-player overlays.
4. **100%-opaque** fog and shroud polygons built from authenticated H3 boundaries using existing `fog_canvas.png` and `fog_wisps.png`. No translucent shroud reveals cached terrain.
5. Existing hero tokens, labels, self beacon, compass, HUD, and action sheets.

Old `GET /tiles/{z}/{x}/{y}` and `/tiles/places.geojson` endpoints return `404`. Public streets, terrain images, town names, and exact place coordinates are not client map data. Unknown areas stay neutral fog.

## Building & Running Tests

```bash
./gradlew testDebugUnitTest assembleDebug --no-daemon
```

The debug APK is written to `android/app/build/outputs/apk/debug/app-debug.apk`. If `android/signing/debug.keystore` exists locally (gitignored), `app/build.gradle.kts` automatically uses it so debug builds keep a consistent signing certificate for in-place Android upgrades.

Open `android/` directly in Android Studio (JDK 17, Android SDK 35) to run on a physical Android phone or emulator.
