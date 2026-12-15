# CivGeo — Visual Style Guide ("Acrylic on Primed Canvas")

This document is the single source of truth for **CivGeo**'s art direction, color palette, map layering, icon silhouettes, UI styling, and asset generation specs.

---

## 1. Art Direction & Core Pillars

**Theme**: **Acrylic on Primed Canvas** — a hand-painted tabletop strategy atlas laid over a calm, readable real-world map of South Holland (polders, canals, brick towns, and green woods).

1. **Bold, Opaque Pigments (Daylight First)**: Unlike watercolor, acrylic paint holds high pigment density and crisp edges so terrain glazes and map tokens remain legible in bright outdoor sunlight.
2. **Calm Canvas vs. Expressive Tokens**: The underlying OSM street map stays clean and understated (like primed gesso canvas) so street names, bike paths, and canals never fight with painted hexes or icons.
3. **Chunky, Readable Brushwork**: Every custom icon and tile uses 1 clear focal silhouette, visible medium-to-broad brush strokes, a dark burnt-umber ink/paint outline, and warm top-left sunlight highlights.
4. **Shape + Color Redundancy**: Findings, structures, and players never rely on color alone—each category has a distinct frame shape so players recognize tokens at a glance while walking.

---

## 2. Official Color Palette

### Canvas, Ink & UI Accents
| Token | Hex | Usage |
| :--- | :--- | :--- |
| `CanvasPrimed` | `#F6F0E2` | App background, warm gesso/linen surface |
| `CanvasCard` | `#FFFBF2` | HUD cards, bottom sheets, dialog panels (94% alpha on map overlays) |
| `CanvasInset` | `#ECE2CC` | Resource strip, progress track background |
| `UmberInk` | `#241E18` | Primary text, icon outlines |
| `UmberMuted` | `#5E5448` | Secondary labels, coordinates, metadata |
| `UmberBorder` | `#8D7B65` | Subtle painted card & hex borders |
| `AntiqueGold` | `#C89B3C` | Era Score, active hex highlight (`#FFB300`), primary accents |
| `CrimsonError` | `#B3261E` | Validation errors, cooldown warnings |

### Custom Minish Cap Overworld Tiles (`minish-base`)
Rather than streaming OpenStreetMap/OpenFreeMap map tiles, CivGeo renders and self-hosts its own **Minish Cap–inspired raster overworld (`256×256` PNG XYZ tiles, zooms `11–17`)** directly from `zuid-holland-latest.osm.pbf` via `importer.tiles`:

| Map Feature | Minish Cap Palette | Rendering Treatment |
| :--- | :--- | :--- |
| **Overworld Grass & Gardens** | `#6EC64A` base, `#84D958` patches, `#4B9B32` tufts | Covers all default land including towns & backyards so Hyrule green dominates everywhere |
| **Farmland & Parks** | `#8CD852` / `#72D44E` | Gentle sunlit meadow furrows (`#A2E464`) and tiny wildflowers (`#FF7898`, `#FFE45E`) |
| **Houses, Landmarks & Tile Greenery (`z=15..17`)** | `#D94E3E`/`#3886D8`/`#E29D34` roofs, `#2C863E` bushes | Front-up 3/4 cottages (`tile_house_*`, `32px` base), **~2× larger civic/market/farm+chicken landmarks** (`tile_bldg_*`, `62px` base anchored on warm stone courtyards), and bushes/tulips/daisies baked onto tiles (`MARGIN=64`) off roads & water |
| **Forests (Minish Woods)** | `#3B8E3C` moss floor + `#24743A`/`#3AA64A`/`#72D658` canopies | World-grid-aligned scalloped rounded tree crowns overlapping North-to-South |
| **Canals, Lakes & Waterways** | `#6E5232` bank → `#E0C588` sand → `#62D4F8` aqua → `#2CA8E0` deep | Unified 4-pass shoreline morphing with horizontal aqua/white sparkles (`#88EAFF`) |
| **Paths & Roads** | `#F8E5B0` / `#F1D58E` / `#E9C77A` with `#8A6136`–`#634224` edges | Two-pass border-then-fill rendering so intersections and bridges merge seamlessly |

### Fog of War & Factions
| Element | Color / Style | Notes |
| :--- | :--- | :--- |
| **Fog of War (`fog-fill`)** | `fog_canvas.png` at **100% opacity** | Covers the entire continental backdrop (`-30..45° E, 20..72° N`) so zooming out never leaks raw map tiles; discovered hexes cut out as holes |
| **Shroud (`shroud-fill`)** | `#4A3E2D` at 56% opacity | Warm sepia mist over hexes > 3 days old without active Watchtower coverage |
| **Current Hex Outline** | `#FFB300` (3.8px stroke) | Highlights player's occupied H3 Res 10 tile |
| **Settlers (Default Co-op)** | `#2E7D32` (Forest Green) | Used for faction territory washes & badges |
| **Future Rival Factions** | `#1565C0` (Cobalt), `#C62828` (Vermilion), `#6A1B9A` (Violet), `#D88318` (Ochre) | Reserved for multi-faction territory control |

