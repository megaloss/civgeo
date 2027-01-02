# CivGeo — Game Design Document (Current Mechanics)

This document describes the **actual implemented mechanics** across the Go API server, PostgreSQL/PostGIS database, Python OSM-to-H3 importer, and Android client. Items not yet built are listed separately in [Planned Roadmap (Not Yet Implemented)](#11-planned-roadmap-not-yet-implemented).

---

## 1. Concept & Core Gameplay Loop

**CivGeo** is a co-op geolocation strategy mobile game (inspired by classic 4X builders and cozy storybook cel-art) played over the real world, starting in **Pijnacker – Delft, Netherlands** (`51.995°–52.038° N, 4.345°–4.455° E`).

The core gameplay loop consists of five interconnected loops:
1. **Walk & Reveal**: Move physically outdoors to lift the **Fog of War** over **H3 Resolution 10** hexagons and earn first-discoverer bonuses.
2. **Walk & Cycle Milestones**: Server-verified real-world walking and cycling fills your **Supply Cart (500m)** and **Expedition (2 km)** distance milestones automatically.
3. **Discover & Claim**: Tap real-world landmarks and balanced terrain caches revealed on the map to gather **Food**, **Wood**, **Stone**, **Science**, and **Era Score**.
4. **Harvest Fixed Neighborhood Nodes**: Only ~1 in 8–9 hexes (`340` of `2,849` in Pijnacker–Delft) hosts a fixed resource node (**Oak/Pine Trees**, **Boulders/Quarries**, **Wheat/Cows/Berries**, bank-accessible **Canal Fishing Spots** with random luck, or **Civic Study Spots** at real libraries/schools/churches) harvestable every **6 hours**. Plain hexes have no harvest button and stay open for exploring and building.
5. **Establish a Home, Build Polder Farms & Expand Connected Territory**: Build your **Home Hut** (`Wood 15, Stone 5`) for **5-hex vision** and an **8-hex build radius**, build **Watchtowers**, **Outposts**, **Monuments**, and **Polder Farms** (on `farmland` hexes) inside your connected territory chain, physically harvest Farm silos, and deposit Food into the shared **Faction Granary** to feed your Citizens.

---

## 2. World & Terrain System

### Spatial Grid
* The playable area is tessellated into **Uber H3 Resolution 10 hexagons** (~65m edge length, ~0.015 km² per hex), grouped into **H3 Resolution 9 sectors** (~175m edge, 7 Res 10 hexes per sector) for finding density balancing and **Resolution 7 buckets** for regional delta sync.
* The initial **Pijnacker – Delft** region (`pijnacker-delft`) contains **2,849 hexes** derived from OpenStreetMap (Geofabrik `zuid-holland-latest.osm.pbf`).

### Terrain Types & Fixed Resource Nodes
Each hex is assigned one terrain type based on the dominant intersecting OpenStreetMap landuse/natural/leisure/waterway geometry. **Plain hexes yield `0`** (`EMPTY_YIELDS`); instead, roughly **1 in 8–9 hexes** (`340` across Pijnacker–Delft, including `112` `tree_oak`/`tree_pine` nodes, spaced `>= 2` hexes apart and never overlapping Findings) permanently hosts a biome-matched **Resource Node** (`hexes.resource_node`):

| Terrain Type | OSM Source Examples | Possible Resource Nodes | Build Rules | Current Pijnacker–Delft Count |
| :--- | :--- | :--- | :--- | ---: |
| **Urban** | Residential, commercial, industrial, retail, civic | `rock_boulder` (`Stone 5`), `rock_quarry` (`Stone 6`), `tree_oak` (pocket groves), or `civic_study` (`Science 4` at libraries/schools/churches) | Buildable | 1,210 |
| **Farmland** | Polders, meadows, grass, orchards, greenhouses | `food_wheat` (`Food 6`), `food_cow` (`Food 6`), `food_berries` (`Food 5`), `tree_oak` (windbreaks), or `civic_study` | Buildable | 964 |
| **Park** | Parks, nature reserves, playgrounds, allotments | `food_berries` (`Food 5`), `tree_oak` (`Food 1, Wood 5`), `tree_pine` (`Wood 6`), or `civic_study` | Buildable | 423 |
| **Water** | Canals (e.g., Schie), lakes (Dobbeplas), basins | `food_fish` (bank-accessible Canal Fishing Spot — **random luck catch!**) | **Not buildable** / No findings | 167 |
| **Forest** | Woods (Delftse Hout, Bieslandse Bos), scrub, wetlands | `tree_oak` (`Food 1, Wood 5`), `tree_pine` (`Wood 6`), `food_berries` (`Food 5`) | Buildable | 80 |
| **Grassland** | Default fallback terrain | `food_cow` (`Food 6`), `food_berries` (`Food 5`) | Buildable | 5 |

---

## 3. Players, Factions & Starting State

* **Co-op Default Faction**: Every newly registered player automatically joins **`Pijnacker-Delft Settlers`** (`slug = 'settlers'`), enabling cooperative vision sharing and shared structure construction from day one.
* **Starting Inventory**:
  * **Food**: `20`
  * **Wood**: `20`
  * **Stone**: `10`
  * **Science**: `0`
  * **Era Score**: `0`
  * **Walked Distance**: `0 m`
* **Nearby Player Presence**: Players who reported their location within the **last 10 minutes** in adjacent Resolution 7 map buckets appear on nearby players' maps only while their current H3 is **active for the viewer**, **snapped to the center of their current H3 hex** (raw GPS coordinates are never shared with other players).

---

## 4. Exploration, Vision, Fog of War & Compass

### Fog of War & 3-State Visibility
The Android client renders **authenticated, server-side fog-masked storybook cel-art raster tiles** over a neutral `#D8D2C4` backdrop, plus **100% opaque** painted acrylic cloud/canvas Fog-of-War polygons. Public `/tiles/*` routes remain removed (`404`). Only authenticated `GET /api/v1/tiles/{z}/{x}/{y}.png` and `GET /api/v1/tiles/places.geojson` (`Cache-Control: private, no-store`, session-validated JWT) return map imagery and place labels, masked server-side to the requesting player's active vision (`72h + shroud buff` personal visits + active connected faction vision). Every pixel outside active hexes is overwritten on the server with opaque neutral fog `#D8D2C4`:
* **Unexplored / fog-only (`shrouded`)**: The server serializes exactly `h3_index`, `boundary`, and `visibility`. It never serializes terrain type/color, center, region/parent identifiers, yields, nodes, ownership/discovery, harvest, territory/commercial flags, findings, structures, or other-player details. The client renders only the boundary and opaque fog artwork; blank or translucent terrain is never a fallback.
* **Active Vision (`active`)**: Hexes visited within the **last 3 days (72 hours)** (`hex_discoveries.last_visited_at`) **or** covered by an **active** connected faction structure within its `vision_radius`. Only these hexes may include terrain type/color, center, and permitted gameplay fields. Every accepted movement refreshes `last_visited_at` for the `k=1` disk (7 hexes).
* **Shroud (`shrouded`)**: After **3 days (72 hours)** without a visit and outside active connected faction vision, a formerly active hex returns to the same three-field fog-only DTO. All findings, structures, contributor details, territory zones/boundaries, claimed map relics, live players, and H3-bearing region events inside it are hidden by the **server**. Client filters are defense-in-depth, not the security boundary. Events without an H3 are visible only to their actor. Faction-economy totals remain documented faction-wide aggregates.
* **Cache invalidation**: Bootstrap replaces the entire hex map. A location update replaces the whole cached hex object; an active-to-shrouded transition immediately removes its terrain and every cached gameplay overlay/detail. Bootstrap refreshes on resume and periodically while the map is visible. Logout/account switch clears all map state. There is no map-detail disk cache.

### First-Discoverer Bonuses
The very first player in the world to uncover a hex (`first_discovered_by IS NULL`) receives:
* **`+5 Era Score`** per newly discovered hex
* **`+2 Science`** per newly discovered hex
* A `HexFirstDiscovered` event is emitted to the regional feed.

### Compass Heading Indicator
* The Android client reads the device's hardware **Rotation Vector** sensor (falling back to **Accelerometer + Magnetometer**) with shortest-arc exponential smoothing.
* A directional **heading arrow** rotates live on the map above the player's marker, paired with a compact cardinal + degree badge (e.g., `NE 42°`) in the collapsible HUD drawer.
* **Heading-Up Compass Camera**: An optional toggle in **Settings** rotates the map camera smoothly with your live compass bearing while following your movement.

### Movement, GPS & Background Exploration
* **Configurable GPS Profiles**: The Android client uses `FusedLocationProviderClient` with user-selectable battery/accuracy profiles in **Settings**: **High (`6s`)**, **Balanced (`10s`)**, and **Saver (`15s`)**, all with a **`0m`** minimum distance filter so stationary heartbeats stay inside the server's 90-second verification window. Stale cached `lastLocation` fixes (`> 15s` old or `> 50m` accuracy) are ignored on startup so they cannot poison onboarding or location recovery baselines.
* **Background / Screen-Off Exploration Mode**: An optional toggle in **Settings** runs an Android Foreground Service (`ExplorationForegroundService`, requiring notification + Allow-All-The-Time background location permission) with a persistent notification and **"Stop"** action so Fog of War continues lifting, distance milestones accrue, and customizable Finding/Milestone alerts fire with vibration even with the screen off.
* **Validation (when `DEV_MODE=false`)**:
  * Rejects GPS readings coarser than **`MAX_ACCURACY_M = 100.0m`** (`422 low_gps_accuracy`). Distance credit and gameplay verification additionally require `accuracy_m <= 50m`.
  * The first report only establishes a raw GPS baseline; it does not reveal hexes, grant rewards, or unlock proximity actions. A subsequent credible report of at least `15m` is required for onboarding.
  * Every later report is checked against the server-held raw baseline, or the last verified anchor for an existing player, using server elapsed time, implied speed, and H3 travel. Ordinary sub-`15m` fixes are GPS noise and do not advance that baseline or earn rewards, so split reports cannot bypass validation. There are two explicit reward-free exceptions (both return `location_revalidated = true` so clients refresh verification silently without displaying a GPS rejection banner):
    1. **Stationary confirmation**: When no revalidation flag is pending, an accurate fix (`accuracy_m <= 50m`) within `15m` of the pinned anchor/baseline proves presence without moving it or granting distance credit, discoveries, or rewards. For an already-verified anchor this refreshes `verified_location_at` so players sitting at Home stay verified. For an unverified player (e.g. post-migration/recovery), stationary baseline promotion applies **only when the pinned baseline is within `k <= 1` of the player's own active Home Hut** — including on a single fix after a `> 30s` gap when reopening the app — so Home Relics and Home actions work without walking outdoors; brand-new onboarding players without a Home Hut still require a credible `>= 15m` movement.
    2. **Revalidation**: After a stale/zero-credit report, a fix within `15m` of the trusted anchor may refresh the verified timestamp and clear the flag without movement credit, discoveries, anchor displacement, or nearby map deltas. Additionally, when an existing player's verified anchor (or an unverified player's pinned raw baseline with an active Home Hut) and an accurate (`accuracy_m <= 50m`) reopen fix are both within `k <= 1` of their own active Home Hut, stationary Home revalidation clears the flag and refreshes `verified_location_at` without moving the anchor or granting rewards (preventing normal indoor GPS drift from locking players out at Home). Repeating nearby fixes can keep that anchor fresh, but cannot move it or reveal new cells. Onboarding revalidation for players without a Home Hut only refreshes the original raw baseline clock; its H3/coordinates stay fixed and credible movement is still required.
  * **Nearby Presence**: `GET /api/v1/world/bootstrap` and `GET /api/v1/state` include `nearby_players` strictly for fresh verified teammates (`verified_location_at` within 10 minutes, `location_revalidation_required = FALSE`) standing on active-visible hexes, so stationary players see teammates without walking.
  * Reports more than **90 seconds** after the validation anchor are stale and earn nothing. This covers the 6s/10s/15s Android profiles with generous pocket/screen-off scheduling tolerance. Displacement inside that window is capped at **`15 m/s × elapsed seconds + 30m` GPS jitter buffer** (excessive teleports return `422 impossible_movement`), while distance credit remains capped at walking/cycling speed (`7.0 m/s` + Relic buff). For already-verified players after a stale gap or drive, a **zero-reward automatic re-anchor** clears `location_revalidation_required` after two accurate (`accuracy_m <= 50m`) walking fixes (`>= 4s` apart, `15m+`, `<= 7.0 m/s`) at the new location — preserving the raw starting fix across sub-`15m` fixes so slow walkers accumulate distance cleanly — or on two consecutive accurate fixes back inside their own active Home Hut (`k <= 1`, `<= 50m` apart, `>= 4s`), never crediting the skipped gap, and never affecting brand-new onboarding accounts. A distant report alone still never moves trust. While the flag is set, profile coordinates, placement data, proximity actions, and nearby presence are unavailable; covered Remote Logistics contributions remain allowed.
  * A complete verified fix authorizes proximity actions and placement data for **10 minutes**. After that it is hidden and proximity actions return `400 location_required`; players must report again. This is a freshness rule, not a change to the separate 72-hour activity/shroud rules. Covered Remote Logistics contributions remain available.
  * **Location recovery without progress loss**: Settings → **Restart Location Verification** requires the current account password. `POST /api/v1/account/location-recovery` accepts no coordinates and clears only raw/verified location trust. Inventory, discoveries, claims, structures, coins, walked distance, Era progress, and permanent reward claims are preserved. The app returns to the map and normal first-report onboarding requires two credible reports at the player's actual position. This also lets legacy players who moved away from their pre-migration coordinates recover safely without returning there or resetting gameplay. A stolen token alone is insufficient because the password is required; the endpoint is rate-limited per player.
  * Accepted gameplay movement must earn positive walking/cycling credit: `15m <= delta <= 500m`, accurate GPS, and speed within the cycling cap. Driving, coarse fixes, and oversized jumps do not reveal hexes or verify location.
