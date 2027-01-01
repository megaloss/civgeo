package nl.yurick.civ.data

import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Test

class V022UiHelpersTest {
    private val json = Json { ignoreUnknownKeys = true }

    @Test
    fun activeTechResearchAndWalkFieldsDeserialize() {
        val raw = """
            {
              "current_era": 2,
              "current_era_name": "Classical",
              "active_research": {
                "tech_id": "cartography",
                "title": "Cartography",
                "era": 2,
                "required_meters": 6000,
                "walked_meters": 1500,
                "paid_science": 120
              },
              "techs": [
                {
                  "id": "cartography",
                  "era": 2,
                  "era_name": "Classical",
                  "title": "Cartography",
                  "required_walk_meters": 6000,
                  "saved_walked_meters": 1500,
                  "in_progress": true
                }
              ]
            }
        """.trimIndent()
        val tree = json.decodeFromString<TechTreeDto>(raw)
        assertNotNull(tree.activeResearch)
        assertEquals("cartography", tree.activeResearch?.techId)
        assertEquals(6000.0, tree.activeResearch?.requiredMeters ?: 0.0, 0.01)
        assertEquals(1500.0, tree.activeResearch?.walkedMeters ?: 0.0, 0.01)
        assertTrue(tree.techs.first().inProgress)
    }

    @Test
    fun socialHubStatsAndCalamityFieldsDeserialize() {
        val hubRaw = """
            {
              "weekly_project": {
                "id": "wp-1", "week_key": "2026-W52", "title": "Bridge", "description": "",
                "target_wood": 100, "target_stone": 100, "target_food": 100, "target_walk_m": 10000
              },
              "player_stats": {
                "username": "yurick", "era": 4, "era_name": "Governor", "era_score": 1500,
                "walked_meters": 12340, "relics_collected": 8, "relics_total": 31, "calamities_fixed": 3
              },
              "faction_stats": {
                "faction_name": "Settlers", "member_count": 4, "total_structures": 27, "calamities_fixed": 5
              }
            }
        """.trimIndent()
        val hub = json.decodeFromString<SocialHubResponse>(hubRaw)
        assertEquals("yurick", hub.playerStats?.username)
        assertEquals(3, hub.playerStats?.calamitiesFixed)
        assertEquals(27, hub.factionStats?.totalStructures)
    }

    @Test
    fun calamityIconKeysMapAllNineKinds() {
        val expected = mapOf(
            "lice_outbreak" to "calamity_lice",
            "ink_gremlins" to "calamity_gremlins",
            "locust_swarm" to "calamity_locusts",
            "cabbage_gnomes" to "calamity_gnomes",
            "beaver_dam" to "calamity_beaver",
            "gale_sails" to "calamity_gale",
            "duck_blockade" to "calamity_ducks",
            "driftwood_jam" to "calamity_driftwood",
            "polder_storm" to "calamity_storm",
        )
        for ((kind, icon) in expected) {
            assertEquals(icon, calamityIconKey(kind))
        }
        assertEquals("calamity_storm", calamityIconKey("unknown"))
    }

    @Test
    fun structureLifecycleOwnerUsesSoleFunderNotBlueprintPlacer() {
        val workshop = StructureDto(
            id = "st-1",
            h3Index = "8a196bb153a7fff",
            factionId = "f-1",
            builderId = "mikhail",
            stewardId = "yurick",
            kind = "workshop",
            status = "active",
            cost = Resources(wood = 40, stone = 20),
            progress = Resources(wood = 40, stone = 20),
            visionRadius = 1,
            buildRadius = 4,
            createdAt = "2026-12-26T00:00:00Z",
            soleFunded = true,
            isForSale = true,
            contributors = listOf(
                StructureShareDto(playerId = "yurick", username = "yurick", wood = 40, stone = 20),
            ),
        )
        assertTrue(nl.yurick.civ.ui.isStructureLifecycleOwner(workshop, "yurick"))
        org.junit.Assert.assertFalse(nl.yurick.civ.ui.isStructureLifecycleOwner(workshop, "mikhail"))
    }

