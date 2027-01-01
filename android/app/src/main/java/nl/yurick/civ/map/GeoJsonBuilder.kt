package nl.yurick.civ.map

import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonArray
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import nl.yurick.civ.data.ClaimedRareRelicDto
import nl.yurick.civ.data.FindingDto
import nl.yurick.civ.data.HexDto
import nl.yurick.civ.data.LatLngDto
import nl.yurick.civ.data.NearbyPlayerDto
import nl.yurick.civ.data.StructureDto
import nl.yurick.civ.data.ExpeditionTrailDto
import nl.yurick.civ.data.PolderStormDto
import nl.yurick.civ.data.TerritoryDto
import nl.yurick.civ.data.WanderingSpawnDto
import nl.yurick.civ.data.hasCollectibleOutput
import kotlin.math.PI
import kotlin.math.cos
import kotlin.math.sin

object GeoJsonBuilder {

    private fun mixedHash(h3Index: String): Int {
        val mixed = (h3Index.hashCode().toLong() * 2654435761L).ushr(16)
        return (mixed and 0x7FFFFFFFL).toInt()
    }

    fun terrainFillColor(terrainType: String): String = when (terrainType) {
        "forest" -> "#2E6F38"
        "water" -> "#2A74B8"
        "park" -> "#5CA961"
        "farmland" -> "#BFCF76"
        "urban" -> "#9EA7AD"
        else -> "#D2D96C"
    }

    fun findingColor(kind: String): String = when (kind) {
        "rare_relic" -> "#D81B60"
        "ancient_ruin" -> "#8E24AA"
        else -> "#F9A825"
    }

    fun findingIcon(kind: String): String = when (kind) {
        "rare_relic" -> "relic_golden_crown_pin"
        "ancient_ruin" -> "relic_ancient_ruin_pedestal"
        else -> "relic_treasure_chest"
    }

    fun structureColor(status: String, kind: String = "", connected: Boolean = true, level: Int = 1): String = when {
        status != "active" -> "#EF6C00"
        !connected -> "#788696"
        kind == "hut" -> when {
            level >= 4 -> "#E0A81E"
            level == 3 -> "#2A8A68"
            level == 2 -> "#E07A38"
            else -> "#E6A832"
        }
        kind == "farm" -> "#43A047"
        kind == "workshop" -> "#B85234"
        kind == "warehouse" -> "#9A6838"
        kind == "academy" -> "#3A72B8"
        kind == "harbor" -> "#2CA0D8"
        kind == "market" -> "#D84438"
        else -> "#1565C0"
    }

    fun structureIcon(kind: String, status: String, level: Int = 1): String {
        if (status != "active") return "struct_building"
        return when (kind) {
            "hut" -> when {
                level >= 6 -> "struct_hut_lv6"
                level == 5 -> "struct_hut_lv5"
                level == 4 -> "struct_hut_lv4"
                level == 3 -> "struct_hut_lv3"
                level == 2 -> "struct_hut_lv2"
                else -> "struct_hut"
            }
            "farm" -> when {
                level >= 3 -> "struct_farm_lv3"
                level == 2 -> "struct_farm_lv2"
                else -> "struct_farm"
            }
            "workshop" -> when {
                level >= 3 -> "struct_workshop_lv3"
                level == 2 -> "struct_workshop_lv2"
                else -> "struct_workshop_lv1"
            }
            "warehouse" -> if (level >= 2) "struct_warehouse_lv2" else "struct_warehouse_lv1"
            "power_plant" -> when {
                level >= 4 -> "struct_power_lv4"
                level == 3 -> "struct_power_lv3"
                level == 2 -> "struct_power_lv2"
                else -> "struct_power_lv1"
            }
            "academy" -> when {
                level >= 3 -> "struct_academy_lv3"
                level == 2 -> "struct_academy_lv2"
                else -> "struct_academy_lv1"
            }
            "harbor" -> when {
                level >= 3 -> "struct_harbor_lv3"
                level == 2 -> "struct_harbor_lv2"
                else -> "struct_harbor_lv1"
            }
            "market" -> when {
                level >= 3 -> "struct_market_lv3"
                level == 2 -> "struct_market_lv2"
                else -> "struct_market"
            }
            "tavern" -> when {
                level >= 3 -> "struct_tavern_lv3"
                level == 2 -> "struct_tavern_lv2"
                else -> "struct_tavern_lv1"
            }
            "outpost" -> when {
                level >= 3 -> "struct_outpost_lv3"
                level == 2 -> "struct_outpost_lv2"
                else -> "struct_outpost"
            }
            "monument" -> when {
                level >= 3 -> "struct_monument_lv3"
                level == 2 -> "struct_monument_lv2"
                else -> "struct_monument"
            }
            else -> when {
                level >= 3 -> "struct_watchtower_lv3"
                level == 2 -> "struct_watchtower_lv2"
                else -> "struct_watchtower"
            }
        }
    }

