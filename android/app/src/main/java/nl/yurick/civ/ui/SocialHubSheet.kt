package nl.yurick.civ.ui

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
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Tab
import androidx.compose.material3.TabRow
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import nl.yurick.civ.data.LeaderboardEntryDto
import nl.yurick.civ.data.PlayerProfile
import nl.yurick.civ.data.SocialHubResponse
import nl.yurick.civ.data.FactionWonderDto
import nl.yurick.civ.data.RemoteMarketListingDto
import nl.yurick.civ.data.ContributeWonderRequest
import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.size
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.painterResource
import nl.yurick.civ.R

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun SocialHubSheet(
    hub: SocialHubResponse?,
    player: PlayerProfile?,
    activeTrail: nl.yurick.civ.data.ExpeditionTrailDto?,
    isLoading: Boolean,
    error: String?,
    isBusy: Boolean,
    onRefresh: () -> Unit,
    onStartTrail: () -> Unit,
    onCancelTrail: () -> Unit,
    onClaimContract: (String) -> Unit,
    onContributeProject: (wood: Int, stone: Int, food: Int) -> Unit,
    wonders: List<FactionWonderDto> = emptyList(),
    remoteListings: List<RemoteMarketListingDto> = emptyList(),
    onStartFestival: () -> Unit = {},
    onSynthesizeRelic: () -> Unit = {},
    onContributeWonder: (String, ContributeWonderRequest) -> Unit = { _, _ -> },
    onDismiss: () -> Unit,
) {
    var tabIndex by remember { mutableIntStateOf(0) }
    val tabs = listOf("Daily", "Co-op", "Feed", "Ranks", "Stats")

    ModalBottomSheet(onDismissRequest = onDismiss) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 16.dp, vertical = 8.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text("Town Hub", style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.Bold)
                TextButton(onClick = onRefresh, enabled = !isLoading) { Text("Refresh") }
            }

            TabRow(selectedTabIndex = tabIndex) {
                tabs.forEachIndexed { idx, label ->
                    Tab(
                        selected = tabIndex == idx,
                        onClick = { tabIndex = idx },
                    ) {
                        Text(
                            text = label,
                            style = MaterialTheme.typography.labelMedium,
                            fontWeight = if (tabIndex == idx) FontWeight.Bold else FontWeight.Medium,
                            maxLines = 1,
                            softWrap = false,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.padding(horizontal = 4.dp, vertical = 12.dp),
                        )
                    }
                }
            }

            if (isLoading && hub == null) {
                Row(
                    modifier = Modifier.fillMaxWidth().padding(24.dp),
                    horizontalArrangement = Arrangement.Center,
                ) { CircularProgressIndicator() }
            } else if (error != null && hub == null) {
                Text(error, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodyMedium)
            } else if (hub != null) {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .verticalScroll(rememberScrollState()),
                    verticalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    when (tabIndex) {
                        0 -> DailyTab(hub, activeTrail, isBusy, onStartTrail, onCancelTrail, onClaimContract)
                        1 -> CoopProjectTab(
                            hub = hub,
                            player = player,
                            isBusy = isBusy,
                            wonders = wonders,
                            remoteListings = remoteListings,
                            onContributeProject = onContributeProject,
                            onStartFestival = onStartFestival,
                            onSynthesizeRelic = onSynthesizeRelic,
                            onContributeWonder = onContributeWonder,
                        )
                        2 -> ChronicleTab(hub)
                        3 -> LeaderboardsTab(hub)
                        else -> StatsTab(hub, player?.factionName ?: "Settlers")
                    }
                    Spacer(modifier = Modifier.height(16.dp))
                }
            }
        }
    }
}

