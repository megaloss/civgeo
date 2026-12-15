import argparse
from collections import Counter
import os
from pathlib import Path
import sys

from importer.config import REGIONS, RegionConfig
from importer.db import persist_world
from importer.hexgen import generate_world, generate_world_from_features
from importer.osm import fetch_osm_data
from importer.pbf import download_pbf, extract_bbox_pbf, load_pbf_features


def parse_args(argv: list[str] | None = None) -> argparse.Namespace:
    parser = argparse.ArgumentParser(description="Import OSM region into Civ H3 hexes and findings.")
    parser.add_argument("--region", default="pijnacker-delft", help="Preset region ID")
    parser.add_argument("--region-id", help="Override region ID for custom bounding box")
    parser.add_argument("--region-name", help="Override region display name")
    parser.add_argument("--min-lat", type=float, help="Override bounding box min latitude")
    parser.add_argument("--max-lat", type=float, help="Override bounding box max latitude")
    parser.add_argument("--min-lon", type=float, help="Override bounding box min longitude")
    parser.add_argument("--max-lon", type=float, help="Override bounding box max longitude")
    parser.add_argument("--source", choices=["pbf", "overpass", "demo"], help="OSM data source")
    parser.add_argument("--pbf-url", help="URL to regional .osm.pbf (e.g., Geofabrik)")
    parser.add_argument("--pbf-file", help="Path to local cached .osm.pbf file")
    parser.add_argument("--cache-file", help="Path to cache Overpass JSON")
    parser.add_argument("--offline-demo", action="store_true", help="Alias for --source demo")
    parser.add_argument(
        "--prune-region-findings",
        action="store_true",
        help="Remove unclaimed findings in this region not present in the new import",
    )
    parser.add_argument("--dry-run", action="store_true", help="Generate hexes without writing to PostgreSQL")
    return parser.parse_args(argv)


def resolve_region(args: argparse.Namespace) -> RegionConfig:
    if args.region in REGIONS:
        base = REGIONS[args.region]
    else:
        if None in (args.min_lat, args.max_lat, args.min_lon, args.max_lon):
            raise SystemExit(f"Unknown preset region '{args.region}' and custom bbox flags were not provided.")
        base = RegionConfig(
            id=args.region,
            name=args.region,
            min_lat=args.min_lat,
            max_lat=args.max_lat,
            min_lon=args.min_lon,
            max_lon=args.max_lon,
        )

    return RegionConfig(
        id=args.region_id or base.id,
        name=args.region_name or base.name,
        min_lat=args.min_lat if args.min_lat is not None else base.min_lat,
        max_lat=args.max_lat if args.max_lat is not None else base.max_lat,
        min_lon=args.min_lon if args.min_lon is not None else base.min_lon,
        max_lon=args.max_lon if args.max_lon is not None else base.max_lon,
        h3_resolution=base.h3_resolution,
        pbf_url=args.pbf_url or base.pbf_url,
    )


def main(argv: list[str] | None = None) -> int:
    args = parse_args(argv)
    region = resolve_region(args)

    source = "demo" if args.offline_demo else args.source
    if source is None:
        source = "pbf" if (args.pbf_file or region.pbf_url) else "overpass"

    if source == "pbf":
        if args.pbf_file:
            src_pbf = Path(args.pbf_file)
        elif region.pbf_url:
            pbf_name = Path(region.pbf_url.rstrip("/")).name or f"{region.id}.osm.pbf"
            src_pbf = download_pbf(region.pbf_url, Path("/app/cache") / pbf_name)
        else:
            print("--pbf-url or --pbf-file is required when --source pbf is selected.", file=sys.stderr)
            return 1

        clipped_pbf = Path("/app/cache") / f"{region.id}.clipped.osm.pbf"
        extract_bbox_pbf(src_pbf, region, clipped_pbf)
        terrain_features, poi_elements = load_pbf_features(clipped_pbf, region)
        hexes, findings = generate_world_from_features(region, terrain_features, poi_elements)
    else:
        cache_path = Path(args.cache_file) if args.cache_file else Path("/app/cache") / f"{region.id}.json"
        osm_data = fetch_osm_data(region, cache_file=cache_path, offline_demo=(source == "demo"))
        hexes, findings = generate_world(region, osm_data)

    terrain_counts = Counter(h.terrain_type for h in hexes)
    finding_counts = Counter((f.kind, f.claim_mode) for f in findings)

    print(f"Region: {region.id} ({region.name}) @ H3 res {region.h3_resolution} [source={source}]")
    print(f"Generated {len(hexes)} hexes: {dict(sorted(terrain_counts.items()))}")
    print(f"Generated {len(findings)} findings: { {f'{k}:{m}': c for (k, m), c in sorted(finding_counts.items())} }")

    if args.dry_run:
        print("Dry-run enabled; skipping database write.")
        return 0

    database_url = os.getenv("DATABASE_URL")
    if not database_url:
        print("DATABASE_URL is required unless --dry-run is set.", file=sys.stderr)
        return 1

    persist_world(
        database_url,
        region,
        hexes,
        findings,
        prune_unclaimed_findings=args.prune_region_findings,
    )
    print("Successfully persisted world data to PostgreSQL.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
