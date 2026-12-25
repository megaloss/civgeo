package nl.yurick.civ.data

import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.time.Instant

class V021UiHelpersTest {
    private val json = Json { ignoreUnknownKeys = true }

    private fun sampleWorkshop(
        hoursAgo: Long,
        builderId: String = "owner-1",
        myShareScore: Double = 0.0,
        mySharePercent: Double = 0.0,
        contributors: List<StructureShareDto> = emptyList(),
    ): StructureDto {
        val ts = Instant.parse("2026-12-25T12:00:00Z").minusSeconds(hoursAgo * 3600).toString()
        return StructureDto(
            id = "ws-1",
            h3Index = "8a1969a2c4fffff",
            factionId = "f-1",
            builderId = builderId,
            kind = "workshop",
            status = "active",
            cost = Resources(wood = 40, stone = 20),
            progress = Resources(wood = 40, stone = 20),
            visionRadius = 1,
            buildRadius = 4,
            level = 1,
            lastProducedAt = ts,
            myShareScore = myShareScore,
            mySharePercent = mySharePercent,
            contributors = contributors,
            createdAt = ts,
        )
    }

    @Test
    fun backpackCapAndFormattingMatchHomeLevel() {
        assertEquals(250, backpackCapForHomeLevel(0))
        assertEquals(250, backpackCapForHomeLevel(1))
        assertEquals(350, backpackCapForHomeLevel(2))
        assertEquals(450, backpackCapForHomeLevel(3))
        assertEquals(600, backpackCapForHomeLevel(4))

        val p = PlayerProfile(
            id = "p-1",
            username = "yurick",
            factionId = "f-1",
            factionName = "Settlers",
            resources = Resources(food = 100, wood = 80, stone = 20, science = 999),
            eraScore = 10,
            homeLevel = 2,
            backpackUsed = 200,
            backpackCap = 350,
            autopilotEnabled = true,
        )
        assertEquals("200/350", p.formatBackpackCompact())
        assertEquals(200, p.resources.physicalTotal())
    }

    @Test
    fun passiveOutputPreviewComputesSoleOwnerCoOwnerAndNonOwnerRules() {
        val nowMs = Instant.parse("2026-12-25T12:00:00Z").toEpochMilli()

        // Sole owner at 20h gets 100%.
        val sole = sampleWorkshop(
            hoursAgo = 20,
            builderId = "owner-1",
            myShareScore = 60.0,
            mySharePercent = 100.0,
            contributors = listOf(StructureShareDto("owner-1", "owner", wood = 40, stone = 20, maintenanceScore = 60.0, sharePercent = 100.0)),
        ).estimatePassiveOutput(nowMs, viewerPlayerId = "owner-1")
        assertTrue(sole.isSoleOwner)
        assertTrue(sole.canCollectNow)
        assertEquals(30, sole.resources.wood)
        assertEquals(20, sole.resources.stone)
        assertEquals(30, sole.myPayout.wood)
        assertEquals(20, sole.myPayout.stone)
        assertEquals(27, sole.fillPercent)

        // Co-owner (40% share) at 40h gets 25% courier + 40% of 75% owner pool.
        val co = sampleWorkshop(
            hoursAgo = 40,
            builderId = "owner-1",
            myShareScore = 40.0,
            mySharePercent = 40.0,
            contributors = listOf(
                StructureShareDto("owner-1", "owner", wood = 60, maintenanceScore = 60.0, sharePercent = 60.0),
                StructureShareDto("co-1", "co", wood = 40, maintenanceScore = 40.0, sharePercent = 40.0),
            ),
        ).estimatePassiveOutput(nowMs, viewerPlayerId = "co-1")
        assertFalse(co.isSoleOwner)
        assertTrue(co.isOwner)
        assertTrue(co.canCollectNow)
        assertEquals(60, co.resources.wood)
        assertEquals(15 + 18, co.myPayout.wood) // floor(60*0.25)=15 + floor(45*0.40)=18

        // Non-owner at 20h (< 36h) is locked.
        val nonOwnerLocked = sampleWorkshop(hoursAgo = 20, builderId = "owner-1")
            .estimatePassiveOutput(nowMs, viewerPlayerId = "stranger")
        assertFalse(nonOwnerLocked.isOwner)
        assertFalse(nonOwnerLocked.courierUnlocked)
        assertFalse(nonOwnerLocked.canCollectNow)
        assertFalse(sampleWorkshop(hoursAgo = 20, builderId = "owner-1").hasCollectibleOutput(nowMs, "stranger"))

        // Non-owner at 36h (50% full) unlocks 25% courier fee.
        val nonOwnerReady = sampleWorkshop(hoursAgo = 36, builderId = "owner-1")
            .estimatePassiveOutput(nowMs, viewerPlayerId = "stranger")
        assertTrue(nonOwnerReady.courierUnlocked)
        assertTrue(nonOwnerReady.canCollectNow)
        assertEquals(50, nonOwnerReady.fillPercent)
        assertEquals(54, nonOwnerReady.resources.wood)
        assertEquals(13, nonOwnerReady.myPayout.wood)
        assertEquals(9, nonOwnerReady.myPayout.stone)
        assertTrue(sampleWorkshop(hoursAgo = 36, builderId = "owner-1").hasCollectibleOutput(nowMs, "stranger"))
    }

    @Test
    fun warehouseDtoFieldsDeserializeCleanly() {
        val raw = """
            {
              "id": "wh-1",
              "h3_index": "8a1969a2c4fffff",
              "faction_id": "f-1",
              "builder_id": "p-1",
              "kind": "warehouse",
              "status": "active",
              "cost": {"wood": 40, "stone": 25},
              "progress": {"wood": 40, "stone": 25},
              "vision_radius": 1,
              "build_radius": 4,
              "level": 1,
              "warehouse_cap": 600,
              "my_stored_resources": {"food": 50, "wood": 120, "stone": 30},
              "my_stored_total": 200,
              "has_stored_items": true,
              "created_at": "2026-12-25T10:00:00Z"
            }
        """.trimIndent()
        val dto = json.decodeFromString<StructureDto>(raw)
        assertEquals("warehouse", dto.kind)
        assertEquals(600, dto.warehouseCap)
        assertEquals(200, dto.myStoredTotal)
        assertEquals(120, dto.myStoredResources?.wood)
        assertTrue(dto.hasStoredItems)
    }
}
