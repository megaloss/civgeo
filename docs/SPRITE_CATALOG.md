# CivGeo — Storybook Cel-Art Palette & Sprite Catalog

Individual `256×256` RGBA sprites: [docs/art/sprites/](art/sprites/)  
Relic Vault & finding pin sprites: [docs/art/relics/](art/relics/)  
Generator script: [tools/generate_sprite_catalog.py](../../tools/generate_sprite_catalog.py)

All sprites follow one unified **Storybook Cel-Art Grammar** (inspired by classic top-down cel-shaded adventure games) so map tiles, interactive resource nodes, rare findings, structures, and HUD icons look painted from the same world while remaining impossible to confuse visually:
* **Outlines**: Warm dark-brown `#3E2A1A` (shifted to cool charcoal `#2C3440` on grey stone).
* **Shading**: 3-stop top-left cel sunlight with crisp highlights.
* **Ground Integration**: Soft `#38862E` emerald turf shadow so ground sprites sit naturally on `#6EC64A` overworld tiles.

---

## Category Color Separation Matrix

| Category | Role in Game | Dominant Color Family | Silhouette Cue |
| :--- | :--- | :--- | :--- |
| **Tile-Baked Environment** | Non-interactive world richness baked onto PNG map tiles | Lush Greens (`#2C863E` / `#52BE54`), Terracotta/Cobalt/Ochre/Slate/Crimson/Thatch roofs, Daisies & Tulips | Front-up cottages, academy, church, town hall, market, barn & silo, hedge bushes, flower tufts |
| **Wood Overlays** *(Interactive)* | Chop to harvest **Wood** | Deep Emerald & Spruce-Teal (`#1E6B34` / `#3CA84C` / `#1C5E4E`) | Tall round oak crown or layered pine cluster |
| **Stone Overlays** *(Interactive)* | Mine to harvest **Stone** | Cool Slate-Blue & Limestone (`#566474` / `#8A9CAE` / `#D2DEE8` / `#E4E6DE`) | Angular faceted boulders & mineral crystal vein |
| **Food Overlays** *(Interactive)* | Reap / forage / tend / fish to harvest **Food** | Harvest Gold (`#E6A622`), Ruby Berry (`#E83A52`), B&W Cow, or Aqua/Red Bobber Fish (`#2CA8E0`) | Sunlit wheat rows, ruby berry bush, Friesian cow, or leaping fish + bobber |
| **Civic Study Spots** *(Interactive)* | Study real civic archives to earn **Science** | Oak Lectern & Cyan-Cobalt Orb (`#2488F0` / `#5CE4FF`) | Open parchment codex on oak lectern under floating blue science orb |
| **Rare Findings** *(3–5× sparser)* | Claim **Rare Relics**, **Ruins**, & **Treasure Chests** | Jewel **Magenta** (`#E01E68`), **Royal Violet** (`#7C38C8`), **Gold + Turquoise Chest** (`#FFD448` / `#2AD8E8`) | 3D RPG teardrop pin with `#FFFDF4` sticker rim, soft Gaussian aura, dark drop shadow, or cracked-open chest with golden sunbeams |
| **Co-op Structures** | Build & anchor territory landmarks | **Straw Gold** (`#E6A832`), **Royal Cobalt** (`#246CE0`), **Crimson/Gold** (`#D83838`), **Ivory/Sapphire** (`#F6F2E4`/`#30A8FF`), **Amber** (`#F08020`) | Tall fortress or thatched Home Hut silhouette seated on a bright-rimmed stone plinth with ground halo & blurred drop shadow |
| **HUD Resource Icons** | Collapsible HUD drawer & action sheets | Color-locked directly to map overlays | Baguette (`hud_food`), side-stacked logs (`hud_wood`), stone block (`hud_stone`), cyan flask (`hud_science`), gold coin (`hud_coin`), gold star (`hud_era`) |

---

## Complete Sprite Inventory (81 Sprites)

