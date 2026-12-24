package nl.yurick.civ

import nl.yurick.civ.data.PlayerProfile
import nl.yurick.civ.data.Resources
import nl.yurick.civ.ui.verifiedHomePlacementRing
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class VerifiedLocationUiTest {
    private val verifiedPlayer = PlayerProfile(
        id = "p-1",
        username = "settler",
        factionId = "f-1",
        factionName = "Settlers",
        resources = Resources(food = 20, wood = 20, stone = 10),
        eraScore = 0,
        lastH3 = "verified-cell",
        lastLat = 52.01,
        lastLon = 4.43,
    )

    @Test
    fun homeRingUsesOnlyVerifiedCoordinates() {
        val ring = verifiedHomePlacementRing(verifiedPlayer, "verified-cell", false, setOf("verified-cell"))
        assertTrue(ring.active)
        assertEquals(52.01, ring.lat!!, 0.0)
        assertEquals(4.43, ring.lon!!, 0.0)
    }

    @Test
    fun unverifiedReportCannotShowHomeRing() {
        val ring = verifiedHomePlacementRing(verifiedPlayer, null, false, setOf("verified-cell"))
        assertFalse(ring.active)
        assertNull(ring.lat)
        assertNull(ring.lon)

        val noServerCells = verifiedHomePlacementRing(verifiedPlayer, "verified-cell", false, emptySet())
        assertFalse(noServerCells.active)
        assertNull(noServerCells.lat)
    }
}
