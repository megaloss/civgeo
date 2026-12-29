package nl.yurick.civ.location

import android.Manifest
import android.app.Notification
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.IBinder
import androidx.core.app.NotificationCompat
import androidx.core.app.ServiceCompat
import androidx.core.content.ContextCompat
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.launch
import nl.yurick.civ.MainActivity
import nl.yurick.civ.R
import nl.yurick.civ.data.ApiException
import nl.yurick.civ.data.CivApiClient
import nl.yurick.civ.data.LocationRequest
import nl.yurick.civ.data.SessionStore
import java.util.concurrent.atomic.AtomicLong

class ExplorationForegroundService : Service() {

    private val serviceScope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private lateinit var sessionStore: SessionStore
    private lateinit var locationTracker: LocationTracker
    private val api = CivApiClient()

    @Volatile
    private var latestSeq: Long = 0L

    @Volatile
    private var lastSubmittedAtMs: Long = 0L

    private val locationRequestSeq = AtomicLong(0L)

    @Volatile
    private var latestAppliedSeq: Long = 0L

    @Volatile
    private var activeIntervalMode: String? = null

    @Volatile
    private var isTrackingStarted: Boolean = false

    private val alertedFindingIds = mutableSetOf<String>()

    override fun onCreate() {
        super.onCreate()
        sessionStore = SessionStore(this)
        locationTracker = LocationTracker(this)
        AlertNotifier.ensureChannels(this)
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (intent?.action == ACTION_STOP) {
            val current = sessionStore.loadSettings()
            if (current.backgroundTrackingEnabled) {
                sessionStore.saveSettings(current.copy(backgroundTrackingEnabled = false))
            }
            stopServiceGracefully()
            return START_NOT_STICKY
        }

        val session = sessionStore.load()
        if (session.token.isNullOrBlank() || !hasLocationPermission()) {
            stopServiceGracefully()
            return START_NOT_STICKY
        }

        val notification = buildOngoingNotification("Exploring Pijnacker-Delft in background...")
        val fgsType = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            ServiceInfo.FOREGROUND_SERVICE_TYPE_LOCATION
        } else {
            0
        }
        runCatching {
            ServiceCompat.startForeground(this, ONGOING_NOTIF_ID, notification, fgsType)
        }.onFailure {
            stopServiceGracefully()
            return START_NOT_STICKY
        }