---

## 3. Map Visual Hierarchy & Controls

### Layer Order (Bottom → Top)
1. **Minish Green Canvas Background (`#6EC64A`)**: Seamless overworld fallback tone.
2. **Self-Hosted Minish Cap Raster Tiles (`minish-base`)**: `GET /tiles/{z}/{x}/{y}.png?v=minish4` (`z=11..17` + seamless `fallback.png`) with lush green lawns, scalloped woods, 4-pass sparkling canals, clear sandy paths, less-dense baked front-up houses (`32px`, `radius=4.6e-6`), **~2× larger courtyard-anchored civic/market/farm landmarks (`62px` base)**, and tile greenery (`MARGIN = 64`, zero OSM/OpenFreeMap tile dependencies).
3. **Whisper-Quiet Hex Overlay**: Invisible hit-test polygon (`hex-hit-layer`) + subtle `hex-harvested-tint` + delicate `#FFF3C4` outlines (`hex-outline` at `0.24` opacity) + antique-gold `hex-inrange-outline` / `hex-current-outline`.
4. **Town & Village Labels (`places-label`)**: Loaded from `GET /tiles/places.geojson` in warm brown `#3A2614` with `#FFF8DC` parchment halo, positioned *below* Fog of War so unexplored towns stay hidden.
5. **Fixed Neighborhood Resource Node Overlays (`resource-nodes-symbol`, `minzoom: 13.0`)**: `256×256` RGBA Minish Cap sprites (`res_tree_oak`, `res_tree_pine`, `res_rock_boulder`, `res_rock_quarry`, `res_food_wheat`, `res_food_berries`, `res_food_cow`, `res_food_fish`, `res_science_study`) rendered only on fixed DB-backed node hexes (~1 in 8–10 hexes) and hidden while on harvest cooldown, with exponential zoom scaling (`Expression.exponential(2.0f)`).
6. **Shroud & 100% Opaque Fog of War (`shroud-fill` → `fog-fill`)**: Hides unexplored space everywhere, at any zoom level.
7. **Elevated Zoom-Scaling Hero Tokens, Halos & Labels**: `harvest-pip-symbol` (`res_harvest_ready`) → `structures-halo-layer` + `structures-symbol` (`struct_*`, bottom-anchored at `0.24..1.32` scale, labels at `zoom >= 14.5`) → `findings-halo-layer` + `findings-ring-layer` + `findings-symbol` (`find_*` 3D pins & sunbeam open chests, bottom-anchored at `0.22..1.18` scale, labels at `zoom >= 15.2`).
8. **Players & Tilt-Compensated Compass (`players-symbol` → `self-beacon-symbol`)**: `player_ally` pawns (`128`/`256px`), cobalt `player_self` beacon + vision cone chevron driven by gimbal-lock-free, display-rotation-aware sensor math in `CompassTracker`.

### Map HUD & Floating Controls
* **Top HUD Card**: Player name, Era Score, live compass cardinal + degrees (e.g., `NE 42°`), **Walk Sim / Sync / Exit** controls, painted 4-resource strip, and **Supply Cart `0 / 500 m`** progress bar.
* **Bottom-Right Floating Action Button**: **"Center on Me"** button in `CanvasCard` styling that smoothly animates back to the player's position at `35°` tabletop tilt.

---

## 4. Shape & Silhouette System

| Category | Frame Shape | Visual Variants & Colors |
| :--- | :--- | :--- |
| **Findings** | **Jewel-Toned Minish Tokens** | • `find_rare_relic`: `#E01E68` (Magenta ruby crown medallion)<br>• `find_ancient_ruin`: `#7C38C8` (Royal-violet runic stone arch)<br>• `find_resource_cache`: `#FFD448` / `#2AD8E8` (Golden & turquoise Zelda treasure chest) |
| **Structures** | **Unified `struct_*` Landmarks** | • `struct_watchtower`: Cobalt-trimmed timber & stone tower<br>• `struct_outpost`: Crimson-and-gold palisade camp<br>• `struct_monument`: Ivory/sapphire carved obelisk<br>• `struct_building`: Amber scaffold & timber crane (`under_construction`) |
| **Resources** | **Color-Locked `hud_*` & World Overlays** | • **Food**: Golden scored baguette (`hud_food`) matching world wheat (`res_food_wheat`), berry bushes (`res_food_berries`), & cows (`res_food_cow`)<br>• **Wood**: 3 stacked side-view logs + leaf (`hud_wood`) matching oak/pine (`res_tree_*`)<br>• **Stone**: Faceted slate block (`hud_stone`) matching boulders & quarries (`res_rock_*`)<br>• **Science**: Cyan-cobalt glowing flask (`hud_science`)<br>• **Era Score**: Golden cel star (`hud_era`) |
| **Players** | **Directional Beacon / Pawn** | • **Self (`player_self`)**: Cobalt orb + white-rimmed golden compass chevron & vision wedge<br>• **Teammate (`player_ally`)**: Mint-teal hooded adventurer pawn |

