import argparse
from concurrent.futures import ProcessPoolExecutor
from dataclasses import dataclass
import json
import math
from pathlib import Path
import random
import time
from typing import Any

import numpy as np
import osmium
from PIL import Image, ImageDraw, ImageFilter
from shapely import affinity
from shapely.geometry import LineString, MultiLineString, MultiPolygon, Point, Polygon, box
from shapely.strtree import STRtree
import shapely.wkb

from importer.config import REGIONS, RegionConfig
from importer.pbf import extract_bbox_pbf

TILE_SIZE = 256
MARGIN = 64
CANVAS_SIZE = TILE_SIZE + 2 * MARGIN
_ASSETS_DIR = Path(__file__).resolve().parent / "assets"

EXCLUDED_BUILDINGS = {
    "", "no", "shed", "garage", "garages", "carport",
    "greenhouse", "roof", "ruins", "bunker", "hut", "conservatory",
}
ACADEMY_AMENITIES = {"library", "school", "university", "college"}
ACADEMY_BUILDINGS = {"school", "university", "college"}
CHURCH_BUILDINGS = {"church", "cathedral", "chapel"}
TOWNHALL_AMENITIES = {"townhall", "public_building", "courthouse"}
TOWNHALL_BUILDINGS = {"civic", "public", "townhall"}
MARKET_SHOPS = {
    "supermarket", "convenience", "mall", "department_store",
    "bakery", "greengrocer", "butcher", "chemist", "clothes", "books",
}
MARKET_BUILDINGS = {"retail", "supermarket"}
FARM_BUILDINGS = {"farm", "barn", "farm_auxiliary", "cowshed", "stable"}

WATER_AREAS_TAGS = {"water", "reservoir", "basin"}
WATERWAY_WIDTH_M = {
    "river": 16.0,
    "canal": 10.0,
    "stream": 4.5,
    "ditch": 3.0,
    "drain": 3.0,
}
FOREST_LANDUSE = {"forest", "wood"}
PARK_LEISURE = {"park", "garden", "playground", "pitch", "recreation_ground"}
PARK_LANDUSE = {"grass", "recreation_ground", "village_green"}
FARMLAND_LANDUSE = {"farmland", "meadow", "orchard", "allotments", "greenhouse_horticulture"}
PLAZA_LANDUSE = {"retail", "commercial"}
PLACE_CLASSES = {"city", "town", "village", "suburb", "neighbourhood"}

MOTORWAY_CLASSES = {"motorway", "motorway_link"}
MAJOR_CLASSES = {"trunk", "trunk_link", "primary", "primary_link", "secondary", "secondary_link", "tertiary", "tertiary_link"}
MINOR_CLASSES = {"residential", "unclassified", "living_street", "service"}
PATH_CLASSES = {"footway", "cycleway", "path", "pedestrian", "track", "bridleway", "steps"}
RAIL_CLASSES = {"rail", "light_rail", "tram"}

# Storybook cel-art overworld palette (inspired by classic top-down adventure games)
COL_GRASS_BASE = (110, 198, 74)
COL_FOREST_FLOOR = (59, 142, 60)
COL_FOREST_EDGE = (36, 98, 42)
COL_BANK_SHADOW = (110, 82, 50)
COL_SAND_LEDGE = (224, 197, 136)
COL_SHALLOW_AQUA = (98, 212, 248)
COL_WATER_BASE = (44, 168, 224)


def latlon_to_world(lat: float, lon: float) -> tuple[float, float]:
    """Convert WGS84 lat/lon to normalized WebMercator [0..1] coordinates."""
    clamped_lat = max(-85.05112878, min(85.05112878, lat))
    wx = (lon + 180.0) / 360.0
    sin_lat = math.sin(math.radians(clamped_lat))
    wy = 0.5 - math.log((1.0 + sin_lat) / (1.0 - sin_lat)) / (4.0 * math.pi)
    return wx, wy


def latlon_to_tile(lat: float, lon: float, z: int) -> tuple[int, int]:
    """Convert WGS84 lat/lon to WebMercator XYZ tile coordinates at zoom z."""
    wx, wy = latlon_to_world(lat, lon)
    n = 1 << z
    tx = max(0, min(n - 1, int(wx * n)))
    ty = max(0, min(n - 1, int(wy * n)))
    return tx, ty


def tile_range_for_bbox(
    min_lat: float,
    min_lon: float,
    max_lat: float,
    max_lon: float,
    z: int,
    pad_tiles: int = 1,
) -> tuple[range, range]:
    """Return inclusive tile coordinate ranges covering a WGS84 bounding box."""
    n = 1 << z
    x0, y1 = latlon_to_tile(min_lat, min_lon, z)
    x1, y0 = latlon_to_tile(max_lat, max_lon, z)
    xs = range(max(0, min(x0, x1) - pad_tiles), min(n, max(x0, x1) + pad_tiles + 1))
    ys = range(max(0, min(y0, y1) - pad_tiles), min(n, max(y0, y1) + pad_tiles + 1))
    return xs, ys


def _wrap_ellipse(draw: ImageDraw.ImageDraw, cx: float, cy: float, rx: float, ry: float, col: tuple[int, ...]) -> None:
    for ox in (-TILE_SIZE, 0, TILE_SIZE):
        for oy in (-TILE_SIZE, 0, TILE_SIZE):
            x0, y0 = cx + ox - rx, cy + oy - ry
            x1, y1 = cx + ox + rx, cy + oy + ry
            if x1 < 0 or y1 < 0 or x0 > TILE_SIZE or y0 > TILE_SIZE:
                continue
            draw.ellipse([x0, y0, x1, y1], fill=col)


def _wrap_line(draw: ImageDraw.ImageDraw, x0: float, y0: float, x1: float, y1: float, col: tuple[int, ...], width: int) -> None:
    for ox in (-TILE_SIZE, 0, TILE_SIZE):
        for oy in (-TILE_SIZE, 0, TILE_SIZE):
            draw.line([x0 + ox, y0 + oy, x1 + ox, y1 + oy], fill=col, width=width)


def _wrap_point(draw: ImageDraw.ImageDraw, x: float, y: float, col: tuple[int, ...]) -> None:
    for ox in (-TILE_SIZE, 0, TILE_SIZE):
        for oy in (-TILE_SIZE, 0, TILE_SIZE):
            px, py = int(x + ox), int(y + oy)
            if 0 <= px < TILE_SIZE and 0 <= py < TILE_SIZE:
                draw.point((px, py), fill=col)


