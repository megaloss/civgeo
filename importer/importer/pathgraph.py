"""Contracted OSM walkable/cyclable road & path graph builder and Postgres persister."""

from __future__ import annotations

from collections import Counter
import json
import math
from pathlib import Path
from typing import Iterable

import h3
import osmium
import psycopg

from importer.hexgen import is_public_path_tags

NodeTuple = tuple[int, float, float]
GraphNodes = dict[int, tuple[float, float, str]]
GraphEdge = tuple[int, int, float, list[list[float]]]


def haversine_meters(lat1: float, lon1: float, lat2: float, lon2: float) -> float:
    earth_r = 6371000.0
    rad = math.pi / 180.0
    d_lat = (lat2 - lat1) * rad
    d_lon = (lon2 - lon1) * rad
    a = (
        math.sin(d_lat / 2.0) ** 2
        + math.cos(lat1 * rad) * math.cos(lat2 * rad) * math.sin(d_lon / 2.0) ** 2
    )
    return 2.0 * earth_r * math.atan2(math.sqrt(a), math.sqrt(max(0.0, 1.0 - a)))


def build_public_path_graph_from_ways(
    ways: Iterable[list[NodeTuple]],
    h3_resolution: int = 10,
    max_segment_m: float = 300.0,
    split_interval_m: float = 250.0,
) -> tuple[GraphNodes, list[GraphEdge]]:
    """Contract degree-2 chains across OSM ways into undirected intersection-to-intersection edges."""
    clean_ways: list[list[NodeTuple]] = []
    degree: Counter[int] = Counter()
    node_latlon: dict[int, tuple[float, float]] = {}

    for way in ways:
        dedup: list[NodeTuple] = []
        for nid, lat, lon in way:
            if dedup and dedup[-1][0] == nid:
                continue
            dedup.append((nid, lat, lon))
        if len(dedup) < 2:
            continue
        clean_ways.append(dedup)
        for nid, lat, lon in dedup:
            node_latlon[nid] = (lat, lon)
        for i in range(len(dedup) - 1):
            u = dedup[i][0]
            v = dedup[i + 1][0]
            degree[u] += 1
            degree[v] += 1

    junctions: set[int] = {nid for nid, deg in degree.items() if deg != 2}

    edge_map: dict[tuple[int, int], tuple[float, list[list[float]]]] = {}

    def record_chain(chain: list[NodeTuple], length_m: float) -> None:
        u = chain[0][0]
        v = chain[-1][0]
        if u == v or len(chain) < 2 or length_m <= 0.0:
            return
        coords = [[round(lat, 6), round(lon, 6)] for _, lat, lon in chain]
        if u < v:
            key = (u, v)
        else:
            key = (v, u)
            coords.reverse()
        prev = edge_map.get(key)
        if prev is None or length_m < prev[0]:
            edge_map[key] = (round(length_m, 2), coords)

    for way in clean_ways:
        # Ensure closed loops with only degree-2 nodes still split into two edges.
        local_splits: set[int] = set()
        if way[0][0] == way[-1][0] and not any(nid in junctions for nid, _, _ in way):
            local_splits.add(0)
            local_splits.add(len(way) // 2)
            junctions.add(way[0][0])
            junctions.add(way[len(way) // 2][0])

        # Also split very long unbranched roads so beacons can land along them.
        if len(way) > 2:
            running = 0.0
            for i in range(1, len(way) - 1):
                _, plat, plon = way[i - 1]
                nid, lat, lon = way[i]
                running += haversine_meters(plat, plon, lat, lon)
                if nid in junctions or i in local_splits:
                    running = 0.0
                elif running >= max_segment_m:
                    junctions.add(nid)
                    local_splits.add(i)
                    running = 0.0
                elif running >= split_interval_m and i + 1 < len(way) - 1:
                    _, nlat, nlon = way[i + 1]
                    if running + haversine_meters(lat, lon, nlat, nlon) >= max_segment_m:
                        junctions.add(nid)
                        local_splits.add(i)
                        running = 0.0

        start_idx = 0
        # Find first junction index inside the way (endpoints always qualify unless degenerate).
        if way[0][0] not in junctions:
            junctions.add(way[0][0])
        if way[-1][0] not in junctions:
            junctions.add(way[-1][0])

        chain: list[NodeTuple] = [way[0]]
        chain_len = 0.0
        for i in range(1, len(way)):
            _, plat, plon = way[i - 1]
            nid, lat, lon = way[i]
            chain_len += haversine_meters(plat, plon, lat, lon)
            chain.append((nid, lat, lon))
            if i == len(way) - 1 or nid in junctions or i in local_splits:
                record_chain(chain, chain_len)
                chain = [(nid, lat, lon)]
                chain_len = 0.0
        _ = start_idx

    used_node_ids: set[int] = set()
    edges: list[GraphEdge] = []
    for (u, v), (length_m, coords) in sorted(edge_map.items()):
        used_node_ids.add(u)
        used_node_ids.add(v)
        edges.append((u, v, length_m, coords))

    nodes: GraphNodes = {}
    for nid in sorted(used_node_ids):
        lat, lon = node_latlon[nid]
        cell = h3.latlng_to_cell(lat, lon, h3_resolution)
        nodes[nid] = (round(lat, 6), round(lon, 6), cell)

    return nodes, edges


def extract_public_path_graph_from_pbf(
    pbf_path: Path,
    h3_resolution: int = 10,
) -> tuple[GraphNodes, list[GraphEdge]]:
    """Stream publicly accessible walkable/cyclable OSM ways from a clipped .osm.pbf into a path graph."""
    ways: list[list[NodeTuple]] = []
    processor = osmium.FileProcessor(str(pbf_path)).with_locations()
    for obj in processor:
        if not obj.is_way():
            continue
        tags = {t.k: t.v for t in obj.tags}
        if not tags or not is_public_path_tags(tags):
            continue
        pts: list[NodeTuple] = []
        for node in obj.nodes:
            if not node.location.valid():
                continue
            pts.append((int(node.ref), float(node.location.lat), float(node.location.lon)))
        if len(pts) >= 2:
            ways.append(pts)
    return build_public_path_graph_from_ways(ways, h3_resolution=h3_resolution)


def persist_public_path_graph(
    database_url: str,
    nodes: GraphNodes,
    edges: list[GraphEdge],
    replace_all: bool = False,
) -> None:
    """Persist public_path_nodes and public_path_edges atomically into PostgreSQL."""
    with psycopg.connect(database_url) as conn:
        with conn.cursor() as cur:
            if replace_all:
                cur.execute("DELETE FROM public_path_edges")
                cur.execute("DELETE FROM public_path_nodes")
            if nodes:
                cur.executemany(
                    """
                    INSERT INTO public_path_nodes (osm_node_id, lat, lon, h3_index)
                    VALUES (%s, %s, %s, %s)
                    ON CONFLICT (osm_node_id) DO UPDATE SET
                        lat = EXCLUDED.lat,
                        lon = EXCLUDED.lon,
                        h3_index = EXCLUDED.h3_index
                    """,
                    [(nid, lat, lon, cell) for nid, (lat, lon, cell) in nodes.items()],
                )
            if edges:
                cur.executemany(
                    """
                    INSERT INTO public_path_edges (from_node_id, to_node_id, length_m, coords)
                    VALUES (%s, %s, %s, %s::jsonb)
                    ON CONFLICT (from_node_id, to_node_id) DO UPDATE SET
                        length_m = EXCLUDED.length_m,
                        coords = EXCLUDED.coords
                    """,
                    [(u, v, length_m, json.dumps(coords)) for u, v, length_m, coords in edges],
                )
        conn.commit()
