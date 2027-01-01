import math
from dataclasses import dataclass
from pathlib import Path
import random
import sys

from PIL import Image, ImageDraw, ImageFilter, ImageFont

OUTLINE = (62, 42, 26, 255)          # Unified warm storybook brown #3E2A1A
SHADOW_COL = (56, 134, 46, 130)      # Soft emerald turf shadow #38862E
GRASS_BG = (110, 198, 74)            # Exact storybook cel-art tile base green #6EC64A


@dataclass(frozen=True)
class SpriteSpec:
    id: str
    name: str
    category: str
    role: str
    palette_hex: tuple[str, str, str]
    has_ground: bool
    draw_fn_name: str


SPECS: list[SpriteSpec] = [
    # 1. Tile-Baked Environment (baked directly onto map tiles, non-interactive)
    SpriteSpec("tile_house_red", "Hyrule Cottage (Crimson)", "1. Tile-Baked Environment (Houses & Greenery on Map Tiles)", "TILE", ("#D94E3E", "#F27B58", "#FAF0D2"), True, "draw_tile_house_red"),
    SpriteSpec("tile_house_blue", "Canal House (Cobalt)", "1. Tile-Baked Environment (Houses & Greenery on Map Tiles)", "TILE", ("#3886D8", "#6CB4F4", "#FAF0D2"), True, "draw_tile_house_blue"),
    SpriteSpec("tile_house_ochre", "Baker's Cottage (Ochre)", "1. Tile-Baked Environment (Houses & Greenery on Map Tiles)", "TILE", ("#E29D34", "#F8C458", "#FAF0D2"), True, "draw_tile_house_ochre"),
    SpriteSpec("tile_bush_round", "Hyrule Hedge Bush", "1. Tile-Baked Environment (Houses & Greenery on Map Tiles)", "TILE", ("#2C863E", "#52BE54", "#8CE266"), True, "draw_tile_bush_round"),
    SpriteSpec("tile_tulips_mix", "Dutch Tulip Patch", "1. Tile-Baked Environment (Houses & Greenery on Map Tiles)", "TILE", ("#E63B56", "#FFD638", "#D44EC8"), True, "draw_tile_tulips_mix"),
    SpriteSpec("tile_wildflowers", "Meadow Daisies & Tufts", "1. Tile-Baked Environment (Houses & Greenery on Map Tiles)", "TILE", ("#4B9B32", "#FFF9D6", "#FFE45E"), True, "draw_tile_wildflowers"),

    # 1b. Tile-Baked Landmark Buildings (Libraries/Schools, Churches, Municipality, Stores, Farms)
    SpriteSpec("tile_bldg_academy", "Academy / Library", "1b. Tile-Baked Landmark Buildings (Civic, Market, Farm)", "TILE", ("#366C9C", "#5A98CA", "#F6ECD4"), True, "draw_tile_bldg_academy"),
    SpriteSpec("tile_bldg_church", "Church / Cathedral", "1b. Tile-Baked Landmark Buildings (Civic, Market, Farm)", "TILE", ("#5C5278", "#8478A4", "#FFD448"), True, "draw_tile_bldg_church"),
    SpriteSpec("tile_bldg_townhall", "Town Hall / Municipality", "1b. Tile-Baked Landmark Buildings (Civic, Market, Farm)", "TILE", ("#A83238", "#D85458", "#FFD448"), True, "draw_tile_bldg_townhall"),
    SpriteSpec("tile_bldg_market", "Market / Store", "1b. Tile-Baked Landmark Buildings (Civic, Market, Farm)", "TILE", ("#DF782C", "#E03C3C", "#FFF6E0"), True, "draw_tile_bldg_market"),
    SpriteSpec("tile_bldg_farm", "Farm / Barn & Silo", "1b. Tile-Baked Landmark Buildings (Civic, Market, Farm)", "TILE", ("#D89A3E", "#C44A3C", "#3C9E64"), True, "draw_tile_bldg_farm"),

    # 2. Harvestable Resource Overlays (chop trees, mine rocks, reap wheat, forage berries, tend cows, fish, study)
    SpriteSpec("res_tree_oak", "Choppable Oak Tree", "2. Interactive Harvest Overlays (Wood, Stone, Food, Fishing & Study)", "OVERLAY", ("#1E6B34", "#3CA84C", "#78DC62"), True, "draw_res_tree_oak"),
    SpriteSpec("res_tree_pine", "Choppable Pine Cluster", "2. Interactive Harvest Overlays (Wood, Stone, Food, Fishing & Study)", "OVERLAY", ("#1C5E4E", "#2E8C6E", "#62C492"), True, "draw_res_tree_pine"),
    SpriteSpec("res_rock_boulder", "Stone Boulder Outcrop", "2. Interactive Harvest Overlays (Wood, Stone, Food, Fishing & Study)", "OVERLAY", ("#566474", "#8A9CAE", "#D2DEE8"), True, "draw_res_rock_boulder"),
    SpriteSpec("res_rock_quarry", "Limestone Mineral Vein", "2. Interactive Harvest Overlays (Wood, Stone, Food, Fishing & Study)", "OVERLAY", ("#8E948C", "#E4E6DE", "#FFB830"), True, "draw_res_rock_quarry"),
    SpriteSpec("res_ore_coal", "Coal Ore Seam", "2. Interactive Harvest Overlays (Wood, Stone, Food, Fishing & Study)", "OVERLAY", ("#2C3038", "#5A6270", "#F09030"), True, "draw_res_ore_coal"),
    SpriteSpec("res_food_wheat", "Golden Wheat Patch", "2. Interactive Harvest Overlays (Wood, Stone, Food, Fishing & Study)", "OVERLAY", ("#B87A14", "#E6A622", "#FCD856"), True, "draw_res_food_wheat"),
    SpriteSpec("res_food_berries", "Berry Bush (Food)", "2. Interactive Harvest Overlays (Wood, Stone, Food, Fishing & Study)", "OVERLAY", ("#2C863E", "#52BE54", "#E83A52"), True, "draw_res_food_berries"),
    SpriteSpec("res_food_cow", "Grazing Dutch Cow", "2. Interactive Harvest Overlays (Wood, Stone, Food, Fishing & Study)", "OVERLAY", ("#FFFFFF", "#2C2826", "#F4A2B0"), True, "draw_res_food_cow"),
    SpriteSpec("res_food_fish", "Canal Fishing Spot", "2. Interactive Harvest Overlays (Wood, Stone, Food, Fishing & Study)", "OVERLAY", ("#2CA8E0", "#88EAFF", "#E43B3B"), False, "draw_res_food_fish"),
    SpriteSpec("res_science_study", "Civic Study Spot", "2. Interactive Harvest Overlays (Wood, Stone, Food, Fishing & Study)", "OVERLAY", ("#2488F0", "#5CE4FF", "#F6ECD4"), True, "draw_res_science_study"),
    SpriteSpec("res_harvest_ready", "Harvest Ready Pip", "2. Interactive Harvest Overlays (Wood, Stone, Food, Fishing & Study)", "OVERLAY", ("#FFE248", "#78DC62", "#3E2A1A"), False, "draw_res_harvest_ready"),

    # 3. Rare Findings Overlays (3-5x sparser, distinct jewel hues)
    SpriteSpec("find_rare_relic", "Rare Relic (Exclusive)", "3. Rare Findings Overlays (3-5x Sparser Jewel Tokens)", "FINDING", ("#E01E68", "#FF629C", "#FFD84A"), True, "draw_find_rare_relic"),
    SpriteSpec("find_ancient_ruin", "Ancient Ruin (Co-op)", "3. Rare Findings Overlays (3-5x Sparser Jewel Tokens)", "FINDING", ("#7C38C8", "#B878F8", "#D6CEDC"), True, "draw_find_ancient_ruin"),
    SpriteSpec("find_resource_cache", "Treasure Chest (Co-op)", "3. Rare Findings Overlays (3-5x Sparser Jewel Tokens)", "FINDING", ("#D88A1E", "#FFD448", "#2AD8E8"), True, "draw_find_resource_cache"),

    # 4. Co-op Faction Structures
    SpriteSpec("struct_hut", "Home Hut (Active)", "4. Co-op Faction Structures", "STRUCTURE", ("#E6A832", "#C47E1E", "#52BE54"), True, "draw_struct_hut"),
    SpriteSpec("struct_hut_lv2", "Home Homestead (Lv.2)", "4. Co-op Faction Structures", "STRUCTURE", ("#D45B3E", "#F07C56", "#E8B848"), True, "draw_struct_hut_lv2"),
    SpriteSpec("struct_hut_lv3", "Home Lodge (Lv.3)", "4. Co-op Faction Structures", "STRUCTURE", ("#2A7A5E", "#46A882", "#5CE4FF"), True, "draw_struct_hut_lv3"),
    SpriteSpec("struct_hut_lv4", "Home Citadel (Lv.4)", "4. Co-op Faction Structures", "STRUCTURE", ("#F4EEE0", "#286EE0", "#FFD448"), True, "draw_struct_hut_lv4"),
    SpriteSpec("struct_hut_lv5", "Home Grand Manor (Lv.5)", "4. Co-op Faction Structures", "STRUCTURE", ("#E8DAC0", "#8E2846", "#FFD448"), True, "draw_struct_hut_lv5"),
    SpriteSpec("struct_hut_lv6", "Home Starlight Sanctuary (Lv.6)", "4. Co-op Faction Structures", "STRUCTURE", ("#F6F2E8", "#3B4EC8", "#5CE4FF"), True, "draw_struct_hut_lv6"),
    SpriteSpec("struct_farm", "Polder Farm (Active)", "4. Co-op Faction Structures", "STRUCTURE", ("#C84E3C", "#52B242", "#F4C244"), True, "draw_struct_farm"),
    SpriteSpec("struct_farm_lv2", "Windmill Estate (Lv.2)", "4. Co-op Faction Structures", "STRUCTURE", ("#D89A3E", "#C84E3C", "#FFE074"), True, "draw_struct_farm_lv2"),
    SpriteSpec("struct_farm_lv3", "Greenhouse Complex (Lv.3)", "4. Co-op Faction Structures", "STRUCTURE", ("#5CE4FF", "#46A868", "#B85A3A"), True, "draw_struct_farm_lv3"),
    SpriteSpec("struct_workshop_lv1", "Timber Lumber Mill (Lv.1)", "4. Co-op Faction Structures", "STRUCTURE", ("#B85234", "#8C5832", "#4BA8E0"), True, "draw_struct_workshop_lv1"),
    SpriteSpec("struct_workshop_lv2", "Steam Factory (Lv.2)", "4. Co-op Faction Structures", "STRUCTURE", ("#B84438", "#D89A32", "#88847C"), True, "draw_struct_workshop_lv2"),
    SpriteSpec("struct_workshop_lv3", "Solar Fab (Lv.3)", "4. Co-op Faction Structures", "STRUCTURE", ("#286EE0", "#48C872", "#FFD448"), True, "draw_struct_workshop_lv3"),
    SpriteSpec("struct_warehouse_lv1", "Warehouse Storehouse (Lv.1)", "4. Co-op Faction Structures", "STRUCTURE", ("#B87A42", "#7C5230", "#E2C082"), True, "draw_struct_warehouse_lv1"),
    SpriteSpec("struct_warehouse_lv2", "Grand Depot (Lv.2)", "4. Co-op Faction Structures", "STRUCTURE", ("#D8CEB8", "#9A6234", "#FFD448"), True, "draw_struct_warehouse_lv2"),
    SpriteSpec("struct_power_lv1", "Wood-Fired Boiler (Lv.1)", "4. Co-op Faction Structures", "STRUCTURE", ("#A86234", "#D87A30", "#686C74"), True, "draw_struct_power_lv1"),
    SpriteSpec("struct_power_lv2", "Coal Power Station (Lv.2)", "4. Co-op Faction Structures", "STRUCTURE", ("#B84E3C", "#3A404A", "#FFD448"), True, "draw_struct_power_lv2"),
    SpriteSpec("struct_power_lv3", "Solar Array & Battery (Lv.3)", "4. Co-op Faction Structures", "STRUCTURE", ("#286EE0", "#5CE4FF", "#48C872"), True, "draw_struct_power_lv3"),
    SpriteSpec("struct_power_lv4", "Starlight Core (Lv.4)", "4. Co-op Faction Structures", "STRUCTURE", ("#5CE4FF", "#FFD448", "#FFF8E4"), True, "draw_struct_power_lv4"),
    SpriteSpec("struct_academy_lv1", "Village School & Chapel", "4. Co-op Faction Structures", "STRUCTURE", ("#F0E4C8", "#4A78B8", "#FFD448"), True, "draw_struct_academy_lv1"),
    SpriteSpec("struct_academy_lv2", "Grand University (Lv.2)", "4. Co-op Faction Structures", "STRUCTURE", ("#F2E4C2", "#3A6CA8", "#FFD448"), True, "draw_struct_academy_lv2"),
    SpriteSpec("struct_academy_lv3", "Research Institute (Lv.3)", "4. Co-op Faction Structures", "STRUCTURE", ("#D88A44", "#3A6CA8", "#5CE4FF"), True, "draw_struct_academy_lv3"),
    SpriteSpec("struct_harbor_lv1", "Canal Pier & Dock", "4. Co-op Faction Structures", "STRUCTURE", ("#A86E3E", "#D84838", "#3CA8E0"), True, "draw_struct_harbor_lv1"),
    SpriteSpec("struct_harbor_lv2", "Canal Lock & Tollhouse", "4. Co-op Faction Structures", "STRUCTURE", ("#B85A3A", "#3CA4E0", "#FFD448"), True, "draw_struct_harbor_lv2"),
    SpriteSpec("struct_harbor_lv3", "Hydro Grid (Lv.3)", "4. Co-op Faction Structures", "STRUCTURE", ("#38A8E0", "#5CE4FF", "#FFD448"), True, "draw_struct_harbor_lv3"),
    SpriteSpec("struct_market", "Market / Trading Stall", "4. Co-op Faction Structures", "STRUCTURE", ("#D84438", "#FAF0D2", "#FFD448"), True, "draw_struct_market"),
    SpriteSpec("struct_market_lv2", "Guild Exchange (Lv.2)", "4. Co-op Faction Structures", "STRUCTURE", ("#C84838", "#E8DAC0", "#FFD448"), True, "draw_struct_market_lv2"),
    SpriteSpec("struct_market_lv3", "World Exchange (Lv.3)", "4. Co-op Faction Structures", "STRUCTURE", ("#2E9E9E", "#FFD448", "#F6F2E8"), True, "draw_struct_market_lv3"),
    SpriteSpec("struct_watchtower", "Watchtower (Active)", "4. Co-op Faction Structures", "STRUCTURE", ("#246CE0", "#68A8FF", "#DFD6C2"), True, "draw_struct_watchtower"),
    SpriteSpec("struct_watchtower_lv2", "Stone Keep (Lv.2)", "4. Co-op Faction Structures", "STRUCTURE", ("#C8C2B4", "#246CE0", "#FFB830"), True, "draw_struct_watchtower_lv2"),
    SpriteSpec("struct_watchtower_lv3", "Radar Tower (Lv.3)", "4. Co-op Faction Structures", "STRUCTURE", ("#246CE0", "#5CE4FF", "#FFD448"), True, "draw_struct_watchtower_lv3"),
    SpriteSpec("struct_outpost", "Outpost (Active)", "4. Co-op Faction Structures", "STRUCTURE", ("#D83838", "#FFD448", "#9E6636"), True, "draw_struct_outpost"),
    SpriteSpec("struct_outpost_lv2", "Walled Burgh (Lv.2)", "4. Co-op Faction Structures", "STRUCTURE", ("#DFD4BE", "#C83E38", "#FFD448"), True, "draw_struct_outpost_lv2"),
    SpriteSpec("struct_outpost_lv3", "Rail Station (Lv.3)", "4. Co-op Faction Structures", "STRUCTURE", ("#B84438", "#8CE4FF", "#FFD448"), True, "draw_struct_outpost_lv3"),
    SpriteSpec("struct_monument", "Monument (Active)", "4. Co-op Faction Structures", "STRUCTURE", ("#F6F2E4", "#30A8FF", "#96E2FF"), True, "draw_struct_monument"),
    SpriteSpec("struct_monument_lv2", "Civic Hall / Cathedral", "4. Co-op Faction Structures", "STRUCTURE", ("#FFF4DA", "#E0A422", "#C84248"), True, "draw_struct_monument_lv2"),
    SpriteSpec("struct_monument_lv3", "Horizon Spire (Lv.3)", "4. Co-op Faction Structures", "STRUCTURE", ("#FFF6DC", "#5CE4FF", "#FFD448"), True, "draw_struct_monument_lv3"),
    SpriteSpec("struct_tavern_lv1", "Roadside Inn (Lv.1)", "4. Co-op Faction Structures", "STRUCTURE", ("#D87A38", "#F2E2BE", "#FFD448"), True, "draw_struct_tavern_lv1"),
    SpriteSpec("struct_tavern_lv2", "Grand Tavern (Lv.2)", "4. Co-op Faction Structures", "STRUCTURE", ("#B84438", "#E8B848", "#FFE27A"), True, "draw_struct_tavern_lv2"),
    SpriteSpec("struct_tavern_lv3", "Wayfarer's Guildhall (Lv.3)", "4. Co-op Faction Structures", "STRUCTURE", ("#2E5CA8", "#FFD448", "#5CE4FF"), True, "draw_struct_tavern_lv3"),
    SpriteSpec("wonder_great_windmill", "The Great Windmill (Wonder)", "4. Co-op Faction Structures", "STRUCTURE", ("#D89A3E", "#C84E3C", "#FFD448"), True, "draw_wonder_great_windmill"),
    SpriteSpec("wonder_grand_observatory", "Grand Observatory (Wonder)", "4. Co-op Faction Structures", "STRUCTURE", ("#3878D0", "#F6ECD4", "#FFD448"), True, "draw_wonder_grand_observatory"),
    SpriteSpec("wonder_horizon_spire", "The Horizon Spire (Wonder)", "4. Co-op Faction Structures", "STRUCTURE", ("#FFF6DC", "#FFD448", "#5CE4FF"), True, "draw_wonder_horizon_spire"),
    SpriteSpec("struct_building", "Under Construction", "4. Co-op Faction Structures", "STRUCTURE", ("#F08020", "#FFA840", "#C48A48"), True, "draw_struct_building"),

    # 4b. Fairy-Tale Calamity Overlay Badges (9 sprites)
    SpriteSpec("calamity_lice", "Royal Head Lice Outbreak", "4b. Calamity Overlay Badges", "OVERLAY", ("#FFD448", "#8E44AD", "#FFFDF4"), True, "draw_calamity_lice"),
    SpriteSpec("calamity_gremlins", "Runaway Ink Gremlins", "4b. Calamity Overlay Badges", "OVERLAY", ("#2C3E50", "#5E35B1", "#FFEB3B"), True, "draw_calamity_gremlins"),
    SpriteSpec("calamity_locusts", "Hungry Polder Locusts", "4b. Calamity Overlay Badges", "OVERLAY", ("#689F38", "#CDDC39", "#3E2A1A"), True, "draw_calamity_locusts"),
    SpriteSpec("calamity_gnomes", "Cabbage-Stealing Gnomes", "4b. Calamity Overlay Badges", "OVERLAY", ("#D84438", "#68B84E", "#FFF0D4"), True, "draw_calamity_gnomes"),
    SpriteSpec("calamity_beaver", "Beaver Dam in Waterwheel", "4b. Calamity Overlay Badges", "OVERLAY", ("#8D5524", "#C68642", "#4BA8E0"), True, "draw_calamity_beaver"),
    SpriteSpec("calamity_gale", "Gale-Twisted Sails", "4b. Calamity Overlay Badges", "OVERLAY", ("#80DEEA", "#FFFFFF", "#68B84E"), True, "draw_calamity_gale"),
    SpriteSpec("calamity_ducks", "Grumpy Duck Blockade", "4b. Calamity Overlay Badges", "OVERLAY", ("#FFD448", "#F57C00", "#3CA8E0"), True, "draw_calamity_ducks"),
    SpriteSpec("calamity_driftwood", "Driftwood Lock Jam", "4b. Calamity Overlay Badges", "OVERLAY", ("#795548", "#A1887F", "#4CAF50"), True, "draw_calamity_driftwood"),
    SpriteSpec("calamity_storm", "Polder Storm", "4b. Calamity Overlay Badges", "OVERLAY", ("#5E35B1", "#B39DDB", "#FFD448"), True, "draw_calamity_storm"),
    SpriteSpec("calamity_lightning", "Lightning Gremlins", "4b. Calamity Overlay Badges", "OVERLAY", ("#FFD448", "#5E35B1", "#5CE4FF"), True, "draw_calamity_lightning"),

    # 5. HUD Micro-Icons
    SpriteSpec("hud_food", "Food - Baguette (HUD)", "5. HUD Resource Icons (Color-Locked to World Sprites)", "HUD", ("#D98A2B", "#F2B642", "#FFF3C8"), False, "draw_hud_food"),
    SpriteSpec("hud_wood", "Wood - Logs (HUD)", "5. HUD Resource Icons (Color-Locked to World Sprites)", "HUD", ("#965E32", "#E8BE82", "#58C848"), False, "draw_hud_wood"),
    SpriteSpec("hud_stone", "Stone (HUD)", "5. HUD Resource Icons (Color-Locked to World Sprites)", "HUD", ("#566474", "#8A9CAE", "#D2DEE8"), False, "draw_hud_stone"),
    SpriteSpec("hud_coal", "Coal (HUD)", "5. HUD Resource Icons (Color-Locked to World Sprites)", "HUD", ("#2C3038", "#5A6270", "#F09030"), False, "draw_hud_coal"),
    SpriteSpec("hud_science", "Science (HUD)", "5. HUD Resource Icons (Color-Locked to World Sprites)", "HUD", ("#2488F0", "#5CE4FF", "#FFFFFF"), False, "draw_hud_science"),
    SpriteSpec("hud_coin", "Coins (HUD)", "5. HUD Resource Icons (Color-Locked to World Sprites)", "HUD", ("#FFD448", "#E09A1E", "#FFF8D8"), False, "draw_hud_coin"),
    SpriteSpec("hud_era", "Era Score (HUD)", "5. HUD Resource Icons (Color-Locked to World Sprites)", "HUD", ("#FFD448", "#E09A1E", "#FFF8D8"), False, "draw_hud_era"),
    SpriteSpec("hud_hub", "Town Hub Lantern (FAB)", "5. HUD Resource Icons (Color-Locked to World Sprites)", "HUD", ("#E8783A", "#FFD864", "#4A2E1A"), False, "draw_hud_hub"),
    SpriteSpec("hud_tech", "Tech Scroll & Astrolabe", "5. HUD Resource Icons (Color-Locked to World Sprites)", "HUD", ("#F4E2B8", "#3888E0", "#FFD448"), False, "draw_hud_tech"),

    # 6. Players & Beacons
    SpriteSpec("player_self", "Player Beacon & Compass", "6. Players & Compass Beacons", "PLAYER", ("#1E88E5", "#FFB300", "#FFFFFF"), True, "draw_player_self"),
    SpriteSpec("player_ally", "Teammate Pawn", "6. Players & Compass Beacons", "PLAYER", ("#00B894", "#4CE0B8", "#FFE6A8"), True, "draw_player_ally"),

    # 6b. Evolving Kin Avatars (6 Kin x 4 Era Tiers = 24 sprites)
    SpriteSpec("kin_elf_t1", "Woodland Elf T1 (Leaf Scout)", "6. Players & Compass Beacons", "PLAYER", ("#2E9E52", "#FFD448", "#8CE266"), True, "draw_kin_elf_t1"),
    SpriteSpec("kin_elf_t2", "Woodland Elf T2 (Ranger)", "6. Players & Compass Beacons", "PLAYER", ("#248646", "#FFD448", "#62C47A"), True, "draw_kin_elf_t2"),
    SpriteSpec("kin_elf_t3", "Woodland Elf T3 (Botanist)", "6. Players & Compass Beacons", "PLAYER", ("#1E7454", "#F2BE42", "#90E8A8"), True, "draw_kin_elf_t3"),
    SpriteSpec("kin_elf_t4", "Woodland Elf T4 (Solar Sage)", "6. Players & Compass Beacons", "PLAYER", ("#28C87A", "#FFE468", "#D4FFF0"), True, "draw_kin_elf_t4"),

    SpriteSpec("kin_dwarf_t1", "Hearth Dwarf T1 (Flint Miner)", "6. Players & Compass Beacons", "PLAYER", ("#C85A38", "#E0A838", "#8E5E3A"), True, "draw_kin_dwarf_t1"),
    SpriteSpec("kin_dwarf_t2", "Hearth Dwarf T2 (Forge Smith)", "6. Players & Compass Beacons", "PLAYER", ("#B84A2E", "#E8B040", "#9EA7AD"), True, "draw_kin_dwarf_t2"),
    SpriteSpec("kin_dwarf_t3", "Hearth Dwarf T3 (Engineer)", "6. Players & Compass Beacons", "PLAYER", ("#9E462C", "#F0BE4A", "#5CE4FF"), True, "draw_kin_dwarf_t3"),
    SpriteSpec("kin_dwarf_t4", "Hearth Dwarf T4 (Exo-Smith)", "6. Players & Compass Beacons", "PLAYER", ("#D85A34", "#FFD448", "#78ECFF"), True, "draw_kin_dwarf_t4"),

    SpriteSpec("kin_halfling_t1", "Polder Halfling T1 (Forager)", "6. Players & Compass Beacons", "PLAYER", ("#E8A838", "#D84238", "#78B84A"), True, "draw_kin_halfling_t1"),
    SpriteSpec("kin_halfling_t2", "Polder Halfling T2 (Miller)", "6. Players & Compass Beacons", "PLAYER", ("#F0B848", "#D84238", "#FFF0C8"), True, "draw_kin_halfling_t2"),
    SpriteSpec("kin_halfling_t3", "Polder Halfling T3 (Merchant)", "6. Players & Compass Beacons", "PLAYER", ("#D89A34", "#C83834", "#4A3A2C"), True, "draw_kin_halfling_t3"),
    SpriteSpec("kin_halfling_t4", "Polder Halfling T4 (Sky Keeper)", "6. Players & Compass Beacons", "PLAYER", ("#FFD048", "#E84840", "#FFF8D8"), True, "draw_kin_halfling_t4"),

    SpriteSpec("kin_riverkin_t1", "Riverkin T1 (Reed Fisher)", "6. Players & Compass Beacons", "PLAYER", ("#2AA8C8", "#F06A52", "#9EE8E8"), True, "draw_kin_riverkin_t1"),
    SpriteSpec("kin_riverkin_t2", "Riverkin T2 (Canal Sailor)", "6. Players & Compass Beacons", "PLAYER", ("#228AB2", "#F06A52", "#FFD878"), True, "draw_kin_riverkin_t2"),
    SpriteSpec("kin_riverkin_t3", "Riverkin T3 (Harbor Captain)", "6. Players & Compass Beacons", "PLAYER", ("#1C6E98", "#F47E5E", "#F8F2DC"), True, "draw_kin_riverkin_t3"),
    SpriteSpec("kin_riverkin_t4", "Riverkin T4 (Hydro Navigator)", "6. Players & Compass Beacons", "PLAYER", ("#30D4F0", "#FF8664", "#D8FCFF"), True, "draw_kin_riverkin_t4"),

    SpriteSpec("kin_arcankin_t1", "Arcankin T1 (Rune Shaman)", "6. Players & Compass Beacons", "PLAYER", ("#4840A8", "#4CE0FF", "#E8D8B8"), True, "draw_kin_arcankin_t1"),
    SpriteSpec("kin_arcankin_t2", "Arcankin T2 (Star Wizard)", "6. Players & Compass Beacons", "PLAYER", ("#3C369A", "#5CE4FF", "#FFD448"), True, "draw_kin_arcankin_t2"),
    SpriteSpec("kin_arcankin_t3", "Arcankin T3 (Astronomer)", "6. Players & Compass Beacons", "PLAYER", ("#343084", "#68E8FF", "#E8B848"), True, "draw_kin_arcankin_t3"),
    SpriteSpec("kin_arcankin_t4", "Arcankin T4 (Astral Sage)", "6. Players & Compass Beacons", "PLAYER", ("#5444D0", "#82F4FF", "#FFF6C8"), True, "draw_kin_arcankin_t4"),

    SpriteSpec("kin_orc_t1", "Vanguard Orc T1 (Pioneer)", "6. Players & Compass Beacons", "PLAYER", ("#C83838", "#C48838", "#6EA454"), True, "draw_kin_orc_t1"),
    SpriteSpec("kin_orc_t2", "Vanguard Orc T2 (Vanguard)", "6. Players & Compass Beacons", "PLAYER", ("#B82E2E", "#D89A38", "#D2C4B0"), True, "draw_kin_orc_t2"),
    SpriteSpec("kin_orc_t3", "Vanguard Orc T3 (Rail Marshal)", "6. Players & Compass Beacons", "PLAYER", ("#9E2A32", "#E2AE48", "#464042"), True, "draw_kin_orc_t3"),
    SpriteSpec("kin_orc_t4", "Vanguard Orc T4 (Horizon Guard)", "6. Players & Compass Beacons", "PLAYER", ("#E03E42", "#FFD448", "#88ECFF"), True, "draw_kin_orc_t4"),
]


def _with_sticker_rim(
    fg: Image.Image,
    radius_px: int = 9,
    rim_col: tuple[int, int, int, int] = (255, 253, 244, 255),
) -> Image.Image:
    alpha = fg.getchannel("A")
    dilated = alpha.filter(ImageFilter.MaxFilter(radius_px * 2 + 1))
    rim = Image.new("RGBA", fg.size, (rim_col[0], rim_col[1], rim_col[2], 0))
    rim.putalpha(dilated.point(lambda p: rim_col[3] if p > 64 else 0))
    return Image.alpha_composite(rim, fg)


def _compose_pop(
    shadow_bounds: tuple[int, int, int, int] | None,
    glow_spec: tuple[int, int, int, int, tuple[int, int, int]] | None,
    draw_fn,
    sticker_rim: bool = False,
) -> Image.Image:
    base = Image.new("RGBA", (512, 512), (0, 0, 0, 0))
    if glow_spec is not None:
        cx, cy, r_outer, r_mid, rgb = glow_spec
        gl = Image.new("RGBA", (512, 512), (0, 0, 0, 0))
        gd = ImageDraw.Draw(gl)
        gd.ellipse([cx - r_outer, cy - r_outer, cx + r_outer, cy + r_outer], fill=(rgb[0], rgb[1], rgb[2], 95))
        gd.ellipse([cx - r_mid, cy - r_mid, cx + r_mid, cy + r_mid], fill=(rgb[0], rgb[1], rgb[2], 145))
        gl = gl.filter(ImageFilter.GaussianBlur(radius=24))
        base = Image.alpha_composite(base, gl)
    if shadow_bounds is not None:
        sh = Image.new("RGBA", (512, 512), (0, 0, 0, 0))
        sd = ImageDraw.Draw(sh)
        x0, y0, x1, y1 = shadow_bounds
        sd.ellipse([x0, y0, x1, y1], fill=(24, 18, 12, 165))
        ix = int((x1 - x0) * 0.16)
        iy = int((y1 - y0) * 0.18)
        sd.ellipse([x0 + ix, y0 + iy, x1 - ix, y1 - iy], fill=(16, 12, 8, 110))
        sh = sh.filter(ImageFilter.GaussianBlur(radius=9))
        base = Image.alpha_composite(base, sh)
    fg = Image.new("RGBA", (512, 512), (0, 0, 0, 0))
    d = ImageDraw.Draw(fg)
    draw_fn(fg, d)
    if sticker_rim:
        fg = _with_sticker_rim(fg)
    combined = Image.alpha_composite(base, fg)
    return combined.resize((256, 256), Image.Resampling.LANCZOS)


