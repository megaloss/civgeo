package nl.yurick.civ.ui

import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import nl.yurick.civ.R

data class FieldGuideEntry(
    val title: String,
    val subtitle: String,
    val spriteRes: Int,
    val lore: String,
    val stats: List<Pair<String, String>>,
    val upgradePath: String? = null,
)

fun fieldGuideForStructure(kind: String, level: Int = 1): FieldGuideEntry {
    val sprite = structureDrawableRes(kind, "active", level)
    return when (kind) {
        "hut" -> FieldGuideEntry(
            title = when {
                level >= 4 -> "Citadel"
                level == 3 -> "Lodge"
                level == 2 -> "Homestead"
                else -> "Settler's Hut"
            },
            subtitle = "Personal Home Anchor • Lv.$level",
            spriteRes = sprite,
            lore = "Your cozy personal sanctuary on the Pijnacker–Delft frontier. Multiple settlers may share a building hex; it can be relocated nearby but never demolished or sold.",
            stats = listOf(
                "Vision Radius" to "k = 5 hexes",
                "Build Reach" to if (level >= 3) "k = 12 hexes" else "k = 8 hexes",
                "Relic Slots" to when { level >= 4 -> "2 Display Slots"; level == 3 -> "1 Display Slot"; else -> "Unlocks at Lv.3" },
                "Buffer Rule" to "No non-Home builds within k <= 1",
            ),
            upgradePath = "Lv.1 Settler's Hut → Lv.2 Homestead → Lv.3 Lodge → Lv.4 Citadel",
        )
        "farm" -> FieldGuideEntry(
            title = when { level >= 3 -> "Greenhouse Complex"; level == 2 -> "Windmill Estate"; else -> "Polder Farm" },
            subtitle = "Agriculture • Farmland Only",
            spriteRes = sprite,
            lore = "Built in the breezy Dutch polders, farms slowly fill a local silo with fresh harvests. Walk up to gather Food and carry it to any active structure to feed the Faction Granary.",
            stats = listOf(
                "Vision / Reach" to if (level >= 2) "k = 2 / k = 5" else "k = 1 / k = 4",
                "Production" to "+2.0 Food/hr (Lv.2: 1.6×, Lv.3: 2.3×)",
                "Silo Cap" to "120 Food (~60h)",
                "Steward Perk" to "+20% harvest yield for Steward",
            ),
            upgradePath = "Lv.1 Polder Farm → Lv.2 Windmill Estate → Lv.3 Greenhouse Complex",
        )
        "workshop" -> FieldGuideEntry(
            title = when { level >= 3 -> "Solar Fab"; level == 2 -> "Steam Factory"; else -> "Timber Lumber Mill" },
            subtitle = "Industry • Passive Output",
            spriteRes = sprite,
            lore = "A humming craft yard turning timber and quarry stone into steady faction supplies. Stockpiles up to 72 hours of Wood and Stone for owners and passing couriers.",
            stats = listOf(
                "Base Output" to "+1.5 Wood & +1.0 Stone / hr",
                "Upgrade Scaling" to "Lv.2: 1.6× • Lv.3: 2.3×",
                "Shared Split" to "25% courier fee / 75% owners (non-owners at ≥50%)",
                "Storage Cap" to "72 hours",
            ),
            upgradePath = "Lv.1 Lumber Mill → Lv.2 Steam Factory → Lv.3 Solar Fab",
        )
        "warehouse" -> FieldGuideEntry(
            title = if (level >= 2) "Grand Depot" else "Warehouse",
            subtitle = "Private Storage • Per-Player Locker",
            spriteRes = sprite,
            lore = "Timber-and-stone depot keeping each settler's surplus Food, Wood, and Stone safe in a private locked vault.",
            stats = listOf(
                "Locker Capacity" to "Lv.1: 600 • Lv.2: 1,200 (Food+Wood+Stone)",
                "Privacy" to "Per-player private locker (teammates cannot withdraw yours)",
                "Science / Coins" to "Uncapped — always carried with you",
                "Demolish Guard" to "Must be completely empty for all players",
            ),
            upgradePath = "Lv.1 Warehouse → Lv.2 Grand Depot (Masonry)",
        )
        "power_plant" -> FieldGuideEntry(
            title = when {
                level >= 4 -> "Starlight Core"
                level == 3 -> "Solar Array & Battery"
                level == 2 -> "Coal Power Station"
                else -> "Wood-Fired Boiler"
            },
            subtitle = "Electricity Grid • Powers Lv.3+ Buildings",
            spriteRes = sprite,
            lore = "Keeps your connected Lv.3+ structures running nearest-first, evolving from smoky boilers to clean Amsterdam solar and starlight.",
            stats = listOf(
                "Lv.1 Wood-Fired Boiler" to "+15⚡ (1 Wood = 1h, 120 hopper)",
                "Lv.2 Coal Power Station" to "+35⚡ (1 Coal = 3h, 120 hopper; Wood fallback)",
                "Lv.3 Solar Array & Battery" to "+60⚡ real Amsterdam day/night + 240⚡·h Battery",
                "Lv.4 Starlight Core" to "+120⚡ 24/7 + 400⚡·h Battery",
            ),
            upgradePath = "Lv.1 Boiler → Lv.2 Coal Station → Lv.3 Solar & Battery → Lv.4 Starlight Core",
        )
        "academy" -> FieldGuideEntry(
            title = when { level >= 3 -> "Research Institute"; level == 2 -> "Grand University"; else -> "Village School & Chapel" },
            subtitle = "Knowledge • Passive Science",
            spriteRes = sprite,
            lore = "Scholars gather under lantern light to chart canals, improve farming, and unlock higher Eras across the Tech Tree.",
            stats = listOf(
                "Base Output" to "+0.8 Science / hr",
                "Upgrade Scaling" to "Lv.2: 1.6× • Lv.3: 2.3×",
                "Storage Cap" to "72 hours",
                "Placement" to "At least 2 hexes from any Home Hut",
            ),
            upgradePath = "Lv.1 Village School → Lv.2 Grand University → Lv.3 Research Institute",
        )
        "harbor" -> FieldGuideEntry(
            title = when { level >= 3 -> "Hydro Grid"; level == 2 -> "Canal Lock & Tollhouse"; else -> "Canal Pier" },
            subtitle = "Waterway Trade • Adjacent to Major Water",
            spriteRes = sprite,
            lore = "Timber docks hugging wide canals and ponds, welcoming barges carrying fresh fish and shiny trade Coins.",
            stats = listOf(
                "Base Output" to "+1.2 Food & +0.4 Coins / hr",
                "Upgrade Scaling" to "Lv.2: 1.6× • Lv.3: 2.3×",
                "Storage Cap" to "72 hours",
                "Requirement" to "Adjacent (k <= 1) to a major water hex",
            ),
            upgradePath = "Lv.1 Canal Pier → Lv.2 Canal Lock → Lv.3 Hydro Grid",
        )
        "market" -> FieldGuideEntry(
            title = when { level >= 3 -> "World Exchange"; level == 2 -> "Guild Exchange"; else -> "Village Market" },
            subtitle = "Commerce • Near Shops",
            spriteRes = sprite,
            lore = "Bustling lantern-lit stalls where settlers trade resources (and ancient ruin Relics!) for Coins, or barter with the Town Vendor.",
            stats = listOf(
                "Placement" to "k <= 2 from a shop, k > 3 from other Markets",
                "P2P Trade Tax" to "10% routed to Steward till",
                "Granary Bonus" to "Accepts Food deposits within k <= 1",
                "Listing TTL" to "72h escrow (auto-refund on expiry)",
            ),
            upgradePath = "Lv.1 Market → Lv.2 Guild Exchange → Lv.3 World Exchange",
        )
        "tavern" -> FieldGuideEntry(
            title = when { level >= 3 -> "Wayfarer's Guildhall"; level == 2 -> "Grand Tavern"; else -> "Roadside Inn" },
            subtitle = "Hospitality • Public Paths (k > 3 from Homes)",
            spriteRes = sprite,
            lore = "A warm lantern-lit inn on busy walking trails. Teammates who stroll past enjoy a quick rest bonus while the Steward collects hospitality Coins.",
            stats = listOf(
                "Steward Income" to "Lv.1: +4c • Lv.2: +7c • Lv.3: +10c (30c/day cap)",
                "Walker Bonus" to "+1 Coin & +2 Era Score (once per 24h)",
                "Placement" to "Public path, k > 3 from Homes & other Inns",
                "Housing Pop" to "Lv.1: +2 • Lv.2: +4 • Lv.3: +6",
            ),
            upgradePath = "Lv.1 Roadside Inn → Lv.2 Grand Tavern → Lv.3 Wayfarer's Guildhall",
        )
        "watchtower" -> FieldGuideEntry(
            title = when { level >= 3 -> "Radar Tower"; level == 2 -> "Stone Keep"; else -> "Watchtower" },
            subtitle = "Frontier • Vision & Reach",
            spriteRes = sprite,
            lore = "Tall timber lookouts pushing back the mist across neighborhoods and charting new sectors when completed on the Frontier rim.",
            stats = listOf(
                "Vision / Reach" to "Lv.1: k=2 / k=8 • Lv.2: k=3 / k=10",
                "Frontier Trigger" to "+50 Era & expands map sector",
                "Population" to "Active vision hexes add Citizens",
                "Cost" to "30 Wood, 15 Stone",
            ),
            upgradePath = "Lv.1 Watchtower → Lv.2 Stone Keep → Lv.3 Radar Tower",
        )
        "outpost" -> FieldGuideEntry(
            title = when { level >= 3 -> "Rail Station"; level == 2 -> "Walled Burgh"; else -> "Outpost" },
            subtitle = "Regional Hub • Granary Expansion",
            spriteRes = sprite,
            lore = "A fortified waypoint connecting distant districts and expanding the faction's shared Granary cellar.",
            stats = listOf(
                "Vision / Reach" to "Lv.1: k=3 / k=12 • Lv.2: k=4 / k=15",
                "Granary Cap" to "+150 Food capacity",
                "Frontier Trigger" to "+50 Era & expands map sector",
                "Festivals" to "Can host 24h Harvest Festivals",
            ),
            upgradePath = "Lv.1 Outpost → Lv.2 Walled Burgh → Lv.3 Rail Station",
        )
        else -> FieldGuideEntry(
            title = when { level >= 3 -> "Horizon Spire"; level == 2 -> "Civic Cathedral"; else -> "Town Monument" },
            subtitle = "Civic Landmark • Territory Anchor",
            spriteRes = sprite,
            lore = "A grand stone monument inspiring the whole faction with vast build reach and expanded Granary storage.",
            stats = listOf(
                "Build Reach" to "Lv.1: k=25 • Lv.2: k=28 • Lv.3: k=32",
                "Granary Cap" to "+250 Food capacity",
                "Festivals" to "Can host 24h Harvest Festivals",
            ),
            upgradePath = "Lv.1 Monument → Lv.2 Civic Cathedral → Lv.3 Horizon Spire",
        )
    }
}

