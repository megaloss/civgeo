from dataclasses import dataclass, replace
import hashlib
from typing import Any

import h3
from shapely.geometry import LineString, Polygon
from shapely.strtree import STRtree

from importer.config import RegionConfig

EMPTY_YIELDS: dict[str, int] = {"food": 0, "wood": 0, "stone": 0, "science": 0}

RESOURCE_NODE_YIELDS: dict[str, dict[str, int]] = {
    "tree_oak": {"food": 1, "wood": 5, "stone": 0, "science": 0},
    "tree_pine": {"food": 0, "wood": 6, "stone": 0, "science": 0},
    "rock_boulder": {"food": 0, "wood": 0, "stone": 5, "science": 0},
    "rock_quarry": {"food": 0, "wood": 0, "stone": 6, "science": 0},
    "food_wheat": {"food": 6, "wood": 0, "stone": 0, "science": 0},
    "food_cow": {"food": 6, "wood": 0, "stone": 0, "science": 0},
    "food_berries": {"food": 5, "wood": 0, "stone": 0, "science": 0},
    "food_fish": {"food": 4, "wood": 0, "stone": 0, "science": 0},
    "civic_study": {"food": 0, "wood": 0, "stone": 0, "science": 4},
}

CIVIC_STUDY_AMENITIES = {"library", "school", "university", "college", "place_of_worship"}
EDUCATION_ONLY_AMENITIES = {"school", "university", "college"}

COMMERCIAL_SHOPS = {
    "supermarket", "convenience", "mall", "department_store",
    "bakery", "greengrocer", "butcher", "chemist", "clothes", "books", "general",
}
COMMERCIAL_AMENITIES = {"marketplace"}


def is_commercial_tags(tags: dict[str, str]) -> bool:
    """Return True if OSM tags indicate an eligible shop for Market placement."""
    return tags.get("shop", "") in COMMERCIAL_SHOPS

TERRAIN_YIELDS: dict[str, dict[str, int]] = {
    "forest": EMPTY_YIELDS,
    "water": EMPTY_YIELDS,
    "park": EMPTY_YIELDS,
    "farmland": EMPTY_YIELDS,
    "urban": EMPTY_YIELDS,
    "grassland": EMPTY_YIELDS,
}

TERRAIN_PRIORITY: dict[str, int] = {
    "water": 5,
    "forest": 4,
    "park": 3,
    "urban": 2,
    "farmland": 1,
    "grassland": 0,
}

WATERWAY_TYPES = {"river", "canal", "stream", "drain"}
EXCLUDED_ACCESS = {"private", "no"}
EXCLUDED_HIGHWAYS = {"motorway", "motorway_link", "trunk", "trunk_link"}

PUBLIC_PATH_HIGHWAYS = {
    "footway",
    "pedestrian",
    "path",
    "cycleway",
    "living_street",
    "residential",
    "unclassified",
    "tertiary",
    "secondary",
    "service",
}
RESTRICTED_ACCESS_VALUES = {"private", "no", "customers", "military", "restricted"}
RESTRICTED_FOOT_VALUES = {"no", "private"}
EXCLUDED_SERVICE_TYPES = {"driveway", "parking_aisle", "emergency_access"}


def is_public_path_tags(tags: dict[str, str]) -> bool:
    """Return True if OSM tags indicate a publicly accessible walkable or cyclable way."""
    highway = tags.get("highway", "")
    if highway not in PUBLIC_PATH_HIGHWAYS:
        return False
    if tags.get("access", "") in RESTRICTED_ACCESS_VALUES:
        return False
    if tags.get("foot", "") in RESTRICTED_FOOT_VALUES:
        return False
    if highway == "service" and tags.get("service", "") in EXCLUDED_SERVICE_TYPES:
        return False
    if tags.get("indoor", "") == "yes":
        return False
    return True

FINDING_PRIORITY: dict[str, int] = {
    "rare_relic": 3,
    "ancient_ruin": 2,
    "resource_cache": 1,
}

