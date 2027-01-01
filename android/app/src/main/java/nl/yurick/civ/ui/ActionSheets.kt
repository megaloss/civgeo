package nl.yurick.civ.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Info
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import nl.yurick.civ.R
import nl.yurick.civ.data.FactionEconomyDto
import nl.yurick.civ.data.FindingDto
import nl.yurick.civ.data.HexDto
import nl.yurick.civ.data.HomeTierInfoDto
import nl.yurick.civ.data.MarketDetailsResponse
import nl.yurick.civ.data.PlayerProfile
import nl.yurick.civ.data.RelicItemDto
import nl.yurick.civ.data.Resources
import nl.yurick.civ.data.SlottedRelicDto
import nl.yurick.civ.data.StructureBlueprints
import nl.yurick.civ.data.StructureDto
import nl.yurick.civ.data.StructureShareDto
import nl.yurick.civ.data.TerritoryDto
import nl.yurick.civ.data.estimatePassiveOutput
import nl.yurick.civ.data.physicalTotal
import nl.yurick.civ.data.resolvedBackpackCap
import nl.yurick.civ.data.resolvedBackpackUsed
import nl.yurick.civ.data.structureLevelMultiplier
import kotlin.math.ceil

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ActionSheetHost(
    sheet: SelectedSheet?,
    player: PlayerProfile?,
    inRangeH3: Set<String>,
    homePlaceH3: Set<String>,
    structuresOnHex: Map<String, StructureDto>,
    hexesById: Map<String, HexDto> = emptyMap(),
    territory: TerritoryDto,
    factionEconomy: FactionEconomyDto?,
    availableRelics: List<RelicItemDto>,
    slottedRelics: List<SlottedRelicDto>,
    homeTier: HomeTierInfoDto?,
    marketDetails: MarketDetailsResponse?,
    isMarketLoading: Boolean,
    marketError: String?,
    previewBuildKind: String?,
    isBusy: Boolean,
    onDismiss: () -> Unit,
    onPreviewBuildKind: (String?) -> Unit,
    onClaimFinding: (String) -> Unit,
    onClaimWandering: (String) -> Unit,
    onResolveStorm: (String) -> Unit,
    onHarvestHex: (String) -> Unit,
    onPlaceHome: (h3Index: String) -> Unit,
    onCreateStructure: (h3Index: String, kind: String) -> Unit,
    onContributeStructure: (String, Resources?) -> Unit,
    onContributeUpgrade: (String, Resources, Int) -> Unit = { _, _, _ -> },
    onCancelUpgrade: (String) -> Unit = {},
    onSelectStructure: (String) -> Unit,
    onHarvestFarm: (String) -> Unit,
    onDepositFood: (String, Int) -> Unit,
    onUpgradeHome: () -> Unit,
    onSlotRelic: (slotIndex: Int, findingClaimId: String) -> Unit,
    onCancelBlueprint: (String) -> Unit,
    onDemolishStructure: (String) -> Unit,
    onPutForSale: (String) -> Unit,
    onCancelSale: (String) -> Unit,
    onBuyStructure: (String) -> Unit,
    onStartRelocate: (String) -> Unit,
    onRefreshMarket: (String) -> Unit,
    onCreateMarketListing: (structureId: String, resource: String, qty: Int, priceCoins: Int) -> Unit,
    onBuyMarketListing: (structureId: String, listingId: Long) -> Unit,
    onCancelMarketListing: (structureId: String, listingId: Long) -> Unit,
    onCollectMarketTax: (structureId: String) -> Unit,
    onNpcSell: (structureId: String, resource: String, batches: Int) -> Unit,
    onNpcBuy: (structureId: String, resource: String, batches: Int) -> Unit,
    onBuyMarketBoost: (structureId: String, boostKind: String) -> Unit = { _, _ -> },
    onClaimMarketSpecial: (structureId: String, offerId: String) -> Unit = { _, _ -> },
    onCreateBuyOrder: (structureId: String, resource: String, qty: Int, priceCoins: Int) -> Unit = { _, _, _, _ -> },
    onFulfillBuyOrder: (structureId: String, orderId: Long) -> Unit = { _, _ -> },
    onCancelBuyOrder: (structureId: String, orderId: Long) -> Unit = { _, _ -> },
    onOpenTechTree: () -> Unit = {},
    onUpgradeStructure: (String) -> Unit = {},
    onCollectStructure: (String) -> Unit = {},
    onDepositWarehouse: (String, Resources) -> Unit = { _, _ -> },
    onWithdrawWarehouse: (String, Resources) -> Unit = { _, _ -> },
    onRefuelPowerPlant: (String, Int, Int) -> Unit = { _, _, _ -> },
    bannerMessage: String? = null,
) {
    if (sheet == null) return

    ModalBottomSheet(onDismissRequest = onDismiss) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 20.dp, vertical = 12.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            if (!bannerMessage.isNullOrBlank()) {
                Surface(
                    color = MaterialTheme.colorScheme.secondaryContainer,
                    shape = MaterialTheme.shapes.small,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Text(
                        text = bannerMessage,
                        style = MaterialTheme.typography.bodySmall,
                        fontWeight = FontWeight.SemiBold,
                        color = MaterialTheme.colorScheme.onSecondaryContainer,
                        modifier = Modifier.padding(horizontal = 12.dp, vertical = 8.dp),
                    )
                }
            }
            when (sheet) {
                is SelectedSheet.Finding -> FindingSheetContent(
                    finding = sheet.finding,
                    isInRange = sheet.finding.h3Index in inRangeH3,
                    isBusy = isBusy,
                    onClaim = { onClaimFinding(sheet.finding.id) },
                )
                is SelectedSheet.Wandering -> {
                    val spawn = sheet.spawn
                    val inRange = spawn.h3Index in inRangeH3
                    val minsLeft = spawn.remainingMinutes()
                    Text(spawn.title, style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.Bold)
                    Text(
                        text = if (minsLeft > 0) "Timed Event • Leaves in ${minsLeft / 60}h ${minsLeft % 60}m" else "Timed Event",
                        style = MaterialTheme.typography.labelMedium,
                        color = MaterialTheme.colorScheme.secondary,
                    )
                    ResourceIconRow(label = "Resources:", resources = spawn.rewardResources)
                    Text(
                        text = "Bonus: +${spawn.rewardCoins} Coins • +${spawn.rewardEra} Era Score",
                        style = MaterialTheme.typography.bodySmall,
                        fontWeight = FontWeight.SemiBold,
                    )
                    Button(
                        onClick = { onClaimWandering(spawn.id) },
                        enabled = !isBusy && inRange,
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Text(if (inRange) "Claim Event" else "Move closer (k <= 1) to claim")
                    }
                }
                is SelectedSheet.Storm -> {
                    val storm = sheet.storm
                    val inRange = storm.h3Index in inRangeH3
                    val hrsLeft = storm.remainingHours()
                    Text(storm.title, style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.Bold)
                    Text(
                        text = "PvE Polder Storm • Expires in ${hrsLeft}h",
                        style = MaterialTheme.typography.labelMedium,
                        color = MaterialTheme.colorScheme.error,
                    )
                    Text(
                        text = "Hero Reward: +${storm.rewardCoins} Coins • +${storm.rewardEra} Era • +${storm.stewardBonusFood} Stewardship equity",
                        style = MaterialTheme.typography.bodySmall,
                        fontWeight = FontWeight.SemiBold,
                    )
                    Button(
                        onClick = { onResolveStorm(storm.id) },
                        enabled = !isBusy && inRange,
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Text(if (inRange) "Repair & Clear Storm" else "Walk closer (k <= 1) to clear storm")
                    }
                }
                is SelectedSheet.Structure -> StructureSheetContent(
                    structure = sheet.structure,
                    player = player,
                    territory = territory,
                    factionEconomy = factionEconomy,
                    availableRelics = availableRelics,
                    slottedRelics = slottedRelics,
                    homeTier = homeTier,
                    marketDetails = marketDetails,
                    isMarketLoading = isMarketLoading,
                    marketError = marketError,
                    isInRange = sheet.structure.h3Index in inRangeH3,
                    isBusy = isBusy,
                    onContribute = { offer -> onContributeStructure(sheet.structure.id, offer) },
                    onContributeUpgrade = { res, coins -> onContributeUpgrade(sheet.structure.id, res, coins) },
                    onCancelUpgrade = { onCancelUpgrade(sheet.structure.id) },
                    onResolveCalamity = { stormId -> onResolveStorm(stormId) },
                    onHarvestFarm = { onHarvestFarm(sheet.structure.id) },
                    onDepositFood = { amt -> onDepositFood(sheet.structure.id, amt) },
                    onUpgradeHome = onUpgradeHome,
                    onSlotRelic = onSlotRelic,
                    onCancelBlueprint = { onCancelBlueprint(sheet.structure.id) },
                    onDemolishStructure = { onDemolishStructure(sheet.structure.id) },
                    onPutForSale = { onPutForSale(sheet.structure.id) },
                    onCancelSale = { onCancelSale(sheet.structure.id) },
                    onBuyStructure = { onBuyStructure(sheet.structure.id) },
                    onStartRelocate = { onStartRelocate(sheet.structure.id) },
                    onRefreshMarket = onRefreshMarket,
                    onCreateMarketListing = onCreateMarketListing,
                    onBuyMarketListing = onBuyMarketListing,
                    onCancelMarketListing = onCancelMarketListing,
                    onCollectMarketTax = onCollectMarketTax,
                    onNpcSell = onNpcSell,
                    onNpcBuy = onNpcBuy,
                    onBuyMarketBoost = onBuyMarketBoost,
                    onClaimMarketSpecial = onClaimMarketSpecial,
                    onCreateBuyOrder = onCreateBuyOrder,
                    onFulfillBuyOrder = onFulfillBuyOrder,
                    onCancelBuyOrder = onCancelBuyOrder,
                    onOpenTechTree = onOpenTechTree,
                    onUpgradeStructure = { onUpgradeStructure(sheet.structure.id) },
                    onCollectStructure = { onCollectStructure(sheet.structure.id) },
                    onDepositWarehouse = { amt -> onDepositWarehouse(sheet.structure.id, amt) },
                    onWithdrawWarehouse = { amt -> onWithdrawWarehouse(sheet.structure.id, amt) },
                    onRefuelPowerPlant = { w, c -> onRefuelPowerPlant(sheet.structure.id, w, c) },
                )
                is SelectedSheet.Hex -> HexSheetContent(
                    hex = sheet.hex,
                    player = player,
                    territory = territory,
                    previewBuildKind = previewBuildKind,
                    isInRange = sheet.hex.h3Index in inRangeH3,
                    hasVerifiedLocation = inRangeH3.isNotEmpty(),
                    isInHomePlaceRange = sheet.hex.h3Index in homePlaceH3 || sheet.hex.h3Index in inRangeH3,
                    isNearAnyHome = sheet.hex.center?.let { ctr ->
                        structuresOnHex.values.any { st ->
                            st.kind == "hut" && (
                                st.h3Index == sheet.hex.h3Index ||
                                    (hexesById[st.h3Index]?.center?.let { hc ->
                                        approxMeters(ctr.lat, ctr.lon, hc.lat, hc.lon) <= 160.0
                                    } == true)
                                )
                        }
                    } == true,
                    structuresOnThisHex = structuresOnHex.values.filter { it.h3Index == sheet.hex.h3Index },
                    isBusy = isBusy,
                    onHarvest = { onHarvestHex(sheet.hex.h3Index) },
                    onPreviewBuildKind = onPreviewBuildKind,
                    onPlaceHome = { onPlaceHome(sheet.hex.h3Index) },
                    onBuild = { kind -> onCreateStructure(sheet.hex.h3Index, kind) },
                    onOpenStructure = onSelectStructure,
                    onOpenTechTree = onOpenTechTree,
                )
            }
            Spacer(modifier = Modifier.height(12.dp))
        }
    }
}

