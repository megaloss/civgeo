package nl.yurick.civ.location

import android.annotation.SuppressLint
import android.content.Context
import android.location.Location
import android.os.Looper
import com.google.android.gms.location.LocationCallback
import com.google.android.gms.location.LocationRequest
import com.google.android.gms.location.LocationResult
import com.google.android.gms.location.LocationServices
import com.google.android.gms.location.Priority

class LocationTracker(context: Context) {
    private val client = LocationServices.getFusedLocationProviderClient(context)
    private var callback: LocationCallback? = null

    @SuppressLint("MissingPermission")
    fun start(
        intervalMode: String = "high",
        onLocation: (Location) -> Unit,
    ) {
        stop()

        val (priority, intervalMs, minIntervalMs, minDistanceM) = when (intervalMode) {
            "saver" -> Quad(Priority.PRIORITY_BALANCED_POWER_ACCURACY, 15000L, 6000L, 0f)
            "balanced" -> Quad(Priority.PRIORITY_HIGH_ACCURACY, 10000L, 4000L, 0f)
            else -> Quad(Priority.PRIORITY_HIGH_ACCURACY, 6000L, 3000L, 0f)
        }

        val request = LocationRequest.Builder(priority, intervalMs)
            .setMinUpdateIntervalMillis(minIntervalMs)
            .setMinUpdateDistanceMeters(minDistanceM)
            .build()

        val cb = object : LocationCallback() {
            override fun onLocationResult(result: LocationResult) {
                result.lastLocation?.let(onLocation)
            }
        }
        callback = cb

        try {
            client.lastLocation.addOnSuccessListener { loc ->
                if (loc == null) return@addOnSuccessListener
                val ageMs = System.currentTimeMillis() - loc.time
                if (loc.accuracy <= 50f && ageMs in 0L..15_000L) {
                    onLocation(loc)
                }
            }
            client.requestLocationUpdates(request, cb, Looper.getMainLooper())
        } catch (_: SecurityException) {
            callback = null
        }
    }

    private data class Quad(
        val priority: Int,
        val intervalMs: Long,
        val minIntervalMs: Long,
        val minDistanceM: Float,
    )

    fun stop() {
        callback?.let { client.removeLocationUpdates(it) }
        callback = null
    }
}
