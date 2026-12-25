package nl.yurick.civ.ui

import nl.yurick.civ.data.ClaimedRareRelicDto
import nl.yurick.civ.data.FindingDto
import nl.yurick.civ.data.HexDto
import nl.yurick.civ.data.LocationResponse
import nl.yurick.civ.data.NearbyPlayerDto
import nl.yurick.civ.data.StructureDto

// Pure map-detail cache rules shared by location/bootstrap updates. Hex objects
// are replaced wholesale; non-active replacements purge every dependent detail.
internal data class MapDetailCache(
    val hexesById: Map<String, HexDto>,
    val findingsById: Map<String, FindingDto>,
    val structuresById: Map<String, StructureDto>,
    val claimedRareRelics: List<ClaimedRareRelicDto>,
    val nearbyPlayers: List<NearbyPlayerDto>,
)

internal fun reduceLocationMapCache(previous: MapDetailCache, response: LocationResponse): MapDetailCache {
    val hexes = previous.hexesById.toMutableMap().apply {
        for (hex in response.hexes) put(hex.h3Index, hex)
    }
    val updatedCells = response.hexes.map { it.h3Index }.toSet()
    val findings = previous.findingsById.toMutableMap().apply {
        entries.removeAll { (_, finding) ->
            finding.h3Index in updatedCells || hexes[finding.h3Index]?.isActive != true
        }
        for (finding in response.findings) {
            if (hexes[finding.h3Index]?.isActive == true) put(finding.id, finding)
        }
    }
    val structures = previous.structuresById.toMutableMap().apply {
        entries.removeAll { (_, structure) -> hexes[structure.h3Index]?.isActive != true }
        for (structure in response.structures) {
            if (hexes[structure.h3Index]?.isActive == true) put(structure.id, structure)
        }
    }
    val sourceNearby = if (response.movementAccepted) response.nearbyPlayers else previous.nearbyPlayers
    return MapDetailCache(
        hexesById = hexes,
        findingsById = findings,
        structuresById = structures,
        claimedRareRelics = previous.claimedRareRelics.filter {
            hexes[it.h3Index]?.isActive == true
        },
        nearbyPlayers = sourceNearby.filter {
            hexes[it.h3Index]?.isActive == true
        },
    )
}