RES_SECTOR = 9
RES_FINDING_SECTOR = 8
MAX_FINDINGS_PER_RES8 = 2
MIN_FINDING_HEX_DISTANCE = 4

PROCEDURAL_CACHES: dict[str, tuple[str, dict[str, int]]] = {
    "forest": ("Timber Grove", {"food": 4, "wood": 16, "stone": 2, "science": 2}),
    "farmland": ("Polder Granary", {"food": 16, "wood": 4, "stone": 2, "science": 2}),
    "park": ("Traveler's Camp", {"food": 10, "wood": 10, "stone": 4, "science": 4}),
    "urban": ("Old Stone Yard", {"food": 4, "wood": 4, "stone": 14, "science": 4}),
    "grassland": ("Wayfarer's Cache", {"food": 10, "wood": 10, "stone": 4, "science": 2}),
}

PROCEDURAL_TERRAIN_PREFERENCE: dict[str, int] = {
    "park": 5,
    "forest": 4,
    "farmland": 3,
    "urban": 2,
    "grassland": 1,
}


@dataclass(frozen=True)
class HexRecord:
    h3_index: str
    parent_h3: str
    region_id: str
    terrain_type: str
    base_yields: dict[str, int]
    center_lat: float
    center_lon: float
    wkt_polygon: str
    resource_node: str | None = None
    is_commercial: bool = False
    has_public_path: bool = False


@dataclass(frozen=True)
class FindingRecord:
    h3_index: str
    kind: str
    claim_mode: str
    title: str
    osm_id: str
    reward: dict[str, int]
    lat: float
    lon: float


def classify_terrain(tags: dict[str, str]) -> str | None:
    """Map OSM tags (including Dutch landuse tags) to a Civ terrain_type."""
    natural = tags.get("natural", "")
    landuse = tags.get("landuse", "")
    leisure = tags.get("leisure", "")
    waterway = tags.get("waterway", "")

    if (
        natural in {"water", "bay"}
        or landuse in {"basin", "reservoir"}
        or waterway in WATERWAY_TYPES
        or "water" in tags
    ):
        return "water"
    if natural in {"wood", "wetland", "scrub"} or landuse == "forest":
        return "forest"
    if leisure in {"park", "nature_reserve", "garden", "playground", "pitch"} or landuse in {
        "recreation_ground",
        "village_green",
        "allotments",
    }:
        return "park"
    if (
        landuse in {"farmland", "farmyard", "meadow", "grass", "orchard", "greenhouse_horticulture"}
        or natural == "grassland"
    ):
        return "farmland"
    if landuse in {"residential", "commercial", "industrial", "retail", "civic", "institutional"}:
        return "urban"
    return None


def _geometry_from_coords(coords: list[dict[str, float]], closed_hint: bool) -> Any | None:
    if len(coords) < 2:
        return None
    pts = [(c["lon"], c["lat"]) for c in coords if "lat" in c and "lon" in c]
    if len(pts) < 2:
        return None

    is_ring = len(pts) >= 4 and (pts[0] == pts[-1] or closed_hint)
    if is_ring:
        if pts[0] != pts[-1]:
            pts.append(pts[0])
        poly = Polygon(pts)
        if not poly.is_valid:
            poly = poly.buffer(0)
        if poly.is_empty:
            return None
        return poly

    line = LineString(pts)
    return line.buffer(0.0002)


def _extract_terrain_features(elements: list[dict[str, Any]]) -> list[tuple[Any, str]]:
    features: list[tuple[Any, str]] = []
    for el in elements:
        tags = el.get("tags") or {}
        terrain = classify_terrain(tags)
        if not terrain:
            continue

        el_type = el.get("type")
        if el_type == "way" and "geometry" in el:
            closed_hint = terrain != "water" or tags.get("natural") == "water"
            geom = _geometry_from_coords(el["geometry"], closed_hint=closed_hint)
            if geom is not None:
                features.append((geom, terrain))
        elif el_type == "relation" and "members" in el:
            for member in el["members"]:
                if member.get("role") == "inner":
                    continue
                if "geometry" in member:
                    geom = _geometry_from_coords(member["geometry"], closed_hint=True)
                    if geom is not None:
                        features.append((geom, terrain))
    return features


