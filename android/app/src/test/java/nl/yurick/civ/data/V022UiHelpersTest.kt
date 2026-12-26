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
}