@Composable
private fun DailyTab(
    hub: SocialHubResponse,
    activeTrail: nl.yurick.civ.data.ExpeditionTrailDto?,
    isBusy: Boolean,
    onStartTrail: () -> Unit,
    onCancelTrail: () -> Unit,
    onClaimContract: (String) -> Unit,
) {
    Card(
        colors = CardDefaults.cardColors(containerColor = Color(0xFFE0F2F1)),
        modifier = Modifier.fillMaxWidth(),
    ) {
        Column(modifier = Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Text("3-Beacon Expedition Trail", style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.Bold)
            if (activeTrail != null) {
                val mins = activeTrail.remainingMinutes()
                Text(
                    "Active: Beacon ${activeTrail.currentStep}/${activeTrail.waypoints.size} • ${mins}m left",
                    style = MaterialTheme.typography.bodySmall,
                    fontWeight = FontWeight.SemiBold,
                )
                OutlinedButton(onClick = onCancelTrail, enabled = !isBusy, modifier = Modifier.fillMaxWidth()) {
                    Text("Cancel Trail")
                }
            } else {
                Text(
                    "Follow 3 glowing beacons across parks & streets within 60 min for +20c, +12 Sci, +10 F/W/S & +20 Era.",
                    style = MaterialTheme.typography.bodySmall,
                )
                Button(onClick = onStartTrail, enabled = !isBusy, modifier = Modifier.fillMaxWidth()) {
                    Text("Start 3-Beacon Trail (60m)")
                }
            }
        }
    }
    val s = hub.streak
    Card(
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.5f)),
        modifier = Modifier.fillMaxWidth(),
    ) {
        Column(modifier = Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
            Text(
                text = "Walk Streak: ${s.days} day${if (s.days == 1) "" else "s"} (+${s.bonusPct}% Yield)",
                style = MaterialTheme.typography.titleSmall,
                fontWeight = FontWeight.Bold,
            )
            Text(
                text = when {
                    s.activeToday -> "Walked today! Keep going (+10%/day up to +50%)."
                    s.graceUsedWeek -> "Walk today to keep your streak (weekly rain-day grace used)."
                    else -> "Walk today to extend your streak (1 free rain-day grace/week)."
                },
                style = MaterialTheme.typography.bodySmall,
            )
        }
    }

    Text("Daily Contracts", style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.Bold)
    for (c in hub.contracts) {
        val frac = (c.progress.toFloat() / c.target.coerceAtLeast(1).toFloat()).coerceIn(0f, 1f)
        Card(
            colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.5f)),
            modifier = Modifier.fillMaxWidth(),
        ) {
            Column(modifier = Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    Text(c.title, style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.SemiBold)
                    Text("${c.progress}/${c.target}", style = MaterialTheme.typography.labelMedium, fontWeight = FontWeight.Bold)
                }
                LinearProgressIndicator(progress = { frac }, modifier = Modifier.fillMaxWidth())
                val parts = buildList {
                    if (c.rewardCoins > 0) add("${c.rewardCoins}c")
                    if (c.rewardEra > 0) add("${c.rewardEra} Era")
                    if (c.rewardResources.food > 0) add("${c.rewardResources.food}F")
                    if (c.rewardResources.wood > 0) add("${c.rewardResources.wood}W")
                    if (c.rewardResources.stone > 0) add("${c.rewardResources.stone}S")
                    if (c.rewardResources.science > 0) add("${c.rewardResources.science} Sci")
                }
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text("Reward: ${parts.joinToString(" • ")}", style = MaterialTheme.typography.labelSmall)
                    when {
                        c.claimed -> Text("Claimed", style = MaterialTheme.typography.labelMedium, color = Color(0xFF2E7D32), fontWeight = FontWeight.Bold)
                        c.completed -> Button(onClick = { onClaimContract(c.id) }, enabled = !isBusy) { Text("Claim") }
                        else -> Text("In progress", style = MaterialTheme.typography.labelSmall)
                    }
                }
            }
        }
    }
}