    fun structureLabel(kind: String, status: String, storedFood: Double = 0.0, level: Int = 1, isForSale: Boolean = false): String {
        val name = when (kind) {
            "hut" -> when {
                level >= 6 -> "Starlight Sanctuary (Lv.6)"
                level == 5 -> "Grand Manor (Lv.5)"
                level == 4 -> "Citadel (Lv.4)"
                level == 3 -> "Lodge (Lv.3)"
                level == 2 -> "Homestead (Lv.2)"
                else -> "Home Hut"
            }
            "farm" -> when {
                level >= 3 -> "Greenhouse (Lv.3)"
                level == 2 -> "Windmill (Lv.2)"
                else -> "Polder Farm"
            }
            "workshop" -> when {
                level >= 3 -> "Solar Fab (Lv.3)"
                level == 2 -> "Steam Factory (Lv.2)"
                else -> "Lumber Mill"
            }
            "warehouse" -> if (level >= 2) "Grand Depot (Lv.2)" else "Warehouse"
            "academy" -> when {
                level >= 3 -> "Institute (Lv.3)"
                level == 2 -> "University (Lv.2)"
                else -> "Village School"
            }
            "harbor" -> when {
                level >= 3 -> "Hydro Grid (Lv.3)"
                level == 2 -> "Canal Lock (Lv.2)"
                else -> "Canal Pier"
            }
            "market" -> when {
                level >= 3 -> "World Exchange (Lv.3)"
                level == 2 -> "Guild Exchange (Lv.2)"
                else -> "Market"
            }
            "watchtower" -> when {
                level >= 3 -> "Radar Tower (Lv.3)"
                level == 2 -> "Stone Keep (Lv.2)"
                else -> "Watchtower"
            }
            "outpost" -> when {
                level >= 3 -> "Rail Station (Lv.3)"
                level == 2 -> "Walled Burgh (Lv.2)"
                else -> "Outpost"
            }
            "monument" -> when {
                level >= 3 -> "Horizon Spire (Lv.3)"
                level == 2 -> "Cathedral (Lv.2)"
                else -> "Monument"
            }
            "tavern" -> when {
                level >= 3 -> "Wayfarer's Guildhall (Lv.3)"
                level == 2 -> "Grand Tavern (Lv.2)"
                else -> "Roadside Inn"
            }
            else -> kind.replaceFirstChar { it.uppercase() }
        }
        val base = when {
            status == "upgrading" -> "$name (Upgrading…)"
            status != "active" -> "$name (Building)"
            kind == "farm" && storedFood.toInt() >= 1 -> "$name (${storedFood.toInt()}F)"
            else -> name
        }
        return if (isForSale) "$base [FOR SALE]" else base
    }

    fun buildFogGeoJson(discoveredHexes: Collection<HexDto>): String {
        // Fixed neutral backdrop; never derive map bounds from hidden regions.
        val minLon = -30.0
        val maxLon = 45.0
        val minLat = 20.0
        val maxLat = 72.0
        val outerRing = ensureWinding(
            listOf(
                minLon to minLat,
                maxLon to minLat,
                maxLon to maxLat,
                minLon to maxLat,
                minLon to minLat,
            ),
            wantClockwise = false,
        )
        val holes = discoveredHexes.mapNotNull { hex ->
            if (!hex.isActive || hex.boundary.size < 3) return@mapNotNull null
            ensureWinding(closedLonLatRing(hex.boundary), wantClockwise = true)
        }
        val features = buildJsonArray {
            add(
                feature(
                    geometry = buildJsonObject {
                        put("type", "Polygon")
                        put("coordinates", buildJsonArray {
                            add(ringToJson(outerRing))
                            for (hole in holes) add(ringToJson(hole))
                        })
                    },
                    properties = buildJsonObject { put("world_fog", true) },
                ),
            )
        }
        return featureCollection(features)
    }

