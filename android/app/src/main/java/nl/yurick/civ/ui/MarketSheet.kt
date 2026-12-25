package nl.yurick.civ.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Tab
import androidx.compose.material3.TabRow
import androidx.compose.material3.Text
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
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import nl.yurick.civ.R
import nl.yurick.civ.data.MarketDetailsResponse
import nl.yurick.civ.data.PlayerProfile
import kotlin.math.floor

@Composable
fun MarketTradingSection(
    structureId: String,
    player: PlayerProfile?,
    isInRange: Boolean,
    market: MarketDetailsResponse?,
    isLoading: Boolean,
    error: String?,
    isBusy: Boolean,
    onRefreshMarket: (String) -> Unit,
    onCreateListing: (structureId: String, resource: String, qty: Int, priceCoins: Int) -> Unit,
    onBuyListing: (structureId: String, listingId: Long) -> Unit,
    onCancelListing: (structureId: String, listingId: Long) -> Unit,
    onCollectTax: (structureId: String) -> Unit,
    onNpcSell: (structureId: String, resource: String, batches: Int) -> Unit,
    onNpcBuy: (structureId: String, resource: String, batches: Int) -> Unit,
) {
    val haptic = LocalHapticFeedback.current
    HorizontalDivider(modifier = Modifier.padding(vertical = 2.dp))
    Row(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(
            text = "Market Exchange",
            style = MaterialTheme.typography.titleSmall,
            fontWeight = FontWeight.Bold,
        )
        if (player != null) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.dp),
            ) {
                Image(
                    painter = painterResource(R.drawable.hud_coin),
                    contentDescription = "Coins",
                    modifier = Modifier.size(16.dp),
                )
                Text(
                    text = "${player.coins}",
                    style = MaterialTheme.typography.labelLarge,
                    fontWeight = FontWeight.Bold,
                    color = Color(0xFFB37400),
                )
            }
        }
    }

    if (!isInRange) {
        Card(
            colors = CardDefaults.cardColors(
                containerColor = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.45f),
            ),
            modifier = Modifier.fillMaxWidth(),
        ) {
            Text(
                text = "Walk closer (k <= 1) to browse listings & trade at this Market.",
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.78f),
                modifier = Modifier.padding(12.dp),
            )
        }
        return
    }

    if (isLoading && market == null) {
        LinearProgressIndicator(modifier = Modifier.fillMaxWidth())
        Text(
            text = "Opening market ledger...",
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.72f),
        )
        return
    }

    if (error != null && market == null) {
        Text(
            text = error,
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.error,
        )
        OutlinedButton(
            onClick = { onRefreshMarket(structureId) },
            enabled = !isBusy,
            modifier = Modifier.fillMaxWidth(),
        ) {
            Text("Retry Loading Market")
        }
        return
    }

    val details = market ?: return

    // Steward Till Card (Steward only)
    if (details.isSteward) {
        Card(
            colors = CardDefaults.cardColors(containerColor = Color(0xFFFFF3C4)),
            border = BorderStroke(1.dp, Color(0xFFD9A422)),
            modifier = Modifier.fillMaxWidth(),
        ) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 12.dp, vertical = 10.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = "Steward Till",
                        style = MaterialTheme.typography.labelLarge,
                        fontWeight = FontWeight.Bold,
                        color = Color(0xFF5D3A00),
                    )
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(4.dp),
                    ) {
                        Image(painterResource(R.drawable.hud_coin), "Tax", Modifier.size(16.dp))
                        Text(
                            text = "${details.taxCoinsPending} pending tax (${(details.marketTaxPct * 100).toInt()}% fee)",
                            style = MaterialTheme.typography.bodySmall,
                            color = Color(0xFF5D3A00),
                        )
                    }
                }
                Button(
                    onClick = {
                        haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                        onCollectTax(structureId)
                    },
                    enabled = !isBusy && details.taxCoinsPending > 0,
                ) {
                    Text("Collect Tax")
                }
            }
        }
    }

    var selectedTab by remember(structureId) { mutableIntStateOf(0) }
    TabRow(selectedTabIndex = selectedTab) {
        Tab(
            selected = selectedTab == 0,
            onClick = { selectedTab = 0 },
            text = { Text("P2P Listings (${details.listings.size})") },
        )
        Tab(
            selected = selectedTab == 1,
            onClick = { selectedTab = 1 },
            text = { Text("Town Vendor") },
        )
    }

    if (selectedTab == 0) {
        P2PListingsTab(
            structureId = structureId,
            player = player,
            details = details,
            isBusy = isBusy,
            onCreateListing = onCreateListing,
            onBuyListing = onBuyListing,
            onCancelListing = onCancelListing,
        )
    } else {
        TownVendorTab(
            structureId = structureId,
            player = player,
            details = details,
            isBusy = isBusy,
            onNpcSell = onNpcSell,
            onNpcBuy = onNpcBuy,
        )
    }
}