@Composable
private fun FindingSheetContent(
    finding: FindingDto,
    isInRange: Boolean,
    isBusy: Boolean,
    onClaim: () -> Unit,
) {
    val haptic = LocalHapticFeedback.current
    var showGuide by remember(finding.id) { mutableStateOf(false) }
    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Image(
            painter = painterResource(findingDrawableRes(finding.kind)),
            contentDescription = finding.title,
            modifier = Modifier.size(48.dp),
        )
        Column(modifier = Modifier.weight(1f)) {
            Text(
                text = finding.title,
                style = MaterialTheme.typography.titleLarge,
                fontWeight = FontWeight.Bold,
            )
            val modeLabel = if (finding.claimMode == "exclusive") "Exclusive (First-Come)" else "Co-op (Per Player)"
            Text(
                text = "${finding.kind.replace('_', ' ').uppercase()} • $modeLabel",
                style = MaterialTheme.typography.labelMedium,
                color = MaterialTheme.colorScheme.secondary,
            )
        }
        IconButton(onClick = { showGuide = true }) {
            Icon(Icons.Outlined.Info, contentDescription = "Field guide", tint = MaterialTheme.colorScheme.primary)
        }
    }
    if (showGuide) {
        FieldGuideDialog(
            entry = fieldGuideForFinding(finding.kind, finding.title, finding.spriteKey),
            onDismiss = { showGuide = false },
        )
    }
    ResourceIconRow(label = "Reward:", resources = finding.reward)
    Button(
        onClick = {
            haptic.performHapticFeedback(HapticFeedbackType.LongPress)
            onClaim()
        },
        enabled = !isBusy && isInRange,
        modifier = Modifier.fillMaxWidth(),
    ) {
        Text(if (isInRange) "Claim Finding (+10 Era)" else "Move closer (k <= 1) to claim")
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun StructureSheetContent(
    structure: StructureDto,
    player: PlayerProfile?,
    territory: TerritoryDto,
    factionEconomy: FactionEconomyDto?,
    availableRelics: List<RelicItemDto>,
    slottedRelics: List<SlottedRelicDto>,
    homeTier: HomeTierInfoDto?,
    marketDetails: MarketDetailsResponse?,
    isMarketLoading: Boolean,
    marketError: String?,
    isInRange: Boolean,
    isBusy: Boolean,
    onContribute: (Resources?) -> Unit,
    onContributeUpgrade: (Resources, Int) -> Unit = { _, _ -> },
    onCancelUpgrade: () -> Unit = {},
    onResolveCalamity: (String) -> Unit = {},
    onHarvestFarm: () -> Unit,
    onDepositFood: (Int) -> Unit,
    onUpgradeHome: () -> Unit,
    onSlotRelic: (slotIndex: Int, findingClaimId: String) -> Unit,
    onCancelBlueprint: () -> Unit,
    onDemolishStructure: () -> Unit,
    onPutForSale: () -> Unit,
    onCancelSale: () -> Unit,
    onBuyStructure: () -> Unit,
    onStartRelocate: () -> Unit,
    onRefreshMarket: (String) -> Unit,
    onCreateMarketListing: (structureId: String, resource: String, qty: Int, priceCoins: Int) -> Unit,
    onBuyMarketListing: (structureId: String, listingId: Long) -> Unit,
    onCancelMarketListing: (structureId: String, listingId: Long) -> Unit,
    onCollectMarketTax: (structureId: String) -> Unit,
    onNpcSell: (structureId: String, resource: String, batches: Int) -> Unit,
    onNpcBuy: (structureId: String, resource: String, batches: Int) -> Unit,
    onBuyMarketBoost: (structureId: String, boostKind: String) -> Unit = { _, _ -> },
    onClaimMarketSpecial: (structureId: String, offerId: String) -> Unit = { _, _ -> },
    onCreateBuyOrder: (structureId: String, resource: String, qty: Int, priceCoins: Int) -> Unit = { _, _, _, _ -> },
    onFulfillBuyOrder: (structureId: String, orderId: Long) -> Unit = { _, _ -> },
    onCancelBuyOrder: (structureId: String, orderId: Long) -> Unit = { _, _ -> },
    onOpenTechTree: () -> Unit = {},
    onUpgradeStructure: () -> Unit = {},
    onCollectStructure: () -> Unit = {},
    onDepositWarehouse: (Resources) -> Unit = {},
    onWithdrawWarehouse: (Resources) -> Unit = {},
    onRefuelPowerPlant: (Int, Int) -> Unit = { _, _ -> },
) {
    val haptic = LocalHapticFeedback.current
    val isOwnHome = structure.kind == "hut" && player != null && structure.builderId == player.id
    val displayName = when (structure.kind) {
        "hut" -> when {
            structure.level >= 4 -> "Citadel (Lv.4)"
            structure.level == 3 -> "Lodge (Lv.3)"
            structure.level == 2 -> "Homestead (Lv.2)"
            else -> "Home Hut (Lv.1)"
        }
        "farm" -> when {
            structure.level >= 3 -> "Greenhouse Complex (Lv.3)"
            structure.level == 2 -> "Windmill Estate (Lv.2)"
            else -> "Polder Farm (Lv.1)"
        }
        "workshop" -> when {
            structure.level >= 3 -> "Solar Fab (Lv.3)"
            structure.level == 2 -> "Steam Factory (Lv.2)"
            else -> "Timber Lumber Mill (Lv.1)"
        }
        "warehouse" -> if (structure.level >= 2) "Grand Depot (Lv.2)" else "Warehouse (Lv.1)"
        "tavern" -> when {
            structure.level >= 3 -> "Wayfarer's Guildhall (Lv.3)"
            structure.level == 2 -> "Grand Tavern (Lv.2)"
            else -> "Roadside Inn (Lv.1)"
        }
        "power_plant" -> when {
            structure.level >= 4 -> "Starlight Core (Lv.4)"
            structure.level == 3 -> "Solar Array & Battery (Lv.3)"
            structure.level == 2 -> "Coal Power Station (Lv.2)"
            else -> "Wood-Fired Boiler (Lv.1)"
        }
        "academy" -> when {
            structure.level >= 3 -> "Research Institute (Lv.3)"
            structure.level == 2 -> "Grand University (Lv.2)"
            else -> "Village School & Chapel (Lv.1)"
        }
        "harbor" -> when {
            structure.level >= 3 -> "Hydro Grid (Lv.3)"
            structure.level == 2 -> "Canal Lock & Tollhouse (Lv.2)"
            else -> "Canal Pier & Dock (Lv.1)"
        }
        "market" -> when {
            structure.level >= 3 -> "World Exchange (Lv.3)"
            structure.level == 2 -> "Guild Exchange (Lv.2)"
            else -> "Market (Lv.1)"
        }
        "watchtower" -> when {
            structure.level >= 3 -> "Radar Tower (Lv.3)"
            structure.level == 2 -> "Stone Keep (Lv.2)"
            else -> "Watchtower (Lv.1)"
        }
        "outpost" -> when {
            structure.level >= 3 -> "Rail Station (Lv.3)"
            structure.level == 2 -> "Walled Burgh (Lv.2)"
            else -> "Outpost (Lv.1)"
        }
        "monument" -> when {
            structure.level >= 3 -> "Horizon Spire (Lv.3)"
            structure.level == 2 -> "Civic Cathedral (Lv.2)"
            else -> "Monument (Lv.1)"
        }
        else -> structure.kind.replaceFirstChar { it.uppercase() }
    }
    var showGuide by remember(structure.id) { mutableStateOf(false) }
    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Image(
            painter = painterResource(structureDrawableRes(structure.kind, structure.status, structure.level)),
            contentDescription = displayName,
            modifier = Modifier.size(56.dp),
        )
        Column(modifier = Modifier.weight(1f)) {
            Text(
                text = displayName,
                style = MaterialTheme.typography.titleLarge,
                fontWeight = FontWeight.Bold,
            )
            Text(
                text = "${structure.status.replace('_', ' ').replaceFirstChar { it.uppercase() }} • Vision ${structure.visionRadius} • Build ${structure.buildRadius}",
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.78f),
            )
            if (structure.status == "active") {
                val connectionLabel = when {
                    structure.kind == "hut" && structure.level >= 4 ->
                        "5-hex vision, ${structure.buildRadius}-hex reach & Wayfarer's Beacon"
                    structure.kind == "hut" && structure.level == 3 ->
                        "5-hex vision, ${structure.buildRadius}-hex reach & Relic Slot #1"
                    structure.kind == "hut" && structure.level == 2 ->
                        "+25% Neighborhood Stride & Remote Logistics (${structure.buildRadius}-hex)"
                    structure.kind == "hut" ->
                        "Home anchor • Grants 5-hex vision & ${structure.buildRadius}-hex territory"
                    structure.connected -> "Connected to Home • Territory & vision perks active"
                    else -> "Orphaned • Reconnect to Home to restore perks"
                }
                Text(
                    text = connectionLabel,
                    style = MaterialTheme.typography.labelMedium,
                    color = if (structure.connected) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.error,
                )
            }
        }
        IconButton(onClick = { showGuide = true }) {
            Icon(Icons.Outlined.Info, contentDescription = "Field guide", tint = MaterialTheme.colorScheme.primary)
        }
    }
    if (showGuide) {
        FieldGuideDialog(
            entry = fieldGuideForStructure(structure.kind, structure.level),
            onDismiss = { showGuide = false },
        )
    }

    ResourceIconRow(label = "Cost:", resources = structure.cost)
    if (!structure.activeCalamityId.isNullOrBlank() && !structure.activeCalamityTitle.isNullOrBlank()) {
        val calId = structure.activeCalamityId
        val calTitle = structure.activeCalamityTitle
        Card(
            colors = CardDefaults.cardColors(containerColor = Color(0xFFF3E5F5)),
            border = BorderStroke(1.5.dp, Color(0xFF7B1FA2)),
            modifier = Modifier.fillMaxWidth(),
        ) {
            Column(modifier = Modifier.padding(10.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    val calRes = when (structure.activeCalamityKind) {
                        "lice_outbreak" -> R.drawable.calamity_lice
                        "ink_gremlins" -> R.drawable.calamity_gremlins
                        "locust_swarm" -> R.drawable.calamity_locusts
                        "cabbage_gnomes" -> R.drawable.calamity_gnomes
                        "beaver_dam" -> R.drawable.calamity_beaver
                        "gale_sails" -> R.drawable.calamity_gale
                        "duck_blockade" -> R.drawable.calamity_ducks
                        "driftwood_jam" -> R.drawable.calamity_driftwood
                        else -> R.drawable.calamity_storm
                    }
                    Image(
                        painter = painterResource(calRes),
                        contentDescription = calTitle,
                        modifier = Modifier.size(40.dp),
                    )
                    Text(
                        text = "Calamity: $calTitle",
                        style = MaterialTheme.typography.titleSmall,
                        fontWeight = FontWeight.Bold,
                        color = Color(0xFF4A148C),
                    )
                }
                Text(
                    text = "Production paused until fixed! Any teammate can help for free (+15 Coins, +15 Era).",
                    style = MaterialTheme.typography.bodySmall,
                    color = Color(0xFF4A148C),
                )
                Button(
                    onClick = {
                        haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                        onResolveCalamity(calId)
                    },
                    enabled = !isBusy && isInRange,
                    colors = ButtonDefaults.buttonColors(containerColor = Color(0xFF6A1B9A)),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Text(if (isInRange) "Fix Calamity (Free → +15c, +15 Era)" else "Walk closer (k <= 1) to fix")
                }
            }
        }
    }
    if (structure.status == "under_construction") {
        val totalCost = (structure.cost.food + structure.cost.wood + structure.cost.stone + structure.cost.science).coerceAtLeast(1)
        val totalProg = (structure.progress.food + structure.progress.wood + structure.progress.stone + structure.progress.science).coerceIn(0, totalCost)
        val pct = (totalProg * 100) / totalCost
        Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Text("Build Progress", style = MaterialTheme.typography.labelMedium, fontWeight = FontWeight.SemiBold)
                Text("$pct%", style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.primary, fontWeight = FontWeight.Bold)
            }
            LinearProgressIndicator(
                progress = { (totalProg.toFloat() / totalCost.toFloat()).coerceIn(0f, 1f) },
                modifier = Modifier.fillMaxWidth(),
            )
            ResourceIconRow(label = "Built:", resources = structure.progress)
        }
    }

    // Stewardship Plaque & Contribution Shares Breakdown
    Card(
        colors = CardDefaults.cardColors(
            containerColor = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.55f),
        ),
        modifier = Modifier.fillMaxWidth(),
    ) {
        Column(
            modifier = Modifier.padding(10.dp),
            verticalArrangement = Arrangement.spacedBy(3.dp),
        ) {
            val stewardText = if (!structure.stewardUsername.isNullOrBlank()) {
                "Steward: ${structure.stewardUsername} (Score ${String.format("%.1f", structure.stewardScore)})"
            } else {
                "Steward: None yet"
            }
            Text(
                text = stewardText,
                style = MaterialTheme.typography.titleSmall,
                fontWeight = FontWeight.Bold,
            )
            if (structure.myShareScore > 0.0) {
                Text(
                    text = "Your equity: ${String.format("%.0f", structure.mySharePercent)}% (Score ${String.format("%.1f", structure.myShareScore)})",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.primary,
                    fontWeight = FontWeight.SemiBold,
                )
            }
            if (structure.status == "active") {
                Text(
                    text = if (structure.connected) {
                        "Steward Perks: +20% Harvest Yield • 50% Local Citizen Science"
                    } else {
                        "Steward Perks suspended while orphaned — reconnect to Home"
                    },
                    style = MaterialTheme.typography.labelSmall,
                    color = if (structure.connected) {
                        MaterialTheme.colorScheme.onSurface.copy(alpha = 0.78f)
                    } else {
                        MaterialTheme.colorScheme.error
                    },
                )
            }
            for (c in structure.contributors.take(3)) {
                val granaryPart = if (c.granaryFoodFed > 0) " + ${c.granaryFoodFed}G" else ""
                Text(
                    text = "• ${c.username}: ${String.format("%.0f", c.sharePercent)}% (${c.wood}W/${c.stone}S/${c.food}F$granaryPart)",
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.75f),
                )
            }
        }
    }

    if (structure.kind == "farm" && structure.status == "active") {
        val cap = structure.foodCap.coerceAtLeast(120)
        val available = structure.storedFood.toInt().coerceIn(0, cap)
        val rate = if (structure.foodPerHour > 0.0) structure.foodPerHour else 2.0
        HorizontalDivider(modifier = Modifier.padding(vertical = 2.dp))
        Text(
            text = "Ready: $available / $cap Food (+${String.format("%.1f", rate)}/hr)",
            style = MaterialTheme.typography.titleSmall,
            fontWeight = FontWeight.SemiBold,
        )
        LinearProgressIndicator(
            progress = { (structure.storedFood.toFloat() / cap.toFloat()).coerceIn(0f, 1f) },
            modifier = Modifier.fillMaxWidth(),
        )
        val harvestLabel = when {
            !isInRange -> "Move closer (k <= 1) to harvest silo ($available Food)"
            available < 1 -> "Silo empty — produces 2.0 Food/hr"
            else -> "Harvest Silo (+$available Food)"
        }
        Button(
            onClick = {
                haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                onHarvestFarm()
            },
            enabled = !isBusy && isInRange && available >= 1,
            modifier = Modifier.fillMaxWidth(),
        ) {
            Text(harvestLabel)
        }
    }

    if (structure.status == "active" && structure.kind in setOf("workshop", "academy", "harbor")) {
        val preview = structure.estimatePassiveOutput(viewerPlayerId = player?.id)
        val hasOutput = preview.hasAny
        val mult = nl.yurick.civ.data.structureLevelMultiplier(structure.level)
        val elapsedRounded = kotlin.math.floor(preview.elapsedHours).toInt()
        val hoursLeft = kotlin.math.ceil(preview.hoursUntilCourier).toInt().coerceAtLeast(1)
        val outputSummary = when (structure.kind) {
            "workshop" -> String.format(java.util.Locale.US, "Produces +%.1fW / +%.1fS per hr (72h cap)", 1.5 * mult, 1.0 * mult)
            "academy" -> String.format(java.util.Locale.US, "Produces +%.1f Science per hr (72h cap)", 0.8 * mult)
            else -> String.format(java.util.Locale.US, "Produces +%.1f Food / +%.1f Coins per hr (72h cap)", 1.2 * mult, 0.4 * mult)
        }
        val myCutLine = when {
            !hasOutput -> "Nothing ready yet — check back soon"
            preview.isSoleOwner -> "You receive: ${preview.formatMyPayoutLabel()} (100%)"
            preview.isOwner -> {
                val sharePct = preview.mySharePercent.toInt()
                "You receive: ${preview.formatMyPayoutLabel()} (25% courier + $sharePct% owner)"
            }
            preview.courierUnlocked ->
                "Courier fee: ${preview.formatMyPayoutLabel()} (25%) • 75% delivered to owners"
            else ->
                "Courier unlocks at 50% (${hoursLeft}h left) • 25% fee"
        }
        val collectLabel = when {
            !hasOutput -> "Nothing to collect"
            !preview.isOwner && !preview.courierUnlocked -> "Courier ready at 50% (${hoursLeft}h left)"
            !isInRange -> "Move closer (k <= 1) to collect"
            !preview.isOwner -> "Collect Courier Fee (${preview.formatMyPayoutLabel()})"
            else -> "Collect ${preview.formatMyPayoutLabel()}"
        }
        HorizontalDivider(modifier = Modifier.padding(vertical = 2.dp))
        Card(
            colors = CardDefaults.cardColors(containerColor = Color(0xFFFFF8E8)),
            border = BorderStroke(1.dp, Color(0xFFD4A359)),
            modifier = Modifier.fillMaxWidth(),
        ) {
            Column(modifier = Modifier.padding(10.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                Text(
                    text = if (hasOutput) {
                        "Ready: ${preview.formatLabel()} (${preview.fillPercent}% full • ${elapsedRounded}h/72h)"
                    } else {
                        "Ready: 0 (${preview.fillPercent}% full • ${elapsedRounded}h/72h)"
                    },
                    style = MaterialTheme.typography.titleSmall,
                    fontWeight = FontWeight.Bold,
                )
                LinearProgressIndicator(
                    progress = { (preview.fillPercent / 100f).coerceIn(0f, 1f) },
                    modifier = Modifier.fillMaxWidth(),
                )
                Text(
                    text = myCutLine,
                    style = MaterialTheme.typography.bodySmall,
                    fontWeight = FontWeight.SemiBold,
                    color = if (preview.canCollectNow) Color(0xFF2E7D32) else Color(0xFF6B5A45),
                )
                Text(
                    text = outputSummary,
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.72f),
                )
            }
        }
        Button(
            onClick = {
                haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                onCollectStructure()
            },
            enabled = !isBusy && isInRange && preview.canCollectNow,
            modifier = Modifier.fillMaxWidth(),
        ) {
            Text(collectLabel)
        }
    }

    if (structure.status == "active" && structure.kind == "warehouse" && player != null) {
        val lockerCap = if (structure.warehouseCap > 0) structure.warehouseCap else if (structure.level >= 2) 1200 else 600
        val locker = structure.myStoredResources ?: Resources()
        val lockerTotal = structure.myStoredTotal
        val backpackFree = (player.resolvedBackpackCap() - player.resolvedBackpackUsed()).coerceAtLeast(0)
        val lockerFree = (lockerCap - lockerTotal).coerceAtLeast(0)
        HorizontalDivider(modifier = Modifier.padding(vertical = 2.dp))
        Card(
            colors = CardDefaults.cardColors(containerColor = Color(0xFFF5EFE0)),
            border = BorderStroke(1.dp, Color(0xFF9E7B4F)),
            modifier = Modifier.fillMaxWidth(),
        ) {
            Column(modifier = Modifier.padding(10.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Text(
                    text = "Your Private Locker: $lockerTotal / $lockerCap",
                    style = MaterialTheme.typography.titleSmall,
                    fontWeight = FontWeight.Bold,
                )
                LinearProgressIndicator(
                    progress = { (lockerTotal.toFloat() / lockerCap.toFloat()).coerceIn(0f, 1f) },
                    modifier = Modifier.fillMaxWidth(),
                )
                val coalUnlocked = player.isCoalUnlocked()
                Text(
                    text = "Stored: Food ${locker.food} • Wood ${locker.wood} • Stone ${locker.stone}" + (if (coalUnlocked) " • Coal ${locker.coal}" else ""),
                    style = MaterialTheme.typography.bodySmall,
                )
                Text(
                    text = "Backpack: ${player.resolvedBackpackUsed()} / ${player.resolvedBackpackCap()} ($backpackFree free)",
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.72f),
                )
                if (!isInRange) {
                    Text(
                        text = "Move closer (k <= 1) to deposit or withdraw.",
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.error,
                    )
                } else {
                    val resRows = buildList {
                        add(Triple("Food", player.resources.food, locker.food) to { n: Int -> Resources(food = n) })
                        add(Triple("Wood", player.resources.wood, locker.wood) to { n: Int -> Resources(wood = n) })
                        add(Triple("Stone", player.resources.stone, locker.stone) to { n: Int -> Resources(stone = n) })
                        if (coalUnlocked) {
                            add(Triple("Coal", player.resources.coal, locker.coal) to { n: Int -> Resources(coal = n) })
                        }
                    }
                    for ((info, mkRes) in resRows) {
                        val (label, packAmt, storeAmt) = info
                        val depMax = minOf(packAmt, lockerFree)
                        val witMax = minOf(storeAmt, backpackFree)
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Text(
                                text = "$label ($packAmt | $storeAmt)",
                                style = MaterialTheme.typography.labelMedium,
                                fontWeight = FontWeight.SemiBold,
                                modifier = Modifier.weight(1f),
                            )
                            Row(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                                OutlinedButton(
                                    onClick = { onDepositWarehouse(mkRes(minOf(25, depMax))) },
                                    enabled = !isBusy && depMax > 0,
                                    contentPadding = PaddingValues(horizontal = 8.dp, vertical = 2.dp),
                                ) { Text("+${minOf(25, depMax.coerceAtLeast(1))}", style = MaterialTheme.typography.labelSmall) }
                                OutlinedButton(
                                    onClick = { onDepositWarehouse(mkRes(depMax)) },
                                    enabled = !isBusy && depMax > 0,
                                    contentPadding = PaddingValues(horizontal = 8.dp, vertical = 2.dp),
                                ) { Text("All→", style = MaterialTheme.typography.labelSmall) }
                                OutlinedButton(
                                    onClick = { onWithdrawWarehouse(mkRes(minOf(25, witMax))) },
                                    enabled = !isBusy && witMax > 0,
                                    contentPadding = PaddingValues(horizontal = 8.dp, vertical = 2.dp),
                                ) { Text("←${minOf(25, witMax.coerceAtLeast(1))}", style = MaterialTheme.typography.labelSmall) }
                                OutlinedButton(
                                    onClick = { onWithdrawWarehouse(mkRes(witMax)) },
                                    enabled = !isBusy && witMax > 0,
                                    contentPadding = PaddingValues(horizontal = 8.dp, vertical = 2.dp),
                                ) { Text("←All", style = MaterialTheme.typography.labelSmall) }
                            }
                        }
                    }
                }
            }
        }
    }

    if (structure.status == "active" && structure.powerDemand > 0.0 && structure.isPowered == false) {
        Surface(
            color = Color(0xFFFFEBEE),
            shape = MaterialTheme.shapes.small,
            border = BorderStroke(1.dp, Color(0xFFD32F2F)),
            modifier = Modifier.fillMaxWidth(),
        ) {
            Text(
                text = "⚡ Unpowered (needs ${structure.powerDemand.toInt()} ⚡) — production paused. Build or refuel a Power Plant nearby!",
                style = MaterialTheme.typography.bodySmall,
                fontWeight = FontWeight.SemiBold,
                color = Color(0xFFB71C1C),
                modifier = Modifier.padding(10.dp),
            )
        }
    }

    if (structure.kind == "tavern" && structure.status == "active" && player != null) {
        val isInnSteward = isStructureMajorOwner(structure, player.id)
        val pendingCoins = structure.taxCoinsPending
        Card(
            colors = CardDefaults.cardColors(containerColor = Color(0xFFFFF4DC)),
            border = BorderStroke(1.dp, Color(0xFFD4A359)),
            modifier = Modifier.fillMaxWidth(),
        ) {
            Column(modifier = Modifier.padding(10.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Text(
                    text = "Roadside Hospitality",
                    style = MaterialTheme.typography.titleSmall,
                    fontWeight = FontWeight.Bold,
                )
                Text(
                    text = if (pendingCoins > 0) "$pendingCoins Coins ready from passing teammates!"
                    else "No visitor Coins yet — earns +${when { structure.level >= 3 -> 10; structure.level == 2 -> 7; else -> 4 }}c when another player passes within k <= 1 (24h CD, 30c/day cap).",
                    style = MaterialTheme.typography.bodySmall,
                )
                if (isInnSteward) {
                    Button(
                        onClick = { onCollectStructure() },
                        enabled = !isBusy && isInRange && pendingCoins > 0,
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Text(
                            when {
                                !isInRange -> "Walk closer (k <= 1) to collect"
                                pendingCoins <= 0 -> "Nothing to collect"
                                else -> "Collect $pendingCoins Coins"
                            },
                        )
                    }
                }
            }
        }
    }

    if (structure.kind == "power_plant" && structure.status == "active" && player != null) {
        Card(
            colors = CardDefaults.cardColors(containerColor = Color(0xFFFFF8E1)),
            border = BorderStroke(1.dp, Color(0xFFD9A422)),
            modifier = Modifier.fillMaxWidth(),
        ) {
            Column(modifier = Modifier.padding(10.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Text(
                    text = "Power Output: +${structure.powerOutput.toInt()} ⚡",
                    style = MaterialTheme.typography.titleSmall,
                    fontWeight = FontWeight.Bold,
                )
                if (structure.level >= 3) {
                    Text(
                        text = if (structure.level >= 4) "Clean Starlight Core — runs 24/7 with no fuel!"
                        else "Solar Array follows real Amsterdam day/night & charges your Battery Bank.",
                        style = MaterialTheme.typography.bodySmall,
                    )
                } else {
                    Text(
                        text = "Hopper: Wood ${structure.fuelWood.toInt()}/120" + (if (structure.level >= 2) " • Coal ${structure.fuelCoal.toInt()}/120" else ""),
                        style = MaterialTheme.typography.bodySmall,
                    )
                    if (!isInRange) {
                        Text("Walk closer (k <= 1) to refuel.", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.error)
                    } else {
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            Button(
                                onClick = { onRefuelPowerPlant(10, 0) },
                                enabled = !isBusy && player.resources.wood >= 10 && structure.fuelWood < 120.0,
                                modifier = Modifier.weight(1f),
                            ) { Text("+10 Wood") }
                            if (structure.level >= 2) {
                                Button(
                                    onClick = { onRefuelPowerPlant(0, 10) },
                                    enabled = !isBusy && player.resources.coal >= 10 && structure.fuelCoal < 120.0,
                                    modifier = Modifier.weight(1f),
                                ) { Text("+10 Coal") }
                            }
                        }
                    }
                }
            }
        }
    }

    if (structure.status == "upgrading" && player != null) {
        val targetLv = structure.upgradeTargetLevel ?: (structure.level + 1)
        val upgCost = structure.upgradeCost ?: Resources()
        val upgProg = structure.upgradeProgress ?: Resources()
        val coinCost = structure.upgradeCoinCost
        val coinProg = structure.upgradeCoinProgress
        val remFood = (upgCost.food - upgProg.food).coerceAtLeast(0).coerceAtMost(player.resources.food)
        val remWood = (upgCost.wood - upgProg.wood).coerceAtLeast(0).coerceAtMost(player.resources.wood)
        val remStone = (upgCost.stone - upgProg.stone).coerceAtLeast(0).coerceAtMost(player.resources.stone)
        val remCoins = (coinCost - coinProg).coerceAtLeast(0).coerceAtMost(player.coins)
        var selFood by remember(structure.id, upgProg) { mutableIntStateOf(remFood) }
        var selWood by remember(structure.id, upgProg) { mutableIntStateOf(remWood) }
        var selStone by remember(structure.id, upgProg) { mutableIntStateOf(remStone) }
        var selCoins by remember(structure.id, coinProg) { mutableIntStateOf(remCoins) }
        val isOwner = isStructureMajorOwner(structure, player.id)
        val totalCost = (upgCost.food + upgCost.wood + upgCost.stone + coinCost).coerceAtLeast(1)
        val totalProg = (upgProg.food + upgProg.wood + upgProg.stone + coinProg).coerceIn(0, totalCost)
        val chosen = Resources(food = selFood, wood = selWood, stone = selStone)
        val hasSelection = chosen.hasPositive() || selCoins > 0

        Card(
            colors = CardDefaults.cardColors(containerColor = Color(0xFFFFF4DC)),
            border = BorderStroke(1.5.dp, Color(0xFFD4A359)),
            modifier = Modifier.fillMaxWidth(),
        ) {
            Column(modifier = Modifier.padding(10.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Text(
                    text = "Upgrade Scaffolding → Lv.$targetLv (${(totalProg * 100) / totalCost}%)",
                    style = MaterialTheme.typography.titleSmall,
                    fontWeight = FontWeight.Bold,
                )
                LinearProgressIndicator(
                    progress = { (totalProg.toFloat() / totalCost.toFloat()).coerceIn(0f, 1f) },
                    modifier = Modifier.fillMaxWidth(),
                )
                Text(
                    text = "Remaining: F ${(upgCost.food - upgProg.food).coerceAtLeast(0)} • W ${(upgCost.wood - upgProg.wood).coerceAtLeast(0)} • S ${(upgCost.stone - upgProg.stone).coerceAtLeast(0)}" +
                        if (coinCost > 0) " • ${(coinCost - coinProg).coerceAtLeast(0)}c" else "",
                    style = MaterialTheme.typography.labelSmall,
                )
                if (remFood > 0) AmountStepperRow("Food", selFood, remFood) { selFood = it }
                if (remWood > 0) AmountStepperRow("Wood", selWood, remWood) { selWood = it }
                if (remStone > 0) AmountStepperRow("Stone", selStone, remStone) { selStone = it }
                if (remCoins > 0) AmountStepperRow("Coins", selCoins, remCoins) { selCoins = it }
                Button(
                    onClick = {
                        haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                        onContributeUpgrade(chosen, selCoins)
                    },
                    enabled = !isBusy && isInRange && hasSelection,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Text(
                        when {
                            !isInRange -> "Walk closer (k <= 1) to contribute"
                            !hasSelection -> "Choose amount to contribute"
                            else -> "Contribute to Upgrade"
                        },
                    )
                }
                if (isOwner && isInRange) {
                    OutlinedButton(
                        onClick = onCancelUpgrade,
                        enabled = !isBusy,
                        colors = ButtonDefaults.outlinedButtonColors(contentColor = MaterialTheme.colorScheme.error),
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Text("Cancel Upgrade (100% Refund)")
                    }
                }
            }
        }
    }

    if (structure.status == "active" && structure.kind != "hut" && player != null) {
        val upgradeSpec = nextStructureUpgradeSpec(structure.kind, structure.level)
        if (upgradeSpec != null) {
            val hasTech = upgradeSpec.requiredTech in player.unlockedTechs
            val isOwner = isStructureMajorOwner(structure, player.id)
            val hasCalamity = !structure.activeCalamityId.isNullOrBlank()
            HorizontalDivider(modifier = Modifier.padding(vertical = 2.dp))
            Card(
                colors = CardDefaults.cardColors(containerColor = Color(0xFFFFF8E8)),
                border = BorderStroke(1.dp, Color(0xFFD4A359)),
                modifier = Modifier.fillMaxWidth(),
            ) {
                Column(modifier = Modifier.padding(10.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        Image(
                            painter = painterResource(structureDrawableRes(structure.kind, "active", structure.level + 1)),
                            contentDescription = upgradeSpec.title,
                            modifier = Modifier.size(36.dp),
                        )
                        Column(modifier = Modifier.weight(1f)) {
                            Text(
                                text = "Upgrade → Lv.${structure.level + 1} ${upgradeSpec.title}",
                                style = MaterialTheme.typography.titleSmall,
                                fontWeight = FontWeight.Bold,
                            )
                            Text(
                                text = formatResources(upgradeSpec.cost) + (if (upgradeSpec.coinCost > 0) " • ${upgradeSpec.coinCost}c" else ""),
                                style = MaterialTheme.typography.labelSmall,
                            )
                            Text(
                                text = structureUpgradePerksSummary(structure.kind, structure.level + 1),
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.primary,
                                fontWeight = FontWeight.SemiBold,
                            )
                        }
                    }
                    when {
                        !isOwner -> Text(
                            text = "Only the major owner can start upgrade scaffolding.",
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.72f),
                        )
                        hasCalamity -> Text(
                            text = "Fix the active calamity before starting an upgrade.",
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.error,
                        )
                        !hasTech -> {
                            Text(
                                text = "Requires Tech: ${upgradeSpec.requiredTechTitle}",
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.error,
                                fontWeight = FontWeight.SemiBold,
                            )
                            Button(onClick = onOpenTechTree, modifier = Modifier.fillMaxWidth()) {
                                Text("Open Tech Tree")
                            }
                        }
                        else -> Button(
                            onClick = {
                                haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                                onUpgradeStructure()
                            },
                            enabled = !isBusy && isInRange,
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            Text(
                                if (!isInRange) "Walk closer (k <= 1) to start upgrade"
                                else "Start Upgrade (Place Scaffolding)",
                            )
                        }
                    }
                }
            }
        }
    }

    if (structure.kind == "hut" && structure.status == "active" && player != null && structure.builderId == player.id) {
        HorizontalDivider(modifier = Modifier.padding(vertical = 2.dp))
        Text(
            text = "Upgrade HQ",
            style = MaterialTheme.typography.titleSmall,
            fontWeight = FontWeight.Bold,
        )
        val tier = homeTier
        val rareOwned = availableRelics.count { it.kind == "rare_relic" }
        val totalRelicsOwned = availableRelics.size
        Text(
            text = "Available Relics: $totalRelicsOwned ($rareOwned rare)",
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.78f),
        )
        val nextLevel = tier?.nextLevel
        if (nextLevel == null) {
            Text(
                text = "Starlight Sanctuary (Lv.6) max tier reached — all 4 Relic Display Slots and Starlight Beacon unlocked.",
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.primary,
                fontWeight = FontWeight.SemiBold,
            )
        } else {
            val hasSci = player.resources.science >= tier.nextScienceCost
            val hasWood = player.resources.wood >= tier.nextWoodCost
            val hasStone = player.resources.stone >= tier.nextStoneCost
            val hasCoal = player.resources.coal >= tier.nextCoalCost
            val hasCoins = player.coins >= tier.nextCoinsCost
            val hasRelics = totalRelicsOwned >= tier.nextRelicCount && rareOwned >= tier.nextMinRareRelics
            val hasEra = tier.nextRequiredEra <= 0 || player.eraProgressOrDerived().era >= tier.nextRequiredEra
            val reqTech = tier.nextRequiredTech?.takeIf { it.isNotBlank() }
            val hasTech = reqTech == null || reqTech in player.unlockedTechs
            val rareNote = if (tier.nextMinRareRelics > 0) " (${tier.nextMinRareRelics} rare)" else ""
            val canUpgrade = isInRange && hasSci && hasWood && hasStone && hasCoal && hasCoins && hasRelics && hasEra && hasTech
            Card(
                colors = CardDefaults.cardColors(
                    containerColor = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.45f),
                ),
                modifier = Modifier.fillMaxWidth(),
            ) {
                Column(
                    modifier = Modifier.padding(10.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(10.dp),
                    ) {
                        Image(
                            painter = painterResource(structureDrawableRes("hut", "active", structure.level)),
                            contentDescription = "Current Home Tier",
                            modifier = Modifier.size(40.dp),
                        )
                        Text("→", style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold)
                        Image(
                            painter = painterResource(structureDrawableRes("hut", "active", nextLevel)),
                            contentDescription = tier.nextTitle ?: "Next Tier",
                            modifier = Modifier.size(48.dp),
                        )
                        Column(modifier = Modifier.weight(1f)) {
                            Text(
                                text = "Lv.$nextLevel ${tier.nextTitle}",
                                style = MaterialTheme.typography.titleSmall,
                                fontWeight = FontWeight.Bold,
                            )
                            Text(
                                text = homeTierPerksSummary(nextLevel),
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.8f),
                            )
                        }
                    }
                    if (!hasEra || !hasTech) {
                        val gateParts = buildList {
                            if (tier.nextRequiredEra > 0 && !hasEra) add("Era ${tier.nextRequiredEra}")
                            if (reqTech != null && !hasTech) add(reqTech.replace('_', ' '))
                        }
                        Text(
                            text = "Requires: ${gateParts.joinToString(" + ")}",
                            style = MaterialTheme.typography.labelSmall,
                            fontWeight = FontWeight.SemiBold,
                            color = MaterialTheme.colorScheme.error,
                        )
                    }
                    FlowRow(
                        horizontalArrangement = Arrangement.spacedBy(10.dp),
                        verticalArrangement = Arrangement.spacedBy(4.dp),
                    ) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(4.dp),
                        ) {
                            Image(painterResource(R.drawable.hud_science), "Science", Modifier.size(16.dp))
                            Text(
                                text = "${tier.nextScienceCost}",
                                style = MaterialTheme.typography.labelMedium,
                                fontWeight = FontWeight.Bold,
                                color = if (hasSci) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.error,
                            )
                        }
                        if (tier.nextWoodCost > 0) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(4.dp),
                            ) {
                                Image(painterResource(R.drawable.hud_wood), "Wood", Modifier.size(16.dp))
                                Text(
                                    text = "${tier.nextWoodCost}",
                                    style = MaterialTheme.typography.labelMedium,
                                    fontWeight = FontWeight.Bold,
                                    color = if (hasWood) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.error,
                                )
                            }
                        }
                        if (tier.nextStoneCost > 0) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(4.dp),
                            ) {
                                Image(painterResource(R.drawable.hud_stone), "Stone", Modifier.size(16.dp))
                                Text(
                                    text = "${tier.nextStoneCost}",
                                    style = MaterialTheme.typography.labelMedium,
                                    fontWeight = FontWeight.Bold,
                                    color = if (hasStone) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.error,
                                )
                            }
                        }
                        if (tier.nextCoalCost > 0) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(4.dp),
                            ) {
                                Image(painterResource(R.drawable.hud_coal), "Coal", Modifier.size(16.dp))
                                Text(
                                    text = "${tier.nextCoalCost}",
                                    style = MaterialTheme.typography.labelMedium,
                                    fontWeight = FontWeight.Bold,
                                    color = if (hasCoal) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.error,
                                )
                            }
                        }
                        if (tier.nextCoinsCost > 0) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(4.dp),
                            ) {
                                Image(painterResource(R.drawable.hud_coin), "Coins", Modifier.size(16.dp))
                                Text(
                                    text = "${tier.nextCoinsCost}",
                                    style = MaterialTheme.typography.labelMedium,
                                    fontWeight = FontWeight.Bold,
                                    color = if (hasCoins) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.error,
                                )
                            }
                        }
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(4.dp),
                        ) {
                            Image(painterResource(R.drawable.find_rare_relic), "Relics", Modifier.size(16.dp))
                            Text(
                                text = "${tier.nextRelicCount} Relic(s)$rareNote",
                                style = MaterialTheme.typography.labelMedium,
                                fontWeight = FontWeight.Bold,
                                color = if (hasRelics) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.error,
                            )
                        }
                    }
                }
            }
            val upgradeLabel = when {
                !isInRange -> "Walk closer (k <= 1) to Upgrade HQ"
                !hasEra -> "Reach Era ${tier.nextRequiredEra} first"
                !hasTech -> "Unlock ${reqTech?.replace('_', ' ')} first"
                !hasSci || !hasWood || !hasStone || !hasCoal -> "Need more resources"
                !hasCoins -> "Need ${tier.nextCoinsCost} Coins"
                !hasRelics -> "Need ${tier.nextRelicCount} Relic(s)$rareNote"
                else -> "Upgrade to ${tier.nextTitle} (+25 Era)"
            }
            Button(
                onClick = {
                    haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                    onUpgradeHome()
                },
                enabled = !isBusy && canUpgrade,
                modifier = Modifier.fillMaxWidth(),
            ) {
                Text(upgradeLabel)
            }
        }

        HorizontalDivider(modifier = Modifier.padding(vertical = 2.dp))
        Text(
            text = "Relic Display Slots",
            style = MaterialTheme.typography.titleSmall,
            fontWeight = FontWeight.Bold,
        )
        var pickingSlot by remember(structure.id, slottedRelics) { mutableStateOf<Int?>(null) }
        for (slotIdx in 1..4) {
            val unlockLevel = slotIdx + 2
            val unlocked = structure.level >= unlockLevel
            val mounted = slottedRelics.firstOrNull { it.slotIndex == slotIdx }
            val swapCooldownMins = mounted?.remainingSwapCooldownMinutes() ?: 0L
            val swapLocked = swapCooldownMins > 0L
            Card(
                colors = CardDefaults.cardColors(
                    containerColor = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.45f),
                ),
                modifier = Modifier.fillMaxWidth(),
            ) {
                Column(
                    modifier = Modifier.padding(10.dp),
                    verticalArrangement = Arrangement.spacedBy(4.dp),
                ) {
                    Text(
                        text = if (mounted != null) {
                            "Slot #$slotIdx: ${mounted.relicTitle} (${mounted.buffName})"
                        } else if (unlocked) {
                            "Slot #$slotIdx: Empty"
                        } else {
                            "Slot #$slotIdx: Locked (Unlocks at Lv.$unlockLevel)"
                        },
                        style = MaterialTheme.typography.bodySmall,
                        fontWeight = FontWeight.SemiBold,
                    )
                    if (mounted != null) {
                        Text(
                            text = mounted.buffDescription,
                            style = MaterialTheme.typography.labelSmall,
                        )
                        if (swapLocked) {
                            val hrs = swapCooldownMins / 60L
                            val mins = swapCooldownMins % 60L
                            Text(
                                text = if (hrs > 0) "Active until 06:00 CET (${hrs}h ${mins}m left)" else "Active until 06:00 CET (${mins}m left)",
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.secondary,
                                fontWeight = FontWeight.SemiBold,
                            )
                        }
                    }
                    if (unlocked) {
                        OutlinedButton(
                            onClick = { pickingSlot = if (pickingSlot == slotIdx) null else slotIdx },
                            enabled = !isBusy && isInRange && availableRelics.isNotEmpty() && !swapLocked,
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            Text(
                                when {
                                    !isInRange -> "Walk to Home (k <= 1) to manage slot"
                                    swapLocked -> "Active until 06:00 CET"
                                    availableRelics.isEmpty() -> "No unconsumed Relics available"
                                    pickingSlot == slotIdx -> "Hide Relic Picker"
                                    mounted != null -> "Swap Relic"
                                    else -> "Choose Relic to Mount"
                                },
                            )
                        }
                        if (pickingSlot == slotIdx && isInRange && !swapLocked) {
                            for (relic in availableRelics) {
                                Surface(
                                    onClick = {
                                        if (!isBusy) {
                                            haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                                            pickingSlot = null
                                            onSlotRelic(slotIdx, relic.claimId)
                                        }
                                    },
                                    shape = MaterialTheme.shapes.small,
                                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
                                    color = MaterialTheme.colorScheme.surface,
                                    modifier = Modifier.fillMaxWidth(),
                                ) {
                                    Row(
                                        modifier = Modifier.padding(10.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                                    ) {
                                        Image(
                                            painter = painterResource(
                                                drawableForSpriteKey(relic.spriteKey)
                                                    .takeIf { !relic.spriteKey.isNullOrBlank() }
                                                    ?: findingDrawableRes(relic.kind),
                                            ),
                                            contentDescription = relic.title,
                                            modifier = Modifier.size(28.dp),
                                        )
                                        Column(modifier = Modifier.weight(1f)) {
                                            val tag = if (relic.kind == "rare_relic") "RARE" else "Ruin"
                                            Text(
                                                text = "[$tag] ${relic.title} — ${relic.buffName}",
                                                style = MaterialTheme.typography.labelMedium,
                                                fontWeight = FontWeight.Bold,
                                            )
                                            Text(
                                                text = relic.buffDescription,
                                                style = MaterialTheme.typography.labelSmall,
                                                color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.78f),
                                            )
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }
    }

    if (structure.kind == "market" && structure.status == "active") {
        MarketTradingSection(
            structureId = structure.id,
            player = player,
            isInRange = isInRange,
            market = marketDetails,
            isLoading = isMarketLoading,
            error = marketError,
            isBusy = isBusy,
            onRefreshMarket = onRefreshMarket,
            onCreateListing = onCreateMarketListing,
            onBuyListing = onBuyMarketListing,
            onCancelListing = onCancelMarketListing,
            onCollectTax = onCollectMarketTax,
            onNpcSell = onNpcSell,
            onNpcBuy = onNpcBuy,
            onBuyBoost = onBuyMarketBoost,
            onClaimSpecial = onClaimMarketSpecial,
            onCreateBuyOrder = onCreateBuyOrder,
            onFulfillBuyOrder = onFulfillBuyOrder,
            onCancelBuyOrder = onCancelBuyOrder,
        )
    }

    if (structure.status == "active" && factionEconomy != null && player != null) {
        HorizontalDivider(modifier = Modifier.padding(vertical = 2.dp))
        Text(
            text = "Faction Granary: ${factionEconomy.formatGranaryCompact()}",
            style = MaterialTheme.typography.titleSmall,
            fontWeight = FontWeight.SemiBold,
            color = if (factionEconomy.isOverCap && !factionEconomy.inFamine) {
                Color(0xFF2E7D32)
            } else {
                MaterialTheme.colorScheme.onSurface
            },
        )
        Text(
            text = "Reward: +1 Era Score per 5 Food deposited (min +1)",
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.72f),
        )
        val space = ceil(factionEconomy.granaryCap - factionEconomy.granaryFood - 1e-9).toInt().coerceAtLeast(0)
        val maxDeposit = minOf(player.resources.food, space)
        when {
            !isInRange -> {
                Text(
                    text = "Move closer (k <= 1) to deposit Food into the Faction Granary.",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.75f),
                )
            }
            space <= 0 -> {
                Text(
                    text = "Faction Granary is already at full capacity.",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.primary,
                )
            }
            player.resources.food <= 0 -> {
                Text(
                    text = "Gather Food first to feed your Citizens.",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.75f),
                )
            }
            else -> {
                val options = buildList {
                    if (maxDeposit > 10) add(10 to "+10")
                    if (maxDeposit > 25) add(25 to "+25")
                    add(maxDeposit to "All ($maxDeposit)")
                }
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    for ((amt, label) in options) {
                        OutlinedButton(
                            onClick = {
                                haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                                onDepositFood(amt)
                            },
                            enabled = !isBusy,
                            modifier = Modifier.weight(1f),
                        ) {
                            Text(label, fontWeight = FontWeight.SemiBold)
                        }
                    }
                }
            }
        }
    }

    if (structure.status == "under_construction" && player != null) {
        val maxOffer = player.resources.clampToRemaining(structure.cost, structure.progress)
        var selFood by remember(structure.id, structure.progress) { mutableIntStateOf(maxOffer.food) }
        var selWood by remember(structure.id, structure.progress) { mutableIntStateOf(maxOffer.wood) }
        var selStone by remember(structure.id, structure.progress) { mutableIntStateOf(maxOffer.stone) }
        val offer = Resources(food = selFood, wood = selWood, stone = selStone)
        val inTerritory = territory.hasHome && structure.inTerritory
        val remoteLogistics = player.homeLevel >= 2 && structure.inHomeRange
        val canReach = isInRange || remoteLogistics
        if (!isInRange && remoteLogistics) {
            Text(
                text = "Remote Logistics Active (Homestead Lv.${player.homeLevel})",
                style = MaterialTheme.typography.labelMedium,
                color = MaterialTheme.colorScheme.primary,
                fontWeight = FontWeight.SemiBold,
            )
        }
        if (maxOffer.food > 0) AmountStepperRow("Food", selFood, maxOffer.food) { selFood = it }
        if (maxOffer.wood > 0) AmountStepperRow("Wood", selWood, maxOffer.wood) { selWood = it }
        if (maxOffer.stone > 0) AmountStepperRow("Stone", selStone, maxOffer.stone) { selStone = it }
        val buttonLabel = when {
            !territory.hasHome -> "Build your Home Hut first"
            !structure.inTerritory -> "Outside your territory"
            !canReach -> "Walk closer (k <= 1) or upgrade Home to Lv.2"
            offer.hasPositive() ->
                if (!isInRange && remoteLogistics) "Remote Contribute (${formatResources(offer)})"
                else "Contribute (${formatResources(offer)})"
            maxOffer.hasPositive() -> "Choose amount to contribute"
            else -> "Need more Wood / Stone / Food"
        }
        Button(
            onClick = {
                haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                onContribute(offer)
            },
            enabled = !isBusy && inTerritory && canReach && offer.hasPositive(),
            modifier = Modifier.fillMaxWidth(),
        ) {
            Text(buttonLabel)
        }

        if (isInRange && player.id == structure.builderId) {
            var confirmCancel by remember(structure.id) { mutableStateOf(false) }
            OutlinedButton(
                onClick = { confirmCancel = true },
                enabled = !isBusy,
                colors = ButtonDefaults.outlinedButtonColors(contentColor = MaterialTheme.colorScheme.error),
                modifier = Modifier.fillMaxWidth(),
            ) {
                Text("Cancel Blueprint (100% Refund)")
            }
            if (confirmCancel) {
                AlertDialog(
                    onDismissRequest = { confirmCancel = false },
                    title = { Text("Cancel Blueprint?") },
                    text = {
                        Text("Every contributor will receive a 100% refund of their resources and this hex will be freed immediately.")
                    },
                    confirmButton = {
                        TextButton(
                            onClick = {
                                confirmCancel = false
                                haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                                onCancelBlueprint()
                            },
                        ) {
                            Text("Cancel & Refund", color = MaterialTheme.colorScheme.error)
                        }
                    },
                    dismissButton = {
                        TextButton(onClick = { confirmCancel = false }) { Text("Keep") }
                    },
                )
            }
        }
    }

    if (structure.status == "active" && player != null) {
        val isLifecycleOwner = isStructureLifecycleOwner(structure, player.id)
        if (structure.isForSale && !isLifecycleOwner) {
            val resSale = structure.saleResources ?: Resources()
            val coinSale = structure.salePriceCoins ?: 0
            val canAffordRes = player.resources.canAfford(resSale)
            val canAffordCoins = player.coins >= coinSale
            val canBuy = canAffordRes && canAffordCoins
            HorizontalDivider(modifier = Modifier.padding(vertical = 2.dp))
            Card(
                colors = CardDefaults.cardColors(
                    containerColor = Color(0xFFFFF8E1),
                ),
                border = BorderStroke(1.dp, Color(0xFFFFB300)),
                modifier = Modifier.fillMaxWidth(),
            ) {
                Column(
                    modifier = Modifier.padding(10.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    Text(
                        text = "Structure For Sale (50% Buyout)",
                        style = MaterialTheme.typography.titleSmall,
                        fontWeight = FontWeight.Bold,
                    )
                    if (resSale.hasPositive()) {
                        ResourceIconRow(label = "Resources:", resources = resSale, available = player.resources)
                    }
                    if (coinSale > 0) {
                        Text(
                            text = "Coins: $coinSale",
                            style = MaterialTheme.typography.bodySmall,
                            fontWeight = FontWeight.SemiBold,
                            color = if (canAffordCoins) Color(0xFF1E221D) else MaterialTheme.colorScheme.error,
                        )
                    }
                    Button(
                        onClick = {
                            haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                            onBuyStructure()
                        },
                        enabled = !isBusy && isInRange && canBuy,
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Text(
                            when {
                                !isInRange -> "Walk closer (k <= 1) to buy"
                                !canBuy -> "Need buyout resources / coins"
                                else -> "Buy Structure"
                            },
                        )
                    }
                }
            }
        }

        val canManageLifecycle = isLifecycleOwner && (structure.kind == "hut" || structure.soleFunded)
        if (canManageLifecycle) {
            val activeMarketListings = if (structure.kind == "market") {
                marketDetails?.listings?.count { it.status == "active" } ?: 0
            } else {
                0
            }
            val marketBlocked = structure.kind == "market" && (structure.taxCoinsPending > 0 || activeMarketListings > 0)
            var confirmDemolish by remember(structure.id) { mutableStateOf(false) }

            HorizontalDivider(modifier = Modifier.padding(vertical = 2.dp))
            Text(
                text = "Structure Management",
                style = MaterialTheme.typography.titleSmall,
                fontWeight = FontWeight.Bold,
            )
            if (structure.kind == "market" && structure.taxCoinsPending > 0) {
                Text(
                    text = "Collect pending tax (${structure.taxCoinsPending} Coins) before selling or demolishing.",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.error,
                )
            } else if (activeMarketListings > 0) {
                Text(
                    text = "Clear $activeMarketListings active market listing(s) before selling or demolishing.",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.error,
                )
            }
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                OutlinedButton(
                    onClick = onStartRelocate,
                    enabled = !isBusy && isInRange && !structure.isForSale && player.coins >= 15,
                    modifier = Modifier.weight(1f),
                ) {
                    Text(if (isInRange) "Relocate (15c)" else "Relocate (k<=1)")
                }
                if (structure.kind != "hut") {
                    if (structure.isForSale) {
                        OutlinedButton(
                            onClick = {
                                haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                                onCancelSale()
                            },
                            enabled = !isBusy && isInRange,
                            modifier = Modifier.weight(1f),
                        ) {
                            Text("Cancel Sale")
                        }
                    } else {
                        OutlinedButton(
                            onClick = {
                                haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                                onPutForSale()
                            },
                            enabled = !isBusy && isInRange && !marketBlocked,
                            modifier = Modifier.weight(1f),
                        ) {
                            Text("Sell (50%)")
                        }
                    }
                }
            }
            if (structure.kind != "hut") {
                OutlinedButton(
                    onClick = { confirmDemolish = true },
                    enabled = !isBusy && isInRange && !marketBlocked && !structure.isForSale,
                    colors = ButtonDefaults.outlinedButtonColors(contentColor = MaterialTheme.colorScheme.error),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Text(if (isInRange) "Demolish (25% Refund)" else "Walk closer (k <= 1) to demolish")
                }
            } else {
                Text(
                    text = "Home Huts cannot be demolished or sold — use Relocate to move nearby.",
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.72f),
                )
            }
            if (confirmDemolish) {
                AlertDialog(
                    onDismissRequest = { confirmDemolish = false },
                    title = { Text("Demolish $displayName?") },
                    text = {
                        Text(
                            if (structure.kind == "hut") {
                                "Slotted Relics will return to your Vault and you will receive a 25% resource refund. Downstream structures may become orphaned."
                            } else {
                                "You will receive a 25% refund of the original build cost and this hex will be freed."
                            },
                        )
                    },
                    confirmButton = {
                        TextButton(
                            onClick = {
                                confirmDemolish = false
                                haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                                onDemolishStructure()
                            },
                        ) {
                            Text("Demolish", color = MaterialTheme.colorScheme.error)
                        }
                    },
                    dismissButton = {
                        TextButton(onClick = { confirmDemolish = false }) { Text("Keep") }
                    },
                )
            }
        }
    }
}