    fun buildShroudGeoJson(hexes: Collection<HexDto>): String {
        val features = buildJsonArray {
            for (hex in hexes) {
                if (hex.visibility != "shrouded" || hex.boundary.size < 3) continue
                val ring = ensureWinding(closedLonLatRing(hex.boundary), wantClockwise = false)
                add(
                    feature(
                        geometry = buildJsonObject {
                            put("type", "Polygon")
                            put("coordinates", buildJsonArray { add(ringToJson(ring)) })
                        },
                        properties = buildJsonObject {
                            put("h3_index", hex.h3Index)
                        },
                    ),
                )
            }
        }
        return featureCollection(features)
    }

    fun buildHexesGeoJson(
        hexes: Collection<HexDto>,
        currentH3: String?,
        inRangeH3: Set<String> = emptySet(),
        nowEpochMs: Long = System.currentTimeMillis(),
        hasHome: Boolean = false,
    ): String {
        val features = buildJsonArray {
            for (hex in hexes) {
                // Fog polygons are rendered exclusively by buildShroudGeoJson.
                // No terrain, center, gameplay flag, or translucent fill leaks here.
                if (!hex.isActive || hex.boundary.size < 3) continue
                val center = hex.center ?: continue
                val ring = ensureWinding(closedLonLatRing(hex.boundary), wantClockwise = false)
                val harvested = hex.isHarvestable && hex.isHarvestOnCooldown(nowEpochMs)
                val fillOpacity = if (harvested) 0.13 else 0.30
                add(
                    feature(
                        geometry = buildJsonObject {
                            put("type", "Polygon")
                            put("coordinates", buildJsonArray { add(ringToJson(ring)) })
                        },
                        properties = buildJsonObject {
                            put("h3_index", hex.h3Index)
                            put("terrain_type", hex.terrainType)
                            put("fill_color", hex.terrainColor ?: terrainFillColor(hex.terrainType))
                            put("fill_opacity", fillOpacity)
                            put("is_current", hex.h3Index == currentH3)
                            put("is_in_range", hex.h3Index in inRangeH3)
                            put("is_harvested", harvested)
                            put("has_owner", hex.ownerFactionId != null)
                            put("in_territory", hex.inTerritory)
                            put("outside_territory", hasHome && !hex.inTerritory)
                            put("is_frontier", hex.isFrontier)
                            put("center_lat", center.lat)
                            put("center_lon", center.lon)
                        },
                    ),
                )
            }
        }
        return featureCollection(features)
    }

    fun resourceNodeSprite(resourceNode: String?): Pair<String, String>? = when (resourceNode) {
        "tree_oak" -> "res_tree_oak" to "Chop Oak Timber"
        "tree_pine" -> "res_tree_pine" to "Chop Pine Timber"
        "rock_boulder" -> "res_rock_boulder" to "Mine Boulders"
        "rock_quarry" -> "res_rock_quarry" to "Mine Quarry"
        "ore_coal" -> "res_ore_coal" to "Mine Coal Seam"
        "food_wheat" -> "res_food_wheat" to "Reap Wheat"
        "food_cow" -> "res_food_cow" to "Tend Herd"
        "food_berries" -> "res_food_berries" to "Forage Berries"
        "food_fish" -> "res_food_fish" to "Cast Fishing Line"
        "civic_study" -> "res_science_study" to "Study Archives"
        else -> null
    }

    private val CHRISTMAS_SPRITES = setOf(
        "res_tree_pine",
        "res_tree_oak",
        "struct_hut",
        "struct_hut_lv2",
        "struct_hut_lv3",
        "struct_hut_lv4",
        "struct_farm",
        "struct_farm_lv2",
        "struct_market",
        "struct_watchtower",
        "struct_watchtower_lv2",
        "struct_outpost",
        "struct_outpost_lv2",
        "struct_monument",
        "struct_monument_lv2",
        "relic_treasure_chest",
    )

