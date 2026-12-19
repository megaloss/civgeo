package nl.yurick.civ.ui

import nl.yurick.civ.R

data class RelicCatalogEntry(
    val spriteKey: String,
    val displayName: String,
    val drawableRes: Int,
)

object RelicCatalog {
    val entries: List<RelicCatalogEntry> = listOf(
        RelicCatalogEntry("relic_amber_pendant_necklace", "Amber Pendant Necklace", R.drawable.relic_amber_pendant_necklace),
        RelicCatalogEntry("relic_ancient_hourglass", "Ancient Hourglass", R.drawable.relic_ancient_hourglass),
        RelicCatalogEntry("relic_bronze_bell", "Bronze Bell", R.drawable.relic_bronze_bell),
        RelicCatalogEntry("relic_bronze_skeleton_key", "Bronze Skeleton Key", R.drawable.relic_bronze_skeleton_key),
        RelicCatalogEntry("relic_bronze_spyglass", "Bronze Spyglass", R.drawable.relic_bronze_spyglass),
        RelicCatalogEntry("relic_canal_compass", "Canal Compass", R.drawable.relic_canal_compass),
        RelicCatalogEntry("relic_cartographers_astrolabe", "Cartographer's Astrolabe", R.drawable.relic_cartographers_astrolabe),
        RelicCatalogEntry("relic_carved_oak_shield", "Carved Oak Shield", R.drawable.relic_carved_oak_shield),
        RelicCatalogEntry("relic_copper_kettle", "Copper Kettle", R.drawable.relic_copper_kettle),
        RelicCatalogEntry("relic_cyan_crystal_prism", "Cyan Crystal Prism", R.drawable.relic_cyan_crystal_prism),
        RelicCatalogEntry("relic_delft_blue_vase", "Delft Blue Vase", R.drawable.relic_delft_blue_vase),
        RelicCatalogEntry("relic_emerald_signet_ring", "Emerald Signet Ring", R.drawable.relic_emerald_signet_ring),
        RelicCatalogEntry("relic_golden_compass", "Golden Compass", R.drawable.relic_golden_compass),
        RelicCatalogEntry("relic_golden_river_chalice", "Golden River Chalice", R.drawable.relic_golden_river_chalice),
        RelicCatalogEntry("relic_golden_sickle", "Golden Sickle", R.drawable.relic_golden_sickle),
        RelicCatalogEntry("relic_golden_tulip", "Golden Tulip", R.drawable.relic_golden_tulip),
        RelicCatalogEntry("relic_iron_gauntlet", "Iron Gauntlet", R.drawable.relic_iron_gauntlet),
        RelicCatalogEntry("relic_leather_grimoire", "Leather Grimoire", R.drawable.relic_leather_grimoire),
        RelicCatalogEntry("relic_monk_rosary", "Monk Rosary", R.drawable.relic_monk_rosary),
        RelicCatalogEntry("relic_mossy_stone_sundial", "Mossy Stone Sundial", R.drawable.relic_mossy_stone_sundial),
        RelicCatalogEntry("relic_obsidian_arrowhead", "Obsidian Arrowhead", R.drawable.relic_obsidian_arrowhead),
        RelicCatalogEntry("relic_pewter_tankard", "Pewter Tankard", R.drawable.relic_pewter_tankard),
        RelicCatalogEntry("relic_polder_plowshare", "Polder Plowshare", R.drawable.relic_polder_plowshare),
        RelicCatalogEntry("relic_polder_windmill_crest", "Polder Windmill Crest", R.drawable.relic_polder_windmill_crest),
        RelicCatalogEntry("relic_quill_and_inkwell", "Quill and Inkwell", R.drawable.relic_quill_and_inkwell),
        RelicCatalogEntry("relic_scholars_ancient_scroll", "Scholar's Ancient Scroll", R.drawable.relic_scholars_ancient_scroll),
        RelicCatalogEntry("relic_scout_cloak", "Scout Cloak", R.drawable.relic_scout_cloak),
        RelicCatalogEntry("relic_silver_wayfarer_lantern", "Silver Wayfarer Lantern", R.drawable.relic_silver_wayfarer_lantern),
        RelicCatalogEntry("relic_viking_horn", "Viking Horn", R.drawable.relic_viking_horn),
        RelicCatalogEntry("relic_wind_vane", "Wind Vane", R.drawable.relic_wind_vane),
        RelicCatalogEntry("relic_winged_boots", "Winged Boots", R.drawable.relic_winged_boots),
    )

    private val byKey: Map<String, RelicCatalogEntry> = entries.associateBy { it.spriteKey }

    fun entryFor(spriteKey: String?): RelicCatalogEntry? = byKey[spriteKey]
}

fun drawableForSpriteKey(spriteKey: String?): Int = when (spriteKey) {
    "relic_treasure_chest" -> R.drawable.relic_treasure_chest
    "relic_ancient_ruin_pedestal", "relic_02_ancient_ruin" -> R.drawable.relic_ancient_ruin_pedestal
    "relic_golden_crown_pin" -> R.drawable.relic_golden_crown_pin
    else -> RelicCatalog.entryFor(spriteKey)?.drawableRes ?: R.drawable.relic_ancient_ruin_pedestal
}
