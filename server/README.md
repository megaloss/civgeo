# Go Game API Server (`server/`)

Stateless HTTP/JSON game server built with Go 1.23, `chi/v5`, `pgx/v5`, and `uber/h3-go/v4` (CGo bindings).

## Package Layout

* `cmd/api/main.go` — Configuration loading, PostgreSQL connection & automatic migration execution, `InMemoryBus` wiring, 5-minute background `EconomyService.RunTicker`, and graceful HTTP shutdown.
* `internal/config/` — Reads `DATABASE_URL`, `JWT_SECRET`, `PORT`, `DEV_MODE`, `VISION_RADIUS`, `INTERACTION_RADIUS`, `MAX_ACCURACY_M`, `MAX_SPEED_MPS`, `APK_FILE_PATH`, `TILES_DIR`, and `BUILD_RADIUS_{HUT,FARM,WATCHTOWER,OUTPOST,MONUMENT}`.
* `internal/db/` — `pgxpool` setup and `//go:embed migrations/*.sql` startup migration runner tracked in `schema_migrations` (`001`–`008`).
* `internal/domain/` — Shared DTOs (`FactionEconomyDTO`, `TerritoryDTO`, `TerritoryZoneDTO`, `StructureDTO`, `StructureShareDTO`, `PlayerProfile`), `Resources` inventory arithmetic/clamping, and `StructureBlueprints`.
* `internal/geo/` — H3 Resolution 10 / 7 wrappers (`LatLngToCell`, `ParentCell`, `GridDisk`, `GridDistance`, `CellBoundary`, `HaversineMeters`).
* `internal/eventbus/` — `Bus` interface and thread-safe `InMemoryBus` with per-subscriber error isolation.
* `internal/auth/` — Bcrypt password hashing, 7-day HS256 JWT generation/parsing, and Chi auth middleware.
* `internal/service/` — Business logic & atomic PostgreSQL transactions:
  * `auth_service.go` — Registration (auto-joining `'settlers'`), login, and `ChangePassword`.
  * `shares.go` — `structure_shares` maintenance scoring (`wood + stone + food + (granary_food_fed * 1.5)`), Steward designation, `+20%` Steward harvest bonus helpers, `50%` Steward Citizen Science split across covering hexes, inactive-first Famine share deduction, and 30-day `50%` share regression math.
  * `territory.go` — Pure BFS connected-territory evaluator (`EvaluatePlayerTerritory`) + PostGIS `ST_Union` polygon loader (`loadPlayerTerritory`, driven by positive `structure_shares` stakes).
  * `economy_service.go` — Territory Population calculation (`max(1, floor(unique_active_vision_hexes / 12))`), Granary capacity/upkeep (`0.15 Food/Citizen/hr`), hourly Citizen Science/Era output distribution (with `50%` Steward cuts), 48h Famine grace + inactive-first frontier decay, and daily 30-day inactivity regression (`StructureRegressed`).
  * `world_service.go` — `Bootstrap` & `UpdateLocation` returning `territory`, `faction_economy`, and Steward/share metadata, 72h shroud state, `HarvestHex` (with Steward `+20%` harvest bonus), and share-safe `ResetPlayerProgress`.
  * `finding_service.go` — Atomic `exclusive` and `per_player` finding claims.
  * `structure_service.go` — Immediate Home Hut (`hut`), farmland-only Polder Farms (`farm`), connected-territory co-op construction (`watchtower`/`outpost`/`monument`), `HarvestFarm` (with Steward `+20%` bonus), and `DepositFood` (recording `granary_food_fed` shares).
* `internal/httpapi/` — JSON request decoding, `AppError` mapping, embedded landing page (`landing.go`, `web/index.html`, `web/assets/*.png`) at `/` and `/assets/{file}`, public APK download (`/download/civgeo.apk`), public app version metadata (`/api/v1/app/version` reading `output-metadata.json`), self-hosted Minish Cap raster tile & place-label endpoints (`/tiles/{z}/{x}/{y}.png`, `/tiles/places.geojson`), authenticated world/account routes (`/api/v1/account/password`, `/api/v1/account/reset`), and authenticated game endpoints.

## Running Unit Tests

```bash
docker run --rm -v "$PWD/server:/src" -w /src golang:1.23-bookworm go test -v ./...
```
