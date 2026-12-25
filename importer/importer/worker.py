"""Background worker that processes pending frontier map expansion jobs."""

from __future__ import annotations

import json
import math
import os
import signal
import sys
import time
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

import h3
import psycopg

from importer.config import REGIONS, RegionConfig
from importer.db import persist_world
from importer.era import grant_era_rewards
from importer.hexgen import generate_world_from_features
from importer.pathgraph import extract_public_path_graph_from_pbf, persist_public_path_graph
from importer.pbf import extract_bbox_pbf, load_pbf_features
from importer.tiles import generate_tiles_for_region

EXPANSION_LOCK_KEY = 884201
DEFAULT_POLL_INTERVAL_SECONDS = 30
FRONTIER_DISK_K = 3
EXPANSION_ERA_REWARD = 50


def compute_frontier_hexes(all_cells: set[str], rim_k: int = FRONTIER_DISK_K) -> set[str]:
    """Return all H3 cells whose grid_disk(cell, rim_k) contains at least one missing cell."""
    frontier: set[str] = set()
    for cell in all_cells:
        for nb in h3.grid_disk(cell, rim_k):
            if nb not in all_cells:
                frontier.add(cell)
                break
    return frontier


def recompute_frontier_flags(conn: psycopg.Connection[Any], region_slug: str) -> int:
    """Recompute hexes.is_frontier across a region inside the open connection."""
    with conn.cursor() as cur:
        cur.execute("SELECT h3_index FROM hexes WHERE region_id = %s", (region_slug,))
        all_cells = {row[0] for row in cur.fetchall()}

    frontier = sorted(compute_frontier_hexes(all_cells))
    with conn.cursor() as cur:
        cur.execute(
            """
            UPDATE hexes
            SET is_frontier = (h3_index = ANY(%s))
            WHERE region_id = %s
            """,
            (frontier, region_slug),
        )
    return len(frontier)


def award_expansion_era(cur: psycopg.Cursor[Any], structure_id: str | None, base_era: int = EXPANSION_ERA_REWARD) -> list[str]:
    """Grant +50 Era Score (+10% rounded up if Wayfarer's Beacon active) to triggering contributors."""
    if not structure_id:
        return []

    cur.execute(
        """
        SELECT DISTINCT player_id
        FROM structure_shares
        WHERE structure_id = %s::uuid
          AND (wood + stone + food + granary_food_fed) > 0
        """,
        (structure_id,),
    )
    player_ids = [str(row[0]) for row in cur.fetchall()]
    if not player_ids:
        cur.execute("SELECT builder_id FROM structures WHERE id = %s::uuid", (structure_id,))
        row = cur.fetchone()
        if row and row[0]:
            player_ids = [str(row[0])]

    now = datetime.now(timezone.utc)
    awarded: list[str] = []
    for pid in player_ids:
        cur.execute("SELECT beacon_buff_expires_at FROM players WHERE id = %s::uuid FOR UPDATE", (pid,))
        prow = cur.fetchone()
        if not prow:
            continue
        beacon_exp = prow[0]
        era = base_era
        if beacon_exp is not None and beacon_exp > now:
            era = int(math.ceil(base_era * 1.10))
        cur.execute("UPDATE players SET era_score = era_score + %s WHERE id = %s::uuid", (era, pid))
        grant_era_rewards(cur, pid)
        awarded.append(pid)
    return awarded