@Composable
private fun P2PListingsTab(
    structureId: String,
    player: PlayerProfile?,
    details: MarketDetailsResponse,
    isBusy: Boolean,
    onCreateListing: (structureId: String, resource: String, qty: Int, priceCoins: Int) -> Unit,
    onBuyListing: (structureId: String, listingId: Long) -> Unit,
    onCancelListing: (structureId: String, listingId: Long) -> Unit,
) {
    val haptic = LocalHapticFeedback.current
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        if (details.listings.isEmpty()) {
            Text(
                text = "No active player listings yet. Post goods below!",
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.72f),
                modifier = Modifier.padding(vertical = 4.dp),
            )
        } else {
            for (listing in details.listings) {
                val canAfford = (player?.coins ?: 0) >= listing.priceCoins
                val hrsLeft = listing.remainingHours()
                val estTax = floor(listing.priceCoins * details.marketTaxPct).toInt().coerceAtLeast(1)
                Card(
                    colors = CardDefaults.cardColors(
                        containerColor = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.4f),
                    ),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 10.dp, vertical = 8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        Image(
                            painter = painterResource(
                                if (listing.resource == "relic") R.drawable.relic_ancient_ruin_pedestal else marketResourceIcon(listing.resource),
                            ),
                            contentDescription = listing.resource,
                            modifier = Modifier.size(28.dp),
                        )
                        Column(modifier = Modifier.weight(1f)) {
                            Text(
                                text = if (listing.resource == "relic") {
                                    listing.relicTitle.ifBlank { "Ancient Relic" }
                                } else {
                                    "${listing.qty} ${listing.resource.replaceFirstChar { it.uppercase() }}"
                                },
                                style = MaterialTheme.typography.labelLarge,
                                fontWeight = FontWeight.Bold,
                            )
                            Text(
                                text = "By ${listing.sellerUsername} • ${hrsLeft}h left • tax ${estTax}c",
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.72f),
                            )
                        }
                        if (listing.isMine) {
                            OutlinedButton(
                                onClick = {
                                    haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                                    onCancelListing(structureId, listing.id)
                                },
                                enabled = !isBusy,
                            ) {
                                Text("Cancel")
                            }
                        } else {
                            Button(
                                onClick = {
                                    haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                                    onBuyListing(structureId, listing.id)
                                },
                                enabled = !isBusy && canAfford,
                            ) {
                                Text("${listing.priceCoins}c Buy")
                            }
                        }
                    }
                }
            }
        }

        HorizontalDivider(modifier = Modifier.padding(vertical = 2.dp))
        Text(
            text = "Post Listing (${details.listingTtlHours}h escrow)",
            style = MaterialTheme.typography.labelLarge,
            fontWeight = FontWeight.Bold,
        )
        var pickedResource by remember { mutableStateOf("wood") }
        var qtyText by remember { mutableStateOf("10") }
        var priceText by remember { mutableStateOf("12") }
        val qtyVal = qtyText.toIntOrNull() ?: 0
        val priceVal = priceText.toIntOrNull() ?: 0
        val haveRes = player?.resources?.let { r ->
            when (pickedResource) {
                "wood" -> r.wood
                "stone" -> r.stone
                else -> r.food
            }
        } ?: 0

        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            for (res in listOf("wood", "stone", "food")) {
                FilterChip(
                    selected = pickedResource == res,
                    onClick = { pickedResource = res },
                    label = { Text(res.replaceFirstChar { it.uppercase() }) },
                    leadingIcon = {
                        Image(
                            painter = painterResource(marketResourceIcon(res)),
                            contentDescription = res,
                            modifier = Modifier.size(16.dp),
                        )
                    },
                    modifier = Modifier.weight(1f),
                )
            }
        }
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            OutlinedTextField(
                value = qtyText,
                onValueChange = { qtyText = it.filter { ch -> ch.isDigit() } },
                label = { Text("Qty ($haveRes)") },
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
                singleLine = true,
                modifier = Modifier.weight(1f),
            )
            OutlinedTextField(
                value = priceText,
                onValueChange = { priceText = it.filter { ch -> ch.isDigit() } },
                label = { Text("Price (Coins)") },
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
                singleLine = true,
                modifier = Modifier.weight(1f),
            )
        }
        val canPost = qtyVal > 0 && priceVal > 0 && haveRes >= qtyVal
        Button(
            onClick = {
                haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                onCreateListing(structureId, pickedResource, qtyVal, priceVal)
            },
            enabled = !isBusy && canPost,
            modifier = Modifier.fillMaxWidth(),
        ) {
            Text(
                when {
                    qtyVal <= 0 || priceVal <= 0 -> "Enter quantity and price"
                    haveRes < qtyVal -> "Not enough ${pickedResource.replaceFirstChar { it.uppercase() }}"
                    else -> "Post $qtyVal ${pickedResource.replaceFirstChar { it.uppercase() }} for ${priceVal}c"
                },
            )
        }
    }
}

