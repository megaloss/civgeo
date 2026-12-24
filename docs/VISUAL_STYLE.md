# CivGeo — Visual Style Guide ("Acrylic on Primed Canvas")

This document defines CivGeo's art direction, palette, strict-fog map layering, icon silhouettes, UI styling, and asset specifications.

---

## 1. Art Direction & Core Pillars

**Theme**: **Acrylic on Primed Canvas** — a hand-painted tabletop strategy atlas revealed through exploration.

1. **Bold, Opaque Pigments (Daylight First)**: Acrylic paint holds dense pigment and crisp edges so terrain fills and map tokens remain legible in bright outdoor sunlight.
2. **Calm Canvas vs. Expressive Tokens**: Unknown space is a neutral primed canvas. Active terrain stays understated so streets are never inferred and painted tokens remain readable.
3. **Chunky, Readable Brushwork**: Custom icons use one clear focal silhouette, medium-to-broad strokes, dark burnt-umber outlines, and warm top-left highlights.
4. **Shape + Color Redundancy**: Findings, structures, and players never rely on color alone; each category has a distinct frame shape.
5. **Strict Fog**: Terrain, streets, town names, and exact place coordinates are not public. Only active authenticated hexes may reveal terrain color or gameplay details.

---

## 2. Official Color Palette

### Canvas, Ink & UI Accents
| Token | Hex | Usage |
| :--- | :--- | :--- |
| `CanvasPrimed` | `#F6F0E2` | Neutral app/map background |
| `CanvasCard` | `#FFFBF2` | HUD cards, bottom sheets, dialogs |
| `CanvasInset` | `#ECE2CC` | Resource strip and progress tracks |
| `UmberInk` | `#241E18` | Primary text and icon outlines |
| `UmberMuted` | `#5E5448` | Secondary labels and metadata |
| `UmberBorder` | `#8D7B65` | Painted card and hex borders |
| `AntiqueGold` | `#C89B3C` | Era Score, active highlight, primary accents |
| `CrimsonError` | `#B3261E` | Validation errors and cooldown warnings |

### Active Terrain & Fog
Active hexes use the server-supplied `terrain_color`. The client does not derive terrain colors from hidden OSM data. Fog and shroud use the existing painted `fog_canvas.png` and `fog_wisps.png` at **100% opacity** over authenticated H3 boundaries.

| Element | Color / Style | Notes |
| :--- | :--- | :--- |
| **Neutral unknown canvas** | `CanvasPrimed` / muted neutral green | Unknown area only; no region-derived bounds |
| **Active terrain fill** | Server-authorized `terrain_color` | Rendered only when `visibility == "active"` |
| **Fog / shroud** | Painted fog canvas and wisps, fully opaque | Unexplored and expired hexes; no underlying map or translucent old terrain |
| **Current Hex Outline** | `#FFB300` | Player's occupied active H3 Res 10 hex |
| **Settlers (Default Co-op)** | `#2E7D32` | Faction territory washes and badges |
| **Future Rival Factions** | `#1565C0`, `#C62828`, `#6A1B9A`, `#D88318` | Reserved for possible future factions |

---

## 3. Strict-Fog Map Hierarchy & Controls

### Wire contract
* Fog/shrouded hex JSON contains exactly `h3_index`, `boundary`, and `visibility`.
* Active hexes alone may additionally contain `terrain_type`, `terrain_color`, `center`, and permitted gameplay fields.
* Internal parent/region IDs and bootstrap region names/bounds are never sent.
* Public raster tiles and place GeoJSON endpoints are removed; old GET/HEAD requests return `404`.

### Layer Order (Bottom → Top)
1. **Neutral fixed background**: Local `civ_map_style.json` manifest with no sources or remote map-data URLs.
2. **Active hex fills and hit areas**: Terrain fill only for active DTOs; subtle outlines and authorized interaction rings.
3. **Active gameplay overlays**: Fixed resource nodes, findings, claimed relics, territory, structures, and nearby players. Every overlay checks active visibility.
4. **Opaque fog and shroud**: Authenticated H3 boundaries with existing fog artwork. No raster tiles, place labels, or translucent shroud.
5. **Hero tokens, self beacon, HUD, and action sheets**: Existing 256×256 sprites and Compose controls.