@Composable
private fun HexSheetContent(
    hex: HexDto,
    player: PlayerProfile?,
    territory: TerritoryDto,
    previewBuildKind: String?,
    isInRange: Boolean,
    hasVerifiedLocation: Boolean = isInRange,
    isInHomePlaceRange: Boolean,
    isNearAnyHome: Boolean = false,
    structuresOnThisHex: List<StructureDto>,
    isBusy: Boolean,
    onHarvest: () -> Unit,
    onPreviewBuildKind: (String?) -> Unit,
    onPlaceHome: () -> Unit,
    onBuild: (String) -> Unit,
    onOpenStructure: (String) -> Unit,
    onOpenTechTree: () -> Unit = {},
) {
    val haptic = LocalHapticFeedback.current
    if (!hex.isActive) {
        Text(text = "Unexplored hex", style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.Bold)
        Text(text = "H3: ${hex.h3Index} • hidden until explored", style = MaterialTheme.typography.bodySmall)
        return
    }
    if (hex.center == null) return
    var showGuide by remember(hex.h3Index) { mutableStateOf(false) }
    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        Text(
            text = "${hex.terrainType.replaceFirstChar { it.uppercase() }} Hex",
            style = MaterialTheme.typography.titleLarge,
            fontWeight = FontWeight.Bold,
            modifier = Modifier.weight(1f),
        )
        hex.resourceNode?.let { node ->
            IconButton(onClick = { showGuide = true }) {
                Icon(Icons.Outlined.Info, contentDescription = "Field guide", tint = MaterialTheme.colorScheme.primary)
            }
            if (showGuide) {
                FieldGuideDialog(entry = fieldGuideForResourceNode(node), onDismiss = { showGuide = false })
            }
        }
    }
    Text(
        text = "H3: ${hex.h3Index} • ${hex.visibility}" +
            (if (territory.hasHome && hex.inTerritory) " • In territory" else "") +
            (if (hex.isFrontier) " • Frontier Edge" else ""),
        style = MaterialTheme.typography.bodySmall,
    )
    if (hex.isFrontier) {
        Text(
            text = "Frontier Edge — Complete a Watchtower or Outpost here to chart new lands.",
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.primary,
            fontWeight = FontWeight.SemiBold,
        )
    }

    val node = hex.resourceNode.takeIf { hex.visibility == "active" }
    val yields = hex.baseYields.takeIf { hex.visibility == "active" } ?: Resources()
    if (!node.isNullOrBlank()) {
        val nodeTitle = resourceNodeTitle(node)
        val verb = resourceNodeVerb(node)
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Image(
                painter = painterResource(resourceNodeDrawableRes(node)),
                contentDescription = nodeTitle,
                modifier = Modifier.size(44.dp),
            )
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = nodeTitle,
                    style = MaterialTheme.typography.titleMedium,
                    fontWeight = FontWeight.SemiBold,
                )
                if (node == "food_fish") {
                    Text(
                        text = "Random luck catch: Fish, drifted loot, or Golden Koi!",
                        style = MaterialTheme.typography.bodySmall,
                    )
                } else {
                    ResourceIconRow(label = "Yields:", resources = yields)
                }
            }
        }

        val cooldownMins = hex.remainingCooldownMinutes()
        val harvestLabel = when {
            cooldownMins > 0L -> {
                val hrs = cooldownMins / 60
                val mins = cooldownMins % 60
                if (hrs > 0) "Harvested • Ready in ${hrs}h ${mins}m" else "Harvested • Ready in ${mins}m"
            }
            !hasVerifiedLocation -> "Verify GPS to $verb"
            !isInRange -> "Move closer to $verb"
            node == "food_fish" -> verb
            else -> "$verb (${formatResources(yields)})"
        }

        Button(
            onClick = {
                haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                onHarvest()
            },
            enabled = !isBusy && isInRange && cooldownMins == 0L,
            modifier = Modifier.fillMaxWidth(),
        ) {
            Text(harvestLabel)
        }
    } else {
        Text(
            text = if (hex.terrainType == "water") {
                "Open waterway."
            } else {
                "Open terrain - explore or build a co-op structure here."
            },
            color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.72f),
        )
    }

    val nonHutStructure = structuresOnThisHex.firstOrNull { it.kind != "hut" }
    val existingHuts = structuresOnThisHex.filter { it.kind == "hut" }
    for (existingStructure in structuresOnThisHex) {
        val structTitle = when (existingStructure.kind) {
            "hut" -> "Home Hut"
            "farm" -> "Polder Farm"
            "market" -> "Market"
            else -> existingStructure.kind.replaceFirstChar { it.uppercase() }
        }
        val saleTag = if (existingStructure.isForSale) " • FOR SALE" else ""
        Text("Structure present: $structTitle (${existingStructure.status.replace('_', ' ')})$saleTag")
        Button(
            onClick = { onOpenStructure(existingStructure.id) },
            enabled = !isBusy,
            modifier = Modifier.fillMaxWidth(),
        ) {
            Text(
                when {
                    existingStructure.status == "under_construction" ->
                        "Inspect / Contribute to $structTitle"
                    existingStructure.kind == "farm" ->
                        "Manage $structTitle / Silo & Granary"
                    existingStructure.kind == "market" ->
                        "Open $structTitle (Trade & Vendor)"
                    else ->
                        "Manage $structTitle / Granary"
                },
            )
        }
    }

    if (nonHutStructure != null) {
        // Occupied by a shared/non-hut structure; no further blueprints allowed here.
    } else if (hex.terrainType == "water") {
        Text(
            text = "Structures cannot be built on water hexes.",
            color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.7f),
        )
    } else if (!territory.hasHome) {
        val hutSpec = StructureBlueprints.specs.getValue("hut")
        val canAffordHut = player?.resources?.canAfford(hutSpec.cost) == true
        Text(
            text = "Set Your Home (Hut)",
            style = MaterialTheme.typography.titleMedium,
            fontWeight = FontWeight.SemiBold,
        )
        if (existingHuts.isNotEmpty()) {
            Text(
                text = "Shared building — you'll have your own Home Hut here.",
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.primary,
                fontWeight = FontWeight.SemiBold,
            )
        }
        ResourceIconRow(label = "Cost:", resources = hutSpec.cost, available = player?.resources)
        Text(
            text = "Pick any non-water hex within 150m (k <= 2). Vision ${hutSpec.visionRadius} • Build radius ${hutSpec.buildRadius}.",
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.75f),
        )
        val hutBtnLabel = when {
            !isInHomePlaceRange -> "Pick a hex within 150m (k <= 2)"
            !canAffordHut -> "Need Wood 15 • Stone 5"
            else -> "Set Home Here (W:15 S:5)"
        }
        Button(
            onClick = {
                haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                onPlaceHome()
            },
            enabled = !isBusy && isInHomePlaceRange && canAffordHut,
            modifier = Modifier.fillMaxWidth(),
        ) {
            Text(hutBtnLabel)
        }
    } else if (existingHuts.isNotEmpty()) {
        Text(
            text = "This hex hosts a player's Home Hut; co-op structures must be placed on another hex.",
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.72f),
        )
    } else if (!hex.inTerritory) {
        Text(
            text = "Start Co-op Structure",
            style = MaterialTheme.typography.titleMedium,
            fontWeight = FontWeight.SemiBold,
        )
        Text(
            text = "Outside your connected territory — expand with a closer structure first.",
            color = MaterialTheme.colorScheme.error,
            style = MaterialTheme.typography.bodyMedium,
        )
    } else {
        val allowedKinds = listOf("watchtower", "outpost", "warehouse", "monument", "farm", "workshop", "academy", "harbor", "market", "power_plant", "tavern")
        val isFarmland = hex.terrainType == "farmland"
        val isWorkshopTerrain = hex.terrainType == "forest" || hex.terrainType == "urban"
        val isAcademyTerrain = hex.terrainType == "urban" || hex.terrainType == "park"
        val isHarborWaterOk = hex.harborWaterOk
        val selectedKind = previewBuildKind
            ?.takeIf { it in allowedKinds && (it != "farm" || isFarmland) }
            ?: if (isFarmland) "farm" else "watchtower"
        val selectedSpec = StructureBlueprints.specs.getValue(selectedKind)
        val isMarketSelected = selectedKind == "market"
        val selectedTerrainBlockedReason = when {
            isNearAnyHome -> "Cannot build next to a Home Hut (k <= 1) — place at least 2 hexes away."
            selectedKind == "farm" && !isFarmland -> "Farms can only be built on farmland hexes."
            selectedKind == "workshop" && !isWorkshopTerrain -> "Workshops can only be built on forest or urban hexes."
            selectedKind == "academy" && !isAcademyTerrain -> "Academies can only be built on urban or park hexes."
            selectedKind == "harbor" && !isHarborWaterOk -> "Requires an adjacent major water hex (lake, pond, or wide canal — highlighted on map)."
            else -> null
        }
        val marketBlockedReason = when {
            !isMarketSelected -> null
            hex.marketSpacingBlocked -> "Too close: another Market already exists within 3 hexes."
            !hex.marketCommercialOk -> "Requires a shop within 2 hexes (highlighted on map)."
            else -> null
        }
        val canAffordMarket = !isMarketSelected || (
            player?.resources?.canAfford(selectedSpec.cost) == true &&
                (player.coins >= selectedSpec.coinCost)
            )
        Text(
            text = when {
                isInRange -> "Start Co-op Structure"
                !hasVerifiedLocation -> "Start Co-op Structure (GPS verification needed)"
                else -> "Start Co-op Structure (Move closer to build)"
            },
            style = MaterialTheme.typography.titleMedium,
            fontWeight = FontWeight.SemiBold,
        )
        Text(
            text = "Tap a blueprint to preview its build radius ring on the map:",
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.72f),
        )
        val requiredTechForKind: (String) -> Pair<String, String>? = { kind ->
            when (kind) {
                "farm" -> "agriculture" to "Agriculture"
                "workshop" -> "masonry" to "Masonry"
                "academy" -> "scouting" to "Scouting"
                "harbor" -> "currency_guilds" to "Currency & Guilds"
                "outpost" -> "masonry" to "Masonry"
                "market" -> "currency_guilds" to "Currency & Guilds"
                "monument" -> "grand_architecture" to "Grand Architecture"
                "tavern" -> "harvest_festivals" to "Harvest Festivals"
                "power_plant" -> "steam_workshops" to "Steam Workshops"
                else -> null
            }
        }
        val unlockedTechs = player?.unlockedTechs?.toSet().orEmpty()
        val selectedTechReq = requiredTechForKind(selectedKind)
        val selectedTechLocked = selectedTechReq != null && selectedTechReq.first !in unlockedTechs
        val rows = listOf(
            listOf("watchtower", "outpost"),
            listOf("warehouse", "farm"),
            listOf("workshop", "academy"),
            listOf("harbor", "monument"),
            listOf("market", "power_plant"),
            listOf("tavern"),
        )
        for (rowKinds in rows) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                for (kind in rowKinds) {
                    val spec = StructureBlueprints.specs.getValue(kind)
                    val techReq = requiredTechForKind(kind)
                    val techLocked = techReq != null && techReq.first !in unlockedTechs
                    val cardEnabled = when (kind) {
                        "farm" -> isFarmland
                        "workshop" -> isWorkshopTerrain
                        "academy" -> isAcademyTerrain
                        else -> true
                    }
                    val selected = spec.kind == selectedKind && cardEnabled
                    val marketOk = kind != "market" || (hex.marketCommercialOk && !hex.marketSpacingBlocked)
                    val harborOk = kind != "harbor" || isHarborWaterOk
                    Card(
                        onClick = { onPreviewBuildKind(spec.kind) },
                        enabled = cardEnabled,
                        border = if (selected) {
                            BorderStroke(2.dp, MaterialTheme.colorScheme.primary)
                        } else {
                            BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant)
                        },
                        colors = CardDefaults.cardColors(
                            containerColor = when {
                                !cardEnabled -> MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.5f)
                                techLocked -> MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.72f)
                                selected -> MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.45f)
                                else -> MaterialTheme.colorScheme.surface
                            },
                        ),
                        modifier = Modifier.weight(1f),
                    ) {
                        Column(modifier = Modifier.padding(10.dp), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(6.dp),
                            ) {
                                Image(
                                    painter = painterResource(structureDrawableRes(spec.kind, "active", 1)),
                                    contentDescription = spec.label,
                                    modifier = Modifier.size(22.dp),
                                )
                                Text(spec.label, fontWeight = FontWeight.Bold, style = MaterialTheme.typography.labelLarge)
                            }
                            Text(
                                text = "W:${spec.cost.wood} S:${spec.cost.stone}" +
                                    (if (spec.cost.food > 0) " F:${spec.cost.food}" else "") +
                                    (if (spec.coinCost > 0) " C:${spec.coinCost}" else ""),
                                style = MaterialTheme.typography.labelSmall,
                            )
                            Text(
                                text = when {
                                    !cardEnabled && kind == "farm" -> "Farmland only"
                                    !cardEnabled && kind == "workshop" -> "Forest / Urban"
                                    !cardEnabled && kind == "academy" -> "Urban / Park"
                                    techLocked -> "Tech: ${techReq!!.second}"
                                    kind == "harbor" && !isHarborWaterOk -> "Major water hex only"
                                    kind == "harbor" -> "Waterfront OK"
                                    kind == "market" && hex.marketSpacingBlocked -> "Too close (<4 hexes)"
                                    kind == "market" && !hex.marketCommercialOk -> "Near shop (k<=2)"
                                    kind == "market" -> "Charter (instant)"
                                    else -> "Radius ${spec.buildRadius}"
                                },
                                style = MaterialTheme.typography.labelSmall,
                                color = if (!cardEnabled || !marketOk || !harborOk || techLocked) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.primary,
                            )
                        }
                    }
                }
            }
        }
        Surface(
            color = Color(0xFFFFF8E8),
            shape = MaterialTheme.shapes.small,
            border = BorderStroke(1.dp, Color(0xFFD4A359)),
            modifier = Modifier.fillMaxWidth(),
        ) {
            Row(
                modifier = Modifier.padding(horizontal = 10.dp, vertical = 6.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                Text(
                    text = "${selectedSpec.label} perks: ${blueprintPerksSummary(selectedKind)}",
                    style = MaterialTheme.typography.labelSmall,
                    color = Color(0xFF3E2A1A),
                    fontWeight = FontWeight.Medium,
                    modifier = Modifier.weight(1f),
                )
                var showBpGuide by remember(selectedKind) { mutableStateOf(false) }
                IconButton(onClick = { showBpGuide = true }, modifier = Modifier.size(24.dp)) {
                    Icon(Icons.Outlined.Info, contentDescription = "Blueprint info", tint = MaterialTheme.colorScheme.primary, modifier = Modifier.size(18.dp))
                }
                if (showBpGuide) {
                    FieldGuideDialog(entry = fieldGuideForStructure(selectedKind, 1), onDismiss = { showBpGuide = false })
                }
            }
        }
        if (selectedKind == "harbor" && isHarborWaterOk) {
            Text(
                text = "Adjacent to a major water hex — Canal Pier can be placed here.",
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.primary,
            )
        }
        if (selectedTerrainBlockedReason != null) {
            Text(
                text = selectedTerrainBlockedReason,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.error,
                fontWeight = FontWeight.SemiBold,
            )
        }
        if (marketBlockedReason != null) {
            Text(
                text = marketBlockedReason,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.error,
                fontWeight = FontWeight.SemiBold,
            )
        }
        if (selectedTechLocked) {
            Button(
                onClick = onOpenTechTree,
                modifier = Modifier.fillMaxWidth(),
            ) {
                Text("Open Tech Tree — Research ${selectedTechReq!!.second}")
            }
        } else {
            Button(
                onClick = {
                    haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                    onBuild(selectedKind)
                },
                enabled = !isBusy && isInRange &&
                    selectedTerrainBlockedReason == null &&
                    marketBlockedReason == null &&
                    canAffordMarket,
                modifier = Modifier.fillMaxWidth(),
            ) {
                Text(
                    when {
                        !hasVerifiedLocation -> "Verify GPS to build (walk 15m or Settings → Recover Location)"
                        !isInRange -> "Move closer to build"
                        selectedTerrainBlockedReason != null -> "Cannot build ${selectedSpec.label} here"
                        isMarketSelected && marketBlockedReason != null -> "Cannot charter Market here"
                        isMarketSelected && !canAffordMarket -> "Need ${selectedSpec.cost.wood}W • ${selectedSpec.cost.stone}S • ${selectedSpec.coinCost} Coins"
                        isMarketSelected -> "Charter Market (${selectedSpec.cost.wood}W • ${selectedSpec.cost.stone}S • ${selectedSpec.coinCost} Coins)"
                        else -> "Start ${selectedSpec.label} (Radius ${selectedSpec.buildRadius})"
                    },
                )
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun ResourceIconRow(
    label: String,
    resources: Resources,
    available: Resources? = null,
) {
    val entries = buildList {
        if (resources.food > 0) add(Triple(R.drawable.hud_food, resources.food, available == null || available.food >= resources.food))
        if (resources.wood > 0) add(Triple(R.drawable.hud_wood, resources.wood, available == null || available.wood >= resources.wood))
        if (resources.stone > 0) add(Triple(R.drawable.hud_stone, resources.stone, available == null || available.stone >= resources.stone))
        if (resources.science > 0) add(Triple(R.drawable.hud_science, resources.science, available == null || available.science >= resources.science))
    }
    FlowRow(
        horizontalArrangement = Arrangement.spacedBy(10.dp),
        verticalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        Text(
            text = label,
            style = MaterialTheme.typography.bodySmall,
            fontWeight = FontWeight.SemiBold,
            color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.78f),
        )
        if (entries.isEmpty()) {
            Text("None", style = MaterialTheme.typography.bodySmall)
        } else {
            for ((iconRes, amount, ok) in entries) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(3.dp),
                ) {
                    Image(
                        painter = painterResource(iconRes),
                        contentDescription = null,
                        modifier = Modifier.size(16.dp),
                    )
                    Text(
                        text = amount.toString(),
                        style = MaterialTheme.typography.bodySmall,
                        fontWeight = FontWeight.SemiBold,
                        color = if (ok) Color(0xFF1E221D) else MaterialTheme.colorScheme.error,
                    )
                }
            }
        }
    }
}

