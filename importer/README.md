# OSM-to-H3 World Importer (`importer/`)

Python 3.12 tool that converts OpenStreetMap data into **H3 Resolution 10** hexes, Civ terrain yields, and safe public findings in PostgreSQL/PostGIS.

## Data Sources

* **`pbf` (default for `pijnacker-delft`)**: Downloads and caches `zuid-holland-latest.osm.pbf` from Geofabrik in `importer/cache/`, clips to the region bounding box via `osmium extract`, and streams ways/areas/nodes with `pyosmium`.
* **`overpass`**: Queries Overpass API mirrors with local JSON caching (`--source overpass`).
* **`demo`**: Deterministic offline dataset for Pijnacker–Delft (`--offline-demo` / `--source demo`).

## Terrain Classification & Fixed Resource Nodes (~1 in 8–9 Hexes)

Plain hexes carry zero `base_yields` (`EMPTY_YIELDS`) and cannot be harvested. Roughly **1 in 8–9 hexes** (`340` of `2,849` in Pijnacker–Delft, including `112` `tree_oak`/`tree_pine` nodes, spaced `>= 2` hexes apart and never overlapping Findings) permanently receives a deterministic (`hashlib.sha256`) `resource_node`:

| Terrain | Matched OSM Tags | Assigned Nodes & Yields (`F / W / S / Sci`) |
| :--- | :--- | :--- |
| `water` | `natural=water/bay`, `landuse=basin/reservoir`, `waterway=river/canal/stream/drain` | `food_fish` (only if adjacent to a non-water bank; server rolls random luck catch) |
| `forest` | `natural=wood/wetland/scrub`, `landuse=forest` | `tree_oak` (`1 / 5 / 0 / 0`), `tree_pine` (`0 / 6 / 0 / 0`), `food_berries` (`5 / 0 / 0 / 0`) |
| `park` | `leisure=park/nature_reserve/garden/playground/pitch`, `landuse=recreation_ground/village_green/allotments` | `tree_oak`, `tree_pine`, `food_berries`, or `civic_study` (`0 / 0 / 0 / 4`) |
| `farmland` | `landuse=farmland/farmyard/meadow/grass/orchard/greenhouse_horticulture`, `natural=grassland` | `food_wheat` (`6`), `food_cow` (`6`), `food_berries` (`5`), `tree_oak`, or `civic_study` |
| `urban` | `landuse=residential/commercial/industrial/retail/civic/institutional` | `rock_boulder` (`5`), `rock_quarry` (`6`), `tree_oak` (pocket groves), or `civic_study` (`library`/`school`/`university`/`college`/`place_of_worship`) |
| `grassland` | Default fallback | `food_cow`, `food_berries` |

## Finding Rules

* Excludes `access=private/no`, `highway=motorway/trunk`, and water hexes.
* **Res 8 Density Balancing (3–5× Sparser)**:
  * Thins dense historic areas (e.g., Delft) to at most **1–2 findings per H3 Res 8 sector** with `grid_distance >= 4` H3 Res 10 hexes between any two findings (keeping the highest-priority named landmark first).
  * Fills sparse non-water Res 8 sectors with no OSM POI (e.g., Pijnacker, Delfgauw, polders) with up to **1 deterministic terrain-matched `resource_cache`** (`Timber Grove`, `Polder Granary`, `Traveler's Camp`, `Old Stone Yard`, `Wayfarer's Cache`).
* Historic/tourism POIs generate `ancient_ruin` (`per_player`) and every 4th landmark generates `rare_relic` (`exclusive`), each deterministically assigned one of 31 collectible `sprite_key` entries (`assign_finding_sprite_key` in `importer/db.py` matching SQL migration `011`). Parks/amenities generate `resource_cache` (`per_player`).

## Running & Testing

```bash
# Build & run unit tests
docker compose --profile tools build osm-importer
docker compose --profile tools run --rm --no-deps --entrypoint python osm-importer -m unittest discover -s tests -v

# Import real Pijnacker-Delft PBF and prune stale unclaimed findings
docker compose --profile tools run --rm osm-importer --prune-region-findings

# Run continuous frontier map expansion worker (polled every 30s in docker-compose.yml)
docker compose up -d --build expansion-worker

# Re-sync hexes.is_commercial (curated OSM shop tags only) from cached .osm.pbf
docker exec civ-expansion-worker-1 python3 -m importer.backfill_commercial --pbf-file /app/cache/zuid-holland-latest.osm.pbf

# Re-sync hexes.has_public_path (public walkable/cyclable OSM ways) from cached .osm.pbf
docker exec civ-expansion-worker-1 python3 -m importer.backfill_public_paths --pbf-file /app/cache/zuid-holland-latest.osm.pbf
```

## Public-Path Flagging (`hexes.has_public_path`)

`is_public_path_tags()` in `importer/hexgen.py` flags hexes intersecting publicly accessible walkable/cyclable OSM ways (`PUBLIC_PATH_HIGHWAYS`: `footway`, `pedestrian`, `path`, `cycleway`, `living_street`, `residential`, `unclassified`, `tertiary`, `secondary`, `service`), excluding restricted `access` (`private`, `no`, `customers`, `military`, `restricted`), restricted `foot` (`no`, `private`), private `service` (`driveway`, `parking_aisle`, `emergency_access`), and `indoor=yes`. `importer/pathgraph.py` also contracts those exact ways into the junction-to-junction `public_path_nodes` / `public_path_edges` graph (full polyline `coords` + Haversine `length_m`) so Expedition Trails route strictly along real streets, trails, and bridges. Both `worker.py` (frontier expansions) and `backfill_public_paths.py` maintain `has_public_path` and the path graph.

## Commercial / Shop Hex Flagging (`hexes.is_commercial`)

`is_commercial_tags()` in `importer/hexgen.py` flags hexes intersecting curated OSM `shop` POIs/polygons only (`COMMERCIAL_SHOPS`: `supermarket`, `convenience`, `mall`, `department_store`, `bakery`, `greengrocer`, `butcher`, `chemist`, `clothes`, `books`, `general`) so the API can validate Market placement (`k <= 2`). Broad `building=commercial/retail`, `landuse=commercial/retail`, and `amenity=marketplace` tags no longer qualify. `backfill_commercial.py` performs an atomic full re-sync (`SET is_commercial = (h3_index = ANY(%s))`) to clear stale non-shop flags. Pure shop/marketplace POIs never generate findings.

## Dynamic Frontier Worker (`importer/worker.py`)

Polls `map_expansion_jobs` under PostgreSQL advisory lock (`pg_try_advisory_lock`), extracts the adjacent ~2×2 km sector from cached `zuid-holland-latest.osm.pbf`, appends new hexes/findings (`expand_region_bounds=True` via `LEAST`/`GREATEST`), recomputes `hexes.is_frontier`, awards `+50 Era Score` to triggering structure contributors, grants any due Pioneer/Founder rewards in the same transaction, and emits `FrontierExpanded` into `region_events`. Permanent claim marks prevent duplicate rewards after reset.

## Authenticated fog-masked tile policy

`importer/tiles.py` generates painted cel-art raster tiles (`z11–z17`) and `places.geojson` into `./tiles` (both during manual import and inside `expansion-worker`). **Public `/tiles/*` routes remain removed (`404`).** The Go API mounts `./tiles` read-only and serves `/api/v1/tiles/{z}/{x}/{y}.png` and `/api/v1/tiles/places.geojson` exclusively behind JWT + session-epoch authentication, masking every pixel outside the viewer's active vision to opaque `#D8D2C4` fog and filtering place labels to active cells.
