import json
from pathlib import Path
from typing import Any

import httpx

from importer.config import RegionConfig

OVERPASS_ENDPOINTS = [
    "https://overpass-api.de/api/interpreter",
    "https://overpass.private.coffee/api/interpreter",
]


def build_overpass_query(region: RegionConfig) -> str:
    """Build an Overpass QL query for terrain features and safe public POIs."""
    bbox = f"{region.min_lat},{region.min_lon},{region.max_lat},{region.max_lon}"
    return f"""[out:json][timeout:90];
(
  way["natural"~"water|wood|wetland|grassland|scrub"]({bbox});
  relation["natural"~"water|wood|wetland"]({bbox});
  way["waterway"~"river|canal|stream|drain"]({bbox});
  way["landuse"~"forest|farmland|farmyard|meadow|grass|residential|commercial|industrial|retail|recreation_ground"]({bbox});
  relation["landuse"~"forest|farmland|meadow|residential|commercial"]({bbox});
  way["leisure"~"park|nature_reserve|garden|playground"]({bbox});
  relation["leisure"~"park|nature_reserve"]({bbox});
  node["tourism"~"attraction|viewpoint|museum|artwork|monument"]({bbox});
  node["historic"]({bbox});
  way["historic"]({bbox});
  node["amenity"~"fountain|library|place_of_worship|community_centre|cafe"]({bbox});
  node["leisure"~"park|playground|nature_reserve"]({bbox});
);
out geom;
"""


def fetch_osm_data(
    region: RegionConfig,
    cache_file: Path | None = None,
    offline_demo: bool = False,
) -> dict[str, Any]:
    """Load OSM elements from offline demo, local cache, or Overpass API mirrors."""
    if offline_demo:
        return generate_offline_demo_osm(region)

    if cache_file and cache_file.exists():
        return json.loads(cache_file.read_text(encoding="utf-8"))

    query = build_overpass_query(region)
    last_error: Exception | None = None

    for endpoint in OVERPASS_ENDPOINTS:
        try:
            with httpx.Client(
                timeout=95.0,
                headers={"User-Agent": "civ-osm-importer/0.1"},
            ) as client:
                resp = client.post(endpoint, data={"data": query})
                resp.raise_for_status()
                try:
                    data = resp.json()
                except Exception as exc:
                    snippet = resp.text[:200].replace("\n", " ")
                    raise ValueError(
                        f"Non-JSON response (HTTP {resp.status_code}) from {endpoint}: {snippet}"
                    ) from exc
                if "elements" not in data:
                    raise ValueError(f"Overpass response from {endpoint} missing 'elements'")
                if cache_file:
                    cache_file.parent.mkdir(parents=True, exist_ok=True)
                    cache_file.write_text(json.dumps(data), encoding="utf-8")
                return data
        except Exception as exc:
            last_error = exc

    raise RuntimeError(f"Failed to fetch OSM data from Overpass mirrors: {last_error}")


def _rect_geom(min_lat: float, min_lon: float, max_lat: float, max_lon: float) -> list[dict[str, float]]:
    return [
        {"lat": min_lat, "lon": min_lon},
        {"lat": min_lat, "lon": max_lon},
        {"lat": max_lat, "lon": max_lon},
        {"lat": max_lat, "lon": min_lon},
        {"lat": min_lat, "lon": min_lon},
    ]


