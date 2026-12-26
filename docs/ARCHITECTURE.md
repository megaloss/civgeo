# Solution Architecture

**CivGeo** is a co-op geolocation strategy mobile game (inspired by classic 4X builders) mapped onto the real world using **H3 Resolution 10** hexagons (~65m edges) and OpenStreetMap data, starting in **Pijnacker – Delft (NL)**.

## High-Level Topology

```text
┌───────────────────────────┐         HTTPS          ┌────────────────────────┐
│ Android Client (Kotlin)   │ ─────────────────────► │ Reverse Proxy / HTTPS  │
│ - Jetpack Compose UI      │                        │ https://civ.example.com│
│ - MapLibre local GeoJSON  │ ◄───────────────────── │                        │
│ - FusedLocationProvider   │      Stateless JSON    └───────────┬────────────┘
└───────────────────────────┘                                    │ HTTP :8080
                                                                 ▼
┌───────────────────────────┐                        ┌────────────────────────┐
│ Geofabrik .osm.pbf        │                        │ Go Game API (chi/pgx)  │
│ (zuid-holland-latest)     │                        │ - JWT Auth & AntiCheat │
└─────────────┬─────────────┘                        │ - Strict H3 Fog        │
              │                                      │ - Atomic Claim Engine  │
              ▼                                      │ - Co-op Structures     │
┌───────────────────────────┐     SQL Upsert         │ - In-Memory EventBus   │
│ Python OSM Importer       │ ─────────────────────► └───────────┬────────────┘
│ (osmium + shapely + h3)   │       hexes/findings               ▼
└───────────────────────────┘                        ┌────────────────────────┐
                                                     │ PostgreSQL + PostGIS   │
                                                     │ hexes/findings/claims  │
                                                     │ structures/events      │
                                                     └────────────────────────┘
```

## Core Architectural Decisions

### 1. Spatial Grid: Uber H3 Resolution 10 + Res 7 Buckets
* **Playable hexes (`res = 10`)**: Each hexagon has ~65m edges (~0.015 km²). A typical walk reveals new hexes every 1–2 minutes while keeping parks, canals, and neighborhoods distinct.
* **Spatial buckets (`res = 7`)**: Stored in `hexes.parent_h3` and `region_events.parent_h3`. Delta sync queries and nearby-player lookups operate on a `k=1` disk of Res 7 buckets instead of scanning the entire world table.
* **Region expansion**: Regions are server-side bounding boxes in `regions` whose hexes share a global H3 index space. Region names, bounds, and IDs stay internal and are never sent to clients. Adding Delft South, Zoetermeer, or Den Haag requires zero schema changes.

### 2. Stateless HTTP + Cursor Delta Sync (No WebSockets)
* Walking outdoors causes frequent Wi-Fi ↔ 4G/5G handoffs and app backgrounding. Stateful WebSockets add reconnect complexity and server affinity without helping a turn/action-paced game.
* Clients send periodic `POST /api/v1/location` heartbeats carrying `since_seq`. The server responds with newly revealed hexes, nearby claimable findings, nearby structures, hex-snapped nearby players, and spatial `region_events` where `seq > since_seq`. Bootstrap always starts the delta cursor at zero. Location advances only to the last event actually returned (or retains the request cursor on an empty page), never to the global high-water mark. Known-type and visibility filters run before the 200-row page limit; later requests resume from the returned cursor.

### 3. Conflict-Free Claims via Atomic SQL (Not an Event Broker)
* **Exclusive landmarks (`rare_relic`)**: Claimed with `UPDATE findings SET claimed_by = $1, claimed_at = now() WHERE id = $2 AND claim_mode = 'exclusive' AND claimed_by IS NULL`. PostgreSQL row locks guarantee exactly one winner (`200 OK`) and immediate `409 Conflict` for others.
* **Co-op friendly nodes (`ancient_ruin`, `resource_cache`)**: Enforced by `INSERT INTO finding_claims (finding_id, player_id) ... ON CONFLICT DO NOTHING`, allowing friends walking together to each loot once without racing.
* **Co-op structure contributions**: `StructureService.Contribute` locks rows in a deterministic order (`structures` → `players` via `SELECT ... FOR UPDATE`), clamps offered resources to remaining need, and marks `active` atomically when complete.

### 4. Event-Driven Decoupling (`EventBus` + `region_events`)
* Core state mutations commit atomically in PostgreSQL first, appending spatial events to `region_events` inside the same transaction (transactional outbox pattern).
* After commit, events are dispatched onto the `eventbus.Bus` interface (implemented by `InMemoryBus` in v1). When scaling to multiple API nodes, `InMemoryBus` can be swapped for NATS JetStream or Redis Streams without changing service logic.

