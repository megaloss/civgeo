# Go Game API Server (`server/`)

Stateless HTTP/JSON game server built with Go 1.23, `chi/v5`, `pgx/v5`, and `uber/h3-go/v4` (CGo bindings).

## Package Layout

* `cmd/api/main.go` — Configuration loading, PostgreSQL connection, automatic migrations, `EnsureFrontierFlagsPopulated` & `EnsureFindingSpriteKeys` backfills, `InMemoryBus` wiring, 5-minute background `EconomyService.RunTicker`, and graceful HTTP shutdown.
* `internal/config/` — Reads `DATABASE_URL`, `JWT_SECRET`, `PORT`, `DEV_MODE`, `VISION_RADIUS`, `INTERACTION_RADIUS`, `MAX_ACCURACY_M`, `MAX_SPEED_MPS`, `APK_FILE_PATH`, `TILES_DIR`, and `BUILD_RADIUS_{HUT,FARM,MARKET,WATCHTOWER,OUTPOST,MONUMENT}`.
* `internal/db/` — `pgxpool` setup and `//go:embed migrations/*.sql` startup migration runner tracked in `schema_migrations` (`001`–`013`).
* `internal/domain/` — Shared DTOs (`FactionEconomyDTO`, `TerritoryDTO`, `TerritoryZoneDTO`, `StructureDTO`, `StructureShareDTO`, `RelicItemDTO`, `SlottedRelicDTO`, `CollectedRelicDTO`, `ClaimedRareRelicDTO`, `HomeTierInfoDTO`, `PlayerProfile`), `Resources` inventory arithmetic/clamping, and `StructureBlueprints`.
* `internal/geo/` — H3 Resolution 10 / 7 wrappers (`LatLngToCell`, `ParentCell`, `GridDisk`, `GridDistance`, `CellBoundary`, `HaversineMeters`).
* `internal/eventbus/` — `Bus` interface and thread-safe `InMemoryBus` with per-subscriber error isolation.
* `internal/auth/` — Bcrypt password hashing, 7-day HS256 JWT generation/parsing, and Chi auth middleware.
* `internal/service/` — Business logic & atomic PostgreSQL transactions:
  * `auth_service.go` — Registration (auto-joining `'settlers'`), login, and `ChangePassword`.
  * `shares.go` — `structure_shares` maintenance scoring (`wood + stone + food + (granary_food_fed * 1.5)`), Steward designation, `+20%` Steward harvest bonus helpers, `50%` Steward Citizen Science split across covering hexes, inactive-first Famine share deduction, and 30-day `50%` share regression math.
  * `home.go` — 4-tier Home Hut upgrades (`UpgradeHome`), Relic Display Slotting (`SlotRelic` with 24h swap cooldown), deterministic Relic buff derivation (`DeriveRelicBuff`), and active buff / Wayfarer's Beacon Era multiplier helpers.
  * `frontier.go` — Frontier edge (`GridDisk(cell, 3)`) directional bbox calculation (`ComputeFrontierExpansion`), startup `EnsureFrontierFlagsPopulated`, overlap deduplication, and `map_expansion_jobs` enqueueing on completed Watchtowers/Outposts.
  * `territory.go` — Pure BFS connected-territory evaluator (`EvaluatePlayerTerritory`) + PostGIS `ST_Union` polygon loader (`loadPlayerTerritory`, driven by positive `structure_shares` stakes).
  * `economy_service.go` — Territory Population calculation (`max(1, floor(unique_active_vision_hexes / 12))`), Granary capacity/upkeep (`0.15 Food/Citizen/hr`), hourly Citizen Science/Era output distribution (with `50%` Steward cuts), 48h Famine grace + inactive-first frontier decay, daily 30-day inactivity regression (`StructureRegressed`), and periodic `ExpireMarketListings` escrow refunds.
  * `markets.go` — Single-row `economy_config`, `coin_ledger`, `daily_coin_mint` soft tapers (`5→3→1→0` per 20F/day on Granary deposits, NPC daily till cap clamping), `annotateHexMarketEligibility`, `MarketService` P2P listings / buy (`max(1, floor(price * tax_pct))` Steward tax) / cancel / `CollectTax` / NPC buy & sell, and `ExpireMarketListings`.
  * `relic_catalog.go` — Canonical 31-relic sprite registry (`RelicCatalog`), deterministic MD5 `DeterministicRelicSpriteKey` lookup, landmark provenance title formatter (`FormatRelicTitle`), and startup `EnsureFindingSpriteKeys` backfill.
  * `world_service.go` — `Bootstrap` & `UpdateLocation` returning `territory`, `faction_economy`, `available_relics`, `slotted_relics`, `collected_relics`, `claimed_rare_relics`, `home_tier`, and Steward/share metadata, custom Shroud memory + Level 2 Neighborhood Stride + Level 4 Wayfarer's Beacon, `HarvestHex` (with Steward & Relic bonuses), and reset orchestration via `reset.go`.
  * `reset.go` — Pure post-reset Granary calculation (`ComputePostResetGranary`), Steward `builder_id` transfer (`PickReplacementBuilder`), and teammate Market escrow refund helper (`refundMarketListingsForRemoval`).
  * `finding_service.go` — Atomic `exclusive` and `per_player` finding claims (inserting `finding_claims` for both and returning `sprite_key`, `relic_title`, `landmark_name`, and `kind`).
  * `structure_service.go` — Immediate Home Hut (`hut`, delegating to `PlaceHome`) and chartered Market (`market`, `k<=2` commercial & `k>3` spacing), farmland-only Polder Farms (`farm`), connected-territory co-op construction (supporting Level 2+ Home Remote Logistics + `+10 Coins` Co-op Caravan completion bonus), `HarvestFarm` (with Steward & Relic bonuses), and `DepositFood` (recording `granary_food_fed` shares & soft-tapered Coins).
  * `structure_lifecycle.go` — Flexible shared Home Hut placement (`PlaceHome`, `k <= 2` or `<= 150m`), `CancelBlueprint` (100% multi-contributor refund), `DemolishStructure` (25% refund + Relic return), `PutStructureForSale` / `CancelStructureSale` / `BuyStructure` (50% sole-funded buyout), and `RelocateStructure` (`k <= 2`, `15` Coin fee, self-excluding Market spacing check).
* `internal/httpapi/` — JSON request decoding, `AppError` mapping, embedded landing page (`landing.go`, `web/index.html`, `web/releases.json`, `web/assets/*.png`) at `/` and `/assets/{file}`, public APK download (`/download/civgeo.apk`), public app version metadata (`/api/v1/app/version` reading `output-metadata.json`), self-hosted Minish Cap raster tile & place-label endpoints (`/tiles/{z}/{x}/{y}.png`, `/tiles/places.geojson`), Market endpoints (`/api/v1/markets/{structure_id}/*`), authenticated world/account/home routes, and authenticated game endpoints.

## Running Unit Tests

```bash
docker run --rm -v "$PWD/server:/src" -w /src golang:1.23-bookworm go test -v ./...
```
