# HTTP API Reference

Base URL (example): `https://civ.example.com`  
Base URL (local): `http://localhost:8080`

All authenticated endpoints require `Authorization: Bearer <JWT>`.  
Errors return a uniform JSON envelope:

```json
{
  "error": {
    "code": "already_claimed",
    "message": "this finding has already been claimed"
  }
}
```

---

## Endpoints

### `GET /` & `GET /assets/{file}`
Public Minish Cap / "Acrylic on Primed Canvas" web landing page served by `civ-api` with a direct `/download/civgeo.apk` button, dynamic version metadata from `output-metadata.json`, embedded release notes (`web/releases.json`), and Android install guide.
* **`GET /`**: Returns `text/html; charset=utf-8` (`Cache-Control: no-cache`).
* **`GET /assets/{file}`**: Serves embedded PNG game sprites from `internal/httpapi/web/assets/` (`image/png`, `Cache-Control: public, max-age=86400`).

---

### `GET /healthz`
Public health check that pings PostgreSQL.
* **200 OK**: `{"status":"ok"}`
* **503 Service Unavailable**: `db_unavailable`

---

### `GET /download/civgeo.apk`
Public endpoint that streams the built Android APK (`application/vnd.android.package-archive`, `Content-Disposition: attachment; filename="civgeo.apk"`, `Cache-Control: no-store`) when `APK_FILE_PATH` is configured and present.
* **200 OK**: Binary APK download
* **404 Not Found**: `apk_not_available`

---

### `GET /api/v1/app/version`
Public endpoint (`Cache-Control: no-store`) reading `output-metadata.json` alongside `APK_FILE_PATH` so the Android app can check for newer builds on startup.
* **200 OK**:
  ```json
  {
    "version_code": 2,
    "version_name": "0.2.0",
    "download_url": "/download/civgeo.apk",
    "apk_size_bytes": 61939094,
    "updated_at": "2026-12-15T17:09:40Z"
  }
  ```
* **404 Not Found**: `apk_not_available`

---

### `GET /tiles/{z}/{x}/{y}.png` & `GET /tiles/places.geojson`
Public self-hosted Minish Cap overworld raster tile and place-label endpoints served from `TILES_DIR`.
* **`GET /tiles/{z}/{x}/{y}.png`**: Streams pre-rendered `256×256` Minish Cap PNG tiles (`z=11..17`), falling back cleanly to `fallback.png` (seamless grass tile) outside rendered bounds (`image/png`, `Cache-Control: public, max-age=86400`). Returns `400 invalid_tile_coords` for malformed or out-of-range XYZ indices.
* **`GET /tiles/places.geojson`**: Streams the extracted town/neighborhood `FeatureCollection` (`application/geo+json`, `Cache-Control: public, max-age=3600`).

---

### `POST /api/v1/auth/register`
Registers a new player in the default `'settlers'` co-op faction and returns a 7-day HS256 JWT.
* **Request**:
  ```json
  {"username": "alice", "password": "password123"}
  ```
  * `username`: 3–32 chars (`[a-zA-Z0-9_-]`)
  * `password`: minimum 6 chars
* **201 Created**: `{"token": "...", "player": PlayerProfile}`
* **Errors**: `400 invalid_username | invalid_password`, `409 username_taken`

---

### `POST /api/v1/auth/login`
Authenticates an existing player.
* **Request**: `{"username": "alice", "password": "password123"}`
* **200 OK**: `{"token": "...", "player": PlayerProfile}`
* **Errors**: `400 missing_credentials`, `401 invalid_credentials`

---

### `POST /api/v1/account/password` *(Auth)*
Verifies the authenticated player's current password and updates `players.password_hash`.
* **Request**:
  ```json
  {"current_password": "password123", "new_password": "newpassword456"}
  ```
* **200 OK**: `{"status": "password_updated"}`
* **Errors**: `400 invalid_json | missing_credentials | invalid_password`, `401 invalid_credentials`, `404 player_not_found`

---