### 5. Server-Authoritative Era Progress
* Era thresholds and rewards live in the Go service. Score-awarding transactions grant all newly crossed era rewards atomically with `player_era_rewards` claim rows (`ON CONFLICT DO NOTHING`). The Python frontier worker uses the same permanent claim table and transaction rule.
* `PlayerProfile.era_progress` supplies current era, next threshold, and progress to Android. Login reconciles unclaimed rewards for existing accounts before loading the returned profile. Bootstrap is read-only and never grants catch-up rewards.
* Claim rows survive Account Reset while `era_score` returns to `0`, so resetting and crossing old thresholds again cannot grant duplicate resources.

### 6. Co-Op First, Territory-Ready Data Model
* All players currently join the default `'settlers'` faction (`factions` table), sharing active Watchtower/Outpost/Monument vision and contributing to shared builds.
* `faction_id` and `hexes.owner_faction_id` (populated when an `outpost` completes) are already modeled so competitive factions and territory capture can be enabled later without schema migrations.

### 7. Privacy & Anti-Cheat Safeguards
* **No raw GPS leaks**: `nearby_players` returns only the coarse `last_h3` hex center (`center_lat`, `center_lon`), never raw player coordinates, and revalidating players are omitted.
* **Safe public POIs**: The OSM importer filters out `access=private`/`no`, motorways/trunks, and water hexes.
* **Verified movement**: Raw GPS baselines (`last_reported_*`) are separate from gameplay coordinates (`last_h3`, `last_lat`, `last_lon`, `verified_location_at`). The first report earns nothing. Subsequent reports use server elapsed time, speed/H3 checks, cumulative noise handling, a **30-second** cadence limit, and a **12 m/s × elapsed-time** displacement cap. Accepted movement must earn positive walking/cycling credit before discoveries, rewards, nearby data, or verified-location updates occur. Existing players validate against their trusted anchor and onboarding against its original raw baseline; stale/zero-credit reports set `location_revalidation_required`, and only a nearby reward-free fix can clear it. Revalidation refreshes clocks but never anchor/baseline coordinates or the interaction disk; only accepted movement changes those positions. A shared freshness predicate requires a complete verified fix no older than **10 minutes** for profile coordinates, placement data, proximity actions, and nearby presence (covered Remote Logistics excepted). Password-confirmed `POST /api/v1/account/location-recovery` clears only location trust and restarts normal onboarding without changing gameplay progress, including for legacy players away from their old raw anchor. Migration `015_verified_location.sql` preserves legacy raw/away clocks but clears inherited gameplay trust.
* **Strict fog transport and rendering**: Public raster/place routes do not exist. Authenticated bootstrap returns known hexes only, with no region metadata. A fog/shrouded hex wire object contains exactly `h3_index`, `boundary`, and `visibility`; only active hexes may contain terrain type/color, center, or gameplay fields. Android uses a neutral local background, active-only terrain fills, and 100%-opaque fog/shroud polygons. It has no raster sources, place labels, remote map-data URLs, or map-detail disk cache. Bootstrap replaces the hex map; location replaces whole cached hex objects and purges dependent details when a hex becomes inactive. Resume and periodic visible-map refreshes remove expired terrain.
* **Server-authoritative shroud**: One active-cell set (recent personal discoveries plus connected faction vision) authorizes hex details, structures/contributors, territory zones/boundaries, findings, nearby players, and H3-bearing events. Hidden structures are omitted from bootstrap and location JSON; location deltas require accepted movement. Existing structure/Market/lifecycle/harvest/finding actions also require active-cell authorization, independently of GPS proximity. Covered hidden Remote Logistics may commit with an empty `{}` response; all other hidden physical actions return `403 structure_hidden`. Outward territory zones/rings/boundaries fail closed when any covered cell is hidden, and Market hint flags use only visible sources; action validation uses the complete server-side graph. Events without an H3 are actor-private. Every returned event payload is rebuilt from a per-event-type public whitelist, excluding actor/structure/finding/job IDs, usernames, contributor lists, and unknown fields even on visible cells. Known-type and visibility filters run before the 200-row cursor limit. Android independently filters active-only overlays and cached structures, but is not the security boundary. Faction-economy totals remain faction-wide aggregates.
* **Configuration & flood control**: Production requires a unique random 32+ character `JWT_SECRET`; known defaults fail startup. `DEV_MODE=true` requires `APP_ENV=development`. Public static, health, and download/version routes have separate per-IP limits, with health/file work behind the limiter. Auth routes have per-IP limits and protected GET/POST routes have per-player/per-route token buckets. JWTs carry an `auth_epoch` checked against PostgreSQL after flood limiting; password change increments it atomically and returns a replacement token, revoking all older tokens. Migration `016_auth_epochs.sql` starts legacy accounts at epoch 1 so pre-epoch tokens are revoked once. Forwarded IPs require `TRUSTED_PROXY_CIDRS`. If every forwarding hop is trusted, the limiter uses the immediate trusted peer rather than an unverified client-supplied leftmost address; `X-Real-IP` is never trusted as a fallback. Each limiter holds at most 4,096 distinct key buckets; additional identities share one bounded overflow bucket. Idle buckets expire after 10 minutes, with cleanup running at most once per minute on both allowed and denied requests. Multi-replica deployments need proxy-side or shared limits too.
