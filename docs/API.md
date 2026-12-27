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
Public Storybook cel-art / "Acrylic on Primed Canvas" web landing page served by `civ-api` with a direct `/download/civgeo.apk` button, dynamic version metadata from `output-metadata.json`, embedded release notes (`web/releases.json`), and Android install guide.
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

### Map tiles & place labels (authenticated, server-side fog-masked)

Public `GET` / `HEAD` requests to `/tiles/{z}/{x}/{y}` and `/tiles/places.geojson` remain removed and return `404`.

Authenticated clients fetch fog-masked painted cel-art tiles and active-cell place labels using a session-validated Bearer JWT:
* **`GET /api/v1/tiles/{z}/{x}/{y}.png`** *(Auth + `tiles` rate limit + session epoch)*: Returns `image/png` with `Cache-Control: private, no-store` and `Vary: Authorization`. Every pixel outside the requesting player's active vision (`72h + shroud buff` personal visits + active connected faction vision) is overwritten server-side with opaque `#D8D2C4` fog (short-circuiting to a solid `#D8D2C4` PNG when zero visible cells intersect the tile).
* **`GET /api/v1/tiles/places.geojson`** *(Auth + `tiles` rate limit + session epoch)*: Returns `application/geo+json` (`Cache-Control: private, no-store`, `Vary: Authorization`) containing only `Point` features whose H3 resolution-10 cell is currently active for the requester.

---

### `POST /api/v1/auth/register`
Registers a new player in the default `'settlers'` co-op faction and returns a 7-day HS256 JWT bound to the player's server-side auth epoch.
* **Request**:
  ```json
  {"username": "alice", "password": "password123", "kin": "halfling"}
  ```
  * `username`: 3–32 chars (`[a-zA-Z0-9_-]`)
  * `password`: minimum 6 chars
  * `kin` *(optional)*: one of `elf`, `dwarf`, `halfling`, `riverkin`, `arcankin`, `orc`
* **201 Created**: `{"token": "...", "player": PlayerProfile}`
* **Errors**: `400 invalid_username | invalid_password | invalid_kin`, `409 username_taken`

---

### `POST /api/v1/account/kin` *(Auth)*
Assigns a player's Kin once for existing accounts where `kin` is unset (`NULL`). `players.kin` is identity and survives `POST /api/v1/account/reset`.
* **Request**: `{"kin": "elf"}` (one of `elf`, `dwarf`, `halfling`, `riverkin`, `arcankin`, `orc`)
* **200 OK**: `PlayerProfile` (including `kin`, `kin_name`, `kin_perk_summary`, `avatar_tier`, and `avatar_sprite_key`)
* **Errors**: `400 invalid_json | invalid_kin`, `404 player_not_found`, `409 kin_already_chosen`

---

### `POST /api/v1/auth/login`
Authenticates an existing player, reconciles due one-time Era rewards on this write path, and returns an epoch-bound JWT. Read-only bootstrap does not grant rewards.
* **Request**: `{"username": "alice", "password": "password123"}`
* **200 OK**: `{"token": "...", "player": PlayerProfile}`
* **Errors**: `400 missing_credentials`, `401 invalid_credentials`

---

### `POST /api/v1/account/password` *(Auth)*
Verifies the authenticated player's current password, updates `players.password_hash`, and atomically increments `auth_epoch`. Every older JWT is revoked; the response supplies a replacement token for the current session.
* **Request**:
  ```json
  {"current_password": "password123", "new_password": "newpassword456"}
  ```
* **200 OK**: `{"token": "replacement-jwt", "player": PlayerProfile}`. Android stores the replacement immediately. Other sessions must sign in again.
* **Errors**: `400 invalid_json | missing_credentials | invalid_password`, `401 invalid_credentials`, `404 player_not_found`

---

### `POST /api/v1/account/reset` *(Auth)*
Resets the authenticated player's personal state to a fresh gameplay start: discoveries, harvests, finding claims, exclusive finding locks, slotted Relics, walked distance, Era Score (`0`), `daily_coin_mint`, active personal `market_listings`, `home_structure_id` (always removing the player's personal `hut`), `coins` (`100` with ledger delta), and starting inventory (`Food 20, Wood 20, Stone 10, Science 0`). Pioneer/Founder one-time reward claim marks are permanent and survive reset, so those rewards cannot be claimed again. The returned HUD progress starts at Settler with score `0`. Withdraws 100% of the player's non-`hut` `(wood, stone, food)` `structure_shares` while preserving teammates' shares and progress, transferring `builder_id` to the top remaining shareholder (new Steward) when needed. Shared Markets stay `active`; solo Markets are always removed after refunding 100% of other players' active escrowed listings (preventing charter bypass). Adjusts `factions.granary_food` proportionally by the player's `granary_food_fed` share across all faction structures (including `hut`) and clamps to surviving `granary_cap` (or resets to `100.0` and clears Famine if no other active members remain). When `reset_structures` is `true`, solo non-`hut` structures are also removed and any orphaned outpost hex ownership is cleared.
* **Request** *(optional body)*:
  ```json
  {"reset_structures": false}
  ```