def _cell_polygon_lon_lat(cell: str) -> tuple[Polygon, str]:
    boundary = h3.cell_to_boundary(cell)
    ring = [(lon, lat) for lat, lon in boundary]
    ring.append(ring[0])
    poly = Polygon(ring)
    wkt_coords = ", ".join(f"{lon:.7f} {lat:.7f}" for lon, lat in ring)
    return poly, f"POLYGON(({wkt_coords}))"


def generate_world(
    region: RegionConfig, osm_data: dict[str, Any]
) -> tuple[list[HexRecord], list[FindingRecord]]:
    """Generate H3 hex records and findings from Overpass/demo JSON."""
    elements = osm_data.get("elements", [])
    terrain_features = _extract_terrain_features(elements)
    commercial_geoms: list[Any] = []
    public_path_geoms: list[Any] = []
    for el in elements:
        tags = el.get("tags") or {}
        el_type = el.get("type")
        if is_public_path_tags(tags) and el_type == "way" and "geometry" in el:
            pts = [(c["lon"], c["lat"]) for c in el["geometry"] if "lat" in c and "lon" in c]
            if len(pts) >= 2:
                public_path_geoms.append(LineString(pts))
        if not is_commercial_tags(tags):
            continue
        if el_type == "way" and "geometry" in el:
            geom = _geometry_from_coords(el["geometry"], closed_hint=True)
            if geom is not None:
                commercial_geoms.append(geom)
        elif el_type == "relation" and "members" in el:
            for member in el["members"]:
                if member.get("role") == "inner" or "geometry" not in member:
                    continue
                geom = _geometry_from_coords(member["geometry"], closed_hint=True)
                if geom is not None:
                    commercial_geoms.append(geom)
    return generate_world_from_features(
        region,
        terrain_features,
        elements,
        commercial_geoms=commercial_geoms,
        public_path_geoms=public_path_geoms,
    )