| Sprite ID | Display Name | Category | Mode | Primary Hex Palette | Status |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `tile_house_red` | Hyrule Cottage (Crimson) | Tile Environment | Legacy tile art; not served | `#D94E3E`, `#F27B58`, `#FAF0D2` | Retired from strict-fog map |
| `tile_house_blue` | Canal House (Cobalt) | Tile Environment | Legacy tile art; not served | `#3886D8`, `#6CB4F4`, `#FAF0D2` | Retired from strict-fog map |
| `tile_house_ochre` | Baker's Cottage (Ochre) | Tile Environment | Legacy tile art; not served | `#E29D34`, `#F8C458`, `#FAF0D2` | Retired from strict-fog map |
| `tile_bush_round` | Hyrule Hedge Bush | Tile Environment | Legacy tile art; not served | `#2C863E`, `#52BE54`, `#8CE266` | Retired from strict-fog map |
| `tile_tulips_mix` | Dutch Tulip Patch | Tile Environment | Legacy tile art; not served | `#E63B56`, `#FFD638`, `#D44EC8` | Retired from strict-fog map |
| `tile_wildflowers` | Meadow Daisies & Tufts | Tile Environment | Legacy tile art; not served | `#4B9B32`, `#FFF9D6`, `#FFE45E` | Retired from strict-fog map |
| `tile_bldg_academy` | Academy / Library | Civic Building (`library`, `school`, `university`) | Legacy tile art; not served | `#366C9C`, `#5A98CA`, `#F6ECD4` | Retired from strict-fog map |
| `tile_bldg_church` | Church / Cathedral | Civic Building (`place_of_worship`) | Legacy tile art; not served | `#5C5278`, `#8478A4`, `#FFD448` | Retired from strict-fog map |
| `tile_bldg_townhall` | Town Hall / Municipality | Civic Building (`townhall`, `public_building`) | Legacy tile art; not served | `#A83238`, `#D85458`, `#FFD448` | Retired from strict-fog map |
| `tile_bldg_market` | Market / Store | Civic Building (`shop=supermarket`, `bakery`, `mall`) | Legacy tile art; not served | `#DF782C`, `#E03C3C`, `#FFF6E0` | Retired from strict-fog map |
| `tile_bldg_farm` | Farm / Barn & Silo | Farm Building (`landuse=farmyard`, `building=farm/barn`) | Legacy tile art; not served | `#D89A3E`, `#C44A3C`, `#3C9E64` | Retired from strict-fog map |
| `res_tree_oak` | Choppable Oak Tree | Wood Resource | Interactive overlay | `#1E6B34`, `#3CA84C`, `#78DC62` | Approved & Integrated |
| `res_tree_pine` | Choppable Pine Cluster | Wood Resource | Interactive overlay | `#1C5E4E`, `#2E8C6E`, `#62C492` | Approved & Integrated |
| `res_rock_boulder` | Stone Boulder Outcrop | Stone Resource | Interactive overlay | `#566474`, `#8A9CAE`, `#D2DEE8` | Approved & Integrated |
| `res_rock_quarry` | Limestone Mineral Vein | Stone Resource | Interactive overlay | `#8E948C`, `#E4E6DE`, `#FFB830` | Approved & Integrated |
| `res_food_wheat` | Golden Wheat Patch | Food Resource | Interactive overlay | `#B87A14`, `#E6A622`, `#FCD856` | Approved & Integrated |
| `res_food_berries` | Berry Bush (Food) | Food Resource | Interactive overlay | `#2C863E`, `#52BE54`, `#E83A52` | Approved & Integrated |
| `res_food_cow` | Grazing Dutch Cow | Food Resource | Interactive overlay | `#FFFFFF`, `#2C2826`, `#F4A2B0` | Approved & Integrated |
| `res_food_fish` | Canal Fishing Spot | Food & Random Luck | Interactive overlay | `#2CA8E0`, `#88EAFF`, `#E43B3B` | Approved & Integrated |
| `res_science_study` | Civic Study Spot | Science (`library`/`school`/`church`) | Interactive overlay | `#2488F0`, `#5CE4FF`, `#F6ECD4` | Approved & Integrated |
| `res_harvest_ready` | Harvest Ready Pip | Resource Status | Hex corner badge | `#FFE248`, `#78DC62`, `#3E2A1A` | Approved & Integrated |
| `find_rare_relic` | Rare Relic (Exclusive) | Rare Finding | Interactive overlay | `#E01E68`, `#FF629C`, `#FFD84A` | Approved & Integrated |
| `find_ancient_ruin` | Ancient Ruin (Co-op) | Rare Finding | Interactive overlay | `#7C38C8`, `#B878F8`, `#D6CEDC` | Approved & Integrated |
| `find_resource_cache` | Treasure Chest (Co-op) | Rare Finding | Interactive overlay | `#D88A1E`, `#FFD448`, `#2AD8E8` | Approved & Integrated |
| `struct_hut` | Home Hut (Lv.1, Caveman Shelter) | Structure | Interactive overlay | `#D0985C`, `#9A8A76`, `#FF8622` | Approved & Integrated |
| `struct_hut_lv2` | Home Homestead (Lv.2) | Structure | Interactive overlay | `#D45B3E`, `#F07C56`, `#E8B848` | Approved & Integrated |
| `struct_hut_lv3` | Home Lodge (Lv.3) | Structure | Interactive overlay | `#2A7A5E`, `#46A882`, `#5CE4FF` | Approved & Integrated |
| `struct_hut_lv4` | Home Citadel (Lv.4) | Structure | Interactive overlay | `#F4EEE0`, `#286EE0`, `#FFD448` | Approved & Integrated |
| `struct_hut_lv5` | Home Grand Manor (Lv.5) | Structure | Interactive overlay | `#E8DAC0`, `#8E2846`, `#FFD448` | Approved & Integrated |
| `struct_hut_lv6` | Home Starlight Sanctuary (Lv.6) | Structure | Interactive overlay | `#F6F2E8`, `#3B4EC8`, `#5CE4FF` | Approved & Integrated |
| `struct_farm` | Polder Farm (Active) | Structure | Interactive overlay | `#C84E3C`, `#52B242`, `#F4C244` | Approved & Integrated |
| `struct_farm_lv2` | Windmill Estate (Lv.2) | Structure | Tech / Upgrade art | `#D89A3E`, `#C84E3C`, `#FFE074` | Approved & Integrated |
| `struct_farm_lv3` | Greenhouse Complex (Lv.3) | Structure | Tech / Upgrade art | `#5CE4FF`, `#46A868`, `#B85A3A` | Approved & Integrated |
| `struct_workshop_lv1` | Timber Lumber Mill (Lv.1) | Structure | Interactive overlay | `#B85234`, `#8C5832`, `#4BA8E0` | Approved & Integrated |
| `struct_workshop_lv2` | Steam Factory (Lv.2) | Structure | Interactive overlay | `#B84438`, `#D89A32`, `#88847C` | Approved & Integrated |
| `struct_workshop_lv3` | Solar Fab (Lv.3) | Structure | Tech / Upgrade art | `#286EE0`, `#48C872`, `#FFD448` | Approved & Integrated |
| `struct_warehouse_lv1` | Warehouse Storehouse (Lv.1) | Structure | Interactive overlay (+ `xmas_struct_warehouse_lv1`) | `#B87A42`, `#7C5230`, `#E2C082` | Approved & Integrated |
| `struct_warehouse_lv2` | Grand Depot (Lv.2) | Structure | Interactive overlay (+ `xmas_struct_warehouse_lv2`) | `#D8CEB8`, `#9A6234`, `#FFD448` | Approved & Integrated |
| `struct_power_lv1`–`lv4` | Power Plant Line (Boiler, Coal Station, Solar & Battery, Starlight Core) | Structure | Electricity grid generation & battery storage | `#A86234`, `#B84E3C`, `#286EE0`, `#5CE4FF` | Approved & Integrated |
| `res_ore_coal` / `hud_coal` | Coal Ore Seam & Coal HUD Icon | Overlay / HUD | Weekly rotating `ore_coal` nodes & HUD/Market icon | `#2C3038`, `#5A6270`, `#F09030` | Approved & Integrated |
| `calamity_lice`–`calamity_storm` | 9 Fairy-Tale Calamity Badges (`lice`, `gremlins`, `locusts`, `gnomes`, `beaver`, `gale`, `ducks`, `driftwood`, `storm`) | Overlay Badge | Floating above afflicted structures + Calamity sheet card | `#FFD448`, `#8E44AD`, `#3E2A1A` | Approved & Integrated |
| `calamity_lightning` | Lightning Gremlins / Boiler Jam | Overlay Badge | Floating above afflicted `power_plant` structures | `#FFD448`, `#5E35B1`, `#5CE4FF` | Approved & Integrated |
| `struct_academy_lv1` | Village School & Chapel | Structure | Interactive overlay | `#F0E4C8`, `#4A78B8`, `#FFD448` | Approved & Integrated |
| `struct_academy_lv2` | Grand University (Lv.2) | Structure | Interactive overlay | `#F2E4C2`, `#3A6CA8`, `#FFD448` | Approved & Integrated |
| `struct_academy_lv3` | Research Institute (Lv.3) | Structure | Tech / Upgrade art | `#D88A44`, `#3A6CA8`, `#5CE4FF` | Approved & Integrated |
| `struct_harbor_lv1` | Canal Pier & Dock | Structure | Interactive overlay | `#A86E3E`, `#D84838`, `#3CA8E0` | Approved & Integrated |
| `struct_harbor_lv2` | Canal Lock & Tollhouse | Structure | Interactive overlay | `#B85A3A`, `#3CA4E0`, `#FFD448` | Approved & Integrated |
| `struct_harbor_lv3` | Hydro Grid (Lv.3) | Structure | Tech / Upgrade art | `#38A8E0`, `#5CE4FF`, `#FFD448` | Approved & Integrated |
| `struct_market` | Market / Trading Stall | Structure | Interactive overlay | `#D84438`, `#FAF0D2`, `#FFD448` | Approved & Integrated |
| `struct_market_lv2` | Guild Exchange (Lv.2) | Structure | Tech / Upgrade art | `#C84838`, `#E8DAC0`, `#FFD448` | Approved & Integrated |
| `struct_market_lv3` | World Exchange (Lv.3) | Structure | Tech / Upgrade art | `#2E9E9E`, `#FFD448`, `#F6F2E8` | Approved & Integrated |
| `struct_watchtower` | Watchtower (Active) | Structure | Interactive overlay | `#246CE0`, `#68A8FF`, `#DFD6C2` | Approved & Integrated |
| `struct_watchtower_lv2` | Stone Keep (Lv.2) | Structure | Interactive overlay | `#C8C2B4`, `#246CE0`, `#FFB830` | Approved & Integrated |
| `struct_watchtower_lv3` | Radar Tower (Lv.3) | Structure | Tech / Upgrade art | `#246CE0`, `#5CE4FF`, `#FFD448` | Approved & Integrated |
| `struct_outpost` | Outpost (Active) | Structure | Interactive overlay | `#D83838`, `#FFD448`, `#9E6636` | Approved & Integrated |
| `struct_outpost_lv2` | Walled Burgh (Lv.2) | Structure | Interactive overlay | `#DFD4BE`, `#C83E38`, `#FFD448` | Approved & Integrated |
| `struct_outpost_lv3` | Rail Station (Lv.3) | Structure | Tech / Upgrade art | `#B84438`, `#8CE4FF`, `#FFD448` | Approved & Integrated |
| `struct_monument` | Monument (Active) | Structure | Interactive overlay | `#F6F2E4`, `#30A8FF`, `#96E2FF` | Approved & Integrated |
| `struct_monument_lv2` | Civic Hall / Cathedral | Structure | Interactive overlay | `#FFF4DA`, `#E0A422`, `#C84248` | Approved & Integrated |
| `struct_monument_lv3` | Horizon Spire (Lv.3) | Structure | Tech / Upgrade art | `#FFF6DC`, `#5CE4FF`, `#FFD448` | Approved & Integrated |
| `struct_tavern_lv1` | Roadside Inn (Lv.1) | Structure | Interactive overlay | `#D87A38`, `#F2E2BE`, `#FFD448` | Approved & Integrated |
| `struct_tavern_lv2` | Grand Tavern (Lv.2) | Structure | Tech / Upgrade art | `#B84438`, `#E8B848`, `#FFE27A` | Approved & Integrated |
| `struct_tavern_lv3` | Wayfarer's Guildhall (Lv.3) | Structure | Tech / Upgrade art | `#2E5CA8`, `#FFD448`, `#5CE4FF` | Approved & Integrated |
| `wonder_great_windmill` | The Great Windmill (Wonder) | Structure | Co-op Wonder | `#D89A3E`, `#C84E3C`, `#FFD448` | Approved & Integrated |
| `wonder_grand_observatory` | Grand Observatory (Wonder) | Structure | Co-op Wonder | `#3878D0`, `#F6ECD4`, `#FFD448` | Approved & Integrated |
| `wonder_horizon_spire` | The Horizon Spire (Wonder) | Structure | Co-op Wonder | `#FFF6DC`, `#FFD448`, `#5CE4FF` | Approved & Integrated |
| `struct_building` | Under Construction | Structure | Interactive overlay | `#F08020`, `#FFA840`, `#C48A48` | Approved & Integrated |
| `hud_food` | Food - Baguette (HUD) | HUD Micro-Icon (golden scored baguette) | Top bar & sheets | `#D98A2B`, `#F2B642`, `#FFF3C8` | Approved & Integrated |
| `hud_wood` | Wood - Logs (HUD) | HUD Micro-Icon (3 stacked side/3-4 logs + leaf) | Top bar & sheets | `#965E32`, `#E8BE82`, `#58C848` | Approved & Integrated |
| `hud_stone` | Stone (HUD) | HUD Micro-Icon | Top bar & sheets | `#566474`, `#8A9CAE`, `#D2DEE8` | Approved & Integrated |
| `hud_science` | Science (HUD) | HUD Micro-Icon | Top bar & sheets | `#2488F0`, `#5CE4FF`, `#FFFFFF` | Approved & Integrated |
| `hud_coin` | Coins (HUD) | HUD Micro-Icon (embossed gold coin) | Top bar & market sheets | `#FFD448`, `#E09A1E`, `#FFF8D8` | Approved & Integrated |
| `hud_era` | Era Score (HUD) | HUD Micro-Icon | Top bar & sheets | `#FFD448`, `#E09A1E`, `#FFF8D8` | Approved & Integrated |
| `hud_hub` | Town Hub Lantern (FAB) | HUD Micro-Icon | Map FAB & Tech Tree | `#E8783A`, `#FFD864`, `#4A2E1A` | Approved & Integrated |
| `hud_tech` | Tech Scroll & Astrolabe | HUD Micro-Icon | Map FAB & Tech Tree | `#F4E2B8`, `#3888E0`, `#FFD448` | Approved & Integrated |
| `player_self` | Player Beacon & Compass | Player Marker | Top-most map overlay | `#1E88E5`, `#FFB300`, `#FFFFFF` | Approved & Integrated |
| `player_ally` | Teammate Pawn | Player Marker | Map overlay | `#00B894`, `#4CE0B8`, `#FFE6A8` | Approved & Integrated |
| `kin_elf_t1`–`kin_elf_t4` | Woodland Elf (Tiers 1–4) | Kin Avatar (4 Era Tiers) | Self & Ally marker | `#2E9E52`, `#FFD448`, `#8CE266` | Approved & Integrated |
| `kin_dwarf_t1`–`kin_dwarf_t4` | Hearth Dwarf (Tiers 1–4) | Kin Avatar (4 Era Tiers) | Self & Ally marker | `#C85A38`, `#E0A838`, `#9EA7AD` | Approved & Integrated |
| `kin_halfling_t1`–`kin_halfling_t4` | Polder Halfling (Tiers 1–4) | Kin Avatar (4 Era Tiers) | Self & Ally marker | `#E8A838`, `#D84238`, `#FFF0C8` | Approved & Integrated |
| `kin_riverkin_t1`–`kin_riverkin_t4` | Riverkin (Tiers 1–4) | Kin Avatar (4 Era Tiers) | Self & Ally marker | `#2AA8C8`, `#F06A52`, `#9EE8E8` | Approved & Integrated |
| `kin_arcankin_t1`–`kin_arcankin_t4` | Arcankin (Tiers 1–4) | Kin Avatar (4 Era Tiers) | Self & Ally marker | `#4840A8`, `#4CE0FF`, `#FFD448` | Approved & Integrated |
| `kin_orc_t1`–`kin_orc_t4` | Vanguard Orc (Tiers 1–4) | Kin Avatar (4 Era Tiers) | Self & Ally marker | `#C83838`, `#C48838`, `#6EA454` | Approved & Integrated |