    private fun seasonalIcon(icon: String, seasonTheme: String): String =
        if (seasonTheme == "christmas" && icon in CHRISTMAS_SPRITES) "xmas_$icon" else icon

    fun buildResourceNodesGeoJson(
        hexes: Collection<HexDto>,
        occupiedH3: Set<String>,
        nowEpochMs: Long = System.currentTimeMillis(),
        seasonTheme: String = "",
        inRangeH3: Set<String> = emptySet(),
    ): String {
        val features = buildJsonArray {
            for (hex in hexes) {
                if (!hex.isActive) continue
                val (sprite, actionLabel) = resourceNodeSprite(hex.resourceNode) ?: continue
                val center = hex.center ?: continue
                if (hex.h3Index in occupiedH3) continue
                if (hex.isHarvestOnCooldown(nowEpochMs)) continue

                val hash = mixedHash(hex.h3Index)
                var lon = center.lon
                var lat = center.lat
                if (hex.boundary.isNotEmpty()) {
                    val vertex = hex.boundary[hash % hex.boundary.size]
                    lon += 0.16 * (vertex.lon - lon)
                    lat += 0.16 * (vertex.lat - lat)
                }

                add(
                    pointFeature(
                        lon = lon,
                        lat = lat,
                        properties = buildJsonObject {
                            put("h3_index", hex.h3Index)
                            put("sprite", seasonalIcon(sprite, seasonTheme))
                            put("action_label", actionLabel)
                            put("is_in_range", hex.h3Index in inRangeH3)
                        },
                    ),
                )
            }
        }
        return featureCollection(features)
    }

    fun buildHarvestPipsGeoJson(
        hexes: Collection<HexDto>,
        inRangeH3: Set<String>,
        nowEpochMs: Long = System.currentTimeMillis(),
    ): String {
        val features = buildJsonArray {
            for (hex in hexes) {
                if (!hex.isHarvestable) continue
                if (hex.h3Index !in inRangeH3) continue
                if (!hex.isActive) continue
                if (hex.isHarvestOnCooldown(nowEpochMs)) continue
                val vertex = hex.boundary.maxByOrNull { it.lat + it.lon } ?: continue
                val center = hex.center ?: continue
                val pipLon = center.lon + 0.62 * (vertex.lon - center.lon)
                val pipLat = center.lat + 0.62 * (vertex.lat - center.lat)
                add(
                    pointFeature(
                        lon = pipLon,
                        lat = pipLat,
                        properties = buildJsonObject {
                            put("h3_index", hex.h3Index)
                        },
                    ),
                )
            }
        }
        return featureCollection(features)
    }

    fun buildFindingsGeoJson(
        findings: Collection<FindingDto>,
        hexesById: Map<String, HexDto>? = null,
        seasonTheme: String = "",
    ): String {
        val features = buildJsonArray {
            for (f in findings) {
                if (hexesById != null && hexesById[f.h3Index]?.isActive != true) continue
                add(
                    pointFeature(
                        lon = f.lon,
                        lat = f.lat,
                        properties = buildJsonObject {
                            put("id", f.id)
                            put("h3_index", f.h3Index)
                            put("title", f.title)
                            put("kind", f.kind)
                            put("claim_mode", f.claimMode)
                            put("color", findingColor(f.kind))
                            put("icon", seasonalIcon(findingIcon(f.kind), seasonTheme))
                        },
                    ),
                )
            }
        }
        return featureCollection(features)
    }

    fun buildTrailRouteGeoJson(trail: ExpeditionTrailDto?): String {
        val features = buildJsonArray {
            val coordsList = when {
                trail == null -> emptyList()
                trail.routePoints.size >= 2 -> trail.routePoints.map { it.lon to it.lat }
                trail.waypoints.size >= 2 -> trail.waypoints.map { it.lon to it.lat }
                else -> emptyList()
            }
            if (trail != null && coordsList.size >= 2) {
                add(
                    feature(
                        geometry = buildJsonObject {
                            put("type", "LineString")
                            put(
                                "coordinates",
                                buildJsonArray {
                                    for ((lon, lat) in coordsList) {
                                        add(
                                            buildJsonArray {
                                                add(JsonPrimitive(lon))
                                                add(JsonPrimitive(lat))
                                            },
                                        )
                                    }
                                },
                            )
                        },
                        properties = buildJsonObject {
                            put("trail_id", trail.id)
                        },
                    ),
                )
            }
        }
        return featureCollection(features)
    }

