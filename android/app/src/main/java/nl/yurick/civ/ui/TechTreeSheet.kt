package nl.yurick.civ.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import nl.yurick.civ.R
import nl.yurick.civ.data.PlayerProfile
import nl.yurick.civ.data.TechNodeDto
import nl.yurick.civ.data.TechTreeDto
import java.time.Instant

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun TechTreeSheet(
    tree: TechTreeDto?,
    player: PlayerProfile?,
    isLoading: Boolean,
    error: String?,
    isBusy: Boolean,
    onRefresh: () -> Unit,
    onResearch: (String) -> Unit,
    onCancelResearch: () -> Unit = {},
    onDismiss: () -> Unit,
) {
    val haptic = LocalHapticFeedback.current

    Dialog(
        onDismissRequest = onDismiss,
        properties = DialogProperties(usePlatformDefaultWidth = false),
    ) {
        Surface(
            modifier = Modifier
                .fillMaxWidth(0.95f)
                .heightIn(max = 720.dp),
            shape = RoundedCornerShape(22.dp),
            color = Color(0xFFFBF5E6),
            border = BorderStroke(2.dp, Color(0xFFD4A359)),
            shadowElevation = 10.dp,
        ) {
            Column(
                modifier = Modifier.padding(16.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    Image(
                        painter = painterResource(R.drawable.hud_tech),
                        contentDescription = null,
                        modifier = Modifier.size(38.dp),
                    )
                    Column(modifier = Modifier.weight(1f)) {
                        Text(
                            text = "Tech Tree & Eras",
                            style = MaterialTheme.typography.titleLarge,
                            fontWeight = FontWeight.Bold,
                            color = Color(0xFF3E2A1A),
                        )
                        if (tree != null) {
                            Text(
                                text = "Era ${tree.currentEra} (${tree.currentEraName}) • ${tree.unlockedCount}/${tree.totalUniqueCount} researched",
                                style = MaterialTheme.typography.labelMedium,
                                color = Color(0xFF6B5038),
                            )
                        }
                    }
                    TextButton(onClick = onDismiss) {
                        Text("Close", fontWeight = FontWeight.Bold)
                    }
                }

                if (player != null) {
                    FlowRow(
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        verticalArrangement = Arrangement.spacedBy(6.dp),
                    ) {
                        TechCostPill(R.drawable.hud_science, "${player.resources.science} Sci", Color(0xFFE3F2FD))
                        TechCostPill(R.drawable.hud_coin, "${player.coins}c", Color(0xFFFFF8E1))
                        TechCostPill(R.drawable.hud_food, "${player.resources.food}F", Color(0xFFFFF3E0))
                        if (isGoldenAgeActive(tree?.goldenAgeExpiresAt ?: player.goldenAgeExpiresAt)) {
                            TechCostPill(R.drawable.hud_era, "Golden Age (+30%)", Color(0xFFFFECB3))
                        }
                    }
                }

                when {
                    isLoading && tree == null -> {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(vertical = 28.dp),
                            horizontalArrangement = Arrangement.Center,
                        ) {
                            CircularProgressIndicator()
                        }
                    }
                    error != null && tree == null -> {
                        Column(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(vertical = 18.dp),
                            horizontalAlignment = Alignment.CenterHorizontally,
                            verticalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            Text(error, color = MaterialTheme.colorScheme.error)
                            Button(onClick = onRefresh) { Text("Retry") }
                        }
                    }
                    tree != null -> {
                        val active = tree.activeResearch
                        if (active != null) {
                            val reqKm = active.requiredMeters / 1000.0
                            val curKm = active.walkedMeters / 1000.0
                            val frac = (active.walkedMeters / active.requiredMeters.coerceAtLeast(1.0)).toFloat().coerceIn(0f, 1f)
                            Card(
                                colors = CardDefaults.cardColors(containerColor = Color(0xFFFFF0C8)),
                                border = BorderStroke(1.5.dp, Color(0xFFD4A359)),
                                modifier = Modifier.fillMaxWidth(),
                            ) {
                                Column(modifier = Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                                    Text(
                                        text = "Active Research: ${active.title} (Era ${active.era})",
                                        style = MaterialTheme.typography.titleSmall,
                                        fontWeight = FontWeight.Bold,
                                        color = Color(0xFF3E2A1A),
                                    )
                                    Text(
                                        text = String.format(java.util.Locale.US, "Walked %.2f / %.1f km to unlock", curKm, reqKm),
                                        style = MaterialTheme.typography.bodySmall,
                                        color = Color(0xFF6B5038),
                                    )
                                    LinearProgressIndicator(progress = { frac }, modifier = Modifier.fillMaxWidth())
                                    OutlinedButton(
                                        onClick = onCancelResearch,
                                        enabled = !isBusy,
                                        modifier = Modifier.fillMaxWidth(),
                                    ) {
                                        Text("Cancel (100% Refund • Walk Saved)")
                                    }
                                }
                            }
                        }
                        val grouped = tree.techs.groupBy { it.era }.toSortedMap()
                        val titlesById = tree.techs.associate { it.id to it.title }
                        Column(
                            modifier = Modifier
                                .fillMaxWidth()
                                .weight(1f, fill = false)
                                .verticalScroll(rememberScrollState()),
                            verticalArrangement = Arrangement.spacedBy(12.dp),
                        ) {
                            for ((era, nodes) in grouped) {
                                val eraLabel = nodes.firstOrNull()?.eraName ?: "Era $era"
                                val eraUnlocked = tree.currentEra >= era
                                Surface(
                                    color = if (eraUnlocked) Color(0xFFEDE0C2) else Color(0xFFE5DFD3),
                                    shape = RoundedCornerShape(10.dp),
                                    modifier = Modifier.fillMaxWidth(),
                                ) {
                                    Text(
                                        text = "Era $era — $eraLabel" + if (!eraUnlocked) " (Locked)" else "",
                                        style = MaterialTheme.typography.labelLarge,
                                        fontWeight = FontWeight.Bold,
                                        color = if (eraUnlocked) Color(0xFF3E2A1A) else Color(0xFF7B7062),
                                        modifier = Modifier.padding(horizontal = 12.dp, vertical = 6.dp),
                                    )
                                }
                                for (node in nodes) {
                                    TechNodeCard(
                                        node = node,
                                        titlesById = titlesById,
                                        isBusy = isBusy,
                                        onResearch = {
                                            haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                                            onResearch(node.id)
                                        },
                                    )
                                }
                            }
                            Spacer(modifier = Modifier.height(4.dp))
                        }
                    }
                }
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun TechNodeCard(
    node: TechNodeDto,
    titlesById: Map<String, String>,
    isBusy: Boolean,
    onResearch: () -> Unit,
) {
    val bgColor = when {
        node.unlocked -> Color(0xFFE8F5E9)
        node.canResearch -> Color(0xFFFFFDF4)
        else -> Color(0xFFF3ECE0)
    }
    val borderColor = when {
        node.unlocked -> Color(0xFF56A65B)
        node.canResearch -> Color(0xFFE0A422)
        else -> Color(0xFFCBBBA0)
    }

    Card(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(14.dp),
        colors = CardDefaults.cardColors(containerColor = bgColor),
        border = BorderStroke(if (node.canResearch) 2.dp else 1.dp, borderColor),
    ) {
        Column(
            modifier = Modifier.padding(12.dp),
            verticalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                Image(
                    painter = painterResource(techDrawableRes(node.spriteKey)),
                    contentDescription = node.title,
                    modifier = Modifier.size(44.dp),
                )
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = node.title,
                        style = MaterialTheme.typography.titleMedium,
                        fontWeight = FontWeight.Bold,
                        color = Color(0xFF3E2A1A),
                    )
                    Text(
                        text = node.subtitle,
                        style = MaterialTheme.typography.labelSmall,
                        color = Color(0xFF7B5D3E),
                    )
                }
                if (node.unlocked) {
                    Surface(
                        color = Color(0xFF388E3C),
                        shape = RoundedCornerShape(8.dp),
                    ) {
                        Text(
                            text = "Done",
                            style = MaterialTheme.typography.labelSmall,
                            fontWeight = FontWeight.Bold,
                            color = Color.White,
                            modifier = Modifier.padding(horizontal = 8.dp, vertical = 4.dp),
                        )
                    }
                } else if (node.repeatable) {
                    Surface(
                        color = Color(0xFF7B4CA0),
                        shape = RoundedCornerShape(8.dp),
                    ) {
                        Text(
                            text = "Repeatable",
                            style = MaterialTheme.typography.labelSmall,
                            fontWeight = FontWeight.Bold,
                            color = Color.White,
                            modifier = Modifier.padding(horizontal = 8.dp, vertical = 4.dp),
                        )
                    }
                }
            }

            Text(
                text = node.description,
                style = MaterialTheme.typography.bodySmall,
                color = Color(0xFF4A3A2C),
            )

            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(6.dp),
                verticalArrangement = Arrangement.spacedBy(4.dp),
            ) {
                if (node.scienceCost > 0) {
                    TechCostPill(R.drawable.hud_science, "${node.scienceCost} Sci", Color(0xFFE3F2FD))
                }
                if (node.coinCost > 0) {
                    TechCostPill(R.drawable.hud_coin, "${node.coinCost}c", Color(0xFFFFF8E1))
                }
                if (node.foodCost > 0) {
                    TechCostPill(R.drawable.hud_food, "${node.foodCost}F", Color(0xFFFFF3E0))
                }
                val reqKm = kotlin.math.round(node.requiredWalkMeters / 1000.0).toInt()
                val savedLabel = if (node.savedWalkedMeters > 0.0) {
                    String.format(java.util.Locale.US, " (%.2f km saved)", node.savedWalkedMeters / 1000.0)
                } else {
                    ""
                }
                TechCostPill(R.drawable.hud_hub, "Walk $reqKm km$savedLabel", Color(0xFFE8F5E9))
            }

            if (node.prereqs.isNotEmpty() && !node.prereqsMet) {
                val needed = node.prereqs.joinToString(", ") { titlesById[it] ?: it }
                Text(
                    text = "Requires: $needed",
                    style = MaterialTheme.typography.labelSmall,
                    color = Color(0xFFB74E24),
                    fontWeight = FontWeight.SemiBold,
                )
            }

            if (!node.unlocked) {
                Button(
                    onClick = onResearch,
                    enabled = !isBusy && node.canResearch,
                    colors = ButtonDefaults.buttonColors(
                        containerColor = if (node.repeatable) Color(0xFF8B581A) else Color(0xFF2E7D32),
                    ),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Text(
                        when {
                            node.inProgress -> "Walking to unlock..."
                            !node.eraMet -> "Reach Era ${node.era} (${node.eraName})"
                            !node.prereqsMet -> "Research prerequisites first"
                            !node.affordable -> "Need more Science / Coins / Food"
                            !node.canResearch -> "Finish or cancel active research first"
                            node.repeatable -> "Start ${node.title}"
                            else -> "Start Research (Walk ${(node.requiredWalkMeters / 1000.0).toInt()} km)"
                        },
                    )
                }
            }
        }
    }
}