    @Test
    fun feedbackRequestAndResponseSerialize() {
        val req = FeedbackRequest(
            kind = "bug",
            message = "Test report",
            appVersion = "0.24.0",
            appBuild = 40,
            gpsStatus = "verified",
            includeHex = true,
        )
        val encoded = json.encodeToString(FeedbackRequest.serializer(), req)
        assertTrue(encoded.contains("\"kind\":\"bug\""))
        assertTrue(encoded.contains("\"include_hex\":true"))
        val resp = json.decodeFromString<FeedbackResponse>("""{"saved":true,"kind":"bug","message":"Bug report saved"}""")
        assertTrue(resp.saved)
        assertEquals("bug", resp.kind)
    }

    @Test
    fun majorOwnerAndWhatsNewChecks() {
        val shared = StructureDto(
            id = "st-2",
            h3Index = "8a196bb153a7fff",
            factionId = "f-1",
            builderId = "minor",
            kind = "workshop",
            status = "active",
            cost = Resources(wood = 40, stone = 20),
            progress = Resources(wood = 40, stone = 20),
            visionRadius = 1,
            buildRadius = 4,
            createdAt = "2026-12-27T00:00:00Z",
            contributors = listOf(
                StructureShareDto(playerId = "minor", username = "minor", wood = 10, stone = 0, granaryFoodFed = 100),
                StructureShareDto(playerId = "major", username = "major", wood = 30, stone = 20, granaryFoodFed = 0),
                StructureShareDto(playerId = "feeder", username = "feeder", wood = 0, stone = 0, granaryFoodFed = 500),
            ),
        )
        assertTrue(nl.yurick.civ.ui.isStructureMajorOwner(shared, "minor"))
        org.junit.Assert.assertFalse(nl.yurick.civ.ui.isStructureMajorOwner(shared, "major"))
        org.junit.Assert.assertFalse(nl.yurick.civ.ui.isStructureMajorOwner(shared, "feeder"))

        val legacy = shared.copy(contributors = emptyList())
        assertTrue(nl.yurick.civ.ui.isStructureMajorOwner(legacy, "minor"))

        assertEquals(
            "owner",
            nl.yurick.civ.map.GeoJsonBuilder.structureOwnershipRole(
                shared.copy(stewardId = "minor"),
                "minor",
            ),
        )
        assertEquals(
            "co_owner",
            nl.yurick.civ.map.GeoJsonBuilder.structureOwnershipRole(
                shared.copy(stewardId = "minor", myShareScore = 50.0),
                "major",
            ),
        )
        assertEquals(
            "other",
            nl.yurick.civ.map.GeoJsonBuilder.structureOwnershipRole(
                shared.copy(stewardId = "minor", myShareScore = 0.0),
                "outsider",
            ),
        )

        assertTrue(nl.yurick.civ.ui.CURRENT_VERSION_WHATS_NEW.size in 2..6)
        assertTrue(nl.yurick.civ.ui.CURRENT_VERSION_WHATS_NEW.all { it.isNotBlank() })
    }

    @Test
    fun v0283StructureUpgradeSpritesAndCoalSfx() {
        assertEquals("struct_farm_lv3", nl.yurick.civ.map.GeoJsonBuilder.structureIcon("farm", "active", 3))
        assertEquals("struct_market_lv2", nl.yurick.civ.map.GeoJsonBuilder.structureIcon("market", "active", 2))
        assertEquals("struct_market_lv3", nl.yurick.civ.map.GeoJsonBuilder.structureIcon("market", "active", 3))
        assertEquals("struct_workshop_lv3", nl.yurick.civ.map.GeoJsonBuilder.structureIcon("workshop", "active", 3))
        assertEquals("struct_academy_lv3", nl.yurick.civ.map.GeoJsonBuilder.structureIcon("academy", "active", 3))
        assertEquals("struct_harbor_lv3", nl.yurick.civ.map.GeoJsonBuilder.structureIcon("harbor", "active", 3))
        assertEquals("struct_watchtower_lv3", nl.yurick.civ.map.GeoJsonBuilder.structureIcon("watchtower", "active", 3))
        assertEquals("struct_outpost_lv3", nl.yurick.civ.map.GeoJsonBuilder.structureIcon("outpost", "active", 3))
        assertEquals("struct_monument_lv3", nl.yurick.civ.map.GeoJsonBuilder.structureIcon("monument", "active", 3))
        assertEquals("Grand Manor (Lv.5)", nl.yurick.civ.map.GeoJsonBuilder.structureLabel("hut", "active", level = 5))
        assertEquals("Starlight Sanctuary (Lv.6)", nl.yurick.civ.map.GeoJsonBuilder.structureLabel("hut", "active", level = 6))
        assertEquals(
            nl.yurick.civ.audio.CivSound.STONE_CLINK,
            nl.yurick.civ.audio.SoundEffects.soundForResourceNode("ore_coal"),
        )
    }