def generate_world_from_features(
    region: RegionConfig,
    terrain_features: list[tuple[Any, str]],
    poi_elements: list[dict[str, Any]],
    commercial_geoms: list[Any] | None = None,
    public_path_geoms: list[Any] | None = None,
) -> tuple[list[HexRecord], list[FindingRecord]]:
    """Generate H3 hex records and safe public findings from parsed terrain and POI features."""
    geoms = [f[0] for f in terrain_features]
    terrains = [f[1] for f in terrain_features]
    tree = STRtree(geoms) if geoms else None

    comm_geoms: list[Any] = list(commercial_geoms) if commercial_geoms else []
    comm_cells: set[str] = set()
    path_geoms: list[Any] = list(public_path_geoms) if public_path_geoms else []
    for el in poi_elements:
        tags = el.get("tags") or {}
        if el.get("type") == "public_path" and el.get("geom") is not None:
            path_geoms.append(el["geom"])
            continue
        if not is_commercial_tags(tags):
            continue
        el_geom = el.get("geom")
        if el_geom is not None:
            comm_geoms.append(el_geom)
        coords = _poi_coords(el)
        if coords is not None:
            comm_cells.add(h3.latlng_to_cell(coords[0], coords[1], region.h3_resolution))
    comm_tree = STRtree(comm_geoms) if comm_geoms else None
    path_tree = STRtree(path_geoms) if path_geoms else None

    bbox_poly = h3.LatLngPoly([
        (region.min_lat, region.min_lon),
        (region.min_lat, region.max_lon),
        (region.max_lat, region.max_lon),
        (region.max_lat, region.min_lon),
    ])
    cells = sorted(h3.polygon_to_cells(bbox_poly, region.h3_resolution))

    hex_records: list[HexRecord] = []
    hex_terrain_map: dict[str, str] = {}

    for cell in cells:
        cell_poly, wkt_poly = _cell_polygon_lon_lat(cell)
        center_lat, center_lon = h3.cell_to_latlng(cell)
        parent_h3 = h3.cell_to_parent(cell, 7)

        terrain_type = "grassland"
        if tree is not None:
            candidate_idxs = tree.query(cell_poly)
            scores: dict[str, float] = {}
            for idx in candidate_idxs:
                inter = cell_poly.intersection(geoms[int(idx)])
                if inter.is_empty:
                    continue
                t = terrains[int(idx)]
                scores[t] = scores.get(t, 0.0) + inter.area

            if scores:
                cell_area = cell_poly.area
                best_terrain = max(
                    scores.items(),
                    key=lambda item: (
                        item[1] / cell_area >= 0.15,
                        item[1],
                        TERRAIN_PRIORITY.get(item[0], 0),
                    ),
                )[0]
                terrain_type = best_terrain

        is_comm = cell in comm_cells
        if not is_comm and comm_tree is not None:
            for c_idx in comm_tree.query(cell_poly):
                if cell_poly.intersects(comm_geoms[int(c_idx)]):
                    is_comm = True
                    break

        has_pub_path = False
        if path_tree is not None:
            for p_idx in path_tree.query(cell_poly):
                if cell_poly.intersects(path_geoms[int(p_idx)]):
                    has_pub_path = True
                    break

        hex_terrain_map[cell] = terrain_type
        hex_records.append(
            HexRecord(
                h3_index=cell,
                parent_h3=parent_h3,
                region_id=region.id,
                terrain_type=terrain_type,
                base_yields=dict(TERRAIN_YIELDS[terrain_type]),
                center_lat=center_lat,
                center_lon=center_lon,
                wkt_polygon=wkt_poly,
                is_commercial=is_comm,
                has_public_path=has_pub_path,
            )
        )

    findings = _generate_findings(poi_elements, region.h3_resolution, hex_records, hex_terrain_map)
    hex_records = _assign_resource_nodes(
        hex_records,
        hex_terrain_map,
        poi_elements,
        region.h3_resolution,
        {f.h3_index for f in findings},
    )
    return hex_records, findings


def _poi_coords(el: dict[str, Any]) -> tuple[float, float] | None:
    if "lat" in el and "lon" in el:
        return float(el["lat"]), float(el["lon"])
    geom = el.get("geometry")
    if isinstance(geom, list) and geom:
        lats = [float(p["lat"]) for p in geom if "lat" in p and "lon" in p]
        lons = [float(p["lon"]) for p in geom if "lat" in p and "lon" in p]
        if lats and lons:
            return sum(lats) / len(lats), sum(lons) / len(lons)
    return None


