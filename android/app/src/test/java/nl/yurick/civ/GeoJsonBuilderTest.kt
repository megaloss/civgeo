package nl.yurick.civ.map

import kotlinx.serialization.json.Json
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.boolean
import kotlinx.serialization.json.double
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.put
import kotlinx.serialization.json.buildJsonArray
import kotlinx.serialization.json.JsonPrimitive
import nl.yurick.civ.data.ClaimedRareRelicDto
import nl.yurick.civ.data.FindingDto
import nl.yurick.civ.data.HexDto
import nl.yurick.civ.data.LatLngDto
import nl.yurick.civ.data.NearbyPlayerDto
import nl.yurick.civ.data.Resources
import nl.yurick.civ.data.StructureDto
import nl.yurick.civ.data.TerritoryDto
import nl.yurick.civ.data.TerritoryZoneDto
import nl.yurick.civ.data.estimatePassiveOutput
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class GeoJsonBuilderTest {

    private val sampleBoundary = listOf(
        LatLngDto(52.0165, 4.3825),
        LatLngDto(52.0168, 4.3830),
        LatLngDto(52.0165, 4.3835),
        LatLngDto(52.0155, 4.3835),
        LatLngDto(52.0152, 4.3830),
        LatLngDto(52.0155, 4.3825),
    )

    private val sampleHex = HexDto(
        h3Index = "8a1968b654c7fff",
        terrainType = "forest",
        baseYields = Resources(food = 1, wood = 5),
        resourceNode = "tree_oak",
        visibility = "active",
        nextHarvestAt = null,
        center = LatLngDto(lat = 52.016, lon = 4.383),
        boundary = sampleBoundary,
    )

    @Test
    fun fogGeoJsonUsesContinentalOuterRingEvenWhenRegionsEmpty() {
        val raw = GeoJsonBuilder.buildFogGeoJson(listOf(sampleHex))
        val root = Json.parseToJsonElement(raw).jsonObject
        val features = root["features"]!!.jsonArray
        assertEquals(1, features.size)

        val coords = features[0].jsonObject["geometry"]!!.jsonObject["coordinates"]!!.jsonArray
        assertEquals(2, coords.size)

        val outer = coords[0].jsonArray
        assertEquals(5, outer.size)
        assertEquals(outer.first(), outer.last())
        val outerLons = outer.map { it.jsonArray[0].jsonPrimitive.double }
        val outerLats = outer.map { it.jsonArray[1].jsonPrimitive.double }
        assertTrue(outerLons.min() <= -30.0 && outerLons.max() >= 45.0)
        assertTrue(outerLats.min() <= 20.0 && outerLats.max() >= 72.0)

        val hole = coords[1].jsonArray
        assertEquals(7, hole.size)
        assertEquals(hole.first(), hole.last())
        val lon = hole[0].jsonArray[0].jsonPrimitive.double
        val lat = hole[0].jsonArray[1].jsonPrimitive.double
        assertTrue(lon in 4.3..4.5)
        assertTrue(lat in 51.9..52.1)
    }

    @Test
    fun hexShroudHarvestPipsSceneryPropsAndOverlayIconsWork() {
        val nowMs = 1_797_100_000_000L
        val shroudedHex = HexDto(
            h3Index = "8a1968b654d7fff",
            visibility = "shrouded",
            boundary = sampleBoundary,
        )
        val hexJson = GeoJsonBuilder.buildHexesGeoJson(
            listOf(sampleHex, shroudedHex),
            currentH3 = sampleHex.h3Index,
            inRangeH3 = setOf(sampleHex.h3Index),
            nowEpochMs = nowMs,
        )
        val hexFeatures = Json.parseToJsonElement(hexJson).jsonObject["features"]!!.jsonArray
        assertEquals(1, hexFeatures.size)
        val activeProps = hexFeatures[0].jsonObject["properties"]!!.jsonObject
        assertEquals("#2E6F38", activeProps["fill_color"]!!.jsonPrimitive.content)
        assertTrue(activeProps["is_current"]!!.jsonPrimitive.boolean)
        assertTrue(activeProps["is_in_range"]!!.jsonPrimitive.boolean)
        assertFalse(activeProps["is_harvested"]!!.jsonPrimitive.boolean)
        assertEquals(0.30, activeProps["fill_opacity"]!!.jsonPrimitive.double, 0.001)
        assertFalse(hexJson.contains(shroudedHex.h3Index))

        val plainHex = sampleHex.copy(
            h3Index = "8a1968b654a7fff",
            terrainType = "urban",
            baseYields = Resources(),
            resourceNode = null,
        )
        val fishHex = sampleHex.copy(
            h3Index = "8a1968b654b7fff",
            terrainType = "water",
            baseYields = Resources(food = 4),
            resourceNode = "food_fish",
        )
        val studyHex = sampleHex.copy(
            h3Index = "8a1968b654e7fff",
            terrainType = "urban",
            baseYields = Resources(science = 4),
            resourceNode = "civic_study",
        )
        val occupiedHex = sampleHex.copy(
            h3Index = "8a1968b654f7fff",
            terrainType = "park",
            baseYields = Resources(food = 5),
            resourceNode = "food_berries",
        )
        val cooldownHex = sampleHex.copy(
            h3Index = "8a1968b65507fff",
            terrainType = "farmland",
            baseYields = Resources(food = 6),
            resourceNode = "food_wheat",
            nextHarvestAt = "2099-01-01T00:00:00Z",
        )

        val shroudJson = GeoJsonBuilder.buildShroudGeoJson(listOf(sampleHex, shroudedHex))
        val shroudFeatures = Json.parseToJsonElement(shroudJson).jsonObject["features"]!!.jsonArray
        assertEquals(1, shroudFeatures.size)
        assertEquals(shroudedHex.h3Index, shroudFeatures[0].jsonObject["properties"]!!.jsonObject["h3_index"]!!.jsonPrimitive.content)

        // Resource overlays render only server-assigned nodes, skipping plain, occupied, and cooldown hexes
        val occupied = setOf(occupiedHex.h3Index)
        val resJson = GeoJsonBuilder.buildResourceNodesGeoJson(
            listOf(sampleHex, plainHex, fishHex, studyHex, occupiedHex, cooldownHex, shroudedHex),
            occupied,
            nowMs,
        )
        val resFeatures = Json.parseToJsonElement(resJson).jsonObject["features"]!!.jsonArray
        assertEquals(3, resFeatures.size)
        val resIds = resFeatures.map { it.jsonObject["properties"]!!.jsonObject["h3_index"]!!.jsonPrimitive.content }.toSet()
        assertFalse(plainHex.h3Index in resIds)
        assertFalse(occupiedHex.h3Index in resIds)
        assertFalse(cooldownHex.h3Index in resIds)
        assertFalse(shroudedHex.h3Index in resIds)

        val resSprites = resFeatures.map { it.jsonObject["properties"]!!.jsonObject["sprite"]!!.jsonPrimitive.content }.toSet()
        assertEquals(setOf("res_tree_oak", "res_food_fish", "res_science_study"), resSprites)

        // Only active, in-range, harvestable, ready hexes get a corner harvest pip (plain hexes get none)
        val pipJson = GeoJsonBuilder.buildHarvestPipsGeoJson(
            listOf(sampleHex, plainHex, shroudedHex, fishHex),
            inRangeH3 = setOf(sampleHex.h3Index, plainHex.h3Index, shroudedHex.h3Index, fishHex.h3Index),
            nowEpochMs = nowMs,
        )
        val pipFeatures = Json.parseToJsonElement(pipJson).jsonObject["features"]!!.jsonArray
        assertEquals(2, pipFeatures.size)

        val finding = FindingDto(
            id = "f-1",
            h3Index = sampleHex.h3Index,
            kind = "rare_relic",
            claimMode = "exclusive",
            title = "Nieuwe Kerk Delft",
            reward = Resources(science = 20),
            lat = 52.012,
            lon = 4.360,
        )
        val hiddenShroudedFinding = finding.copy(
            id = "f-shrouded",
            h3Index = shroudedHex.h3Index,
            title = "Hidden Shrouded Ruin",
        )
        val hexesMap = mapOf(sampleHex.h3Index to sampleHex, shroudedHex.h3Index to shroudedHex)
        val fJson = GeoJsonBuilder.buildFindingsGeoJson(listOf(finding, hiddenShroudedFinding), hexesMap)
        val fFeatures = Json.parseToJsonElement(fJson).jsonObject["features"]!!.jsonArray
        assertEquals(1, fFeatures.size)
        val fProps = fFeatures[0].jsonObject["properties"]!!.jsonObject
        assertEquals("f-1", fProps["id"]!!.jsonPrimitive.content)
        assertEquals("relic_golden_crown_pin", fProps["icon"]!!.jsonPrimitive.content)
        assertEquals("relic_ancient_ruin_pedestal", GeoJsonBuilder.findingIcon("ancient_ruin"))
        assertEquals("relic_treasure_chest", GeoJsonBuilder.findingIcon("resource_cache"))

        val claimedRare = ClaimedRareRelicDto(
            id = "f-claimed",
            h3Index = sampleHex.h3Index,
            spriteKey = "relic_copper_kettle",
            relicTitle = "Copper Kettle of Koningshof",
            landmarkName = "Koningshof",
            claimedByUsername = "yurick",
            lat = 52.012,
            lon = 4.360,
        )
        val claimedJson = GeoJsonBuilder.buildClaimedRareRelicsGeoJson(listOf(claimedRare), hexesMap)
        val claimedFeatures = Json.parseToJsonElement(claimedJson).jsonObject["features"]!!.jsonArray
        assertEquals(1, claimedFeatures.size)
        assertEquals("★ yurick", claimedFeatures[0].jsonObject["properties"]!!.jsonObject["label"]!!.jsonPrimitive.content)

        val structure = StructureDto(
            id = "s-1",
            h3Index = sampleHex.h3Index,
            factionId = "fac-1",
            builderId = "p-1",
            kind = "watchtower",
            status = "active",
            cost = Resources(wood = 30, stone = 15),
            progress = Resources(wood = 30, stone = 15),
            visionRadius = 2,
            createdAt = "2026-12-12T17:00:00Z",
        )
        val hiddenStructure = structure.copy(id = "s-hidden", h3Index = shroudedHex.h3Index)
        val structureHexes = mapOf(sampleHex.h3Index to sampleHex, shroudedHex.h3Index to shroudedHex)
        val sJson = GeoJsonBuilder.buildStructuresGeoJson(listOf(structure, hiddenStructure), structureHexes)
        val sFeatures = Json.parseToJsonElement(sJson).jsonObject["features"]!!.jsonArray
        assertEquals(1, sFeatures.size)
        val sProps = sFeatures[0].jsonObject["properties"]!!.jsonObject
        assertEquals("struct_watchtower", sProps["icon"]!!.jsonPrimitive.content)
        assertEquals("Watchtower", sProps["label"]!!.jsonPrimitive.content)

        val visibleNearby = NearbyPlayerDto("p-visible", "visible", "fac-1", sampleHex.h3Index, sampleHex.center!!, "2026-01-01T00:00:00Z")
        val hiddenNearby = visibleNearby.copy(playerId = "p-hidden", h3Index = shroudedHex.h3Index)
        val nearbyJson = GeoJsonBuilder.buildNearbyPlayersGeoJson(listOf(visibleNearby, hiddenNearby), structureHexes)
        val nearbyFeatures = Json.parseToJsonElement(nearbyJson).jsonObject["features"]!!.jsonArray
        assertEquals(1, nearbyFeatures.size)
        assertEquals("p-visible", nearbyFeatures[0].jsonObject["properties"]!!.jsonObject["player_id"]!!.jsonPrimitive.content)

        val selfJson = GeoJsonBuilder.buildSelfMarkerGeoJson(52.016, 4.383, bearingDeg = 135f)
        val selfFeat = Json.parseToJsonElement(selfJson).jsonObject["features"]!!.jsonArray[0].jsonObject
        assertEquals(135.0, selfFeat["properties"]!!.jsonObject["bearing"]!!.jsonPrimitive.double, 0.01)

        val allyA = NearbyPlayerDto("p-a", "alice", "fac-1", sampleHex.h3Index, sampleHex.center!!, "2026-01-01T00:00:00Z")
        val allyB = NearbyPlayerDto("p-b", "bob", "fac-1", sampleHex.h3Index, sampleHex.center!!, "2026-01-01T00:00:00Z")
        val stackedJson = GeoJsonBuilder.buildNearbyPlayersGeoJson(listOf(allyA, allyB), structureHexes, selfH3 = sampleHex.h3Index)
        val stackedFeatures = Json.parseToJsonElement(stackedJson).jsonObject["features"]!!.jsonArray
        assertEquals(2, stackedFeatures.size)
        val c0 = stackedFeatures[0].jsonObject["geometry"]!!.jsonObject["coordinates"]!!.jsonArray
        val c1 = stackedFeatures[1].jsonObject["geometry"]!!.jsonObject["coordinates"]!!.jsonArray
        assertTrue(c0[0].jsonPrimitive.double != c1[0].jsonPrimitive.double || c0[1].jsonPrimitive.double != c1[1].jsonPrimitive.double)
        assertEquals(0.85, stackedFeatures[0].jsonObject["properties"]!!.jsonObject["opacity"]!!.jsonPrimitive.double, 0.001)
        assertEquals(0.85, stackedFeatures[1].jsonObject["properties"]!!.jsonObject["opacity"]!!.jsonPrimitive.double, 0.001)

        val soloCoLocatedJson = GeoJsonBuilder.buildNearbyPlayersGeoJson(listOf(allyA), structureHexes, selfH3 = sampleHex.h3Index)
        val soloFeat = Json.parseToJsonElement(soloCoLocatedJson).jsonObject["features"]!!.jsonArray[0].jsonObject
        val soloCoords = soloFeat["geometry"]!!.jsonObject["coordinates"]!!.jsonArray
        assertTrue(soloCoords[0].jsonPrimitive.double != sampleHex.center!!.lon)
        assertEquals(0.85, soloFeat["properties"]!!.jsonObject["opacity"]!!.jsonPrimitive.double, 0.001)

        val selfSharedJson = GeoJsonBuilder.buildSelfMarkerGeoJson(52.016, 4.383, bearingDeg = 0f, hasCoLocatedAlly = true)
        val selfSharedFeat = Json.parseToJsonElement(selfSharedJson).jsonObject["features"]!!.jsonArray[0].jsonObject
        assertEquals(0.85, selfSharedFeat["properties"]!!.jsonObject["opacity"]!!.jsonPrimitive.double, 0.001)
    }

    @Test
    fun territoryGeoJsonOrphanRingsAndHomeHutIconsWork() {
        val inTerrHex = sampleHex.copy(inTerritory = true, isFrontier = true)
        val outTerrHex = sampleHex.copy(h3Index = "8a1968b654d7fff", inTerritory = false, isFrontier = false)
        val hexJson = GeoJsonBuilder.buildHexesGeoJson(
            listOf(inTerrHex, outTerrHex),
            currentH3 = inTerrHex.h3Index,
            hasHome = true,
        )
        val hexFeatures = Json.parseToJsonElement(hexJson).jsonObject["features"]!!.jsonArray
        assertFalse(hexFeatures[0].jsonObject["properties"]!!.jsonObject["outside_territory"]!!.jsonPrimitive.boolean)
        assertTrue(hexFeatures[0].jsonObject["properties"]!!.jsonObject["is_frontier"]!!.jsonPrimitive.boolean)
        assertTrue(hexFeatures[1].jsonObject["properties"]!!.jsonObject["outside_territory"]!!.jsonPrimitive.boolean)
        assertFalse(hexFeatures[1].jsonObject["properties"]!!.jsonObject["is_frontier"]!!.jsonPrimitive.boolean)

        val hut = StructureDto(
            id = "s-home",
            h3Index = sampleHex.h3Index,
            factionId = "fac-1",
            builderId = "p-1",
            kind = "hut",
            status = "active",
            cost = Resources(wood = 15, stone = 5),
            progress = Resources(wood = 15, stone = 5),
            visionRadius = 5,
            buildRadius = 12,
            level = 4,
            connected = true,
            inTerritory = true,
            createdAt = "2026-12-13T10:00:00Z",
        )
        val hutJson = GeoJsonBuilder.buildStructuresGeoJson(listOf(hut), mapOf(sampleHex.h3Index to sampleHex))
        val hutProps = Json.parseToJsonElement(hutJson).jsonObject["features"]!!.jsonArray[0].jsonObject["properties"]!!.jsonObject
        assertEquals("struct_hut_lv4", hutProps["icon"]!!.jsonPrimitive.content)
        assertEquals("Citadel (Lv.4)", hutProps["label"]!!.jsonPrimitive.content)
        assertTrue(hutProps["is_beacon"]!!.jsonPrimitive.boolean)
        assertEquals("struct_hut", GeoJsonBuilder.structureIcon("hut", "active", 1))
        assertEquals("struct_hut_lv2", GeoJsonBuilder.structureIcon("hut", "active", 2))
        assertEquals("struct_hut_lv3", GeoJsonBuilder.structureIcon("hut", "active", 3))
        assertEquals("struct_hut_lv4", GeoJsonBuilder.structureIcon("hut", "active", 4))
        assertEquals("struct_building", GeoJsonBuilder.structureIcon("hut", "under_construction", 4))

        val farm = StructureDto(
            id = "s-farm",
            h3Index = sampleHex.h3Index,
            factionId = "fac-1",
            builderId = "p-1",
            kind = "farm",
            status = "active",
            cost = Resources(wood = 45, stone = 25),
            progress = Resources(wood = 45, stone = 25),
            visionRadius = 1,
            buildRadius = 4,
            connected = true,
            inTerritory = true,
            storedFood = 48.7,
            foodCap = 120,
            foodPerHour = 2.0,
            createdAt = "2026-12-15T10:00:00Z",
        )
        val farmJson = GeoJsonBuilder.buildStructuresGeoJson(listOf(farm), mapOf(sampleHex.h3Index to sampleHex))
        val farmProps = Json.parseToJsonElement(farmJson).jsonObject["features"]!!.jsonArray[0].jsonObject["properties"]!!.jsonObject
        assertEquals("struct_farm", farmProps["icon"]!!.jsonPrimitive.content)
        assertEquals("Polder Farm (48F)", farmProps["label"]!!.jsonPrimitive.content)
        assertEquals("#43A047", farmProps["color"]!!.jsonPrimitive.content)

        val polyGeom = buildJsonObject {
            put("type", "Polygon")
            put("coordinates", buildJsonArray {
                add(buildJsonArray {
                    for ((lon, lat) in listOf(4.38 to 52.01, 4.39 to 52.01, 4.39 to 52.02, 4.38 to 52.02, 4.38 to 52.01)) {
                        add(buildJsonArray {
                            add(JsonPrimitive(lon))
                            add(JsonPrimitive(lat))
                        })
                    }
                })
            })
        }
        val terr = TerritoryDto(
            hasHome = true,
            homeStructureId = "s-home",
            zones = listOf(
                TerritoryZoneDto("s-home", "hut", sampleHex.h3Index, sampleHex.center!!, buildRadius = 8, connected = true, status = "active"),
                TerritoryZoneDto("s-orphan", "outpost", "8a1968b654d7fff", LatLngDto(52.03, 4.41), buildRadius = 18, connected = false, status = "active"),
            ),
            boundaryGeoJson = polyGeom,
        )

        val terrJson = GeoJsonBuilder.buildTerritoryGeoJson(terr)
        val terrFeatures = Json.parseToJsonElement(terrJson).jsonObject["features"]!!.jsonArray
        assertEquals(1, terrFeatures.size)
        assertEquals("Polygon", terrFeatures[0].jsonObject["geometry"]!!.jsonObject["type"]!!.jsonPrimitive.content)

        val orphanJson = GeoJsonBuilder.buildOrphanRingsGeoJson(terr)
        val orphanFeatures = Json.parseToJsonElement(orphanJson).jsonObject["features"]!!.jsonArray
        assertEquals(1, orphanFeatures.size)
        assertEquals("s-orphan", orphanFeatures[0].jsonObject["properties"]!!.jsonObject["structure_id"]!!.jsonPrimitive.content)

        val previewJson = GeoJsonBuilder.buildPlacementPreviewGeoJson(sampleHex.center!!, buildRadius = 12)
        val previewFeatures = Json.parseToJsonElement(previewJson).jsonObject["features"]!!.jsonArray
        assertEquals(1, previewFeatures.size)
        assertEquals(41, previewFeatures[0].jsonObject["geometry"]!!.jsonObject["coordinates"]!!.jsonArray[0].jsonArray.size)
    }

    @Test
    fun marketIconLabelAndPlacementHighlightFilterCorrectly() {
        assertEquals("struct_market", GeoJsonBuilder.structureIcon("market", "active"))
        assertEquals("Market", GeoJsonBuilder.structureLabel("market", "active"))

        val eligible = sampleHex.copy(
            h3Index = "m-ok",
            terrainType = "urban",
            inTerritory = true,
            marketCommercialOk = true,
            marketSpacingBlocked = false,
        )
        val spacingBlocked = eligible.copy(h3Index = "m-close", marketSpacingBlocked = true)
        val notCommercial = eligible.copy(h3Index = "m-nocomm", marketCommercialOk = false)
        val outsideTerr = eligible.copy(h3Index = "m-out", inTerritory = false)
        val waterHex = eligible.copy(h3Index = "m-water", terrainType = "water")
        val occupied = eligible.copy(h3Index = "m-occ")

        val all = listOf(eligible, spacingBlocked, notCommercial, outsideTerr, waterHex, occupied)
        val activeRaw = GeoJsonBuilder.buildMarketPlacementGeoJson(all, setOf("m-occ"), active = true)
        val activeFeatures = Json.parseToJsonElement(activeRaw).jsonObject["features"]!!.jsonArray
        assertEquals(1, activeFeatures.size)
        assertEquals("m-ok", activeFeatures[0].jsonObject["properties"]!!.jsonObject["h3_index"]!!.jsonPrimitive.content)

        val inactiveRaw = GeoJsonBuilder.buildMarketPlacementGeoJson(all, setOf("m-occ"), active = false)
        val inactiveFeatures = Json.parseToJsonElement(inactiveRaw).jsonObject["features"]!!.jsonArray
        assertEquals(0, inactiveFeatures.size)
    }

    @Test
    fun lifecycleSaleLabelSharedHutsAndRingsWork() {
        assertTrue(GeoJsonBuilder.structureLabel("watchtower", "active", isForSale = true).endsWith("[FOR SALE]"))
        assertTrue(GeoJsonBuilder.structureLabel("market", "active", isForSale = true).endsWith("[FOR SALE]"))

        val hutA = StructureDto(
            id = "h-a",
            h3Index = sampleHex.h3Index,
            factionId = "fac-1",
            builderId = "p-1",
            kind = "hut",
            status = "active",
            cost = Resources(wood = 15, stone = 5),
            progress = Resources(wood = 15, stone = 5),
            visionRadius = 5,
            buildRadius = 8,
            connected = true,
            inTerritory = true,
            createdAt = "2026-12-20T10:00:00Z",
        )
        val hutB = hutA.copy(id = "h-b", builderId = "p-2")
        val sJson = GeoJsonBuilder.buildStructuresGeoJson(listOf(hutA, hutB), mapOf(sampleHex.h3Index to sampleHex))
        val sFeatures = Json.parseToJsonElement(sJson).jsonObject["features"]!!.jsonArray
        assertEquals(2, sFeatures.size)
        val c0 = sFeatures[0].jsonObject["geometry"]!!.jsonObject["coordinates"]!!.jsonArray
        val c1 = sFeatures[1].jsonObject["geometry"]!!.jsonObject["coordinates"]!!.jsonArray
        val lon0 = c0[0].jsonPrimitive.double
        val lat0 = c0[1].jsonPrimitive.double
        val lon1 = c1[0].jsonPrimitive.double
        val lat1 = c1[1].jsonPrimitive.double
        assertTrue(lon0 != lon1 || lat0 != lat1)

        val homeRingActive = GeoJsonBuilder.buildHomePlacementRingGeoJson(52.016, 4.383, active = true)
        assertEquals(1, Json.parseToJsonElement(homeRingActive).jsonObject["features"]!!.jsonArray.size)
        val homeRingInactive = GeoJsonBuilder.buildHomePlacementRingGeoJson(52.016, 4.383, active = false)
        assertEquals(0, Json.parseToJsonElement(homeRingInactive).jsonObject["features"]!!.jsonArray.size)

        val relocateActive = GeoJsonBuilder.buildRelocateRingGeoJson(sampleHex.center!!, active = true)
        assertEquals(1, Json.parseToJsonElement(relocateActive).jsonObject["features"]!!.jsonArray.size)
        val relocateInactive = GeoJsonBuilder.buildRelocateRingGeoJson(sampleHex.center!!, active = false)
        assertEquals(0, Json.parseToJsonElement(relocateInactive).jsonObject["features"]!!.jsonArray.size)
    }

    @Test
    fun wanderingSpawnsFilterToActiveHexesOnly() {
        val hiddenHex = sampleHex.copy(h3Index = "8a1968b654d7fff", visibility = "shrouded")
        val visibleSpawn = nl.yurick.civ.data.WanderingSpawnDto(
            id = "w-1",
            h3Index = sampleHex.h3Index,
            kind = "merchant_cart",
            title = "Stranded Merchant Cart",
            lat = 52.016,
            lon = 4.383,
        )
        val hiddenSpawn = visibleSpawn.copy(id = "w-2", h3Index = hiddenHex.h3Index)
        val raw = GeoJsonBuilder.buildWanderingSpawnsGeoJson(
            listOf(visibleSpawn, hiddenSpawn),
            mapOf(sampleHex.h3Index to sampleHex, hiddenHex.h3Index to hiddenHex),
        )
        val features = Json.parseToJsonElement(raw).jsonObject["features"]!!.jsonArray
        assertEquals(1, features.size)
        assertEquals("w-1", features[0].jsonObject["properties"]!!.jsonObject["id"]!!.jsonPrimitive.content)
        assertEquals("relic_treasure_chest", features[0].jsonObject["properties"]!!.jsonObject["icon"]!!.jsonPrimitive.content)
    }

    @Test
    fun trailAndStormGeoJsonRespectActiveCells() {
        val trail = nl.yurick.civ.data.ExpeditionTrailDto(
            id = "t-1",
            status = "active",
            currentStep = 0,
            waypoints = listOf(
                nl.yurick.civ.data.TrailWaypointDto(1, sampleHex.h3Index, "A", 52.016, 4.383),
                nl.yurick.civ.data.TrailWaypointDto(2, "h-2", "B", 52.019, 4.388),
            ),
        )
        val line = Json.parseToJsonElement(GeoJsonBuilder.buildTrailRouteGeoJson(trail)).jsonObject["features"]!!.jsonArray
        assertEquals(1, line.size)
        val routedTrail = trail.copy(
            routePoints = listOf(
                LatLngDto(52.016, 4.383),
                LatLngDto(52.017, 4.384),
                LatLngDto(52.018, 4.386),
                LatLngDto(52.019, 4.388),
            ),
        )
        val routedLine = Json.parseToJsonElement(GeoJsonBuilder.buildTrailRouteGeoJson(routedTrail)).jsonObject["features"]!!.jsonArray
        assertEquals(1, routedLine.size)
        val routedCoords = routedLine[0].jsonObject["geometry"]!!.jsonObject["coordinates"]!!.jsonArray
        assertEquals(4, routedCoords.size)
        val pts = Json.parseToJsonElement(GeoJsonBuilder.buildTrailWaypointsGeoJson(trail)).jsonObject["features"]!!.jsonArray
        assertEquals(2, pts.size)
        assertEquals("#FFB300", pts[0].jsonObject["properties"]!!.jsonObject["color"]!!.jsonPrimitive.content)

        val hiddenHex = sampleHex.copy(h3Index = "h-hidden", visibility = "shrouded")
        val stormVis = nl.yurick.civ.data.PolderStormDto("s1", "st1", sampleHex.h3Index, "Storm A", lat = 52.016, lon = 4.383)
        val stormHid = stormVis.copy(id = "s2", h3Index = hiddenHex.h3Index)
        val sJson = GeoJsonBuilder.buildPolderStormsGeoJson(
            listOf(stormVis, stormHid),
            mapOf(sampleHex.h3Index to sampleHex, hiddenHex.h3Index to hiddenHex),
        )
        val sFeatures = Json.parseToJsonElement(sJson).jsonObject["features"]!!.jsonArray
        assertEquals(1, sFeatures.size)
        assertEquals("s1", sFeatures[0].jsonObject["properties"]!!.jsonObject["id"]!!.jsonPrimitive.content)
    }

    @Test
    fun christmasSeasonSwapsSpritesReversibly() {
        val pineHex = sampleHex.copy(resourceNode = "tree_pine")
        val normalRes = Json.parseToJsonElement(
            GeoJsonBuilder.buildResourceNodesGeoJson(listOf(pineHex), emptySet(), seasonTheme = ""),
        ).jsonObject["features"]!!.jsonArray
        val xmasRes = Json.parseToJsonElement(
            GeoJsonBuilder.buildResourceNodesGeoJson(listOf(pineHex), emptySet(), seasonTheme = "christmas"),
        ).jsonObject["features"]!!.jsonArray
        assertEquals("res_tree_pine", normalRes[0].jsonObject["properties"]!!.jsonObject["sprite"]!!.jsonPrimitive.content)
        assertEquals("xmas_res_tree_pine", xmasRes[0].jsonObject["properties"]!!.jsonObject["sprite"]!!.jsonPrimitive.content)

        val chest = FindingDto(
            id = "f1",
            h3Index = sampleHex.h3Index,
            kind = "resource_cache",
            claimMode = "per_player",
            title = "Cache",
            reward = Resources(),
            lat = 52.016,
            lon = 4.383,
        )
        val xmasFind = Json.parseToJsonElement(
            GeoJsonBuilder.buildFindingsGeoJson(listOf(chest), mapOf(sampleHex.h3Index to sampleHex), seasonTheme = "christmas"),
        ).jsonObject["features"]!!.jsonArray
        assertEquals("xmas_relic_treasure_chest", xmasFind[0].jsonObject["properties"]!!.jsonObject["icon"]!!.jsonPrimitive.content)

        val hut = StructureDto(
            id = "h1", h3Index = sampleHex.h3Index, factionId = "fac-1", builderId = "p-1",
            kind = "hut", status = "active", cost = Resources(wood = 15, stone = 5), progress = Resources(wood = 15, stone = 5),
            visionRadius = 5, buildRadius = 8, level = 2, createdAt = "2026-01-01T00:00:00Z",
        )
        val xmasStruct = Json.parseToJsonElement(
            GeoJsonBuilder.buildStructuresGeoJson(listOf(hut), mapOf(sampleHex.h3Index to sampleHex), seasonTheme = "christmas"),
        ).jsonObject["features"]!!.jsonArray
        assertEquals("xmas_struct_hut_lv2", xmasStruct[0].jsonObject["properties"]!!.jsonObject["icon"]!!.jsonPrimitive.content)
    }

    @Test
    fun harborPlacementHighlightFiltersByHarborWaterOk() {
        val validHex = sampleHex.copy(inTerritory = true, harborWaterOk = true)
        val dryHex = sampleHex.copy(h3Index = "8a1968b654d7fff", inTerritory = true, harborWaterOk = false)
        val raw = GeoJsonBuilder.buildMarketPlacementGeoJson(
            listOf(validHex, dryHex),
            emptySet(),
            active = true,
            previewKind = "harbor",
        )
        val features = Json.parseToJsonElement(raw).jsonObject["features"]!!.jsonArray
        assertEquals(1, features.size)
        assertEquals(validHex.h3Index, features[0].jsonObject["properties"]!!.jsonObject["h3_index"]!!.jsonPrimitive.content)
        assertEquals("harbor", features[0].jsonObject["properties"]!!.jsonObject["kind"]!!.jsonPrimitive.content)
    }

    @Test
    fun structureCollectBadgesAndPassiveOutputPreview() {
        val baseMs = java.time.Instant.parse("2026-12-25T10:00:00Z").toEpochMilli()
        val nowMs = baseMs + 10L * 3_600_000L // +10h
        val workshopReady = StructureDto(
            id = "ws-ready", h3Index = sampleHex.h3Index, factionId = "fac-1", builderId = "p-1",
            kind = "workshop", status = "active", cost = Resources(wood = 40, stone = 20),
            progress = Resources(wood = 40, stone = 20), visionRadius = 1, buildRadius = 4, level = 2,
            createdAt = "2026-12-25T10:00:00Z", lastProducedAt = "2026-12-25T10:00:00Z",
        )
        val wsPreview = workshopReady.estimatePassiveOutput(nowMs)
        assertTrue(wsPreview.hasAny)
        assertEquals(24, wsPreview.resources.wood)
        assertEquals(16, wsPreview.resources.stone)
        assertEquals("24 Wood, 16 Stone", wsPreview.formatLabel())

        val workshopEmpty = workshopReady.copy(id = "ws-empty", lastProducedAt = "2026-12-25T20:00:00Z")
        val academyReady = workshopReady.copy(id = "ac-ready", kind = "academy", level = 1)
        val harborReady = workshopReady.copy(id = "hb-ready", kind = "harbor", level = 1)
        val farmReady = workshopReady.copy(id = "fm-ready", kind = "farm", storedFood = 5.0)
        val farmEmpty = workshopReady.copy(id = "fm-empty", kind = "farm", storedFood = 0.5)

        val geo = GeoJsonBuilder.buildStructuresGeoJson(
            listOf(workshopReady, workshopEmpty, academyReady, harborReady, farmReady, farmEmpty),
            mapOf(sampleHex.h3Index to sampleHex),
            nowEpochMs = nowMs,
        )
        val byId = Json.parseToJsonElement(geo).jsonObject["features"]!!.jsonArray
            .associateBy { it.jsonObject["properties"]!!.jsonObject["id"]!!.jsonPrimitive.content }

        assertTrue(byId["ws-ready"]!!.jsonObject["properties"]!!.jsonObject["collect_ready"]!!.jsonPrimitive.boolean)
        assertEquals("hud_wood", byId["ws-ready"]!!.jsonObject["properties"]!!.jsonObject["collect_icon"]!!.jsonPrimitive.content)
        assertFalse(byId["ws-empty"]!!.jsonObject["properties"]!!.jsonObject["collect_ready"]!!.jsonPrimitive.boolean)
        assertTrue(byId["ac-ready"]!!.jsonObject["properties"]!!.jsonObject["collect_ready"]!!.jsonPrimitive.boolean)
        assertEquals("hud_science", byId["ac-ready"]!!.jsonObject["properties"]!!.jsonObject["collect_icon"]!!.jsonPrimitive.content)
        assertTrue(byId["hb-ready"]!!.jsonObject["properties"]!!.jsonObject["collect_ready"]!!.jsonPrimitive.boolean)
        assertEquals("hud_coin", byId["hb-ready"]!!.jsonObject["properties"]!!.jsonObject["collect_icon"]!!.jsonPrimitive.content)
        assertTrue(byId["fm-ready"]!!.jsonObject["properties"]!!.jsonObject["collect_ready"]!!.jsonPrimitive.boolean)
        assertEquals("hud_food", byId["fm-ready"]!!.jsonObject["properties"]!!.jsonObject["collect_icon"]!!.jsonPrimitive.content)
        assertFalse(byId["fm-empty"]!!.jsonObject["properties"]!!.jsonObject["collect_ready"]!!.jsonPrimitive.boolean)
    }
}