    fun buildTrailWaypointsGeoJson(trail: ExpeditionTrailDto?): String {
        val features = buildJsonArray {
            if (trail != null) {
                for ((idx, wp) in trail.waypoints.withIndex()) {
                    val stateColor = when {
                        wp.visitedAt != null || idx < trail.currentStep -> "#2E7D32"
                        idx == trail.currentStep -> "#FFB300"
                        else -> "#00BFA5"
                    }
                    add(
                        pointFeature(
                            lon = wp.lon,
                            lat = wp.lat,
                            properties = buildJsonObject {
                                put("step", wp.step)
                                put("label", wp.label)
                                put("color", stateColor)
                                put("is_current", idx == trail.currentStep)
                            },
                        ),
                    )
                }
            }
        }
        return featureCollection(features)
    }

    fun buildPolderStormsGeoJson(
        storms: Collection<PolderStormDto>,
        hexesById: Map<String, HexDto>? = null,
        structures: Collection<StructureDto> = emptyList(),
    ): String {
        val seenStructureIds = mutableSetOf<String>()
        val features = buildJsonArray {
            for (s in storms) {
                if (hexesById != null && hexesById[s.h3Index]?.isActive != true) continue
                seenStructureIds += s.structureId
                add(
                    pointFeature(
                        lon = s.lon,
                        lat = s.lat,
                        properties = buildJsonObject {
                            put("id", s.id)
                            put("h3_index", s.h3Index)
                            put("title", s.title)
                            put("icon", nl.yurick.civ.data.calamityIconKey(s.calamityKind))
                        },
                    ),
                )
            }
            for (st in structures) {
                val calId = st.activeCalamityId?.takeIf { it.isNotBlank() } ?: continue
                if (st.id in seenStructureIds) continue
                val hex = hexesById?.get(st.h3Index) ?: continue
                if (!hex.isActive) continue
                val center = hex.center ?: continue
                add(
                    pointFeature(
                        lon = center.lon,
                        lat = center.lat,
                        properties = buildJsonObject {
                            put("id", calId)
                            put("h3_index", st.h3Index)
                            put("title", st.activeCalamityTitle ?: "Calamity")
                            put("icon", nl.yurick.civ.data.calamityIconKey(st.activeCalamityKind))
                        },
                    ),
                )
            }
        }
        return featureCollection(features)
    }

    fun buildWanderingSpawnsGeoJson(
        spawns: Collection<WanderingSpawnDto>,
        hexesById: Map<String, HexDto>? = null,
    ): String {
        val features = buildJsonArray {
            for (s in spawns) {
                if (hexesById != null && hexesById[s.h3Index]?.isActive != true) continue
                val icon = when (s.kind) {
                    "storm_driftwood" -> "res_tree_oak"
                    "wandering_scholar" -> "res_science_study"
                    else -> "relic_treasure_chest"
                }
                add(
                    pointFeature(
                        lon = s.lon,
                        lat = s.lat,
                        properties = buildJsonObject {
                            put("id", s.id)
                            put("h3_index", s.h3Index)
                            put("kind", s.kind)
                            put("title", s.title)
                            put("icon", icon)
                        },
                    ),
                )
            }
        }
        return featureCollection(features)
    }

    fun buildClaimedRareRelicsGeoJson(
        claimed: Collection<ClaimedRareRelicDto>,
        hexesById: Map<String, HexDto>? = null,
    ): String {
        val features = buildJsonArray {
            for (c in claimed) {
                if (hexesById != null && hexesById[c.h3Index]?.isActive != true) continue
                add(
                    pointFeature(
                        lon = c.lon,
                        lat = c.lat,
                        properties = buildJsonObject {
                            put("id", c.id)
                            put("h3_index", c.h3Index)
                            put("label", "★ ${c.claimedByUsername}")
                            put("relic_title", c.relicTitle)
                            put("landmark_name", c.landmarkName)
                            put("icon", "relic_golden_crown_pin")
                        },
                    ),
                )
            }
        }
        return featureCollection(features)
    }

