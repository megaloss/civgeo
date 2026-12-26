package nl.yurick.civ.location

import android.Manifest
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.media.AudioAttributes
import android.media.RingtoneManager
import android.os.Build
import android.os.VibrationAttributes
import android.os.VibrationEffect
import android.os.Vibrator
import android.os.VibratorManager
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import androidx.core.content.ContextCompat
import nl.yurick.civ.MainActivity
import nl.yurick.civ.R
import nl.yurick.civ.data.FindingDto
import nl.yurick.civ.data.GameSettings

object AlertNotifier {
    const val CHANNEL_BACKGROUND = "civ_exploration_bg"
    const val CHANNEL_ALERTS = "civ_finding_alerts_v2"
    private val ALERT_VIBRATE_PATTERN = longArrayOf(0L, 140L, 80L, 180L)

    fun ensureChannels(context: Context) {
        val mgr = context.getSystemService(NotificationManager::class.java) ?: return
        if (mgr.getNotificationChannel(CHANNEL_BACKGROUND) == null) {
            mgr.createNotificationChannel(
                NotificationChannel(
                    CHANNEL_BACKGROUND,
                    "Background Exploration",
                    NotificationManager.IMPORTANCE_LOW,
                ).apply {
                    description = "Shows live walking distance and Era Score while exploring in the background."
                },
            )
        }
        if (mgr.getNotificationChannel(CHANNEL_ALERTS) == null) {
            val defaultSound = RingtoneManager.getDefaultUri(RingtoneManager.TYPE_NOTIFICATION)
            val soundAttrs = AudioAttributes.Builder()
                .setUsage(AudioAttributes.USAGE_NOTIFICATION)
                .setContentType(AudioAttributes.CONTENT_TYPE_SONIFICATION)
                .build()
            mgr.createNotificationChannel(
                NotificationChannel(
                    CHANNEL_ALERTS,
                    "Findings & Milestones",
                    NotificationManager.IMPORTANCE_HIGH,
                ).apply {
                    description = "Alerts with sound and vibration when you walk within reach of a Relic, Ruin, Chest, or distance milestone."
                    enableVibration(true)
                    vibrationPattern = ALERT_VIBRATE_PATTERN
                    setSound(defaultSound, soundAttrs)
                },
            )
        }
    }

    fun shouldAlertFinding(kind: String, settings: GameSettings): Boolean = when (kind) {
        "rare_relic" -> settings.alertRareRelics
        "ancient_ruin" -> settings.alertAncientRuins
        else -> settings.alertResourceCaches
    }

    fun triggerVibration(context: Context, settings: GameSettings) {
        if (!settings.alertVibrate) return
        runCatching {
            val vibrator = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
                context.getSystemService(VibratorManager::class.java)?.defaultVibrator
            } else {
                @Suppress("DEPRECATION")
                context.getSystemService(Vibrator::class.java)
            } ?: return
            val effect = VibrationEffect.createWaveform(ALERT_VIBRATE_PATTERN, -1)
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
                val attrs = VibrationAttributes.Builder()
                    .setUsage(VibrationAttributes.USAGE_NOTIFICATION)
                    .build()
                vibrator.vibrate(effect, attrs)
            } else {
                @Suppress("DEPRECATION")
                vibrator.vibrate(effect)
            }
        }
    }

    fun notifyFindingInRange(context: Context, finding: FindingDto, settings: GameSettings) {
        if (!shouldAlertFinding(finding.kind, settings)) return
        ensureChannels(context)
        val kindName = when (finding.kind) {
            "rare_relic" -> "Rare Relic Nearby"
            "ancient_ruin" -> "Ancient Ruin Nearby"
            else -> "Treasure Chest Nearby"
        }
        postNotification(
            context = context,
            id = 2000 + (finding.id.hashCode() and 0x7FFF),
            title = kindName,
            text = "${finding.title} is within reach to claim!",
        )
        triggerVibration(context, settings)
    }

    fun notifyAutopilotSummary(context: Context, title: String, text: String, settings: GameSettings) {
        ensureChannels(context)
        postNotification(
            context = context,
            id = 3100,
            title = title,
            text = text,
        )
        triggerVibration(context, settings)
    }

    fun notifyTechUnlocked(context: Context, techTitle: String, settings: GameSettings) {
        ensureChannels(context)
        postNotification(
            context = context,
            id = 3200 + (techTitle.hashCode() and 0x7FF),
            title = "Research Complete!",
            text = "$techTitle unlocked after your walk!",
        )
        triggerVibration(context, settings)
    }

    fun notifyMilestone(context: Context, milestoneCode: String, settings: GameSettings) {
        if (!settings.alertMilestones) return
        ensureChannels(context)
        val (title, text) = when (milestoneCode) {
            "expedition_2km" -> "Expedition Milestone (2 km)" to "+10 Science, +20 Era Score unlocked!"
            else -> "Supply Cart Arrived (500 m)" to "+5 Food, +5 Wood, +3 Stone unlocked!"
        }
        postNotification(
            context = context,
            id = 3000 + (milestoneCode.hashCode() and 0x7FF),
            title = title,
            text = text,
        )
        triggerVibration(context, settings)
    }

    private fun postNotification(context: Context, id: Int, title: String, text: String) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
            ContextCompat.checkSelfPermission(context, Manifest.permission.POST_NOTIFICATIONS) !=
            PackageManager.PERMISSION_GRANTED
        ) {
            return
        }
        val launchIntent = Intent(context, MainActivity::class.java).apply {
            flags = Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP
        }
        val contentPending = PendingIntent.getActivity(
            context,
            0,
            launchIntent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
        val notif = NotificationCompat.Builder(context, CHANNEL_ALERTS)
            .setSmallIcon(R.drawable.hud_era)
            .setContentTitle(title)
            .setContentText(text)
            .setContentIntent(contentPending)
            .setAutoCancel(true)
            .setPriority(NotificationCompat.PRIORITY_HIGH)
            .build()
        NotificationManagerCompat.from(context).notify(id, notif)
    }
}