* **Map Boundary**: Coordinates outside loaded playable hexes return `400 outside_playable_area`.

---

## 5. Walked & Cycled Distance Milestones

Only accepted, server-verified movement with valid GPS precision (`accuracy_m <= 50m`) and real movement (`15m <= delta <= 500m`) is credited toward `walked_meters`. Clients cannot request simulated credit; unaccepted reports earn no distance, discoveries, or Era rewards:

| Movement Speed | Mode | Distance Credit |
| :--- | :--- | :---: |
| `<= 4.5 m/s` (~16.2 km/h) | Walking / Jogging | **100%** |
| `4.5 – 7.0 m/s` (~16.2 – 25.2 km/h) | Cycling | **50%** |
| `> 7.0 m/s` (> 25.2 km/h) | Driving / Train | **0%** |

### Automatic Distance Rewards
* **Supply Cart (Every `500m`)**: Automatically awards **`+5 Food, +5 Wood, +3 Stone`** and **`+5 Era Score`**.
* **Expedition Milestone (Every `2,000m` / 2 km)**: Automatically awards **`+10 Science`** and **`+20 Era Score`**.
* Unlocking a milestone records a `MilestoneReached` event and triggers a banner notification in the Android app, while the expanded HUD drawer shows a live `0–500m` **Supply Cart progress bar** and total kilometers walked.

---

## 6. Findings (Balanced Real-World & Procedural POIs)

To ensure **Pijnacker, Delfgauw, and the polders** are just as rewarding to walk as **Delft's historic center** without flooding the map with tokens, findings are thinned ~4.5× and balanced across **H3 Resolution 8 sectors** (~460m edge) with at least **`grid_distance >= 4`** H3 Res 10 hexes between any two findings (currently **96–99 total findings** across Pijnacker–Delft instead of ~439):
1. **Cluster Thinning (Delft / Dense Cores)**: Real OSM POIs (excluding `access=private`/`no`, motorways/trunks, and `water` hexes) are capped to **1–2 findings per Res 8 sector** (spaced `>= 4` hexes apart), preserving highest-priority landmarks first.
2. **Procedural Terrain Fill (Pijnacker / Sparse Sectors)**: Any non-water Res 8 sector with zero OSM POIs receives up to **1 deterministic terrain-matched `resource_cache`** (`osm_id = proc/<h3_index>`):
   * `forest` → **Timber Grove** (`Food 4, Wood 16, Stone 2, Science 2`)
   * `farmland` → **Polder Granary** (`Food 16, Wood 4, Stone 2, Science 2`)
   * `park` → **Traveler's Camp** (`Food 10, Wood 10, Stone 4, Science 4`)
   * `urban` → **Old Stone Yard** (`Food 4, Wood 4, Stone 14, Science 4`)
   * `grassland` → **Wayfarer's Cache** (`Food 10, Wood 10, Stone 4, Science 2`)

### Interaction & Claim Rules
* **Interaction Range**: Players must currently occupy the finding's hex or an immediately adjacent hex (`GridDistance <= 1`, i.e., `INTERACTION_RADIUS = 1`). Attempting to claim farther away returns `403 too_far`.
* **Era Score Bonus**: Every successful finding claim awards **`+10 Era Score`** in addition to the resource reward.

### Finding Types & Conflict Modes

| Kind | Source | Claim Mode | Resource Reward (`F / W / S / Sci`) |
| :--- | :--- | :--- | :--- |
| **Rare Relic** (`rare_relic`) | Every 4th historic/tourism landmark | **Exclusive** (first-come, winner takes all) | `Food 5, Wood 5, Stone 15, Science 20` |
| **Ancient Ruin** (`ancient_ruin`) | Remaining historic/tourism landmarks | **Per-Player** (each player can claim once) | `Food 5, Wood 5, Stone 10, Science 12` |
| **Resource Cache** (`resource_cache`) | Named parks/amenities or procedural sector fill | **Per-Player** (each player can claim once) | `Food 12, Wood 12, Stone 5, Science 2` (OSM) or terrain-matched (procedural) |

### Atomic Conflict Resolution
* **Exclusive findings** use an atomic conditional update (`UPDATE findings SET claimed_by = $1 ... WHERE id = $2 AND claimed_by IS NULL`). If two players tap simultaneously, one succeeds (`200 OK`) and the other receives `409 already_claimed`.
* **Per-player findings** use `INSERT INTO finding_claims ... ON CONFLICT DO NOTHING`, allowing co-op companions walking together to both collect the reward once without racing each other.

### Unique Collectible Relic Sprites, Claim Modal & Relic Vault
* **Deterministic Relic Sprites (`findings.sprite_key`)**: Every `ancient_ruin` and `rare_relic` finding is deterministically assigned one of **31 collectible Relic sprites** (`relic_*`) from the hash of `COALESCE(osm_id, id::text)`.
* **Landmark Provenance (`relic_title`)**: The server pairs the curated item display name with the real OSM landmark title (e.g., `"Copper Kettle of Koningshof"`), returning `sprite_key`, `relic_title`, `landmark_name`, and `kind` on claim and exposing `collected_relics` plus `claimed_rare_relics` in `GET /api/v1/state` and `GET /api/v1/world/bootstrap`.
* **Claim Celebration Modal**: Claiming a finding triggers confirmation haptic feedback (`CONFIRM`) and opens a celebratory dialog animating the unearthed Relic sprite (`0.6x → 1.1x → 1.0x` spring over a soft golden glow), `"Unearthed at {landmark_name}"`, resource/Era chips, and a gold **First Discoverer** badge for exclusive `rare_relic` discoveries.
* **Relic Vault**: Tapping the HUD Relic Vault counter opens a **3-column Relic Vault** displaying all 31 collectible relics (full-color with provenance & status for collected items, dark `"???"` silhouettes for undiscovered items) and a detail dialog explaining each relic's claim date, consumption status (`Available` / `Slotted` / `Used`), and role (`ancient_ruin` for Home Hut upgrades & personal slots; `rare_relic` for public Monument aura slots & First Discoverer bragging rights).

---

## 7. Fixed Resource Nodes, Civic Study Spots & Fishing Luck

Only hexes with a DB-assigned `resource_node` (~1 in 8–9 hexes; **340** across Pijnacker–Delft) can be harvested via **`Harvest Hex`** (`POST /api/v1/hexes/{h3}/harvest`). Plain hexes return `400 not_harvestable` and display no Harvest button.

* **Range**: Current or adjacent hex (`GridDistance <= 1`, surfaced via `in_range_h3`), allowing **Canal Fishing Spots** on water hexes to be fished from the adjacent riverbank!
* **Cooldown**: Once every **6 hours** per `(player, hex)` pair (`429 harvest_cooldown` if still on cooldown).
* **Science Rule**: Normal terrain nodes give **0 Science** — Science comes only from Exploration (`+2` per first-discovered hex), 2 km Expeditions (`+10`), Ancient Ruins / Rare Relics, Golden Koi jackpots, and **Civic Study Spots** (`civic_study`, `Science 4`) placed at real libraries, schools, universities, and churches.
* **Fishing Spot Random Luck (`food_fish`) & Daily Rotation (`05:00 CET`)**: Fish move overnight — ~**65** bank-adjacent `food_fish` spots (preferring banks with `has_public_path`) are re-rolled daily at **`05:00 CET` (`04:00 UTC`)**. Casting a line rolls server-side on a weighted luck table:
  * **15%**: *Old Leather Boot* (`+1 Food`, `+1 Era`)
  * **40%**: *Canal Perch* (`+4 Food`, `+2 Era`)
  * **25%**: *Big Dutch Pike* (`+7 Food`, `+3 Era`)
  * **13%**: *Sunken Driftwood & Stones* (`+3 Food, +4 Wood, +2 Stone`, `+4 Era`)
  * **7%**: *Golden Koi & Canal Relic* (`+8 Food, +5 Science`, `+8 Era`)
* **Weekly Natural Resource Rotation (Sunday `05:00 CET`)**: Natural nodes (`tree_oak`, `tree_pine`, `rock_boulder`, `rock_quarry`, `food_wheat`, `food_cow`, `food_berries`) re-roll every **Sunday at `05:00 CET`** across eligible `has_public_path` hexes following biome probabilities and `k >= 2` spacing (skipping structures and findings). **Civic Study Spots (`civic_study`)**, **Rare Relics (`rare_relic`)**, and **Ancient Ruins (`ancient_ruin`)** stay permanently anchored to real OSM landmarks.
* **Visual Clarity & Interactive Overlays**:
  * Unoccupied explored node hexes render `res_tree_{oak,pine}`, `res_rock_{boulder,quarry}`, `res_food_{wheat,berries,cow,fish}`, and `res_science_study` via `resource-nodes-symbol`.
  * Plain hexes render no resource node sprite and no corner pip; their sheet shows `"Open terrain - explore or build a co-op structure here."`.
  * Already-harvested node hexes **hide their overlay sprite** and dim visually (`0.13` vs `0.30` opacity) until `next_harvest_at` expires.
  * Ready **in-range** node hexes (`k=1`) display the golden corner harvest pip (`res_harvest_ready`).

---

## 8. Home Hut, Co-Op Structures & Connected Territory Control

### Home (`hut`) Anchor & Flexible Shared Placement
* New players begin with `Food 20, Wood 20, Stone 10`, enough to place their first **Home Hut (`hut`)** (`Wood 15, Stone 5`) on **any non-water hex within `k <= 2` or `<= 150 m`** of their server-verified GPS (`POST /api/v1/home/place`), immediately activating **5-hex vision** and an **8-hex build radius** (`+25 Era Score`).
* **Shared Buildings**: Multiple players can share the same Home hex (e.g., roommates or family in the same apartment building). Each player retains their own independent Home Hut instance, upgrade tier, and Relic slots tied to `builder_id`. Uniqueness per hex applies strictly to non-`hut` structures.
* Players must establish a Home Hut before placing or contributing to other structures (`home_required`).
* Home Huts can be relocated up to `k <= 2` for a flat Coin fee (or demolished for a 25% refund with slotted Relics returned to Vault); using **Restart Gameplay** also clears `home_structure_id`.

### Placement & Connected Territory Rules
* **Chain Connectivity**: A player's buildable territory is the union of build-radius discs of their **Home Hut** and every **active (completed)** structure they own or contributed to (`structure_contributions`) reachable via a chain of overlapping build discs starting from Home. When the player's Home Hut is inside active vision, visible structures retain their true `connected` status from territory graph evaluation, and both `in_territory` flags and `territory.boundary_geojson` are clipped strictly to the intersection of active-visible hexes and connected visible structures' build discs (never crossing or exposing any fogged/shrouded cell). When the Home Hut itself is fogged, connectivity and territory highlights are hidden (`connected = false`, `in_territory = false`, `boundary_geojson = null`).
* **Proximity & Terrain**: Placing any structure requires `INTERACTION_RADIUS = 1` (`current` or adjacent hex), non-water terrain (`400 invalid_terrain`), and an unoccupied hex (`409 hex_occupied`). Non-`hut` builds and contributions must fall inside the player's connected territory (`403 outside_territory`).
* Newly placed non-`hut` structures start in **`under_construction`** status with `progress = {0, 0, 0, 0}` and cost `0` resources up front to place the site.

### Blueprints

| Structure | Total Resource Cost | Vision Radius (`GridDisk`) | Build Radius (Configurable) | Special Effect on Completion |
| :--- | :--- | :---: | :---: | :--- |
| **Home Hut** (`hut`) | `Wood 15, Stone 5` | `k = 5` (91 hexes) | **`8`** | Built & completed immediately on placement; anchors player territory & vision (`+25 Era`) |
| **Watchtower** (`watchtower`) | `Wood 30, Stone 15` | `k = 2` (19 hexes) | **`8`** | Extends vision & connected build territory when active |
| **Outpost** (`outpost`) | `Food 30, Wood 50, Stone 40` | `k = 3` (37 hexes) | **`12`** | Extends vision & territory, claims `k = 1` hexes, and adds **`+150` Faction Granary Cap** |
| **Monument** (`monument`) | `Food 40, Wood 60, Stone 80` | `k = 2` (19 hexes) | **`25`** | Extends vision & territory and adds **`+250` Faction Granary Cap** (**no Science perk**) |
| **Polder Farm** (`farm`) | `Wood 45, Stone 25` (`farmland` only, req: `Agriculture`) | `k = 1` (7 hexes) | **`4`** | Passively stockpiles **`+2.0 Food/hr`** up to **`120 Food`** (~60h); walk to `k <= 1` to harvest |
| **Workshop** (`workshop`) | `Wood 40, Stone 20` (`forest`/`urban`, req: `Masonry`) | `k = 1` (7 hexes) | **`4`** | Passively stockpiles **`+1.5 Wood & +1.0 Stone/hr`** (72h cap; `Lv.2 ×1.6`, `Lv.3 ×2.3`); walk to `k <= 1` to collect |
| **Academy** (`academy`) | `Wood 35, Stone 35` (`urban`/`park`, req: `Scouting`) | `k = 2` (19 hexes) | **`6`** | Passively stockpiles **`+0.8 Science/hr`** (72h cap; `Lv.2 ×1.6`, `Lv.3 ×2.3`); walk to `k <= 1` to collect |
| **Harbor** (`harbor`) | `Wood 45, Stone 25` (adjacent `k = 1` to a `terrain_type = 'water'` hex — major canals, lakes, or ponds, **not** narrow drainage ditches; req: `Currency & Guilds`) | `k = 2` (19 hexes) | **`5`** | Passively stockpiles **`+1.2 Food & +0.4 Coins/hr`** (72h cap; `Lv.2 ×1.6`, `Lv.3 ×2.3`); walk to `k <= 1` to collect. Active hexes expose `harbor_water_ok` so Android pre-validates the build button and highlights valid waterfront hexes |

