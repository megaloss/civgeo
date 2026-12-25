import subprocess
from pathlib import Path
from typing import Any

import httpx
import osmium
import shapely.wkb

from importer.config import RegionConfig
from importer.hexgen import (
    EXCLUDED_ACCESS,
    EXCLUDED_HIGHWAYS,
    WATERWAY_TYPES,
    classify_terrain,
    is_commercial_tags,
    is_public_path_tags,
)

LANDMARK_TOURISM = {"attraction", "viewpoint", "museum", "artwork", "monument"}
CACHE_LEISURE = {"park", "nature_reserve", "playground"}
CACHE_AMENITY = {"fountain", "library", "place_of_worship", "community_centre"}
CIVIC_STUDY_AMENITIES = {"library", "school", "university", "college", "place_of_worship"}


def download_pbf(url: str, dest: Path) -> Path:
    """Download an .osm.pbf file if not already cached locally."""
    if dest.exists() and dest.stat().st_size > 0:
        return dest

    dest.parent.mkdir(parents=True, exist_ok=True)
    part = dest.with_suffix(dest.suffix + ".part")

    with httpx.Client(
        follow_redirects=True,
        timeout=300.0,
        headers={"User-Agent": "civ-osm-importer/0.1"},
    ) as client:
        with client.stream("GET", url) as resp:
            resp.raise_for_status()
            with part.open("wb") as fh:
                for chunk in resp.iter_bytes(chunk_size=1024 * 256):
                    fh.write(chunk)

    part.replace(dest)
    return dest


def extract_bbox_pbf(src_pbf: Path, region: RegionConfig, out_pbf: Path) -> Path:
    """Clip a regional .osm.pbf to the region bounding box using osmium-tool."""
    out_pbf.parent.mkdir(parents=True, exist_ok=True)
    bbox = f"{region.min_lon},{region.min_lat},{region.max_lon},{region.max_lat}"
    subprocess.run(
        [
            "osmium",
            "extract",
            "--overwrite",
            "-b",
            bbox,
            str(src_pbf),
            "-o",
            str(out_pbf),
        ],
        check=True,
    )
    return out_pbf


def _in_bbox(lat: float, lon: float, region: RegionConfig) -> bool:
    return region.min_lat <= lat <= region.max_lat and region.min_lon <= lon <= region.max_lon


def _is_candidate_poi(tags: dict[str, str], is_area: bool) -> bool:
    if tags.get("access") in EXCLUDED_ACCESS or tags.get("highway") in EXCLUDED_HIGHWAYS:
        return False

    if tags.get("amenity") in CIVIC_STUDY_AMENITIES:
        return True

    if tags.get("historic") or tags.get("tourism") in LANDMARK_TOURISM:
        return True

    leisure = tags.get("leisure", "")
    if is_area:
        return leisure in {"park", "nature_reserve"} and bool(tags.get("name"))

    if leisure in CACHE_LEISURE:
        return leisure == "playground" or bool(tags.get("name"))

    return tags.get("amenity") in CACHE_AMENITY and bool(tags.get("name"))


def load_pbf_features(
    pbf_path: Path, region: RegionConfig
) -> tuple[list[tuple[Any, str]], list[dict[str, Any]]]:
    """Stream terrain geometries and public POI candidates from an extracted .osm.pbf."""
    wkbfab = osmium.geom.WKBFactory()
    terrain_features: list[tuple[Any, str]] = []
    poi_elements: list[dict[str, Any]] = []

    processor = osmium.FileProcessor(str(pbf_path)).with_locations().with_areas()
    for obj in processor:
        tags = {t.k: t.v for t in obj.tags}
        if not tags:
            continue

        if obj.is_node():
            if not obj.location.valid():
                continue
            lat = float(obj.location.lat)
            lon = float(obj.location.lon)
            if not _in_bbox(lat, lon, region):
                continue
            want_comm = is_commercial_tags(tags)
            if _is_candidate_poi(tags, is_area=False) or want_comm:
                poi_elements.append(
                    {
                        "type": "node",
                        "id": obj.id,
                        "lat": lat,
                        "lon": lon,
                        "tags": tags,
                    }
                )
            continue

        if obj.is_way():
            if is_public_path_tags(tags):
                try:
                    wkb_hex = wkbfab.create_linestring(obj.nodes)
                    line = shapely.wkb.loads(wkb_hex, hex=True)
                    if not line.is_empty:
                        poi_elements.append(
                            {
                                "type": "public_path",
                                "id": obj.id,
                                "tags": tags,
                                "geom": line,
                            }
                        )
                except Exception:
                    pass
            if not obj.is_closed() and tags.get("waterway") in WATERWAY_TYPES:
                try:
                    wkb_hex = wkbfab.create_linestring(obj.nodes)
                    line = shapely.wkb.loads(wkb_hex, hex=True)
                    if not line.is_empty:
                        terrain_features.append((line.buffer(0.0002), "water"))
                except Exception:
                    continue
            if not obj.is_closed():
                continue

        if obj.is_area():
            terrain = classify_terrain(tags)
            want_poi = _is_candidate_poi(tags, is_area=True)
            want_comm = is_commercial_tags(tags)
            if not terrain and not want_poi and not want_comm:
                continue
            try:
                wkb_hex = wkbfab.create_multipolygon(obj)
                geom = shapely.wkb.loads(wkb_hex, hex=True)
                if not geom.is_valid:
                    geom = geom.buffer(0)
                if geom.is_empty:
                    continue
            except Exception:
                continue

            if terrain:
                terrain_features.append((geom, terrain))
            if want_poi:
                pt = geom.representative_point()
                if _in_bbox(pt.y, pt.x, region):
                    poi_elements.append(
                        {
                            "type": "area",
                            "id": obj.orig_id(),
                            "lat": float(pt.y),
                            "lon": float(pt.x),
                            "tags": tags,
                            **({"geom": geom} if want_comm else {}),
                        }
                    )
            elif want_comm:
                pt = geom.representative_point()
                if _in_bbox(pt.y, pt.x, region):
                    poi_elements.append(
                        {
                            "type": "commercial_area",
                            "id": obj.orig_id(),
                            "lat": float(pt.y),
                            "lon": float(pt.x),
                            "tags": tags,
                            "geom": geom,
                        }
                    )

    return terrain_features, poi_elements
