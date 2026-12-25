package nl.yurick.civ.ui

import nl.yurick.civ.data.ClaimedRareRelicDto
import nl.yurick.civ.data.FindingDto
import nl.yurick.civ.data.HexDto
import nl.yurick.civ.data.LatLngDto
import nl.yurick.civ.data.LocationResponse
import nl.yurick.civ.data.NearbyPlayerDto
import nl.yurick.civ.data.PlayerProfile
import nl.yurick.civ.data.Resources
import nl.yurick.civ.data.StructureDto
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class MapStateReducerTest {
    private val center = LatLngDto(52.0, 4.0)
    private val boundary = listOf(center, LatLngDto(52.001, 4.0), LatLngDto(52.0, 4.001))
    private val active = HexDto(
        h3Index = "h-1",
        terrainType = "forest",
        terrainColor = "#2E6F38",
        resourceNode = "tree_oak",
        visibility = "active",
        center = center,
        boundary = boundary,
    )
    private val player = PlayerProfile(
        id = "p-1",
        username = "alice",
        factionId = "f-1",
        factionName = "Settlers",
        resources = Resources(),
        eraScore = 0,
    )

    @Test
    fun activeToShroudedReplacesWholeHexAndPurgesEveryDetail() {
        val finding = FindingDto(id = "f-secret", h3Index = "h-1", kind = "rare_relic", claimMode = "exclusive", title = "Secret", reward = Resources(), lat = 52.0, lon = 4.0)
        val structure = StructureDto(
            id = "s-secret",
            h3Index = "h-1",
            factionId = "f-1",
            builderId = "p-2",
            kind = "market",
            status = "active",
            cost = Resources(),
            progress = Resources(),
            visionRadius = 2,
            createdAt = "2026-01-01T00:00:00Z",
        )
        val relic = ClaimedRareRelicDto(
            id = "r-secret",
            h3Index = "h-1",
            claimedByUsername = "secret-user",
            lat = 52.0,
            lon = 4.0,
        )
        val nearby = NearbyPlayerDto("p-2", "secret-user", "f-1", "h-1", center, "2026-01-01T00:00:00Z")
        val previous = MapDetailCache(
            hexesById = mapOf("h-1" to active),
            findingsById = mapOf("f-secret" to finding),
            structuresById = mapOf("s-secret" to structure),
            claimedRareRelics = listOf(relic),
            nearbyPlayers = listOf(nearby),
        )
        val fog = HexDto(h3Index = "h-1", visibility = "shrouded", boundary = boundary)
        val response = locationResponse(
            hexes = listOf(fog),
            findings = listOf(finding),
            structures = listOf(structure),
            nearbyPlayers = listOf(nearby),
        )

        val reduced = reduceLocationMapCache(previous, response)

        assertEquals(fog, reduced.hexesById["h-1"])
        assertNull(reduced.hexesById["h-1"]?.center)
        assertEquals("", reduced.hexesById["h-1"]?.terrainType)
        assertTrue(reduced.findingsById.isEmpty())
        assertTrue(reduced.structuresById.isEmpty())
        assertTrue(reduced.claimedRareRelics.isEmpty())
        assertTrue(reduced.nearbyPlayers.isEmpty())
    }

    @Test
    fun visibleControlStillReturnsAuthorizedDetails() {
        val previous = MapDetailCache(emptyMap(), emptyMap(), emptyMap(), emptyList(), emptyList())
        val response = locationResponse(hexes = listOf(active))
        val reduced = reduceLocationMapCache(previous, response)
        assertEquals(active, reduced.hexesById["h-1"])
        assertEquals("#2E6F38", reduced.hexesById["h-1"]?.terrainColor)
    }

    @Test
    fun stationaryResponsePreservesActiveNearbyPlayers() {
        val nearby = NearbyPlayerDto("p-2", "mikhail", "f-1", "h-1", center, "2026-01-01T00:00:00Z")
        val previous = MapDetailCache(
            hexesById = mapOf("h-1" to active),
            findingsById = emptyMap(),
            structuresById = emptyMap(),
            claimedRareRelics = emptyList(),
            nearbyPlayers = listOf(nearby),
        )
        val stationary = locationResponse(hexes = emptyList(), nearbyPlayers = emptyList())
            .copy(movementAccepted = false)
        val reduced = reduceLocationMapCache(previous, stationary)
        assertEquals(listOf(nearby), reduced.nearbyPlayers)
    }

    private fun locationResponse(
        hexes: List<HexDto>,
        findings: List<FindingDto> = emptyList(),
        structures: List<StructureDto> = emptyList(),
        nearbyPlayers: List<NearbyPlayerDto> = emptyList(),
    ) = LocationResponse(
        player = player,
        newlyDiscoveredH3 = emptyList(),
        hexes = hexes,
        findings = findings,
        structures = structures,
        nearbyPlayers = nearbyPlayers,
        events = emptyList(),
        latestSeq = 0,
    )
}