    internal fun structureOwnershipRole(structure: StructureDto, viewerPlayerId: String?): String {
        if (viewerPlayerId.isNullOrBlank()) return "other"
        if (structure.kind == "hut") return if (structure.builderId == viewerPlayerId) "owner" else "other"
        if (structure.stewardId == viewerPlayerId ||
            (structure.stewardId.isNullOrBlank() && structure.builderId == viewerPlayerId)
        ) {
            return "owner"
        }
        return if (structure.myShareScore > 0.0) "co_owner" else "other"
    }

    fun buildStructuresGeoJson(
        structures: Collection<StructureDto>,
        hexesById: Map<String, HexDto>,
        seasonTheme: String = "",
        nowEpochMs: Long = System.currentTimeMillis(),
        viewerPlayerId: String? = null,
    ): String {
        val activeStructures = structures.filter { hexesById[it.h3Index]?.isActive == true }
        val byHex = activeStructures.groupBy { it.h3Index }
        val features = buildJsonArray {
            for ((_, group) in byHex) {
                val sorted = group.sortedBy { it.createdAt }
                val count = sorted.size
                for ((idx, s) in sorted.withIndex()) {
                    val center = hexesById[s.h3Index]?.center ?: continue
                    var lon = center.lon
                    var lat = center.lat
                    if (count > 1) {
                        val angle = (2.0 * PI * idx) / count
                        lon += 0.00010 * cos(angle)
                        lat += 0.00007 * sin(angle)
                    }
                    val collectReady = s.activeCalamityId == null && s.hasCollectibleOutput(nowEpochMs, viewerPlayerId)
                    val collectIcon = when (s.kind) {
                        "farm" -> "hud_food"
                        "workshop" -> "hud_wood"
                        "academy" -> "hud_science"
                        "harbor", "tavern" -> "hud_coin"
                        else -> ""
                    }
                    val ownership = structureOwnershipRole(s, viewerPlayerId)
                    val ringColor = when (ownership) {
                        "owner" -> "#E0A800"
                        "co_owner" -> "#2B8A9C"
                        else -> "#FFFDF4"
                    }
                    val ringWidth = when (ownership) {
                        "owner" -> 3.0
                        "co_owner" -> 2.4
                        else -> 1.5
                    }
                    val ringOpacity = when (ownership) {
                        "owner" -> 0.36
                        "co_owner" -> 0.26
                        else -> 0.18
                    }
                    add(
                        pointFeature(
                            lon = lon,
                            lat = lat,
                            properties = buildJsonObject {
                                put("id", s.id)
                                put("h3_index", s.h3Index)
                                put("kind", s.kind)
                                put("status", s.status)
                                put("level", s.level)
                                put("is_beacon", s.kind == "hut" && s.status == "active" && s.level >= 4)
                                put("is_for_sale", s.isForSale)
                                put("connected", s.connected)
                                put("build_radius", s.buildRadius)
                                put("in_territory", s.inTerritory)
                                put("ownership", ownership)
                                put("ring_color", ringColor)
                                put("ring_width", ringWidth)
                                put("ring_opacity", ringOpacity)
                                put("collect_ready", collectReady)
                                put("collect_icon", collectIcon)
                                put("label", structureLabel(s.kind, s.status, s.storedFood, s.level, s.isForSale))
                                put("color", structureColor(s.status, s.kind, s.connected, s.level))
                                put("icon", seasonalIcon(structureIcon(s.kind, s.status, s.level), seasonTheme))
                            },
                        ),
                    )
                }
            }
        }
        return featureCollection(features)
    }