---

## 5. Compose UI & Typography Guidelines

* **Typography**: Clean legible sans-serif (system Roboto/Sans) for body copy, HUD numbers, and coordinates; bold/semi-bold weights for headers (`titleLarge`, `titleMedium`). Keep numbers tabular or short (`Food 20`, `525 m`) for quick scanning outdoors.
* **Cards & Sheets**: Rounded `16dp` corners on `CanvasCard` (`#FFFBF2`), subtle `1dp` `UmberBorder` stroke where needed, generous `16–20dp` padding inside `ModalBottomSheet`s.
* **Buttons**: Primary actions (`Claim Finding`, `Harvest Hex`, `Contribute`) use `Forest Green` (`#2E7D32`) filled buttons; secondary structure blueprints use `OutlinedButton` with `UmberBorder`.

---

## 6. Asset Inventory & Technical Export Specs

### File Sizes & Formats
| Asset Category | Format | Dimensions | Notes |
| :--- | :--- | :--- | :--- |
| **Unified World, Finding & Structure Sprites** (`tile_*`, `res_*`, `find_*`, `struct_*`, `player_*`) | PNG (transparent RGBA) | `256 × 256 px` | Loaded at normalized `DENSITY_XHIGH` (`2.0×`) sprite density (`1.0` scale = `128dp`); calibrated exponential zoom curves in `WorldMapScreen.kt`; tile items baked onto `tiles/` |
| **HUD Micro-Icons (`hud_*`)** | PNG (transparent RGBA) | `256 × 256 px` | High-contrast baguette, stacked side logs, stone, flask, and star crisp at `20–24dp` |
| **Overworld Raster Map Tiles (`tiles/{z}/{x}/{y}.png`) & Fog Canvas** | Quantized PNG (`z=11..17`) | `256 × 256 px` | Self-hosted Minish Cap overworld PNG tiles with `64 px` seamless border rendering (`MARGIN = 64`) and `fallback.png` grass tile |
| **Action Sheet Header Banners *(optional)*** | PNG / WebP | `800 × 320 px` | Warm atmospheric acrylic vignettes for Ancient Ruin, Rare Relic, Watchtower, Outpost, Monument |

### Consistent Lighting & Stroke Rules
* **Light source**: Warm afternoon sunlight from **top-left (45°)**.
* **Shadows**: Short soft umber cast shadow toward bottom-right inside the token frame.
* **Outlines**: Bold `UmberInk` (`#241E18`) painted contour around the inner object so tokens separate cleanly from any terrain underneath.

---

## 7. Reusable Asset Generation Prompt Template

Use this template when generating icons, terrain swatches, or banners so every new asset matches the set:

### Map Token Prompt (Findings / Structures)
```text
Hand-painted acrylic game icon of a [OBJECT: e.g. medieval wooden watchtower],
centered inside a [FRAME: circular antique-brass medallion / hexagonal dark-umber shield badge],
acrylic paint on primed canvas aesthetic, bold opaque brushstrokes, thick dark burnt-umber outlines,
warm top-left sunlight highlights, [ACCENT COLOR: e.g. cobalt blue and antique gold],
high contrast simplified silhouette readable at small mobile size,
isolated on a solid clean pure-white or transparent background, top-down 3/4 tabletop strategy game angle.
Negative: photorealistic, 3D plastic render, neon sci-fi, flat corporate vector, text, letters, watermark, blurry noise.
```

### Seamless Terrain Swatch Prompt (`256×256`)
```text
Seamless tileable top-down acrylic paint texture of [TERRAIN: e.g. Dutch pine forest canopy / golden polder farmland],
primed canvas texture showing through subtle broad brushstrokes, muted cohesive [HEX PALETTE],
soft medium-low detail so map labels remain readable on top, tabletop board game map tile.
Negative: sharp high-frequency noise, text, grid lines, hard seams, photorealistic satellite photo.
```