* **200 OK**: `BootstrapResponse`
* **Errors**: `400 invalid_json`, `404 player_not_found`

---

### `GET /api/v1/state` & `GET /api/v1/world/bootstrap` *(Auth)*
Read-only endpoint: returns the player profile (including `home_structure_id`, `home_level`, `beacon_buff_expires_at`), `in_range_h3` (`k=1` disk around the server-verified `last_h3`), all hexes revealed personally **or** by connected active structures with `visibility`, `in_territory`, `is_frontier`, `harbor_water_ok`, and `next_harvest_at`, claimable findings within `"active"` hexes (with `sprite_key`), `claimed_rare_relics` (faded First Discoverer plaques on active hexes), **visible** faction structures (annotated with `build_radius`, `level`, `connected`, `in_territory`, `in_home_range`, and live `stored_food` / `food_cap` / `food_per_hour` for active Farms), visible connected `territory` zones, `faction_economy`, `available_relics`, `slotted_relics`, `collected_relics` (Relic Vault entries with `finding_claim_id`, `sprite_key`, `relic_title`, `landmark_name`, `kind`, `claimed_at`, `consumed_for`), `home_tier`, `nearby_players` (fresh verified teammates on active-visible cells only), `season_theme` (e.g. `"christmas"` when `SEASON_THEME` is set, omitted otherwise), and `latest_seq`.
* A shrouded hex serializes **exactly** `h3_index`, `boundary`, and `visibility`; terrain type/color, center, parent/region IDs, yields, nodes, ownership, discovery, territory, commercial, and harvest fields are absent, not blank. Active hexes alone may include `terrain_type`, `terrain_color`, `center`, and permitted gameplay fields. Internal `parent_h3` and `region_id` are never serialized. Bootstrap returns known hexes only and no region names or bounds. The server also omits structures, contributors, territory zones/boundaries, findings, and claimed relics whose H3 is not active for the requester. A territory zone, boundary, or Android orphan ring is omitted whenever its source is hidden or any cell covered by its build radius is not active. Faction-economy totals remain faction-wide aggregate gameplay state, not per-structure map data. Android independently refuses to render resource overlays, structures, players, or details for non-active hexes and removes hidden cached structures. Profile `last_h3`/`last_lat`/`last_lon`, `in_range_h3`, and `home_place_h3` are exposed only while the verified fix is complete, not revalidation-required, and at most **10 minutes old**. Otherwise proximity actions return `400 location_required`, and the player is omitted from nearby presence. Level 2+ Remote Logistics remains available for covered contributions.
* **200 OK**:
  ```json
  {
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
    "latest_seq": 0
  }
  ```

---

