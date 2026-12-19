package nl.yurick.civ.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import nl.yurick.civ.data.FactionEconomyDto
import nl.yurick.civ.data.FindingDto
import nl.yurick.civ.data.HexDto
import nl.yurick.civ.data.HomeTierInfoDto
import nl.yurick.civ.data.PlayerProfile
import nl.yurick.civ.data.RelicItemDto
import nl.yurick.civ.data.Resources
import nl.yurick.civ.data.SlottedRelicDto
import nl.yurick.civ.data.StructureBlueprints
import nl.yurick.civ.data.StructureDto
import nl.yurick.civ.data.TerritoryDto
import kotlin.math.ceil

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ActionSheetHost(
    sheet: SelectedSheet?,
    player: PlayerProfile?,
    inRangeH3: Set<String>,
    structuresOnHex: Map<String, StructureDto>,
    territory: TerritoryDto,
    factionEconomy: FactionEconomyDto?,
    availableRelics: List<RelicItemDto>,
    slottedRelics: List<SlottedRelicDto>,
    homeTier: HomeTierInfoDto?,
    previewBuildKind: String?,
    isBusy: Boolean,
    onDismiss: () -> Unit,
    onPreviewBuildKind: (String?) -> Unit,
    onClaimFinding: (String) -> Unit,
    onHarvestHex: (String) -> Unit,
    onCreateStructure: (h3Index: String, kind: String) -> Unit,
    onContributeStructure: (String) -> Unit,
    onHarvestFarm: (String) -> Unit,
    onDepositFood: (String, Int) -> Unit,
    onUpgradeHome: () -> Unit,
    onSlotRelic: (slotIndex: Int, findingClaimId: String) -> Unit,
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
            when (sheet) {
                is SelectedSheet.Finding -> FindingSheetContent(
                    finding = sheet.finding,
                    isInRange = sheet.finding.h3Index in inRangeH3,
                    isBusy = isBusy,
                    onClaim = { onClaimFinding(sheet.finding.id) },
                )
                is SelectedSheet.Structure -> StructureSheetContent(
                    structure = sheet.structure,
                    player = player,
                    territory = territory,
                    factionEconomy = factionEconomy,
                    availableRelics = availableRelics,
                    slottedRelics = slottedRelics,
                    homeTier = homeTier,
                    isInRange = sheet.structure.h3Index in inRangeH3,
                    isBusy = isBusy,
                    onContribute = { onContributeStructure(sheet.structure.id) },
                    onHarvestFarm = { onHarvestFarm(sheet.structure.id) },
                    onDepositFood = { amt -> onDepositFood(sheet.structure.id, amt) },
                    onUpgradeHome = onUpgradeHome,
                    onSlotRelic = onSlotRelic,
                )
                is SelectedSheet.Hex -> HexSheetContent(
                    hex = sheet.hex,
                    player = player,
                    territory = territory,
                    previewBuildKind = previewBuildKind,
                    isInRange = sheet.hex.h3Index in inRangeH3,
                    existingStructure = structuresOnHex.values.firstOrNull { it.h3Index == sheet.hex.h3Index },
                    isBusy = isBusy,
                    onHarvest = { onHarvestHex(sheet.hex.h3Index) },
                    onPreviewBuildKind = onPreviewBuildKind,
                    onBuild = { kind -> onCreateStructure(sheet.hex.h3Index, kind) },
                    onOpenStructure = onContributeStructure,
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
    Text(
        text = finding.title,
        style = MaterialTheme.typography.titleLarge,
        fontWeight = FontWeight.Bold,
    )
    val modeLabel = if (finding.claimMode == "exclusive") "Exclusive (First-Come)" else "Co-op (Per Player)"
    Text(
        text = "${finding.kind.replace('_', ' ').uppercase()} • $modeLabel",
        style = MaterialTheme.typography.labelLarge,
        color = MaterialTheme.colorScheme.secondary,
    )
    Text("Reward: ${formatResources(finding.reward)}")
    Button(
        onClick = onClaim,
        enabled = !isBusy && isInRange,
        modifier = Modifier.fillMaxWidth(),
    ) {
        Text(if (isInRange) "Claim Finding" else "Move closer to claim")
    }
}

@Composable
private fun StructureSheetContent(
    structure: StructureDto,
    player: PlayerProfile?,
    territory: TerritoryDto,
    factionEconomy: FactionEconomyDto?,
    availableRelics: List<RelicItemDto>,
    slottedRelics: List<SlottedRelicDto>,
    homeTier: HomeTierInfoDto?,
    isInRange: Boolean,
    isBusy: Boolean,
    onContribute: () -> Unit,
    onHarvestFarm: () -> Unit,
    onDepositFood: (Int) -> Unit,
    onUpgradeHome: () -> Unit,
    onSlotRelic: (slotIndex: Int, findingClaimId: String) -> Unit,
) {
    val isOwnHome = structure.kind == "hut" && player != null && structure.builderId == player.id
    val displayName = when (structure.kind) {
        "hut" -> when {
            structure.level >= 4 -> "Citadel (Lv.4)"
            structure.level == 3 -> "Lodge (Lv.3)"
            structure.level == 2 -> "Homestead (Lv.2)"
            else -> "Home Hut (Lv.1)"
        }
        "farm" -> "Polder Farm"
        else -> structure.kind.replaceFirstChar { it.uppercase() }
    }
    Text(
        text = displayName,
        style = MaterialTheme.typography.titleLarge,
        fontWeight = FontWeight.Bold,
    )
    Text(
        text = "Status: ${structure.status.replace('_', ' ')} • Vision ${structure.visionRadius} • Build radius ${structure.buildRadius}",
        style = MaterialTheme.typography.bodyMedium,
    )
    if (structure.status == "active") {
        val connectionLabel = when {
            structure.kind == "hut" && structure.level >= 4 ->
                "Citadel • 5-hex vision, ${structure.buildRadius}-hex build reach & Wayfarer's Beacon"
            structure.kind == "hut" && structure.level == 3 ->
                "Lodge • 5-hex vision, ${structure.buildRadius}-hex build reach & Relic Slot #1"
            structure.kind == "hut" && structure.level == 2 ->
                "Homestead • +25% Neighborhood Stride & Remote Logistics (${structure.buildRadius}-hex)"
            structure.kind == "hut" ->
                "Home anchor • Grants 5-hex vision & ${structure.buildRadius}-hex territory"
            structure.connected -> "Connected to Home • Territory & vision perks active"
            else -> "Orphaned • Reconnect to Home to restore perks"
        }
        Text(
            text = connectionLabel,
            style = MaterialTheme.typography.bodySmall,
            color = if (structure.connected) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.error,
        )
    }
    Text("Cost: ${formatResources(structure.cost)}")
    Text("Progress: ${formatResources(structure.progress)}")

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
            text = "Farm Silo: $available / $cap Food (+${String.format("%.1f", rate)}/hr)",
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
            onClick = onHarvestFarm,
            enabled = !isBusy && isInRange && available >= 1,
            modifier = Modifier.fillMaxWidth(),
        ) {
            Text(harvestLabel)
        }
    }

    if (isOwnHome && structure.status == "active" && player != null) {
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
                text = "Citadel (Lv.4) max tier reached — both Relic Display Slots and Wayfarer's Beacon unlocked.",
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.primary,
                fontWeight = FontWeight.SemiBold,
            )
        } else {
            val hasSci = player.resources.science >= tier.nextScienceCost
            val hasRelics = totalRelicsOwned >= tier.nextRelicCount && rareOwned >= tier.nextMinRareRelics
            val rareNote = if (tier.nextMinRareRelics > 0) " (min ${tier.nextMinRareRelics} rare)" else ""
            Text(
                text = "Next: Lv.$nextLevel ${tier.nextTitle} • Cost: ${tier.nextScienceCost} Science + ${tier.nextRelicCount} Relic(s)$rareNote",
                style = MaterialTheme.typography.bodySmall,
            )
            val upgradeLabel = when {
                !isInRange -> "Walk closer (k <= 1) to Upgrade HQ"
                !hasSci -> "Need ${tier.nextScienceCost} Science"
                !hasRelics -> "Need ${tier.nextRelicCount} Relic(s)$rareNote"
                else -> "Upgrade to ${tier.nextTitle} (+25 Era)"
            }
            Button(
                onClick = onUpgradeHome,
                enabled = !isBusy && isInRange && hasSci && hasRelics,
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
        for (slotIdx in listOf(1, 2)) {
            val unlockLevel = if (slotIdx == 1) 3 else 4
            val unlocked = structure.level >= unlockLevel
            val mounted = slottedRelics.firstOrNull { it.slotIndex == slotIdx }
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
                    }
                    if (unlocked) {
                        OutlinedButton(
                            onClick = { pickingSlot = if (pickingSlot == slotIdx) null else slotIdx },
                            enabled = !isBusy && isInRange && availableRelics.isNotEmpty(),
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            Text(
                                when {
                                    !isInRange -> "Walk to Home (k <= 1) to manage slot"
                                    availableRelics.isEmpty() -> "No unconsumed Relics available"
                                    pickingSlot == slotIdx -> "Hide Relic Picker"
                                    mounted != null -> "Swap Relic (24h cooldown)"
                                    else -> "Choose Relic to Mount"
                                },
                            )
                        }
                        if (pickingSlot == slotIdx && isInRange) {
                            for (relic in availableRelics) {
                                Button(
                                    onClick = {
                                        pickingSlot = null
                                        onSlotRelic(slotIdx, relic.claimId)
                                    },
                                    enabled = !isBusy,
                                    modifier = Modifier.fillMaxWidth(),
                                ) {
                                    val tag = if (relic.kind == "rare_relic") "RARE" else "Ruin"
                                    Text("[$tag] ${relic.title} — ${relic.buffName}")
                                }
                            }
                        }
                    }
                }
            }
        }
    }

    if (structure.status == "active" && factionEconomy != null && player != null) {
        HorizontalDivider(modifier = Modifier.padding(vertical = 2.dp))
        Text(
            text = "Faction Granary: ${factionEconomy.granaryFood.toInt()} / ${factionEconomy.granaryCap} Food",
            style = MaterialTheme.typography.titleSmall,
            fontWeight = FontWeight.SemiBold,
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
                            onClick = { onDepositFood(amt) },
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
        val offer = player.resources.clampToRemaining(structure.cost, structure.progress)
        val inTerritory = territory.hasHome && structure.inTerritory
        val remoteLogistics = player.homeLevel >= 2 && structure.inHomeRange
        val canReach = isInRange || remoteLogistics
        val buttonLabel = when {
            !territory.hasHome -> "Build your Home Hut first"
            !structure.inTerritory -> "Outside your territory"
            !canReach -> "Walk closer (k <= 1) or upgrade Home to Lv.2"
            offer.hasPositive() ->
                if (!isInRange && remoteLogistics) "Remote Contribute (${formatResources(offer)})"
                else "Contribute (${formatResources(offer)})"
            else -> "Need more Wood / Stone / Food"
        }
        Button(
            onClick = onContribute,
            enabled = !isBusy && inTerritory && canReach && offer.hasPositive(),
            modifier = Modifier.fillMaxWidth(),
        ) {
            Text(buttonLabel)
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
    existingStructure: StructureDto?,
    isBusy: Boolean,
    onHarvest: () -> Unit,
    onPreviewBuildKind: (String?) -> Unit,
    onBuild: (String) -> Unit,
    onOpenStructure: (String) -> Unit,
) {
    Text(
        text = "${hex.terrainType.replaceFirstChar { it.uppercase() }} Hex",
        style = MaterialTheme.typography.titleLarge,
        fontWeight = FontWeight.Bold,
    )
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

    val node = hex.resourceNode
    if (!node.isNullOrBlank()) {
        val (nodeTitle, verb) = when (node) {
            "tree_oak" -> "Oak Grove" to "Chop Oak Timber"
            "tree_pine" -> "Pine Thicket" to "Chop Pine Timber"
            "rock_boulder" -> "Stone Outcrop" to "Mine Boulders"
            "rock_quarry" -> "Limestone Quarry" to "Mine Quarry"
            "food_wheat" -> "Golden Wheat Field" to "Reap Wheat"
            "food_cow" -> "Dairy Pasture" to "Tend Herd"
            "food_berries" -> "Berry Thicket" to "Forage Berries"
            "food_fish" -> "Canal Fishing Spot" to "Cast Fishing Line"
            "civic_study" -> "Civic Study Spot" to "Study Archives"
            else -> "Resource Node" to "Harvest Node"
        }
        Text(
            text = "Node: $nodeTitle",
            style = MaterialTheme.typography.titleMedium,
            fontWeight = FontWeight.SemiBold,
        )
        if (node == "food_fish") {
            Text("Random luck catch: Fish, drifted loot, or a Golden Koi!")
        } else {
            Text("Yields: ${formatResources(hex.baseYields)}")
        }

        val cooldownMins = hex.remainingCooldownMinutes()
        val harvestLabel = when {
            cooldownMins > 0L -> {
                val hrs = cooldownMins / 60
                val mins = cooldownMins % 60
                if (hrs > 0) "Harvested • Ready in ${hrs}h ${mins}m" else "Harvested • Ready in ${mins}m"
            }
            !isInRange -> "Move closer to $verb"
            node == "food_fish" -> verb
            else -> "$verb (${formatResources(hex.baseYields)})"
        }

        Button(
            onClick = onHarvest,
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

    if (existingStructure != null) {
        val structTitle = when (existingStructure.kind) {
            "hut" -> "Home Hut"
            "farm" -> "Polder Farm"
            else -> existingStructure.kind.replaceFirstChar { it.uppercase() }
        }
        Text("Structure present: $structTitle (${existingStructure.status.replace('_', ' ')})")
        Button(
            onClick = { onOpenStructure(existingStructure.id) },
            enabled = !isBusy,
            modifier = Modifier.fillMaxWidth(),
        ) {
            Text(
                if (existingStructure.status == "under_construction") {
                    "Inspect / Contribute to $structTitle"
                } else if (existingStructure.kind == "farm") {
                    "Manage $structTitle / Silo & Granary"
                } else {
                    "Manage $structTitle / Granary"
                },
            )
        }
    } else if (hex.terrainType == "water") {
        Text(
            text = "Structures cannot be built on water hexes.",
            color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.7f),
        )
    } else if (!territory.hasHome) {
        val hutSpec = StructureBlueprints.specs.getValue("hut")
        val canAffordHut = player?.resources?.canAfford(hutSpec.cost) == true
        Text(
            text = "Build Your Home (Hut)",
            style = MaterialTheme.typography.titleMedium,
            fontWeight = FontWeight.SemiBold,
        )
        Text(
            text = "Cost: ${formatResources(hutSpec.cost)} • Vision ${hutSpec.visionRadius} • Build radius ${hutSpec.buildRadius}",
            style = MaterialTheme.typography.bodyMedium,
        )
        Text(
            text = "Your Home anchors your connected territory and unlocks Watchtowers, Outposts, Monuments, and Polder Farms.",
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.75f),
        )
        val hutBtnLabel = when {
            !isInRange -> "Move closer to build Home Hut"
            !canAffordHut -> "Need Wood 15 • Stone 5"
            else -> "Build Home Hut (W:15 S:5)"
        }
        Button(
            onClick = { onBuild("hut") },
            enabled = !isBusy && isInRange && canAffordHut,
            modifier = Modifier.fillMaxWidth(),
        ) {
            Text(hutBtnLabel)
        }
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
        val allowedKinds = listOf("watchtower", "outpost", "monument", "farm")
        val isFarmland = hex.terrainType == "farmland"
        val selectedKind = previewBuildKind
            ?.takeIf { it in allowedKinds && (it != "farm" || isFarmland) }
            ?: if (isFarmland) "farm" else "watchtower"
        val selectedSpec = StructureBlueprints.specs.getValue(selectedKind)
        Text(
            text = if (isInRange) "Start Co-op Structure" else "Start Co-op Structure (Move closer to build)",
            style = MaterialTheme.typography.titleMedium,
            fontWeight = FontWeight.SemiBold,
        )
        Text(
            text = "Tap a blueprint to preview its build radius ring on the map:",
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.72f),
        )
        val rows = listOf(
            listOf("watchtower", "outpost"),
            listOf("monument", "farm"),
        )
        for (rowKinds in rows) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                for (kind in rowKinds) {
                    val spec = StructureBlueprints.specs.getValue(kind)
                    val cardEnabled = kind != "farm" || isFarmland
                    val selected = spec.kind == selectedKind && cardEnabled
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
                                selected -> MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.45f)
                                else -> MaterialTheme.colorScheme.surface
                            },
                        ),
                        modifier = Modifier.weight(1f),
                    ) {
                        Column(modifier = Modifier.padding(10.dp)) {
                            Text(spec.label, fontWeight = FontWeight.Bold, style = MaterialTheme.typography.labelLarge)
                            Text(
                                text = "W:${spec.cost.wood} S:${spec.cost.stone}" + if (spec.cost.food > 0) " F:${spec.cost.food}" else "",
                                style = MaterialTheme.typography.labelSmall,
                            )
                            Text(
                                text = if (!cardEnabled) "Farmland only" else "Radius ${spec.buildRadius}",
                                style = MaterialTheme.typography.labelSmall,
                                color = if (!cardEnabled) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.primary,
                            )
                        }
                    }
                }
            }
        }
        Button(
            onClick = { onBuild(selectedKind) },
            enabled = !isBusy && isInRange && (selectedKind != "farm" || isFarmland),
            modifier = Modifier.fillMaxWidth(),
        ) {
            Text(if (isInRange) "Start ${selectedSpec.label} (Radius ${selectedSpec.buildRadius})" else "Move closer to build")
        }
    }
}

private fun formatResources(r: Resources): String {
    val parts = buildList {
        if (r.food > 0) add("Food ${r.food}")
        if (r.wood > 0) add("Wood ${r.wood}")
        if (r.stone > 0) add("Stone ${r.stone}")
        if (r.science > 0) add("Science ${r.science}")
    }
    return if (parts.isEmpty()) "None" else parts.joinToString(" • ")
}