fun fieldGuideForResourceNode(node: String): FieldGuideEntry = when (node) {
    "tree_oak" -> FieldGuideEntry("Oak Grove", "Wood Node", R.drawable.res_tree_oak, "Sturdy neighborhood oaks offering sturdy timber and the occasional acorn harvest.", listOf("Yield" to "5 Wood, 1 Food", "Cooldown" to "6 hours"))
    "tree_pine" -> FieldGuideEntry("Pine Stand", "Wood Node", R.drawable.res_tree_pine, "Tall evergreens prized for watchtower beams and canal piers.", listOf("Yield" to "6 Wood", "Cooldown" to "6 hours"))
    "rock_boulder" -> FieldGuideEntry("Limestone Boulder", "Stone Node", R.drawable.res_rock_boulder, "Weathered field stones ready to chip for masonry foundations.", listOf("Yield" to "5 Stone", "Cooldown" to "6 hours"))
    "rock_quarry" -> FieldGuideEntry("Old Stone Quarry", "Stone Node", R.drawable.res_rock_quarry, "Stepped limestone ledges rich with solid building blocks.", listOf("Yield" to "6 Stone", "Cooldown" to "6 hours"))
    "food_wheat" -> FieldGuideEntry("Golden Wheat", "Food Node", R.drawable.res_food_wheat, "Ripe polder grain bundled neatly for the Granary.", listOf("Yield" to "6 Food", "Cooldown" to "6 hours"))
    "food_cow" -> FieldGuideEntry("Polder Dairy", "Food Node", R.drawable.res_food_cow, "Cheerful meadow cows providing rich milk and cheese.", listOf("Yield" to "6 Food", "Cooldown" to "6 hours"))
    "food_berries" -> FieldGuideEntry("Wild Berry Patch", "Food Node", R.drawable.res_food_berries, "Sweet hedgerow berries growing along park trails.", listOf("Yield" to "5 Food", "Cooldown" to "6 hours"))
    "food_fish" -> FieldGuideEntry("Canal Fishing Spot", "Luck Fishing Node", R.drawable.res_food_fish, "Cast a line from the bank! Catch anything from an old soggy boot to a shimmering Golden Koi jackpot.", listOf("Possible Catch" to "Perch, Pike, Driftwood, Golden Koi", "Cooldown" to "6 hours"))
    "civic_study" -> FieldGuideEntry("Civic Study Spot", "Science Node", R.drawable.res_science_study, "Real libraries, schools, and historic churches where curious minds gather Science.", listOf("Yield" to "4 Science", "Cooldown" to "6 hours"))
    else -> FieldGuideEntry("Resource Node", "Gatherable Spot", R.drawable.res_harvest_ready, "Walk within k <= 1 to harvest.", listOf("Cooldown" to "6 hours"))
}