@Composable
private fun TownVendorTab(
    structureId: String,
    player: PlayerProfile?,
    details: MarketDetailsResponse,
    isBusy: Boolean,
    onNpcSell: (structureId: String, resource: String, batches: Int) -> Unit,
    onNpcBuy: (structureId: String, resource: String, batches: Int) -> Unit,
) {
    val haptic = LocalHapticFeedback.current
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        val till = details.npcTillRemaining
        val cap = details.npcDailyTillCap
        val statusColor = when {
            till <= 0 -> Color(0xFFFFEBEE)
            till <= 15 -> Color(0xFFFFF3C4)
            else -> Color(0xFFE8F5E9)
        }
        val statusTextColor = when {
            till <= 0 -> Color(0xFFB71C1C)
            till <= 15 -> Color(0xFF5D3A00)
            else -> Color(0xFF1B5E20)
        }
        val statusCopy = when {
            till <= 0 -> "The merchant's till is empty—more carts arrive at dawn."
            till <= 15 -> "The merchant's till is running low ($till / $cap Coins left today)."
            else -> "Merchant till: $till / $cap Coins available today."
        }
        Surface(
            color = statusColor,
            shape = MaterialTheme.shapes.small,
            modifier = Modifier.fillMaxWidth(),
        ) {
            Text(
                text = statusCopy,
                style = MaterialTheme.typography.bodySmall,
                fontWeight = FontWeight.SemiBold,
                color = statusTextColor,
                modifier = Modifier.padding(horizontal = 10.dp, vertical = 8.dp),
            )
        }

        for (res in listOf("wood", "stone", "food")) {
            val have = player?.resources?.let { r ->
                when (res) {
                    "wood" -> r.wood
                    "stone" -> r.stone
                    else -> r.food
                }
            } ?: 0
            val coins = player?.coins ?: 0
            val label = res.replaceFirstChar { it.uppercase() }
            Card(
                colors = CardDefaults.cardColors(
                    containerColor = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.4f),
                ),
                modifier = Modifier.fillMaxWidth(),
            ) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 10.dp, vertical = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    Image(
                        painter = painterResource(marketResourceIcon(res)),
                        contentDescription = label,
                        modifier = Modifier.size(26.dp),
                    )
                    Column(modifier = Modifier.weight(1f)) {
                        Text(label, style = MaterialTheme.typography.labelLarge, fontWeight = FontWeight.Bold)
                        Text(
                            text = "Own: $have",
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.72f),
                        )
                    }
                    OutlinedButton(
                        onClick = {
                            haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                            onNpcSell(structureId, res, 1)
                        },
                        enabled = !isBusy && have >= 10,
                    ) {
                        val payout = minOf(details.npcSellRate, till)
                        Text(if (till > 0) "Sell 10 (+${payout}c)" else "Sell 10")
                    }
                    Button(
                        onClick = {
                            haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                            onNpcBuy(structureId, res, 1)
                        },
                        enabled = !isBusy && coins >= details.npcBuyRate,
                    ) {
                        Text("Buy 10 (${details.npcBuyRate}c)")
                    }
                }
            }
        }
    }
}

private fun marketResourceIcon(resource: String): Int = when (resource) {
    "wood" -> R.drawable.hud_wood
    "stone" -> R.drawable.hud_stone
    else -> R.drawable.hud_food
}