def _compose_res(
    shadow_bounds: tuple[int, int, int, int],
    draw_fn,
    sticker_rim: bool = True,
) -> Image.Image:
    base = Image.new("RGBA", (512, 512), (0, 0, 0, 0))
    sh = Image.new("RGBA", (512, 512), (0, 0, 0, 0))
    sd = ImageDraw.Draw(sh)
    x0, y0, x1, y1 = shadow_bounds
    sd.ellipse([x0, y0, x1, y1], fill=(32, 22, 14, 115))
    sh = sh.filter(ImageFilter.GaussianBlur(radius=9))
    base = Image.alpha_composite(base, sh)
    fg = Image.new("RGBA", (512, 512), (0, 0, 0, 0))
    d = ImageDraw.Draw(fg)
    draw_fn(fg, d)
    if sticker_rim:
        fg = _with_sticker_rim(fg, radius_px=7)
    combined = Image.alpha_composite(base, fg)
    return combined.resize((256, 256), Image.Resampling.LANCZOS)


def _draw_sparkle(d: ImageDraw.ImageDraw, cx: int, cy: int, r: int, fill: tuple[int, int, int, int] = (255, 252, 224, 255)) -> None:
    pts = []
    for i in range(8):
        ang = math.radians(i * 45 - 90)
        rad = r if i % 2 == 0 else max(4, int(r * 0.34))
        pts.append((cx + math.cos(ang) * rad, cy + math.sin(ang) * rad))
    d.polygon(pts, fill=fill)
    d.line(pts + [pts[0]], fill=OUTLINE, width=4)


def _draw_pin_backdrop(
    d: ImageDraw.ImageDraw,
    cx: int,
    cy: int,
    r: int,
    tip_y: int,
    face_fill: tuple[int, int, int, int],
    bevel_fill: tuple[int, int, int, int],
    top_highlight: tuple[int, int, int, int],
) -> None:
    rim_col = (255, 253, 244, 255)
    # 1. Outer bright white-cream sticker silhouette (circle + teardrop pointer)
    pad = 16
    tip_poly_outer = [(cx - int(r * 0.50), cy + int(r * 0.62)), (cx, tip_y + 12), (cx + int(r * 0.50), cy + int(r * 0.62))]
    d.polygon(tip_poly_outer, fill=rim_col)
    d.ellipse([cx - r - pad, cy - r - pad, cx + r + pad, cy + r + pad], fill=rim_col)
    # 2. Dark warm outline frame around pin
    tip_poly_mid = [(cx - int(r * 0.42), cy + int(r * 0.64)), (cx, tip_y), (cx + int(r * 0.42), cy + int(r * 0.64))]
    d.polygon(tip_poly_mid, fill=OUTLINE)
    d.ellipse([cx - r - 6, cy - r - 6, cx + r + 6, cy + r + 6], fill=OUTLINE)
    # 3. Inner bright bevel ring + vivid jewel medallion face
    tip_poly_in = [(cx - int(r * 0.30), cy + int(r * 0.64)), (cx, tip_y - 16), (cx + int(r * 0.30), cy + int(r * 0.64))]
    d.polygon(tip_poly_in, fill=bevel_fill)
    d.ellipse([cx - r + 4, cy - r + 4, cx + r - 4, cy + r - 4], fill=bevel_fill)
    d.ellipse([cx - r + 18, cy - r + 18, cx + r - 18, cy + r - 18], fill=face_fill, outline=OUTLINE, width=6)
    # Top-left curved specular highlight
    d.arc([cx - r + 26, cy - r + 26, cx + r - 26, cy + r - 26], start=195, end=300, fill=top_highlight, width=10)


def _draw_stone_plinth(d: ImageDraw.ImageDraw, x0: int, x1: int, y_top: int, y_bot: int, accent: tuple[int, int, int, int]) -> None:
    # Thick bright ivory rim + dark outline around fortified base so structures never blend into tiles
    pad = 10
    d.rounded_rectangle([x0 - pad, y_top - 4, x1 + pad, y_bot + 6], radius=22, fill=(255, 253, 244, 255), outline=OUTLINE, width=7)
    d.rounded_rectangle([x0, y_top, x1, y_bot], radius=16, fill=(192, 186, 174, 255), outline=OUTLINE, width=7)
    d.rectangle([x0 + 16, y_top + 4, x1 - 16, y_top + 18], fill=(232, 226, 212, 255))
    d.rectangle([x0 + 28, y_top + 20, x1 - 28, y_bot - 6], fill=accent)


def _compose(shadow_bounds: tuple[int, int, int, int] | None, draw_fn) -> Image.Image:
    base = Image.new("RGBA", (512, 512), (0, 0, 0, 0))
    if shadow_bounds is not None:
        sd = ImageDraw.Draw(base)
        sd.ellipse(list(shadow_bounds), fill=SHADOW_COL)
    fg = Image.new("RGBA", (512, 512), (0, 0, 0, 0))
    d = ImageDraw.Draw(fg)
    draw_fn(fg, d)
    combined = Image.alpha_composite(base, fg)
    return combined.resize((256, 256), Image.Resampling.LANCZOS)


