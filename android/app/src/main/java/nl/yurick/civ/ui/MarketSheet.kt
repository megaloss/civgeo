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
import nl.yurick.civ.data.MarketBuyOrderDto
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
    onBuyBoost: (structureId: String, boostKind: String) -> Unit = { _, _ -> },
    onClaimSpecial: (structureId: String, offerId: String) -> Unit = { _, _ -> },
    onCreateBuyOrder: (structureId: String, resource: String, qty: Int, priceCoins: Int) -> Unit = { _, _, _, _ -> },
    onFulfillBuyOrder: (structureId: String, orderId: Long) -> Unit = { _, _ -> },
    onCancelBuyOrder: (structureId: String, orderId: Long) -> Unit = { _, _ -> },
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
            text = { Text("Boosts") },
        )
        Tab(
            selected = selectedTab == 1,
            onClick = { selectedTab = 1 },
            text = { Text("Board (${details.listings.size + details.buyOrders.size})") },
        )
        Tab(
            selected = selectedTab == 2,
            onClick = { selectedTab = 2 },
            text = { Text("Vendor") },
        )
    }

    when (selectedTab) {
        0 -> BoostsAndSpecialsTab(
            structureId = structureId,
            player = player,
            details = details,
            isBusy = isBusy,
            onBuyBoost = onBuyBoost,
            onClaimSpecial = onClaimSpecial,
        )
        1 -> P2PListingsTab(
            structureId = structureId,
            player = player,
            details = details,
            isBusy = isBusy,
            onCreateListing = onCreateListing,
            onBuyListing = onBuyListing,
            onCancelListing = onCancelListing,
            onCreateBuyOrder = onCreateBuyOrder,
            onFulfillBuyOrder = onFulfillBuyOrder,
            onCancelBuyOrder = onCancelBuyOrder,
        )
        else -> TownVendorTab(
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
private fun BoostsAndSpecialsTab(
    structureId: String,
    player: PlayerProfile?,
    details: MarketDetailsResponse,
    isBusy: Boolean,
    onBuyBoost: (structureId: String, boostKind: String) -> Unit,
    onClaimSpecial: (structureId: String, offerId: String) -> Unit,
) {
    val haptic = LocalHapticFeedback.current
    val coins = player?.coins ?: 0
    val activeBoostCount = player?.activeBoosts?.size ?: 0
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        if (details.hotDemandResource.isNotBlank()) {
            Surface(
                color = Color(0xFFFFF3C4),
                shape = MaterialTheme.shapes.small,
                border = BorderStroke(1.dp, Color(0xFFD9A422)),
                modifier = Modifier.fillMaxWidth(),
            ) {
                Text(
                    text = "Hot Demand today: ${details.hotDemandResource.replaceFirstChar { it.uppercase() }} pays ${details.hotDemandSellRate}c / 10 (+50%) at the Town Vendor!",
                    style = MaterialTheme.typography.bodySmall,
                    fontWeight = FontWeight.SemiBold,
                    color = Color(0xFF5D3A00),
                    modifier = Modifier.padding(horizontal = 10.dp, vertical = 7.dp),
                )
            }
        }

        Text(
            text = "Daily Deals (resets 06:00 CET)",
            style = MaterialTheme.typography.labelLarge,
            fontWeight = FontWeight.Bold,
        )
        for (offer in details.specialOffers) {
            val canAfford = coins >= offer.priceCoins
            Card(
                colors = CardDefaults.cardColors(
                    containerColor = if (offer.kind == "mystery_crate") Color(0xFFF3E5F5) else MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.45f),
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
                            if (offer.kind == "mystery_crate") R.drawable.relic_treasure_chest else if (offer.resource == "science") R.drawable.hud_tech else marketResourceIcon(offer.resource),
                        ),
                        contentDescription = offer.title,
                        modifier = Modifier.size(26.dp),
                    )
                    Column(modifier = Modifier.weight(1f)) {
                        Text(offer.title, style = MaterialTheme.typography.labelLarge, fontWeight = FontWeight.Bold)
                        Text(
                            text = if (!offer.unlocked) "Requires Market Lv.${offer.minLevel}" else offer.description,
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.78f),
                        )
                    }
                    Button(
                        onClick = {
                            haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                            onClaimSpecial(structureId, offer.offerId)
                        },
                        enabled = !isBusy && offer.unlocked && !offer.claimedToday && canAfford,
                    ) {
                        Text(
                            when {
                                offer.claimedToday -> "Claimed"
                                !offer.unlocked -> "Lv.${offer.minLevel}"
                                else -> "${offer.priceCoins}c"
                            },
                        )
                    }
                }
            }
        }

        HorizontalDivider(modifier = Modifier.padding(vertical = 2.dp))
        Text(
            text = "Market Boosts (${details.dailyBoostsUsed}/${details.dailyBoostsCap} today • $activeBoostCount/2 active)",
            style = MaterialTheme.typography.labelLarge,
            fontWeight = FontWeight.Bold,
        )
        val perkNote = when {
            details.marketLevel >= 3 -> "Lv.3 Exchange perk: -20% cost, +25% duration"
            details.marketLevel == 2 -> "Lv.2 Exchange perk: -10% cost"
            else -> "Upgrade to Lv.2/Lv.3 for more boosts, discounts & Mystery Crate"
        }
        Text(
            text = perkNote,
            style = MaterialTheme.typography.labelSmall,
            color = MaterialTheme.colorScheme.primary,
        )
        val dailyFull = details.dailyBoostsUsed >= details.dailyBoostsCap
        val slotsFull = activeBoostCount >= 2
        for (boost in details.boostOffers) {
            val minsLeft = boost.remainingMinutes()
            val hrsText = if (boost.durationMinutes % 60 == 0) "${boost.durationMinutes / 60}h" else "${boost.durationMinutes}m"
            Card(
                colors = CardDefaults.cardColors(
                    containerColor = if (boost.active) Color(0xFFE8F5E9) else MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.4f),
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
                    Column(modifier = Modifier.weight(1f)) {
                        Text(
                            text = "${boost.title} ($hrsText)",
                            style = MaterialTheme.typography.labelLarge,
                            fontWeight = FontWeight.Bold,
                        )
                        Text(
                            text = when {
                                boost.active && minsLeft > 0L -> "Active • ${minsLeft / 60}h ${minsLeft % 60}m left"
                                !boost.unlocked -> "Requires Market Lv.${boost.minLevel}"
                                else -> boost.description
                            },
                            style = MaterialTheme.typography.labelSmall,
                            color = if (boost.active) Color(0xFF1B5E20) else MaterialTheme.colorScheme.onSurface.copy(alpha = 0.78f),
                        )
                    }
                    Button(
                        onClick = {
                            haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                            onBuyBoost(structureId, boost.kind)
                        },
                        enabled = !isBusy && boost.unlocked && !boost.active && !dailyFull && !slotsFull && coins >= boost.priceCoins,
                    ) {
                        Text(
                            when {
                                boost.active -> "Active"
                                !boost.unlocked -> "Lv.${boost.minLevel}"
                                else -> "${boost.priceCoins}c"
                            },
                        )
                    }
                }
            }
        }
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
    onCreateBuyOrder: (structureId: String, resource: String, qty: Int, priceCoins: Int) -> Unit,
    onFulfillBuyOrder: (structureId: String, orderId: Long) -> Unit,
    onCancelBuyOrder: (structureId: String, orderId: Long) -> Unit,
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
                "coal" -> r.coal
                else -> r.food
            }
        } ?: 0

        val tradeResources = if (player?.isCoalUnlocked() == true) {
            listOf("wood", "stone", "food", "coal")
        } else {
            listOf("wood", "stone", "food")
        }
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            for (res in tradeResources) {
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

        HorizontalDivider(modifier = Modifier.padding(vertical = 4.dp))
        Text(
            text = "Wanted Buy Orders (${details.buyOrders.size})",
            style = MaterialTheme.typography.labelLarge,
            fontWeight = FontWeight.Bold,
        )
        if (details.buyOrders.isEmpty()) {
            Text(
                text = "No open Wanted orders yet. Offer Coins for supplies below!",
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.72f),
            )
        } else {
            for (ord: MarketBuyOrderDto in details.buyOrders) {
                val sellerHave = player?.resources?.let { r ->
                    when (ord.resource) {
                        "wood" -> r.wood
                        "stone" -> r.stone
                        "coal" -> r.coal
                        else -> r.food
                    }
                } ?: 0
                Card(
                    colors = CardDefaults.cardColors(
                        containerColor = Color(0xFFE3F2FD),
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
                            painter = painterResource(marketResourceIcon(ord.resource)),
                            contentDescription = ord.resource,
                            modifier = Modifier.size(24.dp),
                        )
                        Column(modifier = Modifier.weight(1f)) {
                            Text(
                                text = "Wanted: ${ord.qty} ${ord.resource.replaceFirstChar { it.uppercase() }}",
                                style = MaterialTheme.typography.labelLarge,
                                fontWeight = FontWeight.Bold,
                            )
                            Text(
                                text = "By ${ord.buyerUsername} • ${ord.remainingHours()}h left",
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.72f),
                            )
                        }
                        if (ord.isMine) {
                            OutlinedButton(
                                onClick = {
                                    haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                                    onCancelBuyOrder(structureId, ord.id)
                                },
                                enabled = !isBusy,
                            ) {
                                Text("Cancel")
                            }
                        } else {
                            Button(
                                onClick = {
                                    haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                                    onFulfillBuyOrder(structureId, ord.id)
                                },
                                enabled = !isBusy && sellerHave >= ord.qty,
                            ) {
                                Text("+${ord.priceCoins}c")
                            }
                        }
                    }
                }
            }
        }
        var orderRes by remember { mutableStateOf("stone") }
        var orderQtyText by remember { mutableStateOf("20") }
        var orderPriceText by remember { mutableStateOf("20") }
        val orderQty = orderQtyText.toIntOrNull() ?: 0
        val orderPrice = orderPriceText.toIntOrNull() ?: 0
        val haveCoins = player?.coins ?: 0
        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            for (res in tradeResources) {
                FilterChip(
                    selected = orderRes == res,
                    onClick = { orderRes = res },
                    label = { Text(res.replaceFirstChar { it.uppercase() }) },
                    modifier = Modifier.weight(1f),
                )
            }
        }
        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            OutlinedTextField(
                value = orderQtyText,
                onValueChange = { orderQtyText = it.filter { ch -> ch.isDigit() } },
                label = { Text("Want Qty") },
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
                singleLine = true,
                modifier = Modifier.weight(1f),
            )
            OutlinedTextField(
                value = orderPriceText,
                onValueChange = { orderPriceText = it.filter { ch -> ch.isDigit() } },
                label = { Text("Pay ($haveCoins c)") },
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
                singleLine = true,
                modifier = Modifier.weight(1f),
            )
        }
        OutlinedButton(
            onClick = {
                haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                onCreateBuyOrder(structureId, orderRes, orderQty, orderPrice)
            },
            enabled = !isBusy && orderQty > 0 && orderPrice > 0 && haveCoins >= orderPrice,
            modifier = Modifier.fillMaxWidth(),
        ) {
            Text(
                if (orderQty > 0 && orderPrice > 0) "Post Wanted: $orderQty ${orderRes.replaceFirstChar { it.uppercase() }} (${orderPrice}c)"
                else "Enter Wanted qty & coin offer",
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

        val vendorResources = if (player?.isCoalUnlocked() == true) {
            listOf("wood", "stone", "food", "coal")
        } else {
            listOf("wood", "stone", "food")
        }
        for (res in vendorResources) {
            val have = player?.resources?.let { r ->
                when (res) {
                    "wood" -> r.wood
                    "stone" -> r.stone
                    "coal" -> r.coal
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
                        val rate = if (res == details.hotDemandResource && details.hotDemandSellRate > 0) details.hotDemandSellRate else details.npcSellRate
                        val payout = minOf(rate, till)
                        val tag = if (res == details.hotDemandResource) " HOT" else ""
                        Text(if (till > 0) "Sell 10 (+${payout}c$tag)" else "Sell 10")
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
    "coal" -> R.drawable.hud_coal
    else -> R.drawable.hud_food
}