internal fun structureDrawableRes(kind: String, status: String, level: Int = 1): Int {
    if (status != "active") return R.drawable.struct_building
    return when (kind) {
        "hut" -> when {
            level >= 6 -> R.drawable.struct_hut_lv6
            level == 5 -> R.drawable.struct_hut_lv5
            level == 4 -> R.drawable.struct_hut_lv4
            level == 3 -> R.drawable.struct_hut_lv3
            level == 2 -> R.drawable.struct_hut_lv2
            else -> R.drawable.struct_hut
        }
        "farm" -> when {
            level >= 3 -> R.drawable.struct_farm_lv3
            level == 2 -> R.drawable.struct_farm_lv2
            else -> R.drawable.struct_farm
        }
        "workshop" -> when {
            level >= 3 -> R.drawable.struct_workshop_lv3
            level == 2 -> R.drawable.struct_workshop_lv2
            else -> R.drawable.struct_workshop_lv1
        }
        "warehouse" -> if (level >= 2) R.drawable.struct_warehouse_lv2 else R.drawable.struct_warehouse_lv1
        "power_plant" -> when {
            level >= 4 -> R.drawable.struct_power_lv4
            level == 3 -> R.drawable.struct_power_lv3
            level == 2 -> R.drawable.struct_power_lv2
            else -> R.drawable.struct_power_lv1
        }
        "academy" -> when {
            level >= 3 -> R.drawable.struct_academy_lv3
            level == 2 -> R.drawable.struct_academy_lv2
            else -> R.drawable.struct_academy_lv1
        }
        "harbor" -> when {
            level >= 3 -> R.drawable.struct_harbor_lv3
            level == 2 -> R.drawable.struct_harbor_lv2
            else -> R.drawable.struct_harbor_lv1
        }
        "market" -> when {
            level >= 3 -> R.drawable.struct_market_lv3
            level == 2 -> R.drawable.struct_market_lv2
            else -> R.drawable.struct_market
        }
        "tavern" -> when {
            level >= 3 -> R.drawable.struct_tavern_lv3
            level == 2 -> R.drawable.struct_tavern_lv2
            else -> R.drawable.struct_tavern_lv1
        }
        "outpost" -> when {
            level >= 3 -> R.drawable.struct_outpost_lv3
            level == 2 -> R.drawable.struct_outpost_lv2
            else -> R.drawable.struct_outpost
        }
        "monument" -> when {
            level >= 3 -> R.drawable.struct_monument_lv3
            level == 2 -> R.drawable.struct_monument_lv2
            else -> R.drawable.struct_monument
        }
        else -> when {
            level >= 3 -> R.drawable.struct_watchtower_lv3
            level == 2 -> R.drawable.struct_watchtower_lv2
            else -> R.drawable.struct_watchtower
        }
    }
}