def _build_grass_pattern() -> np.ndarray:
    rng = random.Random(1001)
    img = Image.new("RGB", (TILE_SIZE, TILE_SIZE), COL_GRASS_BASE)
    d = ImageDraw.Draw(img, "RGBA")
    for _ in range(95):
        cx, cy = rng.uniform(0, TILE_SIZE), rng.uniform(0, TILE_SIZE)
        rx, ry = rng.uniform(14, 34), rng.uniform(10, 22)
        col = (132, 217, 88, 120) if rng.random() < 0.65 else (91, 178, 61, 105)
        _wrap_ellipse(d, cx, cy, rx, ry, col)
    # Iconic tiny 3-blade meadow grass tufts
    for _ in range(44):
        gx = int(rng.uniform(4, TILE_SIZE - 4))
        gy = int(rng.uniform(4, TILE_SIZE - 4))
        _wrap_line(d, gx, gy, gx - 2, gy - 4, (75, 155, 50, 220), 1)
        _wrap_line(d, gx + 1, gy, gx + 1, gy - 5, (168, 234, 112, 220), 1)
        _wrap_line(d, gx + 2, gy, gx + 4, gy - 4, (75, 155, 50, 220), 1)
    # Occasional tiny meadow daisies
    for _ in range(18):
        dx, dy = rng.uniform(0, TILE_SIZE), rng.uniform(0, TILE_SIZE)
        _wrap_ellipse(d, dx, dy, 1.8, 1.8, (255, 249, 214, 240))
        _wrap_point(d, dx, dy, (255, 228, 94, 255))
    return np.asarray(img, dtype=np.uint8)


def _build_farmland_pattern() -> np.ndarray:
    rng = random.Random(2002)
    img = Image.new("RGB", (TILE_SIZE, TILE_SIZE), (140, 216, 82))
    d = ImageDraw.Draw(img, "RGBA")
    for _ in range(70):
        _wrap_ellipse(d, rng.uniform(0, TILE_SIZE), rng.uniform(0, TILE_SIZE), rng.uniform(18, 38), rng.uniform(10, 22), (162, 228, 100, 120))
    for y in range(0, TILE_SIZE, 16):
        _wrap_line(d, 0, y, TILE_SIZE, y, (112, 186, 62, 95), 2)
        _wrap_line(d, 0, y + 3, TILE_SIZE, y + 3, (182, 238, 118, 95), 2)
    for _ in range(24):
        dx, dy = rng.uniform(0, TILE_SIZE), rng.uniform(0, TILE_SIZE)
        _wrap_ellipse(d, dx, dy, 1.6, 1.6, (255, 224, 92, 230))
    return np.asarray(img, dtype=np.uint8)


def _build_park_pattern() -> np.ndarray:
    rng = random.Random(3003)
    img = Image.new("RGB", (TILE_SIZE, TILE_SIZE), (114, 212, 78))
    d = ImageDraw.Draw(img, "RGBA")
    for _ in range(85):
        _wrap_ellipse(d, rng.uniform(0, TILE_SIZE), rng.uniform(0, TILE_SIZE), rng.uniform(14, 30), rng.uniform(10, 22), (146, 230, 102, 125))
    flowers = [(255, 120, 152, 240), (255, 228, 94, 240), (255, 249, 214, 240), (122, 200, 255, 235)]
    for _ in range(42):
        fx, fy = rng.uniform(0, TILE_SIZE), rng.uniform(0, TILE_SIZE)
        _wrap_ellipse(d, fx, fy, 2.2, 2.2, flowers[rng.randrange(len(flowers))])
    return np.asarray(img, dtype=np.uint8)