@Composable
private fun CoopProjectTab(
    hub: SocialHubResponse,
    player: PlayerProfile?,
    isBusy: Boolean,
    wonders: List<FactionWonderDto>,
    remoteListings: List<RemoteMarketListingDto>,
    onContributeProject: (wood: Int, stone: Int, food: Int) -> Unit,
    onStartFestival: () -> Unit,
    onSynthesizeRelic: () -> Unit,
    onContributeWonder: (String, ContributeWonderRequest) -> Unit,
) {
    val wp = hub.weeklyProject
    Card(
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.55f)),
        modifier = Modifier.fillMaxWidth(),
    ) {
        Column(modifier = Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Text("${wp.weekKey} • ${wp.title}", style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold)
            Text(wp.description, style = MaterialTheme.typography.bodySmall)
            wp.resetsAt?.takeIf { wp.status == "active" }?.let { resetIso ->
                val resetText = formatRolloverCountdown(resetIso)
                if (resetText.isNotBlank()) {
                    Text(
                        resetText,
                        style = MaterialTheme.typography.labelSmall,
                        color = Color(0xFF8C5820),
                        fontWeight = FontWeight.SemiBold,
                    )
                }
            }
            if (wp.harvestBuffActive) {
                Text(
                    "Active Faction Buff: +25% Harvest Yields!",
                    style = MaterialTheme.typography.labelMedium,
                    color = Color(0xFF2E7D32),
                    fontWeight = FontWeight.Bold,
                )
            }
            ProjectBar("Wood", wp.progressWood, wp.targetWood, "You: ${wp.myWood}")
            ProjectBar("Stone", wp.progressStone, wp.targetStone, "You: ${wp.myStone}")
            ProjectBar("Food", wp.progressFood, wp.targetFood, "You: ${wp.myFood}")
            ProjectBar("Walk (m)", wp.progressWalkM, wp.targetWalkM, "You: ${wp.myWalkM}m")
        }
    }

    if (wp.status != "completed" && player != null) {
        val remW = (wp.targetWood - wp.progressWood).coerceAtLeast(0)
        val remS = (wp.targetStone - wp.progressStone).coerceAtLeast(0)
        val remF = (wp.targetFood - wp.progressFood).coerceAtLeast(0)
        Text("Contribute Resources", style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.Bold)
        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            OutlinedButton(
                onClick = { onContributeProject(15, 0, 0) },
                enabled = !isBusy && remW > 0 && player.resources.wood > 0,
                modifier = Modifier.weight(1f),
            ) { Text("+15W") }
            OutlinedButton(
                onClick = { onContributeProject(0, 15, 0) },
                enabled = !isBusy && remS > 0 && player.resources.stone > 0,
                modifier = Modifier.weight(1f),
            ) { Text("+15S") }
            OutlinedButton(
                onClick = { onContributeProject(0, 0, 15) },
                enabled = !isBusy && remF > 0 && player.resources.food > 0,
                modifier = Modifier.weight(1f),
            ) { Text("+15F") }
        }
        Text(
            "Completion pays +25 Coins & +30 Era Score to every contributor and unlocks +25% harvests for 7 days.",
            style = MaterialTheme.typography.labelSmall,
        )
    }

    if (player != null) {
        val unlocked = player.unlockedTechs.toSet()
        HorizontalDivider()
        Text("Festivals & Relic Synthesis", style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.Bold)
        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            OutlinedButton(
                onClick = onStartFestival,
                enabled = !isBusy && "harvest_festivals" in unlocked,
                modifier = Modifier.weight(1f),
            ) {
                Text(if ("harvest_festivals" in unlocked) "Festival (150F)" else "Festival (Tech)")
            }
            OutlinedButton(
                onClick = onSynthesizeRelic,
                enabled = !isBusy && "antiquities" in unlocked && player.resources.science >= 150 && player.coins >= 30,
                modifier = Modifier.weight(1f),
            ) {
                Text(if ("antiquities" in unlocked) "Forge Relic" else "Relic (Tech)")
            }
        }
    }

    if (wonders.isNotEmpty()) {
        HorizontalDivider()
        Text("Faction Wonders", style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.Bold)
        for (w in wonders) {
            val spriteRes = when (w.spriteKey) {
                "wonder_great_windmill" -> R.drawable.wonder_great_windmill
                "wonder_grand_observatory" -> R.drawable.wonder_grand_observatory
                "wonder_horizon_spire" -> R.drawable.wonder_horizon_spire
                else -> R.drawable.struct_monument_lv2
            }
            Card(
                colors = CardDefaults.cardColors(containerColor = Color(0xFFFFF8E8)),
                modifier = Modifier.fillMaxWidth(),
            ) {
                Column(modifier = Modifier.padding(10.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        Image(painterResource(spriteRes), w.title, Modifier.size(40.dp))
                        Column(modifier = Modifier.weight(1f)) {
                            Text(w.title, style = MaterialTheme.typography.labelLarge, fontWeight = FontWeight.Bold)
                            Text(w.perkSummary, style = MaterialTheme.typography.labelSmall)
                        }
                    }
                    ProjectBar("Wood", w.woodProgress, w.woodTarget, "")
                    ProjectBar("Stone", w.stoneProgress, w.stoneTarget, "")
                    ProjectBar("Food", w.foodProgress, w.foodTarget, "")
                    ProjectBar("Science", w.scienceProgress, w.scienceTarget, "")
                    ProjectBar("Coins", w.coinsProgress, w.coinsTarget, "")
                    if (w.completedAt != null) {
                        Text("Completed!", style = MaterialTheme.typography.labelMedium, color = Color(0xFF2E7D32), fontWeight = FontWeight.Bold)
                    } else if (player != null) {
                        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                            OutlinedButton(
                                onClick = { onContributeWonder(w.slug, ContributeWonderRequest(wood = 25, stone = 25)) },
                                enabled = !isBusy && (player.resources.wood > 0 || player.resources.stone > 0),
                                modifier = Modifier.weight(1f),
                            ) { Text("+25W/S") }
                            OutlinedButton(
                                onClick = { onContributeWonder(w.slug, ContributeWonderRequest(food = 25, science = 25, coins = 10)) },
                                enabled = !isBusy && (player.resources.food > 0 || player.resources.science > 0 || player.coins > 0),
                                modifier = Modifier.weight(1f),
                            ) { Text("+25F/Sci") }
                        }
                    }
                }
            }
        }
    }

    if (remoteListings.isNotEmpty()) {
        HorizontalDivider()
        Text("Shared Faction Market Board", style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.Bold)
        for (item in remoteListings) {
            val label = if (item.resource == "relic") item.relicTitle.ifBlank { "Ancient Relic" } else "${item.qty} ${item.resource}"
            Text("• $label — ${item.priceCoins}c (${item.sellerUsername})", style = MaterialTheme.typography.bodySmall)
        }
    }

    if (hub.pastWeeklyProjects.isNotEmpty()) {
        HorizontalDivider()
        Text("Past Weekly Projects", style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.Bold)
        for (past in hub.pastWeeklyProjects) {
            val isDone = past.status == "completed"
            val badgeText = if (isDone) "Completed" else "Expired • 66% Salvaged"
            val badgeColor = if (isDone) Color(0xFF2E7D32) else Color(0xFFB26A00)
            Card(
                colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.4f)),
                modifier = Modifier.fillMaxWidth(),
            ) {
                Column(modifier = Modifier.padding(10.dp), verticalArrangement = Arrangement.spacedBy(3.dp)) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(
                            "${past.weekKey} • ${past.title}",
                            style = MaterialTheme.typography.labelLarge,
                            fontWeight = FontWeight.Bold,
                            modifier = Modifier.weight(1f),
                        )
                        Text(
                            badgeText,
                            style = MaterialTheme.typography.labelSmall,
                            fontWeight = FontWeight.Bold,
                            color = badgeColor,
                        )
                    }
                    Text(
                        "Final: W ${past.progressWood}/${past.targetWood} • S ${past.progressStone}/${past.targetStone} • F ${past.progressFood}/${past.targetFood} • ${past.progressWalkM}/${past.targetWalkM}m",
                        style = MaterialTheme.typography.labelSmall,
                    )
                    if (past.myWood > 0 || past.myStone > 0 || past.myFood > 0 || past.myWalkM > 0) {
                        Text(
                            "You: ${past.myWood}W • ${past.myStone}S • ${past.myFood}F • ${past.myWalkM}m",
                            style = MaterialTheme.typography.labelSmall,
                        )
                    }
                }
            }
        }
    }
}