private data class StructureUpgradeUiSpec(
    val title: String,
    val requiredTech: String,
    val requiredTechTitle: String,
    val cost: Resources,
    val coinCost: Int = 0,
)

private fun nextStructureUpgradeSpec(kind: String, currentLevel: Int): StructureUpgradeUiSpec? = when (kind to currentLevel + 1) {
    "farm" to 2 -> StructureUpgradeUiSpec("Windmill Estate", "irrigation", "Irrigation", Resources(wood = 55, stone = 35))
    "farm" to 3 -> StructureUpgradeUiSpec("Greenhouse Complex", "steam_workshops", "Steam & Workshops", Resources(wood = 85, stone = 65), 25)
    "workshop" to 2 -> StructureUpgradeUiSpec("Steam Factory", "steam_workshops", "Steam & Workshops", Resources(wood = 60, stone = 50), 20)
    "workshop" to 3 -> StructureUpgradeUiSpec("Solar Fab", "electric_mobility", "Electric Mobility", Resources(wood = 90, stone = 80), 40)
    "warehouse" to 2 -> StructureUpgradeUiSpec("Grand Depot", "masonry", "Masonry", Resources(wood = 60, stone = 45), 15)
    "academy" to 2 -> StructureUpgradeUiSpec("Grand University", "antiquities", "Antiquities", Resources(wood = 65, stone = 65), 25)
    "academy" to 3 -> StructureUpgradeUiSpec("Research Institute", "research_university", "Research University", Resources(wood = 100, stone = 100), 50)
    "market" to 2 -> StructureUpgradeUiSpec("Guild Exchange", "banking", "Banking", Resources(wood = 60, stone = 50), 30)
    "market" to 3 -> StructureUpgradeUiSpec("World Exchange", "telegraph_exchange", "Telegraph & Exchange", Resources(wood = 95, stone = 85), 60)
    "harbor" to 2 -> StructureUpgradeUiSpec("Canal Lock & Tollhouse", "banking", "Banking", Resources(wood = 60, stone = 45), 20)
    "harbor" to 3 -> StructureUpgradeUiSpec("Hydro Grid", "arcology_grid", "Arcology & Smart Grid", Resources(wood = 95, stone = 80), 45)
    "watchtower" to 2 -> StructureUpgradeUiSpec("Stone Keep", "grand_architecture", "Grand Architecture", Resources(wood = 45, stone = 45))
    "watchtower" to 3 -> StructureUpgradeUiSpec("Radar Tower", "regional_radar", "Regional Radar", Resources(wood = 70, stone = 75), 30)
    "outpost" to 2 -> StructureUpgradeUiSpec("Walled Burgh", "urban_planning", "Urban Planning", Resources(food = 40, wood = 75, stone = 65), 25)
    "outpost" to 3 -> StructureUpgradeUiSpec("Rail Station", "railways", "Railways", Resources(food = 60, wood = 110, stone = 95), 50)
    "monument" to 2 -> StructureUpgradeUiSpec("Civic Cathedral", "urban_planning", "Urban Planning", Resources(food = 50, wood = 85, stone = 110), 40)
    "monument" to 3 -> StructureUpgradeUiSpec("Horizon Spire", "horizon_spire", "Horizon Spire", Resources(food = 100, wood = 160, stone = 180), 120)
    "tavern" to 2 -> StructureUpgradeUiSpec("Grand Tavern", "urban_planning", "Urban Planning", Resources(food = 30, wood = 70, stone = 55), 30)
    "tavern" to 3 -> StructureUpgradeUiSpec("Wayfarer's Guildhall", "telegraph_exchange", "Telegraph & Exchange", Resources(food = 45, wood = 105, stone = 85), 60)
    "power_plant" to 2 -> StructureUpgradeUiSpec("Coal Power Station", "electric_mobility", "Electric Mobility", Resources(wood = 70, stone = 70, coal = 15), 35)
    "power_plant" to 3 -> StructureUpgradeUiSpec("Solar Array & Battery", "arcology_grid", "Arcology & Smart Grid", Resources(wood = 85, stone = 95, coal = 30), 60)
    "power_plant" to 4 -> StructureUpgradeUiSpec("Starlight Core", "master_architect", "Master Architect", Resources(wood = 120, stone = 140, coal = 50), 120)
    else -> null
}