fun fieldGuideForFinding(kind: String, title: String, spriteKey: String? = null): FieldGuideEntry {
    val sprite = if (!spriteKey.isNullOrBlank()) {
        RelicCatalog.entryFor(spriteKey)?.drawableRes ?: R.drawable.relic_ancient_ruin_pedestal
    } else {
        when (kind) {
            "rare_relic" -> R.drawable.relic_golden_crown_pin
            "ancient_ruin" -> R.drawable.relic_ancient_ruin_pedestal
            else -> R.drawable.relic_treasure_chest
        }
    }
    return when (kind) {
        "rare_relic" -> FieldGuideEntry(
            title = title,
            subtitle = "Rare Relic • Exclusive First Discovery",
            spriteRes = sprite,
            lore = "A one-of-a-kind heirloom hidden at a real landmark. Claiming it crowns you First Discoverer with a permanent map plaque and bonus Coins.",
            stats = listOf(
                "Claim Mode" to "Exclusive (first finder wins)",
                "Role" to "Home Lv.4 upgrade & powerful display buff",
                "Reach" to "k <= 1 verified GPS",
            ),
        )
        "ancient_ruin" -> FieldGuideEntry(
            title = title,
            subtitle = "Ancient Ruin • Per-Player Relic",
            spriteRes = sprite,
            lore = "Echoes of older towns tucked into parks and historic corners. Every settler may unearth their own Relic here.",
            stats = listOf(
                "Claim Mode" to "Per-player",
                "Role" to "Home Hut upgrades, display slots & P2P trade",
                "Reach" to "k <= 1 verified GPS",
            ),
        )
        else -> FieldGuideEntry(
            title = title,
            subtitle = "Treasure Chest • Resource Cache",
            spriteRes = sprite,
            lore = "A tidy wooden supply chest left along public paths with useful building goods for your pack.",
            stats = listOf(
                "Claim Mode" to "Per-player",
                "Reach" to "k <= 1 verified GPS",
            ),
        )
    }
}

