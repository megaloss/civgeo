package nl.yurick.civ.location

import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.flow.asStateFlow
import nl.yurick.civ.data.LocationResponse

data class BackgroundLocationSync(
    val serverUrl: String,
    val token: String,
    val lat: Double,
    val lon: Double,
    val response: LocationResponse,
)

object ExplorationBus {
    private val _events = MutableSharedFlow<BackgroundLocationSync>(extraBufferCapacity = 32)
    val events: SharedFlow<BackgroundLocationSync> = _events.asSharedFlow()

    private val _isServiceRunning = MutableStateFlow(false)
    val isServiceRunning: StateFlow<Boolean> = _isServiceRunning.asStateFlow()

    fun emitSync(sync: BackgroundLocationSync) {
        _events.tryEmit(sync)
    }

    fun setRunning(running: Boolean) {
        _isServiceRunning.value = running
    }
}
