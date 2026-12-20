package nl.yurick.civ.ui

import android.os.Build
import android.view.HapticFeedbackConstants
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.spring
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.Image
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.graphics.BlendMode
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ColorFilter
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import nl.yurick.civ.R
import nl.yurick.civ.data.ClaimFindingResponse
import nl.yurick.civ.data.CollectedRelicDto
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun ClaimCelebrationDialog(
    claim: ClaimFindingResponse,
    onDismiss: () -> Unit,
) {
    val view = LocalView.current
    val scale = remember(claim.findingId) { Animatable(0.6f) }

    LaunchedEffect(claim.findingId) {
        val feedback = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            HapticFeedbackConstants.CONFIRM
        } else {
            HapticFeedbackConstants.LONG_PRESS
        }
        view.performHapticFeedback(feedback)
        scale.snapTo(0.6f)
        scale.animateTo(
            targetValue = 1.1f,
            animationSpec = spring(
                dampingRatio = Spring.DampingRatioMediumBouncy,
                stiffness = Spring.StiffnessMediumLow,
            ),
        )
        scale.animateTo(
            targetValue = 1.0f,
            animationSpec = spring(
                dampingRatio = Spring.DampingRatioLowBouncy,
                stiffness = Spring.StiffnessLow,
            ),
        )
    }

    val isRare = claim.kind == "rare_relic"
    val isRelic = claim.kind == "rare_relic" || claim.kind == "ancient_ruin"
    val headline = claim.relicTitle.ifBlank { claim.title }
    val landmark = claim.landmarkName.ifBlank { claim.title }
    val spriteRes = drawableForSpriteKey(claim.spriteKey.ifBlank { null })

    Dialog(onDismissRequest = onDismiss) {
        Card(
            colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surface),
            border = BorderStroke(2.dp, if (isRare) Color(0xFFE0A81E) else Color(0xFF8D7B65)),
            modifier = Modifier.fillMaxWidth(),
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 20.dp, vertical = 18.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                if (isRare) {
                    Surface(
                        color = Color(0xFFFFE082),
                        shape = MaterialTheme.shapes.small,
                        border = BorderStroke(1.dp, Color(0xFFC88A12)),
                    ) {
                        Text(
                            text = "★ First Discoverer",
                            style = MaterialTheme.typography.labelMedium,
                            fontWeight = FontWeight.Bold,
                            color = Color(0xFF5D3A00),
                            modifier = Modifier.padding(horizontal = 10.dp, vertical = 4.dp),
                        )
                    }
                } else {
                    Text(
                        text = if (isRelic) "Relic Unearthed" else "Cache Opened",
                        style = MaterialTheme.typography.labelLarge,
                        fontWeight = FontWeight.Bold,
                        color = MaterialTheme.colorScheme.primary,
                    )
                }

                Box(
                    contentAlignment = Alignment.Center,
                    modifier = Modifier.size(154.dp),
                ) {
                    Canvas(modifier = Modifier.size(154.dp)) {
                        drawCircle(
                            brush = Brush.radialGradient(
                                colors = listOf(
                                    Color(0xAAFFE082),
                                    Color(0x55FFB300),
                                    Color.Transparent,
                                ),
                            ),
                        )
                    }
                    Image(
                        painter = painterResource(spriteRes),
                        contentDescription = headline,
                        modifier = Modifier
                            .size(124.dp)
                            .graphicsLayer {
                                scaleX = scale.value
                                scaleY = scale.value
                            },
                    )
                }

                Text(
                    text = headline,
                    style = MaterialTheme.typography.titleLarge,
                    fontWeight = FontWeight.Bold,
                    textAlign = TextAlign.Center,
                )
                Text(
                    text = if (isRelic) "Unearthed at $landmark" else landmark,
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.78f),
                    textAlign = TextAlign.Center,
                )

                val rewardChips = buildList {
                    if (claim.reward.food > 0) add(R.drawable.hud_food to "+${claim.reward.food}")
                    if (claim.reward.wood > 0) add(R.drawable.hud_wood to "+${claim.reward.wood}")
                    if (claim.reward.stone > 0) add(R.drawable.hud_stone to "+${claim.reward.stone}")
                    if (claim.reward.science > 0) add(R.drawable.hud_science to "+${claim.reward.science}")
                    if (claim.coinsGained > 0) add(R.drawable.hud_coin to "+${claim.coinsGained} Coins")
                    if (claim.eraScoreGained > 0) add(R.drawable.hud_era to "+${claim.eraScoreGained} Era")
                }
                if (rewardChips.isNotEmpty()) {
                    FlowRow(
                        horizontalArrangement = Arrangement.spacedBy(10.dp),
                        verticalArrangement = Arrangement.spacedBy(6.dp),
                    ) {
                        for ((iconRes, text) in rewardChips) {
                            Surface(
                                color = Color(0xFFECE2CC),
                                shape = MaterialTheme.shapes.small,
                            ) {
                                Row(
                                    modifier = Modifier.padding(horizontal = 8.dp, vertical = 4.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(4.dp),
                                ) {
                                    Image(
                                        painter = painterResource(iconRes),
                                        contentDescription = null,
                                        modifier = Modifier.size(16.dp),
                                    )
                                    Text(
                                        text = text,
                                        style = MaterialTheme.typography.labelMedium,
                                        fontWeight = FontWeight.Bold,
                                    )
                                }
                            }
                        }
                    }
                }

                Spacer(modifier = Modifier.height(2.dp))
                Button(
                    onClick = onDismiss,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Text("Collect", fontWeight = FontWeight.Bold)
                }
            }
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun RelicVaultSheet(
    collectedRelics: List<CollectedRelicDto>,
    onDismiss: () -> Unit,
) {
    val grouped = remember(collectedRelics) {
        collectedRelics.groupBy { it.spriteKey }
    }
    var selectedDetail by remember { mutableStateOf<Pair<RelicCatalogEntry, List<CollectedRelicDto>>?>(null) }

    ModalBottomSheet(onDismissRequest = onDismiss) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 16.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Column {
                    Text(
                        text = "Relic Vault",
                        style = MaterialTheme.typography.titleLarge,
                        fontWeight = FontWeight.Bold,
                    )
                    Text(
                        text = "${grouped.size} / ${RelicCatalog.entries.size} Discovered • ${collectedRelics.size} total claimed",
                        style = MaterialTheme.typography.labelMedium,
                        color = MaterialTheme.colorScheme.primary,
                    )
                }
                Image(
                    painter = painterResource(R.drawable.relic_golden_crown_pin),
                    contentDescription = "Relic Vault",
                    modifier = Modifier.size(36.dp),
                )
            }

            LazyVerticalGrid(
                columns = GridCells.Fixed(3),
                contentPadding = PaddingValues(top = 4.dp, bottom = 24.dp),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp),
                modifier = Modifier
                    .fillMaxWidth()
                    .heightIn(min = 260.dp, max = 460.dp),
            ) {
                items(RelicCatalog.entries, key = { it.spriteKey }) { entry ->
                    val claims = grouped[entry.spriteKey].orEmpty()
                    val isCollected = claims.isNotEmpty()
                    val primary = claims.firstOrNull()
                    Card(
                        colors = CardDefaults.cardColors(
                            containerColor = if (isCollected) {
                                MaterialTheme.colorScheme.surface
                            } else {
                                Color(0xFFE7DFCE)
                            },
                        ),
                        border = BorderStroke(
                            width = 1.dp,
                            color = when {
                                primary?.kind == "rare_relic" -> Color(0xFFE0A81E)
                                isCollected -> MaterialTheme.colorScheme.outlineVariant
                                else -> Color(0xFFD0C6B2)
                            },
                        ),
                        modifier = Modifier
                            .fillMaxWidth()
                            .clickable(enabled = isCollected) {
                                selectedDetail = entry to claims
                            },
                    ) {
                        Column(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(8.dp),
                            horizontalAlignment = Alignment.CenterHorizontally,
                            verticalArrangement = Arrangement.spacedBy(4.dp),
                        ) {
                            Image(
                                painter = painterResource(entry.drawableRes),
                                contentDescription = if (isCollected) entry.displayName else "Undiscovered relic",
                                colorFilter = if (isCollected) {
                                    null
                                } else {
                                    ColorFilter.tint(Color(0xFF2B241D), BlendMode.SrcIn)
                                },
                                modifier = Modifier
                                    .size(58.dp)
                                    .alpha(if (isCollected) 1.0f else 0.35f),
                            )
                            Text(
                                text = if (isCollected) entry.displayName else "???",
                                style = MaterialTheme.typography.labelSmall,
                                fontWeight = FontWeight.Bold,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                textAlign = TextAlign.Center,
                            )
                            if (primary != null) {
                                Text(
                                    text = primary.landmarkName,
                                    style = MaterialTheme.typography.labelSmall,
                                    color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.72f),
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    textAlign = TextAlign.Center,
                                )
                                Text(
                                    text = formatRelicStatus(primary.consumedFor),
                                    style = MaterialTheme.typography.labelSmall,
                                    fontWeight = FontWeight.SemiBold,
                                    color = when (primary.consumedFor) {
                                        null -> Color(0xFF2E7D32)
                                        "relic_slot", "monument_slot" -> MaterialTheme.colorScheme.primary
                                        else -> MaterialTheme.colorScheme.onSurface.copy(alpha = 0.6f)
                                    },
                                )
                            } else {
                                Text(
                                    text = "Undiscovered",
                                    style = MaterialTheme.typography.labelSmall,
                                    color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.45f),
                                )
                            }
                        }
                    }
                }
            }
        }
    }

    selectedDetail?.let { (entry, claims) ->
        RelicDetailDialog(
            entry = entry,
            claims = claims,
            onDismiss = { selectedDetail = null },
        )
    }
}

