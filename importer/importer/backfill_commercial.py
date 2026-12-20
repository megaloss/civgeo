import argparse
import os
from pathlib import Path
import sys

import h3
import osmium
import psycopg
from shapely.geometry import Polygon
from shapely.strtree import STRtree
import shapely.wkb

from importer.config import RegionConfig
from importer.hexgen import is_commercial_tags
from importer.pbf import extract_bbox_pbf


def collect_commercial_cells_from_pbf(
    pbf_path: Path,
    region: RegionConfig,
    existing_cells: list[str],
) -> set[str]:
    """Scan a clipped .osm.pbf and return H3 cells intersecting supermarket/commercial nodes or areas."""
    wkbfab = osmium.geom.WKBFactory()
    comm_cells: set[str] = set()
    comm_geoms = []

    processor = osmium.FileProcessor(str(pbf_path)).with_locations().with_areas()
    for obj in processor:
        tags = {t.k: t.v for t in obj.tags}
        if not tags or not is_commercial_tags(tags):
            continue

        if obj.is_node():
            if not obj.location.valid():
                continue
            lat = float(obj.location.lat)
            lon = float(obj.location.lon)
            if region.min_lat <= lat <= region.max_lat and region.min_lon <= lon <= region.max_lon:
                comm_cells.add(h3.latlng_to_cell(lat, lon, region.h3_resolution))
            continue

        if obj.is_area():
            try:
                wkb_hex = wkbfab.create_multipolygon(obj)
                geom = shapely.wkb.loads(wkb_hex, hex=True)
                if not geom.is_valid:
                    geom = geom.buffer(0)
                if geom.is_empty:
                    continue
                comm_geoms.append(geom)
            except Exception:
                continue

    existing_set = set(existing_cells)
    matched = comm_cells & existing_set

    if comm_geoms:
        tree = STRtree(comm_geoms)
        for cell in existing_cells:
            if cell in matched:
                continue
            boundary = h3.cell_to_boundary(cell)
            ring = [(lon, lat) for lat, lon in boundary]
            ring.append(ring[0])
            cell_poly = Polygon(ring)
            for idx in tree.query(cell_poly):
                if cell_poly.intersects(comm_geoms[int(idx)]):
                    matched.add(cell)
                    break

    return matched


def backfill_commercial_hexes(database_url: str, pbf_file: Path) -> int:
    """Re-sync hexes.is_commercial strictly from eligible OSM shop features in a local .osm.pbf extract."""
    with psycopg.connect(database_url) as conn:
        with conn.cursor() as cur:
            cur.execute(
                """
                SELECT MIN(min_lat), MAX(max_lat), MIN(min_lon), MAX(max_lon), MAX(h3_resolution)
                FROM regions
                """
            )
            row = cur.fetchone()
            if not row or row[0] is None:
                print("No regions found in database; skipping backfill.")
                return 0
            min_lat, max_lat, min_lon, max_lon, res = (
                float(row[0]), float(row[1]), float(row[2]), float(row[3]), int(row[4]),
            )
            cur.execute("SELECT h3_index FROM hexes")
            existing_cells = [r[0] for r in cur.fetchall()]

    region = RegionConfig(
        id="backfill-commercial",
        name="Backfill Commercial",
        min_lat=min_lat,
        max_lat=max_lat,
        min_lon=min_lon,
        max_lon=max_lon,
        h3_resolution=res,
    )
    clipped_pbf = Path("/tmp/civ_backfill_commercial.osm.pbf")
    try:
        extract_bbox_pbf(pbf_file, region, clipped_pbf)
        matched = sorted(collect_commercial_cells_from_pbf(clipped_pbf, region, existing_cells))
    finally:
        if clipped_pbf.exists():
            clipped_pbf.unlink()

    if not matched:
        print("Warning: 0 commercial hexes matched from PBF.", file=sys.stderr)
        return 0

    with psycopg.connect(database_url) as conn:
        with conn.cursor() as cur:
            cur.execute(
                """
                SELECT COUNT(*) FILTER (WHERE is_commercial = FALSE AND h3_index = ANY(%s)),
                       COUNT(*) FILTER (WHERE is_commercial = TRUE AND NOT (h3_index = ANY(%s)))
                FROM hexes
                """,
                (matched, matched),
            )
            set_true, cleared_false = cur.fetchone()
            cur.execute(
                """
                UPDATE hexes
                SET is_commercial = (h3_index = ANY(%s))
                WHERE is_commercial IS DISTINCT FROM (h3_index = ANY(%s))
                """,
                (matched, matched),
            )
            updated = cur.rowcount
        conn.commit()

    print(
        f"Matched {len(matched)} shop hexes; updated {updated} rows "
        f"(set TRUE: {set_true}, cleared FALSE: {cleared_false})."
    )
    return len(matched)


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Backfill hexes.is_commercial from a local .osm.pbf extract.")
    parser.add_argument("--pbf-file", required=True, help="Path to local regional .osm.pbf file")
    args = parser.parse_args(argv)

    database_url = os.getenv("DATABASE_URL")
    if not database_url:
        print("DATABASE_URL environment variable is required.", file=sys.stderr)
        return 1

    pbf_path = Path(args.pbf_file)
    if not pbf_path.exists():
        print(f"PBF file not found: {pbf_path}", file=sys.stderr)
        return 1

    count = backfill_commercial_hexes(database_url, pbf_path)
    return 0 if count > 0 else 1


if __name__ == "__main__":
    raise SystemExit(main())