    fun buildNearbyPlayersGeoJson(
        players: Collection<NearbyPlayerDto>,
        hexesById: Map<String, HexDto>,
        selfH3: String? = null,
    ): String {
        val grouped = players
            .filter { hexesById[it.h3Index]?.isActive == true }
            .sortedBy { it.playerId }
            .groupBy { it.h3Index }
        val features = buildJsonArray {
            for ((h3, group) in grouped) {
                val sharesWithSelf = selfH3 != null && h3 == selfH3
                val useRing = group.size >= 2
                val useOffset = sharesWithSelf || useRing
                val opacity = if (useOffset) 0.85 else 1.0
                for ((i, p) in group.withIndex()) {
                    val (lat, lon) = when {
                        useRing -> {
                            val angleShift = if (sharesWithSelf) PI / group.size else 0.0
                            val angle = (2.0 * PI * i) / group.size + angleShift
                            Pair(
                                p.center.lat + cos(angle) * 0.00010,
                                p.center.lon + sin(angle) * 0.00015,
                            )
                        }
                        sharesWithSelf -> Pair(
                            p.center.lat + 0.00010,
                            p.center.lon + 0.00015,
                        )
                        else -> Pair(p.center.lat, p.center.lon)
                    }
                    add(
                        pointFeature(
                            lon = lon,
                            lat = lat,
                            properties = buildJsonObject {
                                put("player_id", p.playerId)
                                put("username", p.username)
                                put("h3_index", p.h3Index)
                                put("icon", p.avatarSpriteKey?.takeIf { it.isNotBlank() } ?: "player_ally")
                                put("opacity", opacity)
                            },
                        ),
                    )
                }
            }
        }
        return featureCollection(features)
    }

    fun buildSelfMarkerGeoJson(
        lat: Double?,
        lon: Double?,
        bearingDeg: Float = 0f,
        avatarSpriteKey: String = "",
        hasCoLocatedAlly: Boolean = false,
    ): String {
        val features = buildJsonArray {
            if (lat != null && lon != null) {
                add(
                    pointFeature(
                        lon = lon,
                        lat = lat,
                        properties = buildJsonObject {
                            put("self", true)
                            put("bearing", bearingDeg.toDouble())
                            put("icon", avatarSpriteKey)
                            put("opacity", if (hasCoLocatedAlly) 0.85 else 1.0)
                        },
                    ),
                )
            }
        }
        return featureCollection(features)
    }

    fun buildTerritoryGeoJson(territory: TerritoryDto): String {
        val features = buildJsonArray {
            val geom = territory.boundaryGeoJson as? JsonObject
            if (territory.hasHome && geom != null) {
                add(
                    feature(
                        geometry = geom,
                        properties = buildJsonObject {
                            put("has_home", true)
                        },
                    ),
                )
            }
        }
        return featureCollection(features)
    }

    fun buildOrphanRingsGeoJson(territory: TerritoryDto): String {
        val features = buildJsonArray {
            for (zone in territory.zones) {
                if (zone.status != "active" || zone.connected || zone.buildRadius <= 0) continue
                val ring = circleRing(zone.center.lat, zone.center.lon, zone.buildRadius * 113.0)
                add(
                    feature(
                        geometry = buildJsonObject {
                            put("type", "Polygon")
                            put("coordinates", buildJsonArray { add(ringToJson(ring)) })
                        },
                        properties = buildJsonObject {
                            put("structure_id", zone.structureId)
                            put("kind", zone.kind)
                            put("build_radius", zone.buildRadius)
                        },
                    ),
                )
            }
        }
        return featureCollection(features)
    }

    fun buildPlacementPreviewGeoJson(center: LatLngDto?, buildRadius: Int): String {
        val features = buildJsonArray {
            if (center != null && buildRadius > 0) {
                val ring = circleRing(center.lat, center.lon, buildRadius * 113.0)
                add(
                    feature(
                        geometry = buildJsonObject {
                            put("type", "Polygon")
                            put("coordinates", buildJsonArray { add(ringToJson(ring)) })
                        },
                        properties = buildJsonObject {
                            put("build_radius", buildRadius)
                        },
                    ),
                )
            }
        }
        return featureCollection(features)
    }

    fun buildMarketPlacementGeoJson(
        hexes: Collection<HexDto>,
        occupiedH3: Set<String>,
        active: Boolean,
        previewKind: String? = null,
    ): String {
        val kind = previewKind ?: if (active) "market" else null
        val features = buildJsonArray {
            if (kind == "market" || kind == "harbor") {
                for (hex in hexes) {
                    if (!hex.isActive || hex.boundary.size < 3) continue
                    if (hex.terrainType == "water") continue
                    if (!hex.inTerritory) continue
                    if (hex.h3Index in occupiedH3) continue
                    val eligible = when (kind) {
                        "harbor" -> hex.harborWaterOk
                        else -> hex.marketCommercialOk && !hex.marketSpacingBlocked
                    }
                    if (!eligible) continue
                    val ring = ensureWinding(closedLonLatRing(hex.boundary), wantClockwise = false)
                    add(
                        feature(
                            geometry = buildJsonObject {
                                put("type", "Polygon")
                                put("coordinates", buildJsonArray { add(ringToJson(ring)) })
                            },
                            properties = buildJsonObject {
                                put("h3_index", hex.h3Index)
                                put("kind", kind)
                            },
                        ),
                    )
                }
            }
        }
        return featureCollection(features)
    }

