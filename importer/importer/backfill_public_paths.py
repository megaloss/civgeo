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
from importer.hexgen import is_public_path_tags
from importer.pathgraph import extract_public_path_graph_from_pbf, persist_public_path_graph
from importer.pbf import extract_bbox_pbf


def collect_public_path_cells_from_pbf(
    pbf_path: Path,
    existing_cells: list[str],
) -> set[str]:
    """Scan a clipped .osm.pbf and return H3 cells intersecting publicly accessible walkable/cyclable ways."""
    wkbfab = osmium.geom.WKBFactory()
    path_geoms = []

    processor = osmium.FileProcessor(str(pbf_path)).with_locations()
    for obj in processor:
        if not obj.is_way():
            continue
        tags = {t.k: t.v for t in obj.tags}
        if not tags or not is_public_path_tags(tags):
            continue
        try:
            wkb_hex = wkbfab.create_linestring(obj.nodes)
            line = shapely.wkb.loads(wkb_hex, hex=True)
            if not line.is_empty:
                path_geoms.append(line)
        except Exception:
            continue

    matched: set[str] = set()
    if not path_geoms:
        return matched

    tree = STRtree(path_geoms)
    for cell in existing_cells:
        boundary = h3.cell_to_boundary(cell)
        ring = [(lon, lat) for lat, lon in boundary]
        ring.append(ring[0])
        cell_poly = Polygon(ring)
        for idx in tree.query(cell_poly):
            if cell_poly.intersects(path_geoms[int(idx)]):
                matched.add(cell)
                break

    return matched


def backfill_public_path_hexes(database_url: str, pbf_file: Path) -> int:
    """Re-sync hexes.has_public_path strictly from public walkable/cyclable OSM ways in a local .osm.pbf."""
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
        id="backfill-public-paths",
        name="Backfill Public Paths",
        min_lat=min_lat,
        max_lat=max_lat,
        min_lon=min_lon,
        max_lon=max_lon,
        h3_resolution=res,
    )
    clipped_pbf = Path("/tmp/civ_backfill_public_paths.osm.pbf")
    try:
        extract_bbox_pbf(pbf_file, region, clipped_pbf)
        matched = sorted(collect_public_path_cells_from_pbf(clipped_pbf, existing_cells))
        graph_nodes, graph_edges = extract_public_path_graph_from_pbf(clipped_pbf, h3_resolution=res)
    finally:
        if clipped_pbf.exists():
            clipped_pbf.unlink()

    if not matched:
        print("Warning: 0 public-path hexes matched from PBF.", file=sys.stderr)
        return 0

    with psycopg.connect(database_url) as conn:
        with conn.cursor() as cur:
            cur.execute(
                """
                SELECT COUNT(*) FILTER (WHERE has_public_path = FALSE AND h3_index = ANY(%s)),
                       COUNT(*) FILTER (WHERE has_public_path = TRUE AND NOT (h3_index = ANY(%s)))
                FROM hexes
                """,
                (matched, matched),
            )
            set_true, cleared_false = cur.fetchone()
            cur.execute(
                """
                UPDATE hexes
                SET has_public_path = (h3_index = ANY(%s))
                WHERE has_public_path IS DISTINCT FROM (h3_index = ANY(%s))
                """,
                (matched, matched),
            )
            updated = cur.rowcount
        conn.commit()

    persist_public_path_graph(database_url, graph_nodes, graph_edges, replace_all=True)

    print(
        f"Matched {len(matched)}/{len(existing_cells)} public-path hexes; updated {updated} rows "
        f"(set TRUE: {set_true}, cleared FALSE: {cleared_false}). "
        f"Persisted path graph: {len(graph_nodes)} nodes, {len(graph_edges)} edges."
    )
    return len(matched)


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Backfill hexes.has_public_path from a local .osm.pbf extract.")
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

    count = backfill_public_path_hexes(database_url, pbf_path)
    return 0 if count > 0 else 1


if __name__ == "__main__":
    raise SystemExit(main())
