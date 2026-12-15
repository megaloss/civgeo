# Solution Architecture

**CivGeo** is a co-op geolocation *Civilization*-inspired mobile game mapped onto the real world using **H3 Resolution 10** hexagons (~65m edges) and OpenStreetMap data, starting in **Pijnacker – Delft (NL)**.

## High-Level Topology

```text
┌───────────────────────────┐         HTTPS          ┌────────────────────────┐
│ Android Client (Kotlin)   │ ─────────────────────► │ Reverse Proxy / HTTPS  │
│ - Jetpack Compose UI      │                        │ https://civ.example.com│
│ - MapLibre Native SDK     │ ◄───────────────────── │                        │
│ - FusedLocationProvider   │      Stateless JSON    └───────────┬────────────┘
└───────────────────────────┘                                    │ HTTP :8080
                                                                 ▼
┌───────────────────────────┐                        ┌────────────────────────┐
│ Geofabrik .osm.pbf        │                        │ Go Game API (chi/pgx)  │
│ (zuid-holland-latest)     │                        │ - JWT Auth & AntiCheat │
└─────────────┬─────────────┘                        │ - H3 Fog-of-War        │
              │                                      │ - Atomic Claim Engine  │
              ▼                                      │ - Co-op Structures     │
┌───────────────────────────┐     SQL Upsert         │ - In-Memory EventBus   │
│ Python OSM Importer       │ ─────────────────────► │ - Minish Cap Tile Host │
│ (osmium + shapely + h3    │                        │   (/tiles/{z}/{x}/{y}) │
│  + Minish Cap tiles.py)   │ ──► ./tiles/*.png      └───────────┬────────────┘
└───────────────────────────┘                                    ▼
                                                     ┌────────────────────────┐
                                                     │ PostgreSQL 16 + PostGIS│
                                                     │ - hexes, discoveries   │
                                                     │ - findings, claims     │
                                                     │ - structures, events   │
                                                     └────────────────────────┘
```

## Core Architectural Decisions

### 1. Spatial Grid: Uber H3 Resolution 10 + Res 7 Buckets
* **Playable tiles (`res = 10`)**: Each hexagon has ~65m edges (~0.015 km²). A typical walk reveals new tiles every 1–2 minutes while keeping parks, canals, and neighborhoods distinct.
* **Spatial buckets (`res = 7`)**: Stored in `hexes.parent_h3` and `region_events.parent_h3`. Delta sync queries and nearby-player lookups operate on a `k=1` disk of Res 7 buckets instead of scanning the entire world table.
* **Region expansion**: Regions are just bounding boxes in `regions` whose tiles share a global H3 index space. Adding Delft South, Zoetermeer, or Den Haag requires zero schema changes.

### 2. Stateless HTTP + Cursor Delta Sync (No WebSockets)
* Walking outdoors causes frequent Wi-Fi ↔ 4G/5G handoffs and app backgrounding. Stateful WebSockets add reconnect complexity and server affinity without helping a turn/action-paced game.
* Clients send periodic `POST /api/v1/location` heartbeats carrying `since_seq`. The server responds with newly revealed hexes, nearby claimable findings, nearby structures, hex-snapped nearby players, and spatial `region_events` where `seq > since_seq`.

### 3. Conflict-Free Claims via Atomic SQL (Not an Event Broker)
* **Exclusive landmarks (`rare_relic`)**: Claimed with `UPDATE findings SET claimed_by = $1, claimed_at = now() WHERE id = $2 AND claim_mode = 'exclusive' AND claimed_by IS NULL`. PostgreSQL row locks guarantee exactly one winner (`200 OK`) and immediate `409 Conflict` for others.
* **Co-op friendly nodes (`ancient_ruin`, `resource_cache`)**: Enforced by `INSERT INTO finding_claims (finding_id, player_id) ... ON CONFLICT DO NOTHING`, allowing friends walking together to each loot once without racing.
* **Co-op structure contributions**: `StructureService.Contribute` locks rows in a deterministic order (`structures` → `players` via `SELECT ... FOR UPDATE`), clamps offered resources to remaining need, and marks `active` atomically when complete.

### 4. Event-Driven Decoupling (`EventBus` + `region_events`)
* Core state mutations commit atomically in PostgreSQL first, appending spatial events to `region_events` inside the same transaction (transactional outbox pattern).
* After commit, events are dispatched onto the `eventbus.Bus` interface (implemented by `InMemoryBus` in v1). When scaling to multiple API nodes, `InMemoryBus` can be swapped for NATS JetStream or Redis Streams without changing service logic.

### 5. Co-Op First, Territory-Ready Data Model
* All players currently join the default `'settlers'` faction (`factions` table), sharing active Watchtower/Outpost/Monument vision and contributing to shared builds.
* `faction_id` and `hexes.owner_faction_id` (populated when an `outpost` completes) are already modeled so competitive factions and territory capture can be enabled later without schema migrations.

### 6. Privacy & Anti-Cheat Safeguards
* **No raw GPS leaks**: `nearby_players` returns only the coarse `last_h3` hex center (`center_lat`, `center_lon`), never raw player coordinates.
* **Safe public POIs**: The OSM importer filters out `access=private`/`no`, motorways/trunks, and water hexes.
* **Movement & accuracy validation**: When `DEV_MODE=false`, `UpdateLocation` rejects coarse GPS (`accuracy_m > MAX_ACCURACY_M`) and impossible travel speeds (`> MAX_SPEED_MPS`). `DEV_MODE=true` enables the Android **Walk Sim** mode for desk testing.