def _build_plaza_pattern() -> np.ndarray:
    rng = random.Random(4004)
    img = Image.new("RGB", (TILE_SIZE, TILE_SIZE), (236, 218, 166))
    d = ImageDraw.Draw(img, "RGBA")
    for y in range(0, TILE_SIZE, 16):
        offset = 8 if (y // 16) % 2 else 0
        for x in range(0, TILE_SIZE, 16):
            sx = (x + offset) % TILE_SIZE
            tone = (244, 228, 182, 160) if rng.random() < 0.5 else (222, 198, 138, 150)
            for ox in (-TILE_SIZE, 0, TILE_SIZE):
                for oy in (-TILE_SIZE, 0, TILE_SIZE):
                    d.rectangle([sx + ox + 1, y + oy + 1, sx + ox + 14, y + oy + 14], fill=tone, outline=(196, 170, 118, 110))
    return np.asarray(img, dtype=np.uint8)


def _build_water_pattern() -> np.ndarray:
    rng = random.Random(5005)
    img = Image.new("RGB", (TILE_SIZE, TILE_SIZE), COL_WATER_BASE)
    d = ImageDraw.Draw(img, "RGBA")
    for _ in range(60):
        _wrap_ellipse(d, rng.uniform(0, TILE_SIZE), rng.uniform(0, TILE_SIZE), rng.uniform(16, 36), rng.uniform(4, 9), (64, 186, 236, 115))
    for _ in range(52):
        cx, cy = rng.uniform(0, TILE_SIZE), rng.uniform(0, TILE_SIZE)
        length = rng.uniform(8, 22)
        col = (136, 234, 255, 200) if rng.random() < 0.7 else (212, 248, 255, 220)
        _wrap_line(d, cx - length * 0.5, cy, cx + length * 0.5, cy, col, 2)
    return np.asarray(img, dtype=np.uint8)


def _add_snow_patches(d: ImageDraw.ImageDraw, rng: random.Random, count: int) -> None:
    for _ in range(count):
        cx, cy = rng.uniform(0, TILE_SIZE), rng.uniform(0, TILE_SIZE)
        rx, ry = rng.uniform(12, 34), rng.uniform(8, 22)
        _wrap_ellipse(d, cx + 1.5, cy + 2.0, rx, ry, (206, 228, 244, 185))
        _wrap_ellipse(d, cx, cy, rx * 0.92, ry * 0.88, (246, 251, 255, 215))


def _build_winter_grass_pattern() -> np.ndarray:
    rng = random.Random(6006)
    img = Image.new("RGB", (TILE_SIZE, TILE_SIZE), (138, 194, 146))
    d = ImageDraw.Draw(img, "RGBA")
    for _ in range(75):
        cx, cy = rng.uniform(0, TILE_SIZE), rng.uniform(0, TILE_SIZE)
        rx, ry = rng.uniform(14, 34), rng.uniform(10, 22)
        col = (164, 212, 168, 125) if rng.random() < 0.6 else (112, 174, 126, 110)
        _wrap_ellipse(d, cx, cy, rx, ry, col)
    _add_snow_patches(d, rng, 20)
    return np.asarray(img, dtype=np.uint8)


def _build_winter_farmland_pattern() -> np.ndarray:
    rng = random.Random(7007)
    img = Image.new("RGB", (TILE_SIZE, TILE_SIZE), (170, 208, 164))
    d = ImageDraw.Draw(img, "RGBA")
    for y in range(0, TILE_SIZE, 16):
        _wrap_line(d, 0, y, TILE_SIZE, y, (142, 182, 138, 95), 2)
        _wrap_line(d, 0, y + 3, TILE_SIZE, y + 3, (238, 246, 252, 165), 3)
    _add_snow_patches(d, rng, 24)
    return np.asarray(img, dtype=np.uint8)


def _build_winter_park_pattern() -> np.ndarray:
    rng = random.Random(8008)
    img = Image.new("RGB", (TILE_SIZE, TILE_SIZE), (144, 202, 152))
    d = ImageDraw.Draw(img, "RGBA")
    for _ in range(60):
        _wrap_ellipse(d, rng.uniform(0, TILE_SIZE), rng.uniform(0, TILE_SIZE), rng.uniform(14, 30), rng.uniform(10, 22), (176, 218, 182, 125))
    _add_snow_patches(d, rng, 26)
    return np.asarray(img, dtype=np.uint8)


def _build_winter_plaza_pattern() -> np.ndarray:
    rng = random.Random(9009)
    base = Image.fromarray(_build_plaza_pattern()).convert("RGB")
    d = ImageDraw.Draw(base, "RGBA")
    _add_snow_patches(d, rng, 10)
    return np.asarray(base, dtype=np.uint8)


GRASS_PATTERN = _build_grass_pattern()
FARMLAND_PATTERN = _build_farmland_pattern()
PARK_PATTERN = _build_park_pattern()
PLAZA_PATTERN = _build_plaza_pattern()
WATER_PATTERN = _build_water_pattern()
WINTER_GRASS_PATTERN = _build_winter_grass_pattern()
WINTER_FARMLAND_PATTERN = _build_winter_farmland_pattern()
WINTER_PARK_PATTERN = _build_winter_park_pattern()
WINTER_PLAZA_PATTERN = _build_winter_plaza_pattern()


def _tile_pattern(pattern: np.ndarray, tx: int, ty: int, margin: int = MARGIN, out_size: int = CANVAS_SIZE) -> np.ndarray:
    x_idx = (np.arange(out_size, dtype=np.int32) + (tx * TILE_SIZE - margin)) % TILE_SIZE
    y_idx = (np.arange(out_size, dtype=np.int32) + (ty * TILE_SIZE - margin)) % TILE_SIZE
    return pattern[np.ix_(y_idx, x_idx)]


@dataclass
class MapLayers:
    water_areas: list[Any]
    waterways: list[tuple[Any, float]]
    forests: list[Any]
    parks: list[Any]
    farmland: list[Any]
    plazas: list[Any]
    roads: dict[str, list[Any]]
    railways: list[Any]
    places: list[dict[str, Any]]
    buildings: list[tuple[Any, str]]

    def build_indices(self) -> dict[str, STRtree]:
        return {
            "water_areas": STRtree(self.water_areas),
            "waterways": STRtree([g for g, _ in self.waterways]),
            "forests": STRtree(self.forests),
            "parks": STRtree(self.parks),
            "farmland": STRtree(self.farmland),
            "plazas": STRtree(self.plazas),
            "motorway": STRtree(self.roads["motorway"]),
            "major": STRtree(self.roads["major"]),
            "minor": STRtree(self.roads["minor"]),
            "path": STRtree(self.roads["path"]),
            "railways": STRtree(self.railways),
            "buildings": STRtree([g for g, _ in self.buildings]),
        }


_BASE_SPRITES: dict[str, Image.Image] = {}
_SCALED_SPRITES: dict[tuple[str, int], Image.Image] = {}


def _load_sprite(name: str, px: int, season: str = "") -> Image.Image:
    sprite_name = name
    if season == "christmas" and (_ASSETS_DIR / f"xmas_{name}.png").exists():
        sprite_name = f"xmas_{name}"
    key = (sprite_name, px)
    cached = _SCALED_SPRITES.get(key)
    if cached is not None:
        return cached
    base = _BASE_SPRITES.get(sprite_name)
    if base is None:
        base = Image.open(_ASSETS_DIR / f"{sprite_name}.png").convert("RGBA")
        _BASE_SPRITES[sprite_name] = base
    scaled = base.resize((px, px), Image.Resampling.LANCZOS)
    _SCALED_SPRITES[key] = scaled
    return scaled


def _classify_building(tags: dict[str, str], obj_id: int) -> tuple[str, int] | None:
    amenity = tags.get("amenity", "")
    building = tags.get("building", "")
    shop = tags.get("shop", "")
    landuse = tags.get("landuse", "")
    office = tags.get("office", "")

    if amenity in ACADEMY_AMENITIES or building in ACADEMY_BUILDINGS:
        return ("tile_bldg_academy", 5)
    if amenity == "place_of_worship" or building in CHURCH_BUILDINGS:
        return ("tile_bldg_church", 5)
    if amenity in TOWNHALL_AMENITIES or office == "government" or building in TOWNHALL_BUILDINGS:
        return ("tile_bldg_townhall", 5)
    if shop in MARKET_SHOPS or amenity == "marketplace" or building in MARKET_BUILDINGS:
        return ("tile_bldg_market", 4)
    if landuse == "farmyard" or building in FARM_BUILDINGS:
        return ("tile_bldg_farm", 4)
    if building and building not in EXCLUDED_BUILDINGS:
        cottages = ("tile_house_red", "tile_house_blue", "tile_house_ochre")
        return (cottages[((obj_id * 2654435761) & 0x7FFFFFFF) % 3], 1)
    return None


def _space_buildings(candidates: list[tuple[float, float, str, int]]) -> list[tuple[Any, str]]:
    """Filter overlapping buildings in world space, keeping civic/landmark buildings first with open town spacing."""
    candidates.sort(key=lambda item: (-item[3], round(item[1], 7), round(item[0], 7)))
    cell_size = 4.6e-6
    grid: dict[tuple[int, int], list[tuple[float, float, float]]] = {}
    kept: list[tuple[Any, str]] = []

    for wx, wy, sprite, prio in candidates:
        radius = 4.2e-6 if prio >= 4 else 4.6e-6
        gx = int(math.floor(wx / cell_size))
        gy = int(math.floor(wy / cell_size))
        blocked = False
        for dy in (-2, -1, 0, 1, 2):
            for dx in (-2, -1, 0, 1, 2):
                for ox, oy, orad in grid.get((gx + dx, gy + dy), ()):
                    min_d = max(radius, orad)
                    ddx, ddy = wx - ox, wy - oy
                    if ddx * ddx + ddy * ddy < min_d * min_d:
                        blocked = True
                        break
                if blocked:
                    break
            if blocked:
                break
        if not blocked:
            grid.setdefault((gx, gy), []).append((wx, wy, radius))
            kept.append((Point(wx, wy), sprite))

    return kept


def _to_world_geom(geom: Any) -> Any:
    return shapely.transform(geom, lambda coords: _coords_lonlat_to_world(coords))


def _coords_lonlat_to_world(coords: np.ndarray) -> np.ndarray:
    lons = coords[:, 0]
    lats = np.clip(coords[:, 1], -85.05112878, 85.05112878)
    wx = (lons + 180.0) / 360.0
    sin_lat = np.sin(np.radians(lats))
    wy = 0.5 - np.log((1.0 + sin_lat) / (1.0 - sin_lat)) / (4.0 * math.pi)
    return np.column_stack((wx, wy))


def load_map_layers(pbf_path: Path) -> MapLayers:
    """Extract and WebMercator-project storybook cel-art map layers from an extracted .osm.pbf."""
    wkbfab = osmium.geom.WKBFactory()

    water_areas: list[Any] = []
    waterways: list[tuple[Any, float]] = []
    forests: list[Any] = []
    parks: list[Any] = []
    farmland: list[Any] = []
    plazas: list[Any] = []
    roads: dict[str, list[Any]] = {"motorway": [], "major": [], "minor": [], "path": []}
    railways: list[Any] = []
    places: list[dict[str, Any]] = []
    seen_places: set[tuple[str, str]] = set()
    building_candidates: list[tuple[float, float, str, int]] = []

    processor = osmium.FileProcessor(str(pbf_path)).with_locations().with_areas()
    for obj in processor:
        tags = {t.k: t.v for t in obj.tags}
        if not tags:
            continue

        if obj.is_node():
            place_cls = tags.get("place", "")
            name = tags.get("name", "")
            if obj.location.valid():
                if place_cls in PLACE_CLASSES and name:
                    key = (name.lower(), place_cls)
                    if key not in seen_places:
                        seen_places.add(key)
                        places.append({
                            "name": name,
                            "class": place_cls,
                            "lat": float(obj.location.lat),
                            "lon": float(obj.location.lon),
                        })
                bldg_match = _classify_building(tags, obj.id)
                if bldg_match is not None and bldg_match[1] >= 4:
                    wx, wy = latlon_to_world(float(obj.location.lat), float(obj.location.lon))
                    building_candidates.append((wx, wy, bldg_match[0], bldg_match[1]))
            continue

        if obj.is_way() and not obj.is_closed():
            hw = tags.get("highway", "")
            ww = tags.get("waterway", "")
            rw = tags.get("railway", "")
            if not hw and not ww and not rw:
                continue
            try:
                line = shapely.wkb.loads(wkbfab.create_linestring(obj.nodes), hex=True)
                if line.is_empty:
                    continue
                wgeom = _to_world_geom(line)
            except Exception:
                continue

            if ww in WATERWAY_WIDTH_M:
                waterways.append((wgeom, WATERWAY_WIDTH_M[ww]))
            elif hw in MOTORWAY_CLASSES:
                roads["motorway"].append(wgeom)
            elif hw in MAJOR_CLASSES:
                roads["major"].append(wgeom)
            elif hw in MINOR_CLASSES:
                roads["minor"].append(wgeom)
            elif hw in PATH_CLASSES:
                roads["path"].append(wgeom)
            elif rw in RAIL_CLASSES:
                railways.append(wgeom)
            continue

        if obj.is_area():
            is_water = (
                tags.get("natural") in WATER_AREAS_TAGS
                or tags.get("landuse") in WATER_AREAS_TAGS
                or tags.get("waterway") == "riverbank"
            )
            is_forest = tags.get("landuse") in FOREST_LANDUSE or tags.get("natural") in FOREST_LANDUSE
            is_park = tags.get("leisure") in PARK_LEISURE or tags.get("landuse") in PARK_LANDUSE
            is_farm = tags.get("landuse") in FARMLAND_LANDUSE
            is_plaza = (
                tags.get("highway") == "pedestrian"
                or tags.get("place") == "square"
                or tags.get("landuse") in PLAZA_LANDUSE
            )
            bldg_match = _classify_building(tags, obj.orig_id())
            if not (is_water or is_forest or is_park or is_farm or is_plaza or bldg_match is not None):
                continue
            try:
                geom = shapely.wkb.loads(wkbfab.create_multipolygon(obj), hex=True)
                if not geom.is_valid:
                    geom = geom.buffer(0)
                if geom.is_empty:
                    continue
                wgeom = _to_world_geom(geom)
            except Exception:
                continue

            if bldg_match is not None:
                c = wgeom.representative_point()
                building_candidates.append((float(c.x), float(c.y), bldg_match[0], bldg_match[1]))
            if is_water:
                water_areas.append(wgeom)
            elif is_forest:
                forests.append(wgeom)
            elif is_plaza:
                plazas.append(wgeom)
            elif is_park:
                parks.append(wgeom)
            elif is_farm:
                farmland.append(wgeom)

    return MapLayers(
        water_areas=water_areas,
        waterways=waterways,
        forests=forests,
        parks=parks,
        farmland=farmland,
        plazas=plazas,
        roads=roads,
        railways=railways,
        places=places,
        buildings=_space_buildings(building_candidates),
    )


def _draw_polygon_on_mask(mask: Image.Image, draw: ImageDraw.ImageDraw, poly: Polygon) -> None:
    ext = [(x, y) for x, y in poly.exterior.coords]
    if len(ext) < 3:
        return
    if not poly.interiors:
        draw.polygon(ext, fill=255)
        return
    tmp = Image.new("L", mask.size, 0)
    td = ImageDraw.Draw(tmp)
    td.polygon(ext, fill=255)
    for interior in poly.interiors:
        hole = [(x, y) for x, y in interior.coords]
        if len(hole) >= 3:
            td.polygon(hole, fill=0)
    arr = np.maximum(np.asarray(mask, dtype=np.uint8), np.asarray(tmp, dtype=np.uint8))
    mask.paste(Image.fromarray(arr))


def _rasterize_polys(geoms: list[Any], indices: Any, matrix: list[float], size: int = CANVAS_SIZE) -> np.ndarray | None:
    if len(indices) == 0:
        return None
    mask = Image.new("L", (size, size), 0)
    draw = ImageDraw.Draw(mask)
    drawn = False
    for idx in indices:
        pg = affinity.affine_transform(geoms[int(idx)], matrix)
        if isinstance(pg, Polygon):
            _draw_polygon_on_mask(mask, draw, pg)
            drawn = True
        elif isinstance(pg, MultiPolygon):
            for sub in pg.geoms:
                _draw_polygon_on_mask(mask, draw, sub)
            drawn = True
    if not drawn:
        return None
    return np.asarray(mask, dtype=np.uint8)


def _draw_lines(draw: ImageDraw.ImageDraw, geoms: list[Any], indices: Any, matrix: list[float], color: tuple[int, ...], width: int) -> None:
    if width <= 0 or len(indices) == 0:
        return
    r = width * 0.5
    for idx in indices:
        pg = affinity.affine_transform(geoms[int(idx)], matrix)
        lines = [pg] if isinstance(pg, LineString) else list(pg.geoms) if isinstance(pg, MultiLineString) else []
        for line in lines:
            pts = list(line.coords)
            if len(pts) < 2:
                continue
            draw.line(pts, fill=color, width=width, joint="curve")
            # Round end-caps for seamless links
            for end_pt in (pts[0], pts[-1]):
                draw.ellipse([end_pt[0] - r, end_pt[1] - r, end_pt[0] + r, end_pt[1] + r], fill=color)


def _draw_cel_tree_canopy(draw: ImageDraw.ImageDraw, cx: float, cy: float, radius: float, season: str = "", seed: int = 0) -> None:
    # Cast shadow
    draw.ellipse([cx - radius * 0.9, cy - radius * 0.45, cx + radius * 1.05, cy + radius * 1.08], fill=(38, 96, 44, 185))
    # Dark rim & scalloped base lobe
    r = radius
    draw.ellipse([cx - r, cy - r, cx + r, cy + r], fill=(30, 84, 43, 255))
    # Main mid emerald dome
    draw.ellipse([cx - r * 0.88, cy - r * 0.90, cx + r * 0.86, cy + r * 0.82], fill=(58, 166, 74, 255))
    # Scalloped leaf puffs (left, right, top)
    for ox, oy, sr in ((-r * 0.38, -r * 0.14, r * 0.48), (r * 0.36, -r * 0.08, r * 0.46), (-r * 0.06, -r * 0.40, r * 0.52)):
        draw.ellipse([cx + ox - sr, cy + oy - sr, cx + ox + sr, cy + oy + sr], fill=(92, 198, 86, 245))
    if season == "christmas":
        # Crisp cel snow cap + festive red/gold ornaments on winter forest canopies
        draw.ellipse([cx - r * 0.60, cy - r * 0.78, cx + r * 0.44, cy + r * 0.02], fill=(214, 234, 248, 245))
        draw.ellipse([cx - r * 0.56, cy - r * 0.84, cx + r * 0.38, cy - r * 0.08], fill=(250, 253, 255, 250))
        if r >= 9.0:
            od = max(1.6, r * 0.14)
            colors = ((228, 52, 58, 255), (255, 212, 72, 255), (96, 224, 255, 255))
            c1 = colors[seed % 3]
            c2 = colors[(seed + 1) % 3]
            draw.ellipse([cx - r * 0.42 - od, cy + r * 0.16 - od, cx - r * 0.42 + od, cy + r * 0.16 + od], fill=c1)
            draw.ellipse([cx + r * 0.34 - od, cy + r * 0.22 - od, cx + r * 0.34 + od, cy + r * 0.22 + od], fill=c2)
    else:
        # Top-left bright cel sunlight dome
        draw.ellipse([cx - r * 0.52, cy - r * 0.66, cx + r * 0.36, cy + r * 0.14], fill=(134, 224, 102, 240))


def _render_forest_trees(
    canvas: np.ndarray,
    forest_geoms: list[Any],
    forest_tree: STRtree,
    z: int,
    tx: int,
    ty: int,
    season: str = "",
) -> np.ndarray:
    if z < 13 or not forest_geoms:
        return canvas
    world_px = float(TILE_SIZE * (1 << z))
    radius_px = max(7.0, 26.0 * (2.0 ** (z - 16)))
    step_px = radius_px * 1.38
    step_w = step_px / world_px

    wx0 = (tx * TILE_SIZE - MARGIN - radius_px) / world_px
    wy0 = (ty * TILE_SIZE - MARGIN - radius_px) / world_px
    wx1 = (tx * TILE_SIZE - MARGIN + CANVAS_SIZE + radius_px) / world_px
    wy1 = (ty * TILE_SIZE - MARGIN + CANVAS_SIZE + radius_px) / world_px

    gx0 = int(math.floor(wx0 / step_w))
    gx1 = int(math.ceil(wx1 / step_w))
    gy0 = int(math.floor(wy0 / step_w))
    gy1 = int(math.ceil(wy1 / step_w))

    overlay = Image.fromarray(canvas).convert("RGBA")
    draw = ImageDraw.Draw(overlay, "RGBA")
    drew_any = False

    # North-to-south order gives crisp overlapping top-down cel-art canopies across tile borders
    for gy in range(gy0, gy1 + 1):
        for gx in range(gx0, gx1 + 1):
            h = ((gx * 73856093) ^ (gy * 19349663)) & 0x7FFFFFFF
            jx = (((h % 100) / 100.0) - 0.5) * 0.42
            jy = ((((h // 100) % 100) / 100.0) - 0.5) * 0.42
            cx_w = (gx + 0.5 + jx) * step_w
            cy_w = (gy + 0.5 + jy) * step_w
            pt = Point(cx_w, cy_w)
            hits = forest_tree.query(pt, predicate="intersects")
            if len(hits) == 0:
                continue
            r_tree = radius_px * (0.86 + 0.28 * (((h // 10000) % 100) / 100.0))
            px = cx_w * world_px - (tx * TILE_SIZE - MARGIN)
            py = cy_w * world_px - (ty * TILE_SIZE - MARGIN)
            _draw_cel_tree_canopy(draw, px, py, r_tree, season=season, seed=h)
            drew_any = True

    if not drew_any:
        return canvas
    return np.array(overlay.convert("RGB"), dtype=np.uint8, copy=True)


def _odd(n: float) -> int:
    v = max(3, int(round(n)))
    return v if v % 2 == 1 else v + 1


_COURTYARD_CACHE: dict[int, Image.Image] = {}


def _courtyard_pad(target_px: int) -> Image.Image:
    cached = _COURTYARD_CACHE.get(target_px)
    if cached is not None:
        return cached
    w = max(24, target_px)
    h = max(16, int(round(target_px * 0.54)))
    pad = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    d = ImageDraw.Draw(pad)
    # Soft warm stone courtyard & golden apron anchoring civic/market/farm landmarks
    d.ellipse([2, 2, w - 3, h - 3], fill=(246, 232, 186, 205), outline=(174, 140, 88, 220), width=max(1, target_px // 30))
    d.ellipse([int(w * 0.12), int(h * 0.16), int(w * 0.88), int(h * 0.84)], fill=(252, 242, 206, 210))
    _COURTYARD_CACHE[target_px] = pad
    return pad


def _paste_sprite(canvas_rgba: Image.Image, sprite: Image.Image, cx: float, cy: float) -> None:
    sw, sh = sprite.size
    dx = int(round(cx - sw * 0.5))
    dy = int(round(cy - sh * 0.72))
    sx0 = max(0, -dx)
    sy0 = max(0, -dy)
    sx1 = min(sw, CANVAS_SIZE - dx)
    sy1 = min(sh, CANVAS_SIZE - dy)
    if sx1 <= sx0 or sy1 <= sy0:
        return
    patch = sprite if (sx0 == 0 and sy0 == 0 and sx1 == sw and sy1 == sh) else sprite.crop((sx0, sy0, sx1, sy1))
    canvas_rgba.alpha_composite(patch, dest=(dx + sx0, dy + sy0))


def _render_greenery_and_buildings(
    img_rgb: Image.Image,
    z: int,
    tx: int,
    ty: int,
    layers: MapLayers,
    indices: dict[str, STRtree],
    world_px: float,
    occupied_mask: np.ndarray,
    plaza_mask: np.ndarray | None,
    forest_mask: np.ndarray | None,
    park_mask: np.ndarray | None,
    farm_mask: np.ndarray | None,
    season: str = "",
) -> Image.Image:
    if z < 15:
        return img_rgb

    img_rgba = img_rgb.convert("RGBA")
    bldg_scale = 2.0 ** (z - 16)
    cottage_px = max(16, int(round(32 * bldg_scale)))
    landmark_px = min(124, max(30, int(round(62 * bldg_scale))))
    green_px = max(12, int(round(24 * bldg_scale)))

    # Query nearby buildings across an expanded envelope so taller roofs match across tile seams
    bldg_env = box(
        (tx * TILE_SIZE - MARGIN - 64) / world_px,
        (ty * TILE_SIZE - MARGIN - 64) / world_px,
        (tx * TILE_SIZE - MARGIN + CANVAS_SIZE + 64) / world_px,
        (ty * TILE_SIZE - MARGIN + CANVAS_SIZE + 64) / world_px,
    )
    bldg_hits = indices["buildings"].query(bldg_env, predicate="intersects")
    visible_bldgs: list[tuple[float, float, str]] = []
    for idx in bldg_hits:
        pt, sprite_name = layers.buildings[int(idx)]
        px = pt.x * world_px - (tx * TILE_SIZE - MARGIN)
        py = pt.y * world_px - (ty * TILE_SIZE - MARGIN)
        ix = max(0, min(CANVAS_SIZE - 1, int(round(px))))
        iy = max(0, min(CANVAS_SIZE - 1, int(round(py))))
        if 0 <= int(round(px)) < CANVAS_SIZE and 0 <= int(round(py)) < CANVAS_SIZE:
            if occupied_mask[iy, ix] > 127:
                continue
        visible_bldgs.append((py, px, sprite_name))

    # 1. Deterministic world-space greenery (bushes, tulip patches, daisies) avoiding roads/water/buildings
    step_w = 2.4e-6
    wx0 = (tx * TILE_SIZE - MARGIN - green_px) / world_px
    wy0 = (ty * TILE_SIZE - MARGIN - green_px) / world_px
    wx1 = (tx * TILE_SIZE - MARGIN + CANVAS_SIZE + green_px) / world_px
    wy1 = (ty * TILE_SIZE - MARGIN + CANVAS_SIZE + green_px) / world_px
    gx0, gx1 = int(math.floor(wx0 / step_w)), int(math.ceil(wx1 / step_w))
    gy0, gy1 = int(math.floor(wy0 / step_w)), int(math.ceil(wy1 / step_w))
    bldg_clear_sq = (28.0 * bldg_scale) ** 2

    greenery_draw_list: list[tuple[float, float, str]] = []
    for gy in range(gy0, gy1 + 1):
        for gx in range(gx0, gx1 + 1):
            h = ((gx * 92821) ^ (gy * 48611) ^ 0x5F3759DF) & 0x7FFFFFFF
            jx = (((h % 100) / 100.0) - 0.5) * 0.55
            jy = ((((h // 100) % 100) / 100.0) - 0.5) * 0.55
            cx_w = (gx + 0.5 + jx) * step_w
            cy_w = (gy + 0.5 + jy) * step_w
            px = cx_w * world_px - (tx * TILE_SIZE - MARGIN)
            py = cy_w * world_px - (ty * TILE_SIZE - MARGIN)
            ix, iy = int(round(px)), int(round(py))
            if ix < 4 or iy < 4 or ix >= CANVAS_SIZE - 4 or iy >= CANVAS_SIZE - 4:
                continue
            if np.any(occupied_mask[iy - 3:iy + 4, ix - 3:ix + 4] > 127):
                continue
            if plaza_mask is not None and plaza_mask[iy, ix] > 127:
                continue
            if forest_mask is not None and forest_mask[iy, ix] > 127:
                continue
            if any((px - bx) ** 2 + (py - by) ** 2 < bldg_clear_sq for by, bx, _ in visible_bldgs):
                continue

            roll = (h // 10000) % 100
            in_park = park_mask is not None and park_mask[iy, ix] > 127
            in_farm = farm_mask is not None and farm_mask[iy, ix] > 127
            if in_park:
                if roll >= 48:
                    continue
                sprite = ("tile_bush_round", "tile_tulips_mix", "tile_wildflowers")[roll % 3]
            elif in_farm:
                if roll >= 32:
                    continue
                sprite = ("tile_tulips_mix", "tile_wildflowers", "tile_bush_round")[roll % 3]
            else:
                if roll >= 26:
                    continue
                sprite = ("tile_bush_round", "tile_wildflowers", "tile_bush_round")[roll % 3]
            greenery_draw_list.append((py, px, sprite))

    # 2. Render North-to-South (by y) so southern sprites naturally overlap northern ones
    draw_queue: list[tuple[float, float, str, int]] = [
        (py, px, name, green_px) for py, px, name in greenery_draw_list
    ] + [
        (py, px, name, landmark_px if name.startswith("tile_bldg_") else cottage_px)
        for py, px, name in visible_bldgs
    ]
    draw_queue.sort(key=lambda item: (item[0], item[1]))

    for py, px, sprite_name, target_px in draw_queue:
        if sprite_name.startswith("tile_bldg_"):
            pad = _courtyard_pad(target_px)
            pw, ph = pad.size
            dx = int(round(px - pw * 0.5))
            dy = int(round(py - ph * 0.22))
            sx0, sy0 = max(0, -dx), max(0, -dy)
            sx1, sy1 = min(pw, CANVAS_SIZE - dx), min(ph, CANVAS_SIZE - dy)
            if sx1 > sx0 and sy1 > sy0:
                crop_pad = pad if (sx0 == 0 and sy0 == 0 and sx1 == pw and sy1 == ph) else pad.crop((sx0, sy0, sx1, sy1))
                img_rgba.alpha_composite(crop_pad, dest=(dx + sx0, dy + sy0))
        _paste_sprite(img_rgba, _load_sprite(sprite_name, target_px, season=season), px, py)

    return img_rgba.convert("RGB")


def render_tile(
    z: int,
    tx: int,
    ty: int,
    layers: MapLayers,
    indices: dict[str, STRtree],
    season: str = "",
) -> Image.Image:
    """Render one seamless 256x256 storybook cel-art raster tile."""
    world_px = float(TILE_SIZE * (1 << z))
    xoff = -(tx * TILE_SIZE - MARGIN)
    yoff = -(ty * TILE_SIZE - MARGIN)
    matrix = [world_px, 0.0, 0.0, world_px, xoff, yoff]

    env = box(
        (tx * TILE_SIZE - MARGIN - 16) / world_px,
        (ty * TILE_SIZE - MARGIN - 16) / world_px,
        (tx * TILE_SIZE - MARGIN + CANVAS_SIZE + 16) / world_px,
        (ty * TILE_SIZE - MARGIN + CANVAS_SIZE + 16) / world_px,
    )

    is_xmas = season == "christmas"

    # 1. Lush world-aligned storybook cel-art grass canvas (or snowy winter meadow)
    canvas = _tile_pattern(WINTER_GRASS_PATTERN if is_xmas else GRASS_PATTERN, tx, ty).copy()

    # 2. Farmland, Parks, Plazas
    farm_hits = indices["farmland"].query(env, predicate="intersects")
    farm_mask = _rasterize_polys(layers.farmland, farm_hits, matrix)
    if farm_mask is not None:
        farm_pat = _tile_pattern(WINTER_FARMLAND_PATTERN if is_xmas else FARMLAND_PATTERN, tx, ty)
        canvas = np.where(farm_mask[..., None] > 127, farm_pat, canvas)

    park_hits = indices["parks"].query(env, predicate="intersects")
    park_mask = _rasterize_polys(layers.parks, park_hits, matrix)
    if park_mask is not None:
        park_pat = _tile_pattern(WINTER_PARK_PATTERN if is_xmas else PARK_PATTERN, tx, ty)
        canvas = np.where(park_mask[..., None] > 127, park_pat, canvas)

    plaza_hits = indices["plazas"].query(env, predicate="intersects")
    plaza_mask = _rasterize_polys(layers.plazas, plaza_hits, matrix)
    if plaza_mask is not None:
        plaza_pat = _tile_pattern(WINTER_PLAZA_PATTERN if is_xmas else PLAZA_PATTERN, tx, ty)
        canvas = np.where(plaza_mask[..., None] > 127, plaza_pat, canvas)

    # 3. Forest floor + world-grid overlapping scalloped cel-art canopies
    forest_hits = indices["forests"].query(env, predicate="intersects")
    forest_mask = _rasterize_polys(layers.forests, forest_hits, matrix)
    if forest_mask is not None:
        forest_img = Image.fromarray(forest_mask)
        forest_outer = np.asarray(forest_img.filter(ImageFilter.MaxFilter(5)), dtype=np.uint8)
        edge_only = (forest_outer > 127) & (forest_mask <= 127)
        canvas[edge_only] = COL_FOREST_EDGE
        canvas[forest_mask > 127] = COL_FOREST_FLOOR
        canvas = _render_forest_trees(canvas, layers.forests, indices["forests"], z, tx, ty, season=season)

    # 4. Unified 4-pass storybook cel-art water (outer bank shadow -> sandy ledge -> shallow aqua -> shimmering azure)
    water_area_hits = indices["water_areas"].query(env, predicate="intersects")
    waterway_hits = indices["waterways"].query(env, predicate="intersects")
    water_mask = _rasterize_polys(layers.water_areas, water_area_hits, matrix)
    if water_mask is None and len(waterway_hits) > 0:
        water_mask = np.zeros((CANVAS_SIZE, CANVAS_SIZE), dtype=np.uint8)

    if water_mask is not None:
        if len(waterway_hits) > 0:
            w_img = Image.fromarray(water_mask)
            wd = ImageDraw.Draw(w_img)
            px_per_m = 2.0 ** (z - 16) * 0.72
            for idx in waterway_hits:
                geom, width_m = layers.waterways[int(idx)]
                w_px = max(2, int(round(width_m * px_per_m)))
                _draw_lines(wd, [geom], [0], matrix, 255, w_px)
            water_mask = np.asarray(w_img, dtype=np.uint8)

        scale_z = max(0.35, 2.0 ** (z - 16))
        w_img = Image.fromarray(water_mask)
        bank_shadow_mask = np.asarray(w_img.filter(ImageFilter.MaxFilter(_odd(9 * scale_z))), dtype=np.uint8)
        sand_ledge_mask = np.asarray(w_img.filter(ImageFilter.MaxFilter(_odd(5 * scale_z))), dtype=np.uint8)
        deep_mask = np.asarray(w_img.filter(ImageFilter.MinFilter(_odd(5 * scale_z))), dtype=np.uint8)

        canvas[bank_shadow_mask > 127] = COL_BANK_SHADOW
        canvas[sand_ledge_mask > 127] = COL_SAND_LEDGE
        canvas[water_mask > 127] = COL_SHALLOW_AQUA
        water_pat = _tile_pattern(WATER_PATTERN, tx, ty)
        canvas = np.where(deep_mask[..., None] > 127, water_pat, canvas)

    # 5. Two-pass storybook cel-art roads & clear sandy paths (borders merged first, then sunlit earth fills)
    scale_r = 2.0 ** (z - 16)
    img_out = Image.fromarray(canvas)
    rd = ImageDraw.Draw(img_out)

    path_w = max(2, int(round(5.0 * scale_r))) if z >= 13 else 0
    minor_w = max(2, int(round(8.5 * scale_r))) if z >= 13 else max(1, int(round(4.0 * scale_r)))
    major_w = max(3, int(round(12.5 * scale_r)))
    motor_w = max(3, int(round(15.0 * scale_r)))

    path_hits = indices["path"].query(env, predicate="intersects") if path_w > 0 else []
    minor_hits = indices["minor"].query(env, predicate="intersects")
    major_hits = indices["major"].query(env, predicate="intersects")
    motor_hits = indices["motorway"].query(env, predicate="intersects")
    rail_hits = indices["railways"].query(env, predicate="intersects") if z >= 13 else []

    # Pass A: crisp dark-earth borders
    if path_w > 0:
        _draw_lines(rd, layers.roads["path"], path_hits, matrix, (138, 97, 54), path_w + max(2, int(round(2.5 * scale_r))))
    _draw_lines(rd, layers.roads["minor"], minor_hits, matrix, (126, 86, 48), minor_w + max(2, int(round(3.5 * scale_r))))
    _draw_lines(rd, layers.roads["major"], major_hits, matrix, (99, 66, 36), major_w + max(2, int(round(4.0 * scale_r))))
    _draw_lines(rd, layers.roads["motorway"], motor_hits, matrix, (92, 67, 42), motor_w + max(2, int(round(4.0 * scale_r))))

    # Pass B: warm sunlit cream/earth fills
    if path_w > 0:
        _draw_lines(rd, layers.roads["path"], path_hits, matrix, (248, 229, 176), path_w)
    _draw_lines(rd, layers.roads["minor"], minor_hits, matrix, (241, 213, 142), minor_w)
    _draw_lines(rd, layers.roads["major"], major_hits, matrix, (233, 199, 122), major_w)
    if z >= 15:
        _draw_lines(rd, layers.roads["major"], major_hits, matrix, (247, 227, 174), max(2, int(round(major_w * 0.45))))
    _draw_lines(rd, layers.roads["motorway"], motor_hits, matrix, (212, 186, 134), motor_w)

    # Railways
    if len(rail_hits) > 0:
        _draw_lines(rd, layers.railways, rail_hits, matrix, (110, 74, 42), max(2, int(round(3.5 * scale_r))))
        _draw_lines(rd, layers.railways, rail_hits, matrix, (84, 98, 110), max(1, int(round(1.6 * scale_r))))

    # 6. Bake front-up village houses, landmark buildings & greenery (bushes/tulips/daisies) at z >= 15
    if z >= 15:
        road_mask_img = Image.new("L", (CANVAS_SIZE, CANVAS_SIZE), 0)
        rmd = ImageDraw.Draw(road_mask_img)
        if path_w > 0:
            _draw_lines(rmd, layers.roads["path"], path_hits, matrix, 255, path_w + 4)
        _draw_lines(rmd, layers.roads["minor"], minor_hits, matrix, 255, minor_w + 4)
        _draw_lines(rmd, layers.roads["major"], major_hits, matrix, 255, major_w + 6)
        _draw_lines(rmd, layers.roads["motorway"], motor_hits, matrix, 255, motor_w + 8)
        if len(rail_hits) > 0:
            _draw_lines(rmd, layers.railways, rail_hits, matrix, 255, 6)
        occupied_mask = np.asarray(road_mask_img, dtype=np.uint8)
        if water_mask is not None:
            occupied_mask = np.maximum(occupied_mask, water_mask)
        img_out = _render_greenery_and_buildings(
            img_out, z, tx, ty, layers, indices, world_px,
            occupied_mask, plaza_mask, forest_mask, park_mask, farm_mask,
            season=season,
        )

    # Crop padded margin back to exact seamless 256x256 tile
    cropped = img_out.crop((MARGIN, MARGIN, MARGIN + TILE_SIZE, MARGIN + TILE_SIZE))
    return cropped.quantize(colors=128, method=Image.Quantize.FASTOCTREE)


def write_places_geojson(places: list[dict[str, Any]], out_path: Path, merge_existing: bool = False) -> None:
    merged: list[dict[str, Any]] = []
    seen: set[tuple[str, str]] = set()
    if merge_existing and out_path.exists():
        try:
            existing = json.loads(out_path.read_text(encoding="utf-8"))
            for feat in existing.get("features", []):
                props = feat.get("properties") or {}
                name = str(props.get("name", ""))
                cls = str(props.get("class", ""))
                key = (name, cls)
                if name and key not in seen:
                    seen.add(key)
                    merged.append(feat)
        except Exception:
            pass

    for p in places:
        key = (str(p["name"]), str(p["class"]))
        if key in seen:
            continue
        seen.add(key)
        merged.append(
            {
                "type": "Feature",
                "geometry": {"type": "Point", "coordinates": [p["lon"], p["lat"]]},
                "properties": {"name": p["name"], "class": p["class"]},
            }
        )
    payload = {"type": "FeatureCollection", "features": merged}
    out_path.write_text(json.dumps(payload, separators=(",", ":")), encoding="utf-8")


# Worker state initialized once per worker process for multiprocessing tile generation
_WORKER_LAYERS: MapLayers | None = None
_WORKER_INDICES: dict[str, STRtree] | None = None
_WORKER_OUT_DIR: Path | None = None
_WORKER_SEASON: str = ""


def _init_worker(layers: MapLayers, out_dir: Path, season: str = "") -> None:
    global _WORKER_LAYERS, _WORKER_INDICES, _WORKER_OUT_DIR, _WORKER_SEASON
    _WORKER_LAYERS = layers
    _WORKER_INDICES = layers.build_indices()
    _WORKER_OUT_DIR = out_dir
    _WORKER_SEASON = season


def _render_and_save_task(task: tuple[int, int, int]) -> int:
    z, tx, ty = task
    assert _WORKER_LAYERS is not None and _WORKER_INDICES is not None and _WORKER_OUT_DIR is not None
    tile = render_tile(z, tx, ty, _WORKER_LAYERS, _WORKER_INDICES, season=_WORKER_SEASON)
    tile_dir = _WORKER_OUT_DIR / str(z) / str(tx)
    tile_dir.mkdir(parents=True, exist_ok=True)
    tile.save(tile_dir / f"{ty}.png", format="PNG", optimize=True)
    return 1


def generate_tiles_for_region(
    pbf_file: Path,
    region: RegionConfig,
    out_dir: Path,
    min_zoom: int = 11,
    max_zoom: int = 17,
    workers: int | None = None,
    merge_places: bool = False,
    season: str = "",
) -> dict[str, int]:
    """Extract padded region OSM layers and render all storybook cel-art XYZ tiles."""
    t0 = time.monotonic()
    out_dir.mkdir(parents=True, exist_ok=True)

    # Save seamless pure grass/winter meadow fallback tile
    fb_pat = WINTER_GRASS_PATTERN if season == "christmas" else GRASS_PATTERN
    fallback = Image.fromarray(fb_pat).quantize(colors=64, method=Image.Quantize.FASTOCTREE)
    fallback.save(out_dir / "fallback.png", format="PNG", optimize=True)

    # Pad extraction slightly past visible region so edges have full context
    padded = RegionConfig(
        id=region.id,
        name=region.name,
        min_lat=region.min_lat - 0.015,
        max_lat=region.max_lat + 0.015,
        min_lon=region.min_lon - 0.025,
        max_lon=region.max_lon + 0.025,
        h3_resolution=region.h3_resolution,
        pbf_url=region.pbf_url,
    )
    clipped_pbf = out_dir / ".tiles_clipped.osm.pbf"
    extract_bbox_pbf(pbf_file, padded, clipped_pbf)
    layers = load_map_layers(clipped_pbf)
    clipped_pbf.unlink(missing_ok=True)

    write_places_geojson(layers.places, out_dir / "places.geojson", merge_existing=merge_places)

    tasks: list[tuple[int, int, int]] = []
    for z in range(min_zoom, max_zoom + 1):
        xs, ys = tile_range_for_bbox(padded.min_lat, padded.min_lon, padded.max_lat, padded.max_lon, z, pad_tiles=0)
        for tx in xs:
            for ty in ys:
                tasks.append((z, tx, ty))

    rendered = 0
    if len(tasks) > 0:
        with ProcessPoolExecutor(max_workers=workers, initializer=_init_worker, initargs=(layers, out_dir, season)) as pool:
            for count in pool.map(_render_and_save_task, tasks, chunksize=16):
                rendered += count

    elapsed = time.monotonic() - t0
    print(f"Rendered {rendered} storybook cel-art tiles (z{min_zoom}-z{max_zoom}) + {len(layers.places)} places in {elapsed:.1f}s -> {out_dir}")
    return {"tiles": rendered, "places": len(layers.places)}


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Render custom storybook cel-art XYZ PNG tiles from OSM PBF.")
    parser.add_argument("--region", default="pijnacker-delft", help="Preset region ID")
    parser.add_argument("--min-lat", type=float, help="Override bounding box min latitude")
    parser.add_argument("--max-lat", type=float, help="Override bounding box max latitude")
    parser.add_argument("--min-lon", type=float, help="Override bounding box min longitude")
    parser.add_argument("--max-lon", type=float, help="Override bounding box max longitude")
    parser.add_argument("--merge-places", action="store_true", help="Merge into existing places.geojson")
    parser.add_argument("--pbf-file", required=True, help="Path to source .osm.pbf file")
    parser.add_argument("--out-dir", required=True, help="Output directory for XYZ PNG tiles")
    parser.add_argument("--min-zoom", type=int, default=11)
    parser.add_argument("--max-zoom", type=int, default=17)
    parser.add_argument("--workers", type=int, default=None)
    parser.add_argument("--season", default="", help="Optional seasonal theme (e.g. christmas)")
    args = parser.parse_args(argv)

    base = REGIONS[args.region]
    region = RegionConfig(
        id=base.id,
        name=base.name,
        min_lat=args.min_lat if args.min_lat is not None else base.min_lat,
        max_lat=args.max_lat if args.max_lat is not None else base.max_lat,
        min_lon=args.min_lon if args.min_lon is not None else base.min_lon,
        max_lon=args.max_lon if args.max_lon is not None else base.max_lon,
        h3_resolution=base.h3_resolution,
        pbf_url=base.pbf_url,
    )
    generate_tiles_for_region(
        pbf_file=Path(args.pbf_file),
        region=region,
        out_dir=Path(args.out_dir),
        min_zoom=args.min_zoom,
        max_zoom=args.max_zoom,
        workers=args.workers,
        merge_places=args.merge_places,
        season=args.season.strip().lower(),
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