internal fun findingDrawableRes(kind: String): Int = when (kind) {
    "rare_relic" -> R.drawable.relic_golden_crown_pin
    "ancient_ruin" -> R.drawable.relic_ancient_ruin_pedestal
    else -> R.drawable.relic_treasure_chest
}

internal fun resourceNodeDrawableRes(resourceNode: String?): Int = when (resourceNode) {
    "tree_oak" -> R.drawable.res_tree_oak
    "tree_pine" -> R.drawable.res_tree_pine
    "rock_boulder" -> R.drawable.res_rock_boulder
    "rock_quarry" -> R.drawable.res_rock_quarry
    "ore_coal" -> R.drawable.res_ore_coal
    "food_wheat" -> R.drawable.res_food_wheat
    "food_berries" -> R.drawable.res_food_berries
    "food_cow" -> R.drawable.res_food_cow
    "food_fish" -> R.drawable.res_food_fish
    "civic_study" -> R.drawable.res_science_study
    else -> R.drawable.res_harvest_ready
}

internal fun resourceNodeTitle(resourceNode: String?): String = when (resourceNode) {
    "tree_oak" -> "Oak Grove"
    "tree_pine" -> "Pine Thicket"
    "rock_boulder" -> "Stone Outcrop"
    "rock_quarry" -> "Limestone Quarry"
    "ore_coal" -> "Coal Seam"
    "food_wheat" -> "Golden Wheat Field"
    "food_cow" -> "Dairy Pasture"
    "food_berries" -> "Berry Thicket"
    "food_fish" -> "Canal Fishing Spot"
    "civic_study" -> "Civic Study Spot"
    else -> "Resource Node"
}

