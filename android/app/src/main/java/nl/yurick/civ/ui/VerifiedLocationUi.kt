package nl.yurick.civ.ui

import nl.yurick.civ.data.PlayerProfile
import nl.yurick.civ.map.GeoJsonBuilder

internal data class HomePlacementRingUi(
    val lat: Double?,
    val lon: Double?,
    val active: Boolean,
)

/** Only server-verified profile coordinates may anchor gameplay placement UI. */
internal fun verifiedHomePlacementRing(
    player: PlayerProfile?,
    currentH3: String?,
    hasHome: Boolean,
    homePlaceH3: Set<String>,
): HomePlacementRingUi {
    val active = !currentH3.isNullOrBlank() && !hasHome && homePlaceH3.isNotEmpty() &&
        player?.lastH3 != null && player.lastLat != null && player.lastLon != null
    return HomePlacementRingUi(
        lat = if (active) player?.lastLat else null,
        lon = if (active) player?.lastLon else null,
        active = active,
    )
}

internal fun buildVerifiedHomePlacementRingGeoJson(
    player: PlayerProfile?,
    currentH3: String?,
    hasHome: Boolean,
    homePlaceH3: Set<String>,
): String {
    val ring = verifiedHomePlacementRing(player, currentH3, hasHome, homePlaceH3)
    return GeoJsonBuilder.buildHomePlacementRingGeoJson(ring.lat, ring.lon, ring.active)
}