    fun buildHomePlacementRingGeoJson(lat: Double?, lon: Double?, active: Boolean): String {
        val features = buildJsonArray {
            if (active && lat != null && lon != null) {
                val ring = circleRing(lat, lon, 150.0)
                add(
                    feature(
                        geometry = buildJsonObject {
                            put("type", "Polygon")
                            put("coordinates", buildJsonArray { add(ringToJson(ring)) })
                        },
                        properties = buildJsonObject {
                            put("home_place_ring", true)
                        },
                    ),
                )
            }
        }
        return featureCollection(features)
    }

    fun buildRelocateRingGeoJson(center: LatLngDto?, active: Boolean): String {
        val features = buildJsonArray {
            if (active && center != null) {
                val ring = circleRing(center.lat, center.lon, 226.0)
                add(
                    feature(
                        geometry = buildJsonObject {
                            put("type", "Polygon")
                            put("coordinates", buildJsonArray { add(ringToJson(ring)) })
                        },
                        properties = buildJsonObject {
                            put("relocate_ring", true)
                        },
                    ),
                )
            }
        }
        return featureCollection(features)
    }

    private fun circleRing(
        centerLat: Double,
        centerLon: Double,
        radiusMeters: Double,
        steps: Int = 40,
    ): List<Pair<Double, Double>> {
        val latRad = centerLat * (PI / 180.0)
        val degLat = radiusMeters / 111_320.0
        val cosLat = cos(latRad).coerceAtLeast(0.1)
        val degLon = radiusMeters / (111_320.0 * cosLat)
        val ring = ArrayList<Pair<Double, Double>>(steps + 1)
        for (i in 0..steps) {
            val angle = (2.0 * PI * i) / steps
            val lon = centerLon + degLon * cos(angle)
            val lat = centerLat + degLat * sin(angle)
            ring.add(lon to lat)
        }
        return ensureWinding(ring, wantClockwise = false)
    }

    private fun closedLonLatRing(points: List<LatLngDto>): List<Pair<Double, Double>> {
        val ring = points.map { it.lon to it.lat }.toMutableList()
        if (ring.isNotEmpty() && ring.first() != ring.last()) {
            ring.add(ring.first())
        }
        return ring
    }

    private fun ensureWinding(
        ring: List<Pair<Double, Double>>,
        wantClockwise: Boolean,
    ): List<Pair<Double, Double>> {
        if (ring.size < 4) return ring
        var twiceArea = 0.0
        for (i in 0 until ring.size - 1) {
            val (x1, y1) = ring[i]
            val (x2, y2) = ring[i + 1]
            twiceArea += (x2 - x1) * (y2 + y1)
        }
        val isClockwise = twiceArea > 0.0
        return if (isClockwise == wantClockwise) ring else ring.reversed()
    }

    private fun ringToJson(ring: List<Pair<Double, Double>>): JsonArray = buildJsonArray {
        for ((lon, lat) in ring) {
            add(buildJsonArray {
                add(JsonPrimitive(lon))
                add(JsonPrimitive(lat))
            })
        }
    }

    private fun pointFeature(lon: Double, lat: Double, properties: JsonObject): JsonObject =
        feature(
            geometry = buildJsonObject {
                put("type", "Point")
                put("coordinates", buildJsonArray {
                    add(JsonPrimitive(lon))
                    add(JsonPrimitive(lat))
                })
            },
            properties = properties,
        )

    private fun feature(geometry: JsonObject, properties: JsonObject): JsonObject = buildJsonObject {
        put("type", "Feature")
        put("geometry", geometry)
        put("properties", properties)
    }

    private fun featureCollection(features: JsonArray): String = buildJsonObject {
        put("type", "FeatureCollection")
        put("features", features)
    }.toString()
}