internal fun resourceNodeVerb(resourceNode: String?): String = when (resourceNode) {
    "tree_oak" -> "Chop Oak Timber"
    "tree_pine" -> "Chop Pine Timber"
    "rock_boulder" -> "Mine Boulders"
    "rock_quarry" -> "Mine Quarry"
    "ore_coal" -> "Mine Coal Seam"
    "food_wheat" -> "Reap Wheat"
    "food_cow" -> "Tend Herd"
    "food_berries" -> "Forage Berries"
    "food_fish" -> "Cast Fishing Line"
    "civic_study" -> "Study Archives"
    else -> "Harvest Node"
}

internal fun isStructureLifecycleOwner(structure: StructureDto, playerId: String): Boolean {
    if (structure.kind == "hut") return structure.builderId == playerId
    val funders = structure.contributors.filter { (it.wood + it.stone + it.food) > 0 }
    if (funders.size == 1) return funders.first().playerId == playerId
    val ownerId = structure.stewardId?.takeIf { it.isNotBlank() } ?: structure.builderId
    return ownerId == playerId
}

internal fun isStructureMajorOwner(structure: StructureDto, playerId: String): Boolean {
    if (structure.kind == "hut") return structure.builderId == playerId
    val funders = structure.contributors.filter { (it.wood + it.stone + it.food) > 0 }
    if (funders.isEmpty()) return structure.builderId == playerId
    val major = funders.maxWithOrNull(
        compareBy<StructureShareDto>(
            { it.wood + it.stone + it.food + it.granaryFoodFed * 1.5 },
            { it.wood + it.stone + it.food },
        ).thenByDescending { it.playerId },
    )
    return major?.playerId == playerId
}

