package nl.yurick.civ.location

import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.flow.asStateFlow
import nl.yurick.civ.data.LocationResponse

data class RawLocationFix(
    val serverUrl: String,
    val token: String,
    val lat: Double,
    val lon: Double,
    val accuracyM: Float,
)

data class BackgroundLocationSync(
    val serverUrl: String,
    val token: String,
    val lat: Double,
    val lon: Double,
    val accuracyM: Float,
    val response: LocationResponse,
)

data class BackgroundLocationError(
    val serverUrl: String,
    val token: String,
    val accuracyM: Float,
    val errorCode: String?,
    val message: String,
)

object ExplorationBus {
    private val _rawLocations = MutableSharedFlow<RawLocationFix>(extraBufferCapacity = 16)
    val rawLocations: SharedFlow<RawLocationFix> = _rawLocations.asSharedFlow()

    private val _events = MutableSharedFlow<BackgroundLocationSync>(extraBufferCapacity = 32)
    val events: SharedFlow<BackgroundLocationSync> = _events.asSharedFlow()

    private val _errors = MutableSharedFlow<BackgroundLocationError>(extraBufferCapacity = 16)
    val errors: SharedFlow<BackgroundLocationError> = _errors.asSharedFlow()

    private val _isServiceRunning = MutableStateFlow(false)
    val isServiceRunning: StateFlow<Boolean> = _isServiceRunning.asStateFlow()

    fun emitRawLocation(serverUrl: String, token: String, lat: Double, lon: Double, accuracyM: Float) {
        _rawLocations.tryEmit(RawLocationFix(serverUrl, token, lat, lon, accuracyM))
    }

    fun emitSync(sync: BackgroundLocationSync) {
        _events.tryEmit(sync)
    }

    fun emitError(error: BackgroundLocationError) {
        _errors.tryEmit(error)
    }

    fun setRunning(running: Boolean) {
        _isServiceRunning.value = running
    }
}