        ExplorationBus.setRunning(true)
        val settings = sessionStore.loadSettings()
        if (isTrackingStarted && ExplorationBus.isServiceRunning.value && activeIntervalMode == settings.gpsIntervalMode) {
            return START_STICKY
        }
        activeIntervalMode = settings.gpsIntervalMode
        isTrackingStarted = true
        locationTracker.start(intervalMode = settings.gpsIntervalMode) { loc ->
            handleLocationFix(loc.latitude, loc.longitude, loc.accuracy)
        }
        return START_STICKY
    }

    private fun handleLocationFix(lat: Double, lon: Double, accuracyM: Float) {
        val session = sessionStore.load()
        val token = session.token ?: run {
            stopServiceGracefully()
            return
        }

        ExplorationBus.emitRawLocation(session.serverUrl, token, lat, lon, accuracyM)

        val nowMs = System.currentTimeMillis()
        if (nowMs - lastSubmittedAtMs < 4000L) return
        lastSubmittedAtMs = nowMs

        val reqSeq = locationRequestSeq.incrementAndGet()

        serviceScope.launch {
            runCatching {
                api.updateLocation(
                    baseUrl = session.serverUrl,
                    token = token,
                    req = LocationRequest(
                        lat = lat,
                        lon = lon,
                        accuracyM = accuracyM,
                        sinceSeq = latestSeq,
                    ),
                )
            }.onSuccess { res ->
                if (reqSeq < latestAppliedSeq) return@onSuccess
                latestAppliedSeq = reqSeq
                latestSeq = maxOf(latestSeq, res.latestSeq)
                ExplorationBus.emitSync(BackgroundLocationSync(session.serverUrl, token, lat, lon, accuracyM, res))

                val liveSettings = sessionStore.loadSettings()
                val visibleHexes = res.hexes.map { it.h3Index }.toSet()
                for (finding in res.findings) {
                    if (finding.h3Index in visibleHexes &&
                        finding.h3Index in res.inRangeH3 &&
                        alertedFindingIds.add(finding.id)
                    ) {
                        AlertNotifier.notifyFindingInRange(this@ExplorationForegroundService, finding, liveSettings)
                    }
                }
                for (milestone in res.milestonesUnlocked) {
                    AlertNotifier.notifyMilestone(this@ExplorationForegroundService, milestone, liveSettings)
                }
                if (res.techCompletedTitle.isNotBlank()) {
                    AlertNotifier.notifyTechUnlocked(this@ExplorationForegroundService, res.techCompletedTitle, liveSettings)
                }
                res.autopilot?.takeIf { it.totalActions > 0 }?.let { ap ->
                    val g = ap.resourcesGained
                    val summary = buildList {
                        if (g.food > 0) add("+${g.food}F")
                        if (g.wood > 0) add("+${g.wood}W")
                        if (g.stone > 0) add("+${g.stone}S")
                        if (g.science > 0) add("+${g.science} Sci")
                        if (ap.coinsGained > 0) add("+${ap.coinsGained}c")
                    }.joinToString(" ")
                    AlertNotifier.notifyAutopilotSummary(
                        this@ExplorationForegroundService,
                        "Autopilot: ${ap.totalActions} action(s)",
                        summary.ifBlank { "Collected supplies during your walk!" },
                        liveSettings,
                    )
                }

                val km = String.format("%.2f", res.player.walkedMeters / 1000.0)
                val nextText = "Walked $km km • Era ${res.player.eraScore}"
                val nm = getSystemService(NotificationManager::class.java)
                nm?.notify(ONGOING_NOTIF_ID, buildOngoingNotification(nextText))
            }.onFailure { err ->
                if (err is ApiException && err.status == 401) {
                    stopServiceGracefully()
                } else {
                    ExplorationBus.emitError(
                        BackgroundLocationError(
                            serverUrl = session.serverUrl,
                            token = token,
                            accuracyM = accuracyM,
                            errorCode = (err as? ApiException)?.code,
                            message = err.message ?: "Network error",
                        ),
                    )
                }
            }
        }
    }

    private fun buildOngoingNotification(contentText: String): Notification {
        val launchIntent = Intent(this, MainActivity::class.java).apply {
            flags = Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP
        }
        val contentPending = PendingIntent.getActivity(
            this,
            0,
            launchIntent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )

        val stopIntent = Intent(this, ExplorationForegroundService::class.java).apply {
            action = ACTION_STOP
        }
        val stopPending = PendingIntent.getService(
            this,
            1,
            stopIntent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )

        return NotificationCompat.Builder(this, AlertNotifier.CHANNEL_BACKGROUND)
            .setSmallIcon(R.drawable.hud_era)
            .setContentTitle("CivGeo Exploring")
            .setContentText(contentText)
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .setContentIntent(contentPending)
            .addAction(0, "Stop", stopPending)
            .setWhen(System.currentTimeMillis().coerceAtLeast(1L))
            .setShowWhen(false)
            .setPriority(NotificationCompat.PRIORITY_LOW)
            .build()
    }

    private fun hasLocationPermission(): Boolean =
        ContextCompat.checkSelfPermission(this, Manifest.permission.ACCESS_FINE_LOCATION) == PackageManager.PERMISSION_GRANTED ||
            ContextCompat.checkSelfPermission(this, Manifest.permission.ACCESS_COARSE_LOCATION) == PackageManager.PERMISSION_GRANTED

    private fun stopServiceGracefully() {
        isTrackingStarted = false
        activeIntervalMode = null
        ExplorationBus.setRunning(false)
        locationTracker.stop()
        ServiceCompat.stopForeground(this, ServiceCompat.STOP_FOREGROUND_REMOVE)
        stopSelf()
    }

    override fun onDestroy() {
        isTrackingStarted = false
        activeIntervalMode = null
        ExplorationBus.setRunning(false)
        locationTracker.stop()
        serviceScope.cancel()
        super.onDestroy()
    }

    override fun onBind(intent: Intent?): IBinder? = null

    companion object {
        private const val ONGOING_NOTIF_ID = 1001
        const val ACTION_START = "nl.yurick.civ.action.START_EXPLORATION"
        const val ACTION_STOP = "nl.yurick.civ.action.STOP_EXPLORATION"

        fun start(context: Context) {
            val intent = Intent(context, ExplorationForegroundService::class.java).apply {
                action = ACTION_START
            }
            runCatching {
                ContextCompat.startForegroundService(context, intent)
            }
        }

        fun stop(context: Context) {
            val intent = Intent(context, ExplorationForegroundService::class.java)
            runCatching {
                context.stopService(intent)
            }
        }
    }
}