def process_one_job(database_url: str, pbf_file: Path, tiles_dir: Path | None = None) -> bool:
    """Acquire advisory lock, process at most one pending map_expansion_jobs row, and return True if processed."""
    job: dict[str, Any] | None = None
    with psycopg.connect(database_url) as conn:
        with conn.cursor() as cur:
            cur.execute("SELECT pg_try_advisory_lock(%s)", (EXPANSION_LOCK_KEY,))
            if not cur.fetchone()[0]:
                return False

            try:
                cur.execute(
                    """
                    SELECT id, triggered_by_structure_id::text, region_slug, center_h3, direction,
                           bbox_min_lat, bbox_min_lon, bbox_max_lat, bbox_max_lon
                    FROM map_expansion_jobs
                    WHERE status = 'pending'
                    ORDER BY created_at ASC
                    LIMIT 1
                    FOR UPDATE SKIP LOCKED
                    """
                )
                row = cur.fetchone()
                if row is None:
                    conn.rollback()
                    cur.execute("SELECT pg_advisory_unlock(%s)", (EXPANSION_LOCK_KEY,))
                    return False

                job = {
                    "id": row[0],
                    "structure_id": row[1],
                    "region_slug": row[2],
                    "center_h3": row[3],
                    "direction": row[4] or "Frontier",
                    "min_lat": row[5],
                    "min_lon": row[6],
                    "max_lat": row[7],
                    "max_lon": row[8],
                }
                cur.execute(
                    "UPDATE map_expansion_jobs SET status = 'running', error_message = NULL WHERE id = %s",
                    (job["id"],),
                )
                conn.commit()
            except Exception:
                conn.rollback()
                cur.execute("SELECT pg_advisory_unlock(%s)", (EXPANSION_LOCK_KEY,))
                raise

    # Process outside the initial tx while keeping a clean error-reporting path.
    assert job is not None
    base_region = REGIONS.get(job["region_slug"])
    sector_region = RegionConfig(
        id=job["region_slug"],
        name=base_region.name if base_region else job["region_slug"],
        min_lat=float(job["min_lat"]),
        max_lat=float(job["max_lat"]),
        min_lon=float(job["min_lon"]),
        max_lon=float(job["max_lon"]),
        h3_resolution=base_region.h3_resolution if base_region else 10,
        pbf_url=base_region.pbf_url if base_region else None,
    )

    clipped_pbf = Path("/app/cache") / f"expansion_{job['id']}.clipped.osm.pbf"
    try:
        if not pbf_file.exists():
            raise FileNotFoundError(f"OSM PBF source not found: {pbf_file}")

        extract_bbox_pbf(pbf_file, sector_region, clipped_pbf)
        terrain_features, poi_elements = load_pbf_features(clipped_pbf, sector_region)
        hexes, findings = generate_world_from_features(sector_region, terrain_features, poi_elements)
        new_hex_count = persist_world(
            database_url,
            sector_region,
            hexes,
            findings,
            prune_unclaimed_findings=False,
            expand_region_bounds=True,
        )
        graph_nodes, graph_edges = extract_public_path_graph_from_pbf(
            clipped_pbf,
            h3_resolution=sector_region.h3_resolution,
        )
        persist_public_path_graph(database_url, graph_nodes, graph_edges, replace_all=False)

        if tiles_dir is not None:
            generate_tiles_for_region(
                pbf_file=pbf_file,
                region=sector_region,
                out_dir=tiles_dir,
                min_zoom=11,
                max_zoom=17,
                workers=2,
                merge_places=True,
            )

        with psycopg.connect(database_url) as conn:
            recompute_frontier_flags(conn, job["region_slug"])
            with conn.cursor() as cur:
                award_expansion_era(cur, job["structure_id"], EXPANSION_ERA_REWARD)
                parent_h3 = h3.cell_to_parent(job["center_h3"], 7)
                payload = json.dumps(
                    {
                        "center_h3": job["center_h3"],
                        "direction": job["direction"],
                        "new_hex_count": new_hex_count,
                        "era_score_gained": EXPANSION_ERA_REWARD,
                    }
                )
                cur.execute(
                    """
                    INSERT INTO region_events (parent_h3, event_type, payload)
                    VALUES (%s, 'FrontierExpanded', %s::jsonb)
                    """,
                    (parent_h3, payload),
                )
                cur.execute(
                    """
                    UPDATE map_expansion_jobs
                    SET status = 'completed',
                        new_hex_count = %s,
                        completed_at = now()
                    WHERE id = %s
                    """,
                    (new_hex_count, job["id"]),
                )
            conn.commit()
        print(
            f"[expansion-worker] Completed job #{job['id']} ({job['direction']}) -> +{new_hex_count} hexes",
            flush=True,
        )
    except Exception as exc:
        err_msg = str(exc)[:2000]
        print(f"[expansion-worker] Job #{job['id']} failed: {err_msg}", file=sys.stderr, flush=True)
        with psycopg.connect(database_url) as conn:
            with conn.cursor() as cur:
                cur.execute(
                    """
                    UPDATE map_expansion_jobs
                    SET status = 'failed',
                        error_message = %s,
                        completed_at = now()
                    WHERE id = %s
                    """,
                    (err_msg, job["id"]),
                )
            conn.commit()
    finally:
        clipped_pbf.unlink(missing_ok=True)
        with psycopg.connect(database_url) as conn:
            with conn.cursor() as cur:
                cur.execute("SELECT pg_advisory_unlock(%s)", (EXPANSION_LOCK_KEY,))
            conn.commit()

    return True


def main() -> int:
    database_url = os.getenv("DATABASE_URL", "")
    if not database_url:
        print("DATABASE_URL is required", file=sys.stderr)
        return 1

    pbf_file = Path(os.getenv("PBF_FILE", "/app/cache/zuid-holland-latest.osm.pbf"))
    tiles_env = os.getenv("TILES_DIR", "/app/tiles").strip()
    tiles_dir = Path(tiles_env) if tiles_env else None
    poll_seconds = max(5, int(os.getenv("POLL_INTERVAL_SECONDS", str(DEFAULT_POLL_INTERVAL_SECONDS))))

    running = True

    def _stop(_signum: int, _frame: Any) -> None:
        nonlocal running
        running = False

    signal.signal(signal.SIGTERM, _stop)
    signal.signal(signal.SIGINT, _stop)

    print(
        f"[expansion-worker] Polling every {poll_seconds}s (pbf={pbf_file}, tiles_dir={tiles_dir})",
        flush=True,
    )
    while running:
        try:
            did_work = process_one_job(database_url, pbf_file, tiles_dir)
            if did_work:
                continue
        except Exception as exc:
            print(f"[expansion-worker] Poll error: {exc}", file=sys.stderr, flush=True)

        for _ in range(poll_seconds):
            if not running:
                break
            time.sleep(1)

    print("[expansion-worker] Shutting down cleanly.", flush=True)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