@Composable
fun FieldGuideDialog(
    entry: FieldGuideEntry,
    onDismiss: () -> Unit,
) {
    AlertDialog(
        onDismissRequest = onDismiss,
        containerColor = Color(0xFFFFF8E8),
        title = {
            Column(
                horizontalAlignment = Alignment.CenterHorizontally,
                modifier = Modifier.fillMaxWidth(),
            ) {
                Image(
                    painter = painterResource(entry.spriteRes),
                    contentDescription = entry.title,
                    modifier = Modifier.size(96.dp),
                )
                Text(
                    text = entry.title,
                    style = MaterialTheme.typography.titleLarge,
                    fontWeight = FontWeight.Bold,
                    color = Color(0xFF3E2A1A),
                )
                Text(
                    text = entry.subtitle,
                    style = MaterialTheme.typography.labelMedium,
                    color = Color(0xFF7B5E3B),
                )
            }
        },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text(
                    text = entry.lore,
                    style = MaterialTheme.typography.bodyMedium,
                    color = Color(0xFF3E2A1A),
                )
                HorizontalDivider(color = Color(0xFFD4A359).copy(alpha = 0.5f))
                for ((label, value) in entry.stats) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                    ) {
                        Text(
                            text = label,
                            style = MaterialTheme.typography.labelMedium,
                            color = Color(0xFF6B5335),
                        )
                        Text(
                            text = value,
                            style = MaterialTheme.typography.labelMedium,
                            fontWeight = FontWeight.Bold,
                            color = Color(0xFF3E2A1A),
                            modifier = Modifier.padding(start = 12.dp),
                        )
                    }
                }
                entry.upgradePath?.let { path ->
                    HorizontalDivider(color = Color(0xFFD4A359).copy(alpha = 0.5f))
                    Text(
                        text = path,
                        style = MaterialTheme.typography.labelSmall,
                        color = Color(0xFF5D4037),
                    )
                }
            }
        },
        confirmButton = {
            TextButton(onClick = onDismiss) {
                Text("Got it", fontWeight = FontWeight.Bold)
            }
        },
    )
}