def generate_offline_demo_osm(region: RegionConfig) -> dict[str, Any]:
    """Create deterministic representative OSM features for Pijnacker–Delft."""
    elements: list[dict[str, Any]] = [
        # Delftse Hout (forest & lake)
        {
            "type": "way",
            "id": 900001,
            "tags": {"natural": "wood", "name": "Delftse Hout"},
            "geometry": _rect_geom(52.011, 4.375, 52.023, 4.395),
        },
        {
            "type": "way",
            "id": 900002,
            "tags": {"natural": "water", "name": "Grote Plas Delftse Hout"},
            "geometry": _rect_geom(52.014, 4.380, 52.019, 4.388),
        },
        # Bieslandse Bos (forest)
        {
            "type": "way",
            "id": 900003,
            "tags": {"landuse": "forest", "name": "Bieslandse Bos"},
            "geometry": _rect_geom(52.005, 4.396, 52.021, 4.415),
        },
        # Dobbeplas (water + park)
        {
            "type": "way",
            "id": 900004,
            "tags": {"leisure": "park", "name": "Natuurgebied Dobbeplas"},
            "geometry": _rect_geom(52.023, 4.418, 52.033, 4.438),
        },
        {
            "type": "way",
            "id": 900005,
            "tags": {"natural": "water", "name": "Dobbeplas"},
            "geometry": _rect_geom(52.025, 4.422, 52.031, 4.433),
        },
        # Pijnacker urban core
        {
            "type": "way",
            "id": 900006,
            "tags": {"landuse": "residential", "name": "Pijnacker Centrum"},
            "geometry": _rect_geom(52.013, 4.425, 52.024, 4.448),
        },
        # Delfgauw residential
        {
            "type": "way",
            "id": 900007,
            "tags": {"landuse": "residential", "name": "Delfgauw"},
            "geometry": _rect_geom(51.999, 4.385, 52.008, 4.405),
        },
        # Delft old town urban core
        {
            "type": "way",
            "id": 900008,
            "tags": {"landuse": "commercial", "name": "Delft Binnenstad"},
            "geometry": _rect_geom(52.005, 4.350, 52.017, 4.370),
        },
        # Polder farmland between Pijnacker and Delfgauw
        {
            "type": "way",
            "id": 900009,
            "tags": {"landuse": "farmland", "name": "Zuidpolder"},
            "geometry": _rect_geom(51.997, 4.406, 52.013, 4.435),
        },
        # Schie canal
        {
            "type": "way",
            "id": 900010,
            "tags": {"waterway": "canal", "name": "Delftsche Schie"},
            "geometry": [
                {"lat": 51.996, "lon": 4.361},
                {"lat": 52.012, "lon": 4.360},
                {"lat": 52.030, "lon": 4.356},
            ],
        },
        # Public POIs (landmarks, parks, amenities)
        {
            "type": "node",
            "id": 910001,
            "lat": 52.0120,
            "lon": 4.3605,
            "tags": {"historic": "monument", "name": "Nieuwe Kerk Delft"},
        },
        {
            "type": "node",
            "id": 910002,
            "lat": 52.0115,
            "lon": 4.3585,
            "tags": {"tourism": "attraction", "name": "Stadhuis Delft"},
        },
        {
            "type": "node",
            "id": 910003,
            "lat": 52.0185,
            "lon": 4.4325,
            "tags": {"amenity": "library", "name": "Bibliotheek Pijnacker"},
        },
        {
            "type": "node",
            "id": 910004,
            "lat": 52.0175,
            "lon": 4.4345,
            "tags": {"historic": "church", "name": "Ackersdijkse Kerk"},
        },
        {
            "type": "node",
            "id": 910005,
            "lat": 52.0160,
            "lon": 4.3830,
            "tags": {"tourism": "viewpoint", "name": "Delftse Hout Uitkijkpunt"},
        },
        {
            "type": "node",
            "id": 910006,
            "lat": 52.0135,
            "lon": 4.4030,
            "tags": {"leisure": "nature_reserve", "name": "Bieslandse Bos Pad"},
        },
        {
            "type": "node",
            "id": 910007,
            "lat": 52.0275,
            "lon": 4.4265,
            "tags": {"leisure": "park", "name": "Dobbeplas Strand"},
        },
        {
            "type": "node",
            "id": 910008,
            "lat": 52.0040,
            "lon": 4.3950,
            "tags": {"amenity": "community_centre", "name": "Delfgauw Dorpshuis"},
        },
        {
            "type": "node",
            "id": 910009,
            "lat": 52.0155,
            "lon": 4.3860,
            "tags": {"historic": "windmill", "name": "Oude Poldermolen"},
        },
        # Supermarket node for commercial hex marking (must NOT become a finding)
        {
            "type": "node",
            "id": 910010,
            "lat": 52.0180,
            "lon": 4.4360,
            "tags": {"shop": "supermarket", "name": "Pijnacker Markt"},
        },
        # Should be filtered out because access=private
        {
            "type": "node",
            "id": 910099,
            "lat": 52.0190,
            "lon": 4.4310,
            "tags": {"historic": "building", "access": "private", "name": "Private Courtyard"},
        },
    ]
    return {"version": 0.6, "generator": "offline-demo", "elements": elements}
