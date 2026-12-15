package nl.yurick.civ.location

import org.junit.Assert.assertTrue
import org.junit.Test
import kotlin.math.abs
import kotlin.math.cos
import kotlin.math.sin

class CompassTrackerTest {

    @Test
    fun computeHeadingRemainsStableAcrossFlatUprightAndTiltedPastVertical() {
        val headings = listOf(0.0, 90.0, 180.0, 270.0)
        val pitches = listOf(0.0, 45.0, 85.0, 95.0, 110.0)

        for (trueHeading in headings) {
            for (pitch in pitches) {
                val r = matMul(rotZClockwise(trueHeading), rotX(pitch))
                val computed = CompassTracker.computeHeadingDegrees(r).toDouble()
                val err = angularDistance(computed, trueHeading)
                assertTrue(
                    "Expected ~$trueHeading° at pitch=$pitch°, got $computed° (err=$err°)",
                    err < 1.0,
                )
            }
        }
    }

    private fun angularDistance(a: Double, b: Double): Double {
        val diff = ((a - b + 540.0) % 360.0) - 180.0
        return abs(diff)
    }

    private fun rotZClockwise(deg: Double): FloatArray {
        val rad = Math.toRadians(deg)
        val c = cos(rad).toFloat()
        val s = sin(rad).toFloat()
        return floatArrayOf(
            c, s, 0f,
            -s, c, 0f,
            0f, 0f, 1f,
        )
    }

    private fun rotX(pitchDeg: Double): FloatArray {
        val rad = Math.toRadians(pitchDeg)
        val c = cos(rad).toFloat()
        val s = sin(rad).toFloat()
        return floatArrayOf(
            1f, 0f, 0f,
            0f, c, -s,
            0f, s, c,
        )
    }

    private fun matMul(a: FloatArray, b: FloatArray): FloatArray {
        val out = FloatArray(9)
        for (row in 0 until 3) {
            for (col in 0 until 3) {
                var sum = 0f
                for (k in 0 until 3) {
                    sum += a[row * 3 + k] * b[k * 3 + col]
                }
                out[row * 3 + col] = sum
            }
        }
        return out
    }
}
