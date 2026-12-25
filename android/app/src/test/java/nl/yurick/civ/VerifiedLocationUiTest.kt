package nl.yurick.civ

import nl.yurick.civ.data.LocationResponse
import nl.yurick.civ.data.PlayerProfile
import nl.yurick.civ.data.Resources
import nl.yurick.civ.data.TerritoryDto
import nl.yurick.civ.ui.resolveLocationBanner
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

    @Test
    fun stationaryRevalidatedHeartbeatIsSilentAndClearsPriorGpsWarning() {
        val revalidatedResp = LocationResponse(
            player = verifiedPlayer,
            currentH3 = "verified-cell",
            newlyDiscoveredH3 = emptyList(),
            movementAccepted = false,
            hexes = emptyList(),
            findings = emptyList(),
            structures = emptyList(),
            territory = TerritoryDto(),
            nearbyPlayers = emptyList(),
            events = emptyList(),
            latestSeq = 1L,
            locationRevalidated = true,
        )
        assertNull(
            resolveLocationBanner(
                revalidatedResp,
                movementBanner = "ignored",
                prevBanner = "GPS report not accepted; verified location unchanged",
            ),
        )
        assertNull(
            resolveLocationBanner(
                revalidatedResp,
                movementBanner = "ignored",
                prevBanner = "Report again from your current area to re-establish verified location",
            ),
        )
        assertEquals(
            "Harvested +5 Wood",
            resolveLocationBanner(revalidatedResp, movementBanner = "ignored", prevBanner = "Harvested +5 Wood"),
        )
    }

    @Test
    fun rejectedAndUnverifiedReportsStillShowGpsWarning() {
        val rejected = LocationResponse(
            player = verifiedPlayer,
            currentH3 = "verified-cell",
            newlyDiscoveredH3 = emptyList(),
            movementAccepted = false,
            hexes = emptyList(),
            findings = emptyList(),
            structures = emptyList(),
            territory = TerritoryDto(),
            nearbyPlayers = emptyList(),
            events = emptyList(),
            latestSeq = 1L,
            locationRevalidated = false,
        )
        assertEquals(
            "GPS report not accepted; verified location unchanged",
            resolveLocationBanner(rejected, movementBanner = null, prevBanner = null),
        )

        val unverified = rejected.copy(player = verifiedPlayer.copy(lastH3 = null))
        assertEquals(
            "Report again from your current area to re-establish verified location",
            resolveLocationBanner(unverified, movementBanner = null, prevBanner = null),
        )
    }
}