* **Generic Multi-Level Structure Upgrades (`POST /api/v1/structures/{id}/upgrade`)** *(Iteration 11)*: Active non-`hut` structures (`farm`, `workshop`, `academy`, `harbor`, `watchtower`, `outpost`, `monument`, `market`) upgrade up to **Lv.3** while standing at `k <= 1` on an active-visible cell once the player holds the tier's required Tech and pays the resource/Coin cost (`+25 Era Score`, `StructureUpgraded` event, Steward share credit, and widened `vision_radius`/`build_radius` on Watchtower & Outpost upgrades).
* **Unified Passive Collection (`POST /api/v1/structures/{id}/collect`)** *(Iteration 11)*: Collects accrued output from active `workshop`, `academy`, and `harbor` structures (`k <= 1`, active-visible cell, 72h cap, Steward `+20%/25%` bonus, Golden Age `+30%` bonus, `+2 Era Score`, `StructureCollected` event).
* **Home Hut Lv.1 (`struct_hut.png`)**: Redrawn as a distinct primitive caveman-style shelter (stone & stitched hide lean-to with warm campfire) so upgrading to Lv.2 (*Homestead*) feels like a real visual leap.

* **Co-Op Contributions & Completion**:
  * Any faction teammate inside their own connected territory around an `under_construction` site can contribute resources. Contributing requires `k <= 1` proximity unless the player owns a **Level 2+ Home Hut (`Homestead`+)** whose `build_radius` covers the site (**Remote Logistics**). The target must also be active for the requester through recent discovery or connected faction vision. Hidden physical actions are rejected. Covered hidden Remote Logistics still commits, but its response is empty `{}` so site progress, actor IDs, contributors, rewards, and profile state do not leak; a later visible sync reveals committed state.
  * The server locks the `structures` row and `players` row (`FOR UPDATE`), **clamps** the player's offered resources to only what remains needed (`cost - progress`), deducts from the player, and records an entry in `structure_contributions`.
  * When `progress >= cost`, status transitions to **`active`**, awarding **`+25 Era Score`** and unlocking the structure's connected vision and build-extension radius (and initializing production on Polder Farms).

### Structure Lifecycle (Cancel Blueprint, Demolish, Sale & Relocate)
* All lifecycle actions require **`k <= 1` proximity** and an active-visible source cell; relocation also requires an active-visible destination. GPS proximity alone never authorizes hidden structure details. For non-`hut` structures, lifecycle ownership (`Demolish`, `Put on Sale`, `Cancel Sale`, `Relocate`, and buyout payout) belongs to the **sole resource funder** (`wood + stone + food > 0` in `structure_shares`), not a 0-resource blueprint placer.
* **Cancel Blueprint (`POST /api/v1/structures/{id}/cancel-blueprint`)**: Allowed on `under_construction` sites by the original builder or sole contributor. **Zero punishment**: refunds **`100%`** of every contributor's exact contributed resources back to their accounts and frees the hex immediately.
* **Demolish Active Structure (`POST /api/v1/structures/{id}/demolish`)**: Allowed only when `status = 'active'`, caller is owner/steward, **`sole_funded = TRUE`** (100% of build contributions belong to caller), `tax_coins_pending = 0`, and zero active `market_listings`. Automatically returns any slotted Relics to the owner's Vault (`consumed_for = NULL`), refunds **`25%`** of original build cost (`wood`, `stone`, `food`, and `25%` of `market_charter_coins` logged as `'demolish_refund'`), releases orphaned Outpost hexes if applicable, and removes the structure.
* **Put on Sale / Cancel Sale / Buyout (`for-sale`, `cancel-sale`, `buy-structure`)**: Non-`hut` structures meeting the same eligibility checks as Demolish can be listed at **`50%` of build cost** (`sale_resources_json` + `50%` charter coins for `market`, configurable via `economy_config.structure_sale_mode`). On buyout (`k <= 1`), payment transfers atomically buyer → seller, any slotted Relics return to the seller's Vault, `builder_id` and 100% Steward equity transfer to the buyer, and `is_for_sale` clears.
* **Relocate Structure (`POST /api/v1/structures/{id}/relocate`)**: Allowed for active, `sole_funded`, non-for-sale structures when standing at `k <= 1` of the current hex. Moves `h3_index` to a destination within **`k <= 2`** (validating non-water, destination terrain/connected-territory rules, and `market` `k <= 2` commercial / `k > 3` spacing **excluding the moving structure**). Charges **`structure_relocate_coins`** (`15 Coins` from `economy_config`, logged as `'structure_relocate'`) while preserving `level`, slotted Relics, and active listings.

### Territory Population, Faction Granary & 48h Famine Decay
* **Population Formula (`Structure Housing + Territory Citizens`)**: `max(1, Structure Housing + floor(unique_active_vision_hexes / 20))` counted across active faction structures (`under_construction` sites add `0`). Direct **Structure Housing** scales with level:
  * **Home Hut (`hut`)**: **`+2 / +4 / +6 / +9`** Pop (Lv.1–4)
  * **Outpost (`outpost`)**: **`+3 / +5 / +8`** Pop (Lv.1–3)
  * **Market (`market`)** & **Monument (`monument`)**: **`+2 / +4 / +6`** Pop (Lv.1–3)
  * **Polder Farm (`farm`)**: **`+2 / +3 / +5`** Pop (Lv.1–3)
  * **Workshop / Academy / Harbor**: **`+1 / +2 / +3`** Pop (Lv.1–3)
  * **Watchtower / Warehouse**: `+0` direct housing (Watchtower still grows Territory Citizens via vision hexes).
* **Hourly Upkeep & Citizen Yield**: Every hour, the background ticker deducts **`0.12 Food / Citizen`** from `factions.granary_food`. When fed, Citizens generate **`+0.10 Science`** and **`+0.25 Era Score / Citizen / hour`**:
  * **Era Score**: Distributed evenly across active players (reported location within `72h`).
  * **Science Split (50% Steward / 50% Faction Pool)**: `50%` goes to Stewards of active, Home-connected structures weighted by covered vision hexes (`1/k` per covering structure when vision overlaps), and `50%` is pooled evenly across active players (`72h` window) via fractional accumulators. Orphaned structures receive no Steward Science cut.
* **Shared Granary Storage & Deposits**: Base storage cap is **`100`**, expanded by **`+150`** per active Outpost and **`+250`** per active Monument. Players within `k <= 1` of any active faction structure can deposit Food into the Granary for **`+1 Era Score` per `5 Food` (min `+1`)** and Coins/Daily Contract progress; `granary_food_fed` equity is credited **only** if the depositor is already an owner of that structure (positive build share, or their own Home Hut), so feeding at a teammate's structure never creates a new ownership share.
* **48-Hour Famine Grace & Frontier Decay**: If `granary_food` hits `0`, Citizen output pauses and a **48-hour Famine grace countdown** starts. Once `48h` elapse without a deposit, up to **1 outer non-`hut` structure per `24h`** (furthest H3 distance from any Home Hut) regresses to `under_construction` at **`60%` progress** (releasing orphaned Outpost hexes cleanly). When `40%` progress is stripped, shares are deducted **first** from contributors inactive `> 7 days` before spilling proportionally to active contributors.

### Contribution Shares, Stewardship & Lapsed Player Decay
* **Maintenance Score & Equity (`structure_shares`)**: Every structure tracks per-player contributions across builds and Granary upkeep using the formula **`wood + stone + food + (granary_food_fed * 1.5)`**.
* **Steward Designation**: The contributor with the highest `maintenance_score > 0` on an active structure is designated its **Steward** (displayed on the structure plaque; owner on a `hut`), transferring automatically whenever another player overtakes their score.
* **Steward Perks (Connected Structures Only)**:
  * **+20% Harvest Bonus** (rounded up, min `+1`, non-stacking): Earned when harvesting fixed resource nodes or Polder Farms inside any active Home-connected structure's `vision_radius` where you are Steward.
  * **50% Steward Science Cut**: Earned hourly from Citizens residing inside connected structures where you are Steward (suspended on orphaned structures).
* **30-Day Inactivity Regression**: A daily sweep deducts **`50%` (rounded up)** of lapsed players' (`last_location_at < now - 30 days`) shares on non-`hut` structures. If remaining `progress < cost`, the structure regresses to `under_construction` (clearing `completed_at` and pausing Farm production) and disconnected downstream structures become orphaned.
* **Account Reset Share Withdrawal (`POST /api/v1/account/reset`)**:
  * **Equal Personal Start**: Resets personal state identically to fresh registration (`Food 20, Wood 20, Stone 10, Science 0`, `100 Coins` with ledger delta, `0 Era Score`, `0m` walked, personal discoveries/harvests/claims/slotted Relics cleared, daily coin mint cleared, active personal Market listings cancelled, and personal Home Hut deleted).
  * **Shared Stewards & Co-op Constructions Protected**: Withdraws `100%` of the resetting player's non-`hut` `(wood, stone, food)` share from shared structures (never deleting structures where teammates hold shares; regressing Watchtowers/Outposts/Monuments/Farms only if `progress < cost`). If the resetting player was `builder_id` of a shared structure, `builder_id` transfers to the top remaining shareholder (new Steward). Shared Markets remain `active` while any teammate holds equity.
  * **Market Escrow Protection**: Solo Markets (where the resetting player is the sole shareholder) are always removed on reset rather than regressed to `under_construction` (preventing a 50-Coin charter bypass). Before removal, every active listing from other players on that Market is cancelled and `100%` of its escrowed resources are refunded.
  * **Faction Granary Adjustment & Cap Clamping**: If no other faction members retain a Home Hut or surviving structure shares (solo/fresh faction), `factions.granary_food` resets to `100.0` and Famine clears. Otherwise, the resetting player's proportional share of current Granary food (`current * playerFed / totalFed` across all faction structures including Home Huts) is deducted—preserving teammates' fed Food—and `granary_food` is clamped to the surviving `granary_cap` (starting Famine if remaining stock drops to `0`).

### Home Hut Upgrades & Relic Slotting
Each player's personal **Home Hut (`kind = 'hut'`)** upgrades across 4 tiers powered by **Science** and collected **Relics** (`ancient_ruin` and `rare_relic`):