def _draw_cottage_body(
    d: ImageDraw.ImageDraw,
    roof_main: tuple[int, int, int, int],
    roof_hi: tuple[int, int, int, int],
    roof_shade: tuple[int, int, int, int],
    trim: tuple[int, int, int, int],
) -> None:
    # 1. Straight-on front wall tucked beneath overhanging eaves (~30% height, zero side wall)
    d.rectangle([84, 296, 428, 424], fill=(250, 240, 210, 255), outline=OUTLINE, width=9)
    # Cast shadow under the overhanging front roof lip
    d.rectangle([88, 298, 424, 320], fill=(214, 198, 162, 255))
    # Corner & framing timber posts
    d.rectangle([84, 298, 102, 424], fill=(146, 98, 52, 255), outline=OUTLINE, width=6)
    d.rectangle([410, 298, 428, 424], fill=(146, 98, 52, 255), outline=OUTLINE, width=6)

    # Cobblestone doorstep & centered arched wooden door
    d.rounded_rectangle([216, 418, 296, 434], radius=6, fill=(212, 198, 168, 255), outline=OUTLINE, width=5)
    d.rounded_rectangle([226, 342, 286, 424], radius=18, fill=(138, 86, 44, 255), outline=OUTLINE, width=8)
    d.ellipse([268, 380, 278, 390], fill=(246, 214, 96, 255))

    # Symmetrical front windows with painted shutters & flower boxes
    for wx0, wy0, wx1, wy1 in ((124, 336, 178, 384), (334, 336, 388, 384)):
        d.rectangle([wx0 - 10, wy0, wx0, wy1], fill=trim, outline=OUTLINE, width=4)
        d.rectangle([wx1, wy0, wx1 + 10, wy1], fill=trim, outline=OUTLINE, width=4)
        d.rectangle([wx0, wy0, wx1, wy1], fill=(254, 224, 118, 255), outline=OUTLINE, width=6)
        d.line([(wx0, (wy0 + wy1) // 2), (wx1, (wy0 + wy1) // 2)], fill=OUTLINE, width=5)
        d.line([((wx0 + wx1) // 2, wy0), ((wx0 + wx1) // 2, wy1)], fill=OUTLINE, width=5)
        # Flower box
        d.rectangle([wx0 - 8, wy1, wx1 + 8, wy1 + 16], fill=(138, 86, 44, 255), outline=OUTLINE, width=5)
        for fx, fcol in (
            (wx0 + 6, (255, 114, 142, 255)),
            ((wx0 + wx1) // 2, (255, 228, 94, 255)),
            (wx1 - 6, (124, 204, 255, 255)),
        ):
            d.ellipse([fx - 9, wy1 - 11, fx + 9, wy1 + 6], fill=fcol, outline=OUTLINE, width=4)

    # 2. Broad storybook cel-art front-up hipped roof (~65% height)
    back_top_l, back_top_r = (96, 76), (416, 76)
    ridge_l, ridge_r = (146, 118), (366, 118)
    eave_l, eave_r = (58, 298), (454, 298)

    # Back top slope (sunlit bevel), left sunlit hip, right shaded hip, large front South slope
    d.polygon([back_top_l, back_top_r, ridge_r, ridge_l], fill=roof_hi)
    d.polygon([back_top_l, ridge_l, eave_l], fill=roof_hi)
    d.polygon([back_top_r, eave_r, ridge_r], fill=roof_shade)
    d.polygon([ridge_l, ridge_r, eave_r, eave_l], fill=roof_main)

    # Horizontal shingle bands & subtle tile ribs on front slope
    for sy, sx0, sx1 in ((162, 126, 386), (206, 104, 408), (250, 82, 430)):
        d.line([(sx0, sy), (sx1, sy)], fill=roof_shade, width=5)
        d.line([(sx0 + 4, sy - 5), (sx1 - 4, sy - 5)], fill=roof_hi, width=3)

    # Hip seam lines + prominent sunlit ridge crest + eave trim bar
    for p0, p1 in ((back_top_l, ridge_l), (back_top_r, ridge_r), (ridge_l, eave_l), (ridge_r, eave_r)):
        d.line([p0, p1], fill=OUTLINE, width=7)
    d.line([ridge_l, ridge_r], fill=roof_hi, width=16)
    d.line([ridge_l, ridge_r], fill=OUTLINE, width=8)
    outer_roof = [back_top_l, back_top_r, eave_r, eave_l]
    d.line(outer_roof + [outer_roof[0]], fill=OUTLINE, width=9)

    # 3. Cozy stone chimney seated cleanly on upper-right roof slope
    d.polygon([(344, 126), (392, 126), (402, 146), (354, 146)], fill=roof_shade)
    d.rectangle([342, 48, 388, 126], fill=(196, 178, 148, 255), outline=OUTLINE, width=8)
    d.rectangle([334, 42, 396, 66], fill=(224, 206, 174, 255), outline=OUTLINE, width=7)


def draw_tile_house_red() -> Image.Image:
    return _compose((62, 396, 450, 464), lambda _, d: _draw_cottage_body(d, (217, 78, 62, 255), (242, 123, 88, 255), (182, 60, 48, 255), (56, 134, 216, 255)))


def draw_tile_house_blue() -> Image.Image:
    return _compose((62, 396, 450, 464), lambda _, d: _draw_cottage_body(d, (56, 134, 216, 255), (108, 180, 244, 255), (42, 102, 174, 255), (217, 78, 62, 255)))


def draw_tile_house_ochre() -> Image.Image:
    return _compose((62, 396, 450, 464), lambda _, d: _draw_cottage_body(d, (226, 157, 52, 255), (248, 196, 88, 255), (188, 124, 36, 255), (46, 152, 92, 255)))


def _draw_front_hip_roof(
    d: ImageDraw.ImageDraw,
    x0: int,
    x1: int,
    y_top: int,
    y_eave: int,
    roof_main: tuple[int, int, int, int],
    roof_hi: tuple[int, int, int, int],
    roof_shade: tuple[int, int, int, int],
) -> None:
    inset_top = 42
    inset_ridge = 84
    ridge_y = y_top + 38
    btl, btr = (x0 + inset_top, y_top), (x1 - inset_top, y_top)
    rl, rr = (x0 + inset_ridge, ridge_y), (x1 - inset_ridge, ridge_y)
    el, er = (x0, y_eave), (x1, y_eave)
    d.polygon([btl, btr, rr, rl], fill=roof_hi)
    d.polygon([btl, rl, el], fill=roof_hi)
    d.polygon([btr, er, rr], fill=roof_shade)
    d.polygon([rl, rr, er, el], fill=roof_main)
    steps = 3
    for i in range(1, steps + 1):
        t = i / (steps + 1)
        sy = int(ridge_y + t * (y_eave - ridge_y))
        sx0 = int(rl[0] + t * (el[0] - rl[0])) + 8
        sx1 = int(rr[0] + t * (er[0] - rr[0])) - 8
        d.line([(sx0, sy), (sx1, sy)], fill=roof_shade, width=5)
        d.line([(sx0, sy - 4), (sx1, sy - 4)], fill=roof_hi, width=3)
    for p0, p1 in ((btl, rl), (btr, rr), (rl, el), (rr, er)):
        d.line([p0, p1], fill=OUTLINE, width=7)
    d.line([rl, rr], fill=roof_hi, width=14)
    d.line([rl, rr], fill=OUTLINE, width=7)
    outer = [btl, btr, er, el]
    d.line(outer + [outer[0]], fill=OUTLINE, width=9)


def draw_tile_bldg_academy() -> Image.Image:
    def paint(_, d):
        # Front-up sandstone facade with fluted columns & glowing library windows
        d.rectangle([64, 292, 448, 428], fill=(246, 236, 212, 255), outline=OUTLINE, width=9)
        d.rectangle([68, 294, 444, 318], fill=(210, 194, 158, 255))
        d.rounded_rectangle([208, 418, 304, 436], radius=6, fill=(212, 198, 168, 255), outline=OUTLINE, width=5)
        d.rounded_rectangle([222, 342, 290, 426], radius=20, fill=(138, 86, 44, 255), outline=OUTLINE, width=8)
        d.ellipse([272, 384, 282, 394], fill=(255, 212, 72, 255))

        for wx0, wx1 in ((124, 168), (344, 388)):
            d.rounded_rectangle([wx0, 326, wx1, 398], radius=16, fill=(254, 224, 118, 255), outline=OUTLINE, width=6)
            d.line([(wx0, 362), (wx1, 362)], fill=OUTLINE, width=4)
            d.line([((wx0 + wx1) // 2, 326), ((wx0 + wx1) // 2, 398)], fill=OUTLINE, width=4)

        for cx in (88, 184, 308, 404):
            d.rectangle([cx, 296, cx + 20, 426], fill=(255, 250, 236, 255), outline=OUTLINE, width=5)
            d.rectangle([cx - 4, 296, cx + 24, 312], fill=(230, 216, 182, 255), outline=OUTLINE, width=4)

        # Teal-slate hipped roof
        _draw_front_hip_roof(d, 44, 468, 96, 296, (54, 108, 156, 255), (90, 152, 202, 255), (40, 80, 118, 255))

        # Glowing golden scholarly cupola on ridge + open-book gable pediment crest
        d.rectangle([224, 68, 288, 128], fill=(246, 236, 212, 255), outline=OUTLINE, width=7)
        d.rectangle([238, 80, 274, 116], fill=(254, 224, 118, 255), outline=OUTLINE, width=5)
        cup_roof = [(210, 72), (256, 28), (302, 72)]
        d.polygon(cup_roof, fill=(255, 212, 72, 255))
        d.polygon([(210, 72), (256, 28), (256, 72)], fill=(255, 236, 138, 255))
        d.line(cup_roof + [cup_roof[0]], fill=OUTLINE, width=7)

        # Open book plaque on center eave
        d.rounded_rectangle([222, 224, 290, 276], radius=10, fill=(255, 248, 224, 255), outline=OUTLINE, width=6)
        d.line([(256, 226), (256, 274)], fill=OUTLINE, width=5)
        d.line([(232, 242), (248, 242)], fill=(54, 108, 156, 255), width=4)
        d.line([(232, 256), (248, 256)], fill=(54, 108, 156, 255), width=4)
        d.line([(264, 242), (280, 242)], fill=(54, 108, 156, 255), width=4)
        d.line([(264, 256), (280, 256)], fill=(54, 108, 156, 255), width=4)

    return _compose((48, 398, 464, 466), paint)


def draw_tile_bldg_church() -> Image.Image:
    def paint(_, d):
        # Warm limestone nave wall + stone corner buttresses
        d.rectangle([76, 296, 436, 424], fill=(238, 232, 216, 255), outline=OUTLINE, width=9)
        d.rectangle([80, 298, 432, 318], fill=(204, 196, 178, 255))
        for bx in (76, 410):
            d.rectangle([bx, 296, bx + 26, 424], fill=(214, 206, 188, 255), outline=OUTLINE, width=6)
        for wx0, wx1 in ((120, 162), (350, 392)):
            d.rounded_rectangle([wx0, 330, wx1, 398], radius=18, fill=(254, 224, 118, 255), outline=OUTLINE, width=6)
            d.line([((wx0 + wx1) // 2, 330), ((wx0 + wx1) // 2, 398)], fill=OUTLINE, width=4)

        # Plum-slate nave roof
        _draw_front_hip_roof(d, 56, 456, 126, 296, (92, 82, 120, 255), (132, 120, 164, 255), (66, 58, 88, 255))

        # Central front-up limestone bell tower + pointed spire
        d.rectangle([196, 146, 316, 428], fill=(246, 240, 224, 255), outline=OUTLINE, width=9)
        spire = [(182, 152), (256, 34), (330, 152)]
        d.polygon(spire, fill=(92, 82, 120, 255))
        d.polygon([(182, 152), (256, 34), (256, 152)], fill=(132, 120, 164, 255))
        d.line(spire + [spire[0]], fill=OUTLINE, width=9)
        # Golden cross / star finial
        d.line([(256, 34), (256, 10)], fill=(255, 212, 72, 255), width=8)
        d.line([(244, 20), (268, 20)], fill=(255, 212, 72, 255), width=7)

        # Multicolor stained-glass rose window inside bell tower
        cx, cy, r = 256, 216, 36
        d.ellipse([cx - r, cy - r, cx + r, cy + r], fill=(255, 212, 72, 255), outline=OUTLINE, width=7)
        for seg_idx, col in enumerate(((232, 64, 96, 255), (64, 168, 240, 255), (168, 92, 232, 255), (92, 210, 128, 255))):
            a0 = seg_idx * 90
            d.pieslice([cx - r + 6, cy - r + 6, cx + r - 6, cy + r - 6], start=a0, end=a0 + 90, fill=col, outline=OUTLINE, width=3)
        d.ellipse([cx - 10, cy - 10, cx + 10, cy + 10], fill=(255, 236, 148, 255), outline=OUTLINE, width=3)

        # Tall arched wooden church portal + doorstep
        d.rounded_rectangle([212, 420, 300, 436], radius=6, fill=(214, 206, 188, 255), outline=OUTLINE, width=5)
        d.rounded_rectangle([222, 336, 290, 428], radius=26, fill=(138, 86, 44, 255), outline=OUTLINE, width=8)
        d.line([(256, 338), (256, 426)], fill=OUTLINE, width=5)

    return _compose((60, 398, 452, 466), paint)


def draw_tile_bldg_townhall() -> Image.Image:
    def paint(_, d):
        # Symmetric Delft Stadhuis / Hyrule Municipality facade
        d.rectangle([62, 286, 450, 424], fill=(250, 240, 212, 255), outline=OUTLINE, width=9)
        d.rectangle([66, 288, 446, 312], fill=(214, 198, 162, 255))

        for wx0, wx1 in ((88, 124), (138, 174), (338, 374), (388, 424)):
            d.rectangle([wx0, 326, wx1, 386], fill=(254, 224, 118, 255), outline=OUTLINE, width=6)
            d.line([(wx0, 356), (wx1, 356)], fill=OUTLINE, width=4)

        # Crimson-burgundy grand hipped roof
        _draw_front_hip_roof(d, 44, 468, 94, 286, (168, 50, 56, 255), (216, 84, 88, 255), (124, 34, 40, 255))
        d.line([(128, 132), (384, 132)], fill=(255, 212, 72, 255), width=8)

        # Central clock tower pediment + stepped civic doorway + banners
        d.rectangle([198, 138, 314, 426], fill=(254, 246, 222, 255), outline=OUTLINE, width=9)
        ped = [(186, 144), (256, 66), (326, 144)]
        d.polygon(ped, fill=(168, 50, 56, 255))
        d.polygon([(186, 144), (256, 66), (256, 144)], fill=(216, 84, 88, 255))
        d.line(ped + [ped[0]], fill=OUTLINE, width=8)
        d.line([(256, 66), (256, 32)], fill=(255, 212, 72, 255), width=8)
        d.ellipse([246, 26, 266, 46], fill=(255, 212, 72, 255), outline=OUTLINE, width=5)

        # Town Hall Clock
        cx, cy, cr = 256, 208, 34
        d.ellipse([cx - cr, cy - cr, cx + cr, cy + cr], fill=(255, 252, 240, 255), outline=(216, 158, 34, 255), width=8)
        d.ellipse([cx - cr - 2, cy - cr - 2, cx + cr + 2, cy + cr + 2], outline=OUTLINE, width=4)
        d.line([(cx, cy), (cx - 14, cy - 14)], fill=OUTLINE, width=6)
        d.line([(cx, cy), (cx + 18, cy - 8)], fill=OUTLINE, width=5)

        # Royal-blue civic banners flanking steps
        for bx in (180, 312):
            pts = [(bx, 294), (bx + 20, 294), (bx + 20, 376), (bx + 10, 360), (bx, 376)]
            d.polygon(pts, fill=(44, 114, 216, 255))
            d.line(pts + [pts[0]], fill=OUTLINE, width=5)
            d.rectangle([bx + 3, 306, bx + 17, 320], fill=(255, 212, 72, 255))

        d.rounded_rectangle([196, 412, 316, 436], radius=6, fill=(214, 198, 168, 255), outline=OUTLINE, width=5)
        d.rounded_rectangle([222, 336, 290, 422], radius=22, fill=(138, 86, 44, 255), outline=OUTLINE, width=8)
        d.line([(256, 338), (256, 420)], fill=OUTLINE, width=5)

    return _compose((48, 398, 464, 466), paint)


def draw_tile_bldg_market() -> Image.Image:
    def paint(_, d):
        # Cozy Hyrule Market / Storefront with colorful display windows & striped awning
        d.rectangle([66, 286, 446, 424], fill=(250, 240, 210, 255), outline=OUTLINE, width=9)
        d.rounded_rectangle([216, 418, 296, 434], radius=6, fill=(212, 198, 168, 255), outline=OUTLINE, width=5)
        d.rounded_rectangle([222, 334, 290, 424], radius=16, fill=(138, 86, 44, 255), outline=OUTLINE, width=8)

        # Wide shop display windows filled with colorful crates
        for wx0, wx1 in ((92, 194), (318, 420)):
            d.rectangle([wx0, 328, wx1, 396], fill=(124, 196, 232, 255), outline=OUTLINE, width=7)
            d.rectangle([wx0 + 8, 368, wx1 - 8, 392], fill=(176, 122, 62, 255), outline=OUTLINE, width=4)
            # Colorful goods (apples, cheese, melons)
            for idx, gx in enumerate((wx0 + 22, wx0 + 50, wx0 + 78)):
                gcol = ((228, 59, 59, 255), (255, 212, 72, 255), (88, 200, 72, 255))[idx % 3]
                d.ellipse([gx - 11, 352, gx + 11, 374], fill=gcol, outline=OUTLINE, width=4)

        # Warm orange-terracotta roof
        _draw_front_hip_roof(d, 48, 464, 78, 268, (223, 120, 44, 255), (248, 166, 76, 255), (176, 88, 30, 255))

        # Hanging golden Market signboard on the front roof slope (cozy apple + wheat badge)
        d.rounded_rectangle([198, 162, 314, 224], radius=14, fill=(255, 232, 134, 255), outline=OUTLINE, width=7)
        # Cute red apple & green leaf in center of signboard
        d.ellipse([236, 178, 276, 214], fill=(228, 59, 59, 255), outline=OUTLINE, width=5)
        d.polygon([(256, 180), (274, 168), (284, 178), (264, 186)], fill=(88, 200, 72, 255), outline=OUTLINE)
        d.ellipse([212, 186, 228, 202], fill=(255, 196, 56, 255), outline=OUTLINE, width=4)
        d.ellipse([284, 186, 300, 202], fill=(255, 196, 56, 255), outline=OUTLINE, width=4)

        # Classic red-and-cream striped shop awning jutting below eaves
        ax0, ax1, ay0, ay1 = 52, 460, 258, 314
        n_stripes = 9
        sw = (ax1 - ax0) / n_stripes
        for i in range(n_stripes):
            sx0 = int(round(ax0 + i * sw))
            sx1 = int(round(ax0 + (i + 1) * sw))
            scol = (224, 60, 60, 255) if i % 2 == 0 else (255, 246, 224, 255)
            d.rectangle([sx0, ay0, sx1, ay1 - 10], fill=scol)
            d.chord([sx0, ay1 - 24, sx1, ay1 + 4], start=0, end=180, fill=scol, outline=OUTLINE, width=5)
        d.rectangle([ax0, ay0, ax1, ay1 - 10], outline=OUTLINE, width=7)

    return _compose((52, 396, 460, 464), paint)


def draw_tile_bldg_farm() -> Image.Image:
    def paint(_, d):
        # 1. Right-hand cylindrical stone/timber grain silo with conical emerald-copper cap
        d.rectangle([372, 134, 448, 422], fill=(224, 214, 192, 255), outline=OUTLINE, width=8)
        d.rectangle([416, 134, 448, 422], fill=(192, 180, 156, 255))
        d.rectangle([372, 134, 448, 422], outline=OUTLINE, width=8)
        for ry in (198, 266, 338):
            d.line([(374, ry), (446, ry)], fill=(154, 108, 62, 255), width=6)
        silo_cap = [(362, 138), (410, 58), (458, 138)]
        d.polygon(silo_cap, fill=(60, 158, 100, 255))
        d.polygon([(362, 138), (410, 58), (410, 138)], fill=(102, 200, 134, 255))
        d.line(silo_cap + [silo_cap[0]], fill=OUTLINE, width=8)

        # 2. Front-up barn wall in classic barn-red planks tucked under golden-thatch eaves
        d.rectangle([72, 294, 376, 426], fill=(196, 74, 60, 255), outline=OUTLINE, width=9)
        d.rectangle([76, 296, 372, 318], fill=(152, 52, 42, 255))
        # Subtle vertical barn plank lines
        for px in range(100, 360, 28):
            d.line([(px, 318), (px, 424)], fill=(164, 56, 46, 255), width=4)

        # White-cream corner trim posts
        d.rectangle([72, 296, 92, 426], fill=(250, 240, 210, 255), outline=OUTLINE, width=6)
        d.rectangle([356, 296, 376, 426], fill=(250, 240, 210, 255), outline=OUTLINE, width=6)

        # Centered white-trimmed X-braced double barn doors
        dx0, dy0, dx1, dy1 = 166, 326, 282, 426
        d.rectangle([dx0 - 10, dy0 - 8, dx1 + 10, dy1], fill=(250, 240, 210, 255), outline=OUTLINE, width=7)
        d.rectangle([dx0, dy0, dx1, dy1], fill=(156, 92, 48, 255), outline=OUTLINE, width=6)
        mx = (dx0 + dx1) // 2
        d.line([(mx, dy0), (mx, dy1)], fill=OUTLINE, width=6)
        for lx0, lx1 in ((dx0 + 4, mx - 4), (mx + 4, dx1 - 4)):
            d.line([(lx0, dy0 + 4), (lx1, dy1 - 4)], fill=(250, 240, 210, 255), width=8)
            d.line([(lx1, dy0 + 4), (lx0, dy1 - 4)], fill=(250, 240, 210, 255), width=8)

        # Small bright windows flanking barn doors
        for wx0, wx1 in ((108, 140), (308, 340)):
            d.rectangle([wx0, 338, wx1, 378], fill=(254, 224, 118, 255), outline=(250, 240, 210, 255), width=5)
            d.rectangle([wx0 - 2, 336, wx1 + 2, 380], outline=OUTLINE, width=4)

        # 3. Broad front-up golden-thatch hipped barn roof + hayloft hatch
        _draw_front_hip_roof(d, 52, 392, 96, 296, (216, 154, 62, 255), (242, 190, 92, 255), (176, 116, 36, 255))
        d.rounded_rectangle([196, 184, 252, 244], radius=10, fill=(138, 86, 44, 255), outline=OUTLINE, width=6)
        d.rectangle([206, 194, 242, 234], fill=(246, 206, 98, 255), outline=OUTLINE, width=4)

        # Cozy rolled golden hay bale on left turf
        d.rounded_rectangle([54, 386, 120, 434], radius=18, fill=(242, 190, 68, 255), outline=OUTLINE, width=7)
        d.line([(72, 388), (72, 432)], fill=(196, 134, 34, 255), width=4)
        d.line([(100, 388), (100, 432)], fill=(196, 134, 34, 255), width=4)

        # Cute storybook cel-art white chicken near right front corner
        # Tiny golden feet
        d.line([(324, 424), (324, 438)], fill=(255, 184, 34, 255), width=5)
        d.line([(340, 424), (340, 438)], fill=(255, 184, 34, 255), width=5)
        d.line([(316, 438), (330, 438)], fill=(255, 184, 34, 255), width=4)
        d.line([(334, 438), (348, 438)], fill=(255, 184, 34, 255), width=4)
        # Tail feather puff
        d.polygon([(346, 398), (366, 384), (360, 412)], fill=(255, 255, 255, 255))
        d.line([(346, 398), (366, 384), (360, 412)], fill=OUTLINE, width=5)
        # Plump white body + tucked wing + head
        d.ellipse([308, 394, 356, 428], fill=(255, 255, 255, 255), outline=OUTLINE, width=5)
        d.arc([320, 402, 346, 422], start=0, end=190, fill=(208, 200, 186, 255), width=4)
        # Red comb & wattle + golden beak + eye
        d.ellipse([312, 372, 326, 386], fill=(228, 59, 59, 255), outline=OUTLINE, width=4)
        d.ellipse([320, 374, 334, 388], fill=(228, 59, 59, 255), outline=OUTLINE, width=4)
        d.ellipse([306, 380, 338, 410], fill=(255, 255, 255, 255), outline=OUTLINE, width=5)
        d.ellipse([310, 404, 320, 416], fill=(228, 59, 59, 255), outline=OUTLINE, width=3)
        d.polygon([(308, 392), (294, 398), (308, 404)], fill=(255, 184, 34, 255))
        d.line([(308, 392), (294, 398), (308, 404)], fill=OUTLINE, width=4)
        d.ellipse([314, 388, 321, 395], fill=OUTLINE)

    return _compose((48, 396, 464, 464), paint)


def _draw_bush(d: ImageDraw.ImageDraw, berries: bool = False) -> None:
    lobes = [(154, 290, 92), (358, 290, 92), (256, 248, 118), (190, 326, 86), (322, 326, 86)]
    for cx, cy, r in lobes:
        d.ellipse([cx - r, cy - r, cx + r, cy + r], fill=(44, 134, 62, 255), outline=(34, 88, 42, 255), width=8)
    for cx, cy, r in ((160, 278, 76), (350, 282, 74), (256, 236, 102), (256, 306, 94)):
        d.ellipse([cx - r, cy - r, cx + r, cy + r], fill=(82, 190, 84, 255))
    for cx, cy, r in ((164, 254, 48), (248, 196, 68), (338, 254, 44)):
        d.ellipse([cx - r, cy - r, cx + r, cy + r], fill=(140, 226, 102, 255))
    if berries:
        for bx, by in ((162, 266), (222, 220), (294, 246), (344, 286), (192, 336), (268, 324), (318, 206)):
            d.ellipse([bx - 16, by - 16, bx + 16, by + 16], fill=(232, 58, 82, 255), outline=OUTLINE, width=5)
            d.ellipse([bx - 8, by - 10, bx - 1, by - 3], fill=(255, 190, 200, 255))


def draw_tile_bush_round() -> Image.Image:
    return _compose((64, 344, 448, 424), lambda _, d: _draw_bush(d, berries=False))


def draw_res_food_berries() -> Image.Image:
    return _compose_res((68, 356, 444, 430), lambda _, d: _draw_bush(d, berries=True))


def draw_tile_tulips_mix() -> Image.Image:
    def paint(_, d):
        colors = [(230, 59, 86, 255), (255, 214, 56, 255), (212, 78, 200, 255), (76, 130, 240, 255)]
        spots = [
            (130, 178, 0), (220, 166, 1), (312, 174, 2), (390, 190, 3),
            (108, 280, 1), (196, 270, 2), (288, 276, 0), (378, 284, 1),
            (142, 378, 2), (236, 370, 3), (332, 376, 0),
        ]
        for x, y, cidx in spots:
            d.line([(x, y + 32), (x, y - 26)], fill=(48, 132, 48, 255), width=10)
            d.polygon([(x, y + 22), (x - 24, y - 6), (x - 4, y + 8)], fill=(96, 196, 78, 255), outline=(42, 98, 46, 255))
            d.polygon([(x, y + 22), (x + 24, y - 6), (x + 4, y + 8)], fill=(96, 196, 78, 255), outline=(42, 98, 46, 255))
            cup = [(x - 22, y - 24), (x - 18, y - 66), (x - 4, y - 46), (x, y - 70), (x + 4, y - 46), (x + 18, y - 66), (x + 22, y - 24)]
            d.polygon(cup, fill=colors[cidx])
            d.line(cup + [cup[0]], fill=OUTLINE, width=6)

    return _compose((64, 348, 448, 434), paint)


def draw_tile_wildflowers() -> Image.Image:
    def paint(_, d):
        for tx, ty in ((144, 248), (344, 232), (242, 336), (170, 392), (356, 384)):
            d.line([(tx, ty), (tx - 16, ty - 34)], fill=(58, 138, 44, 255), width=9)
            d.line([(tx, ty), (tx, ty - 44)], fill=(116, 212, 74, 255), width=9)
            d.line([(tx, ty), (tx + 18, ty - 32)], fill=(58, 138, 44, 255), width=9)
        for dx, dy, r in ((184, 180, 32), (306, 174, 28), (126, 324, 30), (266, 272, 36), (378, 314, 30)):
            for ang in range(0, 360, 60):
                px = dx + math.cos(math.radians(ang)) * r * 0.72
                py = dy + math.sin(math.radians(ang)) * r * 0.72
                pr = r * 0.48
                d.ellipse([px - pr, py - pr, px + pr, py + pr], fill=(255, 249, 214, 255), outline=(92, 136, 56, 255), width=4)
            cr = r * 0.38
            d.ellipse([dx - cr, dy - cr, dx + cr, dy + cr], fill=(255, 216, 62, 255), outline=OUTLINE, width=4)

    return _compose((72, 344, 440, 424), paint)


def draw_res_tree_oak() -> Image.Image:
    def paint(_, d):
        # Single thick oak trunk grounded in shadow, crowned with lush emerald cel-art canopy
        d.polygon([(220, 418), (292, 418), (280, 290), (232, 290)], fill=(138, 86, 44, 255))
        d.line([(220, 418), (292, 418), (280, 290), (232, 290), (220, 418)], fill=OUTLINE, width=9)
        r = 148
        cx, cy = 256, 216
        d.ellipse([cx - r, cy - r, cx + r, cy + r], fill=(30, 107, 52, 255), outline=(24, 76, 38, 255), width=10)
        d.ellipse([cx - 128, cy - 132, cx + 126, cy + 114], fill=(60, 168, 76, 255))
        for ox, oy, sr in ((-62, -22, 74), (60, -16, 70), (-8, -62, 82)):
            d.ellipse([cx + ox - sr, cy + oy - sr, cx + ox + sr, cy + oy + sr], fill=(92, 206, 92, 255))
        d.ellipse([cx - 78, cy - 96, cx + 48, cy + 20], fill=(120, 220, 98, 255))

    return _compose_res((96, 384, 416, 456), paint)


def draw_res_tree_pine() -> Image.Image:
    def paint(_, d):
        def pine(cx: int, base_y: int, h: int, w: int) -> None:
            d.rectangle([cx - 16, base_y - 44, cx + 16, base_y], fill=(124, 78, 42, 255), outline=OUTLINE, width=7)
            for tier in range(3):
                ty = base_y - 36 - tier * int(h * 0.27)
                tw = int(w * (1.0 - tier * 0.22))
                th = int(h * 0.48)
                pts = [(cx, ty - th), (cx - tw, ty), (cx + tw, ty)]
                d.polygon(pts, fill=(28, 94, 78, 255))
                d.line(pts + [pts[0]], fill=(22, 68, 56, 255), width=8)
                d.polygon([(cx, ty - th + 10), (cx - tw + 16, ty - 8), (cx + 12, ty - 6)], fill=(46, 140, 110, 255))
                d.polygon([(cx - 4, ty - th + 18), (cx - tw + 26, ty - 16), (cx - 10, ty - 16)], fill=(98, 196, 146, 255))

        pine(154, 412, 274, 102)
        pine(356, 416, 260, 96)
        pine(256, 434, 304, 114)

    return _compose_res((64, 392, 448, 464), paint)


def draw_res_rock_boulder() -> Image.Image:
    rock_ink = (40, 48, 60, 255)

    def paint(_, d):
        # Back high ridge boulder
        b2 = [(232, 368), (258, 184), (346, 118), (434, 192), (450, 344), (368, 392)]
        d.polygon(b2, fill=(74, 88, 104, 255))
        d.polygon([(258, 184), (346, 118), (374, 224), (284, 268)], fill=(132, 152, 174, 255))
        d.polygon([(266, 178), (346, 118), (332, 184), (274, 214)], fill=(216, 230, 244, 255))
        d.line([(346, 118), (374, 224), (450, 344)], fill=rock_ink, width=8)
        d.line(b2 + [b2[0]], fill=rock_ink, width=10)

        # Hero front jagged outcrop with strong 3-plane 3D lighting
        b1 = [(64, 386), (86, 226), (178, 146), (298, 188), (348, 336), (276, 408), (118, 408)]
        d.polygon(b1, fill=(78, 92, 110, 255))
        d.polygon([(86, 226), (178, 146), (272, 206), (212, 316), (94, 314)], fill=(138, 158, 180, 255))
        d.polygon([(104, 222), (178, 146), (228, 184), (156, 246)], fill=(224, 236, 248, 255))
        d.line([(178, 146), (212, 316), (348, 336)], fill=rock_ink, width=8)
        d.line(b1 + [b1[0]], fill=rock_ink, width=10)

        # Front foreground stone chunk
        p = [(288, 412), (314, 356), (382, 348), (410, 396), (344, 424)]
        d.polygon(p, fill=(116, 134, 154, 255))
        d.polygon([(314, 356), (382, 348), (360, 384), (308, 386)], fill=(208, 222, 236, 255))
        d.line(p + [p[0]], fill=rock_ink, width=8)

    return _compose_pop((56, 404, 456, 466), (256, 268, 204, 152, (164, 194, 226)), paint, sticker_rim=True)


def draw_res_rock_quarry() -> Image.Image:
    rock_ink = (40, 48, 60, 255)

    def draw_amber_cluster(d: ImageDraw.ImageDraw, cx: int, cy: int, s: int) -> None:
        # Side shard left
        l_gem = [(cx - int(s * 0.9), cy + int(s * 0.25)), (cx - int(s * 0.55), cy - int(s * 0.55)), (cx - int(s * 0.1), cy + int(s * 0.15))]
        d.polygon(l_gem, fill=(238, 148, 24, 255))
        d.line(l_gem + [l_gem[0]], fill=OUTLINE, width=5)
        # Main crystal shard
        gem = [(cx, cy - s), (cx + int(s * 0.72), cy - int(s * 0.1)), (cx + int(s * 0.45), cy + int(s * 0.72)), (cx - int(s * 0.45), cy + int(s * 0.72)), (cx - int(s * 0.72), cy - int(s * 0.1))]
        d.polygon(gem, fill=(255, 184, 48, 255))
        d.polygon([(cx, cy - s), (cx, cy + int(s * 0.72)), (cx - int(s * 0.45), cy + int(s * 0.72)), (cx - int(s * 0.72), cy - int(s * 0.1))], fill=(255, 234, 138, 255))
        d.line(gem + [gem[0]], fill=OUTLINE, width=6)

    def paint(_, d):
        # 1. Back tallest limestone cliff terrace (stepped 3D bench)
        top_cliff = [(126, 264), (146, 132), (242, 84), (366, 114), (402, 232), (382, 286)]
        d.polygon(top_cliff, fill=(88, 100, 116, 255))
        # Sunlit cream limestone top cap
        d.polygon([(146, 132), (242, 84), (366, 114), (308, 168), (186, 164)], fill=(246, 243, 232, 255))
        # Stepped front vertical wall with chisel striations
        d.polygon([(146, 132), (186, 164), (308, 168), (366, 114), (402, 232), (126, 264)], fill=(154, 162, 164, 255))
        d.polygon([(146, 132), (186, 164), (176, 256), (126, 264)], fill=(214, 216, 206, 255))
        d.line(top_cliff + [top_cliff[0]], fill=rock_ink, width=9)

        # 2. Middle wide stepped quarry terrace
        mid_bench = [(72, 344), (96, 236), (264, 208), (434, 246), (446, 362), (256, 396)]
        d.polygon(mid_bench, fill=(76, 88, 102, 255))
        d.polygon([(96, 236), (264, 208), (434, 246), (344, 288), (148, 276)], fill=(244, 240, 226, 255))
        d.polygon([(96, 236), (148, 276), (138, 366), (72, 344)], fill=(182, 188, 184, 255))
        d.line([(148, 276), (344, 288), (434, 246)], fill=rock_ink, width=7)
        d.line(mid_bench + [mid_bench[0]], fill=rock_ink, width=9)

        # 3. Foreground cut limestone ashlar block + lower ledge
        front_blk = [(96, 408), (112, 324), (272, 308), (366, 340), (356, 418), (168, 424)]
        d.polygon(front_blk, fill=(96, 108, 122, 255))
        d.polygon([(112, 324), (272, 308), (366, 340), (240, 362), (118, 346)], fill=(248, 246, 236, 255))
        d.line([(118, 346), (240, 362), (366, 340)], fill=rock_ink, width=7)
        d.line([(240, 362), (240, 420)], fill=rock_ink, width=7)
        d.line(front_blk + [front_blk[0]], fill=rock_ink, width=9)

        # Glowing golden-amber crystal clusters + steel quarry pickaxe
        draw_amber_cluster(d, 252, 174, 42)
        draw_amber_cluster(d, 166, 288, 36)
        draw_amber_cluster(d, 294, 348, 32)

        # Iron quarry pickaxe resting on the right ledge
        d.line([(364, 396), (430, 244)], fill=OUTLINE, width=16)
        d.line([(364, 396), (430, 244)], fill=(168, 108, 56, 255), width=8)
        pick_head = [(376, 222), (432, 234), (470, 280), (438, 260), (382, 246)]
        d.polygon(pick_head, fill=(138, 158, 178, 255))
        d.line(pick_head + [pick_head[0]], fill=rock_ink, width=7)

        _draw_sparkle(d, 134, 118, 22)
        _draw_sparkle(d, 378, 124, 24)

    return _compose_pop((64, 408, 448, 468), (256, 252, 210, 158, (255, 206, 92)), paint, sticker_rim=True)


def draw_res_food_wheat() -> Image.Image:
    def draw_wheat_ear(d: ImageDraw.ImageDraw, x_bot: float, y_bot: float, x_top: float, y_top: float) -> None:
        dx = x_top - x_bot
        dy = y_top - y_bot
        length = math.hypot(dx, dy)
        ux, uy = dx / length, dy / length
        nx, ny = -uy, ux

        # Golden spine running full length behind kernels so kernels knit into a solid golden ear
        d.line([(x_bot, y_bot), (x_bot + dx * 0.95, y_bot + dy * 0.95)], fill=OUTLINE, width=15)
        d.line([(x_bot, y_bot), (x_bot + dx * 0.95, y_bot + dy * 0.95)], fill=(214, 148, 28, 255), width=9)

        # Fine golden whisker awns fanning off top of ear
        for side in (-1.0, 0.0, 1.0):
            ax0 = x_bot + dx * 0.88 + nx * side * 7
            ay0 = y_bot + dy * 0.88 + ny * side * 7
            ax1 = ax0 + ux * 36 + nx * side * 14
            ay1 = ay0 + uy * 36 + ny * side * 14
            d.line([(ax0, ay0), (ax1, ay1)], fill=OUTLINE, width=6)
            d.line([(ax0, ay0), (ax1, ay1)], fill=(255, 236, 138, 255), width=3)

        # Braided overlapping herringbone grain kernels along upper 60% of stalk
        for k in range(5):
            t = 0.42 + k * 0.115
            cx = x_bot + dx * t
            cy = y_bot + dy * t
            k_len = 28.0 - k * 1.4
            k_wid = 13.5 - k * 0.6
            for side, fill_col in ((-1.0, (252, 224, 92, 255)), (1.0, (232, 162, 30, 255))):
                kx, ky = cx + nx * side * 3.0, cy + ny * side * 3.0
                tip_x = kx + ux * k_len + nx * side * 15.0
                tip_y = ky + uy * k_len + ny * side * 15.0
                mid1_x = kx + ux * (k_len * 0.45) + nx * side * (k_wid * 1.15)
                mid1_y = ky + uy * (k_len * 0.45) + ny * side * (k_wid * 1.15)
                mid2_x = kx + ux * (k_len * 0.62) - nx * side * 2.0
                mid2_y = ky + uy * (k_len * 0.62) - ny * side * 2.0
                poly = [(kx, ky), (mid1_x, mid1_y), (tip_x, tip_y), (mid2_x, mid2_y)]
                d.polygon(poly, fill=fill_col)
                d.line(poly + [poly[0]], fill=OUTLINE, width=4)

        # Single sunlit top tip grain
        tx0, ty0 = x_bot + dx * 0.92, y_bot + dy * 0.92
        top_poly = [
            (tx0 - nx * 7, ty0 - ny * 7),
            (tx0 + ux * 22, ty0 + uy * 22),
            (tx0 + nx * 7, ty0 + ny * 7),
        ]
        d.polygon(top_poly, fill=(255, 234, 118, 255))
        d.line(top_poly + [top_poly[0]], fill=OUTLINE, width=4)

    def paint(_, d):
        # Tapered pointed golden-green flag leaves flanking lower sheaf
        for leaf in (
            [(236, 336), (178, 294), (94, 272), (144, 336), (208, 368)],
            [(276, 336), (334, 294), (418, 272), (368, 336), (304, 368)],
            [(224, 366), (174, 354), (112, 384), (174, 396), (222, 396)],
            [(288, 366), (338, 354), (400, 384), (338, 396), (290, 396)],
        ):
            d.polygon(leaf, fill=(148, 194, 54, 255))
            d.line(leaf + [leaf[0]], fill=OUTLINE, width=6)

        # Fan of 7 braided golden wheat ears rising from tied waist
        ears = [
            (242, 360, 126, 138),
            (270, 360, 386, 138),
            (248, 364, 174, 102),
            (264, 364, 338, 102),
            (254, 366, 218, 86),
            (258, 366, 294, 86),
            (256, 368, 256, 74),
        ]
        for xb, yb, xt, yt in ears:
            draw_wheat_ear(d, xb, yb, xt, yt)

        # Flared bottom cut stems + warm crimson & gold harvest ribbon binding the sheaf
        stems = [(228, 336), (284, 336), (308, 412), (204, 412)]
        d.polygon(stems, fill=(214, 152, 36, 255))
        for sx in (224, 244, 264, 284):
            d.line([(256 + (sx - 256) * 0.4, 338), (sx, 410)], fill=(156, 98, 20, 255), width=4)
        d.line(stems + [stems[0]], fill=OUTLINE, width=7)

        d.rounded_rectangle([216, 314, 296, 344], radius=12, fill=(217, 78, 62, 255), outline=OUTLINE, width=7)
        d.rounded_rectangle([244, 310, 268, 348], radius=8, fill=(255, 212, 72, 255), outline=OUTLINE, width=6)

    return _compose_pop((76, 408, 436, 466), (256, 248, 206, 152, (255, 216, 78)), paint, sticker_rim=True)


def draw_res_food_cow() -> Image.Image:
    def paint(_, d):
        # Legs
        for lx in (138, 190, 294, 348):
            d.rectangle([lx, 314, lx + 28, 412], fill=(246, 244, 238, 255), outline=OUTLINE, width=7)
            d.rectangle([lx, 390, lx + 28, 412], fill=(64, 56, 52, 255), outline=OUTLINE, width=6)
        # Body
        d.rounded_rectangle([114, 186, 396, 344], radius=58, fill=(255, 255, 255, 255), outline=OUTLINE, width=9)
        # Black Holstein spots
        d.ellipse([180, 198, 278, 274], fill=(44, 40, 38, 255))
        d.ellipse([288, 240, 372, 316], fill=(44, 40, 38, 255))
        # Tail
        d.line([(394, 224), (434, 286)], fill=OUTLINE, width=9)
        d.ellipse([420, 278, 448, 310], fill=(44, 40, 38, 255), outline=OUTLINE, width=5)
        # Head + ears + horns
        d.polygon([(112, 166), (72, 146), (104, 198)], fill=(44, 40, 38, 255), outline=OUTLINE)
        d.polygon([(204, 166), (244, 146), (212, 198)], fill=(44, 40, 38, 255), outline=OUTLINE)
        d.polygon([(118, 144), (102, 108), (138, 134)], fill=(236, 214, 162, 255), outline=OUTLINE)
        d.polygon([(198, 144), (214, 108), (178, 134)], fill=(236, 214, 162, 255), outline=OUTLINE)
        d.rounded_rectangle([94, 132, 222, 248], radius=42, fill=(255, 255, 255, 255), outline=OUTLINE, width=8)
        d.ellipse([104, 142, 154, 194], fill=(44, 40, 38, 255))
        # Eyes
        d.ellipse([122, 168, 138, 186], fill=OUTLINE)
        d.ellipse([178, 168, 194, 186], fill=OUTLINE)
        # Cute pink muzzle
        d.rounded_rectangle([104, 206, 212, 258], radius=24, fill=(244, 162, 176, 255), outline=OUTLINE, width=7)
        d.ellipse([128, 224, 140, 236], fill=OUTLINE)
        d.ellipse([176, 224, 188, 236], fill=OUTLINE)
        # Gold cowbell
        d.ellipse([146, 260, 176, 294], fill=(255, 212, 72, 255), outline=OUTLINE, width=6)

    return _compose_res((86, 386, 432, 450), paint)


def draw_res_food_fish() -> Image.Image:
    def paint(fg, d):
        # Concentric shimmering aqua water ripple pool (opaque + crisp cel highlight arcs)
        d.ellipse([66, 266, 446, 434], fill=(44, 168, 224, 255), outline=OUTLINE, width=10)
        d.ellipse([96, 286, 416, 412], fill=(98, 212, 248, 255), outline=(136, 234, 255, 255), width=6)
        d.ellipse([154, 314, 376, 392], fill=(44, 168, 224, 255), outline=(224, 250, 255, 255), width=6)

        # Leaping silver-blue canal fish arching upward out of the ripples
        fish = Image.new("RGBA", (512, 512), (0, 0, 0, 0))
        fd = ImageDraw.Draw(fish)
        # Tail fin
        tail = [(316, 252), (384, 216), (392, 296)]
        fd.polygon(tail, fill=(56, 134, 216, 255))
        fd.line(tail + [tail[0]], fill=OUTLINE, width=9)
        # Plump curved fish body (lower pale belly + upper sapphire-aqua back)
        fd.ellipse([148, 128, 344, 274], fill=(76, 168, 224, 255), outline=OUTLINE, width=10)
        fd.chord([154, 168, 338, 270], start=10, end=185, fill=(214, 244, 255, 255))
        fd.ellipse([148, 128, 344, 274], outline=OUTLINE, width=10)
        # Dorsal fin & pectoral fin
        dorsal = [(222, 136), (254, 86), (294, 136)]
        fd.polygon(dorsal, fill=(136, 234, 255, 255))
        fd.line(dorsal + [dorsal[0]], fill=OUTLINE, width=8)
        pec = [(222, 214), (264, 246), (218, 254)]
        fd.polygon(pec, fill=(136, 234, 255, 255))
        fd.line(pec + [pec[0]], fill=OUTLINE, width=7)
        # Eye & cheerful smile gill
        fd.ellipse([178, 174, 206, 202], fill=(255, 255, 255, 255), outline=OUTLINE, width=5)
        fd.ellipse([184, 180, 198, 194], fill=OUTLINE)
        fd.arc([204, 166, 236, 224], start=-55, end=65, fill=OUTLINE, width=6)

        rotated_fish = fish.rotate(18, resample=Image.Resampling.BICUBIC)
        fg.alpha_composite(rotated_fish)

        # Bright splash droplets above surface
        for sx, sy, sr in ((170, 292, 9), (336, 278, 10), (366, 304, 7)):
            d.ellipse([sx - sr, sy - sr, sx + sr, sy + sr], fill=(224, 250, 255, 255), outline=OUTLINE, width=5)

        # Classic red-and-white classic fishing bobber in front-left ripple
        d.line([(122, 306), (122, 268)], fill=(255, 248, 224, 255), outline=None, width=7) if False else None
        d.rectangle([116, 274, 128, 314], fill=(246, 240, 220, 255), outline=OUTLINE, width=5)
        d.chord([88, 304, 156, 372], start=180, end=360, fill=(228, 59, 59, 255), outline=OUTLINE, width=8)
        d.chord([88, 304, 156, 372], start=0, end=180, fill=(255, 255, 255, 255), outline=OUTLINE, width=8)
        d.ellipse([100, 314, 118, 328], fill=(255, 168, 168, 255))

    return _compose_res((72, 366, 440, 444), paint)


def draw_res_science_study() -> Image.Image:
    def paint(_, d):
        # 1. Warm oak lectern / study stand
        d.rounded_rectangle([182, 366, 330, 410], radius=12, fill=(110, 66, 32, 255), outline=OUTLINE, width=9)
        d.rectangle([226, 254, 286, 372], fill=(150, 94, 50, 255), outline=OUTLINE, width=9)
        d.rectangle([234, 264, 252, 366], fill=(188, 126, 72, 255))

        # Angled lectern desk & open leather-bound parchment codex
        cover = [(102, 284), (132, 184), (380, 184), (410, 284)]
        d.polygon(cover, fill=(138, 76, 40, 255))
        d.line(cover + [cover[0]], fill=OUTLINE, width=9)

        # Left & right open pages (#FAF0D2)
        left_pg = [(118, 272), (144, 192), (256, 198), (256, 278)]
        right_pg = [(256, 278), (256, 198), (368, 192), (394, 272)]
        d.polygon(left_pg, fill=(250, 240, 210, 255))
        d.polygon(right_pg, fill=(242, 228, 190, 255))
        d.line(left_pg + [left_pg[0]], fill=OUTLINE, width=7)
        d.line(right_pg + [right_pg[0]], fill=OUTLINE, width=7)
        # Ink text lines + cobalt geometric diagram on pages
        for ly in (214, 232, 250):
            d.line([(152, ly), (234, ly + 2)], fill=(96, 74, 52, 255), width=5)
        d.ellipse([292, 208, 344, 258], outline=(36, 136, 240, 255), width=6)
        d.line([(298, 233), (338, 233)], fill=(36, 136, 240, 255), width=4)

        # Glowing cyan-cobalt arcane study orb & rays floating above codex (locked to hud_science)
        d.ellipse([198, 70, 314, 186], fill=(36, 136, 240, 255), outline=OUTLINE, width=9)
        d.ellipse([214, 84, 298, 168], fill=(92, 228, 255, 255))
        # Crisp 4-point knowledge star spark in center + orbit motes
        star = []
        for i in range(8):
            ang = math.radians(i * 45 - 90)
            r = 42 if i % 2 == 0 else 15
            star.append((256 + math.cos(ang) * r, 126 + math.sin(ang) * r))
        d.polygon(star, fill=(255, 255, 255, 255))
        for mx, my, mr in ((144, 114, 11), (368, 108, 11), (350, 160, 8)):
            d.ellipse([mx - mr, my - mr, mx + mr, my + mr], fill=(92, 228, 255, 255), outline=OUTLINE, width=5)

    return _compose_res((118, 384, 394, 448), paint)


def draw_res_harvest_ready() -> Image.Image:
    def paint(_, d):
        # Radiant emerald medallion + bright sparkling gold star-burst
        d.ellipse([66, 66, 446, 446], fill=(56, 178, 72, 255), outline=OUTLINE, width=12)
        d.ellipse([90, 90, 422, 422], fill=(120, 220, 98, 255))
        pts = []
        for i in range(8):
            ang = math.radians(i * 45 - 90)
            r = 128 if i % 2 == 0 else 56
            pts.append((256 + math.cos(ang) * r, 256 + math.sin(ang) * r))
        d.polygon(pts, fill=(255, 226, 72, 255))
        d.line(pts + [pts[0]], fill=OUTLINE, width=9)

    return _compose_res((72, 366, 440, 444), paint)


def draw_find_rare_relic() -> Image.Image:
    def paint(_, d):
        # Elevated 3D Ruby-Gold Pin Medallion + Royal Crown + Sparkles
        _draw_pin_backdrop(
            d,
            cx=256,
            cy=208,
            r=164,
            tip_y=414,
            face_fill=(224, 30, 104, 255),
            bevel_fill=(255, 216, 74, 255),
            top_highlight=(255, 134, 184, 255),
        )
        crown = [(146, 294), (132, 160), (196, 214), (256, 124), (316, 214), (380, 160), (366, 294)]
        d.polygon(crown, fill=(255, 216, 74, 255))
        d.line(crown + [crown[0]], fill=OUTLINE, width=9)
        d.rectangle([146, 272, 366, 310], fill=(230, 166, 34, 255), outline=OUTLINE, width=8)
        for cx, cy, r in ((256, 228, 24), (186, 246, 17), (326, 246, 17)):
            d.ellipse([cx - r, cy - r, cx + r, cy + r], fill=(255, 58, 128, 255), outline=OUTLINE, width=5)
            d.ellipse([cx - r * 0.4, cy - r * 0.5, cx, cy - r * 0.1], fill=(255, 216, 234, 255))
        _draw_sparkle(d, 98, 86, 28)
        _draw_sparkle(d, 416, 94, 24)
        _draw_sparkle(d, 404, 304, 20, fill=(255, 226, 92, 255))

    return _compose_pop((126, 424, 386, 476), (256, 214, 218, 170, (255, 184, 96)), paint)


def draw_find_ancient_ruin() -> Image.Image:
    def paint(_, d):
        # Elevated 3D Royal Violet Pin Medallion + Carved Runic Stone Arch + Arcane Sparkles
        _draw_pin_backdrop(
            d,
            cx=256,
            cy=208,
            r=164,
            tip_y=414,
            face_fill=(124, 56, 200, 255),
            bevel_fill=(226, 218, 236, 255),
            top_highlight=(186, 134, 255, 255),
        )
        d.rectangle([162, 186, 208, 322], fill=(224, 216, 232, 255), outline=OUTLINE, width=8)
        d.rectangle([304, 186, 350, 322], fill=(186, 174, 200, 255), outline=OUTLINE, width=8)
        lintel = [(140, 148), (372, 148), (358, 200), (154, 200)]
        d.polygon(lintel, fill=(242, 236, 248, 255))
        d.line(lintel + [lintel[0]], fill=OUTLINE, width=8)
        rune = [(256, 208), (290, 258), (256, 308), (222, 258)]
        d.polygon(rune, fill=(92, 228, 255, 255))
        d.line(rune + [rune[0]], fill=(255, 255, 255, 255), width=6)
        _draw_sparkle(d, 102, 92, 26, fill=(214, 246, 255, 255))
        _draw_sparkle(d, 412, 90, 26, fill=(214, 246, 255, 255))
        _draw_sparkle(d, 112, 306, 20)

    return _compose_pop((126, 424, 386, 476), (256, 214, 218, 170, (176, 114, 255)), paint)


def draw_find_resource_cache() -> Image.Image:
    def paint(fg, d):
        # Radiant golden sunbeam fan rising from behind the cracked-open lid
        rays = Image.new("RGBA", (512, 512), (0, 0, 0, 0))
        rd = ImageDraw.Draw(rays)
        rd.polygon([(196, 178), (92, 56), (168, 42), (228, 170)], fill=(255, 240, 142, 165))
        rd.polygon([(236, 168), (218, 34), (294, 34), (276, 168)], fill=(255, 246, 178, 180))
        rd.polygon([(284, 170), (344, 42), (420, 56), (316, 178)], fill=(255, 240, 142, 165))
        fg.alpha_composite(rays)

        # Crisp bright ivory sticker halo around open treasure chest so it never blends into brown roofs
        d.rounded_rectangle([80, 108, 432, 398], radius=48, fill=(255, 253, 244, 255), outline=OUTLINE, width=8)

        # Tilted open curved wooden & gold chest lid (upper back)
        d.rounded_rectangle([94, 120, 418, 224], radius=38, fill=(216, 138, 30, 255), outline=OUTLINE, width=9)
        for bx in (138, 348):
            d.rectangle([bx, 122, bx + 26, 214], fill=(255, 212, 72, 255), outline=OUTLINE, width=6)

        # Glowing treasure interior packed with golden coins & turquoise/ruby gems
        d.rectangle([104, 198, 408, 246], fill=(58, 34, 18, 255), outline=OUTLINE, width=7)
        for gx, gy, gr, gcol in (
            (156, 216, 20, (255, 220, 72, 255)),
            (196, 212, 22, (255, 232, 118, 255)),
            (256, 208, 24, (42, 226, 242, 255)),
            (314, 212, 22, (255, 220, 72, 255)),
            (356, 216, 20, (255, 76, 138, 255)),
        ):
            d.ellipse([gx - gr, gy - gr, gx + gr, gy + gr], fill=gcol, outline=OUTLINE, width=5)

        # Solid chest front wall + bright gold trim bands + glowing turquoise lock clasp
        d.rectangle([94, 232, 418, 386], fill=(182, 102, 22, 255), outline=OUTLINE, width=9)
        for bx in (138, 348):
            d.rectangle([bx, 232, bx + 26, 386], fill=(255, 212, 72, 255), outline=OUTLINE, width=6)
        d.rectangle([94, 226, 418, 258], fill=(255, 212, 72, 255), outline=OUTLINE, width=7)
        d.rounded_rectangle([224, 224, 288, 302], radius=14, fill=(255, 212, 72, 255), outline=OUTLINE, width=7)
        d.ellipse([236, 240, 276, 282], fill=(42, 226, 242, 255), outline=OUTLINE, width=5)

        _draw_sparkle(d, 108, 86, 26)
        _draw_sparkle(d, 258, 72, 24, fill=(176, 248, 255, 255))
        _draw_sparkle(d, 408, 92, 26)

    return _compose_pop((96, 422, 416, 474), (256, 234, 226, 174, (255, 218, 78)), paint)


def draw_struct_hut() -> Image.Image:
    """Cozy primitive caveman-style shelter: mossy boulder ridge, stitched animal-hide tent, wooden poles & glowing campfire."""
    def paint(_, d):
        # Earthy mossy turf camp ring (distinct from brick/plaster Lv.2 Homestead)
        d.ellipse([78, 336, 434, 446], fill=(122, 162, 74, 255), outline=OUTLINE, width=10)
        d.ellipse([104, 352, 408, 430], fill=(168, 134, 92, 255))

        # Back boulder ridge supporting the primitive hide tent
        boulder = [(110, 342), (128, 224), (192, 186), (256, 206), (242, 348)]
        d.polygon(boulder, fill=(134, 132, 122, 255))
        d.polygon([(128, 224), (192, 186), (222, 258), (118, 286)], fill=(176, 174, 160, 255))
        d.line(boulder + [boulder[0]], fill=OUTLINE, width=10)

        # Crossed timber teepee / ridge poles sticking up at the peak
        for px0, py0, px1, py1 in ((184, 358, 272, 108), (332, 358, 232, 108), (256, 138, 256, 98)):
            d.line([(px0, py0), (px1, py1)], fill=(118, 72, 34, 255), width=16)
            d.line([(px0, py0), (px1, py1)], fill=OUTLINE, width=6)

        # Stitched warm tan/ochre animal-hide canopy (A-frame lean-to)
        tent = [(118, 376), (256, 138), (398, 376)]
        d.polygon(tent, fill=(208, 152, 92, 255))
        d.polygon([(256, 138), (398, 376), (256, 376)], fill=(172, 118, 66, 255))
        # Dark-brown hide patches & stitch marks
        d.ellipse([172, 256, 212, 294], fill=(132, 82, 46, 255))
        d.ellipse([306, 282, 352, 322], fill=(116, 68, 38, 255))
        d.line([(208, 204), (298, 204)], fill=(244, 218, 176, 255), width=6)
        d.line(tent + [tent[0]], fill=OUTLINE, width=11)

        # Dark tent opening flap with warm amber inner firelight
        door = [(210, 376), (256, 246), (304, 376)]
        d.polygon(door, fill=(58, 34, 20, 255))
        d.polygon([(226, 376), (256, 292), (288, 376)], fill=(240, 146, 44, 150))
        d.line(door + [door[0]], fill=OUTLINE, width=9)

        # Foreground crackling campfire with river stones & smoke puff
        for sx, sy in ((220, 404), (238, 418), (262, 422), (286, 416), (302, 402)):
            d.ellipse([sx - 13, sy - 10, sx + 13, sy + 10], fill=(156, 152, 142, 255), outline=OUTLINE, width=5)
        d.line([(236, 406), (286, 388)], fill=(116, 66, 30, 255), width=10)
        d.line([(286, 406), (236, 388)], fill=(116, 66, 30, 255), width=10)
        d.polygon([(242, 402), (254, 354), (268, 378), (276, 344), (284, 402)], fill=(255, 134, 34, 255), outline=OUTLINE)
        d.polygon([(250, 400), (261, 366), (274, 400)], fill=(255, 224, 76, 255))
        # Cute cozy smoke curls rising from the peak
        for sx, sy, sr in ((276, 90, 14), (294, 68, 18), (318, 48, 12)):
            d.ellipse([sx - sr, sy - sr, sx + sr, sy + sr], fill=(255, 252, 244, 220), outline=(146, 136, 122, 255), width=4)

        # Mossy accent stones left/right
        d.ellipse([108, 348, 152, 386], fill=(144, 142, 132, 255), outline=OUTLINE, width=6)
        d.ellipse([362, 348, 406, 388], fill=(138, 136, 126, 255), outline=OUTLINE, width=6)

    return _compose_pop((76, 382, 436, 454), (261, 380, 120, 62, (255, 174, 62)), paint, sticker_rim=True)


def draw_struct_hut_lv2() -> Image.Image:
    def paint(_, d):
        # Upgraded Dutch half-timber farmhouse with terracotta tile roof & supply porch
        _draw_stone_plinth(d, 74, 438, 372, 426, (224, 122, 56, 255))

        # Main cream plaster & timber-framed farmhouse body
        d.rectangle([108, 220, 344, 384], fill=(226, 210, 178, 255), outline=OUTLINE, width=9)
        d.rectangle([108, 220, 226, 384], fill=(248, 238, 214, 255))
        d.line([(108, 220), (344, 220), (344, 384), (108, 384), (108, 220)], fill=OUTLINE, width=9)
        for bx in (108, 220, 330):
            d.rectangle([bx, 220, bx + 14, 384], fill=(138, 86, 42, 255), outline=OUTLINE, width=5)

        # Arched oak door + twin glowing hearth windows
        d.rounded_rectangle([142, 286, 202, 384], radius=22, fill=(134, 82, 40, 255), outline=OUTLINE, width=8)
        d.line([(172, 288), (172, 382)], fill=OUTLINE, width=5)
        d.ellipse([186, 336, 196, 346], fill=(255, 220, 86, 255), outline=OUTLINE, width=3)
        d.rectangle([252, 274, 310, 330], fill=(255, 224, 86, 255), outline=OUTLINE, width=7)
        d.line([(281, 274), (281, 330)], fill=OUTLINE, width=5)
        d.line([(252, 302), (310, 302)], fill=OUTLINE, width=5)

        # Right-side wooden supply porch & logistics crates (Remote Logistics visual cue)
        d.rectangle([344, 286, 422, 384], fill=(182, 128, 72, 255), outline=OUTLINE, width=8)
        porch_roof = [(338, 288), (434, 288), (416, 246), (344, 246)]
        d.polygon(porch_roof, fill=(176, 68, 46, 255))
        d.line(porch_roof + [porch_roof[0]], fill=OUTLINE, width=7)
        d.rectangle([358, 334, 396, 384], fill=(214, 154, 78, 255), outline=OUTLINE, width=6)
        d.line([(358, 334), (396, 384)], fill=OUTLINE, width=4)
        d.rectangle([386, 346, 416, 384], fill=(196, 136, 64, 255), outline=OUTLINE, width=6)

        # Red-brick chimney + warm smoke puffs
        d.rectangle([282, 92, 326, 176], fill=(176, 74, 58, 255), outline=OUTLINE, width=7)
        d.rectangle([274, 80, 334, 98], fill=(224, 214, 198, 255), outline=OUTLINE, width=6)
        for sx, sy, sr in ((312, 58, 15), (332, 38, 19), (356, 24, 13)):
            d.ellipse([sx - sr, sy - sr, sx + sr, sy + sr], fill=(255, 255, 255, 235), outline=OUTLINE, width=5)

        # Steep terracotta-tiled Dutch gable roof + gold trim
        roof = [(78, 232), (374, 232), (226, 78)]
        d.polygon(roof, fill=(212, 91, 62, 255))
        d.polygon([(78, 232), (226, 232), (226, 78)], fill=(240, 124, 86, 255))
        d.line(roof + [roof[0]], fill=OUTLINE, width=9)
        for ty in (128, 166, 202):
            span = int((ty - 78) * 0.92)
            d.line([(226 - span, ty), (226 + span, ty)], fill=(158, 56, 36, 255), width=5)

        # Central illuminated dormer window on roof
        d.polygon([(194, 196), (258, 196), (226, 142)], fill=(232, 184, 72, 255), outline=OUTLINE)
        d.line([(194, 196), (258, 196), (226, 142), (194, 196)], fill=OUTLINE, width=7)
        d.ellipse([210, 164, 242, 194], fill=(255, 232, 112, 255), outline=OUTLINE, width=5)

        # Gold-trimmed homestead banner at gable peak
        d.line([(226, 78), (226, 28)], fill=OUTLINE, width=8)
        d.polygon([(226, 28), (310, 46), (226, 64)], fill=(232, 184, 72, 255), outline=OUTLINE)
        d.polygon([(226, 36), (284, 46), (226, 56)], fill=(212, 91, 62, 255))

    return _compose_pop((66, 410, 446, 468), (256, 238, 224, 166, (240, 134, 84)), paint)


def draw_struct_hut_lv3() -> Image.Image:
    def paint(_, d):
        # Two-story cut-stone & oak Guild Lodge with glowing cyan Relic Display window
        _draw_stone_plinth(d, 74, 438, 372, 426, (42, 138, 104, 255))

        # Ground-floor cut stone hall base
        d.rectangle([104, 278, 408, 384], fill=(208, 202, 188, 255), outline=OUTLINE, width=9)
        d.rectangle([104, 278, 256, 384], fill=(232, 226, 212, 255))
        d.line([(104, 278), (408, 278), (408, 384), (104, 384), (104, 278)], fill=OUTLINE, width=9)

        # Upper half-timbered guild hall story
        d.rectangle([118, 198, 394, 282], fill=(224, 208, 174, 255), outline=OUTLINE, width=8)
        d.rectangle([118, 198, 256, 282], fill=(246, 236, 208, 255))
        d.line([(118, 198), (394, 198), (394, 282), (118, 282), (118, 198)], fill=OUTLINE, width=8)
        for bx in (118, 192, 310, 380):
            d.rectangle([bx, 198, bx + 14, 282], fill=(134, 82, 40, 255), outline=OUTLINE, width=5)

        # Fortified arched oak doorway + flanking warm lancet windows
        d.rounded_rectangle([222, 298, 290, 384], radius=28, fill=(130, 78, 38, 255), outline=OUTLINE, width=8)
        d.line([(256, 300), (256, 382)], fill=OUTLINE, width=5)
        for wx in (140, 336):
            d.rounded_rectangle([wx, 306, wx + 38, 356], radius=14, fill=(255, 222, 88, 255), outline=OUTLINE, width=6)

        # Emerald-slate steep pitched lodge roof with gold ridge crest
        roof = [(84, 210), (428, 210), (350, 96), (256, 68), (162, 96)]
        d.polygon(roof, fill=(42, 122, 94, 255))
        d.polygon([(84, 210), (256, 210), (256, 68), (162, 96)], fill=(70, 168, 130, 255))
        d.line(roof + [roof[0]], fill=OUTLINE, width=9)
        d.rectangle([160, 88, 352, 106], fill=(244, 194, 68, 255), outline=OUTLINE, width=6)

        # Central glowing cyan-gold Relic Display alcove window on upper story (Relic Slot #1 cue)
        d.rounded_rectangle([222, 186, 290, 270], radius=28, fill=(244, 194, 68, 255), outline=OUTLINE, width=7)
        d.rounded_rectangle([232, 196, 280, 260], radius=22, fill=(92, 228, 255, 255), outline=OUTLINE, width=5)
        d.ellipse([246, 212, 266, 236], fill=(255, 252, 224, 255))

        # Twin emerald & gold guild pennants on roof shoulders
        for fx in (162, 350):
            d.line([(fx, 96), (fx, 36)], fill=OUTLINE, width=7)
            d.polygon([(fx, 36), (fx + 56, 52), (fx, 68)], fill=(70, 168, 130, 255), outline=OUTLINE)
            d.polygon([(fx, 44), (fx + 38, 52), (fx, 60)], fill=(255, 216, 74, 255))

    return _compose_pop((66, 410, 446, 468), (256, 236, 224, 166, (82, 216, 178)), paint)


def draw_struct_hut_lv4() -> Image.Image:
    def paint(_, d):
        # Heroic Ivory-Stone & Royal-Gold Citadel Keep with Twin Turrets & Radiant Beacon Spire
        _draw_stone_plinth(d, 70, 442, 372, 426, (232, 178, 42, 255))

        # Central fortified ivory-stone keep wall
        d.rectangle([156, 206, 356, 384], fill=(224, 216, 198, 255), outline=OUTLINE, width=9)
        d.rectangle([156, 206, 256, 384], fill=(246, 240, 224, 255))
        d.line([(156, 206), (356, 206), (356, 384), (156, 384), (156, 206)], fill=OUTLINE, width=9)
        # Keep battlements
        for bx in range(158, 344, 38):
            d.rectangle([bx, 186, bx + 26, 210], fill=(244, 238, 220, 255), outline=OUTLINE, width=6)

        # Twin flanking crenelated turrets with sapphire roofs & gold trim
        for tx0, tx1, mid, light_side in ((88, 164, 126, True), (348, 424, 386, False)):
            d.rectangle([tx0, 176, tx1, 384], fill=(222, 214, 196, 255), outline=OUTLINE, width=8)
            if light_side:
                d.rectangle([tx0, 176, mid, 384], fill=(246, 240, 224, 255))
            d.line([(tx0, 176), (tx1, 176), (tx1, 384), (tx0, 384), (tx0, 176)], fill=OUTLINE, width=8)
            d.rectangle([tx0 - 8, 162, tx1 + 8, 184], fill=(232, 178, 42, 255), outline=OUTLINE, width=6)
            cap = [(tx0 - 6, 162), (tx1 + 6, 162), (mid, 96)]
            d.polygon(cap, fill=(40, 110, 224, 255))
            d.polygon([(tx0 - 6, 162), (mid, 162), (mid, 96)], fill=(86, 152, 248, 255))
            d.line(cap + [cap[0]], fill=OUTLINE, width=8)
            d.line([(mid, 96), (mid, 60)], fill=OUTLINE, width=6)
            d.polygon([(mid, 60), (mid + 44, 72), (mid, 84)], fill=(255, 212, 72, 255), outline=OUTLINE)

        # Central tall royal sapphire spire crowned with Wayfarer's Beacon lantern
        d.rectangle([206, 114, 306, 206], fill=(240, 234, 216, 255), outline=OUTLINE, width=8)
        spire = [(192, 118), (320, 118), (256, 36)]
        d.polygon(spire, fill=(40, 110, 224, 255))
        d.polygon([(192, 118), (256, 118), (256, 36)], fill=(96, 168, 252, 255))
        d.line(spire + [spire[0]], fill=OUTLINE, width=9)

        # Radiant golden Wayfarer's Beacon lantern + sparkles at spire apex
        d.ellipse([230, 12, 282, 64], fill=(255, 212, 72, 255), outline=OUTLINE, width=7)
        d.ellipse([242, 24, 270, 52], fill=(255, 252, 212, 255))
        _draw_sparkle(d, 174, 48, 22, fill=(255, 242, 148, 255))
        _draw_sparkle(d, 338, 48, 22, fill=(255, 242, 148, 255))

        # Twin relic medallion windows flanking upper central tower
        for rx in (176, 310):
            d.ellipse([rx, 234, rx + 26, 260], fill=(92, 228, 255, 255), outline=OUTLINE, width=5)
        d.rounded_rectangle([232, 134, 280, 184], radius=18, fill=(255, 220, 82, 255), outline=OUTLINE, width=6)

        # Grand royal-gold arched keep gate
        d.rounded_rectangle([216, 286, 296, 384], radius=32, fill=(232, 178, 42, 255), outline=OUTLINE, width=8)
        d.rounded_rectangle([226, 296, 286, 384], radius=24, fill=(134, 82, 40, 255), outline=OUTLINE, width=6)
        d.line([(256, 298), (256, 382)], fill=OUTLINE, width=5)

    return _compose_pop((62, 410, 450, 468), (256, 232, 230, 174, (255, 212, 72)), paint)


def draw_struct_hut_lv5() -> Image.Image:
    def paint(_, d):
        # Grand Manor (Lv.5): Burgundy-slate gabled manor wings, cream limestone masonry, gold crest & clock tower
        _draw_stone_plinth(d, 58, 454, 372, 426, (216, 162, 46, 255))

        # Wide symmetrical manor wings
        d.rectangle([74, 246, 438, 386], fill=(224, 212, 188, 255), outline=OUTLINE, width=9)
        d.rectangle([74, 246, 256, 386], fill=(244, 234, 212, 255))
        d.line([(74, 246), (438, 246), (438, 386), (74, 386), (74, 246)], fill=OUTLINE, width=9)

        # Steep burgundy-plum manor roofs with gold fascia trim
        wing_roof = [(58, 252), (454, 252), (402, 176), (110, 176)]
        d.polygon(wing_roof, fill=(138, 40, 68, 255))
        d.polygon([(58, 252), (256, 252), (256, 176), (110, 176)], fill=(172, 62, 92, 255))
        d.line(wing_roof + [wing_roof[0]], fill=OUTLINE, width=9)
        d.line([(62, 252), (450, 252)], fill=(238, 188, 56, 255), width=8)

        # Side dormer gables with golden mullioned windows
        for gx in (106, 354):
            d.rectangle([gx, 210, gx + 52, 248], fill=(244, 234, 212, 255), outline=OUTLINE, width=6)
            gable = [(gx - 8, 212), (gx + 60, 212), (gx + 26, 168)]
            d.polygon(gable, fill=(156, 48, 78, 255))
            d.line(gable + [gable[0]], fill=OUTLINE, width=6)
            d.rounded_rectangle([gx + 14, 218, gx + 38, 242], radius=6, fill=(255, 224, 110, 255), outline=OUTLINE, width=5)

        # Tall central limestone clock tower with emerald-teal dome & gold finial
        d.rectangle([194, 108, 318, 386], fill=(232, 222, 198, 255), outline=OUTLINE, width=9)
        d.rectangle([194, 108, 256, 386], fill=(248, 240, 220, 255))
        d.line([(194, 108), (318, 108), (318, 386), (194, 386), (194, 108)], fill=OUTLINE, width=9)
        dome = [(182, 114), (330, 114), (256, 32)]
        d.polygon(dome, fill=(116, 34, 62, 255))
        d.polygon([(182, 114), (256, 114), (256, 32)], fill=(164, 58, 90, 255))
        d.line(dome + [dome[0]], fill=OUTLINE, width=9)
        d.ellipse([236, 14, 276, 54], fill=(255, 214, 72, 255), outline=OUTLINE, width=6)

        # Ornate clock face on central tower
        d.ellipse([222, 134, 290, 202], fill=(255, 248, 224, 255), outline=(218, 168, 42, 255), width=7)
        d.ellipse([222, 134, 290, 202], outline=OUTLINE, width=5)
        d.line([(256, 168), (256, 146)], fill=OUTLINE, width=5)
        d.line([(256, 168), (274, 168)], fill=OUTLINE, width=5)

        # Lit manor wing windows + grand arched double doors
        for wx in (106, 150, 336, 380):
            d.rounded_rectangle([wx, 286, wx + 28, 332], radius=8, fill=(255, 222, 104, 255), outline=OUTLINE, width=6)
        d.rounded_rectangle([220, 286, 292, 386], radius=32, fill=(228, 176, 46, 255), outline=OUTLINE, width=8)
        d.rounded_rectangle([230, 296, 282, 386], radius=24, fill=(116, 68, 36, 255), outline=OUTLINE, width=6)
        d.line([(256, 298), (256, 384)], fill=OUTLINE, width=5)

        # Twin courtyard lanterns & subtle sparkles
        for lx in (198, 314):
            d.ellipse([lx - 10, 326, lx + 10, 346], fill=(255, 232, 128, 255), outline=OUTLINE, width=4)
        _draw_sparkle(d, 168, 56, 20, fill=(255, 238, 140, 255))
        _draw_sparkle(d, 344, 56, 20, fill=(255, 238, 140, 255))

    return _compose_pop((52, 412, 460, 470), (256, 230, 236, 182, (255, 212, 72)), paint)


def draw_struct_hut_lv6() -> Image.Image:
    def paint(_, d):
        # Starlight Sanctuary (Lv.6): Marble celestial palace, indigo-gold domes, glowing cyan starlight crystal & halo
        _draw_stone_plinth(d, 50, 462, 372, 428, (92, 228, 255, 255))

        # Wide ivory marble colonnade wings
        d.rectangle([68, 250, 444, 388], fill=(232, 230, 222, 255), outline=OUTLINE, width=9)
        d.rectangle([68, 250, 256, 388], fill=(250, 248, 242, 255))
        d.line([(68, 250), (444, 250), (444, 388), (68, 388), (68, 250)], fill=OUTLINE, width=9)
        d.line([(68, 252), (444, 252)], fill=(238, 192, 62, 255), width=8)

        # Twin flanking celestial domed observatories
        for cx in (116, 396):
            d.rectangle([cx - 38, 186, cx + 38, 254], fill=(242, 240, 232, 255), outline=OUTLINE, width=7)
            d.pieslice([cx - 46, 128, cx + 46, 220], 180, 360, fill=(44, 68, 178, 255), outline=OUTLINE, width=8)
            d.pieslice([cx - 46, 128, cx + 46, 220], 180, 270, fill=(78, 114, 228, 255))
            d.line([(cx - 46, 174), (cx + 46, 174)], fill=(246, 200, 68, 255), width=6)
            d.ellipse([cx - 10, 112, cx + 10, 132], fill=(92, 228, 255, 255), outline=OUTLINE, width=5)

        # Central soaring sanctuary nave & celestial spire
        d.rectangle([170, 136, 342, 388], fill=(236, 234, 226, 255), outline=OUTLINE, width=9)
        d.rectangle([170, 136, 256, 388], fill=(252, 250, 244, 255))
        d.line([(170, 136), (342, 136), (342, 388), (170, 388), (170, 136)], fill=OUTLINE, width=9)

        # Indigo-royal dome + soaring gold spire
        d.pieslice([158, 72, 354, 204], 180, 360, fill=(44, 62, 172, 255), outline=OUTLINE, width=9)
        d.pieslice([158, 72, 354, 204], 180, 270, fill=(84, 118, 232, 255))
        d.line([(160, 138), (352, 138)], fill=(248, 204, 70, 255), width=8)

        # Floating Starlight Crystal & golden halo ring at apex
        d.ellipse([212, 16, 300, 74], outline=(255, 218, 86, 255), width=6)
        crystal = [(256, 4), (284, 42), (256, 80), (228, 42)]
        d.polygon(crystal, fill=(92, 228, 255, 255))
        d.polygon([(256, 4), (256, 80), (228, 42)], fill=(196, 248, 255, 255))
        d.line(crystal + [crystal[0]], fill=OUTLINE, width=7)

        # Glowing starlight stained-glass rose window + flanking cyan arches
        d.ellipse([220, 162, 292, 234], fill=(92, 228, 255, 255), outline=(238, 192, 62, 255), width=8)
        d.ellipse([220, 162, 292, 234], outline=OUTLINE, width=5)
        d.ellipse([240, 182, 272, 214], fill=(255, 252, 220, 255))
        for wx in (96, 134, 352, 390):
            d.rounded_rectangle([wx, 286, wx + 26, 342], radius=12, fill=(102, 230, 255, 255), outline=OUTLINE, width=6)

        # Grand golden sanctuary portal
        d.rounded_rectangle([216, 278, 296, 388], radius=38, fill=(244, 196, 62, 255), outline=OUTLINE, width=8)
        d.rounded_rectangle([226, 288, 286, 388], radius=30, fill=(44, 62, 162, 255), outline=OUTLINE, width=6)
        d.ellipse([246, 318, 266, 338], fill=(142, 240, 255, 255))

        # Orbiting starlight sparkles
        for sx, sy, sr in ((164, 48, 22), (348, 48, 22), (76, 108, 16), (436, 108, 16)):
            _draw_sparkle(d, sx, sy, sr, fill=(255, 248, 180, 255))

    return _compose_pop((44, 412, 468, 472), (256, 224, 244, 192, (92, 228, 255)), paint)


def draw_struct_farm() -> Image.Image:
    def paint(_, d):
        # Fortified meadow plinth with emerald green accent trim
        _draw_stone_plinth(d, 82, 430, 372, 426, (82, 178, 66, 255))

        # Cylindrical timber & golden-roofed Grain Silo on the right side
        d.rectangle([288, 186, 404, 384], fill=(208, 148, 72, 255), outline=OUTLINE, width=8)
        d.rectangle([288, 186, 344, 384], fill=(232, 176, 98, 255))
        d.line([(288, 186), (404, 186), (404, 384), (288, 384), (288, 186)], fill=OUTLINE, width=8)
        # Iron hoop bands on silo
        for hy in (242, 304, 356):
            d.line([(288, hy), (404, hy)], fill=(86, 96, 108, 255), width=7)
        # Silo domed golden roof
        d.chord([282, 126, 410, 232], start=180, end=360, fill=(244, 194, 68, 255), outline=OUTLINE, width=8)
        d.line([(282, 186), (410, 186)], fill=OUTLINE, width=7)

        # Dutch Polder Windmill tower on left-center (warm barn-red brick lower, cream upper cap)
        tower = [(114, 384), (286, 384), (264, 154), (136, 154)]
        d.polygon(tower, fill=(184, 62, 48, 255))
        d.polygon([(114, 384), (200, 384), (200, 154), (136, 154)], fill=(214, 82, 62, 255))
        d.line(tower + [tower[0]], fill=OUTLINE, width=9)
        # Green timber collar & dark arched door
        d.rectangle([130, 154, 270, 182], fill=(64, 162, 64, 255), outline=OUTLINE, width=6)
        d.rounded_rectangle([170, 300, 230, 384], radius=24, fill=(116, 68, 36, 255), outline=OUTLINE, width=7)

        # Windmill cream-thatch domed cap
        cap = [(126, 160), (274, 160), (244, 98), (200, 74), (156, 98)]
        d.polygon(cap, fill=(238, 224, 192, 255))
        d.line(cap + [cap[0]], fill=OUTLINE, width=8)

        # Bold diagonal white-lattice wooden sails in unmistakable X silhouette
        hub_x, hub_y = 200, 134
        for ang_deg in (42, 132, 222, 312):
            ang = math.radians(ang_deg)
            ux, uy = math.cos(ang), math.sin(ang)
            px, py = -uy, ux
            # Spar
            x_end, y_end = hub_x + ux * 118, hub_y + uy * 118
            d.line([(hub_x, hub_y), (x_end, y_end)], fill=OUTLINE, width=12)
            # Lattice sail paddle offset beside spar
            p1 = (hub_x + ux * 26, hub_y + uy * 26)
            p2 = (hub_x + ux * 114, hub_y + uy * 114)
            p3 = (p2[0] + px * 26, p2[1] + py * 26)
            p4 = (p1[0] + px * 26, p1[1] + py * 26)
            d.polygon([p1, p2, p3, p4], fill=(252, 248, 236, 255))
            d.line([p1, p2, p3, p4, p1], fill=OUTLINE, width=5)
            d.line([(p1[0] + px * 13, p1[1] + py * 13), (p2[0] + px * 13, p2[1] + py * 13)], fill=OUTLINE, width=3)
        d.ellipse([hub_x - 16, hub_y - 16, hub_x + 16, hub_y + 16], fill=(244, 194, 68, 255), outline=OUTLINE, width=6)

        # Bundled golden wheat sheaves at the silo base
        for wx in (312, 344, 376):
            sheaf = [(wx - 14, 388), (wx + 14, 388), (wx + 10, 326), (wx - 10, 326)]
            d.polygon(sheaf, fill=(244, 194, 68, 255))
            d.line(sheaf + [sheaf[0]], fill=OUTLINE, width=5)
        d.rectangle([296, 354, 392, 366], fill=(200, 78, 60, 255), outline=OUTLINE, width=4)

    return _compose_pop((72, 410, 440, 468), (256, 236, 218, 168, (244, 194, 68)), paint)


def draw_struct_market() -> Image.Image:
    def paint(_, d):
        # Fortified cobblestone trading plinth with crimson-gold guild trim
        _draw_stone_plinth(d, 74, 438, 372, 426, (216, 68, 56, 255))

        # Back timber stall wall & warm shaded interior
        d.rectangle([114, 216, 398, 384], fill=(122, 74, 38, 255), outline=OUTLINE, width=9)
        d.rectangle([130, 230, 382, 340], fill=(82, 48, 26, 255))

        # Timber corner support posts
        for px in (110, 382):
            d.rectangle([px, 160, px + 22, 386], fill=(172, 114, 60, 255), outline=OUTLINE, width=7)

        # Front counter bench
        d.rectangle([104, 304, 408, 386], fill=(186, 128, 68, 255), outline=OUTLINE, width=8)
        d.rectangle([104, 304, 408, 326], fill=(232, 178, 108, 255), outline=OUTLINE, width=7)

        # Crates & goods on counter (apple basket, golden wheat loaf, blue-slate stone brick)
        d.ellipse([142, 266, 206, 310], fill=(228, 62, 62, 255), outline=OUTLINE, width=6)
        d.ellipse([156, 272, 174, 290], fill=(255, 134, 118, 255))
        d.rounded_rectangle([222, 274, 290, 310], radius=16, fill=(242, 182, 66, 255), outline=OUTLINE, width=6)
        d.polygon([(310, 310), (318, 272), (366, 272), (374, 310)], fill=(138, 156, 174, 255))
        d.line([(310, 310), (318, 272), (366, 272), (374, 310), (310, 310)], fill=OUTLINE, width=6)

        # Crimson & cream striped peaked market awning
        stripes = 6
        x0, x1 = 82, 430
        top_y, bot_y = 112, 202
        sw = (x1 - x0) / stripes
        for i in range(stripes):
            sx0 = x0 + i * sw
            sx1 = sx0 + sw
            tx0 = 116 + i * ((396 - 116) / stripes)
            tx1 = tx0 + ((396 - 116) / stripes)
            col = (216, 68, 56, 255) if i % 2 == 0 else (250, 240, 210, 255)
            poly = [(tx0, top_y), (tx1, top_y), (sx1, bot_y), (sx0, bot_y)]
            d.polygon(poly, fill=col)
            # Scalloped valance flap
            d.chord([sx0, bot_y - 22, sx1, bot_y + 24], start=0, end=180, fill=col, outline=OUTLINE, width=6)
        d.line([(116, top_y), (396, top_y), (x1, bot_y)], fill=OUTLINE, width=9)
        d.line([(116, top_y), (x0, bot_y)], fill=OUTLINE, width=9)
        d.line([(x0, bot_y), (x1, bot_y)], fill=OUTLINE, width=8)

        # Roof gable ridge & hanging golden coin medallion crest
        ridge = [(116, top_y), (256, 66), (396, top_y)]
        d.polygon(ridge, fill=(186, 52, 44, 255))
        d.polygon([(116, top_y), (256, 66), (256, top_y)], fill=(232, 88, 72, 255))
        d.line(ridge + [ridge[0]], fill=OUTLINE, width=8)

        d.ellipse([212, 28, 300, 116], fill=(224, 154, 30, 255), outline=OUTLINE, width=8)
        d.ellipse([224, 40, 288, 104], fill=(255, 212, 72, 255), outline=(176, 112, 18, 255), width=4)
        star = [(256, 50), (266, 66), (282, 72), (266, 78), (256, 94), (246, 78), (230, 72), (246, 66)]
        d.polygon(star, fill=(255, 248, 216, 255))
        _draw_sparkle(d, 146, 66, 16, fill=(255, 242, 148, 255))
        _draw_sparkle(d, 366, 66, 16, fill=(255, 242, 148, 255))

    return _compose_pop((66, 410, 446, 468), (256, 238, 224, 168, (255, 202, 76)), paint)


def draw_struct_watchtower() -> Image.Image:
    def paint(_, d):
        # High-contrast drop base & tall cobalt lookout fortress towering over regular cottages
        _draw_stone_plinth(d, 114, 398, 370, 426, (36, 108, 224, 255))
        # Tall tapered stone tower + machicolation battlements
        tower = [(164, 388), (348, 388), (318, 160), (194, 160)]
        d.polygon(tower, fill=(223, 214, 194, 255))
        d.polygon([(164, 388), (256, 388), (256, 160), (194, 160)], fill=(246, 240, 224, 255))
        d.line(tower + [tower[0]], fill=OUTLINE, width=9)
        d.rectangle([176, 144, 336, 182], fill=(166, 108, 56, 255), outline=OUTLINE, width=8)
        # Tall cobalt roof spire + large fluttering golden pennant
        roof = [(146, 152), (366, 152), (256, 36)]
        d.polygon(roof, fill=(36, 108, 224, 255))
        d.polygon([(146, 152), (256, 152), (256, 36)], fill=(104, 168, 255, 255))
        d.line(roof + [roof[0]], fill=OUTLINE, width=9)
        d.line([(256, 36), (256, 10)], fill=OUTLINE, width=7)
        d.polygon([(256, 10), (350, 28), (256, 46)], fill=(255, 212, 72, 255), outline=OUTLINE)
        d.rounded_rectangle([224, 304, 288, 388], radius=22, fill=(138, 86, 44, 255), outline=OUTLINE, width=8)
        d.rectangle([236, 210, 276, 256], fill=(254, 224, 118, 255), outline=OUTLINE, width=7)

    return _compose_pop((96, 410, 416, 468), (256, 240, 212, 162, (92, 162, 255)), paint)


def draw_struct_outpost() -> Image.Image:
    def paint(_, d):
        _draw_stone_plinth(d, 74, 438, 372, 426, (216, 56, 56, 255))
        # Tall Crimson & Gold command pavilion + giant golden war banner + log palisade
        tent = [(110, 326), (256, 98), (402, 326)]
        d.polygon(tent, fill=(216, 56, 56, 255))
        d.polygon([(110, 326), (256, 98), (256, 326)], fill=(242, 92, 82, 255))
        d.line(tent + [tent[0]], fill=OUTLINE, width=9)
        d.polygon([(204, 326), (256, 228), (308, 326)], fill=(76, 48, 30, 255), outline=OUTLINE)
        d.line([(256, 98), (256, 24)], fill=OUTLINE, width=8)
        d.polygon([(256, 24), (370, 50), (256, 76)], fill=(255, 212, 72, 255), outline=OUTLINE)
        for lx in range(86, 408, 44):
            pts = [(lx, 396), (lx, 300), (lx + 18, 278), (lx + 36, 300), (lx + 36, 396)]
            d.polygon(pts, fill=(158, 102, 54, 255))
            d.line(pts + [pts[0]], fill=OUTLINE, width=7)

    return _compose_pop((66, 410, 446, 468), (256, 246, 216, 166, (255, 118, 92)), paint)


def draw_struct_monument() -> Image.Image:
    def paint(_, d):
        _draw_stone_plinth(d, 90, 422, 372, 426, (48, 168, 255, 255))
        d.rectangle([136, 328, 376, 374], fill=(238, 232, 214, 255), outline=OUTLINE, width=8)
        obelisk = [(188, 328), (218, 134), (256, 98), (294, 134), (324, 328)]
        d.polygon(obelisk, fill=(216, 208, 190, 255))
        d.polygon([(188, 328), (218, 134), (256, 98), (256, 328)], fill=(248, 244, 232, 255))
        d.line(obelisk + [obelisk[0]], fill=OUTLINE, width=9)
        gem = [(256, 24), (308, 80), (256, 136), (204, 80)]
        d.polygon(gem, fill=(48, 168, 255, 255))
        d.polygon([(256, 24), (256, 136), (204, 80)], fill=(156, 230, 255, 255))
        d.line(gem + [gem[0]], fill=OUTLINE, width=8)
        _draw_sparkle(d, 146, 78, 24, fill=(182, 242, 255, 255))
        _draw_sparkle(d, 368, 82, 24, fill=(182, 242, 255, 255))

    return _compose_pop((76, 410, 436, 468), (256, 224, 218, 166, (96, 214, 255)), paint)


def draw_struct_building() -> Image.Image:
    def paint(_, d):
        _draw_stone_plinth(d, 84, 428, 372, 426, (240, 128, 32, 255))
        # Tall warm Amber-Orange construction timber frame & crane boom
        d.rectangle([108, 194, 384, 396], fill=(224, 184, 124, 255), outline=OUTLINE, width=9)
        for x in (132, 250, 360):
            d.rectangle([x - 14, 144, x + 14, 396], fill=(240, 128, 32, 255), outline=OUTLINE, width=7)
        d.rectangle([94, 188, 404, 220], fill=(255, 168, 64, 255), outline=OUTLINE, width=7)
        d.rectangle([94, 288, 404, 318], fill=(255, 168, 64, 255), outline=OUTLINE, width=7)
        d.line([(160, 144), (376, 52)], fill=OUTLINE, width=20)
        d.line([(160, 144), (376, 52)], fill=(255, 168, 64, 255), width=11)
        d.line([(364, 58), (364, 148)], fill=OUTLINE, width=7)
        d.rectangle([340, 148, 388, 182], fill=(240, 128, 32, 255), outline=OUTLINE, width=6)

    return _compose_pop((76, 410, 436, 468), (256, 244, 214, 164, (255, 174, 72)), paint)


def draw_hud_food() -> Image.Image:
    def paint(fg, _):
        # Crusty golden baguette angled diagonally so it reads crisply at 20dp HUD size
        loaf = Image.new("RGBA", (512, 512), (0, 0, 0, 0))
        mask = Image.new("L", (512, 512), 0)
        ImageDraw.Draw(mask).rounded_rectangle([68, 190, 444, 322], radius=66, fill=255)

        body = Image.new("RGBA", (512, 512), (0, 0, 0, 0))
        bd = ImageDraw.Draw(body)
        bd.rectangle([68, 190, 444, 322], fill=(232, 160, 48, 255))
        bd.rectangle([68, 268, 444, 322], fill=(196, 116, 32, 255))
        bd.rectangle([68, 190, 444, 232], fill=(248, 207, 102, 255))
        bd.ellipse([120, 202, 392, 220], fill=(255, 234, 158, 255))
        loaf.paste(body, (0, 0), mask)

        ld = ImageDraw.Draw(loaf)
        # Four tapered almond/crescent baker's score slashes across the sunlit upper slope
        for sx in (132, 198, 264, 330):
            slash_box = [
                (sx - 12, 206),
                (sx + 10, 202),
                (sx + 34, 224),
                (sx + 48, 256),
                (sx + 34, 264),
                (sx + 10, 242),
            ]
            crumb_box = [
                (sx - 4, 210),
                (sx + 12, 208),
                (sx + 30, 228),
                (sx + 40, 252),
                (sx + 28, 256),
                (sx + 8, 236),
            ]
            ld.polygon(slash_box, fill=(158, 84, 24, 255))
            ld.polygon(crumb_box, fill=(255, 243, 200, 255))
            ld.line([(sx - 10, 208), (sx + 10, 242), (sx + 34, 264)], fill=OUTLINE, width=5)

        ld.rounded_rectangle([68, 190, 444, 322], radius=66, outline=OUTLINE, width=13)
        rotated = loaf.rotate(38, resample=Image.Resampling.BICUBIC)
        fg.alpha_composite(rotated)

    return _compose_res((72, 366, 440, 444), paint)


def draw_hud_wood() -> Image.Image:
    def draw_side_log(d: ImageDraw.ImageDraw, x0: int, x1: int, cy: int, r: int) -> None:
        rx = int(r * 0.46)
        # Rounded left back cap + shaded bark body
        d.ellipse([x0 - rx, cy - r, x0 + rx, cy + r], fill=(150, 94, 50, 255), outline=OUTLINE, width=10)
        d.rectangle([x0, cy - r, x1, cy + r], fill=(150, 94, 50, 255))
        d.rectangle([x0 - 2, cy - r + 7, x1, cy - int(r * 0.30)], fill=(184, 120, 66, 255))
        d.rectangle([x0 - 2, cy + int(r * 0.34), x1, cy + r - 7], fill=(110, 66, 32, 255))
        for gx0, gx1, gy in (
            (x0 + 18, x0 + 96, cy - int(r * 0.14)),
            (x0 + 116, x1 - rx - 18, cy + int(r * 0.12)),
            (x0 + 36, x0 + 144, cy + int(r * 0.44)),
        ):
            d.line([(gx0, gy), (gx1, gy)], fill=(92, 52, 24, 255), width=6)
        d.line([(x0, cy - r), (x1, cy - r)], fill=OUTLINE, width=10)
        d.line([(x0, cy + r), (x1, cy + r)], fill=OUTLINE, width=10)

        # Oval cut end-grain face on the right end with heartwood rings
        d.ellipse([x1 - rx, cy - r, x1 + rx, cy + r], fill=(232, 190, 130, 255), outline=OUTLINE, width=10)
        d.ellipse(
            [x1 - int(rx * 0.72), cy - int(r * 0.72), x1 + int(rx * 0.72), cy + int(r * 0.72)],
            fill=(246, 216, 164, 255),
            outline=(168, 109, 59, 255),
            width=5,
        )
        d.ellipse(
            [x1 - int(rx * 0.36), cy - int(r * 0.36), x1 + int(rx * 0.36), cy + int(r * 0.36)],
            outline=(168, 109, 59, 255),
            width=4,
        )

    def paint(_, d):
        # 3 stacked side/3-4 view timber logs staggered so all 3 barrels & cut ends read clearly
        draw_side_log(d, 128, 434, 306, 50)
        draw_side_log(d, 76, 374, 358, 52)
        draw_side_log(d, 102, 400, 240, 50)

        # Hemp rope binding band wrapping tightly around the bundle
        d.rounded_rectangle([212, 188, 240, 412], radius=10, fill=(228, 200, 136, 255))
        d.rectangle([228, 192, 238, 408], fill=(184, 150, 86, 255))
        for ry in range(214, 398, 34):
            d.line([(214, ry), (238, ry + 16)], fill=(160, 126, 68, 255), width=5)
        d.rounded_rectangle([212, 188, 240, 412], radius=10, outline=OUTLINE, width=8)

        # Curved fresh green leaf sprout peeking off the top-left log
        leaf = [
            (164, 190),
            (132, 174),
            (114, 146),
            (112, 122),
            (142, 120),
            (172, 136),
            (184, 164),
            (178, 188),
        ]
        d.polygon(leaf, fill=(88, 200, 72, 255))
        d.line(leaf + [leaf[0]], fill=OUTLINE, width=8)
        d.line([(170, 184), (126, 136)], fill=(52, 138, 42, 255), width=5)

    return _compose_res((72, 366, 440, 444), paint)


def draw_struct_farm_lv2() -> Image.Image:
    """Warm fairy-tale Dutch Windmill Estate with thatched cap, timber sails, wheat tufts, and flower boxes."""
    def paint(_, d):
        # Cozy mossy stone & flower plinth
        d.ellipse([96, 336, 416, 444], fill=(116, 178, 72, 255), outline=OUTLINE, width=10)
        d.ellipse([116, 348, 396, 428], fill=(150, 206, 92, 255))
        # Tapered cream plaster & warm brick windmill tower
        tower = [(174, 398), (198, 176), (314, 176), (338, 398)]
        d.polygon(tower, fill=(246, 232, 198, 255))
        d.polygon([(264, 176), (314, 176), (338, 398), (272, 398)], fill=(224, 202, 162, 255))
        # Warm brick skirt band
        d.polygon([(174, 398), (186, 310), (326, 310), (338, 398)], fill=(198, 118, 78, 255))
        d.polygon([(268, 310), (326, 310), (338, 398), (274, 398)], fill=(166, 90, 56, 255))
        d.line(tower + [tower[0]], fill=OUTLINE, width=11)
        # Wooden balcony gallery
        d.rounded_rectangle([162, 294, 350, 316], radius=6, fill=(144, 92, 48, 255), outline=OUTLINE, width=8)
        # Arched timber door + glowing amber window
        d.rounded_rectangle([226, 338, 286, 400], radius=24, fill=(120, 72, 38, 255), outline=OUTLINE, width=8)
        d.ellipse([238, 224, 274, 260], fill=(255, 224, 112, 255), outline=OUTLINE, width=7)
        d.line([(256, 224), (256, 260)], fill=OUTLINE, width=5)
        d.line([(238, 242), (274, 242)], fill=OUTLINE, width=5)
        # Cozy red-thatched domed cap
        cap = [(180, 184), (210, 122), (256, 100), (302, 122), (332, 184)]
        d.polygon(cap, fill=(214, 86, 58, 255))
        d.polygon([(256, 100), (302, 122), (332, 184), (256, 184)], fill=(176, 62, 42, 255))
        d.line(cap + [cap[0]], fill=OUTLINE, width=11)
        # Golden weathervane finial
        d.line([(256, 100), (256, 64)], fill=OUTLINE, width=7)
        d.ellipse([246, 56, 266, 76], fill=(255, 214, 68, 255), outline=OUTLINE, width=6)
        # 4 diagonal fairy-tale windmill sails with cream linen lattice
        cx, cy = 256, 178
        for angle_deg in (35, 125, 215, 305):
            rad = math.radians(angle_deg)
            ux, uy = math.cos(rad), math.sin(rad)
            px, py = -uy, ux
            ex, ey = cx + ux * 156, cy + uy * 156
            sail = [
                (cx + ux * 30, cy + uy * 30),
                (ex, ey),
                (ex + px * 42, ey + py * 42),
                (cx + ux * 38 + px * 34, cy + uy * 38 + py * 34),
            ]
            d.polygon(sail, fill=(255, 244, 212, 236))
            d.line(sail + [sail[0]], fill=(142, 90, 44, 255), width=6)
            for frac in (0.4, 0.65, 0.85):
                rx, ry = cx + ux * (156 * frac), cy + uy * (156 * frac)
                d.line([(rx, ry), (rx + px * 38, ry + py * 38)], fill=(176, 122, 68, 255), width=4)
            d.line([(cx, cy), (ex, ey)], fill=OUTLINE, width=9)
        d.ellipse([cx - 22, cy - 22, cx + 22, cy + 22], fill=(255, 206, 72, 255), outline=OUTLINE, width=8)
        # Golden wheat tufts & tulips at plinth edges
        for wx, col in ((132, (238, 66, 86, 255)), (158, (255, 214, 62, 255)), (354, (255, 214, 62, 255)), (380, (238, 66, 86, 255))):
            d.ellipse([wx - 11, 368, wx + 11, 390], fill=col, outline=OUTLINE, width=5)

    return _compose_pop((92, 378, 420, 452), (256, 240, 210, 120, (255, 222, 120)), paint, sticker_rim=True)


def draw_struct_workshop_lv2() -> Image.Image:
    """Fairy-tale Steam Factory & Foundry with warm red brick, twin chimneys, brass cogwheel, and glowing forge windows."""
    def paint(_, d):
        d.ellipse([78, 348, 434, 444], fill=(138, 142, 134, 255), outline=OUTLINE, width=10)
        for sx in (138, 336):
            d.rectangle([sx, 86, sx + 42, 240], fill=(166, 68, 50, 255), outline=OUTLINE, width=9)
            d.rectangle([sx - 6, 78, sx + 48, 96], fill=(132, 128, 120, 255), outline=OUTLINE, width=7)
            for cx, cy, cr in ((sx + 26, 58, 18), (sx + 48, 40, 14)):
                d.ellipse([cx - cr, cy - cr, cx + cr, cy + cr], fill=(255, 250, 242, 228), outline=(146, 138, 126, 255), width=4)
        d.rounded_rectangle([118, 228, 394, 400], radius=12, fill=(192, 82, 58, 255), outline=OUTLINE, width=11)
        d.rectangle([282, 234, 388, 394], fill=(154, 58, 40, 255))
        for rx in (110, 206, 302):
            tooth = [(rx, 232), (rx + 56, 168), (rx + 102, 232)]
            d.polygon(tooth, fill=(84, 96, 114, 255))
            d.line(tooth + [tooth[0]], fill=OUTLINE, width=9)
        for wx in (144, 212, 326):
            d.rounded_rectangle([wx, 286, wx + 40, 344], radius=14, fill=(255, 208, 72, 255), outline=OUTLINE, width=7)
        d.rounded_rectangle([264, 324, 314, 400], radius=18, fill=(92, 58, 36, 255), outline=OUTLINE, width=8)
        gx, gy = 178, 246
        d.ellipse([gx - 34, gy - 34, gx + 34, gy + 34], fill=(238, 182, 52, 255), outline=OUTLINE, width=8)
        for deg in range(0, 360, 45):
            r = math.radians(deg)
            d.ellipse([gx + math.cos(r)*34 - 8, gy + math.sin(r)*34 - 8, gx + math.cos(r)*34 + 8, gy + math.sin(r)*34 + 8], fill=(255, 214, 78, 255), outline=OUTLINE, width=4)
        d.ellipse([gx - 14, gy - 14, gx + 14, gy + 14], fill=(116, 72, 36, 255), outline=OUTLINE, width=5)

    return _compose_pop((76, 382, 436, 452), (256, 260, 210, 120, (255, 194, 102)), paint, sticker_rim=True)


def draw_struct_academy_lv2() -> Image.Image:
    """Grand Storybook University with sandstone colonnade, cobalt dome, clocktower & warm library windows."""
    def paint(_, d):
        d.ellipse([76, 348, 436, 444], fill=(124, 186, 86, 255), outline=OUTLINE, width=10)
        d.ellipse([98, 360, 414, 430], fill=(224, 214, 188, 255))
        d.rounded_rectangle([104, 248, 408, 400], radius=12, fill=(246, 234, 206, 255), outline=OUTLINE, width=11)
        d.rectangle([288, 254, 402, 394], fill=(220, 204, 172, 255))
        for x0, x1 in ((94, 184), (328, 418)):
            wing_roof = [(x0, 252), ((x0 + x1) // 2, 196), (x1, 252)]
            d.polygon(wing_roof, fill=(52, 108, 178, 255))
            d.line(wing_roof + [wing_roof[0]], fill=OUTLINE, width=9)
        dome = [(182, 246), (194, 160), (222, 118), (256, 104), (290, 118), (318, 160), (330, 246)]
        d.polygon(dome, fill=(64, 134, 214, 255))
        d.polygon([(256, 104), (290, 118), (318, 160), (330, 246), (256, 246)], fill=(42, 96, 164, 255))
        d.line(dome + [dome[0]], fill=OUTLINE, width=11)
        d.line([(256, 104), (256, 58)], fill=OUTLINE, width=7)
        d.ellipse([244, 48, 268, 72], fill=(255, 216, 68, 255), outline=OUTLINE, width=6)
        d.ellipse([226, 188, 286, 248], fill=(255, 248, 224, 255), outline=(214, 158, 36, 255), width=8)
        d.line([(256, 218), (256, 198)], fill=OUTLINE, width=5)
        d.line([(256, 218), (272, 224)], fill=OUTLINE, width=5)
        d.rounded_rectangle([226, 316, 286, 400], radius=24, fill=(128, 76, 38, 255), outline=OUTLINE, width=9)
        for wx in (130, 174, 306, 350):
            d.rounded_rectangle([wx, 292, wx + 28, 348], radius=12, fill=(255, 224, 112, 255), outline=OUTLINE, width=6)

    return _compose_pop((76, 382, 436, 452), (256, 232, 220, 128, (130, 210, 255)), paint, sticker_rim=True)


def draw_struct_harbor_lv2() -> Image.Image:
    """Dutch Canal Lock & Stepped-Gable Tollhouse spanning blue water with sluice gates & warm brass lanterns."""
    def paint(_, d):
        d.ellipse([70, 302, 442, 446], fill=(42, 148, 212, 255), outline=OUTLINE, width=11)
        d.ellipse([98, 326, 414, 428], fill=(82, 196, 242, 255))
        d.rounded_rectangle([140, 312, 372, 368], radius=8, fill=(138, 86, 42, 255), outline=OUTLINE, width=9)
        for sx in (188, 256, 324):
            d.line([(sx, 314), (sx, 366)], fill=OUTLINE, width=7)
        d.rounded_rectangle([108, 196, 244, 344], radius=10, fill=(194, 92, 62, 255), outline=OUTLINE, width=10)
        gable = [(104, 200), (128, 166), (146, 166), (146, 134), (166, 134), (166, 108), (186, 108), (186, 134), (206, 134), (206, 166), (224, 166), (248, 200)]
        d.polygon(gable, fill=(214, 106, 72, 255))
        d.line(gable + [gable[0]], fill=OUTLINE, width=9)
        d.rounded_rectangle([152, 224, 198, 274], radius=14, fill=(255, 226, 112, 255), outline=OUTLINE, width=7)
        d.rounded_rectangle([152, 286, 198, 342], radius=16, fill=(112, 66, 34, 255), outline=OUTLINE, width=7)
        d.rounded_rectangle([294, 238, 398, 344], radius=10, fill=(238, 226, 198, 255), outline=OUTLINE, width=10)
        roof_r = [(282, 244), (346, 182), (410, 244)]
        d.polygon(roof_r, fill=(58, 132, 186, 255))
        d.line(roof_r + [roof_r[0]], fill=OUTLINE, width=9)
        d.rounded_rectangle([328, 274, 364, 314], radius=10, fill=(255, 224, 108, 255), outline=OUTLINE, width=6)
        d.line([(256, 312), (256, 228), (294, 228)], fill=OUTLINE, width=8)
        d.rounded_rectangle([240, 234, 272, 274], radius=10, fill=(255, 232, 122, 255), outline=OUTLINE, width=7)

    return _compose_pop((74, 382, 438, 452), (256, 254, 196, 106, (150, 222, 255)), paint, sticker_rim=True)


def draw_struct_watchtower_lv2() -> Image.Image:
    """Fairy-tale Stone Keep & Bastion with crenellations, cobalt banner, glowing torch windows & timber gate."""
    def paint(_, d):
        d.ellipse([96, 348, 416, 444], fill=(122, 178, 86, 255), outline=OUTLINE, width=10)
        d.rounded_rectangle([156, 152, 356, 402], radius=12, fill=(208, 202, 188, 255), outline=OUTLINE, width=11)
        d.rectangle([268, 158, 350, 396], fill=(176, 170, 156, 255))
        for mx in range(140, 362, 48):
            d.rectangle([mx, 118, mx + 36, 166], fill=(224, 218, 204, 255), outline=OUTLINE, width=8)
        cap = [(186, 120), (256, 52), (326, 120)]
        d.polygon(cap, fill=(44, 108, 212, 255))
        d.line(cap + [cap[0]], fill=OUTLINE, width=10)
        d.line([(256, 52), (256, 22)], fill=OUTLINE, width=7)
        flag = [(256, 22), (332, 38), (256, 54)]
        d.polygon(flag, fill=(255, 208, 62, 255))
        d.line(flag + [flag[0]], fill=OUTLINE, width=6)
        d.rounded_rectangle([218, 314, 294, 402], radius=28, fill=(108, 66, 36, 255), outline=OUTLINE, width=9)
        for gx in (238, 256, 274):
            d.line([(gx, 320), (gx, 398)], fill=(64, 44, 30, 255), width=5)
        for wx in (188, 296):
            d.rounded_rectangle([wx, 216, wx + 28, 266], radius=12, fill=(255, 214, 78, 255), outline=OUTLINE, width=7)

    return _compose_pop((92, 382, 420, 452), (256, 240, 200, 115, (140, 198, 255)), paint, sticker_rim=True)


def draw_struct_outpost_lv2() -> Image.Image:
    """Cozy Walled Burgh / Twin-Turret Town Gate with crimson-gold roofs, timber gatehouse & glowing lanterns."""
    def paint(_, d):
        d.ellipse([70, 348, 442, 444], fill=(122, 182, 86, 255), outline=OUTLINE, width=10)
        d.rounded_rectangle([142, 232, 370, 400], radius=10, fill=(236, 226, 202, 255), outline=OUTLINE, width=11)
        d.rounded_rectangle([212, 306, 300, 400], radius=34, fill=(102, 62, 32, 255), outline=OUTLINE, width=9)
        for tx in (104, 324):
            d.rounded_rectangle([tx, 168, tx + 84, 402], radius=12, fill=(246, 238, 218, 255), outline=OUTLINE, width=10)
            cap = [(tx - 10, 174), (tx + 42, 92), (tx + 94, 174)]
            d.polygon(cap, fill=(208, 56, 56, 255))
            d.line(cap + [cap[0]], fill=OUTLINE, width=10)
            d.line([(tx + 42, 92), (tx + 42, 62)], fill=OUTLINE, width=6)
            flag = [(tx + 42, 64), (tx + 82, 74), (tx + 42, 84)]
            d.polygon(flag, fill=(255, 212, 68, 255))
            d.line(flag + [flag[0]], fill=OUTLINE, width=5)
            d.rounded_rectangle([tx + 28, 234, tx + 56, 280], radius=12, fill=(255, 224, 112, 255), outline=OUTLINE, width=6)
        d.polygon([(232, 246), (280, 246), (280, 286), (256, 302), (232, 286)], fill=(255, 208, 62, 255), outline=OUTLINE)
        d.line([(232, 246), (280, 246), (280, 286), (256, 302), (232, 286), (232, 246)], fill=OUTLINE, width=6)

    return _compose_pop((70, 382, 442, 452), (256, 232, 220, 126, (255, 206, 110)), paint, sticker_rim=True)


def draw_wonder_great_windmill() -> Image.Image:
    """Monumental fairy-tale Great Windmill Wonder with golden sails, wheat ring, timber gallery & crimson pennant."""
    def paint(_, d):
        d.ellipse([66, 338, 446, 448], fill=(122, 186, 68, 255), outline=OUTLINE, width=10)
        d.ellipse([90, 350, 422, 434], fill=(238, 198, 72, 255))
        tower = [(158, 404), (192, 166), (320, 166), (354, 404)]
        d.polygon(tower, fill=(248, 232, 196, 255))
        d.polygon([(264, 166), (320, 166), (354, 404), (274, 404)], fill=(224, 198, 154, 255))
        d.polygon([(158, 404), (176, 306), (336, 306), (354, 404)], fill=(202, 112, 68, 255))
        d.line(tower + [tower[0]], fill=OUTLINE, width=11)
        d.rounded_rectangle([144, 286, 368, 314], radius=8, fill=(148, 88, 42, 255), outline=OUTLINE, width=9)
        d.rounded_rectangle([222, 336, 290, 404], radius=28, fill=(116, 68, 34, 255), outline=OUTLINE, width=9)
        cap = [(172, 174), (210, 108), (256, 86), (302, 108), (340, 174)]
        d.polygon(cap, fill=(214, 74, 52, 255))
        d.line(cap + [cap[0]], fill=OUTLINE, width=11)
        d.line([(256, 86), (256, 40)], fill=OUTLINE, width=8)
        flag = [(256, 42), (338, 56), (256, 70)]
        d.polygon(flag, fill=(255, 212, 64, 255))
        d.line(flag + [flag[0]], fill=OUTLINE, width=6)
        cx, cy = 256, 172
        for angle_deg in (28, 118, 208, 298):
            rad = math.radians(angle_deg)
            ux, uy = math.cos(rad), math.sin(rad)
            px, py = -uy, ux
            ex, ey = cx + ux * 176, cy + uy * 176
            sail = [(cx + ux * 30, cy + uy * 30), (ex, ey), (ex + px * 46, ey + py * 46), (cx + ux * 38 + px * 38, cy + uy * 38 + py * 38)]
            d.polygon(sail, fill=(255, 246, 214, 240))
            d.line(sail + [sail[0]], fill=(142, 86, 38, 255), width=6)
            d.line([(cx, cy), (ex, ey)], fill=OUTLINE, width=9)
        d.ellipse([cx - 24, cy - 24, cx + 24, cy + 24], fill=(255, 210, 68, 255), outline=OUTLINE, width=8)

    return _compose_pop((66, 382, 446, 456), (256, 224, 232, 136, (255, 220, 96)), paint, sticker_rim=True)


def draw_wonder_grand_observatory() -> Image.Image:
    """Fairy-tale Grand Observatory Wonder with sapphire dome, golden brass telescope & glowing star arches."""
    def paint(_, d):
        d.ellipse([72, 344, 440, 446], fill=(120, 174, 88, 255), outline=OUTLINE, width=10)
        d.ellipse([96, 358, 416, 430], fill=(228, 218, 194, 255))
        d.rounded_rectangle([120, 238, 392, 400], radius=14, fill=(248, 238, 214, 255), outline=OUTLINE, width=11)
        d.rectangle([282, 244, 386, 394], fill=(222, 206, 174, 255))
        dome = [(140, 248), (156, 152), (198, 98), (256, 80), (314, 98), (356, 152), (372, 248)]
        d.polygon(dome, fill=(54, 118, 208, 255))
        d.polygon([(256, 80), (314, 98), (356, 152), (372, 248), (256, 248)], fill=(38, 86, 160, 255))
        d.line(dome + [dome[0]], fill=OUTLINE, width=11)
        # Golden brass telescope protruding skyward
        scope = [(268, 166), (398, 62), (422, 92), (294, 196)]
        d.polygon(scope, fill=(244, 192, 62, 255))
        d.line(scope + [scope[0]], fill=OUTLINE, width=9)
        d.ellipse([392, 54, 432, 96], fill=(92, 228, 255, 255), outline=OUTLINE, width=7)
        # Glowing crescent & star emblem + warm library windows
        d.ellipse([212, 134, 272, 194], fill=(255, 228, 112, 255), outline=OUTLINE, width=7)
        d.rounded_rectangle([226, 316, 286, 400], radius=24, fill=(132, 78, 38, 255), outline=OUTLINE, width=9)
        for wx in (152, 326):
            d.rounded_rectangle([wx, 292, wx + 32, 352], radius=14, fill=(255, 224, 112, 255), outline=OUTLINE, width=7)

    return _compose_pop((72, 382, 440, 454), (256, 210, 232, 134, (108, 210, 255)), paint, sticker_rim=True)


def draw_wonder_horizon_spire() -> Image.Image:
    """Radiant Horizon Spire Victory Wonder: ivory-and-gold citadel spire crowned with a floating cyan crystal star."""
    def paint(_, d):
        d.ellipse([72, 344, 440, 446], fill=(238, 224, 190, 255), outline=OUTLINE, width=10)
        # Twin golden buttresses
        for bx in (118, 318):
            butt = [(bx, 400), (bx + 36, 224), (bx + 76, 400)]
            d.polygon(butt, fill=(246, 234, 204, 255))
            d.line(butt + [butt[0]], fill=OUTLINE, width=10)
        # Central rising ivory & gold spire
        spire = [(186, 402), (218, 146), (256, 86), (294, 146), (326, 402)]
        d.polygon(spire, fill=(255, 246, 222, 255))
        d.polygon([(256, 86), (294, 146), (326, 402), (256, 402)], fill=(234, 210, 162, 255))
        d.line(spire + [spire[0]], fill=OUTLINE, width=11)
        # Gold bands & radiant arched portal
        for by in (210, 276):
            d.rounded_rectangle([196, by, 316, by + 20], radius=6, fill=(255, 208, 64, 255), outline=OUTLINE, width=7)
        d.rounded_rectangle([226, 316, 286, 402], radius=26, fill=(92, 228, 255, 255), outline=(218, 162, 36, 255), width=8)
        # Floating cyan-gold star crown at the apex
        star = []
        for i in range(10):
            ang = math.radians(i * 36 - 90)
            r = 56 if i % 2 == 0 else 24
            star.append((256 + math.cos(ang) * r, 72 + math.sin(ang) * r))
        d.polygon(star, fill=(255, 234, 102, 255))
        d.line(star + [star[0]], fill=OUTLINE, width=8)
        d.ellipse([238, 54, 274, 90], fill=(92, 238, 255, 255), outline=OUTLINE, width=5)

    return _compose_pop((72, 382, 440, 456), (256, 178, 238, 140, (255, 226, 118)), paint, sticker_rim=True)


def draw_struct_warehouse_lv1() -> Image.Image:
    """Cozy timber Storehouse / Warehouse with double barn doors, stacked crates, and burlap grain sacks."""
    def paint(_, d):
        # Warm stone cobblestone plinth
        d.ellipse([88, 344, 424, 444], fill=(168, 160, 142, 255), outline=OUTLINE, width=10)
        d.ellipse([108, 360, 404, 430], fill=(198, 188, 166, 255))
        # Timber storehouse walls
        d.rounded_rectangle([128, 232, 384, 396], radius=12, fill=(212, 164, 108, 255), outline=OUTLINE, width=11)
        d.polygon([(256, 232), (384, 232), (384, 396), (256, 396)], fill=(184, 134, 82, 255))
        d.rounded_rectangle([128, 232, 384, 396], radius=12, outline=OUTLINE, width=11)
        # Wide double cargo doors
        d.rounded_rectangle([206, 294, 306, 396], radius=8, fill=(116, 72, 38, 255), outline=OUTLINE, width=9)
        d.line([(256, 294), (256, 396)], fill=OUTLINE, width=6)
        d.line([(212, 326), (300, 326)], fill=(86, 52, 26, 255), width=6)
        d.ellipse([240, 346, 250, 356], fill=(244, 202, 84, 255))
        d.ellipse([262, 346, 272, 356], fill=(244, 202, 84, 255))
        # Pitched warm slate-brown roof
        roof = [(104, 248), (196, 152), (316, 152), (408, 248)]
        d.polygon(roof, fill=(154, 92, 54, 255))
        d.polygon([(256, 152), (316, 152), (408, 248), (256, 248)], fill=(120, 68, 38, 255))
        d.line(roof + [roof[0]], fill=OUTLINE, width=11)
        # Hoist pulley beam in gable
        d.rectangle([244, 178, 268, 236], fill=(126, 84, 46, 255), outline=OUTLINE, width=6)
        d.ellipse([244, 212, 268, 236], fill=(238, 192, 76, 255), outline=OUTLINE, width=6)
        # Stacked wooden crates on left & barrel on right
        d.rectangle([122, 346, 176, 400], fill=(226, 176, 98, 255), outline=OUTLINE, width=8)
        d.line([(122, 346), (176, 400)], fill=(138, 92, 42, 255), width=5)
        d.rectangle([136, 308, 180, 350], fill=(236, 192, 118, 255), outline=OUTLINE, width=7)
        d.rounded_rectangle([332, 338, 380, 400], radius=14, fill=(142, 86, 44, 255), outline=OUTLINE, width=8)
        d.line([(334, 356), (378, 356)], fill=(214, 188, 130, 255), width=5)
        d.line([(334, 380), (378, 380)], fill=(214, 188, 130, 255), width=5)

    return _compose_pop((88, 382, 424, 452), (256, 286, 210, 120, (244, 206, 128)), paint, sticker_rim=True)


def draw_struct_warehouse_lv2() -> Image.Image:
    """Grand Depot (Lv.2): reinforced sandstone storehouse, teal slate roof, brass crane arm, and crate stacks."""
    def paint(_, d):
        # Dressed stone plaza plinth
        d.ellipse([78, 342, 434, 448], fill=(154, 148, 134, 255), outline=OUTLINE, width=10)
        d.ellipse([98, 358, 414, 434], fill=(224, 214, 192, 255))
        # Main sandstone hall + side wing
        d.rounded_rectangle([118, 216, 394, 400], radius=12, fill=(234, 222, 194, 255), outline=OUTLINE, width=11)
        d.polygon([(256, 216), (394, 216), (394, 400), (256, 400)], fill=(204, 188, 158, 255))
        d.rounded_rectangle([118, 216, 394, 400], radius=12, outline=OUTLINE, width=11)
        # Corner timber/stone pilasters
        d.rectangle([120, 218, 148, 398], fill=(166, 158, 144, 255), outline=OUTLINE, width=6)
        d.rectangle([364, 218, 392, 398], fill=(146, 138, 124, 255), outline=OUTLINE, width=6)
        # Wide arched depot doors with brass trim
        d.rounded_rectangle([200, 288, 312, 398], radius=24, fill=(104, 64, 34, 255), outline=OUTLINE, width=9)
        d.line([(256, 290), (256, 398)], fill=OUTLINE, width=7)
        d.rounded_rectangle([208, 300, 304, 326], radius=8, fill=(238, 194, 72, 255), outline=OUTLINE, width=5)
        # Second-floor loading window + brass hoist arm
        d.rounded_rectangle([230, 226, 282, 272], radius=8, fill=(255, 212, 98, 255), outline=OUTLINE, width=7)
        # Steep guild teal-blue shingle roof with dormer & gold finial
        roof = [(96, 232), (176, 136), (336, 136), (416, 232)]
        d.polygon(roof, fill=(58, 118, 162, 255))
        d.polygon([(256, 136), (336, 136), (416, 232), (256, 232)], fill=(40, 86, 124, 255))
        d.line(roof + [roof[0]], fill=OUTLINE, width=11)
        # Gold crest badge on ridge
        d.ellipse([236, 110, 276, 150], fill=(255, 212, 72, 255), outline=OUTLINE, width=8)
        # Timber loading crane arm on right side
        d.line([(360, 200), (424, 156)], fill=(128, 82, 42, 255), width=12)
        d.line([(422, 158), (422, 272)], fill=OUTLINE, width=5)
        d.rectangle([404, 266, 440, 300], fill=(236, 186, 98, 255), outline=OUTLINE, width=6)
        # Stacked crates & golden amphora/sacks
        d.rectangle([108, 344, 164, 402], fill=(228, 178, 96, 255), outline=OUTLINE, width=8)
        d.line([(108, 344), (164, 402)], fill=(138, 92, 42, 255), width=5)
        d.rectangle([126, 306, 172, 348], fill=(242, 198, 122, 255), outline=OUTLINE, width=7)
        d.ellipse([334, 344, 392, 402], fill=(228, 194, 122, 255), outline=OUTLINE, width=8)
        d.ellipse([350, 314, 400, 366], fill=(216, 180, 108, 255), outline=OUTLINE, width=7)

    return _compose_pop((78, 382, 434, 456), (256, 240, 224, 134, (255, 218, 120)), paint, sticker_rim=True)


def draw_struct_workshop_lv1() -> Image.Image:
    """Cozy Timber Lumber Mill with waterwheel, stacked logs, mossy stone foundation, and warm red gable roof."""
    def paint(_, d):
        # Mossy stone plinth & splash pool
        d.ellipse([86, 344, 426, 444], fill=(122, 174, 86, 255), outline=OUTLINE, width=10)
        d.ellipse([104, 368, 228, 434], fill=(74, 174, 228, 255), outline=OUTLINE, width=8)
        # Stone base + warm timber cabin body
        d.rounded_rectangle([168, 260, 394, 400], radius=10, fill=(214, 168, 114, 255), outline=OUTLINE, width=11)
        d.rectangle([174, 346, 388, 394], fill=(154, 150, 138, 255))
        d.line([(168, 346), (394, 346)], fill=OUTLINE, width=7)
        # Cross-timber framing + glowing hearth window
        d.line([(280, 260), (280, 394)], fill=OUTLINE, width=7)
        d.rounded_rectangle([296, 294, 352, 336], radius=8, fill=(255, 208, 92, 255), outline=OUTLINE, width=7)
        d.line([(324, 294), (324, 336)], fill=OUTLINE, width=5)
        d.line([(296, 315), (352, 315)], fill=OUTLINE, width=5)
        # Arched timber door
        d.rounded_rectangle([210, 318, 262, 394], radius=18, fill=(116, 68, 34, 255), outline=OUTLINE, width=8)
        # Cozy stone chimney with soft cream smoke puff
        d.rectangle([332, 128, 376, 214], fill=(142, 136, 128, 255), outline=OUTLINE, width=9)
        for sx, sy, sr in ((362, 102, 20), (382, 84, 15), (398, 70, 11)):
            d.ellipse([sx - sr, sy - sr, sx + sr, sy + sr], fill=(255, 250, 240, 235), outline=(146, 136, 122, 255), width=4)
        # Steep terracotta shingle roof
        roof = [(142, 274), (206, 178), (364, 178), (416, 274)]
        d.polygon(roof, fill=(198, 78, 52, 255))
        d.polygon([(282, 178), (364, 178), (416, 274), (282, 274)], fill=(158, 54, 36, 255))
        d.line(roof + [roof[0]], fill=OUTLINE, width=11)
        # Turning timber waterwheel on the left
        wx, wy, wr = 152, 322, 68
        d.ellipse([wx - wr, wy - wr, wx + wr, wy + wr], fill=(148, 92, 46, 255), outline=OUTLINE, width=10)
        d.ellipse([wx - wr + 18, wy - wr + 18, wx + wr - 18, wy + wr - 18], fill=(98, 178, 224, 180), outline=OUTLINE, width=7)
        for deg in range(0, 360, 45):
            r = math.radians(deg)
            d.line([(wx, wy), (wx + math.cos(r) * (wr + 10), wy + math.sin(r) * (wr + 10))], fill=OUTLINE, width=7)
        d.ellipse([wx - 16, wy - 16, wx + 16, wy + 16], fill=(244, 194, 72, 255), outline=OUTLINE, width=7)
        # Stacked cut logs on right corner
        for lx, ly in ((362, 392), (386, 392), (374, 370)):
            d.ellipse([lx - 18, ly - 18, lx + 18, ly + 18], fill=(224, 178, 118, 255), outline=OUTLINE, width=7)
            d.ellipse([lx - 7, ly - 7, lx + 7, ly + 7], outline=(144, 92, 46, 255), width=4)

    return _compose_pop((86, 382, 426, 452), (256, 270, 200, 110, (255, 206, 130)), paint, sticker_rim=True)


def draw_struct_academy_lv1() -> Image.Image:
    """Fairy-tale Village School & Chapel with sandstone walls, sapphire roof, golden bell spire, and rose window."""
    def paint(_, d):
        # Garden courtyard plinth
        d.ellipse([96, 344, 416, 444], fill=(124, 192, 86, 255), outline=OUTLINE, width=10)
        d.ellipse([116, 358, 396, 430], fill=(214, 204, 178, 255))
        # Cream sandstone chapel body
        d.rounded_rectangle([140, 232, 372, 404], radius=12, fill=(248, 238, 212, 255), outline=OUTLINE, width=11)
        d.rectangle([282, 238, 366, 398], fill=(224, 208, 176, 255))
        # Steep cobalt-sapphire storybook roof
        roof = [(118, 252), (256, 152), (394, 252)]
        d.polygon(roof, fill=(58, 118, 188, 255))
        d.polygon([(256, 152), (394, 252), (256, 252)], fill=(42, 86, 148, 255))
        d.line(roof + [roof[0]], fill=OUTLINE, width=11)
        # Golden bell turret & spire
        d.rectangle([232, 116, 280, 176], fill=(248, 236, 206, 255), outline=OUTLINE, width=8)
        d.ellipse([246, 132, 266, 156], fill=(255, 204, 62, 255), outline=OUTLINE, width=5)
        spire = [(222, 120), (256, 56), (290, 120)]
        d.polygon(spire, fill=(255, 210, 68, 255))
        d.line(spire + [spire[0]], fill=OUTLINE, width=9)
        # Stained-glass rose window above arched porch door
        d.ellipse([226, 242, 286, 302], fill=(92, 214, 255, 255), outline=(218, 162, 38, 255), width=8)
        d.ellipse([240, 256, 272, 288], fill=(255, 218, 96, 255), outline=OUTLINE, width=5)
        d.rounded_rectangle([226, 326, 286, 404], radius=24, fill=(138, 82, 42, 255), outline=OUTLINE, width=8)
        # Warm glowing side arched windows
        for wx in (164, 316):
            d.rounded_rectangle([wx, 294, wx + 32, 348], radius=14, fill=(255, 224, 112, 255), outline=OUTLINE, width=7)
        # Little ivy & flower bushes flanking porch
        for bx in (152, 360):
            d.ellipse([bx - 24, 368, bx + 24, 412], fill=(64, 174, 72, 255), outline=OUTLINE, width=7)
            d.ellipse([bx - 8, 378, bx + 6, 392], fill=(255, 118, 138, 255))

    return _compose_pop((92, 380, 420, 452), (256, 240, 205, 115, (140, 214, 255)), paint, sticker_rim=True)


def draw_struct_harbor_lv1() -> Image.Image:
    """Cozy Dutch Canal Pier & Lantern Dock with wooden planks, little red boat, brass lantern, and barrels."""
    def paint(_, d):
        # Sparkling canal water oval
        d.ellipse([74, 286, 438, 444], fill=(44, 152, 214, 255), outline=OUTLINE, width=11)
        d.ellipse([104, 314, 408, 426], fill=(82, 194, 240, 255))
        d.arc([120, 342, 250, 398], start=190, end=330, fill=(212, 246, 255, 255), width=7)
        # Wooden pier planks & pilings
        for px in (128, 202, 276, 350):
            d.rounded_rectangle([px, 286, px + 24, 368], radius=5, fill=(122, 76, 38, 255), outline=OUTLINE, width=7)
        deck = [(108, 256), (392, 256), (404, 306), (96, 306)]
        d.polygon(deck, fill=(198, 136, 76, 255))
        for lx in range(132, 386, 32):
            d.line([(lx, 258), (lx - 6, 304)], fill=(128, 82, 42, 255), width=5)
        d.line(deck + [deck[0]], fill=OUTLINE, width=11)
        # Cozy painted red & cream wooden skiff floating in foreground
        boat = [(150, 348), (356, 348), (326, 406), (180, 406)]
        d.polygon(boat, fill=(214, 68, 52, 255))
        d.polygon([(164, 348), (342, 348), (328, 368), (178, 368)], fill=(250, 238, 210, 255))
        d.line(boat + [boat[0]], fill=OUTLINE, width=10)
        # Cute triangular sail mast
        d.line([(252, 348), (252, 198)], fill=OUTLINE, width=8)
        sail = [(258, 206), (346, 326), (258, 326)]
        d.polygon(sail, fill=(255, 248, 224, 255))
        d.line(sail + [sail[0]], fill=OUTLINE, width=8)
        # Warm brass harbor lantern post on left pier
        d.line([(146, 268), (146, 134), (192, 134)], fill=OUTLINE, width=10)
        d.ellipse([168, 138, 218, 192], fill=(255, 216, 86, 200))
        d.rounded_rectangle([176, 142, 210, 186], radius=10, fill=(255, 234, 128, 255), outline=OUTLINE, width=7)
        # Cargo barrels on right pier
        for bx in (322, 356):
            d.rounded_rectangle([bx, 222, bx + 32, 270], radius=8, fill=(164, 102, 48, 255), outline=OUTLINE, width=7)
            d.line([(bx, 238), (bx + 32, 238)], fill=OUTLINE, width=5)
            d.line([(bx, 254), (bx + 32, 254)], fill=OUTLINE, width=5)

    return _compose_pop((78, 378, 434, 452), (192, 166, 160, 88, (255, 218, 96)), paint, sticker_rim=True)


def draw_struct_monument_lv2() -> Image.Image:
    """Sunlit Fairy-Tale Civic Hall & Cathedral with ivory marble, gilded dome, rose window, and crimson pennants."""
    def paint(_, d):
        # Grand stepped marble plinth
        d.ellipse([78, 348, 434, 444], fill=(232, 224, 204, 255), outline=OUTLINE, width=10)
        d.rounded_rectangle([118, 248, 394, 400], radius=12, fill=(252, 244, 224, 255), outline=OUTLINE, width=11)
        d.rectangle([288, 254, 388, 394], fill=(228, 216, 190, 255))
        # Twin flanking ivory spires with crimson pennants
        for tx in (132, 336):
            d.rectangle([tx, 178, tx + 44, 272], fill=(250, 240, 218, 255), outline=OUTLINE, width=9)
            cap = [(tx - 6, 182), (tx + 22, 118), (tx + 50, 182)]
            d.polygon(cap, fill=(196, 60, 62, 255))
            d.line(cap + [cap[0]], fill=OUTLINE, width=9)
            d.line([(tx + 22, 118), (tx + 22, 86)], fill=OUTLINE, width=6)
            flag = [(tx + 22, 88), (tx + 56, 98), (tx + 22, 108)]
            d.polygon(flag, fill=(255, 208, 62, 255))
            d.line(flag + [flag[0]], fill=OUTLINE, width=5)
        # Grand golden dome cupola
        dome = [(178, 250), (190, 168), (222, 126), (256, 112), (290, 126), (322, 168), (334, 250)]
        d.polygon(dome, fill=(255, 208, 72, 255))
        d.polygon([(256, 112), (290, 126), (322, 168), (334, 250), (256, 250)], fill=(218, 158, 34, 255))
        d.line(dome + [dome[0]], fill=OUTLINE, width=11)
        d.line([(256, 112), (256, 62)], fill=OUTLINE, width=8)
        d.ellipse([242, 50, 270, 78], fill=(255, 236, 124, 255), outline=OUTLINE, width=7)
        # Glowing grand stained-glass arch & golden door
        d.ellipse([222, 212, 290, 280], fill=(92, 216, 255, 255), outline=(218, 162, 38, 255), width=8)
        d.rounded_rectangle([226, 316, 286, 400], radius=26, fill=(142, 84, 42, 255), outline=OUTLINE, width=9)
        for wx in (152, 326):
            d.rounded_rectangle([wx, 298, wx + 32, 356], radius=14, fill=(255, 224, 112, 255), outline=OUTLINE, width=7)

    return _compose_pop((76, 380, 436, 452), (256, 224, 224, 130, (255, 222, 112)), paint, sticker_rim=True)


def draw_hud_hub() -> Image.Image:
    """Warm storybook town-square lantern crest for the Town Hub FAB."""
    def paint(_, d):
        # Rounded warm parchment-to-honey shield badge
        d.ellipse([84, 88, 428, 432], fill=(168, 92, 34, 255), outline=OUTLINE, width=13)
        d.ellipse([96, 80, 416, 400], fill=(255, 206, 88, 255), outline=OUTLINE, width=12)
        d.ellipse([128, 112, 384, 368], fill=(255, 244, 208, 255), outline=(196, 126, 38, 255), width=8)
        # Cozy hanging brass lantern inside
        d.line([(256, 132), (256, 166)], fill=OUTLINE, width=10)
        d.polygon([(204, 178), (256, 152), (308, 178)], fill=(198, 78, 52, 255), outline=OUTLINE)
        d.line([(204, 178), (256, 152), (308, 178), (204, 178)], fill=OUTLINE, width=9)
        d.rounded_rectangle([206, 180, 306, 298], radius=18, fill=(255, 222, 86, 255), outline=OUTLINE, width=10)
        d.ellipse([228, 206, 284, 266], fill=(255, 252, 212, 255))
        d.rounded_rectangle([196, 294, 316, 320], radius=8, fill=(142, 86, 42, 255), outline=OUTLINE, width=8)

    return _compose_res((78, 372, 434, 444), paint)


def draw_hud_tech() -> Image.Image:
    """Glowing storybook parchment scroll & golden astrolabe emblem for the Tech Tree FAB."""
    def paint(_, d):
        # Warm parchment scroll unfurled diagonally
        d.rounded_rectangle([114, 116, 398, 398], radius=24, fill=(248, 232, 188, 255), outline=OUTLINE, width=12)
        d.rounded_rectangle([94, 98, 418, 152], radius=22, fill=(214, 152, 68, 255), outline=OUTLINE, width=11)
        d.rounded_rectangle([94, 362, 418, 416], radius=22, fill=(214, 152, 68, 255), outline=OUTLINE, width=11)
        # Golden & cyan glowing astrolabe star inside the scroll
        d.ellipse([180, 180, 332, 332], fill=(42, 132, 224, 255), outline=(218, 162, 34, 255), width=11)
        d.ellipse([204, 204, 308, 308], fill=(92, 228, 255, 255), outline=OUTLINE, width=6)
        star = []
        for i in range(8):
            ang = math.radians(i * 45 - 90)
            r = 56 if i % 2 == 0 else 22
            star.append((256 + math.cos(ang) * r, 256 + math.sin(ang) * r))
        d.polygon(star, fill=(255, 238, 132, 255))
        d.line(star + [star[0]], fill=OUTLINE, width=6)
        # Small red wax seal bottom-right
        d.ellipse([322, 304, 382, 364], fill=(216, 56, 62, 255), outline=OUTLINE, width=8)

    return _compose_res((78, 372, 434, 444), paint)


def draw_hud_stone() -> Image.Image:
    def paint(_, d):
        blk = [(94, 366), (118, 174), (242, 108), (398, 146), (420, 326), (286, 406)]
        d.polygon(blk, fill=(86, 100, 116, 255))
        d.polygon([(118, 174), (242, 108), (398, 146), (284, 224)], fill=(210, 222, 232, 255))
        d.polygon([(94, 366), (118, 174), (284, 224), (286, 406)], fill=(138, 156, 174, 255))
        d.line([(118, 174), (284, 224), (398, 146)], fill=(44, 52, 64, 255), width=9)
        d.line([(284, 224), (286, 406)], fill=(44, 52, 64, 255), width=9)
        d.line(blk + [blk[0]], fill=(44, 52, 64, 255), width=11)

    return _compose_res((72, 366, 440, 444), paint)


def draw_hud_science() -> Image.Image:
    def paint(_, d):
        # Glowing Cyan-Cobalt Erlenmeyer Flask / Kinstone
        d.rectangle([216, 86, 296, 186], fill=(220, 246, 255, 255), outline=OUTLINE, width=10)
        body = [(216, 186), (104, 386), (124, 424), (388, 424), (408, 386), (296, 186)]
        d.polygon(body, fill=(36, 136, 240, 255))
        d.polygon([(224, 266), (144, 396), (368, 396), (288, 266)], fill=(92, 228, 255, 255))
        d.line(body + [body[0]], fill=OUTLINE, width=11)
        d.ellipse([236, 306, 272, 342], fill=(255, 255, 255, 255))

    return _compose_res((72, 366, 440, 444), paint)


def draw_hud_coin() -> Image.Image:
    def paint(_, d):
        # Warm embossed gold coin with inner ring & diamond shine
        d.ellipse([88, 92, 424, 428], fill=(196, 126, 22, 255), outline=OUTLINE, width=13)
        d.ellipse([88, 84, 424, 414], fill=(255, 212, 72, 255), outline=OUTLINE, width=13)
        d.ellipse([126, 122, 386, 376], fill=(238, 174, 38, 255), outline=(176, 112, 18, 255), width=8)
        d.ellipse([144, 140, 368, 358], fill=(255, 224, 96, 255))
        # Central diamond mint mark
        mark = [(256, 174), (310, 249), (256, 324), (202, 249)]
        d.polygon(mark, fill=(255, 248, 216, 255))
        d.line(mark + [mark[0]], fill=(184, 118, 20, 255), width=7)
        # Top-left cel highlight arc
        d.arc([114, 108, 396, 388], start=198, end=278, fill=(255, 252, 232, 255), width=14)

    return _compose_res((76, 372, 436, 444), paint)


def draw_hud_era() -> Image.Image:
    def paint(_, d):
        pts = []
        for i in range(10):
            ang = math.radians(i * 36 - 90)
            r = 184 if i % 2 == 0 else 86
            pts.append((256 + math.cos(ang) * r, 262 + math.sin(ang) * r))
        d.polygon(pts, fill=(224, 154, 30, 255))
        inner = []
        for i in range(10):
            ang = math.radians(i * 36 - 90)
            r = 152 if i % 2 == 0 else 68
            inner.append((256 + math.cos(ang) * r, 262 + math.sin(ang) * r))
        d.polygon(inner, fill=(255, 212, 72, 255))
        d.line(pts + [pts[0]], fill=OUTLINE, width=11)

    return _compose_res((72, 366, 440, 444), paint)


def draw_player_self() -> Image.Image:
    def paint(fg, d):
        # Vision cone (soft sky-cobalt wedge composited cleanly)
        cone = Image.new("RGBA", (512, 512), (0, 0, 0, 0))
        cd = ImageDraw.Draw(cone)
        cd.polygon([(256, 304), (108, 66), (404, 66)], fill=(30, 136, 229, 110))
        fg.alpha_composite(cone)
        # Golden forward compass chevron
        arrow = [(256, 76), (344, 240), (256, 200), (168, 240)]
        d.polygon(arrow, fill=(255, 179, 0, 255))
        d.line(arrow + [arrow[0]], fill=(255, 255, 255, 255), width=12)
        # Cobalt position orb
        d.ellipse([198, 262, 314, 378], fill=(30, 136, 229, 255), outline=(255, 255, 255, 255), width=14)

    return _compose_res((72, 366, 440, 444), paint)


def draw_player_ally() -> Image.Image:
    def paint(_, d):
        # Mint-teal adventurer storybook hooded pawn
        d.polygon([(148, 396), (364, 396), (314, 248), (198, 248)], fill=(0, 184, 148, 255), outline=OUTLINE)
        d.line([(148, 396), (364, 396), (314, 248), (198, 248), (148, 396)], fill=OUTLINE, width=10)
        d.ellipse([184, 152, 328, 286], fill=(255, 230, 168, 255), outline=OUTLINE, width=9)
        cap = [(164, 198), (336, 174), (392, 114), (242, 108)]
        d.polygon(cap, fill=(76, 224, 184, 255))
        d.line(cap + [cap[0]], fill=OUTLINE, width=9)

    return _compose((124, 376, 388, 438), paint)


def _draw_eyes_and_smile(d: ImageDraw.ImageDraw, cx: int, cy: int, eye_col=(46, 30, 20, 255), cheek_col=(244, 138, 128, 160), wide: bool = False) -> None:
    dx = 34 if wide else 28
    r = 10 if wide else 9
    for sx in (-dx, dx):
        d.ellipse([cx + sx - r, cy - r, cx + sx + r, cy + r], fill=eye_col)
        d.ellipse([cx + sx - r + 2, cy - r + 1, cx + sx - r + 7, cy - r + 6], fill=(255, 255, 255, 255))
    d.ellipse([cx - dx - 18, cy + 12, cx - dx + 4, cy + 28], fill=cheek_col)
    d.ellipse([cx + dx - 4, cy + 12, cx + dx + 18, cy + 28], fill=cheek_col)
    d.arc([cx - 16, cy + 6, cx + 16, cy + 28], start=15, end=165, fill=OUTLINE, width=5)


def _draw_kin_avatar(kin: str, tier: int) -> Image.Image:
    def paint(fg, d):
        cx = 256
        # Soft back aura for Tier 4 future/horizon evolution
        if tier == 4:
            aura_map = {
                "elf": (110, 255, 168, 120),
                "dwarf": (255, 212, 92, 130),
                "halfling": (255, 232, 120, 135),
                "riverkin": (92, 236, 255, 130),
                "arcankin": (132, 218, 255, 145),
                "orc": (255, 108, 96, 130),
            }
            acol = aura_map[kin]
            d.ellipse([106, 98, 406, 398], fill=acol)
            d.arc([94, 86, 418, 410], start=20, end=160, fill=(255, 248, 210, 230), width=8)
            d.arc([94, 86, 418, 410], start=200, end=340, fill=(255, 248, 210, 230), width=8)

        # Tier-specific tunic/body palettes per Kin
        palettes = {
            "elf": [
                ((76, 148, 66, 255), (156, 108, 56, 255), (236, 204, 120, 255)),
                ((42, 152, 78, 255), (118, 76, 40, 255), (255, 212, 72, 255)),
                ((30, 118, 86, 255), (236, 224, 188, 255), (242, 190, 66, 255)),
                ((38, 198, 122, 255), (255, 246, 204, 255), (255, 224, 88, 255)),
            ],
            "dwarf": [
                ((158, 98, 60, 255), (124, 82, 52, 255), (196, 154, 72, 255)),
                ((196, 86, 52, 255), (132, 140, 148, 255), (232, 176, 64, 255)),
                ((158, 68, 44, 255), (104, 92, 84, 255), (242, 196, 78, 255)),
                ((214, 92, 52, 255), (218, 224, 230, 255), (108, 232, 255, 255)),
            ],
            "halfling": [
                ((174, 128, 68, 255), (122, 184, 74, 255), (216, 72, 62, 255)),
                ((236, 174, 68, 255), (255, 240, 204, 255), (216, 66, 56, 255)),
                ((196, 134, 48, 255), (86, 58, 42, 255), (204, 58, 52, 255)),
                ((255, 206, 72, 255), (255, 248, 218, 255), (236, 76, 68, 255)),
            ],
            "riverkin": [
                ((58, 168, 190, 255), (208, 174, 118, 255), (240, 108, 84, 255)),
                ((36, 138, 178, 255), (246, 238, 214, 255), (242, 106, 82, 255)),
                ((28, 106, 152, 255), (248, 242, 220, 255), (255, 212, 78, 255)),
                ((44, 204, 234, 255), (230, 252, 255, 255), (255, 132, 98, 255)),
            ],
            "arcankin": [
                ((98, 88, 164, 255), (226, 208, 170, 255), (86, 224, 255, 255)),
                ((60, 54, 154, 255), (108, 92, 198, 255), (255, 214, 74, 255)),
                ((48, 44, 132, 255), (236, 224, 192, 255), (96, 232, 255, 255)),
                ((86, 68, 210, 255), (150, 244, 255, 255), (255, 244, 186, 255)),
            ],
            "orc": [
                ((148, 92, 58, 255), (176, 56, 52, 255), (196, 148, 68, 255)),
                ((186, 48, 48, 255), (212, 198, 176, 255), (220, 158, 56, 255)),
                ((158, 42, 50, 255), (72, 64, 68, 255), (232, 178, 74, 255)),
                ((224, 62, 66, 255), (255, 214, 72, 255), (124, 236, 255, 255)),
            ],
        }
        primary, secondary, accent = palettes[kin][tier - 1]

        # Back cloak / cape for higher tiers
        if tier >= 2:
            cloak_pts = [(134, 408), (378, 408), (344, 248), (168, 248)]
            d.polygon(cloak_pts, fill=accent if kin == "halfling" and tier == 2 else secondary)
            d.line(cloak_pts + [cloak_pts[0]], fill=OUTLINE, width=9)

        # Body silhouette (stout for dwarf/halfling/orc, nimble for elf/riverkin/arcankin)
        bw = 112 if kin in ("dwarf", "orc") else (104 if kin == "halfling" else 92)
        body_top = 266 if kin in ("dwarf", "halfling") else 258
        body_bot = 408
        body_pts = [(cx - bw, body_bot), (cx + bw, body_bot), (cx + int(bw * 0.72), body_top), (cx - int(bw * 0.72), body_top)]
        d.polygon(body_pts, fill=primary)
        d.line(body_pts + [body_pts[0]], fill=OUTLINE, width=10)

        # Top-left cel highlight on chest
        d.polygon([(cx - int(bw * 0.62), body_top + 14), (cx - 10, body_top + 14), (cx - 26, body_bot - 22), (cx - int(bw * 0.80), body_bot - 22)], fill=(255, 255, 240, 58))

        # Belt / sash / chest emblem
        belt_y = 352
        d.rectangle([cx - int(bw * 0.86), belt_y, cx + int(bw * 0.86), belt_y + 22], fill=secondary, outline=OUTLINE, width=6)
        d.rounded_rectangle([cx - 20, belt_y - 4, cx + 20, belt_y + 26], radius=6, fill=accent, outline=OUTLINE, width=5)

        # Boots
        for sx in (-46, 46):
            boot_col = (128, 78, 40, 255) if tier <= 2 else (62, 54, 52, 255)
            d.rounded_rectangle([cx + sx - 28, 392, cx + sx + 28, 424], radius=12, fill=boot_col, outline=OUTLINE, width=7)

        # Skin / head base colors per Kin
        skin_map = {
            "elf": (255, 228, 188, 255),
            "dwarf": (244, 198, 158, 255),
            "halfling": (255, 222, 178, 255),
            "riverkin": (184, 134, 92, 255),
            "arcankin": (242, 232, 210, 255),
            "orc": (122, 174, 88, 255),
        }
        skin = skin_map[kin]
        hy = 198 if kin in ("dwarf", "halfling") else 192
        hrx = 84 if kin in ("dwarf", "orc", "halfling") else 78
        hry = 76 if kin == "halfling" else 74

        # Kin-specific ears/wings behind head
        if kin == "elf":
            for side in (-1, 1):
                ear = [(cx + side * (hrx - 10), hy - 8), (cx + side * (hrx + 56), hy - 36), (cx + side * (hrx - 4), hy + 20)]
                d.polygon(ear, fill=skin)
                d.line(ear + [ear[0]], fill=OUTLINE, width=8)
        elif kin == "riverkin":
            for side in (-1, 1):
                d.ellipse([cx + side * 66 - 26, hy - 74, cx + side * 66 + 26, hy - 22], fill=(158, 110, 74, 255), outline=OUTLINE, width=8)
                d.ellipse([cx + side * 66 - 12, hy - 60, cx + side * 66 + 12, hy - 36], fill=(244, 168, 154, 255))
        elif kin == "arcankin":
            for side in (-1, 1):
                tuft = [(cx + side * 42, hy - 54), (cx + side * 88, hy - 98), (cx + side * 74, hy - 34)]
                d.polygon(tuft, fill=(104, 86, 178, 255))
                d.line(tuft + [tuft[0]], fill=OUTLINE, width=8)
        elif kin == "orc":
            for side in (-1, 1):
                ear = [(cx + side * (hrx - 8), hy - 4), (cx + side * (hrx + 34), hy - 24), (cx + side * (hrx - 2), hy + 18)]
                d.polygon(ear, fill=skin)
                d.line(ear + [ear[0]], fill=OUTLINE, width=8)

        # Head oval
        d.ellipse([cx - hrx, hy - hry, cx + hrx, hy + hry], fill=skin, outline=OUTLINE, width=9)
        # Riverkin cream muzzle patch
        if kin == "riverkin":
            d.ellipse([cx - 46, hy + 2, cx + 46, hy + 56], fill=(248, 232, 206, 255))
            d.polygon([(cx - 10, hy + 12), (cx + 10, hy + 12), (cx, hy + 24)], fill=(68, 46, 38, 255))
            for side in (-1, 1):
                d.line([(cx + side * 28, hy + 20), (cx + side * 72, hy + 14)], fill=OUTLINE, width=4)
                d.line([(cx + side * 28, hy + 30), (cx + side * 70, hy + 36)], fill=OUTLINE, width=4)

        # Face features
        if kin == "arcankin":
            # Cozy owl feathered brow mask
            d.ellipse([cx - 60, hy - 28, cx + 4, hy + 22], fill=(255, 250, 236, 255), outline=OUTLINE, width=5)
            d.ellipse([cx - 4, hy - 28, cx + 60, hy + 22], fill=(255, 250, 236, 255), outline=OUTLINE, width=5)
            d.ellipse([cx - 40, hy - 14, cx - 18, hy + 10], fill=(76, 218, 255, 255), outline=OUTLINE, width=4)
            d.ellipse([cx + 18, hy - 14, cx + 40, hy + 10], fill=(76, 218, 255, 255), outline=OUTLINE, width=4)
            d.polygon([(cx - 10, hy + 8), (cx + 10, hy + 8), (cx, hy + 28)], fill=(238, 174, 52, 255), outline=OUTLINE, width=4)
        elif kin == "riverkin":
            _draw_eyes_and_smile(d, cx, hy - 6, eye_col=(36, 26, 20, 255))
        else:
            _draw_eyes_and_smile(d, cx, hy - 4, wide=(kin == "orc"))

        # Dwarf braided beard
        if kin == "dwarf":
            beard_col = (196, 108, 48, 255) if tier <= 2 else (218, 156, 78, 255)
            beard = [(cx - 70, hy + 12), (cx + 70, hy + 12), (cx + 58, hy + 92), (cx + 22, hy + 114), (cx - 22, hy + 114), (cx - 58, hy + 92)]
            d.polygon(beard, fill=beard_col)
            d.line(beard + [beard[0]], fill=OUTLINE, width=8)
            d.rounded_rectangle([cx - 22, hy + 84, cx + 22, hy + 106], radius=8, fill=accent, outline=OUTLINE, width=5)

        # Orc cute tusks
        if kin == "orc":
            for side in (-1, 1):
                tusk = [(cx + side * 26, hy + 26), (cx + side * 42, hy + 22), (cx + side * 34, hy + 4)]
                d.polygon(tusk, fill=(255, 252, 240, 255))
                d.line(tusk + [tusk[0]], fill=OUTLINE, width=5)

        # Headgear evolving from Tier 1 -> Tier 4
        if kin == "elf":
            if tier == 1:
                # Leaf circlet
                d.polygon([(cx - 82, hy - 34), (cx, hy - 74), (cx + 82, hy - 34), (cx + 54, hy - 58), (cx - 54, hy - 58)], fill=(66, 186, 78, 255), outline=OUTLINE, width=7)
                d.polygon([(cx - 12, hy - 58), (cx + 28, hy - 118), (cx + 12, hy - 48)], fill=(122, 224, 92, 255), outline=OUTLINE, width=6)
            elif tier == 2:
                # woodland ranger pointed cap
                cap = [(cx - 90, hy - 30), (cx + 82, hy - 44), (cx + 112, hy - 112), (cx - 18, hy - 118)]
                d.polygon(cap, fill=primary)
                d.line(cap + [cap[0]], fill=OUTLINE, width=9)
                d.ellipse([cx - 8, hy - 84, cx + 22, hy - 54], fill=accent, outline=OUTLINE, width=5)
            elif tier == 3:
                # Botanist beret + brass lens
                d.ellipse([cx - 94, hy - 102, cx + 88, hy - 26], fill=primary, outline=OUTLINE, width=9)
                d.ellipse([cx + 12, hy - 26, cx + 52, hy + 14], fill=(168, 242, 255, 190), outline=accent, width=6)
            else:
                # Solar crystal crown
                crown = [(cx - 72, hy - 48), (cx - 46, hy - 118), (cx - 14, hy - 74), (cx, hy - 134), (cx + 14, hy - 74), (cx + 46, hy - 118), (cx + 72, hy - 48)]
                d.polygon(crown, fill=accent)
                d.line(crown + [crown[0]], fill=OUTLINE, width=8)
        elif kin == "dwarf":
            if tier == 1:
                # Leather miner cap + ember stone
                d.pieslice([cx - 84, hy - 104, cx + 84, hy + 34], start=180, end=360, fill=secondary, outline=OUTLINE, width=9)
                d.ellipse([cx - 18, hy - 82, cx + 18, hy - 46], fill=(255, 178, 56, 255), outline=OUTLINE, width=5)
            elif tier == 2:
                # Forged steel horned helm
                d.pieslice([cx - 88, hy - 106, cx + 88, hy + 30], start=180, end=360, fill=secondary, outline=OUTLINE, width=9)
                for side in (-1, 1):
                    horn = [(cx + side * 72, hy - 44), (cx + side * 124, hy - 96), (cx + side * 66, hy - 74)]
                    d.polygon(horn, fill=(246, 236, 210, 255))
                    d.line(horn + [horn[0]], fill=OUTLINE, width=7)
            elif tier == 3:
                # Brass goggles + steam dome
                d.pieslice([cx - 88, hy - 108, cx + 88, hy + 28], start=180, end=360, fill=primary, outline=OUTLINE, width=9)
                for sx in (-30, 30):
                    d.ellipse([cx + sx - 24, hy - 76, cx + sx + 24, hy - 28], fill=accent, outline=OUTLINE, width=6)
                    d.ellipse([cx + sx - 12, hy - 64, cx + sx + 12, hy - 40], fill=(210, 250, 255, 255))
            else:
                # Horizon exo-visor helm
                d.rounded_rectangle([cx - 88, hy - 108, cx + 88, hy - 26], radius=34, fill=secondary, outline=OUTLINE, width=9)
                d.rounded_rectangle([cx - 64, hy - 74, cx + 64, hy - 34], radius=16, fill=accent, outline=OUTLINE, width=6)
        elif kin == "halfling":
            if tier == 1:
                # Cozy red mushroom/berry cap
                d.pieslice([cx - 98, hy - 114, cx + 98, hy + 26], start=180, end=360, fill=accent, outline=OUTLINE, width=9)
                for dx, dy in ((-40, -68), (12, -88), (52, -58)):
                    d.ellipse([cx + dx - 12, hy + dy - 12, cx + dx + 12, hy + dy + 12], fill=(255, 248, 224, 255))
            elif tier == 2:
                # Red miller cap with brim
                d.pieslice([cx - 96, hy - 110, cx + 96, hy + 28], start=180, end=360, fill=accent, outline=OUTLINE, width=9)
                d.rounded_rectangle([cx - 106, hy - 38, cx + 106, hy - 16], radius=12, fill=secondary, outline=OUTLINE, width=7)
            elif tier == 3:
                # Merchant bowler hat
                d.pieslice([cx - 78, hy - 118, cx + 78, hy + 20], start=180, end=360, fill=secondary, outline=OUTLINE, width=9)
                d.rounded_rectangle([cx - 108, hy - 42, cx + 108, hy - 18], radius=12, fill=secondary, outline=OUTLINE, width=7)
                d.rectangle([cx - 70, hy - 54, cx + 70, hy - 38], fill=accent, outline=OUTLINE, width=5)
            else:
                # Golden sky-polder crown-hat
                d.pieslice([cx - 98, hy - 118, cx + 98, hy + 24], start=180, end=360, fill=accent, outline=OUTLINE, width=9)
                d.ellipse([cx - 22, hy - 104, cx + 22, hy - 60], fill=(255, 248, 178, 255), outline=OUTLINE, width=6)
        elif kin == "riverkin":
            if tier == 1:
                # Reed headband + coral feather
                d.rounded_rectangle([cx - 76, hy - 52, cx + 76, hy - 30], radius=10, fill=secondary, outline=OUTLINE, width=6)
                d.polygon([(cx + 30, hy - 50), (cx + 96, hy - 114), (cx + 58, hy - 42)], fill=accent, outline=OUTLINE, width=6)
            elif tier == 2:
                # Coral & aqua tricorn sailor hat
                hat = [(cx - 106, hy - 34), (cx, hy - 106), (cx + 106, hy - 34), (cx + 58, hy - 18), (cx - 58, hy - 18)]
                d.polygon(hat, fill=primary)
                d.line(hat + [hat[0]], fill=OUTLINE, width=9)
                d.rounded_rectangle([cx - 32, hy - 62, cx + 32, hy - 42], radius=8, fill=accent, outline=OUTLINE, width=5)
            elif tier == 3:
                # White harbor captain cap
                d.rounded_rectangle([cx - 88, hy - 96, cx + 88, hy - 34], radius=22, fill=secondary, outline=OUTLINE, width=9)
                d.rounded_rectangle([cx - 82, hy - 44, cx + 82, hy - 22], radius=10, fill=primary, outline=OUTLINE, width=7)
                d.ellipse([cx - 16, hy - 80, cx + 16, hy - 48], fill=accent, outline=OUTLINE, width=5)
            else:
                # Glowing hydro-halo visor
                d.arc([cx - 94, hy - 118, cx + 94, hy - 14], start=180, end=360, fill=primary, width=14)
                d.ellipse([cx - 20, hy - 122, cx + 20, hy - 82], fill=accent, outline=OUTLINE, width=6)
        elif kin == "arcankin":
            if tier == 1:
                # Feather-rune circlet
                d.rounded_rectangle([cx - 78, hy - 54, cx + 78, hy - 32], radius=10, fill=accent, outline=OUTLINE, width=6)
                d.ellipse([cx - 16, hy - 66, cx + 16, hy - 34], fill=(255, 224, 96, 255), outline=OUTLINE, width=5)
            elif tier == 2:
                # Starry pointed wizard hat
                brim = [cx - 114, hy - 56, cx + 114, hy - 12]
                d.ellipse(brim, fill=primary, outline=OUTLINE, width=9)
                cone = [(cx - 78, hy - 38), (cx + 78, hy - 38), (cx + 22, hy - 148)]
                d.polygon(cone, fill=primary)
                d.line(cone + [cone[0]], fill=OUTLINE, width=9)
                _draw_sparkle(d, cx + 4, hy - 88, 22, accent)
            elif tier == 3:
                # Astronomer brass astrolabe hat
                d.ellipse([cx - 108, hy - 58, cx + 108, hy - 14], fill=primary, outline=OUTLINE, width=9)
                d.rounded_rectangle([cx - 64, hy - 118, cx + 64, hy - 38], radius=18, fill=primary, outline=OUTLINE, width=9)
                d.ellipse([cx - 24, hy - 106, cx + 24, hy - 58], fill=accent, outline=OUTLINE, width=6)
            else:
                # Astral holo-ring crown
                d.ellipse([cx - 98, hy - 134, cx + 98, hy - 78], outline=secondary, width=10)
                _draw_sparkle(d, cx, hy - 106, 28, accent)
        elif kin == "orc":
            if tier == 1:
                # Bone & hide pioneer band
                d.rounded_rectangle([cx - 86, hy - 58, cx + 86, hy - 32], radius=10, fill=primary, outline=OUTLINE, width=7)
                d.ellipse([cx - 20, hy - 66, cx + 20, hy - 28], fill=(244, 232, 206, 255), outline=OUTLINE, width=5)
            elif tier == 2:
                # Crimson crested bronze helm
                d.pieslice([cx - 88, hy - 108, cx + 88, hy + 28], start=180, end=360, fill=accent, outline=OUTLINE, width=9)
                d.polygon([(cx - 14, hy - 104), (cx + 14, hy - 148), (cx + 28, hy - 96)], fill=primary, outline=OUTLINE, width=7)
            elif tier == 3:
                # Rail marshal peaked cap
                d.rounded_rectangle([cx - 92, hy - 104, cx + 92, hy - 34], radius=20, fill=secondary, outline=OUTLINE, width=9)
                d.rounded_rectangle([cx - 82, hy - 44, cx + 82, hy - 22], radius=8, fill=primary, outline=OUTLINE, width=7)
                d.ellipse([cx - 16, hy - 82, cx + 16, hy - 50], fill=accent, outline=OUTLINE, width=5)
            else:
                # Horizon guardian halo helm
                d.pieslice([cx - 90, hy - 110, cx + 90, hy + 24], start=180, end=360, fill=primary, outline=OUTLINE, width=9)
                d.rounded_rectangle([cx - 60, hy - 74, cx + 60, hy - 38], radius=16, fill=accent, outline=OUTLINE, width=6)

        # Signature right-hand prop per Kin
        px, py = cx + 114, 304
        if kin == "elf":
            # Wooden bow / solar leaf staff
            d.arc([px - 42, py - 96, px + 36, py + 76], start=-70, end=70, fill=(138, 86, 40, 255) if tier < 4 else accent, width=12)
            d.line([(px + 4, py - 88), (px + 4, py + 68)], fill=(255, 248, 224, 255), width=5)
        elif kin == "dwarf":
            # Forged hammer
            d.line([(px - 10, py + 86), (px + 18, py - 46)], fill=(128, 78, 42, 255), width=12)
            d.rounded_rectangle([px - 22, py - 82, px + 56, py - 24], radius=10, fill=(158, 166, 174, 255) if tier < 4 else accent, outline=OUTLINE, width=7)
        elif kin == "halfling":
            # Golden wheat bundle / sky-lantern
            if tier == 4:
                d.ellipse([px - 22, py - 58, px + 36, py], fill=(255, 232, 92, 255), outline=OUTLINE, width=7)
            else:
                d.line([(px - 8, py + 66), (px + 22, py - 54)], fill=(216, 164, 44, 255), width=10)
                d.ellipse([px + 2, py - 74, px + 38, py - 18], fill=(252, 212, 72, 255), outline=OUTLINE, width=6)
        elif kin == "riverkin":
            # Fishing rod / hydro orb
            if tier == 4:
                d.ellipse([px - 22, py - 54, px + 34, py + 2], fill=(92, 236, 255, 255), outline=OUTLINE, width=7)
            else:
                d.line([(px - 22, py + 76), (px + 38, py - 78)], fill=(142, 92, 46, 255), width=9)
                d.line([(px + 38, py - 78), (px + 38, py - 6)], fill=(238, 248, 255, 255), width=4)
                d.ellipse([px + 28, py - 8, px + 48, py + 12], fill=accent, outline=OUTLINE, width=4)
        elif kin == "arcankin":
            # Glowing rune staff
            d.line([(px - 10, py + 84), (px + 18, py - 56)], fill=(122, 82, 48, 255), width=10)
            d.ellipse([px - 12, py - 98, cx + 162, py - 42], fill=accent, outline=OUTLINE, width=7)
            _draw_sparkle(d, px + 18, py - 70, 16, (255, 252, 224, 255))
        elif kin == "orc":
            # Vanguard banner / beacon shield
            d.line([(px - 8, py + 86), (px + 8, py - 88)], fill=(104, 66, 38, 255), width=11)
            pennant = [(px + 8, py - 88), (px + 74, py - 60), (px + 8, py - 24)]
            d.polygon(pennant, fill=primary)
            d.line(pennant + [pennant[0]], fill=OUTLINE, width=6)

        # Tier stars/pips accent top-left
        if tier >= 3:
            _draw_sparkle(d, 134, 128, 18 if tier == 3 else 24, (255, 232, 96, 255))
        if tier == 4:
            _draw_sparkle(d, 380, 124, 20, (255, 252, 224, 255))

    return _compose((124, 382, 388, 444), paint)


def _register_kin_drawers() -> None:
    for _kin in ("elf", "dwarf", "halfling", "riverkin", "arcankin", "orc"):
        for _tier in (1, 2, 3, 4):
            globals()[f"draw_kin_{_kin}_t{_tier}"] = (lambda k=_kin, t=_tier: _draw_kin_avatar(k, t))


_register_kin_drawers()


def _load_font(size: int, bold: bool = False) -> ImageFont.FreeTypeFont | ImageFont.ImageFont:
    candidates = (
        ["/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf", "/usr/share/fonts/truetype/liberation/LiberationSans-Bold.ttf"]
        if bold
        else ["/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf", "/usr/share/fonts/truetype/liberation/LiberationSans-Regular.ttf"]
    )
    for path in candidates:
        if Path(path).exists():
            return ImageFont.truetype(path, size=size)
    return ImageFont.load_default(size=size)


def _make_grass_patch(w: int, h: int, seed: int) -> Image.Image:
    rng = random.Random(seed)
    patch = Image.new("RGB", (w, h), GRASS_BG)
    d = ImageDraw.Draw(patch, "RGBA")
    for _ in range(18):
        cx, cy = rng.uniform(0, w), rng.uniform(0, h)
        rx, ry = rng.uniform(12, 26), rng.uniform(8, 16)
        col = (132, 217, 88, 120) if rng.random() < 0.7 else (91, 178, 61, 100)
        d.ellipse([cx - rx, cy - ry, cx + rx, cy + ry], fill=col)
    for _ in range(8):
        gx, gy = int(rng.uniform(8, w - 8)), int(rng.uniform(12, h - 6))
        d.line([(gx, gy), (gx - 2, gy - 4)], fill=(75, 155, 50, 220), width=1)
        d.line([(gx + 1, gy), (gx + 1, gy - 5)], fill=(168, 234, 112, 220), width=1)
        d.line([(gx + 2, gy), (gx + 4, gy - 4)], fill=(75, 155, 50, 220), width=1)
    return patch


def _calamity_badge_bg(d, fill=(142, 68, 173, 255)):
    """Circular fairy-tale hazard medallion background with gold rim."""
    d.ellipse([66, 66, 446, 446], fill=fill, outline=OUTLINE, width=16)
    d.ellipse([86, 86, 426, 426], outline=(255, 226, 138, 255), width=10)


def draw_calamity_lice() -> Image.Image:
    """Golden royal crown + ivory fine-tooth comb."""
    def paint(_, d):
        _calamity_badge_bg(d, (132, 62, 168, 255))
        d.rounded_rectangle([126, 258, 386, 336], radius=16, fill=(252, 236, 198, 255), outline=OUTLINE, width=10)
        for tx in range(152, 370, 24):
            d.line([(tx, 304), (tx, 368)], fill=OUTLINE, width=8)
            d.line([(tx, 304), (tx, 364)], fill=(252, 236, 198, 255), width=4)
        crown = [(146, 246), (138, 146), (206, 200), (256, 122), (306, 200), (374, 146), (366, 246)]
        d.polygon(crown, fill=(255, 212, 72, 255))
        d.line(crown + [crown[0]], fill=OUTLINE, width=12)
        d.ellipse([240, 186, 272, 218], fill=(224, 56, 64, 255), outline=OUTLINE, width=6)
        d.ellipse([348, 118, 382, 152], fill=(255, 250, 200, 255))
    return _compose_pop((116, 408, 396, 456), None, paint, sticker_rim=True)


def draw_calamity_gremlins() -> Image.Image:
    """Tipped ink bottle + dark splash + cheeky glowing eyes."""
    def paint(_, d):
        _calamity_badge_bg(d, (88, 52, 138, 255))
        d.ellipse([128, 294, 384, 388], fill=(28, 38, 58, 255), outline=OUTLINE, width=8)
        d.ellipse([104, 322, 166, 366], fill=(28, 38, 58, 255))
        d.ellipse([198, 316, 232, 350], fill=(255, 232, 72, 255), outline=OUTLINE, width=5)
        d.ellipse([278, 316, 312, 350], fill=(255, 232, 72, 255), outline=OUTLINE, width=5)
        d.ellipse([210, 328, 224, 342], fill=OUTLINE)
        d.ellipse([290, 328, 304, 342], fill=OUTLINE)
        d.rounded_rectangle([176, 164, 324, 286], radius=34, fill=(182, 218, 248, 255), outline=OUTLINE, width=11)
        d.rectangle([222, 122, 278, 168], fill=(154, 108, 66, 255), outline=OUTLINE, width=9)
        d.rounded_rectangle([190, 214, 310, 276], radius=18, fill=(32, 46, 82, 255))
    return _compose_pop((116, 408, 396, 456), None, paint, sticker_rim=True)


def draw_calamity_locusts() -> Image.Image:
    """Stylized green polder locust with bright wings."""
    def paint(_, d):
        _calamity_badge_bg(d, (112, 148, 48, 255))
        d.ellipse([128, 144, 310, 248], fill=(224, 244, 148, 235), outline=OUTLINE, width=9)
        d.ellipse([162, 170, 354, 266], fill=(198, 228, 102, 235), outline=OUTLINE, width=9)
        d.ellipse([148, 238, 366, 328], fill=(104, 168, 46, 255), outline=OUTLINE, width=11)
        d.ellipse([322, 222, 396, 306], fill=(86, 144, 38, 255), outline=OUTLINE, width=10)
        d.ellipse([356, 244, 380, 268], fill=(255, 222, 72, 255), outline=OUTLINE, width=5)
        d.line([(368, 226), (402, 164)], fill=OUTLINE, width=7)
        d.line([(348, 224), (366, 152)], fill=OUTLINE, width=7)
        d.line([(218, 294), (168, 362), (242, 378)], fill=OUTLINE, width=12)
    return _compose_pop((116, 408, 396, 456), None, paint, sticker_rim=True)


def draw_calamity_gnomes() -> Image.Image:
    """Pointy red gnome hat perched on a fresh green cabbage."""
    def paint(_, d):
        _calamity_badge_bg(d, (186, 82, 58, 255))
        d.ellipse([144, 246, 368, 398], fill=(98, 184, 72, 255), outline=OUTLINE, width=11)
        d.ellipse([172, 266, 340, 382], fill=(144, 218, 108, 255), outline=OUTLINE, width=7)
        d.arc([198, 286, 314, 366], start=20, end=160, fill=(68, 134, 48, 255), width=7)
        hat = [(154, 274), (246, 106), (358, 274)]
        d.polygon(hat, fill=(216, 56, 48, 255))
        d.line(hat + [hat[0]], fill=OUTLINE, width=12)
        d.rounded_rectangle([144, 256, 368, 292], radius=16, fill=(255, 244, 218, 255), outline=OUTLINE, width=9)
    return _compose_pop((116, 408, 396, 456), None, paint, sticker_rim=True)


def draw_calamity_beaver() -> Image.Image:
    """Cute brown beaver chomping a timber log."""
    def paint(_, d):
        _calamity_badge_bg(d, (148, 92, 48, 255))
        d.rounded_rectangle([118, 304, 394, 376], radius=24, fill=(196, 144, 86, 255), outline=OUTLINE, width=10)
        d.ellipse([116, 304, 168, 376], fill=(236, 198, 138, 255), outline=OUTLINE, width=8)
        d.ellipse([162, 160, 210, 208], fill=(122, 74, 38, 255), outline=OUTLINE, width=9)
        d.ellipse([302, 160, 350, 208], fill=(122, 74, 38, 255), outline=OUTLINE, width=9)
        d.ellipse([166, 166, 346, 318], fill=(142, 86, 44, 255), outline=OUTLINE, width=11)
        d.ellipse([212, 218, 236, 242], fill=OUTLINE)
        d.ellipse([276, 218, 300, 242], fill=OUTLINE)
        d.ellipse([236, 250, 276, 278], fill=(62, 42, 26, 255))
        d.rectangle([238, 282, 254, 312], fill=(255, 253, 244, 255), outline=OUTLINE, width=5)
        d.rectangle([258, 282, 274, 312], fill=(255, 253, 244, 255), outline=OUTLINE, width=5)
    return _compose_pop((116, 408, 396, 456), None, paint, sticker_rim=True)


def draw_calamity_gale() -> Image.Image:
    """Swirling cyan-white wind gusts with tumbling green leaves."""
    def paint(_, d):
        _calamity_badge_bg(d, (56, 138, 178, 255))
        d.arc([114, 136, 354, 266], start=170, end=370, fill=(240, 252, 255, 255), width=20)
        d.arc([154, 224, 396, 344], start=10, end=210, fill=(204, 244, 255, 255), width=18)
        d.arc([132, 288, 318, 386], start=160, end=340, fill=(240, 252, 255, 255), width=16)
        for lx, ly in ((342, 170), (144, 262), (336, 326)):
            d.ellipse([lx - 20, ly - 12, lx + 20, ly + 12], fill=(124, 208, 86, 255), outline=OUTLINE, width=6)
    return _compose_pop((116, 408, 396, 456), None, paint, sticker_rim=True)


def draw_calamity_ducks() -> Image.Image:
    """Grumpy golden duck with furrowed brow blocking a canal."""
    def paint(_, d):
        _calamity_badge_bg(d, (44, 142, 198, 255))
        d.rounded_rectangle([108, 326, 404, 386], radius=24, fill=(108, 206, 248, 255), outline=OUTLINE, width=9)
        d.ellipse([136, 232, 342, 352], fill=(255, 214, 64, 255), outline=OUTLINE, width=11)
        d.ellipse([246, 134, 376, 254], fill=(255, 222, 82, 255), outline=OUTLINE, width=11)
        d.polygon([(356, 186), (418, 204), (356, 226)], fill=(242, 118, 38, 255), outline=OUTLINE)
        d.ellipse([306, 178, 328, 200], fill=OUTLINE)
        d.line([(292, 162), (344, 178)], fill=OUTLINE, width=10)
    return _compose_pop((116, 408, 396, 456), None, paint, sticker_rim=True)


def draw_calamity_driftwood() -> Image.Image:
    """Crossed tangled driftwood logs with mossy seaweed."""
    def paint(_, d):
        _calamity_badge_bg(d, (82, 114, 138, 255))
        d.line([(134, 338), (378, 174)], fill=OUTLINE, width=48)
        d.line([(134, 338), (378, 174)], fill=(156, 108, 68, 255), width=28)
        d.line([(134, 174), (378, 338)], fill=OUTLINE, width=48)
        d.line([(134, 174), (378, 338)], fill=(124, 82, 48, 255), width=28)
        d.ellipse([212, 216, 300, 304], fill=(82, 172, 86, 255), outline=OUTLINE, width=9)
    return _compose_pop((116, 408, 396, 456), None, paint, sticker_rim=True)


def draw_calamity_storm() -> Image.Image:
    """Purple-slate thundercloud with bright golden lightning bolt."""
    def paint(_, d):
        _calamity_badge_bg(d, (94, 53, 177, 255))
        for cx, cy, r in ((186, 232, 62), (256, 198, 76), (326, 232, 62)):
            d.ellipse([cx - r, cy - r, cx + r, cy + r], fill=(214, 206, 236, 255), outline=OUTLINE, width=10)
        d.ellipse([136, 208, 376, 290], fill=(214, 206, 236, 255))
        bolt = [(270, 244), (214, 326), (258, 326), (232, 402), (314, 304), (266, 304)]
        d.polygon(bolt, fill=(255, 224, 62, 255))
        d.line(bolt + [bolt[0]], fill=OUTLINE, width=9)
    return _compose_pop((116, 408, 396, 456), None, paint, sticker_rim=True)


def build_contact_sheet(sprites_by_id: dict[str, Image.Image], out_path: Path) -> None:
    cols = 4
    card_w, card_h = 330, 266
    gap = 20
    pad_x = 36
    header_h = 128
    section_h = 48

    sections: list[tuple[str, list[SpriteSpec]]] = []
    for spec in SPECS:
        if not sections or sections[-1][0] != spec.category:
            sections.append((spec.category, []))
        sections[-1][1].append(spec)

    total_h = header_h + 24
    for _, items in sections:
        rows = math.ceil(len(items) / cols)
        total_h += section_h + rows * (card_h + gap) + 18

    total_w = pad_x * 2 + cols * card_w + (cols - 1) * gap
    sheet = Image.new("RGB", (total_w, total_h), (247, 239, 218))  # Warm warm parchment #F7EFDA
    d = ImageDraw.Draw(sheet)

    f_title = _load_font(34, bold=True)
    f_sub = _load_font(18, bold=False)
    f_sec = _load_font(22, bold=True)
    f_card = _load_font(18, bold=True)
    f_mono = _load_font(15, bold=False)
    f_badge = _load_font(13, bold=True)

    # Header bar
    d.rectangle([0, 0, total_w, header_h], fill=(62, 42, 26))
    d.rectangle([0, header_h - 6, total_w, header_h], fill=(224, 174, 58))
    d.text((pad_x, 22), "CivGeo - storybook cel-art Visual Palette & Sprite Catalog", fill=(255, 248, 224), font=f_title)
    d.text(
        (pad_x, 70),
        "Every sprite uses warm #3E2A1A outlines, top-left cel sunlight, and strict category colors (previewed on real #6EC64A meadow grass).",
        fill=(234, 218, 178),
        font=f_sub,
    )

    role_colors = {
        "TILE": (76, 152, 64),
        "OVERLAY": (44, 134, 198),
        "FINDING": (212, 46, 122),
        "STRUCTURE": (198, 114, 34),
        "HUD": (110, 94, 78),
        "PLAYER": (30, 136, 229),
    }

    y = header_h + 24
    for sec_idx, (sec_name, items) in enumerate(sections):
        # Section banner
        d.rounded_rectangle([pad_x, y, total_w - pad_x, y + 38], radius=10, fill=(228, 214, 180), outline=(141, 123, 101), width=2)
        d.text((pad_x + 14, y + 7), sec_name, fill=(46, 32, 20), font=f_sec)
        y += section_h

        for idx, spec in enumerate(items):
            r = idx // cols
            c = idx % cols
            cx = pad_x + c * (card_w + gap)
            cy = y + r * (card_h + gap)

            # Card container
            d.rounded_rectangle([cx, cy, cx + card_w, cy + card_h], radius=14, fill=(255, 251, 242), outline=(141, 123, 101), width=2)

            # Preview area on real meadow grass (or parchment inset for HUD icons)
            pw, ph = card_w - 20, 170
            px, py = cx + 10, cy + 10
            if spec.role == "HUD":
                preview = Image.new("RGB", (pw, ph), (236, 226, 204))
            else:
                preview = _make_grass_patch(pw, ph, seed=sec_idx * 100 + idx)

            sprite = sprites_by_id[spec.id].resize((148, 148), Image.Resampling.LANCZOS)
            preview.paste(sprite, ((pw - 148) // 2, (ph - 148) // 2), sprite)
            sheet.paste(preview, (px, py))
            d.rectangle([px, py, px + pw, py + ph], outline=(182, 166, 138), width=2)

            # Palette swatch dots top-left of preview
            for s_i, hex_col in enumerate(spec.palette_hex):
                sx = px + 8 + s_i * 20
                sy = py + 8
                d.ellipse([sx, sy, sx + 16, sy + 16], fill=hex_col, outline=(62, 42, 26), width=2)

            # Role pill top-right
            rcol = role_colors.get(spec.role, (90, 90, 90))
            pill_w = max(56, len(spec.role) * 9 + 16)
            d.rounded_rectangle([px + pw - pill_w - 6, py + 6, px + pw - 6, py + 28], radius=8, fill=rcol)
            d.text((px + pw - pill_w + 4, py + 9), spec.role, fill=(255, 255, 255), font=f_badge)

            # Name, sprite ID, and palette hex list
            d.text((cx + 14, py + ph + 10), spec.name, fill=(36, 30, 24), font=f_card)
            d.text((cx + 14, py + ph + 36), spec.id, fill=(94, 84, 72), font=f_mono)
            d.text((cx + 14, py + ph + 56), "  ".join(spec.palette_hex), fill=(120, 108, 92), font=f_mono)

        rows = math.ceil(len(items) / cols)
        y += rows * (card_h + gap) + 18

    out_path.parent.mkdir(parents=True, exist_ok=True)
    sheet.save(out_path, format="PNG", optimize=True)
    print(f"Saved catalog {out_path} ({sheet.size[0]}x{sheet.size[1]})")


def draw_hud_coal() -> Image.Image:
    def paint(_, d):
        # Chunky faceted anthracite coal nugget with warm ember glint
        poly = [(142, 344), (108, 250), (168, 138), (288, 112), (392, 184), (402, 314), (308, 394)]
        d.polygon(poly, fill=(44, 48, 56, 255))
        d.polygon([(168, 138), (288, 112), (298, 224), (186, 258)], fill=(90, 98, 112, 255))
        d.polygon([(298, 224), (392, 184), (402, 314), (308, 394)], fill=(30, 34, 40, 255))
        d.line(poly + [poly[0]], fill=OUTLINE, width=12)
        d.line([(186, 258), (298, 224), (392, 184)], fill=(140, 152, 168, 255), width=7)
        # Tiny cozy amber ember glint
        d.ellipse([212, 292, 252, 330], fill=(240, 144, 48, 255))
        d.ellipse([222, 300, 240, 316], fill=(255, 224, 120, 255))
    return _compose_res((72, 366, 440, 444), paint)


def draw_res_ore_coal() -> Image.Image:
    def paint(_, d):
        # Stepped dark slate outcrop embedded with glossy coal seams & amber lantern
        base = [(96, 366), (132, 226), (256, 174), (378, 232), (414, 366)]
        d.polygon(base, fill=(88, 92, 98, 255))
        d.polygon([(256, 174), (378, 232), (414, 366), (256, 366)], fill=(62, 66, 72, 255))
        d.line(base + [base[0]], fill=OUTLINE, width=11)
        for chunk in (
            [(154, 340), (168, 258), (232, 240), (242, 326)],
            [(258, 350), (274, 242), (344, 254), (356, 348)],
            [(202, 250), (228, 188), (290, 194), (304, 252)],
        ):
            d.polygon(chunk, fill=(32, 36, 44, 255))
            d.line(chunk + [chunk[0]], fill=OUTLINE, width=8)
            d.line([chunk[1], chunk[2]], fill=(120, 134, 150, 255), width=5)
        d.ellipse([186, 310, 214, 338], fill=(248, 152, 48, 255), outline=OUTLINE, width=5)
    return _compose_pop((76, 362, 436, 442), None, paint, sticker_rim=True)


def draw_struct_power_lv1() -> Image.Image:
    def paint(_, d):
        # Cozy brick & brass Wood-Fired Boiler with warm chimney puff
        d.rounded_rectangle([136, 232, 376, 396], radius=14, fill=(196, 128, 72, 255), outline=OUTLINE, width=11)
        d.rectangle([280, 238, 370, 390], fill=(154, 94, 48, 255))
        # Iron boiler drum + firebox glow
        d.ellipse([166, 266, 306, 386], fill=(92, 98, 108, 255), outline=OUTLINE, width=10)
        d.rounded_rectangle([206, 312, 266, 364], radius=14, fill=(255, 148, 44, 255), outline=OUTLINE, width=7)
        d.ellipse([222, 326, 250, 354], fill=(255, 224, 104, 255))
        # Tall chimney + puff
        d.rectangle([302, 126, 344, 240], fill=(112, 114, 122, 255), outline=OUTLINE, width=10)
        d.ellipse([292, 76, 342, 118], fill=(248, 244, 236, 255), outline=OUTLINE, width=6)
        d.ellipse([326, 56, 368, 92], fill=(255, 252, 246, 255), outline=OUTLINE, width=5)
        # Stacked firewood logs
        for bx in (106, 134):
            d.ellipse([bx, 350, bx + 34, 384], fill=(224, 184, 124, 255), outline=OUTLINE, width=6)
    return _compose_pop((76, 374, 436, 448), (192, 166, 160, 88, (240, 144, 64)), paint, sticker_rim=True)


def draw_struct_power_lv2() -> Image.Image:
    def paint(_, d):
        # Twin-stack brick Coal Power Station with glowing lightning bolt badge
        d.rounded_rectangle([120, 228, 392, 398], radius=12, fill=(184, 78, 60, 255), outline=OUTLINE, width=11)
        d.rectangle([284, 234, 386, 392], fill=(142, 54, 42, 255))
        for sx in (152, 316):
            d.rectangle([sx, 108, sx + 48, 232], fill=(74, 80, 92, 255), outline=OUTLINE, width=10)
            d.rectangle([sx - 4, 104, sx + 52, 126], fill=(224, 178, 64, 255), outline=OUTLINE, width=7)
        bolt = [(266, 246), (222, 316), (254, 316), (242, 374), (294, 298), (262, 298)]
        d.polygon(bolt, fill=(255, 220, 68, 255))
        d.line(bolt + [bolt[0]], fill=OUTLINE, width=7)
    return _compose_pop((76, 376, 436, 450), (192, 166, 160, 88, (255, 212, 72)), paint, sticker_rim=True)


def draw_struct_power_lv3() -> Image.Image:
    def paint(_, d):
        # Sunlit Solar Array + emerald Battery Bank
        d.rounded_rectangle([114, 268, 232, 396], radius=14, fill=(72, 200, 114, 255), outline=OUTLINE, width=10)
        d.rectangle([146, 250, 200, 272], fill=(224, 228, 232, 255), outline=OUTLINE, width=7)
        bolt = [(182, 296), (150, 336), (174, 336), (166, 374), (202, 326), (178, 326)]
        d.polygon(bolt, fill=(255, 236, 112, 255))
        d.line(bolt + [bolt[0]], fill=OUTLINE, width=5)
        # Angled cobalt solar panels
        panel = [(222, 258), (382, 198), (412, 304), (246, 366)]
        d.polygon(panel, fill=(36, 116, 224, 255))
        d.line([(298, 230), (326, 334)], fill=(120, 228, 255, 255), width=6)
        d.line([(234, 312), (398, 250)], fill=(120, 228, 255, 255), width=6)
        d.line(panel + [panel[0]], fill=OUTLINE, width=10)
        d.rectangle([314, 338, 344, 400], fill=(104, 110, 120, 255), outline=OUTLINE, width=8)
    return _compose_pop((76, 378, 436, 452), (192, 166, 160, 88, (92, 228, 255)), paint, sticker_rim=True)


def draw_struct_power_lv4() -> Image.Image:
    def paint(_, d):
        # Radiant Starlight Core reactor with golden rings & glowing cyan crystal
        d.ellipse([116, 260, 396, 408], fill=(236, 228, 208, 255), outline=OUTLINE, width=10)
        d.ellipse([142, 126, 370, 354], fill=(92, 228, 255, 96), outline=(255, 212, 72, 255), width=12)
        d.ellipse([180, 164, 332, 316], fill=(42, 178, 240, 255), outline=OUTLINE, width=10)
        star = []
        for i in range(8):
            ang = math.radians(i * 45 - 90)
            r = 76 if i % 2 == 0 else 32
            star.append((256 + math.cos(ang) * r, 240 + math.sin(ang) * r))
        d.polygon(star, fill=(255, 248, 212, 255))
        d.line(star + [star[0]], fill=(255, 208, 64, 255), width=6)
        d.rounded_rectangle([226, 326, 286, 402], radius=10, fill=(224, 184, 68, 255), outline=OUTLINE, width=8)
    return _compose_pop((76, 380, 436, 452), (256, 224, 224, 130, (92, 228, 255)), paint, sticker_rim=True)


def draw_struct_farm_lv3() -> Image.Image:
    """Greenhouse Complex (Lv.3) — arched cyan glass conservatory over lush plant beds on brick base."""
    def paint(_, d):
        _draw_stone_plinth(d, 74, 438, 378, 428, (70, 168, 104, 255))
        # Glass conservatory dome + side wings
        d.pieslice([132, 118, 380, 366], start=180, end=360, fill=(142, 224, 248, 255), outline=OUTLINE, width=10)
        d.pieslice([152, 134, 344, 336], start=192, end=312, fill=(214, 248, 255, 255))
        # Side arched wings
        d.rounded_rectangle([92, 242, 164, 362], radius=24, fill=(134, 218, 244, 255), outline=OUTLINE, width=8)
        d.rounded_rectangle([348, 242, 420, 362], radius=24, fill=(116, 200, 232, 255), outline=OUTLINE, width=8)
        # Iron ribs across the main dome
        for rx in (196, 256, 316):
            d.arc([rx - 28, 122, rx + 28, 340], start=180, end=360, fill=OUTLINE, width=7)
        # Lush emerald plant beds visible through the lower glass
        d.rectangle([136, 252, 376, 326], fill=(92, 198, 92, 255), outline=OUTLINE, width=7)
        for bx in (156, 202, 248, 294, 338):
            d.ellipse([bx - 18, 260, bx + 18, 304], fill=(64, 168, 72, 255), outline=OUTLINE, width=5)
            d.ellipse([bx - 8, 264, bx + 6, 282], fill=(148, 232, 112, 255))
        # Warm brick base wall + arched timber double doors
        d.rectangle([92, 316, 420, 390], fill=(198, 114, 72, 255), outline=OUTLINE, width=9)
        d.rectangle([264, 322, 414, 384], fill=(166, 86, 52, 255))
        d.rounded_rectangle([218, 320, 294, 392], radius=28, fill=(242, 224, 182, 255), outline=OUTLINE, width=8)
        d.line([(256, 320), (256, 392)], fill=OUTLINE, width=5)
        # Golden roof finial + sunlit sparkle
        d.polygon([(256, 74), (272, 118), (240, 118)], fill=(255, 212, 72, 255), outline=OUTLINE)
        _draw_sparkle(d, 198, 166, 16, fill=(255, 255, 240, 255))
    return _compose_pop((74, 382, 438, 456), (256, 228, 210, 134, (92, 228, 255)), paint, sticker_rim=True)


def draw_struct_market_lv2() -> Image.Image:
    """Guild Exchange (Lv.2) — two-story timbered merchant hall with striped awning & golden coin crest."""
    def paint(_, d):
        _draw_stone_plinth(d, 76, 436, 378, 428, (200, 72, 56, 255))
        # Ground brick arcade + upper cream half-timbered floor
        d.rectangle([108, 258, 404, 390], fill=(194, 108, 68, 255), outline=OUTLINE, width=9)
        d.rectangle([266, 264, 398, 384], fill=(160, 82, 50, 255))
        d.rectangle([118, 174, 394, 266], fill=(246, 232, 196, 255), outline=OUTLINE, width=9)
        d.rectangle([266, 180, 388, 260], fill=(224, 204, 162, 255))
        # Steep crimson tiled roof
        roof = [(94, 182), (256, 92), (418, 182)]
        d.polygon(roof, fill=(208, 68, 56, 255))
        d.polygon([(94, 182), (256, 92), (256, 182)], fill=(238, 98, 80, 255))
        d.line(roof + [roof[0]], fill=OUTLINE, width=10)
        # Upper glowing windows
        for wx in (152, 234, 316):
            d.rounded_rectangle([wx, 200, wx + 44, 246], radius=12, fill=(255, 224, 112, 255), outline=OUTLINE, width=7)
        # Striped crimson/cream merchant awning
        for i in range(6):
            x0 = 96 + i * 54
            col = (218, 62, 54, 255) if i % 2 == 0 else (252, 244, 220, 255)
            d.rectangle([x0, 266, x0 + 54, 306], fill=col, outline=OUTLINE, width=6)
        # Arched timber doorway + hanging golden coin guild crest
        d.rounded_rectangle([222, 318, 290, 390], radius=24, fill=(116, 70, 38, 255), outline=OUTLINE, width=8)
        d.ellipse([222, 118, 290, 186], fill=(255, 212, 72, 255), outline=OUTLINE, width=8)
        d.ellipse([236, 132, 276, 172], fill=(255, 238, 148, 255), outline=(196, 138, 32, 255), width=5)
    return _compose_pop((76, 382, 436, 456), (256, 238, 212, 140, (255, 198, 72)), paint, sticker_rim=True)


def draw_struct_market_lv3() -> Image.Image:
    """World Exchange (Lv.3) — palatial ivory exchange with turquoise-and-gold dome & colonnade."""
    def paint(_, d):
        _draw_stone_plinth(d, 70, 442, 380, 430, (46, 158, 158, 255))
        # Turquoise dome with golden ribs
        d.pieslice([154, 88, 358, 278], start=180, end=360, fill=(46, 168, 168, 255), outline=OUTLINE, width=10)
        d.pieslice([168, 102, 300, 254], start=192, end=312, fill=(98, 218, 214, 255))
        d.line([(256, 88), (256, 196)], fill=(255, 212, 72, 255), width=7)
        # Golden coin spire finial
        d.line([(256, 88), (256, 42)], fill=OUTLINE, width=8)
        d.ellipse([232, 32, 280, 80], fill=(255, 212, 72, 255), outline=OUTLINE, width=7)
        # Classical pediment + ivory colonnade
        d.polygon([(92, 234), (256, 174), (420, 234)], fill=(244, 234, 208, 255), outline=OUTLINE)
        d.line([(92, 234), (256, 174), (420, 234), (92, 234)], fill=OUTLINE, width=9)
        d.rectangle([104, 234, 408, 390], fill=(248, 240, 218, 255), outline=OUTLINE, width=9)
        d.rectangle([268, 240, 402, 384], fill=(224, 212, 184, 255))
        for cx in (128, 186, 304, 362):
            d.rectangle([cx, 250, cx + 22, 388], fill=(255, 250, 238, 255), outline=OUTLINE, width=6)
        # Grand golden-trimmed arched portal
        d.rounded_rectangle([222, 294, 290, 390], radius=28, fill=(52, 128, 132, 255), outline=(255, 208, 64, 255), width=9)
        d.rounded_rectangle([218, 290, 294, 392], radius=30, outline=OUTLINE, width=6)
        _draw_sparkle(d, 134, 136, 18, fill=(255, 246, 184, 255))
        _draw_sparkle(d, 380, 144, 16, fill=(172, 250, 246, 255))
    return _compose_pop((70, 384, 442, 456), (256, 224, 216, 146, (92, 228, 222)), paint, sticker_rim=True)


def draw_struct_workshop_lv3() -> Image.Image:
    """Solar Fab (Lv.3) — cream-and-brass workshop with cobalt solar roof panels & emerald forge glow."""
    def paint(_, d):
        _draw_stone_plinth(d, 74, 438, 378, 428, (40, 110, 224, 255))
        # Main cream & brass factory hall
        d.rounded_rectangle([104, 226, 408, 390], radius=12, fill=(242, 230, 200, 255), outline=OUTLINE, width=10)
        d.rectangle([268, 232, 402, 384], fill=(214, 198, 162, 255))
        # Slanted cobalt solar roof array
        roof = [(88, 230), (144, 136), (382, 136), (424, 230)]
        d.polygon(roof, fill=(36, 116, 224, 255))
        for gx in (194, 256, 318):
            d.line([(gx, 140), (gx, 226)], fill=(120, 228, 255, 255), width=6)
        d.line([(116, 182), (402, 182)], fill=(120, 228, 255, 255), width=6)
        d.line(roof + [roof[0]], fill=OUTLINE, width=10)
        # Emerald glowing forge doorway + brass gear badge
        d.rounded_rectangle([152, 286, 252, 390], radius=20, fill=(72, 212, 128, 255), outline=OUTLINE, width=8)
        d.ellipse([172, 306, 232, 366], fill=(168, 252, 196, 255))
        # Golden gear emblem on right wall
        d.ellipse([292, 272, 372, 352], fill=(255, 212, 72, 255), outline=OUTLINE, width=8)
        d.ellipse([316, 296, 348, 328], fill=(154, 102, 48, 255), outline=OUTLINE, width=6)
        # Sun spire
        d.rectangle([346, 86, 372, 138], fill=(224, 184, 68, 255), outline=OUTLINE, width=7)
        d.ellipse([338, 58, 380, 100], fill=(255, 238, 120, 255), outline=OUTLINE, width=7)
    return _compose_pop((74, 382, 438, 456), (256, 228, 212, 138, (92, 228, 255)), paint, sticker_rim=True)


def draw_struct_academy_lv3() -> Image.Image:
    """Research Institute (Lv.3) — grand observatory-academy with copper telescope dome & scholar banner."""
    def paint(_, d):
        _draw_stone_plinth(d, 74, 438, 378, 428, (58, 108, 168, 255))
        # Copper telescope dome + extended brass telescope tube
        d.pieslice([146, 98, 366, 306], start=180, end=360, fill=(216, 138, 68, 255), outline=OUTLINE, width=10)
        d.pieslice([162, 114, 298, 276], start=192, end=312, fill=(246, 184, 108, 255))
        d.line([(296, 148), (382, 82)], fill=OUTLINE, width=26)
        d.line([(296, 148), (382, 82)], fill=(255, 214, 88, 255), width=14)
        d.ellipse([368, 68, 398, 98], fill=(120, 232, 255, 255), outline=OUTLINE, width=6)
        # Main limestone wing + side columns
        d.rectangle([104, 212, 408, 390], fill=(246, 240, 222, 255), outline=OUTLINE, width=10)
        d.rectangle([268, 218, 402, 384], fill=(222, 212, 188, 255))
        d.rectangle([94, 200, 418, 224], fill=(58, 108, 168, 255), outline=OUTLINE, width=8)
        # Tall glowing arched scholar windows
        for wx in (134, 234, 334):
            d.rounded_rectangle([wx, 250, wx + 44, 324], radius=18, fill=(138, 228, 255, 255), outline=OUTLINE, width=7)
        d.rounded_rectangle([226, 332, 286, 392], radius=22, fill=(116, 72, 42, 255), outline=OUTLINE, width=7)
        # Blue scholar pennant
        d.line([(170, 128), (170, 58)], fill=OUTLINE, width=7)
        d.polygon([(170, 58), (228, 76), (170, 94)], fill=(58, 118, 218, 255), outline=OUTLINE)
    return _compose_pop((74, 382, 438, 456), (256, 224, 216, 140, (92, 214, 255)), paint, sticker_rim=True)


def draw_struct_harbor_lv3() -> Image.Image:
    """Hydro Grid (Lv.3) — canal lockhouse with bright cyan turbine wheel & golden harbor beacon."""
    def paint(_, d):
        _draw_stone_plinth(d, 74, 438, 378, 428, (56, 168, 224, 255))
        # Canal water trough at base
        d.rounded_rectangle([84, 336, 428, 396], radius=16, fill=(48, 168, 228, 255), outline=OUTLINE, width=8)
        d.line([(110, 360), (206, 360)], fill=(158, 236, 255, 255), width=6)
        d.line([(296, 368), (398, 368)], fill=(158, 236, 255, 255), width=6)
        # Stone lockhouse + cobalt roof
        d.rectangle([118, 212, 394, 344], fill=(236, 228, 208, 255), outline=OUTLINE, width=10)
        d.rectangle([264, 218, 388, 338], fill=(208, 198, 174, 255))
        roof = [(102, 216), (256, 128), (410, 216)]
        d.polygon(roof, fill=(42, 124, 188, 255))
        d.polygon([(102, 216), (256, 128), (256, 216)], fill=(86, 178, 234, 255))
        d.line(roof + [roof[0]], fill=OUTLINE, width=10)
        # Cyan spinning hydro-turbine wheel centered in the lock arch
        d.ellipse([190, 238, 322, 370], fill=(82, 222, 255, 255), outline=OUTLINE, width=9)
        for i in range(6):
            ang = math.radians(i * 60)
            px = 256 + math.cos(ang) * 56
            py = 304 + math.sin(ang) * 56
            d.line([(256, 304), (px, py)], fill=OUTLINE, width=7)
        d.ellipse([234, 282, 278, 326], fill=(255, 212, 72, 255), outline=OUTLINE, width=7)
        # Harbor beacon lantern atop roof
        d.rectangle([238, 92, 274, 134], fill=(255, 228, 112, 255), outline=OUTLINE, width=7)
        d.polygon([(228, 92), (256, 62), (284, 92)], fill=(255, 200, 56, 255), outline=OUTLINE)
    return _compose_pop((74, 382, 438, 456), (256, 232, 216, 144, (92, 224, 255)), paint, sticker_rim=True)


def draw_struct_watchtower_lv3() -> Image.Image:
    """Radar Tower (Lv.3) — stone & cobalt tower topped with angled cyan/gold radar dish."""
    def paint(_, d):
        _draw_stone_plinth(d, 90, 422, 380, 430, (36, 108, 224, 255))
        # Tapered fortified tower shaft
        tower = [(164, 388), (196, 178), (316, 178), (348, 388)]
        d.polygon(tower, fill=(224, 218, 204, 255))
        d.polygon([(164, 388), (196, 178), (256, 178), (256, 388)], fill=(248, 244, 232, 255))
        d.line(tower + [tower[0]], fill=OUTLINE, width=10)
        # Cobalt radar deck collar
        d.rounded_rectangle([168, 162, 344, 198], radius=10, fill=(36, 108, 224, 255), outline=OUTLINE, width=8)
        d.rounded_rectangle([226, 304, 286, 388], radius=22, fill=(120, 74, 40, 255), outline=OUTLINE, width=8)
        d.ellipse([236, 220, 276, 260], fill=(104, 228, 255, 255), outline=OUTLINE, width=7)
        # Angled golden/cyan radar dish on top
        d.pieslice([174, 52, 338, 186], start=20, end=200, fill=(255, 212, 72, 255), outline=OUTLINE, width=10)
        d.pieslice([192, 66, 320, 170], start=20, end=200, fill=(92, 228, 255, 255), outline=OUTLINE, width=6)
        d.line([(256, 118), (308, 62)], fill=OUTLINE, width=9)
        d.ellipse([294, 46, 326, 78], fill=(255, 244, 148, 255), outline=OUTLINE, width=7)
        # Signal wave arcs
        d.arc([308, 24, 378, 94], start=280, end=355, fill=(92, 228, 255, 255), width=7)
        d.arc([318, 8, 408, 98], start=285, end=355, fill=(92, 228, 255, 255), width=6)
    return _compose_pop((90, 382, 422, 456), (256, 226, 212, 152, (92, 214, 255)), paint, sticker_rim=True)


def draw_struct_outpost_lv3() -> Image.Image:
    """Rail Station (Lv.3) — grand arched red-brick & glass train hall with clock gable."""
    def paint(_, d):
        _draw_stone_plinth(d, 66, 446, 380, 430, (184, 68, 56, 255))
        # Arched glass & iron train shed hall
        d.pieslice([98, 148, 414, 380], start=180, end=360, fill=(138, 216, 244, 255), outline=OUTLINE, width=10)
        d.rectangle([98, 244, 414, 388], fill=(192, 74, 60, 255), outline=OUTLINE, width=10)
        d.rectangle([268, 250, 408, 382], fill=(156, 54, 42, 255))
        # Central clock tower gable
        d.rectangle([206, 98, 306, 260], fill=(208, 84, 66, 255), outline=OUTLINE, width=9)
        d.polygon([(192, 102), (256, 48), (320, 102)], fill=(70, 82, 98, 255), outline=OUTLINE)
        d.line([(192, 102), (256, 48), (320, 102), (192, 102)], fill=OUTLINE, width=8)
        # Golden station clock face
        d.ellipse([224, 128, 288, 192], fill=(255, 248, 218, 255), outline=(255, 208, 64, 255), width=8)
        d.ellipse([220, 124, 292, 196], outline=OUTLINE, width=6)
        d.line([(256, 160), (256, 138)], fill=OUTLINE, width=5)
        d.line([(256, 160), (274, 166)], fill=OUTLINE, width=5)
        # Dark arched train portal + golden emblem
        d.rounded_rectangle([188, 272, 324, 390], radius=46, fill=(52, 42, 38, 255), outline=OUTLINE, width=8)
        d.rectangle([208, 354, 304, 386], fill=(255, 208, 64, 255), outline=OUTLINE, width=6)
        # Side arched station windows
        d.rounded_rectangle([124, 284, 168, 344], radius=16, fill=(255, 224, 118, 255), outline=OUTLINE, width=7)
        d.rounded_rectangle([344, 284, 388, 344], radius=16, fill=(255, 224, 118, 255), outline=OUTLINE, width=7)
    return _compose_pop((66, 384, 446, 456), (256, 232, 216, 150, (255, 198, 72)), paint, sticker_rim=True)


def draw_struct_monument_lv3() -> Image.Image:
    """Horizon Spire (Lv.3) — soaring ivory-and-gold celestial spire crowned with cyan starlight prism."""
    def paint(_, d):
        _draw_stone_plinth(d, 82, 430, 380, 430, (92, 228, 255, 255))
        # Tiered marble sanctuary base
        d.rectangle([128, 330, 384, 386], fill=(244, 238, 222, 255), outline=OUTLINE, width=9)
        d.rectangle([168, 282, 344, 334], fill=(252, 248, 236, 255), outline=OUTLINE, width=9)
        # Soaring ivory & gold spire shaft
        spire = [(198, 282), (232, 108), (256, 72), (280, 108), (314, 282)]
        d.polygon(spire, fill=(238, 230, 210, 255))
        d.polygon([(198, 282), (232, 108), (256, 72), (256, 282)], fill=(255, 252, 242, 255))
        d.line(spire + [spire[0]], fill=OUTLINE, width=10)
        # Golden halo ring encircling the spire
        d.ellipse([178, 124, 334, 200], outline=(255, 212, 72, 255), width=11)
        # Radiant cyan starlight prism at crown
        prism = [(256, 18), (298, 78), (256, 138), (214, 78)]
        d.polygon(prism, fill=(56, 204, 255, 255))
        d.polygon([(256, 18), (256, 138), (214, 78)], fill=(176, 244, 255, 255))
        d.line(prism + [prism[0]], fill=OUTLINE, width=8)
        d.rounded_rectangle([232, 330, 280, 388], radius=18, fill=(255, 212, 72, 255), outline=OUTLINE, width=7)
        _draw_sparkle(d, 140, 92, 24, fill=(182, 242, 255, 255))
        _draw_sparkle(d, 372, 96, 24, fill=(255, 244, 152, 255))
        _draw_sparkle(d, 166, 230, 14, fill=(255, 244, 152, 255))
    return _compose_pop((82, 382, 430, 456), (256, 214, 224, 152, (92, 228, 255)), paint, sticker_rim=True)


def draw_struct_tavern_lv1() -> Image.Image:
    """Roadside Inn (Lv.1) — cozy half-timbered tavern with amber windows & hanging golden mug sign."""
    def paint(_, d):
        _draw_stone_plinth(d, 74, 438, 378, 428, (216, 122, 56, 255))
        # Cream plaster & half-timbered cottage walls
        d.rectangle([108, 224, 386, 390], fill=(246, 232, 198, 255), outline=OUTLINE, width=10)
        d.rectangle([262, 230, 380, 384], fill=(222, 202, 162, 255))
        # Warm terracotta timber roof + cozy brick chimney
        d.rectangle([310, 96, 354, 178], fill=(178, 86, 56, 255), outline=OUTLINE, width=8)
        roof = [(86, 232), (248, 122), (408, 232)]
        d.polygon(roof, fill=(196, 94, 52, 255))
        d.polygon([(86, 232), (248, 122), (248, 232)], fill=(232, 134, 72, 255))
        d.line(roof + [roof[0]], fill=OUTLINE, width=10)
        # Half-timber beams + arched oak tavern door
        d.line([(168, 226), (168, 388)], fill=(120, 74, 38, 255), width=8)
        d.line([(326, 226), (326, 388)], fill=(120, 74, 38, 255), width=8)
        d.rounded_rectangle([212, 304, 282, 390], radius=24, fill=(124, 74, 38, 255), outline=OUTLINE, width=8)
        # Glowing warm lantern windows
        for wx in (122, 294):
            d.rounded_rectangle([wx, 258, wx + 44, 302], radius=10, fill=(255, 224, 108, 255), outline=OUTLINE, width=7)
        # Hanging golden mug sign bracket on right eave
        d.line([(386, 232), (434, 232)], fill=OUTLINE, width=8)
        d.rounded_rectangle([396, 246, 434, 292], radius=8, fill=(255, 212, 72, 255), outline=OUTLINE, width=7)
        d.arc([426, 256, 446, 282], start=270, end=90, fill=OUTLINE, width=6)
    return _compose_pop((74, 382, 438, 456), (256, 236, 212, 144, (255, 192, 88)), paint, sticker_rim=True)


def draw_struct_tavern_lv2() -> Image.Image:
    """Grand Tavern (Lv.2) — two-story brick & timber inn with balcony, glowing lantern post & tankard crest."""
    def paint(_, d):
        _draw_stone_plinth(d, 72, 440, 380, 430, (184, 68, 56, 255))
        # Ground brick taproom + upper timbered guest floor
        d.rectangle([104, 258, 408, 390], fill=(188, 92, 58, 255), outline=OUTLINE, width=9)
        d.rectangle([264, 264, 402, 384], fill=(154, 70, 44, 255))
        d.rectangle([114, 168, 398, 266], fill=(246, 232, 196, 255), outline=OUTLINE, width=9)
        d.rectangle([264, 174, 392, 260], fill=(224, 202, 160, 255))
        # Wooden balcony railing
        d.rounded_rectangle([100, 244, 412, 268], radius=6, fill=(138, 86, 46, 255), outline=OUTLINE, width=7)
        # Steep crimson tavern roof + golden tankard gable crest
        roof = [(88, 176), (256, 78), (424, 176)]
        d.polygon(roof, fill=(192, 62, 52, 255))
        d.polygon([(88, 176), (256, 78), (256, 176)], fill=(230, 94, 76, 255))
        d.line(roof + [roof[0]], fill=OUTLINE, width=10)
        d.ellipse([226, 114, 286, 174], fill=(255, 212, 72, 255), outline=OUTLINE, width=8)
        d.rounded_rectangle([244, 128, 268, 160], radius=4, fill=(255, 246, 184, 255), outline=OUTLINE, width=4)
        # Warm glowing windows + wide oak inn door
        for wx in (144, 324):
            d.rounded_rectangle([wx, 188, wx + 46, 232], radius=12, fill=(255, 224, 112, 255), outline=OUTLINE, width=7)
        d.rounded_rectangle([216, 304, 296, 390], radius=26, fill=(116, 68, 36, 255), outline=OUTLINE, width=8)
        # Glowing lantern posts flanking entrance
        for lx in (176, 336):
            d.line([(lx, 314), (lx, 386)], fill=OUTLINE, width=7)
            d.ellipse([lx - 14, 290, lx + 14, 318], fill=(255, 236, 122, 255), outline=OUTLINE, width=6)
    return _compose_pop((72, 382, 440, 456), (256, 234, 214, 146, (255, 198, 72)), paint, sticker_rim=True)


def draw_struct_tavern_lv3() -> Image.Image:
    """Wayfarer's Guildhall (Lv.3) — grand cobalt-and-gold arched guildhall with glowing lantern spire."""
    def paint(_, d):
        _draw_stone_plinth(d, 68, 444, 380, 430, (46, 92, 168, 255))
        # Grand limestone hall + arched wing windows
        d.rectangle([100, 212, 412, 390], fill=(246, 240, 222, 255), outline=OUTLINE, width=10)
        d.rectangle([268, 218, 406, 384], fill=(220, 210, 186, 255))
        # Royal cobalt guildhall roof + lantern cupola
        roof = [(84, 218), (256, 108), (428, 218)]
        d.polygon(roof, fill=(44, 88, 168, 255))
        d.polygon([(84, 218), (256, 108), (256, 218)], fill=(86, 144, 226, 255))
        d.line(roof + [roof[0]], fill=OUTLINE, width=10)
        # Golden lantern cupola spire
        d.rectangle([232, 68, 280, 118], fill=(255, 232, 126, 255), outline=OUTLINE, width=8)
        d.polygon([(220, 70), (256, 28), (292, 70)], fill=(255, 208, 64, 255), outline=OUTLINE)
        d.line([(220, 70), (256, 28), (292, 70), (220, 70)], fill=OUTLINE, width=7)
        # Glowing cyan/gold starlight compass emblem
        d.ellipse([222, 138, 290, 206], fill=(92, 228, 255, 255), outline=(255, 212, 72, 255), width=8)
        d.ellipse([218, 134, 294, 210], outline=OUTLINE, width=5)
        # Grand golden-trimmed arched tavern doors & warm side windows
        d.rounded_rectangle([212, 286, 300, 390], radius=34, fill=(118, 72, 38, 255), outline=(255, 208, 64, 255), width=8)
        for wx in (132, 336):
            d.rounded_rectangle([wx, 252, wx + 44, 326], radius=18, fill=(255, 224, 112, 255), outline=OUTLINE, width=7)
        _draw_sparkle(d, 144, 112, 18, fill=(255, 244, 152, 255))
        _draw_sparkle(d, 368, 116, 18, fill=(176, 244, 255, 255))
    return _compose_pop((68, 384, 444, 456), (256, 222, 218, 150, (92, 214, 255)), paint, sticker_rim=True)


def draw_calamity_lightning() -> Image.Image:
    def paint(_, d):
        # Purple spark cloud + bright yellow bolt badge
        d.ellipse([96, 154, 416, 366], fill=(94, 53, 177, 255), outline=OUTLINE, width=12)
        d.ellipse([156, 98, 356, 272], fill=(126, 87, 194, 255), outline=OUTLINE, width=10)
        bolt = [(276, 146), (196, 276), (256, 276), (228, 388), (326, 246), (264, 246)]
        d.polygon(bolt, fill=(255, 224, 72, 255))
        d.line(bolt + [bolt[0]], fill=OUTLINE, width=9)
    return _compose_pop((86, 360, 426, 438), None, paint, sticker_rim=True)


def main(out_root: Path) -> None:
    sprites_dir = out_root / "sprites"
    sprites_dir.mkdir(parents=True, exist_ok=True)
    fn_map = globals()
    sprites_by_id: dict[str, Image.Image] = {}

    for spec in SPECS:
        img = fn_map[spec.draw_fn_name]()
        img.save(sprites_dir / f"{spec.id}.png", format="PNG")
        sprites_by_id[spec.id] = img

    print(f"Generated {len(SPECS)} sprites in {sprites_dir}")


if __name__ == "__main__":
    main(Path(sys.argv[1]))
