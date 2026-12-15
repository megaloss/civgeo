from dataclasses import dataclass


@dataclass(frozen=True)
class RegionConfig:
    id: str
    name: str
    min_lat: float
    max_lat: float
    min_lon: float
    max_lon: float
    h3_resolution: int = 10
    pbf_url: str | None = None


REGIONS: dict[str, RegionConfig] = {
    "pijnacker-delft": RegionConfig(
        id="pijnacker-delft",
        name="Pijnacker - Delft",
        min_lat=51.995,
        max_lat=52.038,
        min_lon=4.345,
        max_lon=4.455,
        h3_resolution=10,
        pbf_url="https://download.geofabrik.de/europe/netherlands/zuid-holland-latest.osm.pbf",
    ),
}