@Composable
private fun RelicDetailDialog(
    entry: RelicCatalogEntry,
    claims: List<CollectedRelicDto>,
    onDismiss: () -> Unit,
) {
    val primary = claims.first()
    val isRare = primary.kind == "rare_relic"
    val statusLabel = formatRelicStatus(primary.consumedFor)

    Dialog(onDismissRequest = onDismiss) {
        Card(
            colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surface),
            border = BorderStroke(2.dp, if (isRare) Color(0xFFE0A81E) else Color(0xFF8D7B65)),
            modifier = Modifier.fillMaxWidth(),
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(18.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                Surface(
                    color = if (isRare) Color(0xFFFFE082) else Color(0xFFE0F2F1),
                    shape = MaterialTheme.shapes.small,
                ) {
                    Text(
                        text = "${if (isRare) "Rare Relic" else "Ancient Ruin"} • $statusLabel",
                        style = MaterialTheme.typography.labelMedium,
                        fontWeight = FontWeight.Bold,
                        color = if (isRare) Color(0xFF5D3A00) else Color(0xFF00695C),
                        modifier = Modifier.padding(horizontal = 10.dp, vertical = 4.dp),
                    )
                }

                Box(
                    contentAlignment = Alignment.Center,
                    modifier = Modifier.size(136.dp),
                ) {
                    Canvas(modifier = Modifier.size(136.dp)) {
                        drawCircle(
                            brush = Brush.radialGradient(
                                colors = listOf(
                                    Color(0x99FFE082),
                                    Color.Transparent,
                                ),
                            ),
                        )
                    }
                    Image(
                        painter = painterResource(entry.drawableRes),
                        contentDescription = primary.relicTitle,
                        modifier = Modifier.size(116.dp),
                    )
                }

                Text(
                    text = primary.relicTitle,
                    style = MaterialTheme.typography.titleMedium,
                    fontWeight = FontWeight.Bold,
                    textAlign = TextAlign.Center,
                )
                Text(
                    text = "Landmark: ${primary.landmarkName}",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.8f),
                )
                Text(
                    text = "Claimed: ${formatClaimTimestamp(primary.claimedAt)}",
                    style = MaterialTheme.typography.labelMedium,
                    color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.72f),
                )
                if (claims.size > 1) {
                    Text(
                        text = "Found ${claims.size} times across landmarks",
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.primary,
                    )
                }

                HorizontalDivider(modifier = Modifier.padding(vertical = 2.dp))
                if (primary.buffName.isNotBlank()) {
                    Text(
                        text = "${primary.buffName}: ${primary.buffDescription}",
                        style = MaterialTheme.typography.bodySmall,
                        textAlign = TextAlign.Center,
                    )
                }
                Text(
                    text = if (isRare) {
                        "Role: Exclusive First Discoverer bragging rights, Home Citadel upgrades & public Monument aura slots."
                    } else {
                        "Role: Spend on Home Hut upgrades or mount in personal Home Relic Display Slots."
                    },
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.76f),
                    textAlign = TextAlign.Center,
                )

                Button(
                    onClick = onDismiss,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Text("Close")
                }
            }
        }
    }
}

private fun formatRelicStatus(consumedFor: String?): String = when (consumedFor) {
    null -> "Available"
    "relic_slot", "monument_slot" -> "Slotted"
    "home_upgrade" -> "Used"
    else -> "Used"
}

private val claimDateFormatter: DateTimeFormatter = DateTimeFormatter
    .ofPattern("yyyy-MM-dd HH:mm")
    .withZone(ZoneId.systemDefault())

private fun formatClaimTimestamp(raw: String): String =
    runCatching { claimDateFormatter.format(Instant.parse(raw)) }
        .getOrDefault(raw)