private fun formatRolloverCountdown(resetsAtIso: String): String {
    return runCatching {
        val targetMs = java.time.Instant.parse(resetsAtIso).toEpochMilli()
        val diffMs = targetMs - System.currentTimeMillis()
        if (diffMs <= 0L) return "Resets soon (Mon 00:00 UTC)"
        val totalHours = diffMs / 3_600_000L
        val days = totalHours / 24L
        val hours = totalHours % 24L
        if (days > 0L) "Resets in ${days}d ${hours}h (Mon 00:00 UTC)"
        else "Resets in ${hours.coerceAtLeast(1)}h (Mon 00:00 UTC)"
    }.getOrDefault("")
}

@Composable
private fun ProjectBar(label: String, progress: Int, target: Int, note: String) {
    val frac = (progress.toFloat() / target.coerceAtLeast(1).toFloat()).coerceIn(0f, 1f)
    Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
            Text("$label: $progress / $target", style = MaterialTheme.typography.labelSmall, fontWeight = FontWeight.SemiBold)
            Text(note, style = MaterialTheme.typography.labelSmall)
        }
        LinearProgressIndicator(progress = { frac }, modifier = Modifier.fillMaxWidth())
    }
}

@Composable
private fun ChronicleTab(hub: SocialHubResponse) {
    if (hub.chronicle.isEmpty()) {
        Text("No recent Town Chronicle events in your visible area yet.", style = MaterialTheme.typography.bodySmall)
        return
    }
    for (entry in hub.chronicle) {
        Text(entry.summary, style = MaterialTheme.typography.bodyMedium)
        HorizontalDivider()
    }
}

@Composable
private fun LeaderboardsTab(hub: SocialHubResponse) {
    val lb = hub.leaderboards
    LeaderboardSection("Era Score", lb.eraScore, "")
    LeaderboardSection("Walked Distance", lb.walkedKm, " km")
    LeaderboardSection("Relics Collected", lb.relicCount, "")
    LeaderboardSection("Active Stewards", lb.stewardStructures, "")
}

