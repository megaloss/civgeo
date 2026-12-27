package nl.yurick.civ.ui

import android.Manifest
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.provider.Settings
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Slider
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.Checkbox
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import androidx.core.content.ContextCompat
import nl.yurick.civ.BuildConfig
import nl.yurick.civ.R

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun SettingsScreen(
    state: GameUiState,
    viewModel: GameViewModel,
) {
    BackHandler { viewModel.closeSettings() }

    val context = LocalContext.current
    val settings = state.settings

    var serverUrlInput by remember(state.serverUrl) { mutableStateOf(state.serverUrl) }
    var currentPass by remember { mutableStateOf("") }
    var newPass by remember { mutableStateOf("") }
    var confirmPass by remember { mutableStateOf("") }
    var recoveryPass by remember { mutableStateOf("") }
    var showRecoveryDialog by remember { mutableStateOf(false) }
    var showResetDialog by remember { mutableStateOf(false) }
    var resetStructures by remember { mutableStateOf(true) }
    var showFeedbackDialog by remember { mutableStateOf(false) }
    var feedbackKind by remember { mutableStateOf("bug") }
    var feedbackText by remember { mutableStateOf("") }
    var feedbackIncludeHex by remember { mutableStateOf(false) }
    var feedbackError by remember { mutableStateOf<String?>(null) }

    var hasFgLocation by remember {
        mutableStateOf(
            ContextCompat.checkSelfPermission(context, Manifest.permission.ACCESS_FINE_LOCATION) ==
                PackageManager.PERMISSION_GRANTED ||
                ContextCompat.checkSelfPermission(context, Manifest.permission.ACCESS_COARSE_LOCATION) ==
                PackageManager.PERMISSION_GRANTED,
        )
    }
    var hasBgLocation by remember {
        mutableStateOf(
            Build.VERSION.SDK_INT < Build.VERSION_CODES.Q ||
                ContextCompat.checkSelfPermission(context, Manifest.permission.ACCESS_BACKGROUND_LOCATION) ==
                PackageManager.PERMISSION_GRANTED,
        )
    }

    val bgLocationLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.RequestPermission(),
    ) { granted ->
        hasBgLocation = granted
    }
    val notificationLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.RequestPermission(),
    ) { _ -> }
    val fgLocationLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.RequestMultiplePermissions(),
    ) { perms ->
        hasFgLocation = perms[Manifest.permission.ACCESS_FINE_LOCATION] == true ||
            perms[Manifest.permission.ACCESS_COARSE_LOCATION] == true
        if (hasFgLocation) {
            viewModel.updateSettings(settings.copy(backgroundTrackingEnabled = true))
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
                notificationLauncher.launch(Manifest.permission.POST_NOTIFICATIONS)
            }
        }
    }

    Scaffold(
        topBar = {
            TopAppBar(
                modifier = Modifier.statusBarsPadding(),
                title = { Text("Settings", fontWeight = FontWeight.Bold) },
                navigationIcon = {
                    IconButton(onClick = viewModel::closeSettings) {
                        Icon(
                            imageVector = Icons.AutoMirrored.Filled.ArrowBack,
                            contentDescription = "Back to map",
                        )
                    }
                },
            )
        },
    ) { innerPadding ->
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(innerPadding)
                .navigationBarsPadding()
                .verticalScroll(rememberScrollState())
                .padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            // 0. Kin & Era Evolution Tier Card
            SectionCard("Kin & Avatar Evolution") {
                val player = state.player
                val spec = KinCatalog.specById(player?.kin)
                if (player != null && spec != null) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(12.dp),
                    ) {
                        Image(
                            painter = painterResource(KinCatalog.drawableRes(player.avatarSpriteKey)),
                            contentDescription = spec.name,
                            modifier = Modifier.size(56.dp),
                        )
                        Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                            Text(
                                text = player.kinName ?: spec.name,
                                style = MaterialTheme.typography.titleMedium,
                                fontWeight = FontWeight.Bold,
                            )
                            Text(
                                text = "${KinCatalog.tierLabel(player.avatarTier)} • ${spec.paletteLabel}",
                                style = MaterialTheme.typography.labelMedium,
                                color = spec.accent,
                            )
                            Text(
                                text = player.kinPerkSummary ?: spec.perkSummary,
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.8f),
                            )
                        }
                    }
                } else {
                    Text(
                        text = "No Kin selected yet. Return to the map to pick your starting Kin and unlock evolving avatars.",
                        style = MaterialTheme.typography.bodySmall,
                    )
                }
            }

            // 1. Background / Screen-Off Exploration & Map Controls
            SectionCard("Exploration & Screen-Off Mode") {
                SettingSwitchRow(
                    title = "Background / Screen-Off Tracking",
                    subtitle = if (state.isBackgroundRunning) {
                        "Active — running location updates with persistent notification"
                    } else {
                        "Keep discovering hexes and logging distance when screen is off"
                    },
                    checked = settings.backgroundTrackingEnabled,
                    onCheckedChange = { enable ->
                        if (enable && !hasFgLocation) {
                            fgLocationLauncher.launch(
                                arrayOf(
                                    Manifest.permission.ACCESS_FINE_LOCATION,
                                    Manifest.permission.ACCESS_COARSE_LOCATION,
                                ),
                            )
                        } else {
                            viewModel.updateSettings(settings.copy(backgroundTrackingEnabled = enable))
                            if (enable && Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
                                ContextCompat.checkSelfPermission(context, Manifest.permission.POST_NOTIFICATIONS) !=
                                PackageManager.PERMISSION_GRANTED
                            ) {
                                notificationLauncher.launch(Manifest.permission.POST_NOTIFICATIONS)
                            }
                        }
                    },
                )

                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q && !hasBgLocation) {
                    HorizontalDivider(modifier = Modifier.padding(vertical = 6.dp))
                    Text(
                        text = "Tip: Allow 'All the time' location permission for reliable tracking when the screen stays off.",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.78f),
                    )
                    Row(
                        modifier = Modifier.padding(top = 6.dp),
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        OutlinedButton(
                            onClick = {
                                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
                                    context.startActivity(
                                        Intent(
                                            Settings.ACTION_APPLICATION_DETAILS_SETTINGS,
                                            Uri.fromParts("package", context.packageName, null),
                                        ),
                                    )
                                } else {
                                    bgLocationLauncher.launch(Manifest.permission.ACCESS_BACKGROUND_LOCATION)
                                }
                            },
                        ) {
                            Text("Allow Always in Settings")
                        }
                    }
                }

                HorizontalDivider(modifier = Modifier.padding(vertical = 6.dp))
                Text(
                    text = "GPS Update Interval",
                    style = MaterialTheme.typography.titleSmall,
                    fontWeight = FontWeight.SemiBold,
                )
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    for ((mode, label) in listOf(
                        "high" to "High (6s)",
                        "balanced" to "Balanced (10s)",
                        "saver" to "Saver (15s)",
                    )) {
                        FilterChip(
                            selected = settings.gpsIntervalMode == mode,
                            onClick = {
                                viewModel.updateSettings(settings.copy(gpsIntervalMode = mode))
                            },
                            label = { Text(label) },
                        )
                    }
                }

                HorizontalDivider(modifier = Modifier.padding(vertical = 6.dp))
                SettingSwitchRow(
                    title = "Heading-Up Compass Map",
                    subtitle = "Automatically rotate map bearing toward your walking direction",
                    checked = settings.headingUpCamera,
                    onCheckedChange = {
                        viewModel.updateSettings(settings.copy(headingUpCamera = it))
                    },
                )
            }

            // 2. Customizing Finding & Milestone Alerts
            SectionCard("Findings & Distance Alerts") {
                SettingSwitchRow(
                    title = "Rare Relics",
                    subtitle = "Alert when entering reach of an exclusive Relic",
                    checked = settings.alertRareRelics,
                    onCheckedChange = {
                        viewModel.updateSettings(settings.copy(alertRareRelics = it))
                    },
                )
                SettingSwitchRow(
                    title = "Ancient Ruins",
                    subtitle = "Alert when within reach of a co-op Ancient Ruin",
                    checked = settings.alertAncientRuins,
                    onCheckedChange = {
                        viewModel.updateSettings(settings.copy(alertAncientRuins = it))
                    },
                )
                SettingSwitchRow(
                    title = "Treasure Chests",
                    subtitle = "Alert when within reach of a Treasure Chest",
                    checked = settings.alertResourceCaches,
                    onCheckedChange = {
                        viewModel.updateSettings(settings.copy(alertResourceCaches = it))
                    },
                )
                SettingSwitchRow(
                    title = "Walk Milestones (500 m / 2 km)",
                    subtitle = "Notify on Supply Cart & Expedition rewards",
                    checked = settings.alertMilestones,
                    onCheckedChange = {
                        viewModel.updateSettings(settings.copy(alertMilestones = it))
                    },
                )
                SettingSwitchRow(
                    title = "Vibration on Alerts",
                    subtitle = "Double-pulse haptic buzz when a finding or milestone triggers",
                    checked = settings.alertVibrate,
                    onCheckedChange = {
                        viewModel.updateSettings(settings.copy(alertVibrate = it))
                    },
                )
                SettingSwitchRow(
                    title = "Sound Effects",
                    subtitle = "Short cozy cues for wood, fishing, stone, food, science & relics",
                    checked = settings.soundEffectsEnabled,
                    onCheckedChange = { enabled ->
                        viewModel.updateSettings(settings.copy(soundEffectsEnabled = enabled))
                        if (enabled) {
                            nl.yurick.civ.audio.SoundEffects.play(
                                context,
                                nl.yurick.civ.audio.CivSound.TREASURE_SPARKLE,
                                true,
                                settings.sfxVolume,
                            )
                        }
                    },
                )
                if (settings.soundEffectsEnabled) {
                    Column(modifier = Modifier.padding(horizontal = 4.dp)) {
                        Text(
                            text = "Sound Volume: ${(settings.sfxVolume * 100).toInt()}%",
                            style = MaterialTheme.typography.labelMedium,
                        )
                        Slider(
                            value = settings.sfxVolume,
                            onValueChange = { vol ->
                                viewModel.updateSettings(settings.copy(sfxVolume = vol))
                            },
                            onValueChangeFinished = {
                                nl.yurick.civ.audio.SoundEffects.play(
                                    context,
                                    nl.yurick.civ.audio.CivSound.SCIENCE_CHIME,
                                    true,
                                    settings.sfxVolume,
                                )
                            },
                            valueRange = 0f..1f,
                        )
                    }
                }
            }

            // 3. Account, Server & Password Change
            SectionCard("Account & Security") {
                Text(
                    text = "${state.player?.username ?: "Settler"} • ${state.player?.factionName ?: "Pijnacker-Delft Settlers"}",
                    style = MaterialTheme.typography.titleSmall,
                    fontWeight = FontWeight.SemiBold,
                )

                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    OutlinedTextField(
                        value = serverUrlInput,
                        onValueChange = { serverUrlInput = it },
                        label = { Text("Server URL") },
                        singleLine = true,
                        modifier = Modifier.weight(1f),
                    )
                    Button(
                        onClick = { viewModel.updateServerUrl(serverUrlInput) },
                        enabled = !state.isSettingsBusy,
                    ) {
                        Text("Save")
                    }
                }

                HorizontalDivider(modifier = Modifier.padding(vertical = 8.dp))
                Text(
                    text = "Change Password",
                    style = MaterialTheme.typography.titleSmall,
                    fontWeight = FontWeight.SemiBold,
                )
                OutlinedTextField(
                    value = currentPass,
                    onValueChange = { currentPass = it },
                    label = { Text("Current password") },
                    visualTransformation = PasswordVisualTransformation(),
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                )
                OutlinedTextField(
                    value = newPass,
                    onValueChange = { newPass = it },
                    label = { Text("New password (min 6 chars)") },
                    visualTransformation = PasswordVisualTransformation(),
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                )
                OutlinedTextField(
                    value = confirmPass,
                    onValueChange = { confirmPass = it },
                    label = { Text("Confirm new password") },
                    visualTransformation = PasswordVisualTransformation(),
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                )
                Button(
                    onClick = { viewModel.changePassword(currentPass, newPass, confirmPass) },
                    enabled = !state.isSettingsBusy,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Text(if (state.isSettingsBusy) "Updating..." else "Update Password")
                }

                if (!state.settingsFeedback.isNullOrBlank()) {
                    Text(
                        text = state.settingsFeedback,
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.primary,
                        fontWeight = FontWeight.Medium,
                    )
                }

                HorizontalDivider(modifier = Modifier.padding(vertical = 6.dp))
                OutlinedButton(
                    onClick = viewModel::logout,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Text("Log Out")
                }
            }

            SectionCard("Location Verification") {
                Text(
                    text = "A verified fix authorizes nearby actions for 10 minutes. If you moved since an old or legacy fix, restart verification with your password. This does not reset gameplay progress.",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.78f),
                )
                OutlinedButton(
                    onClick = { showRecoveryDialog = true },
                    enabled = !state.isSettingsBusy,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Text("Restart Location Verification")
                }
            }

            // 4. Existing away rules — informational only
            SectionCard("While You Are Away") {
                Text(
                    text = "Explored hexes shroud after 72 hours without vision coverage. " +
                        "An empty faction Granary starts Famine; its existing 48-hour grace ends before structure decay can begin. " +
                        "After 30 days of inactivity, the daily sweep reduces structure shares by 50%. " +
                        "Returning, keeping structures supplied, and staying active help avoid these existing rules.",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.78f),
                )
            }

            // 5. Restart Gameplay (Progress Reset)
            SectionCard("Restart Gameplay") {
                Text(
                    text = "Reset your personal Fog of War, harvests, finding claims, walked distance, Era Score to 0, and inventory back to a fresh start. Pioneer and Founder rewards already claimed stay claimed and cannot be received again.",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.78f),
                )
                Button(
                    onClick = { showResetDialog = true },
                    enabled = !state.isSettingsBusy,
                    colors = ButtonDefaults.buttonColors(
                        containerColor = MaterialTheme.colorScheme.error,
                    ),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Text("Restart Gameplay")
                }
            }

            // 6. Tester Feedback (allowlisted players only)
            if (state.player?.canSubmitFeedback == true) {
                SectionCard("Tester Feedback") {
                    Text(
                        text = "Spotted a bug or have an idea while walking? Send it directly to the developer's backlog (app version & GPS status are attached automatically).",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.78f),
                    )
                    Button(
                        onClick = {
                            feedbackError = null
                            showFeedbackDialog = true
                        },
                        enabled = !state.isSettingsBusy,
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Text("Report Bug or Idea")
                    }
                }
            }

            // 7. App Version & Manual Update Check
            SectionCard("App Version") {
                Text(
                    text = "Installed: v${BuildConfig.VERSION_NAME} (build ${BuildConfig.VERSION_CODE})",
                    style = MaterialTheme.typography.bodyMedium,
                )
                OutlinedButton(
                    onClick = { viewModel.checkForAppUpdate(userInitiated = true) },
                    enabled = !state.isSettingsBusy,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Text("Check for Updates")
                }
            }

            Spacer(modifier = Modifier.height(16.dp))
        }
    }

    if (showRecoveryDialog) {
        AlertDialog(
            onDismissRequest = { showRecoveryDialog = false },
            title = { Text("Restart Location Verification?") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text("This clears only your old GPS verification state. Inventory, discoveries, claims, structures, and Era progress stay unchanged. You will need two credible location reports at your current position.")
                    OutlinedTextField(
                        value = recoveryPass,
                        onValueChange = { recoveryPass = it },
                        label = { Text("Current password") },
                        visualTransformation = PasswordVisualTransformation(),
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
            },
            confirmButton = {
                Button(
                    onClick = {
                        showRecoveryDialog = false
                        viewModel.recoverLocation(recoveryPass)
                        recoveryPass = ""
                    },
                    enabled = recoveryPass.isNotBlank() && !state.isSettingsBusy,
                ) {
                    Text("Restart Verification")
                }
            },
            dismissButton = {
                TextButton(onClick = {
                    showRecoveryDialog = false
                    recoveryPass = ""
                }) { Text("Cancel") }
            },
        )
    }

    if (showFeedbackDialog) {
        AlertDialog(
            onDismissRequest = { if (!state.isSettingsBusy) showFeedbackDialog = false },
            title = { Text("Send Tester Feedback") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        FilterChip(
                            selected = feedbackKind == "bug",
                            onClick = { feedbackKind = "bug" },
                            label = { Text("Bug Report") },
                        )
                        FilterChip(
                            selected = feedbackKind == "idea",
                            onClick = { feedbackKind = "idea" },
                            label = { Text("Idea / Suggestion") },
                        )
                    }
                    OutlinedTextField(
                        value = feedbackText,
                        onValueChange = { if (it.length <= 2000) feedbackText = it },
                        label = {
                            Text(if (feedbackKind == "bug") "What went wrong?" else "Describe your idea")
                        },
                        minLines = 4,
                        maxLines = 8,
                        supportingText = { Text("${feedbackText.length}/2000") },
                        modifier = Modifier.fillMaxWidth(),
                    )
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Checkbox(
                            checked = feedbackIncludeHex,
                            onCheckedChange = { feedbackIncludeHex = it },
                        )
                        Text(
                            text = "Include my current hex (optional)",
                            style = MaterialTheme.typography.bodySmall,
                        )
                    }
                    if (!feedbackError.isNullOrBlank()) {
                        Text(
                            text = feedbackError.orEmpty(),
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.error,
                        )
                    }
                }
            },
            confirmButton = {
                Button(
                    onClick = {
                        feedbackError = null
                        viewModel.submitFeedback(feedbackKind, feedbackText, feedbackIncludeHex) { ok, msg ->
                            if (ok) {
                                feedbackText = ""
                                feedbackIncludeHex = false
                                showFeedbackDialog = false
                            } else {
                                feedbackError = msg
                            }
                        }
                    },
                    enabled = !state.isSettingsBusy && feedbackText.trim().length >= 3,
                ) {
                    Text(if (state.isSettingsBusy) "Sending..." else "Send")
                }
            },
            dismissButton = {
                TextButton(
                    onClick = { showFeedbackDialog = false },
                    enabled = !state.isSettingsBusy,
                ) { Text("Cancel") }
            },
        )
    }

    if (showResetDialog) {
        AlertDialog(
            onDismissRequest = { showResetDialog = false },
            title = { Text("Restart Gameplay?") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(
                        "This clears all hexes you discovered, 6h harvests, claimed and slotted Relics, walked distance, Era Score (0), personal Home Hut, active personal Market listings, and resets resources to 20 Food / 20 Wood / 10 Stone / 0 Science and 100 Coins.\n\n" +
                            "You return to Settler Era progress from 0. Claimed Pioneer/Founder rewards are permanent one-time account rewards and will not be granted again.\n\n" +
                            "Teammates' shares and escrowed Market listings are protected. Faction Granary food is adjusted by your fed share and clamped to capacity (or reset to 100 Food if solo).",
                    )
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Checkbox(
                            checked = resetStructures,
                            onCheckedChange = { resetStructures = it },
                        )
                        Text(
                            text = "Also remove solo co-op structures I built",
                            style = MaterialTheme.typography.bodyMedium,
                        )
                    }
                }
            },
            confirmButton = {
                Button(
                    onClick = {
                        showResetDialog = false
                        viewModel.resetGameplay(resetStructures)
                    },
                    colors = ButtonDefaults.buttonColors(
                        containerColor = MaterialTheme.colorScheme.error,
                    ),
                ) {
                    Text("Reset Now")
                }
            },
            dismissButton = {
                TextButton(onClick = { showResetDialog = false }) {
                    Text("Cancel")
                }
            },
        )
    }
}

@Composable
private fun SectionCard(
    title: String,
    content: @Composable () -> Unit,
) {
    Card(
        colors = CardDefaults.cardColors(
            containerColor = MaterialTheme.colorScheme.surface,
        ),
        modifier = Modifier.fillMaxWidth(),
    ) {
        Column(
            modifier = Modifier.padding(14.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Text(
                text = title,
                style = MaterialTheme.typography.titleMedium,
                fontWeight = FontWeight.Bold,
            )
            content()
        }
    }
}

@Composable
private fun SettingSwitchRow(
    title: String,
    subtitle: String,
    checked: Boolean,
    onCheckedChange: (Boolean) -> Unit,
) {
    Row(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(modifier = Modifier.weight(1f).padding(end = 12.dp)) {
            Text(
                text = title,
                style = MaterialTheme.typography.bodyMedium,
                fontWeight = FontWeight.Medium,
            )
            Text(
                text = subtitle,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.72f),
            )
        }
        Switch(checked = checked, onCheckedChange = onCheckedChange)
    }
}