def _generate_findings(
    elements: list[dict[str, Any]],
    resolution: int,
    hex_records: list[HexRecord],
    hex_terrain_map: dict[str, str],
) -> list[FindingRecord]:
    per_hex: dict[str, tuple[FindingRecord, bool]] = {}
    landmark_counter = 0

    for el in elements:
        if el.get("type") in {"commercial_area", "public_path"}:
            continue
        tags = el.get("tags") or {}
        if tags.get("access") in EXCLUDED_ACCESS:
            continue
        if tags.get("highway") in EXCLUDED_HIGHWAYS:
            continue

        coords = _poi_coords(el)
        if coords is None:
            continue
        lat, lon = coords

        cell = h3.latlng_to_cell(lat, lon, resolution)
        terrain = hex_terrain_map.get(cell)
        if terrain is None or terrain == "water":
            continue

        amenity = tags.get("amenity", "")
        is_landmark = bool(tags.get("historic") or tags.get("tourism"))
        is_cache_poi = bool(
            tags.get("leisure") in {"park", "playground", "nature_reserve"}
            or (amenity and amenity not in EDUCATION_ONLY_AMENITIES and amenity not in COMMERCIAL_AMENITIES)
        )
        if not is_landmark and not is_cache_poi:
            continue

        osm_id = f"{el.get('type', 'node')}/{el.get('id')}"
        name = tags.get("name")
        has_real_name = bool(name)

        if is_landmark:
            landmark_counter += 1
            if landmark_counter % 4 == 1:
                kind = "rare_relic"
                claim_mode = "exclusive"
                title = name or "Ancient Relic"
                reward = {"food": 5, "wood": 5, "stone": 15, "science": 20}
            else:
                kind = "ancient_ruin"
                claim_mode = "per_player"
                title = name or "Historic Ruin"
                reward = {"food": 5, "wood": 5, "stone": 10, "science": 12}
        else:
            kind = "resource_cache"
            claim_mode = "per_player"
            title = name or "Supply Cache"
            reward = {"food": 12, "wood": 12, "stone": 5, "science": 2}

        candidate = FindingRecord(
            h3_index=cell,
            kind=kind,
            claim_mode=claim_mode,
            title=title,
            osm_id=osm_id,
            reward=reward,
            lat=lat,
            lon=lon,
        )

        existing = per_hex.get(cell)
        if existing is None or (FINDING_PRIORITY[candidate.kind], has_real_name) > (
            FINDING_PRIORITY[existing[0].kind],
            existing[1],
        ):
            per_hex[cell] = (candidate, has_real_name)

    # Thin dense clusters (e.g., Delft historic center) to at most 1 OSM finding per H3 Res 9 sector.
    per_sector: dict[str, tuple[FindingRecord, bool]] = {}
    for cell in sorted(per_hex):
        cand, has_name = per_hex[cell]
        sector = h3.cell_to_parent(cell, RES_SECTOR)
        best = per_sector.get(sector)
        if best is None or (FINDING_PRIORITY[cand.kind], has_name) > (
            FINDING_PRIORITY[best[0].kind],
            best[1],
        ):
            per_sector[sector] = (cand, has_name)

    # Keep up to 2 spaced OSM findings per H3 Res 8 sector (3-5x thinner overall),
    # falling back to 1 deterministic terrain cache in empty Res 8 sectors.
    sector8_osm: dict[str, list[tuple[FindingRecord, bool]]] = {}
    for sector9, item in per_sector.items():
        sector8 = h3.cell_to_parent(sector9, RES_FINDING_SECTOR)
        sector8_osm.setdefault(sector8, []).append(item)

    sector8_hexes: dict[str, list[HexRecord]] = {}
    for h in hex_records:
        if h.terrain_type == "water":
            continue
        sector8 = h3.cell_to_parent(h.h3_index, RES_FINDING_SECTOR)
        sector8_hexes.setdefault(sector8, []).append(h)

    selected_findings: list[FindingRecord] = []
    for sector8 in sorted(sector8_hexes):
        osm_candidates = sorted(
            sector8_osm.get(sector8, ()),
            key=lambda item: (-FINDING_PRIORITY[item[0].kind], not item[1], item[0].h3_index),
        )
        chosen: list[FindingRecord] = []
        for cand, _ in osm_candidates:
            if len(chosen) >= MAX_FINDINGS_PER_RES8:
                break
            if all(h3.grid_distance(cand.h3_index, prev.h3_index) >= MIN_FINDING_HEX_DISTANCE for prev in chosen):
                chosen.append(cand)

        if not chosen:
            chosen_hex = max(
                sector8_hexes[sector8],
                key=lambda h: (PROCEDURAL_TERRAIN_PREFERENCE.get(h.terrain_type, 0), -int(h.h3_index, 16)),
            )
            title, reward = PROCEDURAL_CACHES.get(chosen_hex.terrain_type, PROCEDURAL_CACHES["grassland"])
            chosen.append(
                FindingRecord(
                    h3_index=chosen_hex.h3_index,
                    kind="resource_cache",
                    claim_mode="per_player",
                    title=title,
                    osm_id=f"proc/{chosen_hex.h3_index}",
                    reward=dict(reward),
                    lat=chosen_hex.center_lat,
                    lon=chosen_hex.center_lon,
                )
            )
        selected_findings.extend(chosen)

    return sorted(selected_findings, key=lambda f: f.h3_index)