@Composable
private fun TechCostPill(drawableRes: Int, text: String, bg: Color) {
    Surface(
        color = bg,
        shape = RoundedCornerShape(8.dp),
        border = BorderStroke(1.dp, Color(0xFFD9C7A3)),
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 7.dp, vertical = 3.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(4.dp),
        ) {
            Image(
                painter = painterResource(drawableRes),
                contentDescription = null,
                modifier = Modifier.size(16.dp),
            )
            Text(
                text = text,
                style = MaterialTheme.typography.labelSmall,
                fontWeight = FontWeight.SemiBold,
                color = Color(0xFF3E2A1A),
            )
        }
    }
}

private fun isGoldenAgeActive(iso: String?): Boolean {
    if (iso.isNullOrBlank()) return false
    return runCatching { Instant.parse(iso).isAfter(Instant.now()) }.getOrDefault(false)
}

private fun techDrawableRes(spriteKey: String): Int = when (spriteKey) {
    "struct_farm" -> R.drawable.struct_farm
    "struct_farm_lv2" -> R.drawable.struct_farm_lv2
    "struct_workshop_lv1" -> R.drawable.struct_workshop_lv1
    "struct_academy_lv1" -> R.drawable.struct_academy_lv1
    "struct_harbor_lv1" -> R.drawable.struct_harbor_lv1
    "struct_market" -> R.drawable.struct_market
    "struct_watchtower" -> R.drawable.struct_watchtower
    "struct_outpost" -> R.drawable.struct_outpost
    "struct_monument" -> R.drawable.struct_monument
    "struct_monument_lv2" -> R.drawable.struct_monument_lv2
    "struct_hut_lv4" -> R.drawable.struct_hut_lv4
    "hud_hub" -> R.drawable.hud_hub
    "hud_food" -> R.drawable.hud_food
    "hud_coin" -> R.drawable.hud_coin
    "hud_era" -> R.drawable.hud_era
    else -> R.drawable.hud_tech
}