### `POST /api/v1/account/reset` *(Auth)*
Resets the authenticated player's personal state identically to fresh registration: discoveries, harvests, finding claims, exclusive finding locks, slotted Relics, walked distance, Era Score (`0`), `daily_coin_mint`, active personal `market_listings`, `home_structure_id` (always removing the player's personal `hut`), `coins` (`100` with ledger delta), and starting inventory (`Food 20, Wood 20, Stone 10, Science 0`). Withdraws 100% of the player's non-`hut` `(wood, stone, food)` `structure_shares` while preserving teammates' shares and progress, transferring `builder_id` to the top remaining shareholder (new Steward) when needed. Shared Markets stay `active`; solo Markets are always removed after refunding 100% of other players' active escrowed listings (preventing charter bypass). Adjusts `factions.granary_food` proportionally by the player's `granary_food_fed` share across all faction structures (including `hut`) and clamps to surviving `granary_cap` (or resets to `100.0` and clears Famine if no other active members remain). When `reset_structures` is `true`, solo non-`hut` structures are also removed and any orphaned outpost hex ownership is cleared.
* **Request** *(optional body)*:
  ```json
  {"reset_structures": false}
  ```
* **200 OK**: `BootstrapResponse`
* **Errors**: `400 invalid_json`, `404 player_not_found`

---

### `GET /api/v1/state` & `GET /api/v1/world/bootstrap` *(Auth)*
Returns playable regions, player profile (including `home_structure_id`, `home_level`, `beacon_buff_expires_at`), `in_range_h3` (`k=1` disk around `last_h3`), all hexes revealed personally **or** by connected active structures with `visibility`, `in_territory`, `is_frontier`, and `next_harvest_at`, claimable findings within `"active"` hexes (with `sprite_key`), `claimed_rare_relics` (faded First Discoverer plaques on active hexes), faction structures (annotated with `build_radius`, `level`, `connected`, `in_territory`, `in_home_range`, and live `stored_food` / `food_cap` / `food_per_hour` for active Farms), connected `territory`, `faction_economy`, `available_relics`, `slotted_relics`, `collected_relics` (Relic Vault entries with `finding_claim_id`, `sprite_key`, `relic_title`, `landmark_name`, `kind`, `claimed_at`, `consumed_for`), `home_tier`, and `latest_seq`.
* **200 OK**:
  ```json
  {
    "regions": [RegionDTO],
    "player": PlayerProfile,
    "in_range_h3": ["8a1968b654c7fff"],
    "discovered_hexes": [HexDTO],
    "findings": [FindingDTO],
    "claimed_rare_relics": [ClaimedRareRelicDTO],
    "structures": [StructureDTO],
    "collected_relics": [CollectedRelicDTO],
    "territory": TerritoryDTO,
    "faction_economy": FactionEconomyDTO,
    "available_relics": [RelicItemDTO],
    "slotted_relics": [SlottedRelicDTO],
    "home_tier": HomeTierInfoDTO,
    "latest_seq": 42
  }
  ```

---

