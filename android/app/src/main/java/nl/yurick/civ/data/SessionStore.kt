package nl.yurick.civ.data

import android.content.Context
import nl.yurick.civ.BuildConfig

data class StoredSession(
    val token: String?,
    val username: String?,
    val serverUrl: String,
)

data class GameSettings(
    val backgroundTrackingEnabled: Boolean = false,
    val gpsIntervalMode: String = "balanced",
    val headingUpCamera: Boolean = false,
    val alertRareRelics: Boolean = true,
    val alertAncientRuins: Boolean = true,
    val alertResourceCaches: Boolean = true,
    val alertMilestones: Boolean = true,
    val alertVibrate: Boolean = true,
    val soundEffectsEnabled: Boolean = true,
    val sfxVolume: Float = 0.85f,
    val lastSeenDisclaimerVersion: Int = 0,
)

class SessionStore(context: Context) {
    private val prefs = context.getSharedPreferences("civ_session", Context.MODE_PRIVATE)

    fun load(): StoredSession = StoredSession(
        token = prefs.getString(KEY_TOKEN, null),
        username = prefs.getString(KEY_USERNAME, null),
        serverUrl = prefs.getString(KEY_SERVER_URL, BuildConfig.DEFAULT_API_BASE_URL)
            ?: BuildConfig.DEFAULT_API_BASE_URL,
    )

    fun saveAuth(serverUrl: String, token: String, username: String) {
        prefs.edit()
            .putString(KEY_SERVER_URL, serverUrl.trim().trimEnd('/'))
            .putString(KEY_TOKEN, token)
            .putString(KEY_USERNAME, username)
            .apply()
    }

    fun saveServerUrl(serverUrl: String) {
        val clean = serverUrl.trim().trimEnd('/')
        if (clean.isNotBlank()) {
            prefs.edit().putString(KEY_SERVER_URL, clean).apply()
        }
    }

    fun clearAuth() {
        prefs.edit()
            .remove(KEY_TOKEN)
            .remove(KEY_USERNAME)
            .apply()
    }

    fun loadSettings(): GameSettings = GameSettings(
        backgroundTrackingEnabled = prefs.getBoolean(KEY_BG_TRACKING, false),
        gpsIntervalMode = prefs.getString(KEY_GPS_MODE, "balanced") ?: "balanced",
        headingUpCamera = prefs.getBoolean(KEY_HEADING_UP, false),
        alertRareRelics = prefs.getBoolean(KEY_ALERT_RELICS, true),
        alertAncientRuins = prefs.getBoolean(KEY_ALERT_RUINS, true),
        alertResourceCaches = prefs.getBoolean(KEY_ALERT_CACHES, true),
        alertMilestones = prefs.getBoolean(KEY_ALERT_MILESTONES, true),
        alertVibrate = prefs.getBoolean(KEY_ALERT_VIBRATE, true),
        soundEffectsEnabled = prefs.getBoolean(KEY_SFX_ENABLED, true),
        sfxVolume = prefs.getFloat(KEY_SFX_VOLUME, 0.85f).coerceIn(0f, 1f),
        lastSeenDisclaimerVersion = prefs.getInt(KEY_DISCLAIMER_VER, 0),
    )

    fun saveSettings(settings: GameSettings) {
        prefs.edit()
            .putBoolean(KEY_BG_TRACKING, settings.backgroundTrackingEnabled)
            .putString(KEY_GPS_MODE, settings.gpsIntervalMode)
            .putBoolean(KEY_HEADING_UP, settings.headingUpCamera)
            .putBoolean(KEY_ALERT_RELICS, settings.alertRareRelics)
            .putBoolean(KEY_ALERT_RUINS, settings.alertAncientRuins)
            .putBoolean(KEY_ALERT_CACHES, settings.alertResourceCaches)
            .putBoolean(KEY_ALERT_MILESTONES, settings.alertMilestones)
            .putBoolean(KEY_ALERT_VIBRATE, settings.alertVibrate)
            .putBoolean(KEY_SFX_ENABLED, settings.soundEffectsEnabled)
            .putFloat(KEY_SFX_VOLUME, settings.sfxVolume.coerceIn(0f, 1f))
            .putInt(KEY_DISCLAIMER_VER, settings.lastSeenDisclaimerVersion)
            .apply()
    }

    companion object {
        private const val KEY_TOKEN = "token"
        private const val KEY_USERNAME = "username"
        private const val KEY_SERVER_URL = "server_url"
        private const val KEY_BG_TRACKING = "bg_tracking_enabled"
        private const val KEY_GPS_MODE = "gps_interval_mode"
        private const val KEY_HEADING_UP = "heading_up_camera"
        private const val KEY_ALERT_RELICS = "alert_rare_relics"
        private const val KEY_ALERT_RUINS = "alert_ancient_ruins"
        private const val KEY_ALERT_CACHES = "alert_resource_caches"
        private const val KEY_ALERT_MILESTONES = "alert_milestones"
        private const val KEY_ALERT_VIBRATE = "alert_vibrate"
        private const val KEY_SFX_ENABLED = "sound_effects_enabled"
        private const val KEY_SFX_VOLUME = "sound_effects_volume"
        private const val KEY_DISCLAIMER_VER = "last_seen_disclaimer_version"
    }
}