### `POST /api/v1/location` *(Auth)*
Reports player GPS coordinates. Only accepted, server-verified movement reveals the `k = 1 + fog_radius_bonus` H3 Res 10 ring, awards `+5 era_score` and `+2 science` per first-ever world discovery, credits walking/cycling distance, triggers beacon/milestone effects, and returns newly visible hexes and nearby deltas. The first report only establishes a baseline. Later reports use server elapsed time, speed/H3 checks, a 15m noise threshold, and a **30-second** maximum report gap (covering Android's 6s/12s/25s profiles plus jitter). Displacement is also capped at **12 m/s × elapsed seconds**, independently of configurable outer speed and Relic credit buffs. Excess displacement inside the cadence returns `422 impossible_movement`. Existing verified locations are anchored to the last trusted fix; onboarding uses its original raw baseline. Long-gap or zero-credit reports set revalidation and never move that anchor. A nearby (<=15m), reward-free report is required before credible movement can resume. It refreshes only the verification/report clock: verified H3/coordinates, the raw baseline position, and the interaction disk never move without accepted movement. Onboarding likewise keeps its original baseline position and still requires a second credible movement. Clients cannot supply simulation flags or elapsed time.
* **Request**:
  ```json
  {"lat": 52.0185, "lon": 4.4325, "accuracy_m": 12.0, "since_seq": 0}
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
    "movement_accepted": true,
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
* Bootstrap is a snapshot and always returns `latest_seq: 0`; it does not advance the client's event cursor. Location returns the last seq actually included in `events`, or the request's `since_seq` for an empty page. It never returns the global `MAX(seq)`. Known event types, active-cell visibility, and actor-private filtering are applied before the 200-event page limit, so hidden or unknown rows cannot consume the window. If more visible rows remain, the next request resumes after the returned cursor. Event payloads are rebuilt from per-event-type public whitelists: player/builder UUIDs, usernames, structure/finding/job IDs, contributor lists, and unrecognized fields are never serialized to other players, even when the event cell is visible. Non-H3 events remain actor-private. Event DTOs never expose the internal Res7 `parent_h3` bucket.
* `current_h3` is the verified cell. It is `""` when no location has been verified or the previous fix is older than 10 minutes; an ordinary rejected report for an already verified player returns the previous cell only while that cell is fresh and revalidation is not required. Stale/zero-credit reports hide location while revalidation is required. Cadence window is **`90s`** with **`15 m/s × elapsed + 30m`** GPS jitter grace (`422 impossible_movement` beyond that; distance credit stays capped at walking/cycling speed). Verified players auto-reanchor with 0 skipped-gap rewards after two accurate (`<= 50m`) walking fixes (`>= 4s` apart, `15m+`, `<= 7.0 m/s`). `movement_accepted` is false for first reports, GPS noise, stale reports, zero-credit movement, and reward-free revalidation. `location_revalidated` is true when a stationary confirmation, Home indoor revalidation, or automatic re-anchor fix refreshed `verified_location_at` without granting rewards, so clients keep the GPS status dot green without showing a warning banner. Unaccepted reports do not return newly revealed hexes, findings, structures, players, events, or territory deltas; Android retains its last bootstrap territory until the next authoritative refresh. Location `structures`, `nearby_players`, and `events` are returned only for accepted movement; nearby players/events additionally require their H3 to be active for the requester. Events without an H3 are private to their actor. Visibility is filtered before the 200-event cursor limit so hidden rows cannot consume the window. Reward-free revalidation can refresh only the player's own verified timestamp at the unchanged anchor; it does not poll nearby map deltas or authorize a drifted interaction disk.
* **Errors**: `400 invalid_coordinates | invalid_accuracy | outside_playable_area`, `422 low_gps_accuracy | impossible_movement`, `429 rate_limited`. Authenticated GET and POST routes have per-player/per-route limits; bootstrap and other GETs can return `429 rate_limited`.

---

### `POST /api/v1/account/location-recovery` *(Auth)*
Restarts location-only onboarding after current-password verification. The request accepts **no coordinates**. It clears raw/verified GPS state and the revalidation flag but preserves inventory, discoveries, finding claims, structures, coins, walked distance, Era score, and permanent Era reward claims. The next location report establishes a baseline and a later credible movement verifies the player's actual position. This provides safe recovery for legacy players who are far from their old unvalidated coordinates and for users stuck in revalidation; it is not a gameplay reset and cannot be performed with only a stolen JWT.
* **Request**: `{"current_password":"..."}`
* **200 OK**: `{"status":"location_recovery_started"}`
* **Errors**: `400 invalid_json | missing_credentials`, `401 invalid_credentials`, `404 player_not_found`, `429 rate_limited` (per player, one per minute with burst two)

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
* **Errors**: `400 location_required | not_harvestable`, `403 too_far | structure_hidden`, `404 hex_not_found`, `429 harvest_cooldown`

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
* **Errors**: `400 invalid_finding_id | location_required`, `403 too_far | structure_hidden`, `404 finding_not_found`, `409 already_claimed`, `410 finding_expired`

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
* **Errors**: `400 invalid_structure_id | invalid_contribution | insufficient_resources`, `403 wrong_faction | home_required | outside_territory | too_far | structure_hidden`, `404 structure_not_found`, `409 already_completed`
*(Requires physical proximity `k <= 1` unless covered by Level 2+ Home Hut **Remote Logistics**.)* Existing target cells must also be active for the requester through recent personal discovery or connected faction vision; hidden physical actions return `403 structure_hidden`. A covered hidden Remote Logistics contribution still commits, but returns `200 OK` with an empty `{}` body: no structure, progress, contributor, reward, completion, or profile data. Android refreshes bootstrap to synchronize its authoritative profile and visible world state. Visible targets retain the full response above.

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
* **Errors**: `400 invalid_structure_id | not_a_farm | location_required | silo_empty`, `403 wrong_faction | too_far | structure_hidden`, `404 structure_not_found`, `409 structure_not_active`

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

### Market, Treasury & P2P Trade Endpoints *(Auth, require `k <= 1` to active `market` and an active-visible target cell; hidden targets return `403 structure_hidden`)*

* **`GET /api/v1/markets/{structure_id}`**: Returns active non-expired `listings` (`MarketListingDTO`), `npc_sell_rate`, `npc_buy_rate`, `npc_daily_till_cap`, `npc_till_remaining`, `market_tax_pct`, `listing_ttl_hours`, `steward_username`, `is_steward`, and `tax_coins_pending` (`0` for non-Stewards).
* **`POST /api/v1/markets/{structure_id}/listings`**: Request `{"resource": "wood|stone|food", "qty": 20, "price_coins": 25}`. Atomically deducts `qty` into escrow with `expires_at = now() + listing_ttl_hours`. Returns `201 Created` (`{"listing": MarketListingDTO, "player": PlayerProfile}`).
* **`POST /api/v1/markets/{structure_id}/listings/{listing_id}/buy`**: Atomically verifies buyer coins, computes `tax = max(1, floor(price_coins * market_tax_pct))`, credits `price_coins - tax` to seller, adds `tax` to `structures.tax_coins_pending`, grants escrowed goods to buyer, marks listing `'sold'`, and logs `'p2p_buy'`, `'p2p_sell'`, and `'market_tax'` in `coin_ledger`.
* **`POST /api/v1/markets/{structure_id}/listings/{listing_id}/cancel`**: Seller cancels their active listing and receives refunded escrowed goods.
* **`POST /api/v1/markets/{structure_id}/collect-tax`**: Steward (`steward_id == caller`) withdraws `structures.tax_coins_pending` into `players.coins` and resets pending tax to `0`.
* **`POST /api/v1/markets/{structure_id}/npc/sell`**: Request `{"resource": "wood|stone|food", "batches": 1}`. Sells full batches of `10` units for `npc_sell_rate`, clamped to complete inventory batches and remaining `npc_daily_till_cap` (`daily_coin_mint` source `'npc_sell'`). When till is empty, returns `200 OK` with `units_traded: 0`, `coins_delta: 0`, `till_remaining: 0`, and diegetic `message` (no limit error).
* **`POST /api/v1/markets/{structure_id}/npc/buy`**: Request `{"resource": "wood|stone|food", "batches": 1}`. Buys full batches of `10` units for `npc_buy_rate` Coins, clamped to the buyer's affordable batch count (spread burns coins from the economy).
* **`POST /api/v1/markets/{structure_id}/boosts/buy`** *(Auth, `k <= 1`)*: Request `{"boost_kind": "wayfarers_boots|lucky_bait|harvesters_tonic|scholars_lantern|couriers_satchel|heralds_compass|mystery_draught"}`. Deducts discounted Coins (Lv.2 `-10%`, Lv.3 `-20%`), credits `15%` Steward tax, enforces max 2 active boosts and daily cap (`2` Lv.1 / `3` Lv.2+, reset `06:00 CET`). Returns `{"boost", "tax_paid", "price_paid", "message", "player"}`.
* **`POST /api/v1/markets/{structure_id}/specials/claim`** *(Auth, `k <= 1`)*: Request `{"offer_id": "..."}`. Purchases a Daily Bargain or Lv.2+ `mystery_crate` (1×/player/day per Market, reset `06:00 CET`, `15%` Steward tax). Returns `{"offer_id", "summary", "resources_gained", "coins_paid", "coins_bonus", "relic_title", "boost_granted", "player"}`.
* **`POST /api/v1/markets/{structure_id}/orders`** *(Auth, `k <= 1`)*: Request `{"resource": "wood|stone|food", "qty": 20, "price_coins": 25}`. Escrows Coins for a faction-wide Wanted Buy Order (`72h` TTL). Returns `201 Created` (`{"order", "player"}`).
* **`POST /api/v1/markets/{structure_id}/orders/{order_id}/fulfill`** *(Auth, `k <= 1`)*: Delivers the requested resource at **any** active faction Market; seller receives `price_coins - tax` and executing Market Steward earns `tax`.
* **`POST /api/v1/markets/{structure_id}/orders/{order_id}/cancel`** *(Auth, `k <= 1`)*: Buyer cancels their own active Wanted order at any active faction Market and receives a 100% Coin refund.
* **Errors**: `400 invalid_structure_id | invalid_deposit | invalid_trade_size | invalid_batches | invalid_qty | invalid_price | location_required | insufficient_resources | insufficient_coins`, `403 wrong_faction | too_far | structure_hidden`, `404 structure_not_found`, `409 structure_not_active | granary_full`. Numeric inputs must fit database integer columns; multiplications and resulting balances are checked, and invalid/overflowing trades make no changes.

---

### Structure Lifecycle Endpoints *(Auth, require `k <= 1` proximity and active-visible source/destination cells; hidden targets return `403 structure_hidden`)*

* **`POST /api/v1/structures/{id}/cancel-blueprint`**: Cancels an `under_construction` blueprint (caller must be builder at `k <= 1`), refunds **100%** of each contributor's exact resources from `structure_shares`, and deletes the blueprint to free the hex. Returns `200 OK` (`{"structure_id", "h3_index", "refunded": Resources, "player": PlayerProfile}`).
* **`POST /api/v1/structures/{id}/demolish`**: Demolishes an `active` structure when caller is owner/steward, `sole_funded == true` (or `hut`), `tax_coins_pending == 0`, and zero active `market_listings` exist. Returns any slotted Relics to the owner's Vault (`consumed_for = NULL`), refunds **25%** of build cost (logging 25% of `market_charter_coins` as `'demolish_refund'`), frees the hex (and releases orphaned outpost hexes). Returns `200 OK` (`{"structure_id", "h3_index", "resources_refund": Resources, "coins_refund", "relics_returned", "player": PlayerProfile}`).
* **`POST /api/v1/structures/{id}/for-sale`** & **`POST /api/v1/structures/{id}/cancel-sale`**: Same eligibility checks as Demolish (`kind != "hut"`). Sets `is_for_sale = true` with a **50%** buyout snapshot (`sale_resources` + `sale_price_coins` for `market`), or cancels the listing. Returns `200 OK` (`StructureDTO`).
* **`POST /api/v1/structures/{id}/buy-structure`**: Buyer at `k <= 1` atomically pays the 50% buyout to the seller (`FOR UPDATE`), replaces `structure_shares` with buyer equity, transfers `builder_id` to buyer, and clears `is_for_sale`. Returns `200 OK` (`{"structure": StructureDTO, "paid_resources": Resources, "paid_coins", "player": PlayerProfile}`).
* **`POST /api/v1/structures/{id}/relocate`**: Moves a sole-funded active structure (not for sale) to `{"new_h3_index": "..."}` within **`k <= 2`** of its current hex (validating non-water, destination terrain/connected territory, and Market spacing excluding self). Charges `economy_config.structure_relocate_coins` (`15 Coins`, logged as `'structure_relocate'`); keeps level, slotted Relics, and active listings intact. Returns `200 OK` (`{"structure": StructureDTO, "fee_coins", "player": PlayerProfile}`).

---

### `POST /api/v1/home/place` *(Auth)*
Flexible onboarding Home Hut placement allowing a player without `home_structure_id` to pick **any non-water hex within `k <= 2` rings OR `<= 150 m`** of their server-verified GPS location. Multiple players **may share the same `home_hex_id`**, each keeping their own `hut` instance, level, and Relic slots.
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
Mounts an unconsumed `ancient_ruin` or `rare_relic` claim into Home Hut Relic Display Slot `1` (`Lv.3+`) or `2` (`Lv.4`) within `k <= 1`. Each slot stays locked until the next **`06:00:00 CET`** (`UTC+1` fixed / `05:00:00 UTC` year-round), when it automatically expires and releases the Relic back to `Available` (`finding_claims.consumed_for = NULL`). Each of the 31 `RelicCatalog` sprites maps 1-to-1 to its own unique `buff_type` (`rare_relic` stronger than `ancient_ruin`). `SlottedRelicDTO` exposes `expires_at` (with `can_swap_at` matching `expires_at` for backwards compatibility).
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

## Era Progress Fields (`PlayerProfile`)
* `PlayerProfile.era_score`: Cumulative gameplay score. Era rewards do not add score.
* `PlayerProfile.era_progress`: Server-derived `EraProgressDTO` with `era`, `name`, `era_score`, `next_era`, `next_era_name`, `next_threshold`, `score_to_next`, `era_start_score`, `era_end_score`, `progress_percent`, and `claimed_reward_eras`. The last field lists permanent Pioneer (`2`) and Founder (`3`) reward claims, including after reset, so clients do not offer those rewards again.
* Eras: Settler `0–99`; Pioneer `100–299`; Founder `300+`. Founder has no next era: `next_era`, `next_era_name`, `next_threshold`, `score_to_next`, and `era_end_score` are omitted by the server; Android defaults them to zero/empty, and progress is `100`.
* Reaching `100` grants `+10 Science, +10 Wood, +10 Stone` once. Reaching `300` grants `+25 Science, +20 Food, +20 Wood, +20 Stone` once. A jump past both thresholds grants both in the same transaction as the score award.
* Rewards are applied before the returned `PlayerProfile`, so its `resources` include newly granted rewards. No separate claim endpoint is needed. Login and score-awarding write paths catch up eligible existing accounts; read-only bootstrap never grants rewards.
* Claim rows in `player_era_rewards` are permanent account state and survive Account Reset. Reset score/`era_progress` to Settler `0`; do not grant those rewards again.

## Coins, Market & Home Placement Fields (`PlayerProfile`, `HexDTO`, `BootstrapResponse`, `LocationResponse`)
* `PlayerProfile.coins`: Current Coin balance (starts at `100`).
* `HexDTO.is_commercial`, `market_commercial_ok`, `market_spacing_blocked`: Client hints for Market placement (`k <= 2` from curated OSM `shop` hex, `k > 3` from existing Market). Outward `in_territory`, structure `connected`/`in_territory`, and Market hint flags are computed only from sources visible to the requester; a false value can mean the source is hidden, not that placement is valid. Server-side action validation always uses the complete authoritative graph and remains the final check.
* `BootstrapResponse.home_place_h3` / `LocationResponse.home_place_h3`: Non-water H3 hexes within `k <= 2` / `<= 150 m` eligible for onboarding Home Hut placement.
* `LocationResponse.coins_gained`: Coins minted from `2 km Expedition` milestones (`+5` each).

---

## Request Security & Rate Limits
* Login/register use per-client-IP token buckets. Public landing/assets, health, APK/version, and tile/place routes also have separate per-client-IP buckets; health pings and file/metadata work happen only after the limiter admits a request. Authenticated location, gameplay, trade, reset, and read routes use separate per-player, per-route-pattern buckets; excess requests return `429 rate_limited` with `Retry-After`.
* Forwarded client IPs are trusted only when the immediate peer matches `TRUSTED_PROXY_CIDRS`. Limits are in-memory/per-process; each limiter caps its key map at 4,096 entries and uses a shared overflow bucket for newer identities, so floods cannot grow memory without bound. Multi-replica deployments must also enforce equivalent limits at the reverse proxy or with a shared limiter.
* JSON bodies are limited to 1 MiB, unknown fields are rejected, and exactly one JSON value is required.
* `JWT_SECRET` must be a unique random value of at least 32 characters; known defaults are rejected. `DEV_MODE=true` is accepted only with `APP_ENV=development` and defaults to false in production.

### Engagement & Co-Op Social Endpoints *(Auth)*

* **`GET /api/v1/social/hub`**: Returns `streak` (`WalkStreakDTO`), 3 daily `contracts` (`DailyContractDTO`), current ISO week `weekly_project` (`WeeklyProjectDTO` + caller contributions + `harvest_buff_active`), strict-fog-safe `chronicle` (last 20 readable events), and 4 faction `leaderboards` (`era_score`, `walked_km`, `relic_count`, `steward_structures`).
* **`POST /api/v1/wandering/{id}/claim`**: Claims a timed wandering spawn (`merchant_cart`, `storm_driftwood`, `wandering_scholar`) within `k <= 1` on an active-visible cell with a fresh verified location. Awards resources, coins (`'wandering_spawn'`), and Era Score; increments `claim_wandering` contract.
* **`POST /api/v1/contracts/{id}/claim`**: Claims a completed daily contract owned by the caller, crediting resources, coins (`'daily_contract'`), and Era Score.
* **`POST /api/v1/faction/project/contribute`**: Request `{"wood": 15, "stone": 0, "food": 0}` (requires Home Hut). Clamps to player inventory and remaining weekly targets. Completing all 4 targets (`wood`, `stone`, `food`, `walk_m`) activates a 7-day `+25%` Faction Harvest Buff and pays `+25 Coins` + `+30 Era` once to every contributor.

`BootstrapResponse` and `LocationResponse` also include `wandering_spawns` (unclaimed, non-expired spawns strictly inside active-visible cells), and `PlayerProfile` includes `streak_days` and `streak_bonus_pct`.

---

### Phase 3 — Expedition Trails & PvE Polder Storms *(Auth)*

* **`POST /api/v1/trails/start`**: Starts a 90-minute sequential 3-beacon curved walking loop (`ExpeditionTrailDTO`) routed by Dijkstra over the real OSM walkable/cyclable path graph (`public_path_nodes` / `public_path_edges`, with a `2.5×` retracing penalty) targeting **`>= 3 km`** total walking distance and snapped within `200m` of the player's fresh verified location. Returns road-snapped `waypoints` plus exact street/path polyline `route_points` (`[{lat, lon}, ...]`). Visiting each **exact beacon hex (`k == 0`)** auto-advances during `POST /api/v1/location`; finishing all 3 awards `+20 Coins, +12 Science, +10 F/W/S, +20 Era Score` (`'expedition_trail'`) and emits `TrailCompleted` with `coins_gained`, `science_gained`, `resources_each`, and `era_gained`.
* **`POST /api/v1/trails/cancel`**: Cancels the player's active trail.
* **`POST /api/v1/storms/{id}/resolve`**: Clears an active PvE Polder Storm within `k <= 1` on an active-visible cell (`ResolveStormResponse`). Awards `+20 Coins, +15 Era Score`, and `+15` Stewardship equity (`granary_food_fed`).

`BootstrapResponse` and `LocationResponse` also include `active_trail` and strict-fog-filtered `active_storms`.

---

### Era Tech Tree *(Auth)*

* **`GET /api/v1/tech`**: Returns `TechTreeDTO` (`current_era`, `current_era_name`, `golden_age_expires_at`, `future_tech_rank`, `unlocked_count`, `total_unique_count`, and all 23 `TechNodeDTO` entries across Eras I–VII with `era_met`, `prereqs_met`, `affordable`, `can_research`, and `unlocked` flags).
* **`POST /api/v1/tech/{id}/research`**: Unlocks a technology (or activates repeatable `golden_age` / `future_tech`) inside a locked transaction. Validates Era (`403 era_required`), prereqs (`403 prereq_required`), non-repeatable uniqueness (`409 already_researched`), and Science/Coin/Food balance (`400 insufficient_resources`). Logs coin spends as `'tech_research'`, grants `+15 Era` (`+50` for `future_tech`), evaluates extended Era rewards (`I–VII`), emits `TechResearched`, and returns updated `tree` + `player`.

`PlayerProfile` also includes `unlocked_techs`, `golden_age_expires_at`, and `future_tech_rank`. Placing new `farm`, `outpost`, `market`, or `monument` blueprints enforces `403 tech_required` if the builder lacks the unlocking tech (existing structures stay active; co-op contributing stays open).

---

### Structure Upgrades & Passive Collection *(Auth)*

* **`POST /api/v1/structures/{id}/upgrade`**: Upgrades an active non-`hut` structure (`farm`, `workshop`, `academy`, `harbor`, `watchtower`, `outpost`, `market`, `monument`) up to Lv.3 while standing at `k <= 1` on an active-visible cell. Enforces required Tech (`403 tech_required`) and resource/Coin balance (`400 insufficient_resources`). Logs coin spends as `'structure_upgrade'`, credits `structure_shares`, awards `+25 Era Score`, and emits `StructureUpgraded`.
* **`POST /api/v1/structures/{id}/collect`**: Collects accrued passive output from active `workshop` (`Wood + Stone`), `academy` (`Science`), or `harbor` (`Food + Coins`) structures within `k <= 1` on an active-visible cell (72h cap, Steward & Golden Age bonuses, `+2 Era Score`, `'harbor_income'` coin ledger, `StructureCollected` event).

---

### Market Revival, Festivals, Relic Synthesis, Wonders & Hall of Fame

* **`GET /api/v1/markets/browse`** *(Auth)*: Open to all players — lists active P2P offers across all faction Markets (including Relic listings). Note: `listings` & `buy_orders` on `GET /api/v1/markets/{structure_id}` and `/listings/{id}/buy|cancel` now operate on the shared faction-wide order book.
* **`POST /api/v1/markets/{structure_id}/listings`** *(Auth)*: Also supports `{"resource": "relic", "qty": 1, "price_coins": 40, "finding_claim_id": "..."}` (`currency_guilds` tech) to escrow and trade `ancient_ruin` Relics.
* **`POST /api/v1/faction/festival`** *(Auth, `harvest_festivals`)*: Spends `150` Granary Food (requires active Outpost or Monument) for a 24h faction-wide `+25%` Era & Coin buff (`+30 Era` to host).
* **`POST /api/v1/tech/synthesize-relic`** *(Auth, `antiquities`)*: Spends `150 Science + 30 Coins` (7d cooldown) to forge 1 unowned `ancient_ruin` Relic (`+15 Era`).
* **`GET /api/v1/wonders`** & **`POST /api/v1/wonders/{slug}/contribute`** *(Auth)*: Lists and funds the 3 co-op Faction Wonders (`great_windmill`, `grand_observatory`, `horizon_spire`). Completion awards `+100 Era + 50 Coins` to every contributor.
* **`GET /api/v1/hall-of-fame`** *(Public)*: PII-free summary of completed Wonders and top 10 Settlers by Era Score (rendered on `civ.yurick.nl`).

---

## v0.21.0 — Pocket Autopilot, Backpack Cap, Warehouses & Shared Collection
* **`POST /api/v1/account/autopilot`** — Body: `{ "enabled": true|false }`. Returns updated `PlayerProfile` (`autopilot_enabled`, `backpack_used`, `backpack_cap`).
* **`POST /api/v1/structures/{id}/warehouse/deposit`** — Body: `{ "resources": { "food": n, "wood": n, "stone": n } }`. Requires active same-faction `warehouse`, fresh verified GPS, `k <= 1`, non-Science physical items, and free capacity in caller's private `warehouse_lockers` row (`600` Lv.1 / `1200` Lv.2). Returns `409 warehouse_full` when full.
* **`POST /api/v1/structures/{id}/warehouse/withdraw`** — Body: `{ "resources": { "food": n, "wood": n, "stone": n, "coal": n } }`. Transfers physical items from caller's private locker back to backpack (`409 backpack_full` if backpack cap exceeded).
* **`POST /api/v1/structures/{id}/power/refuel`** *(Auth, `k <= 1`)* — Body: `{ "wood": n, "coal": n }`. Loads fuel into an active Lv.1 (`wood`) or Lv.2 (`coal` / emergency `wood`) `power_plant` hopper (max `120` each, `+1 Era` per `10` fuel). Returns `{"structure", "wood_added", "coal_added", "era_score_gained", "player"}`.
* **`POST /api/v1/structures/{id}/collect`** — Enforces non-owner `>= 50%` full (`36h/72h`, `409 courier_threshold_not_met`) gate and `25%` collector courier fee / `75%` owner payout split (soft-overflowing offline owner backpacks). Returns `owners_delivered`, `owners_coins_delivered`, `courier_fee_applied`.
* **`POST /api/v1/structures/{id}/demolish` & `/for-sale`** — Rejects non-empty Warehouses with `409 warehouse_not_empty` if any player has stored items.
* **`POST /api/v1/location`** — Includes optional `autopilot` summary (`harvested_nodes`, `claimed_caches`, `claimed_wandering`, `collected_structs`, `skipped_full_pack`, `resources_gained`, `coins_gained`, `era_score_gained`) when Autopilot runs on an accepted movement heartbeat.

---

## v0.22.0 — Walk-to-Research Techs, Scaffolding Upgrades, Calamities & Stats
* **`POST /api/v1/tech/{id}/research`** — Deducts full Science/Coins/Food upfront and starts a single active walk-to-research project (`3 / 6 / 12 / 20 / 30 / 40 / 50 km` by Era I–VII). Automatically unlocks via `UpdateLocation` once credited walking completes.
* **`POST /api/v1/tech/cancel`** — Cancels active research with 100% resource/coin refund while preserving accumulated `walked_meters` for that tech.
* **`POST /api/v1/structures/{id}/upgrade/start`** *(also legacy `/upgrade`)* — Owner-only (`share > 0` or `builder_id`) at `k <= 1`; moves structure to `upgrading` scaffolding (pauses output; keeps territory connected). Blocked by `409 calamity_active`.
* **`POST /api/v1/structures/{id}/upgrade/contribute`** — Body: `{ "resources": {...}, "coins": n }`. Accepts partial or full co-op contributions toward scaffolding; completes at target level (`+25 Era`).
* **`POST /api/v1/structures/{id}/upgrade/cancel`** — Owner-only at `k <= 1`; refunds 100% of all contributors' resources & coins and restores previous active level.
* **`GET /api/v1/social/hub`** — Now includes `player_stats` and `faction_stats` (Era, `km`, hexes, Relics, Techs, structures, calamities fixed, trails, contracts, Wonders, Granary).
* **Calamities (`POST /api/v1/storms/{id}/resolve`)** — Weekend/weekday cadence (`Europe/Amsterdam`: Sat–Sun `6h` cooldown / max `3` active; Mon–Fri `24h` cooldown / max `1` active), `48h` TTL across `farm`/`workshop`/`academy`/`harbor`/`watchtower`; pauses output (`409 calamity_active`); free walk-to-fix awards `+15 Coins, +15 Era` and returns `calamity_kind` + funny `resolution_message`. Structures expose `active_calamity_kind` alongside `active_calamity_id` and `active_calamity_title`.
* **Events**: Added `AutopilotHarvest` (`{"count"}`) and `StructureUpgradeStarted` (`{"kind"}`) to `region_events` public whitelist and Town Chronicle.

---

### `POST /api/v1/feedback` *(Auth, Allowlisted Testers Only)*
Submits an in-app bug report or idea/suggestion (`FEEDBACK_ALLOWED_USERS`, default `yurick,Mikhail,Tom,Serge`). Appends a timestamped Markdown entry to `bugs.md` or `ideas.md` under `FEEDBACK_DIR` (`/data/feedback`). Rate-limited to `5` burst / `1` per minute per player.
* **Request**:
  ```json
  {"kind": "bug", "message": "Description (3..2000 chars)", "app_version": "0.24.0", "app_build": 40, "gps_status": "verified", "include_hex": false}
  ```
* **200 OK**:
  ```json
  {"saved": true, "kind": "bug", "message": "Bug report saved — thanks for testing!"}
  ```
* **Errors**: `400 invalid_json | invalid_kind | message_too_short | message_too_long`, `403 feedback_not_allowed`, `429 rate_limited`, `503 feedback_disabled`

---

## Domain Events (`region_events`)
* `HarvestFestivalStarted`
* `RelicSynthesized`
* `WonderCompleted`
* `StructureUpgraded`
* `StructureCollected`
* `TechResearched`
* `TrailCompleted`
* `PolderStormStarted`
* `PolderStormResolved`
* `WanderingClaimed`
* `WeeklyProjectCompleted`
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
