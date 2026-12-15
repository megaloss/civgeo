package nl.yurick.civ.location

import android.content.Context
import android.hardware.Sensor
import android.hardware.SensorEvent
import android.hardware.SensorEventListener
import android.hardware.SensorManager
import android.hardware.display.DisplayManager
import android.view.Display
import android.view.Surface
import kotlin.math.abs
import kotlin.math.atan2

class CompassTracker(private val context: Context) {
    private val sensorManager = context.getSystemService(Context.SENSOR_SERVICE) as SensorManager
    private val displayManager = context.getSystemService(DisplayManager::class.java)
    private var listener: SensorEventListener? = null

    fun start(onHeading: (Float) -> Unit) {
        stop()

        val rotationSensor = sensorManager.getDefaultSensor(Sensor.TYPE_ROTATION_VECTOR)
        val accelSensor = sensorManager.getDefaultSensor(Sensor.TYPE_ACCELEROMETER)
        val magSensor = sensorManager.getDefaultSensor(Sensor.TYPE_MAGNETIC_FIELD)

        var hasSmoothed = false
        var smoothedDeg = 0f
        var lastEmittedDeg = -999f

        val rotationMatrix = FloatArray(9)
        val remappedMatrix = FloatArray(9)
        val accelValues = FloatArray(3)
        val magValues = FloatArray(3)
        var hasAccel = false
        var hasMag = false

        fun emitHeading(rawDeg: Float) {
            if (!hasSmoothed) {
                smoothedDeg = rawDeg
                hasSmoothed = true
            } else {
                val delta = ((rawDeg - smoothedDeg + 540f) % 360f) - 180f
                smoothedDeg = (smoothedDeg + 0.2f * delta + 360f) % 360f
            }

            val diffFromLast = abs(((smoothedDeg - lastEmittedDeg + 540f) % 360f) - 180f)
            if (lastEmittedDeg < 0f || diffFromLast >= 2f) {
                lastEmittedDeg = smoothedDeg
                onHeading(smoothedDeg)
            }
        }

        fun emitFromRotationMatrix() {
            val activeMatrix = remapForDisplayRotation(rotationMatrix, remappedMatrix)
            emitHeading(computeHeadingDegrees(activeMatrix))
        }

        val eventListener = object : SensorEventListener {
            override fun onSensorChanged(event: SensorEvent) {
                when (event.sensor.type) {
                    Sensor.TYPE_ROTATION_VECTOR -> {
                        val vector = if (event.values.size > 4) event.values.copyOf(4) else event.values
                        SensorManager.getRotationMatrixFromVector(rotationMatrix, vector)
                        emitFromRotationMatrix()
                    }
                    Sensor.TYPE_ACCELEROMETER -> {
                        System.arraycopy(event.values, 0, accelValues, 0, 3)
                        hasAccel = true
                        if (hasMag && SensorManager.getRotationMatrix(rotationMatrix, null, accelValues, magValues)) {
                            emitFromRotationMatrix()
                        }
                    }
                    Sensor.TYPE_MAGNETIC_FIELD -> {
                        System.arraycopy(event.values, 0, magValues, 0, 3)
                        hasMag = true
                        if (hasAccel && SensorManager.getRotationMatrix(rotationMatrix, null, accelValues, magValues)) {
                            emitFromRotationMatrix()
                        }
                    }
                }
            }

            override fun onAccuracyChanged(sensor: Sensor?, accuracy: Int) = Unit
        }

        listener = eventListener
        if (rotationSensor != null) {
            sensorManager.registerListener(eventListener, rotationSensor, SensorManager.SENSOR_DELAY_UI)
        } else if (accelSensor != null && magSensor != null) {
            sensorManager.registerListener(eventListener, accelSensor, SensorManager.SENSOR_DELAY_UI)
            sensorManager.registerListener(eventListener, magSensor, SensorManager.SENSOR_DELAY_UI)
        }
    }

    fun stop() {
        listener?.let { sensorManager.unregisterListener(it) }
        listener = null
    }

    private fun remapForDisplayRotation(inR: FloatArray, outR: FloatArray): FloatArray {
        val rotation = displayManager?.getDisplay(Display.DEFAULT_DISPLAY)?.rotation ?: Surface.ROTATION_0
        val (axisX, axisY) = when (rotation) {
            Surface.ROTATION_90 -> SensorManager.AXIS_Y to SensorManager.AXIS_MINUS_X
            Surface.ROTATION_180 -> SensorManager.AXIS_MINUS_X to SensorManager.AXIS_MINUS_Y
            Surface.ROTATION_270 -> SensorManager.AXIS_MINUS_Y to SensorManager.AXIS_X
            else -> return inR
        }
        return if (SensorManager.remapCoordinateSystem(inR, axisX, axisY, outR)) outR else inR
    }

    companion object {
        /**
         * Computes clockwise magnetic compass azimuth [0, 360) from a 3x3 row-major
         * device-to-world (East-North-Up) rotation matrix.
         *
         * Uses a tilt-blended forward vector (device +Y when held flat, smoothly blending
         * toward camera-forward -Z as the top edge tilts skyward) so pitch past 90° does not
         * trigger SensorManager.getOrientation()'s 180° gimbal-lock flip.
         */
        internal fun computeHeadingDegrees(r: FloatArray): Float {
            require(r.size >= 9) { "Expected 3x3 rotation matrix" }
            val wY = maxOf(0f, r[8])
            val wMz = maxOf(0f, r[7])
            var east = wY * r[1] + wMz * (-r[2])
            var north = wY * r[4] + wMz * (-r[5])
            if (east * east + north * north < 1e-6f) {
                east = r[1]
                north = r[4]
            }
            return ((Math.toDegrees(atan2(east.toDouble(), north.toDouble())).toFloat()) + 360f) % 360f
        }
    }
}