def _stable_hash(value: str) -> int:
    digest = hashlib.sha256(value.encode("utf-8")).digest()
    return int.from_bytes(digest[:8], "big")


def _select_natural_node(cell: str, terrain: str, hex_terrain_map: dict[str, str]) -> str | None:
    bucket = _stable_hash(f"{cell}:node") % 100
    variant = _stable_hash(f"{cell}:var") % 100

    if terrain == "water":
        neighbors = h3.grid_ring(cell, 1)
        has_bank = any(
            (nt := hex_terrain_map.get(nb)) is not None and nt != "water"
            for nb in neighbors
        )
        if has_bank and bucket < 25:
            return "food_fish"
        return None

    if terrain == "forest":
        if bucket < 72:
            if variant < 55:
                return "tree_oak"
            if variant < 90:
                return "tree_pine"
            return "food_berries"
        return None

    if terrain == "park":
        if bucket < 38:
            if variant < 45:
                return "tree_oak"
            if variant < 70:
                return "tree_pine"
            return "food_berries"
        return None

    if terrain == "farmland":
        if bucket < 14:
            if variant < 40:
                return "food_wheat"
            if variant < 72:
                return "food_cow"
            if variant < 88:
                return "food_berries"
            return "tree_oak"
        return None

    if terrain == "urban":
        if bucket < 13:
            if variant < 32:
                return "tree_oak"
            return "rock_boulder" if variant < 72 else "rock_quarry"
        return None

    if terrain == "grassland":
        if bucket < 20:
            return "food_cow" if variant < 50 else "food_berries"
        return None

    return None


def _assign_resource_nodes(
    hex_records: list[HexRecord],
    hex_terrain_map: dict[str, str],
    poi_elements: list[dict[str, Any]],
    resolution: int,
    finding_h3_set: set[str],
) -> list[HexRecord]:
    assigned: dict[str, str] = {}
    blocked: set[str] = set(finding_h3_set)

    # Pass 1: Fixed Civic Study Spots on real libraries, schools, universities, colleges, and churches.
    civic_candidates: set[str] = set()
    for el in poi_elements:
        tags = el.get("tags") or {}
        if tags.get("amenity") not in CIVIC_STUDY_AMENITIES:
            continue
        coords = _poi_coords(el)
        if coords is None:
            continue
        cell = h3.latlng_to_cell(coords[0], coords[1], resolution)
        terrain = hex_terrain_map.get(cell)
        if terrain is None or terrain == "water" or cell in blocked:
            continue
        civic_candidates.add(cell)

    civic_sectors_used: set[str] = set()
    for cell in sorted(civic_candidates, key=lambda c: (h3.cell_to_parent(c, RES_FINDING_SECTOR), _stable_hash(c))):
        if cell in blocked:
            continue
        sector8 = h3.cell_to_parent(cell, RES_FINDING_SECTOR)
        if sector8 in civic_sectors_used:
            continue
        assigned[cell] = "civic_study"
        civic_sectors_used.add(sector8)
        blocked.update(h3.grid_disk(cell, 1))

    # Pass 2: Deterministic natural neighborhood resource nodes spaced >= 2 hexes apart (~1 in 8-10 hexes).
    for cell in sorted(hex_terrain_map, key=lambda c: _stable_hash(c)):
        if cell in blocked:
            continue
        node = _select_natural_node(cell, hex_terrain_map[cell], hex_terrain_map)
        if node is None:
            continue
        assigned[cell] = node
        blocked.update(h3.grid_disk(cell, 1))

    updated: list[HexRecord] = []
    for h in hex_records:
        node = assigned.get(h.h3_index)
        yields = dict(RESOURCE_NODE_YIELDS[node]) if node is not None else dict(EMPTY_YIELDS)
        updated.append(replace(h, resource_node=node, base_yields=yields))
    return updated