    @Test
    fun v0290TavernAndWeeklyHistory() {
        val bp = StructureBlueprints.specs["tavern"]
        assertTrue(bp != null && bp.label == "Roadside Inn" && bp.cost == Resources(food = 20, wood = 50, stone = 35))
        assertEquals("struct_tavern_lv1", nl.yurick.civ.map.GeoJsonBuilder.structureIcon("tavern", "active", 1))
        assertEquals("struct_tavern_lv2", nl.yurick.civ.map.GeoJsonBuilder.structureIcon("tavern", "active", 2))
        assertEquals("struct_tavern_lv3", nl.yurick.civ.map.GeoJsonBuilder.structureIcon("tavern", "active", 3))
        assertEquals("Wayfarer's Guildhall (Lv.3)", nl.yurick.civ.map.GeoJsonBuilder.structureLabel("tavern", "active", level = 3))

        val hubJson = """
            {
              "weekly_project": {
                "id": "wp-cur",
                "week_key": "2027-W01",
                "title": "Grand Harvest Fair",
                "description": "Stock the stalls",
                "target_wood": 160,
                "target_stone": 100,
                "target_food": 200,
                "target_walk_m": 10000,
                "status": "active",
                "resets_at": "2027-01-04T00:00:00Z"
              },
              "past_weekly_projects": [
                {
                  "id": "wp-old",
                  "week_key": "2026-W52",
                  "title": "Canal Lock Restoration",
                  "description": "Old project",
                  "target_wood": 200,
                  "target_stone": 120,
                  "target_food": 150,
                  "target_walk_m": 10000,
                  "progress_wood": 62,
                  "progress_stone": 104,
                  "progress_food": 150,
                  "progress_walk_m": 10000,
                  "status": "expired"
                }
              ]
            }
        """.trimIndent()
        val hub = json.decodeFromString<SocialHubResponse>(hubJson)
        assertEquals("2027-01-04T00:00:00Z", hub.weeklyProject.resetsAt)
        assertEquals(1, hub.pastWeeklyProjects.size)
        assertEquals("expired", hub.pastWeeklyProjects.first().status)
    }

    @Test
    fun marketPhase1ModelsDeserialize() {
        val raw = """
            {
              "structure_id": "mkt-1",
              "market_level": 2,
              "hot_demand_resource": "stone",
              "hot_demand_sell_rate": 12,
              "daily_boosts_used": 1,
              "daily_boosts_cap": 3,
              "boost_offers": [
                {"kind": "wayfarers_boots", "title": "Wayfarer's Boots", "price_coins": 23, "duration_minutes": 120, "unlocked": true, "active": false}
              ],
              "special_offers": [
                {"offer_id": "mystery_crate", "kind": "mystery_crate", "title": "Lucky Mystery Crate", "price_coins": 25, "min_level": 2, "unlocked": true, "claimed_today": false}
              ],
              "listings": [],
              "buy_orders": [
                {"id": 7, "resource": "stone", "qty": 20, "price_coins": 25, "buyer_username": "yurick"}
              ]
            }
        """.trimIndent()
        val m = json.decodeFromString<MarketDetailsResponse>(raw)
        assertEquals(2, m.marketLevel)
        assertEquals("stone", m.hotDemandResource)
        assertEquals(12, m.hotDemandSellRate)
        assertEquals(1, m.boostOffers.size)
        assertEquals(1, m.specialOffers.size)
        assertEquals(1, m.buyOrders.size)
        assertEquals(7L, m.buyOrders.first().id)
    }