| Home Tier | Upgrade Cost (`k <= 1`) | Vision / Build Reach | Unlocked Perks & Relic Slots |
| :--- | :--- | :---: | :--- |
| **Level 1: Settler's Hut** (`struct_hut`) | Base (`Wood 15, Stone 5`) | `k = 5` / `k = 8` | Cozy cream thatched anchor (`0` Relic slots) |
| **Level 2: Homestead** (`struct_hut_lv2`) | **`30 Science + 1 Relic`** (`+25 Era`) | `k = 5` / `k = 8` | Terracotta half-timber farmhouse + supply porch: **Neighborhood Stride** (`+25%` Supply Cart distance credit while walking inside Home `k = 5`) & **Remote Logistics** (contribute inside Home's `build_radius` without walking to `k <= 1`) |
| **Level 3: Lodge** (`struct_hut_lv3`) | **`75 Science + 2 Relics`** (`+25 Era`) | `k = 5` / **`k = 12`** | Cut-stone & emerald guild lodge: **Relic Display Slot #1** & **Extended Anchor** (`build_radius` rises from `8` to `12`) |
| **Level 4: Citadel** (`struct_hut_lv4`) | **`150 Science + 3 Relics`** *(min `1 rare_relic`, `+25 Era`)* | `k = 5` / `k = 12` | Ivory-gold twin-turret keep: **Relic Display Slot #2** & **Wayfarer's Beacon** (teammates passing inside `k <= 5` refresh their 72h Shroud timer and gain **`+10%` Era Score** for `30 min`) |

#### Relic Display Slots & 31 Unique Daily Perks *(v0.23.0)*
* Claimed `ancient_ruin` (`per_player`) and `rare_relic` (`exclusive`) findings stay available in `finding_claims` (`consumed_for IS NULL`) until spent on a Home upgrade or slotted at an unlocked Relic Display.
* **Daily 06:00 CET Reset (Fixed `UTC+1` / `05:00 UTC`)**: Slotting a Relic locks that slot until the next `06:00:00 CET` year-round (fixed `UTC+1`, no DST shift). At `06:00:00 CET`, expired slots automatically clear and return their Relic to `Available` (`finding_claims.consumed_for = NULL`) with zero Relic loss, letting players pick a fresh daily loadout each morning.
* **31 Relics → 31 Distinct Perks (Zero Duplicates)**: Every collectible sprite in `RelicCatalog` maps 1-to-1 by `sprite_key` to its own unique `buff_key` (`rare_relic` grants stronger values than `ancient_ruin`):

| # | Sprite Key | `buff_key` | Ruin / Rare Perk |
| :---: | :--- | :--- | :--- |
| 1 | `relic_bronze_spyglass` | `fog_radius` | `+36h` shroud & bonus clear (`k=1`) / `+1` fog disk (`k=2`) |
| 2 | `relic_cartographers_astrolabe` | `first_discovery_science` | `+2` / `+4` Science per first-discovered hex |
| 3 | `relic_silver_wayfarer_lantern` | `shroud_memory` | `+48h` / `+96h` Shroud memory |
| 4 | `relic_polder_plowshare` | `wheat_pasture_bonus` | `+1` / `+2` Food on `food_wheat` & `food_cow` |
| 5 | `relic_golden_sickle` | `farm_silo_pct` | `+15%` / `+25%` Food on Polder Farm harvests |
| 6 | `relic_golden_tulip` | `berries_park_bonus` | `+2` / `+3` Food on `food_berries` & `+3` / `+5` Era on park harvests |
| 7 | `relic_canal_compass` | `cycling_cap` | Cycling 50%-credit ceiling `7.0 → 8.5` / `9.5 m/s` |
| 8 | `relic_golden_compass` | `walk_distance_pct` | `+10%` / `+20%` credited walk distance |
| 9 | `relic_wind_vane` | `trail_coins_bonus` | `+10` / `+20` Coins on completed 3-Beacon Trails |
| 10 | `relic_scholars_ancient_scroll` | `civic_study_science` | `+2` / `+3` Science on `civic_study` |
| 11 | `relic_leather_grimoire` | `expedition_science` | `+6` / `+10` Science on 2 km Expeditions |
| 12 | `relic_quill_and_inkwell` | `tech_science_discount_pct` | `-8%` / `-15%` Science cost starting Tech Research |
| 13 | `relic_winged_boots` | `tech_walk_pct` | `+15%` / `+25%` walk credit toward active Tech Research |
| 14 | `relic_scout_cloak` | `wandering_bonus_pct` | `+25%` / `+50%` resources & Coins from Wandering Spawns |
| 15 | `relic_copper_kettle` | `backpack_cap_bonus` | `+75` / `+125` total Backpack Capacity |
| 16 | `relic_pewter_tankard` | `granary_coins_bonus` | `+2` / `+4` Coins on Granary Food deposits |
| 17 | `relic_delft_blue_vase` | `passive_collect_pct` | `+15%` / `+25%` output collecting own Mill / School / Pier |
| 18 | `relic_ancient_hourglass` | `autopilot_yield_pct` | Pocket Autopilot yield `60% → 75%` / `85%` |
| 19 | `relic_mossy_stone_sundial` | `node_cooldown_mins` | `-60m` / `-120m` fixed node harvest cooldown (`6h → 5h / 4h`) |
| 20 | `relic_cyan_crystal_prism` | `autopilot_era_bonus` | `+2` / `+4` Era per Autopilot sweep with actions |
| 21 | `relic_emerald_signet_ring` | `courier_fee_pct` | Shared-structure Courier Fee `25% → 35%` / `40%` |
| 22 | `relic_bronze_skeleton_key` | `cache_bonus_pct` | `+25%` / `+50%` resources from `resource_cache` chests |
| 23 | `relic_amber_pendant_necklace` | `npc_market_bonus_coins` | `+2` / `+4` Coins on NPC sells & `-2` / `-3` Coins off NPC buys |
| 24 | `relic_viking_horn` | `calamity_coins_bonus` | `+10` / `+20` Coins fixing Calamities |
| 25 | `relic_bronze_bell` | `calamity_era_bonus` | `+10` / `+20` Era fixing Calamities |
| 26 | `relic_carved_oak_shield` | `wood_chop_bonus` | `+1` / `+2` Wood on `tree_oak` & `tree_pine` |
| 27 | `relic_iron_gauntlet` | `stone_mine_bonus` | `+1` / `+2` Stone on `rock_boulder` & `rock_quarry` |
| 28 | `relic_obsidian_arrowhead` | `contract_coins_bonus` | `+8` / `+15` Coins claiming Daily Contracts |
| 29 | `relic_polder_windmill_crest` | `build_era_pct` | `+20%` / `+35%` Era on blueprint / upgrade contributions |
| 30 | `relic_monk_rosary` | `steward_aura_pct` | `+10%` / `+15%` extra Steward harvest bonus |
| 31 | `relic_golden_river_chalice` | `fishing_bonus` | `+2` / `+3` Food on `food_fish` (+improved Golden Koi odds) |

### Frontier-Triggered Dynamic Map Expansion
* **Frontier Rim (`hexes.is_frontier`)**: Any loaded H3 Res 10 hex whose `GridDisk(cell, 3)` (~350–400 m rim) contains at least one missing neighbor outside the loaded grid is flagged `is_frontier = TRUE`.
* **Expansion Trigger**: Completing (`under_construction` → `active`) a **Watchtower** or **Outpost** on an `is_frontier` hex computes the average `(dLat, dLon)` vector pointing toward missing neighbors and queues a ~2×2 km sector import (`±0.009°` lat, `±0.0145°` lon) in `map_expansion_jobs` while emitting `FrontierChartingStarted` (skipping if an overlapping pending/running job already exists).
* **Background Worker (`expansion-worker`)**: Polls under PostgreSQL advisory lock (`pg_try_advisory_lock`), clips the new sector from cached `zuid-holland-latest.osm.pbf`, appends non-existing H3 hexes and findings, widens `regions` bounds with `LEAST`/`GREATEST`, renders storybook cel-art XYZ tiles (`z=11..17`) + merges `places.geojson`, recomputes `is_frontier` flags, awards **`+50 Era Score`** to the triggering structure's contributors, and emits `FrontierExpanded`.

### Coins, Supermarkets (`market`), Treasury & P2P Trade
* **Currency (`players.coins`) & Single-Row Tuning (`economy_config`)**:
  * Every player starts with **`100 Coins`** (logged to `coin_ledger` as `'seed'`).
  * Economy knobs live in the single-row `economy_config` table (`id = 1`): `market_tax_pct = 0.10`, `market_charter_wood = 50`, `market_charter_stone = 40`, `market_charter_coins = 50`, `expedition_coin_reward = 5`, `rare_relic_coin_reward = 15`, `caravan_coin_reward = 10`, `npc_sell_rate = 8` (per 10 units), `npc_buy_rate = 15` (per 10 units), `npc_daily_till_cap = 60`, `listing_ttl_hours = 72`.
  * All coin flows are recorded in `coin_ledger` (`'seed'`, `'expedition'`, `'granary_deposit'`, `'rare_relic'`, `'coop_caravan'`, `'market_charter'`, `'p2p_buy'`, `'p2p_sell'`, `'market_tax'`, `'npc_buy'`, `'npc_sell'`).
* **Throttled Coin Minting (No "Daily Limit Reached" Errors)**:
  * **2 km Expedition**: **`+5 Coins`** (`expedition_coin_reward`) per unlocked milestone alongside Science & Era.
  * **Granary Deposit (per 20 Food)**: Soft daily UTC taper tracked in `daily_coin_mint` (`5 -> 3 -> 1 -> 0` Coins per 20-Food chunk). Once exhausted, deposits still succeed and award full Era Score & Stewardship with diegetic flavor text (*"The Granary is well-stocked today—extra Food still earns Era & Stewardship"*).
  * **Rare Relic First Discovery**: **`+15 Coins`** (`rare_relic_coin_reward`) when claiming an exclusive `rare_relic`.
  * **Co-op Caravan / Completed Structure**: **`+10 Coins`** (`caravan_coin_reward`) awarded to each contributor when a co-op structure transitions to `active`.
* **Market Structure (`kind = 'market'`) Placement & Charter**:
  * Requires connected player territory, non-water hex, **`GridDisk(h3, 2)` containing at least one eligible OSM `shop` hex** (`hexes.is_commercial = TRUE`, matching curated `COMMERCIAL_SHOPS`: `supermarket`, `convenience`, `mall`, `department_store`, `bakery`, `greengrocer`, `butcher`, `chemist`, `clothes`, `books`, `general` — excluding `building=commercial/retail`, `landuse=commercial/retail`, and `amenity=marketplace`), and **`GridDisk(h3, 3)` containing no existing `market` (`under_construction` or `active`)**.
  * Deducts the charter up front (**`50 Wood, 40 Stone, 50 Coins`**, logged as `'market_charter'`) and activates immediately (`vision_radius = 2`, `build_radius = 4`, `+25 Era Score`, founder recorded as initial Steward).
* **P2P Listings & Steward Tax (`k <= 1` proximity to active `market`)**:
  * Sellers escrow `wood`, `stone`, or `food` for **`72h`** (`listing_ttl_hours`). Buyers pay `price_coins`; **`tax = max(1, floor(price_coins * market_tax_pct))`** routes to `structures.tax_coins_pending`, seller receives `price_coins - tax`, and buyer receives the escrowed resource.
  * The Market's current **Steward** collects accumulated `tax_coins_pending` into `players.coins` via `collect-tax`.
  * A periodic background expiry worker marks listings `'expired'` after `expires_at` and refunds escrowed resources to sellers.
* **Town Vendor (NPC, `k <= 1` proximity)**:
  * **Buy full batches of 10 units** of `wood`, `stone`, or `food` for **`15 Coins` per batch**, clamped to the buyer's affordable batch count (spread burns coins from the economy). Batch multiplication, costs, payouts, and resulting balances are checked for overflow; unreasonable numeric inputs return `400 invalid_trade_size` without changes.
  * **Sell full batches of 10 units** for **`8 Coins` per batch**, clamped to complete inventory batches and the player's remaining **`npc_daily_till_cap` (`60 Coins/day`)** in `daily_coin_mint` (`source = 'npc_sell'`). When empty, returns `200 OK` with diegetic copy (*"The merchant's till is empty—more carts arrive at dawn"*).
* **Market Revival Phase 1 (`v0.25.0` — Boosts, Daily Specials & Shared Faction Board)**:
  * **Market Boosts (Potions & Scrolls, `player_market_boosts`)**: Purchased with Coins while standing within `k <= 1` of an active Market (`15%` Steward tax cut into `tax_coins_pending`). Max **2 different boosts active** at once; daily buy cap **`2`/day at Lv.1** and **`3`/day at Lv.2+** (resets `06:00 CET`). Lv.2 *Guild Exchange* grants **`-10%` cost**; Lv.3 *World Exchange* grants **`-20%` cost & `+25%` duration**:
    * **Wayfarer's Boots** (`wayfarers_boots`, Lv.1, `25c`, `2h`): `+25%` credited walk distance.
    * **Lucky Angler's Bait** (`lucky_bait`, Lv.1, `20c`, `6h`): `+2` Food per fish catch + doubled Golden Koi odds (`7% → 14%`).
    * **Harvester's Tonic** (`harvesters_tonic`, Lv.1, `30c`, `2h`): `+35%` natural node harvest yield.
    * **Scholar's Lantern** (`scholars_lantern`, Lv.2, `35c`, `3h`): `+50%` Science on `civic_study` & first-hex discoveries.
    * **Courier's Satchel** (`couriers_satchel`, Lv.2, `20c`, `4h`): `+150` temporary Backpack capacity + `+10%` Autopilot yield (`60% → 70%`).
    * **Herald's Compass** (`heralds_compass`, Lv.3, `25c`, `2h`): `+30%` Coins & Era on 3-Beacon Trails & Wandering Spawns.
    * **Mystery Draught** (`mystery_draught`, Lv.1+, `20c`): Random brew from the list above, with a luck chance of **Double Duration** or **Golden Hour** (`golden_hour`, `+25%` all yields & walk distance for `2h`).
  * **Daily Market Specials (`market_daily_claims`, rotates `06:00 CET`, unique per Market)**:
    * **Hot Demand (Lv.1+)**: 1 random resource (`food`, `wood`, or `stone`) pays **`+50%` Coins** on NPC sell (`8c → 12c` per 10) all day.
    * **Daily Bargains (1/2/3 offers by Market level)**: 1×/player/day discounted bundles (`20W/12c`, `20S/12c`, `20F/12c`, `10 Sci/35c`, `15W+15S/18c`).
    * **Lucky Mystery Crate (Lv.2+, `25c`, 1×/player/day)**: Weighted luck roll — `20W/15S/15F` bundle (45%), `12 Science` (25%), free 2h Market Boost (15%), or unowned `ancient_ruin` Relic (15%, fallback `30 Sci + 15c`).
  * **Shared Faction Market Board & Wanted Buy Orders (`market_buy_orders`)**: All active faction Markets share one P2P order book — players can buy or cancel active listings and fulfill or cancel Wanted Buy Orders (`72h` Coin-escrow TTL, `food`/`wood`/`stone`) from **any** active faction Market (`k <= 1`). Tax credits to the executing Market's Steward. Remote Browse in Town Hub is open to all players (`Banking` retains its NPC till & tax perks).

---

## 9. Progression & Scoring Reference

| Action | Resource Gain / Cost | Era Score |
| :--- | :--- | :---: |
| First player in world to discover a hex | `+2 Science` per hex | **`+5`** per hex |
| **500m Supply Cart** milestone | `+5 Food, +5 Wood, +3 Stone` | **`+5`** |
| **2 km Expedition** milestone | `+10 Science, +5 Coins` | **`+20`** |
| **Harvest Resource Node** (6h cooldown, ~1 in 9 hexes) | Node yield (`+20%` rounded up if Steward covers hex) | **`+2`** (`+1..+8` fishing) |
| **Harvest Polder Farm Silo** (`k <= 1`, `farmland`) | Up to `120 Food` (`2.0/hr` passive, `+20%` if covered Steward) | `0` |
| **Deposit Food to Faction Granary** (any active structure, `k <= 1`) | Feeds Citizens, clears Famine, `1.5×` Maintenance Score, soft-tapered Coins (`5→3→1→0` per 20F/day) | **`+1` per `5 Food`** (min `+1`) |
| **Well-Fed Citizen Output** (hourly tick while Granary > 0) | `+0.10 Science / Citizen / hr` (`50%` Stewards / `50%` 72h pool) | **`+0.25` / Citizen / hr** (72h pool) |
| Claim a **Resource Cache** / **Ancient Ruin** / **Rare Relic** | Finding `reward` (`+15 Coins` on `rare_relic`) | **`+10`** |
| Place a structure blueprint | `0` (blueprint only) | `0` |
| Charter a **Market** (`k <= 2` commercial, `k > 3` spacing) | `-50 Wood, -40 Stone, -50 Coins` (activates immediately) | **`+25`** |
| Contribute resources to structure | Deducts clamped `(Food / Wood / Stone)` | `0` |
| Complete a co-op structure (or Home Hut) | `+10 Coins` per contributor on co-op completion | **`+25`** |
| Expand World Frontier (complete Watchtower/Outpost on `is_frontier`) | Unlocks ~2×2 km OSM sector + cel-art tiles | **`+50`** |

### Era Goals & One-Time Rewards
Era Score remains cumulative and all existing score sources are unchanged. Current era and next-goal progress are derived from score on the server across **7 Settlement Eras** and shown in the collapsible HUD using `hud_era`:

| Era | Era Score | One-time account reward |
| :--- | :--- | :--- |
| **I — Settler** | `0–99` | Existing starting kit |
| **II — Pioneer** | `100–299` | `+10 Science, +10 Wood, +10 Stone` |
| **III — Founder** | `300–999` | `+25 Science, +20 Food, +20 Wood, +20 Stone` |
| **IV — Governor** | `1,000–2,499` | `+50 Science, +30 Coins` |
| **V — Sovereign** | `2,500–4,999` | `+100 Science, +50 Coins` |
| **VI — Luminary** | `5,000–9,999` | `+150 Science, +80 Coins` |
| **VII — Eternal** | `10,000–19,999` | `+250 Science, +120 Coins` |
| **VIII — Starlight** | `20,000–39,999` | `+350 Science, +180 Coins` |
| **IX — Mythic** | `40,000–74,999` | `+500 Science, +250 Coins` |
| **X — Celestial** | `75,000–99,999` | `+750 Science, +400 Coins` |
| **XI+ — Endless Ascension** (`Celestial II`, `III`, ...) | `100,000+` (`+25,000` per tier) | `+250 Science, +150 Coins` per tier |

Crossing a threshold grants every newly reached reward exactly once, including when one action jumps multiple eras. Rewards do not add Era Score. Claim marks are permanent account state: **Account Reset sets Era Score to `0` and HUD progress returns to Settler, but does not clear previously claimed Era reward marks**, preventing reward farming. Existing accounts at or above a threshold receive any unclaimed reward on login or the next score-awarding write; read-only bootstrap never grants rewards. First-session guidance uses the existing **Build Home** banner, **QuickFieldAction** pill for nearby claim/harvest actions, and structure action sheets: place Home, claim/harvest, then contribute to a co-op structure and read its remaining needs.

### Era Tech Tree (Iteration 10 — Per-Player, Eras I–VII)
New players begin with **`Home Hut`** and **`Watchtower`** unlocked. All other structures (`Polder Farm`, `Outpost`, `Market`, `Monument`) and passive progression bonuses unlock by researching technologies in the per-player **Tech Tree** (`player_techs`, `GET /api/v1/tech`, `POST /api/v1/tech/{id}/research`).

* **Grandfathering & Co-op Rule**: Existing active structures remain fully usable (never deleted or locked). Placing a **new** gated structure requires the builder to hold its unlocking tech (`403 tech_required` otherwise), while **contributing** resources to any teammate's blueprint stays open to everyone so specialists remain valuable.
* **Era I — Settler (`0+ Era`)**:
  * **Agriculture** (`40 Sci`): Unlocks **Polder Farm** blueprint + `+15%` Food node harvests.
  * **Scouting** (`40 Sci`): `+10%` Supply Cart distance credit + `+5 Coins` bonus on completed 3-Beacon Trails.
  * **Masonry** (`60 Sci`): Unlocks **Outpost** blueprint + `+15%` Stone node harvests.
* **Era II — Classical (`100+ Era`)**:
  * **Currency & Guilds** (`100 Sci, 20 Coins`, req: `Masonry`): Unlocks **Market** charter + prepares P2P Relic trading.
  * **Cartography** (`120 Sci`, req: `Scouting`): `+1` personal fog-clearing radius (`k = 1 → k = 2`, stacks with Relic).
  * **Irrigation** (`100 Sci`, req: `Agriculture`): Raises Polder Farm silo cap `120 → 180` Food & `+25%` production rate (`2.5 F/hr`).
* **Era III — Medieval (`300+ Era`)**:
  * **Grand Architecture** (`220 Sci`, req: `Masonry`): Unlocks **Monument** blueprint + Steward harvest bonus `20% → 25%`.
  * **Harvest Festivals** (`200 Sci`, req: `Irrigation`): Unlocks future Granary feast sink (`+10%` Food harvests immediately).
  * **Banking** (`250 Sci, 40 Coins`, req: `Currency & Guilds`): Raises NPC daily till cap `60 → 100 Coins` & Steward Market tax `10% → 15%`.
* **Era IV — Governor (`1,000+ Era`)**:
  * **Antiquities** (`400 Sci, 50 Coins`, req: `Grand Architecture`): Prepares Relic synthesis; `+15%` Science from `civic_study` nodes.
  * **Royal Roads** (`450 Sci`, req: `Cartography`): `+1.0 m/s` cycling credit cap (`7.0 → 8.0 m/s`, stacks with Relic).
  * **Golden Age** *(Repeatable)* (`500 Sci, 100 Food`, req: `Antiquities` or `Royal Roads`): Activates 48h personal **`+30%` Era / Harvest / Coin** boost.
* **Era V — Sovereign (`2,500+ Era`)**:
  * **Steam & Workshops** (`600 Sci, 60 Coins`, req: `Irrigation` + `Masonry`): `+15%` Wood & Stone node harvests (prepares `Workshop` line).
  * **Railways** (`700 Sci, 80 Coins`, req: `Royal Roads`): `+1.0 m/s` cycling cap & `+15%` Supply Cart distance credit (prepares Outpost Supply Lines).
  * **Urban Planning** (`650 Sci, 60 Coins`, req: `Grand Architecture`): `+25%` Citizen/harvest mastery (prepares `Home Lv.5 Manor`).
* **Era VI — Luminary (`5,000+ Era`)**:
  * **Telegraph & Exchange** (`1,000 Sci, 100 Coins`, req: `Banking` + `Railways`): `+20` NPC daily till cap & `+10%` trade mastery.
  * **Electric Mobility** (`1,100 Sci, 100 Coins`, req: `Railways`): `+10%` distance credit (prepares commuter credit & auto-harvest aura).
  * **Research University** (`1,200 Sci, 120 Coins`, req: `Antiquities` + `Urban Planning`): `+25%` `civic_study` Science (prepares `Academy` line).
  * **Regional Radar** (`1,000 Sci, 80 Coins`, req: `Cartography` + `Telegraph`): Extends personal Shroud memory `+72h` (`72h → 144h`).
* **Era VII — Eternal (`10,000+ Era`)**:
  * **Orbital Cartography** (`1,800 Sci, 150 Coins`, req: `Regional Radar`): `+24h` Shroud memory (prepares Satellite Scan).
  * **Arcology & Smart Grid** (`2,000 Sci, 200 Coins`, req: `Urban Planning` + `Research University`): `+20%` Farm rate (prepares `Home Lv.6 Arcology`).
  * **Horizon Spire** (`2,500 Sci, 250 Coins`, req: `Orbital Cartography` + `Arcology & Smart Grid`): Unlocks endgame Victory Wonder planning.
  * **Future Tech** *(Repeatable)* (`800 Sci, 150 Food, 50 Coins`, req: `Arcology & Smart Grid`): `+50 Era`, permanent `+1%` harvest mastery per rank (cap `+25%`), + triggers 48h **Golden Age**.
* **Era VIII — Starlight (`20,000+ Era`, `60 km` mandatory walk each)**:
  * **Master Forester** (`2,800 Sci, 250 Coins`, req: `Steam & Workshops`): `+25%` natural Wood/Food node yields & `+1` daily Market Boost cap.
  * **Master Architect** (`2,800 Sci, 250 Coins`, req: `Arcology & Smart Grid`): `+2` Housing Pop per Lv.3+ structure & `-15%` upgrade resource costs.
* **Era IX — Mythic (`40,000+ Era`, `80 km` mandatory walk each)**:
  * **Master Alchemist** (`3,600 Sci, 350 Coins`, req: `Research University`): `+30%` Market Boost duration & `+25%` Science from Academies & `civic_study`.
  * **Grand Navigator** (`3,600 Sci, 350 Coins`, req: `Electric Mobility`): `+20%` walk distance credit & `+25%` Trail/Wandering Spawn rewards.
* **Era X — Celestial (`75,000+ Era`, `100 km` mandatory walk each)**:
  * **Astral Cartography** (`5,000 Sci, 500 Coins`, req: `Orbital Cartography`): `+72h` Shroud memory & `+1` bonus active fog radius.
  * **Celestial Crown** (`6,000 Sci, 600 Coins`, req: `Horizon Spire` + `Grand Navigator`): Permanent `+20%` Era & Coin multiplier.
* Each non-repeatable tech grants **`+15 Era Score`** (`+50` for `Future Tech`) and logs coin costs to `coin_ledger` (`'tech_research'`). Account Reset clears `player_techs`, `golden_age_expires_at`, and `future_tech_rank`.

### Coal (`coal`) & Per-User Electricity Grid (Option A — `v0.26.0` / `v0.26.1`)
* **Coal Resource (`coal`) & Era/Tech Gating**: Physical resource stored in player **Backpack** and **Warehouse** lockers and tradeable on the **Shared Faction Market Board**, **Wanted Buy Orders**, and **Town Vendor**. Coal (`ore_coal` nodes, HUD chip, Warehouse row, and Market trade options) unlocks at **Era V (`Sovereign`) or `steam_workshops` tech** (or whenever the player already holds `coal > 0`). Harvested from weekly rotating **`ore_coal`** nodes (`5 Coal`, `urban` biomes, `dwarf` `+1` bonus). Coal is excluded from random daily `Hot Demand` specials so early-Era players never see locked demand.
* **Power Requirement (Lv.3+ Only)**: **Lv.1 & Lv.2** structures require **`0 ⚡`**. **Lv.3+** electricity-driven structures draw **`5–12 ⚡`** each from their **major owner's** personal grid:
  * `farm` Lv.3: `6 ⚡` • `workshop` Lv.3: `10 ⚡` • `academy` Lv.3: `8 ⚡` • `harbor` Lv.3: `6 ⚡`
  * `market` Lv.3: `6 ⚡` • `watchtower` Lv.3: `5 ⚡` • `outpost` Lv.3: `8 ⚡` • `monument` Lv.3: `12 ⚡`
* **Option A Allocation (Connected Territory + Nearest-First)**: Power flows along the owner's connected territory chain. Lv.3+ structures are sorted closest-to-furthest from the owner's active generating Power Plants (tie-break: highest level, then oldest). Surplus stays **Powered**; only furthest excess buildings pause passive output with an **Unpowered `⚡`** badge (`409 structure_unpowered`, no decay).
* **New `power_plant` Structure Line** (unlocked by `steam_workshops`, cost `55 Wood, 45 Stone`, `k=2` vision, `k=5` reach; calamities: *Lightning Gremlins* & *Boiler Jam*):
  * **Lv.1 Wood-Fired Boiler**: **`+15 ⚡`** while fueled (`1 Wood = 1h`, `120 Wood` hopper).
  * **Lv.2 Coal Power Station** (`electric_mobility`): **`+35 ⚡`** while fueled (`1 Coal = 3h`, `120 Coal` hopper; Wood emergency fallback at `2 Wood = 1h`).
  * **Lv.3 Solar Array + Battery Bank** (`arcology_grid`): Clean fuel-free power following **real `Europe/Amsterdam` day/night** (`+60 ⚡` peak `09:00–17:59`, `0.45×` shoulder `07:00–08:59` & `18:00–20:59`, `0 ⚡` night `21:00–06:59`) charging a personal **Battery Bank (`240 ⚡·h`)** to carry buildings overnight.
  * **Lv.4 Starlight Core** (`master_architect`): Clean **`+120 ⚡`** 24/7 output + `400 ⚡·h` Battery capacity.

### Away Rules (Unchanged)
The current rules remain: explored hexes shroud after **72 hours** without vision coverage; Famine keeps its **48-hour grace** before structure decay; and the daily sweep applies **50% share regression after 30 days inactivity**. This iteration only clarifies existing warning/help copy; it does not change durations, grace, decay, or share calculations.

### Daily Pull, Streaks & Co-Op Engagement (Iteration 8)
To keep familiar neighborhoods fresh between major expansions (tuned for ~10 co-op testers):

* **Timed Wandering Spawns (`wandering_spawns`)**: Up to **15 active spawns** rotate across non-water, non-occupied **public-path hexes** (`hexes.has_public_path = TRUE`, prioritizing hexes visited within the last 7 days, then older discoveries, then frontier) with a **5-hour TTL**. Mix of classic and luck-rolled fairy-tale events (Common / *Lucky!* / *Jackpot!* tiers):
  * **Stranded Merchant Cart (`merchant_cart`)**: `+15 Coins, +5 Food, +5 Era`.
  * **Storm Driftwood (`storm_driftwood`)**: `+18 Wood, +10 Stone, +5 Era`.
  * **Wandering Scholar (`wandering_scholar`)**: `+8 Science, +6 Coins, +6 Era`.
  * **Lucky Leprechaun (`lucky_leprechaun`)**: Luck roll — Common `+15c/+2 Sci/+6 Era`, *Lucky!* `+30c/+5 Sci/+10 Era`, *Jackpot!* `+50c/+10 Sci/+15 Era`.
  * **Golden Goose (`golden_goose`)**: Luck roll — Common `+12F/+12c/+6 Era`, *Lucky!* `+22F/+26c/+10 Era`, *Jackpot!* `+35F/+45c/+15 Era`.
  * **Lost Supply Caravan (`lost_caravan`)**: Luck roll — Common `+15W/+12S/+10F/+10c/+6 Era`, *Lucky!* `+25W/+20S/+18F/+4 Sci/+18c/+10 Era`, *Jackpot!* `+40W/+35S/+25F/+8 Sci/+30c/+15 Era`.
  * **Mysterious Peddler (`mysterious_peddler`)**: Luck roll — Common `+8 Sci/+10c/+6 Era`, *Lucky!* `+16 Sci/+20c/+10 Era`, *Jackpot!* `+28 Sci/+35c/+15 Era`.
  * Per-player claimable within **`k <= 1`** on an **active-visible** cell with a fresh verified location (`POST /api/v1/wandering/{id}/claim`). Shown on the map only when active for the viewer (strict-fog safe).
* **Daily Contracts (`daily_contracts`)**: **3 deterministic mini-goals per UTC day**:
  1. Walk **`3,000 m`** (`walk_meters`) → `+15 Coins, +8 Wood, +10 Era`.
  2. Harvest **`2` resource nodes** (`harvest_nodes`) → `+10 Coins, +6 Food, +5 Era`.
  3. Rotating 3rd goal (`deposit_food` `15`, `claim_wandering` `1`, or `contribute_structure` `1`) → `+12 Coins, +4 Science, +8 Era`.
* **Walk Streaks**: Credited daily walking increments `streak_days` (`+10%` yield bonus per consecutive day, capped at **`+50%`** on fixed node harvests & Supply Cart rewards). **1 free rain-day grace per ISO week** lets players miss a single day without resetting their streak.
* **Weekly Faction Projects (`faction_weekly_projects`)**: One shared 7-day co-op goal per ISO week (`200 Wood, 120 Stone, 150 Food, 10,000 m walked`). Walking contributes automatically; players with a Home Hut can deposit resources directly (`POST /api/v1/faction/project/contribute`). Completion unlocks a **7-day `+25%` Faction Harvest Buff** and pays **`+25 Coins, +30 Era Score`** to every contributor once.
* **Town Chronicle & Faction Leaderboards (`GET /api/v1/social/hub`)**: A 4-tab Hub drawer (**Daily**, **Co-op**, **Chronicle**, **Ranks**) surfacing a readable, strict-fog-safe live event feed and 4 friendly rankings (*Era Score*, *Walked km*, *Relics Collected*, *Structures Stewards*).

### Active Route Play & World Tension (Phase 3 — Iteration 9)
* **Public-Path Classification (`hexes.has_public_path`)**: Marks H3 Res 10 hexes intersected by publicly accessible walkable/cyclable OSM ways (`highway` in `footway`, `pedestrian`, `path`, `cycleway`, `living_street`, `residential`, `unclassified`, `tertiary`, `secondary`, `service`). Excludes ways with `access` in `{private, no, customers, military, restricted}`, `foot` in `{no, private}`, `service` in `{driveway, parking_aisle, emergency_access}`, `indoor=yes`, and motor-only highways (`motorway`, `trunk`, `primary`, etc.).
* **3-Beacon Expedition Trails (`expedition_trails`)**: Opt-in sequential walking loop started from the **Town Hub** (`POST /api/v1/trails/start`) with a **90-minute TTL**.
  * **Real OSM Road & Path Graph (`public_path_nodes` / `public_path_edges`)**: Built from the same public walkable/cyclable OSM ways as `has_public_path` (contracting degree-2 chains into junction-to-junction edges with full polyline `coords` and Haversine `length_m`, updated on backfill and frontier expansion). Two sides of a canal are connected **only** when a real OSM bridge/crossing way joins them.
  * **Curved Dijkstra Loop Selection**: Snaps the anchor to the nearest graph node within `200m` of the player's verified location and picks 3 road-snapped waypoints forming a clockwise or counter-clockwise loop using Dijkstra with a **`2.5×` retracing penalty** on previously used edges targeting **`>= 3 km` total walking distance** (Beacon 1 at `900–1,400m`; Beacon 2 at `1,000–1,500m`, turning `±40°–95°`; Beacon 3 at `900–1,400m`, turning `±95°–160°` same side to finish ~`400–700m` from Start; relaxed fallback only if the local road graph is smaller). Route selection is **randomized per start** (rotated preferred bearing, shuffled CW/CCW direction, and random pick among top valid loops) so starting again from the same hex produces varied routes. Prefers park/forest/farmland hexes when loop geometry is comparable.
  * **Street-Following Polyline (`route_points`)**: Concatenates the exact OSM edge `coords` (`anchor -> B1 -> B2 -> B3`) and persists them in `expedition_trails.route_points` so the client draws the high-contrast trail (dark casing + vivid cyan dashed line) directly along real streets, bike paths, park trails, and bridges. Falls back to H3 hex-center BFS only if the `public_path_nodes` table is completely empty (synthetic test DBs).
  * **Exact-Hex Claim & Completion Modal**: Walking onto the **exact beacon hex (`k == 0`)** auto-advances to the next; finishing all 3 awards a **Trail Chest** (`+20 Coins, +12 Science, +10 Food, +10 Wood, +10 Stone, +20 Era Score`) with a cozy completion reward modal and step-dot progress pill on the map.
* **PvE Polder Storms (`polder_storms`)**: Every **72 hours** per faction (when no active storm exists), a Polder Storm strikes a random active `watchtower` or `farm` (**24-hour TTL**). Visible strictly on active cells. The first player to walk within **`k <= 1`** and clear it (`POST /api/v1/storms/{id}/resolve`) earns **`+20 Coins, +15 Era Score`**, and **`+15` Stewardship equity** (`granary_food_fed`).

---

### Market Revival, Festivals, Relic Synthesis, Faction Wonders & Hall of Fame *(Iteration 12)*
* **P2P Relic Trading** (`currency_guilds` tech): Sellers can list unconsumed `ancient_ruin` Relics on active Markets (`resource = 'relic'`, escrowed via `finding_claims.consumed_for = 'market_escrow'`). On purchase, `finding_claims` transfers atomically to the buyer (`409 already_owned_relic` if the buyer already owns that landmark), with normal Steward tax routed to `tax_coins_pending`. Cancelling, expiring, or removing a Market releases the escrowed Relic back to the seller.
* **Remote Market Browse (`GET /api/v1/markets/browse`)** (`banking` tech): Inspect active listings across all faction Markets from the **Town Hub** before walking to buy.
* **Harvest Festivals (`POST /api/v1/faction/festival`)** (`harvest_festivals` tech): Spend **`150 Food`** from `factions.granary_food` (requires at least one active Outpost or Monument) to launch a 24-hour faction-wide **`+25%` Era & Coin** festival (`+30 Era` to host).
* **Antiquities Relic Synthesis (`POST /api/v1/tech/synthesize-relic`)** (`antiquities` tech): Spend **`150 Science + 30 Coins`** on a 7-day cooldown (`last_relic_synth_at`) to forge 1 fresh unconsumed `ancient_ruin` Relic (`+15 Era`).
* **Faction Wonders & Public Hall of Fame (`GET /api/v1/wonders`, `POST /api/v1/wonders/{slug}/contribute`, public `GET /api/v1/hall-of-fame`)**:
  * **The Great Windmill** (`great_windmill`): `500W / 350S / 400F / 200 Sci / 100c` — permanent `+20%` Farm & Workshop output aura.
  * **The Grand Observatory** (`grand_observatory`): `450W / 500S / 250F / 600 Sci / 180c` — permanent `+15%` Science & expanded horizon aura.
  * **The Horizon Spire** (`horizon_spire`): `900W / 900S / 600F / 1,000 Sci / 350c` — Realm Victory crowning the Hall of Fame.
  * Contributing awards `+1 Era` per `10` units (min `+1`); completing any Wonder awards **`+100 Era + 50 Coins`** to every contributor and displays it in the public **Hall of Fame** on `civ.yurick.nl`.

## 10. Map Visual Language (Android UI)

The Android client renders **authenticated, server-side fog-masked storybook cel-art PNG raster tiles** (`GET /api/v1/tiles/{z}/{x}/{y}.png`) and active-filtered place labels (`GET /api/v1/tiles/places.geojson`) over a neutral `#D8D2C4` backdrop. Public `/tiles/*` routes stay removed (`404`). Every non-active pixel is overwritten server-side with opaque `#D8D2C4` fog before transmission. Existing 256×256 gameplay sprites, 512×512 fog canvas, and 384×384 fog wisps are reused; no new art is required.

| Map Layer | Visual Color / Style | Meaning |
| :--- | :--- | :--- |
| **Neutral backdrop** | Fixed `CanvasPrimed` / `#D8D2C4` neutral canvas | Unknown area only; never derived from region bounds or hidden terrain |
| **Storybook cel-art base tiles (`overworld-base`)** | Authenticated `z=11..17` PNGs (`raster-saturation: -0.15`, `raster-brightness-max: 0.96`), server-masked to `#D8D2C4` outside active hexes | Explored storybook cel-art roads, canals, houses, greenery & landmarks strictly inside active vision |
| **Place labels (`places-label`)** | Authenticated `places.geojson` filtered to active H3 cells | Visible town/neighborhood labels rendered below opaque fog |
| **Fog and shroud** | Authenticated H3 boundaries with `fog_canvas` and `fog_wisps` at **100% opacity** | Unexplored and expired hexes hide every underlying detail; translucency never reveals old data |
| **Harvest overlays** | Existing `res_*` sprites and parchment pedestals | Fixed nodes on active hexes only, hidden during cooldown |
| **In-Range / Current Hex Outline** | Dark `#4A3E2D` casing beneath `#FFE066` / `#FFB300` gold lines | Server-authorized interaction ring and occupied hex |
| **Frontier Edge Outline** | `#26A69A` dashed line | Active frontier edge only |
| **Findings & First Discoverer Plaques** | Existing category pins, halos, and faded claimed-relic plaques | Active-cell findings/relics only |
| **Player Territory** | Warm gold boundary, orphan rings, and placement previews | Clipped strictly to active-visible hexes inside connected visible structures' build discs (never crossing fogged cells); hidden when Home is fogged |
| **Structures** | Existing `struct_*` sprites, halos, labels, and floating `#FFF8E7`/`#E6A817` resource badge when output is ready | Active-cell structures only; hidden cached structures are removed. Active `farm`, `workshop`, `academy`, and `harbor` buildings show a small floating `hud_food`/`hud_wood`/`hud_science`/`hud_coin` badge when output is ready to collect; their sheet Collect button previews the exact ready amount or disables with `"Nothing to collect"`. |
| **Nearby Teammate** | `player_ally` pawn and username | Fresh nearby players on active hexes only |
| **You + Compass** | Existing blue beacon and golden heading arrow | Own live GPS marker; cosmetic only |
* **Home Hut Protection & Anti-Couch-Farming Buffer**: Personal **Home Huts (`hut`)** cannot be demolished or sold — they may only be **relocated** (`POST /api/v1/structures/{id}/relocate`). No non-Home structure may be built or relocated within **`k <= 1`** of any Home Hut (`400 too_close_to_home`) so passive income requires walking outdoors (multiple Home Huts may still share a hex, and existing structures remain untouched).
* **Map Controls & HUD** | Top-bar GPS status dot (Green = verified, Amber = re-anchoring, Red = GPS lost/error), clickable Era/Tech status pill (Tech FAB removed from map), collapsible HUD, Relic Vault, Granary, in-game Field Guide (`ⓘ`), pre-build/pre-upgrade perk previews, action sheets, and Market sheet | Replaces disruptive GPS warning toast banners and declutters the map screen. |
| **Audio & Notification Cues** | Cozy diegetic `.wav` chimes (`sfx_wood_chop`, `sfx_water_splash`, `sfx_stone_clink`, `sfx_food_harvest`, `sfx_science_chime`, `sfx_treasure_sparkle`, `sfx_milestone_fanfare`) with Volume slider, flying resource sprite VFX, + v2 alert channel with sound & double-pulse vibration | Plays once when a ready node/finding/structure enters `k <= 1` reach (max 1 cue per heartbeat) and on manual Harvest/Claim/Collect (with floating resource icon toward HUD). One-time fairy-tale Privacy & Street Safety scroll displays on new app version install. |

Fog-only hex JSON contains exactly `h3_index`, `boundary`, and `visibility`. Active hexes alone may include terrain type/color, center, and permitted gameplay fields. Bootstrap replaces the whole cached hex map. A location update replaces the whole hex object; an active-to-shrouded transition immediately removes terrain, findings, structures, claimed relics, nearby players, territory previews, and selected details. Bootstrap refreshes on resume and every 60 seconds while the map is visible. No map-detail disk cache survives logout or account/server changes.

---

## 11. Planned Roadmap (Not Yet Implemented)

See [docs/TODO.md](TODO.md) for upcoming tasks.

### 8 Evolving Structure Lines (Master Design)
1. **Home** (`hut`): Settler's Hut → Homestead → Stone Lodge → Castle/Citadel → **Grand Manor (Lv.5)** → **Eco-Arcology (Lv.6)**.
2. **Agriculture** (`farm`): Polder Farm → **Windmill Estate (Lv.2)** → Greenhouse Complex → Hydroponic Spire.
3. **Industry** (`workshop`): **Lumber Mill / Quarry (Lv.1)** → Artisan Workshop → Steam Factory → Solar Fab.
4. **Knowledge** (`academy`): **Village School / Chapel (Lv.1)** → Abbey / Library → University → Research Institute.
5. **Commerce** (`market`): Village Market → Guild Exchange (P2P Relics) → Trade Depot → World Exchange.
6. **Frontier & Transit** (`watchtower` / `outpost`): Watchtower/Outpost → Stone Keep / Walled Burgh → Rail Station → Radar Tower.
7. **Canal & Water** (`harbor`): **Canal Dock (Lv.1)** → Canal Tollhouse / Lock → Pumping Station → Hydro Grid.
8. **Civic & Wonders** (`monument`): Town Monument → **Cathedral / Civic Hall (Lv.2)** → World Wonders (Great Windmill / Observatory) → Horizon Spire Victory.

## 13. Evolving Kin Avatars & Subtle Perks (Iteration 13)

Players pick one of **6 cozy fairy-tale Kin** that visually evolve across 4 Era tiers (`24` distinct storybook cel-art sprites shared by `player_self` and `player_ally` map markers) and grant subtle, synergistic walking, gathering, building, and trading perks. All players remain inside the shared co-op faction for now while preparing for optional future Multi-Faction splits.

| Kin | ID | Palette | Subtle Perks |
| :--- | :--- | :--- | :--- |
| **Woodland Elves** | `elf` | Emerald & Gold | **`+10%`** walk distance credit & **`+1` Wood** on tree chops (`tree_oak`, `tree_pine`) |
| **Hearth Dwarves** | `dwarf` | Terracotta & Brass | **`+1` Stone** on boulders/quarries (`rock_boulder`, `rock_quarry`) & **`-10%` Wood/Stone** on own blueprints (floor, min `1` when base `> 0`) |
| **Polder Halflings** | `halfling` | Honey & Red Cap | **`+10%` Food** on fixed food nodes & Polder Farms (ceil, min `+1`) & **`+1` Coin** on Granary deposits and NPC Market trades |
| **Riverkin** | `riverkin` | Aqua & Coral | Improved Canal Fishing odds (**Golden Koi** at roll `>= 0.85`, **Driftwood** at `>= 0.72` vs. `0.93` / `0.80`) & **`+10%` Coins** on Expedition Trails & Wandering Spawns (ceil, min `+1`) |
| **Arcankin** | `arcankin` | Indigo & Cyan | **`+15%` Science** on `civic_study` & first-hex discoveries (ceil, min `+1`) & **`-5%` Tech Tree Science cost** (floor, min `1` when base `> 0`) |
| **Vanguard Orcs** | `orc` | Crimson & Bronze | **`+15%` Era Score** (ceil, min `+1`) & **`+5` Coins** on Polder Storm resolutions, triggered Frontier Expansions, and completed Outposts |

### Visual Evolution Tiers (`avatar_tier` & `avatar_sprite_key`)
Sprite keys follow `kin_<kin>_t<1..4>` (rendered in unified storybook cel-art style with `#3E2A1A` outlines, cel sunlight, `#FFFDF4` sticker rim, and soft ground shadow):
* **Tier 1 (`t1`) — Era I–II**: Primitive / Ancient pioneer garb.
* **Tier 2 (`t2`) — Era III–IV**: Medieval / Renaissance guild attire.
* **Tier 3 (`t3`) — Era V–VI**: Industrial / Modern expedition gear.
* **Tier 4 (`t4`) — Era VII**: Future / Horizon regalia.
* **Co-Located Players**: When multiple players occupy the same H3 hex, allies fan out slightly on a small ring inside the hex (never stacking blindly) and both self/ally avatars render with subtle translucency (`0.85` opacity) so every player remains visible.

### Selection & Reset Rules
* New players pick a Kin during registration (`POST /api/v1/auth/register`, optional `kin` field).
* Existing accounts with `kin = NULL` receive a one-time free picker (`POST /api/v1/account/kin`); once chosen, changing returns `409 kin_already_chosen`.
* `players.kin` represents player identity and is preserved across `POST /api/v1/account/reset` (while `avatar_tier` returns to `t1` with Era Score `0`).

## 14. Seasonal Visual Themes (`SEASON_THEME`)

CivGeo supports purely visual, server-controlled seasonal themes driven by the `SEASON_THEME` environment variable (`""` by default, `"christmas"` during the winter holidays):
* **Non-Destructive & Instantly Reversible**: All original sprites and base map tiles (`/app/tiles`) remain untouched. Christmas variants use `xmas_`-prefixed sprite keys and a separate `SEASON_TILES_DIR` (`tiles_christmas/`). Clearing `SEASON_THEME=""` reverts tiles, sprites, falling snow, and the web landing page banner immediately without an APK update.
* **Client & Web Signaling**: `GET /api/v1/world/bootstrap` and `GET /api/v1/state` expose `season_theme` (`"christmas"` or omitted when default), and `GET /` adds a subtle snow header and holiday greeting while active.
* **Christmas Decorations**: Snow-dusted oak/pine trees with warm fairy lights & star topper, snow-capped tile-baked houses/landmarks/bushes with wreaths & warm glowing windows, festive player/co-op structures, gift-wrapped Treasure Chests (`xmas_relic_treasure_chest`), deterministic seamless snow patches across ground tiles, and a lightweight falling snow overlay on Android.

## 15. Pocket Autopilot, Total Backpack Cap, Warehouses & Shared Collection (v0.21.0)

### Pocket Autopilot
* Toggleable per player via `POST /api/v1/account/autopilot` (exposed as `Auto` pill on the map HUD and `autopilot_enabled` on `PlayerProfile`).
* When **enabled** and a movement heartbeat is **accepted** (`movement.accepted == true`), the server runs an automatic sweep inside `k <= 1` (capped at 12 actions per heartbeat):
  * Auto-harvests ready visible `resource_node` hexes at **60% yield** (`max(1, floor(v * 0.60))`).
  * Auto-claims visible `resource_cache` findings and `wandering_spawns` at **60% yield**. **Always skips `ancient_ruin` and `rare_relic` findings** so discoveries stay manual.
  * Auto-couriers ready active same-faction passive structures (`workshop`, `academy`, `harbor`) at **60%** of the collector's share (owners when ready; non-owners once `>= 50%` full / `>= 36h`).
  * Respects the player's Backpack Capacity and logs skipped actions if full.

### Total Backpack Capacity
* Shared physical capacity covering **`Food + Wood + Stone`** (never per-resource):
  * Home Hut **Lv.0 / Lv.1**: `250`
  * Home Hut **Lv.2 (Homestead)**: `350`
  * Home Hut **Lv.3 (Lodge)**: `450`
  * Home Hut **Lv.4 (Citadel)**: `600`
* **`Science`**, **`Coins`**, and **`Relics`** remain **uncapped**.
* **Soft overflow:** Distance milestones, Daily Contracts, 3-Beacon Trails, Relics, refunds, cancelled blueprints, and remote owner courier payouts soft-overflow above the cap so rewards are never lost.
* Manual node harvests (`HarvestHex`), Farm harvests (`HarvestFarm`), manual passive collections (when `0` physical fits and no Science/Coins), and Warehouse withdrawals fail with `409 backpack_full` when full.

### Per-Player Warehouses (`warehouse`)
* Era I co-op buildable structure (`Wood 40, Stone 25`, `Vision 1, Build 4`; obeys the `k > 1` Home proximity rule).
* Upgrades to **Lv.2 Grand Depot** (`masonry`, `Wood 60, Stone 45, Coins 15`, `Vision 1, Build 5`).
* Each player gets a **private per-player locker** (`warehouse_lockers`) inside every active Warehouse:
  * **Lv.1 Warehouse**: `600` total `Food + Wood + Stone` per player.
  * **Lv.2 Grand Depot**: `1,200` total `Food + Wood + Stone` per player.
* Deposit (`POST /api/v1/structures/{id}/warehouse/deposit`) and withdraw (`POST /api/v1/structures/{id}/warehouse/withdraw`) require same faction, fresh verified GPS, and `k <= 1` proximity.
* Demolish and Put-For-Sale are blocked (`409 warehouse_not_empty`) if **any** player still has items stored in that Warehouse.

### Shared Passive Collection (`workshop`, `academy`, `harbor`)
* **Who can collect & when** (passive cap is `72h`):
  * **Owner / co-builder** (`share > 0` or `builder_id == player_id`): collect anytime (`>= 1` unit ready).
  * **Non-owner** (`share == 0`, same faction): locked until **`>= 50%` full (`>= 36h`)** (`409 courier_threshold_not_met` before then).
* **Payout Split**:
  * **Sole owner collecting own structure**: `100%` (+ Steward bonus if territory connected).
  * **Shared / non-owner collection**: collector receives a **25% courier fee** (`floor(v * 0.25)`, min `1` when `v >= 2`, scaled by `0.60` when run by Autopilot); the remaining **75%** (`v - fullCourier`) is split across `structure_shares` owners proportionally by `MaintenanceScore` (rounding remainder to top owner; fallback to `builder_id`).
  * Owner deliveries credit straight to each owner's inventory (soft-overflowing backpack cap) and `coins` (`harbor_income` ledger entry).
* **Ready-to-Collect Visibility**: Structure sheets always display total accrued output, fill percentage (`Xh/72h`), and the caller's exact payout preview (`100%` sole owner, `25% + share%` co-owner, or `25%` courier / locked countdown for non-owners).

## 16. Walk-to-Research Techs, Scaffolding Upgrades, Calamities, Autopilot Alerts & Stats (v0.22.0)

### Pure Walk-to-Research Techs
* Starting a technology (`POST /api/v1/tech/{id}/research`) still requires and deducts the full **Science / Coins / Food** cost upfront (with Arcankin `-5%` Science discount), and occupies the player's single active research slot (`player_tech_research`).
* **Walking is mandatory to complete research** (no passive time-only unlock):
  * Era I (Settler): **`3 km`**
  * Era II (Classical): **`6 km`**
  * Era III (Medieval): **`12 km`**
  * Era IV (Governor): **`20 km`**
  * Era V (Industrial): **`30 km`**
  * Era VI (Modern): **`40 km`**
  * Era VII (Future): **`50 km`**
* Cancelling an active project (`POST /api/v1/tech/cancel`) refunds **100%** of paid Science, Coins, and Food while preserving accumulated `walked_meters` for that tech so progress is never lost if switched or resumed later.

### Custom Contribution Amounts & Two-Step Scaffolding Upgrades
* Unfinished blueprints (`under_construction`) and active upgrade scaffolding (`upgrading`) let players choose exact per-resource amounts (`+5` / `+25` / `Max` steppers).
* **Only the major owner** (highest `wood + stone + food` contributor in `structure_shares`, tie-broken by Maintenance Score, then earliest share, falling back to `builder_id`) with the required tech may start a structure upgrade (`POST /api/v1/structures/{id}/upgrade/start`), placing the structure into **`upgrading`** scaffolding (territory stays connected; passive production pauses until complete).
* Any same-faction player within `k <= 1` (or Home Remote Logistics) may contribute resources and Coins (`POST /api/v1/structures/{id}/upgrade/contribute`). Completing the target upgrades the structure to `level + 1` (`+25 Era` and share equity).
* Only the major owner may cancel an unfinished upgrade (`POST /api/v1/structures/{id}/upgrade/cancel`) for a **100%** refund to every contributor, restoring the previous active level.

### Fairy-Tale Structure Calamities (Free Walk-to-Fix)
* **Weekend vs. Working-Day Cadence (`Europe/Amsterdam`):**
  * **Saturday–Sunday:** `6h` cooldown, max **`3` active** calamities faction-wide.
  * **Monday–Friday:** `24h` cooldown, max **`1` active** calamity faction-wide.
  * Auto-expires after **`48h`** so breaks never permanently stall production.
* Targets active **Farms**, **Workshops**, **Academies**, **Harbors**, and **Watchtowers** with playful fairy-tale events:
  * **Academy / School:** *Royal Head Lice Outbreak* (`lice_outbreak`), *Runaway Ink Gremlins* (`ink_gremlins`)
  * **Farm:** *Hungry Polder Locusts* (`locust_swarm`), *Cabbage-Stealing Gnomes* (`cabbage_gnomes`)
  * **Workshop / Mill:** *Beaver Dam in the Waterwheel* (`beaver_dam`), *Gale-Twisted Sails* (`gale_sails`)
  * **Harbor / Pier:** *Grumpy Duck Blockade* (`duck_blockade`), *Driftwood Lock Jam* (`driftwood_jam`)
  * **Watchtower:** *Polder Storm* (`polder_storm`)
* While a calamity is active, **passive production pauses** on that structure (and Autopilot skips it), and a floating storybook cel-art **calamity overlay badge** (`calamity_*`) hovers above the roof (`calamity_lice`, `calamity_gremlins`, `calamity_locusts`, `calamity_gnomes`, `calamity_beaver`, `calamity_gale`, `calamity_ducks`, `calamity_driftwood`, `calamity_storm`) so players spot issues immediately on zoomed-out maps and across all structure levels & seasonal themes.
* **Watchtower Storm Disruption**: While a `polder_storm` calamity is active on a **Watchtower**, that Watchtower is temporarily excluded from BFS territory connectivity and loses its surrounding `vision_radius` (breaking downstream chains / orphaning dependent structures) until any teammate walks to `k <= 1` and repairs it (or it auto-expires after `48h`). Its own single hex (`k = 0`) remains visible to the faction so players can see the storm badge and why the chain broke.
* Any same-faction player walking to `k <= 1` fixes it **for free** (`+15 Coins, +15 Era`), resuming production and displaying a playful per-calamity story message describing what they did to fix it (e.g., chamomile-tea combing for *Royal Head Lice Outbreak*, baking-pie bribery for *Cabbage-Stealing Gnomes*, breadcrumb peace treaty for *Grumpy Duck Blockade*).

### Autopilot Notifications, Relic Buzz & Chronicle Feed
* Accepted Autopilot sweeps log `AutopilotHarvest` events to `region_events` (visible in Town Chronicle) alongside cache/wandering/structure events.
* Android plays SFX + buzz + OS notifications when Autopilot collects in the background, and fires a distinct chime + double-pulse buzz + notification when a **Relic** (`ancient_ruin`/`rare_relic`) or **Chest** enters `k <= 1` (reminding walkers to take their phone out to claim skipped Relics).

### Player & Faction Stats + Shareable Card
* `GET /api/v1/social/hub` includes `player_stats` and `faction_stats` (Era, `km` walked, streak, hexes, first discoveries, Relics, Techs, structures, calamities fixed, trails, contracts, Wonders, Granary).
* Town Hub's **Stats** tab renders a `1080×1350` storybook cel-art parchment PNG card and shares it via Android's built-in `FileProvider` share sheet.

### In-App Tester Feedback (`POST /api/v1/feedback`) *(v0.24.0)*
* Restricted to allowlisted trusted tester accounts (`FEEDBACK_ALLOWED_USERS`, default `yurick,Mikhail,Tom,Serge`; server enforces `403 feedback_not_allowed`, and `PlayerProfile.can_submit_feedback` hides the UI for everyone else).
* Separately appends timestamped Markdown entries to persistent **`bugs.md`** and **`ideas.md`** files under `FEEDBACK_DIR` (`/data/feedback` bind-mounted from `./feedback`), auto-attaching app version/build/Era/GPS status and optional opt-in current H3 hex (off by default).

### Next Iterations
* **Multi-Faction Territory Control**: Rival factions (optionally grouped by Kin) contesting `Outpost` borders.

## 17. Framed Walking HUD, Map Readability & Soft Cloud Fog (v0.27.0)

* **Framed Walking HUD**: Splits the map screen into three clean docked zones so buttons never cover gameplay or collide with Android navigation controls:
  * **Docked Top Bar** (`statusBarsPadding`, warm parchment `#F6F0E2`): Row 1 holds Kin avatar, ellipsizing username, GPS status dot (with one-tap `"Refresh GPS now"` when amber/red), optional `BG` badge, antique-gold **Era pill** (toggles the expandable stats drawer), expand chevron, refresh, and settings. Directly underneath sits a **2.5dp gold Era progress bar** and Row 2's single-line adaptive **resource strip** (Food, Wood, Stone, era-gated Coal, Science, Coins, Relic Vault).
  * **Framed Center Map** (`weight(1f)`): Completely unobstructed edges with MapLibre attribution cleanly above the footer. Only the compact **Compass** pill (bottom-right), contextual **Quick-Action** pill / Relocate banner (bottom-center), active Trail card, and snackbars float over the map.
  * **Docked Bottom Footer** (`navigationBarsPadding` above `◁ ○ □`, warm parchment `#F6F0E2`): Thin 1-line status strip showing **`Pack X/Y • Pop N • Granary X/Y (-F/h)`** (turning crimson for Famine or amber for Build Home onboarding, hidden on short viewports `< 520dp`) above 5 evenly spaced thumb-zone buttons: **Hub** (red badge), **Tech** (green badge), **Auto** / **Auto ON** (center green pill toggle), **Home**, and **Locate**.
* **Map & Resource Readability**: Softens background tiles (`raster-saturation: -0.38`, `raster-contrast: -0.16`, `raster-brightness-min: 0.08`, `hex-outline` opacity `0.12`) so painted houses and lawns recede behind interactive tokens. Unoccupied ready resource nodes sit on opaque warm-ivory **"board-game" medallions** (`#FFFDF4` at `0.95` opacity) with soft drop shadows and crisp umber rims (gold when within `k <= 1` harvest reach), scaled larger around walking zoom (`z15–16`).
* **Soft Cloud Fog Edges**: Replaces the harsh dark brown `fog-edge-shadow` border with wide, rounded Gaussian-blurred warm-mist layers (`#EAE4D4` / `#E6DFCE`, `LINE_JOIN_ROUND`, `Opacity(1.0f)` preserved so strict fog masking never leaks terrain).

## 18. Home Hut Levels 5 & 6 — Grand Manor & Starlight Sanctuary (v0.28.0)

Extends personal Home Hut progression beyond Lv.4 (`Citadel`) into mid/late-game with Coal, Coin, Era, Tech, Relic, and Electricity sinks:

| Level | Title | Requirements | Cost | Perks |
|---|---|---|---|---|
| **Lv.5** | **Grand Manor** | Era V (`Sovereign`, `>= 3,000` Era) + `steam_workshops`, draws **`8 ⚡`** | `400 Science`, `120 Wood`, `100 Stone`, `40 Coal`, **`500 Coins`**, `4 Relics (1 Rare)` | **3rd daily Relic Display Slot**, **Backpack `800`**, **Housing `+13 Pop`**, **Build Radius `14`**, expanded **Neighborhood Stride (`k <= 8`)**, `struct_hut_lv5.png` |
| **Lv.6** | **Starlight Sanctuary** | Era VIII (`Starlight`, `>= 20,000` Era), draws **`15 ⚡`** | `900 Science`, `250 Wood`, `200 Stone`, `100 Coal`, **`1,250 Coins`**, `5 Relics (2 Rare)` | **4th daily Relic Display Slot**, **Backpack `1,000`**, **Housing `+18 Pop`**, **Build Radius `16`**, upgraded **Starlight Beacon (`45m` buff duration for passing teammates)**, `struct_hut_lv6.png` |

* `player_relic_slots.slot_index` expands via migration `030` from `1..2` to **`1..4`** (Slot 1 at Lv.3, Slot 2 at Lv.4, Slot 3 at Lv.5, Slot 4 at Lv.6). All slots continue to refresh daily at `06:00 CET`.
* Coins spent on Home upgrades are logged in `coin_ledger` under `source = 'home_upgrade'`.

## 19. Backpack Capacity Enforcement & Fair Soft-Overflow (v0.28.1)

Prevents using free escrow or Market purchases as an unlimited workaround around **Warehouses**, while keeping earned/involuntary payouts fair:

* **Enforced (`409 backpack_full` when physical `Food + Wood + Stone + Coal` would exceed Backpack cap)**:
  * Manual Market `CancelListing` (non-relic).
  * `CancelBlueprint` (cancelling owner's refund).
  * `CancelStructureUpgrade` (cancelling owner's refund).
  * `CancelResearch` (when `paid_food > 0`).
  * Voluntary Market purchases: `NPCBuy` (physical resources), `BuyListing` (non-relic physical resources), and fixed-resource Daily Bargains (`ClaimMarketSpecial`).
* **Fair Soft-Overflow (allowed above Backpack cap so earned/offline items are never lost)**:
  * Era milestone rewards, Findings/Caches, Wandering Spawns, Daily Contracts, 3-Beacon Trail Chests, and Lucky Mystery Crates.
  * Passive structure owner payouts when a teammate collects, Structure Buyout seller payouts, Wanted Buy Order offline buyer deliveries, 72h listing auto-expiry, account-reset teammate refunds, non-cancelling co-op contributor refunds on blueprint/upgrade cancel, and Demolish 25% salvage.
* **Town Hub Tab Strip**: Uses compact horizontal padding and `labelMedium` with `softWrap = false` so all 5 tabs (`Daily`, `Co-op`, `Feed`, `Ranks`, `Stats`) render cleanly without clipping `"Co-op"` on narrow phone screens.

## 20. Scaling Granary Capacity, Active Farm Harvest Tithe & Quiet Region Events (Server-Only)

* **Granary Capacity Scaling**: `GranaryBaseCap (100)` plus active structure bonuses:
  * **Outpost**: Lv.1 `+150`, Lv.2 `+250`, Lv.3+ `+400`
  * **Monument**: Lv.1 `+250`, Lv.2 `+400`, Lv.3+ `+600`
  * **Polder Farm**: Lv.1 `+50`, Lv.2 `+100`, Lv.3+ `+150`
  * **Home Hut**: `+25 × level` (Lv.1 `+25` … Lv.6 `+150`)
* **Active Farm Harvest Tithe (+20%)**: Physically harvesting a Polder Farm automatically adds a bonus `20%` of the harvested Food (minimum `1` when `harvested > 0`, capped at `granary_cap`) directly to the Faction Granary on top of the player's Backpack haul (clearing Famine if `granary_food > 0`). Keeps walking to Farms rewarding rather than passively refilling idle silos.
* **Region Events (`HexFirstDiscovered`)**: Exclude `HexFirstDiscovered` from `LocationResponse.Events` (`regionEventPublicFields`) so clients no longer show noisy `"HexFirstDiscovered nearby"` banners on location pings (personal discoveries already use `newly_discovered_h3`).
* **Coal Steward Harvest & Upgrade Ownership Alignment**: `ApplyStewardHarvestBonus` boosts `Coal` by `+20%` (min `+1`) alongside Food/Wood/Stone/Science so Steward territory never zeroes `ore_coal` yields. `resolveMajorOwnerID` ranks upgrade eligibility by total equity score (`wood + stone + food + granary_food_fed * 1.5`) among contributors with `> 0` build materials so upgrade ownership matches the Steward badge.

## 21. Calamity Cleared Celebration Modal, Structure Ownership Map Rings & Equity-Aligned Upgrades (v0.28.2)

* **Calamity Cleared Celebration Modal**: Resolving a calamity opens a storybook celebration dialog displaying the calamity's Minish Cap cel-art illustration in a framed medallion, the funny per-calamity resolution story card, and illustrated reward badges (`+Coins`, `+Era`, `+Steward Equity`).
* **Structure Ownership Map Rings (Ring-Only)**: `structures-halo-layer` distinguishes ownership directly on the ground ring without adding extra floating icons — antique gold (`#E0A800`, `3.0` stroke) for structures you own/Steward, soft teal (`#2B8A9C`, `2.4` stroke) for co-owned structures (`my_share_score > 0`), and quiet ivory (`#FFFDF4`, `1.5` stroke) for teammates' structures.
* **Majority-Owner Upgrade Equity Alignment**: Android `isStructureMajorOwner` ranks contributors with `> 0` build materials by total equity score (`wood + stone + food + granary_food_fed * 1.5`) first to match server `resolveMajorOwnerID`.

## 22. Complete Structure Upgrade Art (Lv.2–3) & Coal UI Polish (v0.28.3)

* **9 New Minish Cap Structure Upgrade Sprites**: Completes unique cel-art for every active structure upgrade tier across the game (`110` catalog sprites total):
  * `struct_farm_lv3` (*Greenhouse Complex*), `struct_market_lv2` (*Guild Exchange*), `struct_market_lv3` (*World Exchange*), `struct_workshop_lv3` (*Solar Fab*), `struct_academy_lv3` (*Research Institute*), `struct_harbor_lv3` (*Hydro Grid*), `struct_watchtower_lv3` (*Radar Tower*), `struct_outpost_lv3` (*Rail Station*), `struct_monument_lv3` (*Horizon Spire*).
* **Coal UI, VFX & SFX Polish**: Includes `coal` in `formatResources`, floating `hud_coal` `+N` VFX (`emitFloatingResources`), Autopilot summary banners, and maps `"ore_coal"` to `CivSound.STONE_CLINK`.
* **Home Hut Lv.5/6 Map Labels**: `structureLabel` displays `"Grand Manor (Lv.5)"` and `"Starlight Sanctuary (Lv.6)"` instead of clamping to `"Citadel (Lv.4)"`.

## 23. Roadside Inn (`tavern`) & Weekly Co-op Project History / 66% Salvage (v0.29.0)

* **Roadside Inn (`tavern`) — Foot-Traffic Hospitality Structure**:
  * **Tiers & Upgrades**:
    * **Lv.1 Roadside Inn** (`harvest_festivals`, Era III): `50W, 35S, 20F`, Vision `k=2`, Reach `k=5`, Housing **`+2 Pop`**, Steward **`+4 Coins`/visitor**.
    * **Lv.2 Grand Tavern** (`urban_planning`, Era V): `70W, 55S, 30F, 30c`, Vision `k=3`, Reach `k=6`, Housing **`+4 Pop`**, Steward **`+7 Coins`/visitor**.
    * **Lv.3 Wayfarer's Guildhall** (`telegraph_exchange`, Era VI, draws **`6 ⚡`**): `105W, 85S, 45F, 60c`, Vision `k=3`, Reach `k=8`, Housing **`+6 Pop`**, Steward **`+10 Coins`/visitor**.
  * **Placement Rules**: Non-water hex with `has_public_path = true`, inside connected territory, **`k > 3`** from any active/under-construction Home Hut, and **`k > 3`** from any other `tavern`.
  * **Visitor Hospitality Trigger**: On verified movement (`UpdateLocation`) passing within `k <= 1` of another player's active Inn (once per visitor per `24h` per Inn, never on your own Inn), the Steward accrues **`+4 / +7 / +10 Coins`** in `tax_coins_pending` (collectible via `POST /api/v1/structures/{id}/collect`, capped at **`30 Coins/day`** under `daily_coin_mint` source `tavern_visit`), and the passing walker receives **`+1 Coin` + `+2 Era Score`** plus a cozy visit banner.
* **Weekly Co-op Project History, Rollover & 66% Salvage**:
  * **Rollover Countdown**: Active Weekly Project DTO includes `resets_at` (next Monday `00:00 UTC`), rendered as a live countdown on the Town Hub **Co-op** card.
  * **Past Weekly Projects**: `GET /api/v1/social/hub` returns `past_weekly_projects` (last 4 weeks) showing `Completed` or `Expired • 66% Salvaged`, final progress, and caller's contribution.
  * **66% Salvage Refund on Expiry**: Unfinished projects from prior ISO weeks are atomically marked `expired`, refund `ROUND(amount * 0.66)` of donated Wood/Stone/Food to each contributor (soft-overflow safe into Backpack, guarded by `reward_claimed`), and log `WeeklyProjectExpired` to the Town Chronicle.
  * **Active-Player Target Scaling**: Newly created weekly projects scale resource and walk targets by `active_players_72h` (clamped `[2, 12]` relative to a 5-player baseline, rounded to nearest `5` resources / `500m` walk, floors `40` / `4,000m`).
* **Polder Farm Level-Scaled Production (Server-Only)**: Polder Farm hourly Food rate and 60h silo cap now scale by `LevelMultiplier(level)` (`1.0×` / `1.6×` / `2.3×`), matching `workshop`/`academy`/`harbor`:
  * **Lv.1 Polder Farm**: `2.0 Food/hr`, silo cap `120`.
  * **Lv.2 Windmill Estate**: `3.2 Food/hr`, silo cap `192`.
  * **Lv.3 Greenhouse Complex**: `4.6 Food/hr`, silo cap `276`.
