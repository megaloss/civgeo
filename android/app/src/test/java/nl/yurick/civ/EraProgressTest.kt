package nl.yurick.civ

import kotlinx.serialization.json.Json
import nl.yurick.civ.data.EraProgressDto
import nl.yurick.civ.data.PlayerProfile
import nl.yurick.civ.data.Resources
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class EraProgressTest {
    private val json = Json { ignoreUnknownKeys = true }

    @Test
    fun founderOmitsNextEraFieldsAndDefaultsThem() {
        val progress = json.decodeFromString<EraProgressDto>(
            """{"era":3,"name":"Founder","era_score":300,"era_start_score":300,"progress_percent":100.0,"claimed_reward_eras":[2,3]}""",
        )

        assertEquals(0, progress.nextEra)
        assertEquals("", progress.nextEraName)
        assertEquals(0, progress.nextThreshold)
        assertEquals(0, progress.scoreToNext)
        assertEquals(0, progress.eraEndScore)
        assertEquals(listOf(2, 3), progress.claimedRewardEras)
    }

    @Test
    fun realPlayerProfileFallsBackToScoreForOlderServer() {
        val profile = json.decodeFromString<PlayerProfile>(
            """{"id":"p-1","username":"settler","faction_id":"f-1","faction_name":"Settlers","resources":{"food":20,"wood":20,"stone":10,"science":0},"era_score":150}""",
        )

        assertNull(profile.eraProgress)
        val derived = profile.eraProgressOrDerived()
        assertEquals(2, derived.era)
        assertEquals("Pioneer", derived.name)
        assertEquals(150, derived.scoreToNext)
        assertTrue(derived.claimedRewardEras.isEmpty())
    }

    @Test
    fun resetProfileRetainsClaimsWhileReturningToSettler() {
        val progress = json.decodeFromString<EraProgressDto>(
            """{"era":1,"name":"Settler","era_score":0,"next_era":2,"next_era_name":"Pioneer","next_threshold":100,"score_to_next":100,"era_start_score":0,"era_end_score":100,"progress_percent":0.0,"claimed_reward_eras":[2,3]}""",
        )
        val profile = PlayerProfile(
            id = "p-1",
            username = "settler",
            factionId = "f-1",
            factionName = "Settlers",
            resources = Resources(food = 20, wood = 20, stone = 10),
            eraScore = 0,
            eraProgress = progress,
        )

        val hud = profile.eraProgressOrDerived()
        assertEquals(1, hud.era)
        assertEquals(2, hud.nextEra)
        assertTrue(hud.hasClaimedReward(2))
        assertTrue(hud.hasClaimedReward(3))
        assertFalse(hud.hasClaimedReward(1))
        assertEquals(
            "Pioneer reward already claimed — permanent one-time reward",
            hud.nextEraRewardText(),
        )
    }

    @Test
    fun unclaimedAndClaimedRewardsAreDistinguishable() {
        val unclaimed = EraProgressDto.fromScore(0)
        assertFalse(unclaimed.hasClaimedReward(unclaimed.nextEra))

        assertEquals(
            "Pioneer reward: +10 Science, +10 Wood, +10 Stone (one time)",
            unclaimed.nextEraRewardText(),
        )

        val claimed = unclaimed.copy(claimedRewardEras = listOf(2))
        assertTrue(claimed.hasClaimedReward(claimed.nextEra))
        assertEquals(
            "Pioneer reward already claimed — permanent one-time reward",
            claimed.nextEraRewardText(),
        )
        assertEquals(
            "Governor reward: +50 Science, +30 Coins (one time)",
            EraProgressDto.fromScore(300).nextEraRewardText(),
        )
        assertEquals(
            "Starlight reward: +350 Science, +180 Coins (one time)",
            EraProgressDto.fromScore(10000).nextEraRewardText(),
        )
        assertEquals(
            "Celestial II reward: +250 Science, +150 Coins (one time)",
            EraProgressDto.fromScore(75000).nextEraRewardText(),
        )
    }
}