---

## Integration Summary

1. **Strict-fog terrain**: No `tile_*` environment sprite is baked into or served as a map tile. Terrain fill comes only from active authenticated hex DTOs; unknown/shrouded terrain is neutral opaque fog.
2. **Fixed neighborhood harvest overlays**: Existing `res_*` sprites render only on active DB-backed resource nodes and hide during cooldown.
3. **Findings and co-op structures**: Existing category pins and `struct_*` sprites render only for requester-visible active cells. Hidden cached objects are removed.

The legacy `tile_house_*`, `tile_bldg_*`, and tile greenery entries above are retained only as an art-catalog record, not as current map integrations.

---

## Hand-Crafted Finding Pins & 31 Collectible Relic Vault Sprites (`docs/art/relics/`)

All 34 `256×256` RGBA sprites under `docs/art/relics/` are bundled in `android/app/src/main/res/drawable-nodpi/`:
* **Standardized Category Map Pins (3)**: `relic_treasure_chest` (`resource_cache`), `relic_ancient_ruin_pedestal` (`ancient_ruin` & UI fallback), `relic_golden_crown_pin` (`rare_relic`).
* **Unique Collectible Relic Vault Sprites (31)**: `relic_amber_pendant_necklace`, `relic_ancient_hourglass`, `relic_bronze_bell`, `relic_bronze_skeleton_key`, `relic_bronze_spyglass`, `relic_canal_compass`, `relic_cartographers_astrolabe`, `relic_carved_oak_shield`, `relic_copper_kettle`, `relic_cyan_crystal_prism`, `relic_delft_blue_vase`, `relic_emerald_signet_ring`, `relic_golden_compass`, `relic_golden_river_chalice`, `relic_golden_sickle`, `relic_golden_tulip`, `relic_iron_gauntlet`, `relic_leather_grimoire`, `relic_monk_rosary`, `relic_mossy_stone_sundial`, `relic_obsidian_arrowhead`, `relic_pewter_tankard`, `relic_polder_plowshare`, `relic_polder_windmill_crest`, `relic_quill_and_inkwell`, `relic_scholars_ancient_scroll`, `relic_scout_cloak`, `relic_silver_wayfarer_lantern`, `relic_viking_horn`, `relic_wind_vane`, `relic_winged_boots`.