@Composable
private fun LeaderboardSection(title: String, rows: List<LeaderboardEntryDto>, suffix: String) {
    Text(title, style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.Bold)
    for (r in rows) {
        val valueStr = if (suffix == " km") String.format("%.2f%s", r.value, suffix) else "${r.value.toInt()}$suffix"
        Row(
            modifier = Modifier.fillMaxWidth().padding(vertical = 2.dp),
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Text(
                text = "#${r.rank} ${r.username}${if (r.isMe) " (you)" else ""}",
                style = MaterialTheme.typography.bodySmall,
                fontWeight = if (r.isMe) FontWeight.Bold else FontWeight.Normal,
                color = if (r.isMe) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurface,
            )
            Text(valueStr, style = MaterialTheme.typography.bodySmall, fontWeight = FontWeight.SemiBold)
        }
    }
    HorizontalDivider()
}

@Composable
private fun StatsTab(hub: SocialHubResponse, factionName: String) {
    val context = LocalContext.current
    val ps = hub.playerStats
    val fs = hub.factionStats
    if (ps == null && fs == null) {
        Text("Stats unavailable right now.", style = MaterialTheme.typography.bodySmall)
        return
    }
    if (ps != null) {
        val km = String.format(java.util.Locale.US, "%.2f", ps.walkedMeters / 1000.0)
        Card(
            colors = CardDefaults.cardColors(containerColor = Color(0xFFFFF8E8)),
            modifier = Modifier.fillMaxWidth(),
        ) {
            Column(modifier = Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(5.dp)) {
                Text("My Stats — ${ps.username}", style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold)
                Text("Era ${ps.era} (${ps.eraName}) • ${ps.eraScore} Era Score", style = MaterialTheme.typography.bodySmall, fontWeight = FontWeight.SemiBold)
                Text("Walked: $km km • Streak: ${ps.streakDays} day(s)", style = MaterialTheme.typography.bodySmall)
                Text("Hexes: ${ps.hexesDiscovered} (${ps.firstDiscoveries} first discoveries)", style = MaterialTheme.typography.bodySmall)
                Text("Relics: ${ps.relicsCollected}/${ps.relicsTotal} (${ps.rareRelicsCollected} rare)", style = MaterialTheme.typography.bodySmall)
                Text("Techs: ${ps.techsUnlocked}/${ps.techsTotal}", style = MaterialTheme.typography.bodySmall)
                Text("Built: ${ps.structuresBuilt} • Stewarded: ${ps.structuresStewarded}", style = MaterialTheme.typography.bodySmall)
                Text("Calamities Fixed: ${ps.calamitiesFixed} • Trails: ${ps.trailsCompleted} • Contracts: ${ps.contractsCompleted}", style = MaterialTheme.typography.bodySmall)
                Spacer(modifier = Modifier.height(4.dp))
                Button(
                    onClick = { StatsShareCard.sharePlayerStatsCard(context, ps, factionName) },
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Text("Share My Stats Card")
                }
            }
        }
    }
    if (fs != null) {
        val fKm = String.format(java.util.Locale.US, "%.2f", fs.totalWalkedMeters / 1000.0)
        Card(
            colors = CardDefaults.cardColors(containerColor = Color(0xFFF1EBDC)),
            modifier = Modifier.fillMaxWidth(),
        ) {
            Column(modifier = Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(5.dp)) {
                Text("Faction Stats — ${fs.factionName}", style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold)
                Text("Members: ${fs.memberCount} (${fs.activePlayers72h} active 72h)", style = MaterialTheme.typography.bodySmall)
                Text("Pop: ${fs.population} (${fs.housingPopulation} Housing + ${fs.territoryPopulation} Territory)", style = MaterialTheme.typography.bodySmall, fontWeight = FontWeight.SemiBold)
                Text("Total Walked: $fKm km • Total Era: ${fs.totalEraScore}", style = MaterialTheme.typography.bodySmall)
                Text("Vision: ${fs.uniqueVisionHexes} hexes (+1 Pop / 20 hexes) • Structures: ${fs.totalStructures}", style = MaterialTheme.typography.bodySmall)
                Text("Relics: ${fs.totalRelics} • Wonders: ${fs.wondersCompleted} • Calamities Fixed: ${fs.calamitiesFixed}", style = MaterialTheme.typography.bodySmall)
                Text("Granary: ${fs.granaryFood.toInt()} / ${fs.granaryCap} Food", style = MaterialTheme.typography.bodySmall)
            }
        }
    }
}