### `POST /api/v1/location` *(Auth)*
Reports player GPS coordinates, reveals `k = 1 + fog_radius_bonus` H3 Res 10 ring (adjusted by slotted *Cartographer's Lens* rare relic), awards `+5 era_score` and `+2 science` per first-ever world discovery, credits server-verified walking/cycling distance (applying slotted *Canal Compass* cycling cap and Lv.2+ Home *Neighborhood Stride* `1.25×` within `k <= 5`), triggers Lv.4 teammate *Wayfarer's Beacon* shroud refresh + 30m `+10%` Era buff, unlocks **500m Supply Cart** and **2 km Expedition** milestones, and returns `in_range_h3`, visible tiles, findings, structures, nearby players, and regional delta events where `seq > since_seq`.
* **Request**:
  ```json
  {"lat": 52.0185, "lon": 4.4325, "accuracy_m": 12.0, "since_seq": 0, "simulated": false}
  ```
* **200 OK**:
  ```json
  {
    "player": PlayerProfile,
    "current_h3": "8a1968b654c7fff",
    "in_range_h3": ["8a1968b654c7fff"],
    "newly_discovered_h3": ["..."],
    "distance_gained_m": 42.5,
    "milestones_unlocked": ["supply_cart_500m"],
    "beacon_activated": false,
    "hexes": [HexDTO],
    "findings": [FindingDTO],
    "structures": [StructureDTO],
    "territory": TerritoryDTO,
    "faction_economy": FactionEconomyDTO,
    "nearby_players": [NearbyPlayerDTO],
    "events": [RegionEventDTO],
    "latest_seq": 49
  }
  ```
* **Errors**: `400 invalid_coordinates | invalid_accuracy | outside_playable_area`, `422 low_gps_accuracy | impossible_movement`

---

### `POST /api/v1/hexes/{h3}/harvest` *(Auth)*
Harvests a DB-assigned fixed `resource_node` hex (`+2 era_score`, or weighted Fishing Luck outcomes on `food_fish`) within `INTERACTION_RADIUS` (`1` hex), subject to a **6-hour** per-player per-hex cooldown. If the hex falls inside the `vision_radius` of an active, Home-connected structure where the player is Steward, yields receive a non-stacking **+20% Steward Harvest Bonus** (rounded up, min `+1`). Plain hexes without a `resource_node` cannot be harvested (`400 not_harvestable`).
* **200 OK**:
  ```json
  {
    "h3_index": "8a1968b654c7fff",
    "terrain_type": "forest",
    "resource_node": "tree_oak",
    "yields": {"food": 1, "wood": 6, "stone": 0, "science": 0},
    "steward_bonus_applied": true,
    "era_score_gained": 2,
    "outcome_title": "Golden Koi & Canal Relic",
    "outcome_message": "Rare canal catch!",
    "next_harvest_at": "2026-12-12T23:55:00Z",
    "player": PlayerProfile
  }
  ```
  *(Note: `resource_node`, `outcome_title`, and `outcome_message` are omitted when empty.)*
* **Errors**: `400 location_required | not_harvestable`, `403 too_far`, `404 hex_not_found`, `429 harvest_cooldown`

---

### `POST /api/v1/findings/{id}/claim` *(Auth)*
Atomically claims a finding within `INTERACTION_RADIUS` (default `1` hex). Credits the finding's reward resources and `+10 era_score`, returning the deterministic `sprite_key`, formatted `relic_title` (e.g. `"Copper Kettle of Koningshof"`), `landmark_name`, and `kind`.
* **200 OK**:
  ```json
  {
    "finding_id": "uuid",
    "kind": "rare_relic",
    "title": "Koningshof",
    "sprite_key": "relic_copper_kettle",
    "relic_title": "Copper Kettle of Koningshof",
    "landmark_name": "Koningshof",
    "reward": {"food": 5, "wood": 5, "stone": 15, "science": 20},
    "era_score_gained": 10,
    "coins_gained": 15,
    "player": PlayerProfile
  }
  ```
*(Note: `coins_gained` is awarded on `rare_relic` claims from `economy_config.rare_relic_coin_reward`.)*
* **Errors**: `400 invalid_finding_id | location_required`, `403 too_far`, `404 finding_not_found`, `409 already_claimed`, `410 finding_expired`

---

### `POST /api/v1/structures` *(Auth)*
Builds an active **Home Hut** (`hut`) on the player's current/adjacent hex, or starts an `under_construction` co-op structure on a nearby non-water hex inside the player's connected territory.
* **Request**:
  ```json
  {"h3_index": "8a1968b654c7fff", "kind": "watchtower"}
  ```
* **Blueprints**:
  * `hut`: cost `{wood: 15, stone: 5}`, `vision_radius: 5`, `build_radius: 8` (completed immediately, `+25 era_score`, sets `home_structure_id`)
  * `farm`: cost `{wood: 45, stone: 25}`, `vision_radius: 1`, `build_radius: 4` (`farmland` hexes only; produces `2.0 Food/hr` up to `120` cap once active)
  * `market`: charter cost `{wood: 50, stone: 40, coins: 50}` (from `economy_config`), `vision_radius: 2`, `build_radius: 4`. Requires `GridDisk(h3, 2)` containing an eligible OSM `shop` hex (`hexes.is_commercial = TRUE`) and `GridDisk(h3, 3)` containing no existing `market` (`under_construction` or `active`). Activates immediately, awards `+25 era_score`, logs `-50` `'market_charter'` in `coin_ledger`, and records the founder as initial Steward.
  * `watchtower`: cost `{wood: 30, stone: 15}`, `vision_radius: 2`, `build_radius: 8`
  * `outpost`: cost `{wood: 50, stone: 40, food: 30}`, `vision_radius: 3`, `build_radius: 12` (claims `k=1` unowned hexes and adds `+150` granary cap on completion)
  * `monument`: cost `{wood: 60, stone: 80, food: 40}`, `vision_radius: 2`, `build_radius: 25` (adds `+250` granary cap; no Science perk)
* **201 Created**: `StructureDTO`
* **Errors**: `400 invalid_structure_kind | location_required | invalid_h3 | invalid_terrain | insufficient_resources | insufficient_coins | market_requires_commercial`, `403 too_far | home_required | outside_territory`, `404 hex_not_found`, `409 hex_occupied | home_already_exists | market_too_close`

---

### `POST /api/v1/structures/{id}/contribute` *(Auth)*
Contributes player resources toward an `under_construction` faction structure inside the player's connected territory. Offered resources are automatically clamped to what remains needed; completing a structure awards `+25 era_score`.
* **Request**:
  ```json
  {"resources": {"food": 0, "wood": 20, "stone": 10, "science": 0}}
  ```
* **200 OK**:
  ```json
  {
    "structure": StructureDTO,
    "applied": {"food": 0, "wood": 10, "stone": 5, "science": 0},
    "completed": true,
    "coins_gained": 10,
    "player": PlayerProfile
  }
  ```
*(Note: When a co-op structure completes, all contributors receive `+caravan_coin_reward` (`10`) Coins logged as `'coop_caravan'`.)*
* **Errors**: `400 invalid_structure_id | invalid_contribution | insufficient_resources`, `403 wrong_faction | home_required | outside_territory | too_far`, `404 structure_not_found`, `409 already_completed`
*(Requires physical proximity `k <= 1` unless covered by Level 2+ Home Hut **Remote Logistics**.)*

---

### `POST /api/v1/structures/{id}/harvest` *(Auth)*
Harvests stockpiled Food from an active Polder Farm (`kind == "farm"`) within `INTERACTION_RADIUS` (`1` hex). Credits whole Food units (`floor(effective_stored_food)`) to the player—plus a non-stacking **+20% Steward Harvest Bonus** (rounded up, min `+1`) when covered by an active, Home-connected structure where the player is Steward—and preserves fractional remainder + updated `last_produced_at`.
* **200 OK**:
  ```json
  {
    "structure": StructureDTO,
    "food_harvested": 58,
    "steward_bonus_applied": true,
    "relic_bonus_applied": false,
    "player": PlayerProfile
  }
  ```
* **Errors**: `400 invalid_structure_id | not_a_farm | location_required | silo_empty`, `403 wrong_faction | too_far`, `404 structure_not_found`, `409 structure_not_active`

---

### `POST /api/v1/structures/{id}/deposit` *(Auth)*
Deposits player Food into the faction's shared Granary at any active faction structure within `INTERACTION_RADIUS` (`1` hex). Clamps deposits to remaining Granary space, records `granary_food_fed` on the player's `structure_shares` entry (`1.5×` maintenance score weight), clears active Famine state, and awards `+1 Era Score` per `5 Food` deposited (min `+1`).
* **Request**:
  ```json
  {"amount": 25}
  ```
* **200 OK**:
  ```json
  {
    "structure_id": "uuid",
    "food_deposited": 25,
    "era_score_gained": 5,
    "coins_gained": 5,
    "coin_taper_exhausted": false,
    "faction_economy": FactionEconomyDTO,
    "player": PlayerProfile
  }
  ```
*(Note: Grants soft-tapered Coins per 20-Food chunk per UTC day: `5 -> 3 -> 1 -> 0` in `daily_coin_mint`. Never throws a daily-limit error.)*

---

### Market, Treasury & P2P Trade Endpoints *(Auth, require `k <= 1` to active `market`)*

* **`GET /api/v1/markets/{structure_id}`**: Returns active non-expired `listings` (`MarketListingDTO`), `npc_sell_rate`, `npc_buy_rate`, `npc_daily_till_cap`, `npc_till_remaining`, `market_tax_pct`, `listing_ttl_hours`, `steward_username`, `is_steward`, and `tax_coins_pending` (`0` for non-Stewards).
* **`POST /api/v1/markets/{structure_id}/listings`**: Request `{"resource": "wood|stone|food", "qty": 20, "price_coins": 25}`. Atomically deducts `qty` into escrow with `expires_at = now() + listing_ttl_hours`. Returns `201 Created` (`{"listing": MarketListingDTO, "player": PlayerProfile}`).
* **`POST /api/v1/markets/{structure_id}/listings/{listing_id}/buy`**: Atomically verifies buyer coins, computes `tax = max(1, floor(price_coins * market_tax_pct))`, credits `price_coins - tax` to seller, adds `tax` to `structures.tax_coins_pending`, grants escrowed goods to buyer, marks listing `'sold'`, and logs `'p2p_buy'`, `'p2p_sell'`, and `'market_tax'` in `coin_ledger`.
* **`POST /api/v1/markets/{structure_id}/listings/{listing_id}/cancel`**: Seller cancels their active listing and receives refunded escrowed goods.
* **`POST /api/v1/markets/{structure_id}/collect-tax`**: Steward (`steward_id == caller`) withdraws `structures.tax_coins_pending` into `players.coins` and resets pending tax to `0`.
* **`POST /api/v1/markets/{structure_id}/npc/sell`**: Request `{"resource": "wood|stone|food", "batches": 1}`. Sells batches of `10` units for `npc_sell_rate`, clamped to remaining `npc_daily_till_cap` (`daily_coin_mint` source `'npc_sell'`). When till is empty, returns `200 OK` with `units_traded: 0`, `coins_delta: 0`, `till_remaining: 0`, and diegetic `message` (no limit error).
* **`POST /api/v1/markets/{structure_id}/npc/buy`**: Request `{"resource": "wood|stone|food", "batches": 1}`. Buys batches of `10` units for `npc_buy_rate` Coins (spread burns coins from the economy).
* **Errors**: `400 invalid_structure_id | invalid_deposit | location_required | insufficient_resources`, `403 wrong_faction | too_far`, `404 structure_not_found`, `409 structure_not_active | granary_full`

---

### Structure Lifecycle Endpoints *(Auth, require `k <= 1` proximity)*

* **`POST /api/v1/structures/{id}/cancel-blueprint`**: Cancels an `under_construction` blueprint (caller must be builder at `k <= 1`), refunds **100%** of each contributor's exact resources from `structure_shares`, and deletes the blueprint to free the hex. Returns `200 OK` (`{"structure_id", "h3_index", "refunded": Resources, "player": PlayerProfile}`).
* **`POST /api/v1/structures/{id}/demolish`**: Demolishes an `active` structure when caller is owner/steward, `sole_funded == true` (or `hut`), `tax_coins_pending == 0`, and zero active `market_listings` exist. Returns any slotted Relics to the owner's Vault (`consumed_for = NULL`), refunds **25%** of build cost (logging 25% of `market_charter_coins` as `'demolish_refund'`), frees the hex (and releases orphaned outpost hexes). Returns `200 OK` (`{"structure_id", "h3_index", "resources_refund": Resources, "coins_refund", "relics_returned", "player": PlayerProfile}`).
* **`POST /api/v1/structures/{id}/for-sale`** & **`POST /api/v1/structures/{id}/cancel-sale`**: Same eligibility checks as Demolish (`kind != "hut"`). Sets `is_for_sale = true` with a **50%** buyout snapshot (`sale_resources` + `sale_price_coins` for `market`), or cancels the listing. Returns `200 OK` (`StructureDTO`).
* **`POST /api/v1/structures/{id}/buy-structure`**: Buyer at `k <= 1` atomically pays the 50% buyout to the seller (`FOR UPDATE`), replaces `structure_shares` with buyer equity, transfers `builder_id` to buyer, and clears `is_for_sale`. Returns `200 OK` (`{"structure": StructureDTO, "paid_resources": Resources, "paid_coins", "player": PlayerProfile}`).
* **`POST /api/v1/structures/{id}/relocate`**: Moves a sole-funded active structure (not for sale) to `{"new_h3_index": "..."}` within **`k <= 2`** of its current hex (validating non-water, destination terrain/connected territory, and Market spacing excluding self). Charges `economy_config.structure_relocate_coins` (`15 Coins`, logged as `'structure_relocate'`); keeps level, slotted Relics, and active listings intact. Returns `200 OK` (`{"structure": StructureDTO, "fee_coins", "player": PlayerProfile}`).

---

### `POST /api/v1/home/place` *(Auth)*
Flexible onboarding Home Hut placement allowing a player without `home_structure_id` to pick **any non-water hex within `k <= 2` rings OR `<= 150 m`** of their reported GPS location. Multiple players **may share the same `home_hex_id`**, each keeping their own `hut` instance, level, and Relic slots.
* **Request**: `{"h3_index": "8a1968b654c7fff"}`
* **201 Created**: `StructureDTO`
* **Errors**: `400 location_required | invalid_h3 | invalid_terrain | insufficient_resources`, `403 too_far`, `404 hex_not_found`, `409 home_already_exists | hex_occupied`

---

### `POST /api/v1/home/upgrade` *(Auth)*
Upgrades the authenticated player's active Home Hut (`kind == "hut"`, `level` `1 -> 4`) when standing within `INTERACTION_RADIUS` (`k <= 1`). Deducts `Science` and consumes required unspent `finding_claims` (`consumed_for = 'home_upgrade'`), sets `build_radius = 12` at Level 3, and awards `+25 Era Score`.
* **200 OK**:
  ```json
  {
    "home_structure": StructureDTO,
    "home_tier": HomeTierInfoDTO,
    "era_score_gained": 25,
    "available_relics": [RelicItemDTO],
    "player": PlayerProfile
  }
  ```
* **Errors**: `400 location_required | insufficient_resources | insufficient_relics`, `403 home_required | too_far`, `409 structure_not_active | max_home_level`

---

### `POST /api/v1/home/relics/slot` *(Auth)*
Mounts an unconsumed `ancient_ruin` or `rare_relic` claim into Home Hut Relic Display Slot `1` (`Lv.3+`) or `2` (`Lv.4`) within `k <= 1` (swapping an occupied slot enforces a `24h` cooldown and releases the old claim back to `consumed_for = NULL`).
* **Request**:
  ```json
  {"slot_index": 1, "finding_claim_id": "uuid"}
  ```
* **200 OK**:
  ```json
  {
    "slotted_relics": [SlottedRelicDTO],
    "available_relics": [RelicItemDTO],
    "player": PlayerProfile
  }
  ```
* **Errors**: `400 invalid_json | invalid_slot_index | invalid_claim_id | location_required | not_a_relic`, `403 home_required | slot_locked | too_far`, `404 relic_not_found`, `409 structure_not_active | relic_already_slotted | relic_unavailable`, `429 slot_swap_cooldown`

---

## Stewardship & Share Fields (`StructureDTO`)
Every `StructureDTO` returned by bootstrap, location updates, builds, contributions, and farm harvests includes:
* `steward_id`, `steward_username`, `steward_score`: Highest `maintenance_score` (`wood + stone + food + (granary_food_fed * 1.5)`) on the structure (ties broken by earlier `updated_at`, then ascending `player_id`).
* `my_share_score`, `my_share_percent`: Authenticated caller's current equity on that structure.
* `tax_coins_pending`: Accumulated P2P Steward tax coins waiting on a `market` structure.
* `is_for_sale`, `sale_price_coins`, `sale_resources`, `sole_funded`: Structure lifecycle state for 50% buyouts, relocation, and 25% demolishes.
* `contributors`: Array of `StructureShareDTO` (`player_id`, `username`, `wood`, `stone`, `food`, `granary_food_fed`, `maintenance_score`, `share_percent`).

## Coins, Market & Home Placement Fields (`PlayerProfile`, `HexDTO`, `BootstrapResponse`, `LocationResponse`)
* `PlayerProfile.coins`: Current Coin balance (starts at `100`).
* `HexDTO.is_commercial`, `market_commercial_ok`, `market_spacing_blocked`: Flags driving Market placement validation (`k <= 2` from curated OSM `shop` hex, `k > 3` from existing Market).
* `BootstrapResponse.home_place_h3` / `LocationResponse.home_place_h3`: Non-water H3 hexes within `k <= 2` / `<= 150 m` eligible for onboarding Home Hut placement.
* `LocationResponse.coins_gained`: Coins minted from `2 km Expedition` milestones (`+5` each).

---

## Domain Events (`region_events`)
* `HexFirstDiscovered`
* `MilestoneReached`
* `FindingClaimed`
* `StructureStarted`
* `StructureContributed`
* `StructureCompleted`
* `FrontierChartingStarted`
* `FrontierExpanded`
* `StructureRegressed`
* `HomeUpgraded`
* `RelicSlotted`
* `FarmHarvested`
* `GranaryDeposited`
* `FamineStarted`
* `StructureDecayed`
