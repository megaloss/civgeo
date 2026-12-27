package nl.yurick.civ

import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.jsonObject
import nl.yurick.civ.data.ApiErrorEnvelope
import nl.yurick.civ.data.AuthResponse
import nl.yurick.civ.data.AppVersionDto
import nl.yurick.civ.data.BootstrapResponse
import nl.yurick.civ.data.ChangePasswordRequest
import nl.yurick.civ.data.ClaimFindingResponse
import nl.yurick.civ.data.DepositFoodResponse
import nl.yurick.civ.data.EraProgressDto
import nl.yurick.civ.data.FactionEconomyDto
import nl.yurick.civ.data.HarvestFarmResponse
import nl.yurick.civ.data.HarvestHexResponse
import nl.yurick.civ.data.LocationRecoveryRequest
import nl.yurick.civ.data.LocationResponse
import nl.yurick.civ.data.MarketDetailsResponse
import nl.yurick.civ.data.NPCTradeResponse
import nl.yurick.civ.data.ResetProgressRequest
import nl.yurick.civ.data.Resources
import nl.yurick.civ.data.SlotRelicResponse
import nl.yurick.civ.data.StatusResponse
import nl.yurick.civ.data.StructureBlueprints
import nl.yurick.civ.data.UpgradeHomeResponse
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ApiModelsTest {
    private val json = Json { ignoreUnknownKeys = true }

    @Test
    fun decodesEraProgressAndDerivesItForOlderResponses() {
        val raw = """{"era":2,"name":"Pioneer","era_score":150,"next_era":3,"next_era_name":"Founder","next_threshold":300,"score_to_next":150,"era_start_score":100,"era_end_score":300,"progress_percent":25.0}"""
        val progress = json.decodeFromString<EraProgressDto>(raw)
        assertEquals(2, progress.era)
        assertEquals("Pioneer", progress.name)
        assertEquals(150, progress.scoreToNext)
        assertEquals(25.0, progress.progressPercent, 0.01)

        assertEquals("Settler", EraProgressDto.fromScore(99).name)
        assertEquals(1, EraProgressDto.fromScore(99).scoreToNext)
        assertEquals("Pioneer", EraProgressDto.fromScore(100).name)
        assertEquals(200, EraProgressDto.fromScore(100).scoreToNext)
        assertEquals("Founder", EraProgressDto.fromScore(300).name)
        assertEquals(4, EraProgressDto.fromScore(300).nextEra)
        assertEquals("Governor", EraProgressDto.fromScore(1000).name)
        assertEquals(5, EraProgressDto.fromScore(1000).nextEra)
        assertEquals("Eternal", EraProgressDto.fromScore(10000).name)
        assertEquals(8, EraProgressDto.fromScore(10000).nextEra)
        assertEquals("Starlight", EraProgressDto.fromScore(10000).nextEraName)
        assertEquals("Celestial II", EraProgressDto.fromScore(100000).name)
        assertEquals(12, EraProgressDto.fromScore(100000).nextEra)
    }

    @Test
    fun decodesBootstrapAndLocationAndErrorResponses() {
        val bootRaw = """
            {
              "player": {
                "id": "p-1",
                "username": "yurick",
                "faction_id": "f-1",
                "faction_name": "Pijnacker-Delft Settlers",
                "resources": {"food": 20, "wood": 20, "stone": 10, "science": 0},
                "era_score": 0,
                "home_structure_id": "s-home",
                "home_level": 3
              },
              "in_range_h3": ["8a1968b654c7fff"],
              "discovered_hexes": [{
                "h3_index": "8a1968b654c7fff",
                "visibility": "shrouded",
                "boundary": []
              }],
              "findings": [],
              "structures": [],
              "territory": {"has_home": false, "zones": []},
              "faction_economy": {
                "faction_id": "f-1",
                "faction_name": "Pijnacker-Delft Settlers",
                "population": 12,
                "unique_vision_hexes": 148,
                "granary_food": 124.5,
                "granary_cap": 250,
                "upkeep_per_hour": 1.8,
                "science_per_hour": 1.2,
                "era_per_hour": 3.0,
                "active_players_72h": 2,
                "hours_until_empty": 69.16,
                "in_famine": false
              },
              "available_relics": [{
                "claim_id": "claim-1",
                "finding_id": "f-9",
                "kind": "rare_relic",
                "title": "De Toren van Duikersloot",
                "buff_type": "cycling_cap",
                "buff_name": "Canal Compass",
                "buff_description": "Raises cycling speed ceiling",
                "buff_value": 2.25,
                "claimed_at": "2026-12-18T12:00:00Z"
              }],
              "slotted_relics": [{
                "slot_index": 1,
                "claim_id": "claim-0",
                "relic_kind": "ancient_ruin",
                "relic_title": "Christ the King",
                "buff_type": "science_bonus",
                "buff_name": "Scholar's Astrolabe",
                "buff_description": "+1 Science",
                "buff_value": 1.0,
                "slotted_at": "2026-12-18T12:00:00Z",
                "can_swap_at": "2026-12-19T12:00:00Z"
              }],
              "home_tier": {
                "level": 3,
                "title": "Lodge",
                "build_radius": 12,
                "relic_slots": 1,
                "next_level": 4,
                "next_title": "Citadel",
                "next_science_cost": 150,
                "next_relic_count": 3,
                "next_min_rare_relics": 1
              },
              "latest_seq": 7
            }
        """.trimIndent()

        val boot = json.decodeFromString<BootstrapResponse>(bootRaw)
        assertEquals("s-home", boot.player.homeStructureId)
        assertEquals(listOf("8a1968b654c7fff"), boot.inRangeH3)
        assertEquals("shrouded", boot.discoveredHexes.first().visibility)
        assertFalse(boot.discoveredHexes.first().inTerritory)
        assertFalse(boot.discoveredHexes.first().isFrontier)
        assertEquals(null, boot.discoveredHexes.first().baseYields)
        assertEquals(null, boot.discoveredHexes.first().resourceNode)
        assertEquals(null, boot.discoveredHexes.first().nextHarvestAt)
        assertFalse(boot.discoveredHexes.first().isHarvestable)
        assertFalse(boot.discoveredHexes.first().isHarvestOnCooldown(1_797_100_000_000L))
        assertEquals(null, boot.discoveredHexes.first().center)
        assertEquals("", boot.discoveredHexes.first().terrainType)
        assertEquals(null, boot.discoveredHexes.first().terrainColor)
        assertEquals(3, boot.player.homeLevel)
        assertEquals(1, boot.availableRelics.size)
        assertEquals("Canal Compass", boot.availableRelics.first().buffName)
        assertEquals(1, boot.slottedRelics.size)
        assertEquals("Lodge", boot.homeTier?.title)
        assertEquals(12, boot.factionEconomy?.population)
        assertEquals(250, boot.factionEconomy?.granaryCap)
        assertEquals(false, boot.factionEconomy?.inFamine)
        assertEquals(7L, boot.latestSeq)

        val locRaw = """
            {
              "player": {
                "id": "p-1",
                "username": "yurick",
                "faction_id": "f-1",
                "faction_name": "Pijnacker-Delft Settlers",
                "resources": {"food": 20, "wood": 20, "stone": 10, "science": 14},
                "era_score": 35,
                "walked_meters": 525.5,
                "last_h3": "8a1968b654c7fff"
              },
              "current_h3": "8a1968b654c7fff",
              "newly_discovered_h3": ["8a1968b654c7fff"],
              "distance_gained_m": 42.5,
              "milestones_unlocked": ["supply_cart_500m"],
              "movement_accepted": true,
              "hexes": [],
              "findings": [],
              "structures": [],
              "nearby_players": [],
              "events": [],
              "latest_seq": 14
            }
        """.trimIndent()
        val loc = json.decodeFromString<LocationResponse>(locRaw)
        assertEquals(35, loc.player.eraScore)
        assertEquals(525.5, loc.player.walkedMeters, 0.01)
        assertEquals(listOf("supply_cart_500m"), loc.milestonesUnlocked)
        assertTrue(loc.movementAccepted)
        assertEquals(14L, loc.latestSeq)

        val harvestRaw = """
            {
              "h3_index": "8a1968b654c7fff",
              "terrain_type": "water",
              "resource_node": "food_fish",
              "yields": {"food": 7, "wood": 0, "stone": 0, "science": 0},
              "era_score_gained": 3,
              "outcome_title": "Big Dutch Pike",
              "outcome_message": "Great catch! Reeled in a hefty Dutch pike! (+7 Food, +3 Era)",
              "next_harvest_at": "2026-12-12T23:55:00Z",
              "player": {
                "id": "p-1",
                "username": "yurick",
                "faction_id": "f-1",
                "faction_name": "Pijnacker-Delft Settlers",
                "resources": {"food": 27, "wood": 20, "stone": 10, "science": 14},
                "era_score": 40,
                "walked_meters": 525.5
              }
            }
        """.trimIndent()
        val harvest = json.decodeFromString<HarvestHexResponse>(harvestRaw)
        assertEquals("water", harvest.terrainType)
        assertEquals("food_fish", harvest.resourceNode)
        assertEquals("Big Dutch Pike", harvest.outcomeTitle)
        assertEquals(7, harvest.yields.food)

        val errRaw = """{"error":{"code":"already_claimed","message":"this finding has already been claimed"}}"""
        val err = json.decodeFromString<ApiErrorEnvelope>(errRaw)
        assertEquals("already_claimed", err.error.code)
    }

    @Test
    fun clampToRemainingCapsContributionToNeededAmounts() {
        val inventory = Resources(food = 20, wood = 25, stone = 15, science = 5)
        val cost = Resources(wood = 30, stone = 15)
        val progress = Resources(wood = 20, stone = 5)

        val clamped = inventory.clampToRemaining(cost, progress)
        assertEquals(Resources(food = 0, wood = 10, stone = 10, science = 0), clamped)
    }

    @Test
    fun encodesAndDecodesAccountRequestsAndStatusResponse() {
        val cpJson = json.encodeToString(ChangePasswordRequest("oldpass", "newpass123"))
        val cpDecoded = json.decodeFromString<ChangePasswordRequest>(cpJson)
        assertEquals("oldpass", cpDecoded.currentPassword)
        assertEquals("newpass123", cpDecoded.newPassword)

        val recoveryJson = json.encodeToString(LocationRecoveryRequest("oldpass"))
        assertEquals("""{"current_password":"oldpass"}""", recoveryJson)
        assertEquals("oldpass", json.decodeFromString<LocationRecoveryRequest>(recoveryJson).currentPassword)

        val rpJson = json.encodeToString(ResetProgressRequest(resetStructures = false))
        val rpDecoded = json.decodeFromString<ResetProgressRequest>(rpJson)
        assertEquals(false, rpDecoded.resetStructures)

        val status = json.decodeFromString<StatusResponse>("""{"status":"password_updated"}""")
        assertEquals("password_updated", status.status)

        val rotated = json.decodeFromString<AuthResponse>(
            """{"token":"replacement-jwt","player":{"id":"p-1","username":"yurick","faction_id":"f-1","faction_name":"Settlers","resources":{"food":20,"wood":20,"stone":10,"science":0},"era_score":0}}""",
        )
        assertEquals("replacement-jwt", rotated.token)
        assertEquals("yurick", rotated.player.username)

        val farmHarvestRaw = """
            {
              "structure": {
                "id": "st-farm",
                "h3_index": "8a1968b654c7fff",
                "faction_id": "f-1",
                "builder_id": "p-1",
                "kind": "farm",
                "status": "active",
                "cost": {"food": 0, "wood": 45, "stone": 25, "science": 0},
                "progress": {"food": 0, "wood": 45, "stone": 25, "science": 0},
                "vision_radius": 1,
                "build_radius": 4,
                "connected": true,
                "in_territory": true,
                "stored_food": 0.4,
                "food_cap": 120,
                "food_per_hour": 2.0,
                "steward_id": "p-1",
                "steward_username": "yurick",
                "steward_score": 70.0,
                "created_at": "2026-12-15T10:00:00Z"
              },
              "food_harvested": 58,
              "steward_bonus_applied": true,
              "player": {
                "id": "p-1",
                "username": "yurick",
                "faction_id": "f-1",
                "faction_name": "Pijnacker-Delft Settlers",
                "resources": {"food": 78, "wood": 20, "stone": 10, "science": 0},
                "era_score": 50
              }
            }
        """.trimIndent()
        val farmHarvest = json.decodeFromString<HarvestFarmResponse>(farmHarvestRaw)
        assertEquals(58, farmHarvest.foodHarvested)
        assertTrue(farmHarvest.stewardBonusApplied)
        assertEquals("yurick", farmHarvest.structure.stewardUsername)
        assertEquals(120, farmHarvest.structure.foodCap)

        val depRaw = """
            {
              "structure_id": "st-farm",
              "food_deposited": 25,
              "era_score_gained": 5,
              "faction_economy": {
                "faction_id": "f-1",
                "faction_name": "Pijnacker-Delft Settlers",
                "population": 12,
                "unique_vision_hexes": 148,
                "granary_food": 149.5,
                "granary_cap": 250,
                "upkeep_per_hour": 1.8,
                "science_per_hour": 1.2,
                "era_per_hour": 3.0,
                "in_famine": false
              },
              "player": {
                "id": "p-1",
                "username": "yurick",
                "faction_id": "f-1",
                "faction_name": "Pijnacker-Delft Settlers",
                "resources": {"food": 43, "wood": 20, "stone": 10, "science": 0},
                "era_score": 55
              }
            }
        """.trimIndent()
        val dep = json.decodeFromString<DepositFoodResponse>(depRaw)
        assertEquals(25, dep.foodDeposited)
        assertEquals(5, dep.eraScoreGained)
        assertEquals(149.5, dep.factionEconomy.granaryFood, 0.01)

        val ver = json.decodeFromString<AppVersionDto>(
            """{"version_code":2,"version_name":"0.2.0","download_url":"/download/civgeo.apk","apk_size_bytes":61939094,"updated_at":"2026-12-15T17:09:40Z"}""",
        )
        assertEquals(2, ver.versionCode)
        assertEquals("0.2.0", ver.versionName)
        assertTrue(ver.isNewerThan(1))
        assertFalse(ver.isNewerThan(2))
        assertEquals("https://civ.example.com/download/civgeo.apk", ver.resolveDownloadUrl("https://civ.example.com/"))
        val absVer = ver.copy(downloadUrl = "https://cdn.example.com/civgeo.apk")
        assertEquals("https://cdn.example.com/civgeo.apk", absVer.resolveDownloadUrl("https://civ.example.com"))

        val upg = json.decodeFromString<UpgradeHomeResponse>(
            """{"home_structure":{"id":"s-home","h3_index":"8a1968b654c7fff","faction_id":"f-1","builder_id":"p-1","kind":"hut","status":"active","cost":{"food":0,"wood":15,"stone":5,"science":0},"progress":{"food":0,"wood":15,"stone":5,"science":0},"vision_radius":5,"build_radius":12,"level":3,"created_at":"2026-12-12T17:00:00Z"},"home_tier":{"level":3,"title":"Lodge","build_radius":12,"relic_slots":1},"era_score_gained":25,"available_relics":[],"player":{"id":"p-1","username":"yurick","faction_id":"f-1","faction_name":"Settlers","resources":{"food":20,"wood":5,"stone":5,"science":10},"era_score":50,"home_level":3}}""",
        )
        assertEquals(3, upg.homeTier.level)
        assertEquals(25, upg.eraScoreGained)

        val slotted = json.decodeFromString<SlotRelicResponse>(
            """{"slotted_relics":[{"slot_index":1,"claim_id":"c-1","relic_kind":"rare_relic","relic_title":"Toren","buff_type":"fog_radius","buff_name":"Bronze Spyglass","buff_description":"k=2 fog","buff_value":2.0,"slotted_at":"2026-12-26T04:30:00Z","expires_at":"2026-12-26T05:00:00Z","can_swap_at":"2026-12-26T05:00:00Z"}],"available_relics":[],"player":{"id":"p-1","username":"yurick","faction_id":"f-1","faction_name":"Settlers","resources":{"food":20,"wood":5,"stone":5,"science":10},"era_score":50,"home_level":3}}""",
        )
        assertEquals(1, slotted.slottedRelics.size)
        assertEquals(1, slotted.slottedRelics.first().slotIndex)
        val nowMs = java.time.Instant.parse("2026-12-26T04:30:00Z").toEpochMilli()
        assertEquals(30L, slotted.slottedRelics.first().remainingExpiryMinutes(nowMs))
        assertEquals(30L, slotted.slottedRelics.first().remainingSwapCooldownMinutes(nowMs))
        val afterMs = java.time.Instant.parse("2026-12-26T05:05:00Z").toEpochMilli()
        assertEquals(0L, slotted.slottedRelics.first().remainingExpiryMinutes(afterMs))
        assertEquals(0L, slotted.slottedRelics.first().remainingSwapCooldownMinutes(afterMs))

        val beaconPlayer = slotted.player.copy(beaconBuffExpiresAt = "2026-12-26T04:50:00Z")
        assertEquals(20L, beaconPlayer.remainingBeaconMinutes(nowMs))
        assertEquals(0L, beaconPlayer.remainingBeaconMinutes(afterMs))
        assertEquals(0L, slotted.player.remainingBeaconMinutes(nowMs))

        assertTrue(dep.factionEconomy.granaryFood < dep.factionEconomy.granaryCap)
        assertFalse(dep.factionEconomy.isOverCap)
        val overCapEcon = FactionEconomyDto(
            factionId = "f-1",
            factionName = "Settlers",
            population = 4,
            uniqueVisionHexes = 48,
            granaryFood = 306.0,
            granaryCap = 100,
            upkeepPerHour = 0.6,
            sciencePerHour = 0.4,
            eraPerHour = 1.0,
        )
        assertTrue(overCapEcon.isOverCap)
        assertEquals("100/100 (+206)", overCapEcon.formatGranaryCompact())
        assertEquals("85/100F", overCapEcon.copy(granaryFood = 85.4).formatGranaryCompact())
        assertEquals("100/100F", overCapEcon.copy(granaryFood = 100.0).formatGranaryCompact())

        val claimRaw = """
            {
              "finding_id": "f-99",
              "kind": "rare_relic",
              "title": "Koningshof",
              "sprite_key": "relic_copper_kettle",
              "relic_title": "Copper Kettle of Koningshof",
              "landmark_name": "Koningshof",
              "reward": {"food": 5, "wood": 5, "stone": 15, "science": 20},
              "era_score_gained": 10,
              "player": {
                "id": "p-1",
                "username": "yurick",
                "faction_id": "f-1",
                "faction_name": "Settlers",
                "resources": {"food": 25, "wood": 25, "stone": 25, "science": 20},
                "era_score": 60
              }
            }
        """.trimIndent()
        val claimResp = json.decodeFromString<ClaimFindingResponse>(claimRaw)
        assertEquals("rare_relic", claimResp.kind)
        assertEquals("relic_copper_kettle", claimResp.spriteKey)
        assertEquals("Copper Kettle of Koningshof", claimResp.relicTitle)
        assertEquals("Koningshof", claimResp.landmarkName)

        val bootWithRelicsRaw = """
            {
              "player": {
                "id": "p-1",
                "username": "yurick",
                "faction_id": "f-1",
                "faction_name": "Settlers",
                "resources": {"food": 20, "wood": 20, "stone": 10, "science": 0},
                "era_score": 10
              },
              "discovered_hexes": [],
              "findings": [],
              "claimed_rare_relics": [{
                "id": "f-99",
                "h3_index": "8a1968b654c7fff",
                "sprite_key": "relic_copper_kettle",
                "relic_title": "Copper Kettle of Koningshof",
                "landmark_name": "Koningshof",
                "claimed_by_username": "yurick",
                "claimed_at": "2026-12-19T12:00:00Z",
                "lat": 52.012,
                "lon": 4.360
              }],
              "structures": [],
              "collected_relics": [{
                "finding_claim_id": "fc-1",
                "finding_id": "f-99",
                "sprite_key": "relic_copper_kettle",
                "relic_title": "Copper Kettle of Koningshof",
                "landmark_name": "Koningshof",
                "kind": "rare_relic",
                "claimed_at": "2026-12-19T12:00:00Z",
                "consumed_for": null
              }],
              "latest_seq": 1
            }
        """.trimIndent()
        val bootWithRelics = json.decodeFromString<BootstrapResponse>(bootWithRelicsRaw)
        assertEquals(1, bootWithRelics.collectedRelics.size)
        assertEquals("relic_copper_kettle", bootWithRelics.collectedRelics.first().spriteKey)
        assertEquals(1, bootWithRelics.claimedRareRelics.size)
        assertEquals("yurick", bootWithRelics.claimedRareRelics.first().claimedByUsername)
    }

    @Test
    fun decodesMarketCoinsAndBlueprints() {
        val marketSpec = StructureBlueprints.specs.getValue("market")
        assertEquals(50, marketSpec.cost.wood)
        assertEquals(40, marketSpec.cost.stone)
        assertEquals(50, marketSpec.coinCost)
        assertEquals(2, marketSpec.visionRadius)
        assertEquals(4, marketSpec.buildRadius)

        val marketRaw = """
            {
              "structure_id": "m-1",
              "steward_username": "yurick",
              "is_steward": true,
              "tax_coins_pending": 12,
              "market_tax_pct": 0.10,
              "listing_ttl_hours": 72,
              "npc_sell_rate": 8,
              "npc_buy_rate": 15,
              "npc_daily_till_cap": 60,
              "npc_till_remaining": 44,
              "listings": [{
                "id": 7,
                "structure_id": "m-1",
                "seller_id": "p-2",
                "seller_username": "alice",
                "resource": "wood",
                "qty": 20,
                "price_coins": 25,
                "status": "active",
                "is_mine": false,
                "expires_at": "2099-01-01T00:00:00Z",
                "created_at": "2026-12-20T10:00:00Z"
              }]
            }
        """.trimIndent()
        val market = json.decodeFromString<MarketDetailsResponse>(marketRaw)
        assertTrue(market.isSteward)
        assertEquals(12, market.taxCoinsPending)
        assertEquals(44, market.npcTillRemaining)
        assertEquals(1, market.listings.size)
        assertEquals("wood", market.listings[0].resource)
        assertEquals(25, market.listings[0].priceCoins)
        assertTrue(market.listings[0].remainingHours() > 0L)

        val npcRaw = """
            {
              "resource": "stone",
              "units_traded": 0,
              "coins_delta": 0,
              "till_remaining": 0,
              "message": "The merchant's till is empty—more carts arrive at dawn",
              "player": {
                "id": "p-1",
                "username": "yurick",
                "faction_id": "f-1",
                "faction_name": "Settlers",
                "resources": {"food": 20, "wood": 20, "stone": 10, "science": 0},
                "coins": 140,
                "era_score": 10
              }
            }
        """.trimIndent()
        val npc = json.decodeFromString<NPCTradeResponse>(npcRaw)
        assertEquals(0, npc.unitsTraded)
        assertEquals(140, npc.player.coins)
        assertEquals("The merchant's till is empty—more carts arrive at dawn", npc.message)

        val depositRaw = """
            {
              "structure_id": "s-1",
              "food_deposited": 20,
              "era_score_gained": 4,
              "coins_gained": 0,
              "coin_taper_exhausted": true,
              "faction_economy": {
                "faction_id": "f-1",
                "faction_name": "Settlers",
                "population": 5,
                "unique_vision_hexes": 60,
                "granary_food": 50.0,
                "granary_cap": 100,
                "upkeep_per_hour": 0.75,
                "science_per_hour": 0.5,
                "era_per_hour": 1.25
              },
              "player": {
                "id": "p-1",
                "username": "yurick",
                "faction_id": "f-1",
                "faction_name": "Settlers",
                "resources": {"food": 0, "wood": 20, "stone": 10, "science": 0},
                "coins": 109,
                "era_score": 14
              }
            }
        """.trimIndent()
        val dep = json.decodeFromString<DepositFoodResponse>(depositRaw)
        assertEquals(0, dep.coinsGained)
        assertTrue(dep.coinTaperExhausted)
        assertEquals(109, dep.player.coins)
    }

    @Test
    fun decodesStructureLifecycleAndHomePlaceFields() {
        val bootRaw = """
            {
              "player": {
                "id": "p-1",
                "username": "yurick",
                "faction_id": "f-1",
                "faction_name": "Settlers",
                "resources": {"food": 20, "wood": 20, "stone": 10, "science": 0},
                "coins": 100,
                "era_score": 0
              },
              "in_range_h3": ["h-1"],
              "home_place_h3": ["h-1", "h-2", "h-3"],
              "discovered_hexes": [],
              "findings": [],
              "structures": [{
                "id": "s-sale",
                "h3_index": "h-2",
                "faction_id": "f-1",
                "builder_id": "p-2",
                "kind": "market",
                "status": "active",
                "cost": {"food": 0, "wood": 50, "stone": 40, "science": 0},
                "progress": {"food": 0, "wood": 50, "stone": 40, "science": 0},
                "vision_radius": 2,
                "build_radius": 0,
                "is_for_sale": true,
                "sale_price_coins": 25,
                "sale_resources": {"food": 0, "wood": 25, "stone": 20, "science": 0},
                "sole_funded": true,
                "created_at": "2026-12-20T12:00:00Z"
              }],
              "territory": {"has_home": false, "zones": []},
              "latest_seq": 1
            }
        """.trimIndent()
        val boot = json.decodeFromString<BootstrapResponse>(bootRaw)
        assertEquals(listOf("h-1", "h-2", "h-3"), boot.homePlaceH3)
        val st = boot.structures.first()
        assertTrue(st.isForSale)
        assertTrue(st.soleFunded)
        assertEquals(25, st.salePriceCoins)
        assertEquals(Resources(wood = 25, stone = 20), st.saleResources)

        val locRaw = """
            {
              "player": {
                "id": "p-1",
                "username": "yurick",
                "faction_id": "f-1",
                "faction_name": "Settlers",
                "resources": {"food": 20, "wood": 20, "stone": 10, "science": 0},
                "coins": 100,
                "era_score": 0
              },
              "current_h3": "h-1",
              "in_range_h3": ["h-1"],
              "home_place_h3": ["h-1", "h-2"],
              "newly_discovered_h3": [],
              "hexes": [],
              "findings": [],
              "structures": [],
              "nearby_players": [],
              "events": [],
              "latest_seq": 2
            }
        """.trimIndent()
        val loc = json.decodeFromString<LocationResponse>(locRaw)
        assertEquals(listOf("h-1", "h-2"), loc.homePlaceH3)
    }

    @Test
    fun decodesSocialHubAndWanderingSpawns() {
        val hubRaw = """
            {
              "streak": {"days": 3, "bonus_pct": 20, "active_today": true, "grace_used_week": false, "last_active_day": "2026-12-25"},
              "contracts": [{
                "id": "c-1",
                "slot": 1,
                "kind": "walk_meters",
                "title": "Walk 1,000m Outdoors",
                "target": 1000,
                "progress": 1000,
                "reward_resources": {"wood": 5},
                "reward_coins": 10,
                "reward_era": 5,
                "completed": true,
                "claimed": false
              }],
              "weekly_project": {
                "id": "wp-1",
                "week_key": "2026-W52",
                "title": "Canal Lock Restoration",
                "description": "Reinforce the sluices",
                "target_wood": 200,
                "target_stone": 120,
                "target_food": 150,
                "target_walk_m": 10000,
                "progress_wood": 40,
                "harvest_buff_active": true
              },
              "chronicle": [{"seq": 9, "event_type": "WanderingClaimed", "summary": "alice met Stranded Merchant Cart"}],
              "leaderboards": {
                "era_score": [{"rank": 1, "player_id": "p-1", "username": "alice", "value": 120.0, "is_me": true}]
              }
            }
        """.trimIndent()
        val hub = json.decodeFromString<nl.yurick.civ.data.SocialHubResponse>(hubRaw)
        assertEquals(3, hub.streak.days)
        assertEquals(20, hub.streak.bonusPct)
        assertTrue(hub.contracts.first().completed)
        assertTrue(hub.weeklyProject.harvestBuffActive)
        assertEquals("alice met Stranded Merchant Cart", hub.chronicle.first().summary)
        assertEquals("alice", hub.leaderboards.eraScore.first().username)
    }

    @Test
    fun decodesTrailAndPolderStorm() {
        val trailRaw = """
            {
              "id": "t-1",
              "status": "active",
              "current_step": 1,
              "waypoints": [
                {"step": 1, "h3_index": "h1", "label": "Northlight Beacon", "lat": 52.016, "lon": 4.383, "visited_at": "2026-12-25T00:00:00Z"},
                {"step": 2, "h3_index": "h2", "label": "Polder Cairn", "lat": 52.019, "lon": 4.387},
                {"step": 3, "h3_index": "h3", "label": "Wayfarer's Post", "lat": 52.015, "lon": 4.391}
              ],
              "reward_coins": 20,
              "reward_science": 12,
              "reward_era": 20
            }
        """.trimIndent()
        val trail = json.decodeFromString<nl.yurick.civ.data.ExpeditionTrailDto>(trailRaw)
        assertEquals(3, trail.waypoints.size)
        assertEquals(1, trail.currentStep)

        val stormRaw = """
            {
              "id": "st-1",
              "structure_id": "s-1",
              "h3_index": "h1",
              "title": "Polder Storm at Farm",
              "reward_coins": 20,
              "reward_era": 15,
              "steward_bonus_food": 15
            }
        """.trimIndent()
        val storm = json.decodeFromString<nl.yurick.civ.data.PolderStormDto>(stormRaw)
        assertEquals("Polder Storm at Farm", storm.title)
        assertEquals(15, storm.stewardBonusFood)
    }
}