internal fun housingPopForStructure(kind: String, level: Int): Int = when (kind) {
    "hut" -> when {
        level >= 6 -> 18
        level == 5 -> 13
        level == 4 -> 9
        level == 3 -> 6
        level == 2 -> 4
        else -> 2
    }
    "outpost" -> when {
        level >= 3 -> 8
        level == 2 -> 5
        else -> 3
    }
    "market", "monument" -> when {
        level >= 3 -> 6
        level == 2 -> 4
        else -> 2
    }
    "tavern" -> when {
        level >= 3 -> 6
        level == 2 -> 4
        else -> 2
    }
    "farm" -> when {
        level >= 3 -> 5
        level == 2 -> 3
        else -> 2
    }
    "workshop", "academy", "harbor" -> when {
        level >= 3 -> 3
        level == 2 -> 2
        else -> 1
    }
    else -> 0
}

internal fun homeTierPerksSummary(level: Int): String = when (level) {
    2 -> "+4 Pop • +25% Supply Cart inside k=5 & Remote Logistics"
    3 -> "+6 Pop • Relic Slot #1 & build reach k=12"
    4 -> "+9 Pop • Relic Slot #2 & Wayfarer's Beacon (+10% Era aura)"
    5 -> "+13 Pop • Backpack 800 • Relic Slot #3 • Reach k=14 • Stride k=8 (8⚡)"
    6 -> "+18 Pop • Backpack 1,000 • Relic Slot #4 • Reach k=16 • 45m Beacon (15⚡)"
    else -> "+2 Pop • 5-hex vision & 8-hex personal territory anchor"
}

private fun formatResources(r: Resources): String {
    val parts = buildList {
        if (r.food > 0) add("Food ${r.food}")
        if (r.wood > 0) add("Wood ${r.wood}")
        if (r.stone > 0) add("Stone ${r.stone}")
        if (r.coal > 0) add("Coal ${r.coal}")
        if (r.science > 0) add("Science ${r.science}")
    }
    return if (parts.isEmpty()) "None" else parts.joinToString(" • ")
}

internal fun blueprintPerksSummary(kind: String): String {
    val pop = housingPopForStructure(kind, 1)
    val popPrefix = if (pop > 0) "+$pop Pop • " else ""
    val body = when (kind) {
        "watchtower" -> "Vision k=2 • Reach k=8 • Frontier +50 Era"
        "outpost" -> "Vision k=3 • Reach k=12 • +150 Granary Cap"
        "farm" -> "Farmland • +2.0 Food/hr (60h cap) • Steward +20%"
        "workshop" -> "Forest/Urban • +1.5W +1.0S / hr (72h cap)"
        "warehouse" -> "Private per-player locker • Lv.1: 600 • Lv.2: 1,200"
        "academy" -> "Urban/Park • +0.8 Science/hr (72h cap)"
        "harbor" -> "Near major water • +1.2 Food +0.4 Coins/hr"
        "market" -> "Near shop • P2P trade, NPC vendor & 10% tax"
        "monument" -> "Reach k=25 • +250 Granary Cap • Festivals"
        "tavern" -> "Public path, k>3 from Homes • +4c/visitor (+1c/+2 Era walker)"
        "power_plant" -> "Vision k=2 • Reach k=5 • +15⚡ (Lv.1) to +120⚡ (Lv.4)"
        else -> "Expands faction territory & vision"
    }
    return "$popPrefix$body"
}

internal fun structureUpgradePerksSummary(kind: String, nextLevel: Int): String {
    val mult = if (nextLevel >= 3) "2.3×" else "1.6×"
    val pop = housingPopForStructure(kind, nextLevel)
    val popPrefix = if (pop > 0) "+$pop Pop • " else ""
    val body = when (kind) {
        "farm" -> if (nextLevel == 2) "Vision k=2, Reach k=5, $mult output" else "Reach k=6, $mult output"
        "workshop", "academy", "harbor" -> "$mult hourly output & wider reach"
        "warehouse" -> "1,200 per-player locker capacity & reach k=5"
        "watchtower" -> if (nextLevel == 2) "Vision k=3, Reach k=10" else "Vision k=5, Reach k=12"
        "outpost" -> if (nextLevel == 2) "Vision k=4, Reach k=15" else "Vision k=5, Reach k=18"
        "market" -> if (nextLevel == 2) "Vision k=3, Reach k=6" else "Vision k=3, Reach k=8"
        "monument" -> if (nextLevel == 2) "Vision k=3, Reach k=28" else "Vision k=5, Reach k=32"
        "tavern" -> if (nextLevel == 2) "Vision k=3, Reach k=6 • +7c/visitor" else "Vision k=3, Reach k=8 • +10c/visitor (6⚡)"
        "power_plant" -> when (nextLevel) {
            2 -> "+35⚡ Coal Station (1 Coal = 3h)"
            3 -> "+60⚡ Amsterdam Solar + 240⚡·h Battery"
            else -> "+120⚡ 24/7 + 400⚡·h Battery"
        }
        else -> "Improved perks & wider reach"
    }
    return "$popPrefix$body"
}

@Composable
private fun AmountStepperRow(
    label: String,
    value: Int,
    max: Int,
    onChange: (Int) -> Unit,
) {
    Row(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(
            text = "$label: $value / $max",
            style = MaterialTheme.typography.labelMedium,
            fontWeight = FontWeight.SemiBold,
            modifier = Modifier.weight(1f),
        )
        Row(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
            OutlinedButton(
                onClick = { onChange((value - 5).coerceAtLeast(0)) },
                enabled = value > 0,
                contentPadding = PaddingValues(horizontal = 7.dp, vertical = 2.dp),
            ) { Text("-5", style = MaterialTheme.typography.labelSmall) }
            OutlinedButton(
                onClick = { onChange((value + 5).coerceAtMost(max)) },
                enabled = value < max,
                contentPadding = PaddingValues(horizontal = 7.dp, vertical = 2.dp),
            ) { Text("+5", style = MaterialTheme.typography.labelSmall) }
            OutlinedButton(
                onClick = { onChange((value + 25).coerceAtMost(max)) },
                enabled = value < max,
                contentPadding = PaddingValues(horizontal = 7.dp, vertical = 2.dp),
            ) { Text("+25", style = MaterialTheme.typography.labelSmall) }
            OutlinedButton(
                onClick = { onChange(max) },
                enabled = value < max,
                contentPadding = PaddingValues(horizontal = 7.dp, vertical = 2.dp),
            ) { Text("Max", style = MaterialTheme.typography.labelSmall) }
        }
    }
}

private fun approxMeters(lat1: Double, lon1: Double, lat2: Double, lon2: Double): Double {
    val rad = kotlin.math.PI / 180.0
    val dLat = (lat2 - lat1) * rad
    val dLon = (lon2 - lon1) * rad
    val a = kotlin.math.sin(dLat / 2) * kotlin.math.sin(dLat / 2) +
        kotlin.math.cos(lat1 * rad) * kotlin.math.cos(lat2 * rad) *
        kotlin.math.sin(dLon / 2) * kotlin.math.sin(dLon / 2)
    return 6_371_000.0 * 2.0 * kotlin.math.atan2(kotlin.math.sqrt(a), kotlin.math.sqrt((1.0 - a).coerceAtLeast(0.0)))
}