Bootstrap replaces the entire cached hex map. Location replaces whole hex objects. When a hex becomes inactive, Android immediately removes its terrain, findings, structures, claimed relics, nearby players, territory previews, and selected details. Bootstrap refreshes on resume and every 60 seconds while the map is visible. No map-detail disk cache survives logout/account/server changes.

### Map HUD & Floating Controls
* **Collapsible HUD Drawer**: Player name, Era progress, compass, Sync/Settings, resources, Coins, Relic Vault, Granary, Supply Cart, Expedition, Economy, Relics, and Beacon status.
* **Bottom Floating Controls**: Compass, Home Quick-Jump when its active Home is visible, Center on Me, and QuickFieldAction for an authorized nearby action.
* **Action Sheets**: Existing build progress, contribution needs, claims, harvests, Market, Home, and Relic controls.

---

## 4. Shape & Silhouette System

| Category | Frame Shape | Visual Variants & Colors |
| :--- | :--- | :--- |
| **Findings** | Jewel-toned tokens | Rare Relic magenta crown, Ancient Ruin violet arch, Resource Cache gold/turquoise chest |
| **Structures** | Unified `struct_*` landmarks | Hut tiers, Farm, Market, Watchtower, Outpost, Monument, and construction scaffold |
| **Resources** | Color-locked `hud_*` and `res_*` | Food, Wood, Stone, Science, Era Score, and harvest-ready pip |
| **Players** | Directional beacon/pawn | Cobalt self beacon with compass chevron; mint-teal teammate pawn |

---

## 5. Compose UI & Typography Guidelines

* **Typography**: System Roboto/Sans; bold/semi-bold headers and tabular numbers for outdoor scanning.
* **Cards & Sheets**: Rounded `16dp` `CanvasCard` corners, subtle `UmberBorder`, generous `16–20dp` padding.
* **Buttons**: Forest Green primary actions; `UmberBorder` outlined secondary actions.
* **Place labels**: None in the first strict-fog playable. A future label feature requires authenticated active-H3 filtering.

---

## 6. Asset Inventory & Technical Export Specs

| Asset Category | Format | Dimensions | Notes |
| :--- | :--- | :--- | :--- |
| **World, Finding & Structure Sprites** (`res_*`, `find_*`, `relic_*`, `struct_*`, `player_*`) | Transparent RGBA PNG | `256 × 256 px` | Existing gameplay overlays; normalized sprite density and zoom scaling |
| **HUD Micro-Icons** (`hud_*`) | Transparent RGBA PNG | `256 × 256 px` | Resource, Coin, and Era icons |
| **Fog Canvas** | RGBA PNG | `512 × 512 px` | Fully opaque fog/shroud texture |
| **Fog Wisps** | RGBA PNG | `384 × 384 px` | Fully opaque atmospheric detail; never reveals underlying terrain |
| **Action Sheet Banners** *(optional)* | PNG / WebP | `800 × 320 px` | Warm acrylic vignettes |

Legacy `tile_*` raster art and baked map outputs are not used or served by the strict-fog client. They may be removed in a later art/tooling cleanup.

### Consistent Lighting & Stroke Rules
* **Light source**: Warm afternoon sunlight from top-left (45°).
* **Shadows**: Short soft umber cast shadow toward bottom-right inside the token frame.
* **Outlines**: Bold `UmberInk` contour around the inner object.

---

## 7. Reusable Asset Generation Prompt Template

```text
Hand-painted acrylic game icon of a [OBJECT],
centered inside a [FRAME: circular antique-brass medallion / hexagonal dark-umber shield badge],
acrylic paint on primed canvas aesthetic, bold opaque brushstrokes, thick dark burnt-umber outlines,
warm top-left sunlight highlights, [ACCENT COLOR],
high contrast simplified silhouette readable at small mobile size,
isolated on a transparent background, top-down 3/4 tabletop strategy game angle.
Negative: photorealistic, 3D plastic render, neon sci-fi, flat corporate vector, text, letters, watermark, blurry noise.
```