    @Test
    fun eraVIIIThroughXAscensionCoalAndPowerGrid() {
        val e7 = EraProgressDto.fromScore(10_950)
        assertEquals(7, e7.era)
        assertEquals(8, e7.nextEra)
        assertEquals("Starlight", e7.nextEraName)
        val e11 = EraProgressDto.fromScore(112_500)
        assertEquals(11, e11.era)
        assertEquals("Celestial II", e11.name)
        assertEquals(50.0, e11.progressPercent, 0.01)

        val res = Resources(food = 10, wood = 20, stone = 30, coal = 15)
        assertEquals(75, res.physicalTotal())

        val pg = json.decodeFromString<PlayerPowerGridDto>("""{"supply":35,"demand":20,"battery_charge_wh":120,"battery_cap_wh":240,"solar_pct":100,"is_daytime":true,"powered_count":2,"unpowered_count":0}""")
        assertEquals(35.0, pg.supply, 0.01)
        assertEquals(240.0, pg.batteryCapWh, 0.01)
        assertEquals("calamity_lightning", calamityIconKey("lightning_gremlins"))
    }

    @Test
    fun coalUnlockGatingAndWhatsNewV0261() {
        val base = PlayerProfile(
            id = "p-1",
            username = "tester",
            factionId = "f-1",
            factionName = "Settlers",
            resources = Resources(food = 20, wood = 20, stone = 10, coal = 0),
            eraScore = 0,
        )
        org.junit.Assert.assertFalse(base.isCoalUnlocked())
        assertTrue(base.copy(eraScore = 3000).isCoalUnlocked()) // Era V Sovereign
        assertTrue(base.copy(unlockedTechs = listOf("steam_workshops")).isCoalUnlocked())
        assertTrue(base.copy(resources = base.resources.copy(coal = 5)).isCoalUnlocked())
        assertTrue(nl.yurick.civ.ui.CURRENT_VERSION_WHATS_NEW.size in 2..4)
        assertTrue(nl.yurick.civ.ui.CURRENT_VERSION_WHATS_NEW.all { it.isNotBlank() })
    }

    @Test
    fun powerPlantBlueprintAndPerksSummary() {
        val spec = StructureBlueprints.specs["power_plant"]
        assertNotNull(spec)
        assertEquals(55, spec!!.cost.wood)
        assertEquals(45, spec.cost.stone)
        assertEquals(2, spec.visionRadius)
        assertEquals(5, spec.buildRadius)
        assertTrue(nl.yurick.civ.ui.blueprintPerksSummary("power_plant").contains("+15⚡"))
        assertTrue(nl.yurick.civ.ui.structureUpgradePerksSummary("power_plant", 2).contains("+35⚡"))
        assertTrue(nl.yurick.civ.ui.structureUpgradePerksSummary("power_plant", 3).contains("+60⚡"))
        assertTrue(nl.yurick.civ.ui.structureUpgradePerksSummary("power_plant", 4).contains("+120⚡"))
    }

    @Test
    fun homeLevels5And6PerksAndHousing() {
        assertEquals(13, nl.yurick.civ.ui.housingPopForStructure("hut", 5))
        assertEquals(18, nl.yurick.civ.ui.housingPopForStructure("hut", 6))
        assertTrue(nl.yurick.civ.ui.homeTierPerksSummary(5).contains("Backpack 800"))
        assertTrue(nl.yurick.civ.ui.homeTierPerksSummary(5).contains("Slot #3"))
        assertTrue(nl.yurick.civ.ui.homeTierPerksSummary(6).contains("Backpack 1,000"))
        assertTrue(nl.yurick.civ.ui.homeTierPerksSummary(6).contains("Slot #4"))
    }
}
