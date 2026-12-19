import json

import psycopg

from importer.config import RegionConfig
from importer.hexgen import FindingRecord, HexRecord


def persist_world(
    database_url: str,
    region: RegionConfig,
    hexes: list[HexRecord],
    findings: list[FindingRecord],
    prune_unclaimed_findings: bool = False,
    expand_region_bounds: bool = False,
) -> int:
    """Idempotently upsert region, H3 hexes, and findings into PostgreSQL. Returns newly inserted hex count."""
    inserted_hexes = 0
    with psycopg.connect(database_url) as conn:
        with conn.cursor() as cur:
            if expand_region_bounds:
                cur.execute(
                    """
                    INSERT INTO regions (id, name, min_lat, max_lat, min_lon, max_lon, h3_resolution)
                    VALUES (%s, %s, %s, %s, %s, %s, %s)
                    ON CONFLICT (id) DO UPDATE SET
                        min_lat = LEAST(regions.min_lat, EXCLUDED.min_lat),
                        max_lat = GREATEST(regions.max_lat, EXCLUDED.max_lat),
                        min_lon = LEAST(regions.min_lon, EXCLUDED.min_lon),
                        max_lon = GREATEST(regions.max_lon, EXCLUDED.max_lon)
                    """,
                    (
                        region.id,
                        region.name,
                        region.min_lat,
                        region.max_lat,
                        region.min_lon,
                        region.max_lon,
                        region.h3_resolution,
                    ),
                )
            else:
                cur.execute(
                    """
                    INSERT INTO regions (id, name, min_lat, max_lat, min_lon, max_lon, h3_resolution)
                    VALUES (%s, %s, %s, %s, %s, %s, %s)
                    ON CONFLICT (id) DO UPDATE SET
                        name = EXCLUDED.name,
                        min_lat = EXCLUDED.min_lat,
                        max_lat = EXCLUDED.max_lat,
                        min_lon = EXCLUDED.min_lon,
                        max_lon = EXCLUDED.max_lon,
                        h3_resolution = EXCLUDED.h3_resolution
                    """,
                    (
                        region.id,
                        region.name,
                        region.min_lat,
                        region.max_lat,
                        region.min_lon,
                        region.max_lon,
                        region.h3_resolution,
                    ),
                )

            if expand_region_bounds:
                for h in hexes:
                    cur.execute(
                        """
                        INSERT INTO hexes (
                            h3_index, parent_h3, region_id, terrain_type, base_yields, resource_node,
                            center_lat, center_lon, geom
                        )
                        VALUES (
                            %s, %s, %s, %s, %s::jsonb, %s,
                            %s, %s, ST_GeomFromText(%s, 4326)
                        )
                        ON CONFLICT (h3_index) DO NOTHING
                        """,
                        (
                            h.h3_index,
                            h.parent_h3,
                            h.region_id,
                            h.terrain_type,
                            json.dumps(h.base_yields),
                            h.resource_node,
                            h.center_lat,
                            h.center_lon,
                            h.wkt_polygon,
                        ),
                    )
                    if cur.rowcount > 0:
                        inserted_hexes += 1
            else:
                cur.executemany(
                    """
                    INSERT INTO hexes (
                        h3_index, parent_h3, region_id, terrain_type, base_yields, resource_node,
                        center_lat, center_lon, geom
                    )
                    VALUES (
                        %s, %s, %s, %s, %s::jsonb, %s,
                        %s, %s, ST_GeomFromText(%s, 4326)
                    )
                    ON CONFLICT (h3_index) DO UPDATE SET
                        parent_h3 = EXCLUDED.parent_h3,
                        region_id = EXCLUDED.region_id,
                        terrain_type = EXCLUDED.terrain_type,
                        base_yields = EXCLUDED.base_yields,
                        resource_node = EXCLUDED.resource_node,
                        center_lat = EXCLUDED.center_lat,
                        center_lon = EXCLUDED.center_lon,
                        geom = EXCLUDED.geom
                    """,
                    [
                        (
                            h.h3_index,
                            h.parent_h3,
                            h.region_id,
                            h.terrain_type,
                            json.dumps(h.base_yields),
                            h.resource_node,
                            h.center_lat,
                            h.center_lon,
                            h.wkt_polygon,
                        )
                        for h in hexes
                    ],
                )
                inserted_hexes = len(hexes)

            if prune_unclaimed_findings and not expand_region_bounds:
                imported_osm_ids = [f.osm_id for f in findings if f.osm_id]
                cur.execute(
                    """
                    DELETE FROM findings f
                    USING hexes h
                    WHERE f.h3_index = h.h3_index
                      AND h.region_id = %s
                      AND f.claimed_by IS NULL
                      AND NOT EXISTS (
                          SELECT 1 FROM finding_claims fc WHERE fc.finding_id = f.id
                      )
                      AND (f.osm_id IS NULL OR NOT (f.osm_id = ANY(%s)))
                    """,
                    (region.id, imported_osm_ids),
                )

            finding_sql = (
                """
                INSERT INTO findings (
                    h3_index, kind, claim_mode, title, osm_id, reward, lat, lon
                )
                VALUES (%s, %s, %s, %s, %s, %s::jsonb, %s, %s)
                ON CONFLICT (osm_id) WHERE osm_id IS NOT NULL DO NOTHING
                """
                if expand_region_bounds
                else """
                INSERT INTO findings (
                    h3_index, kind, claim_mode, title, osm_id, reward, lat, lon
                )
                VALUES (%s, %s, %s, %s, %s, %s::jsonb, %s, %s)
                ON CONFLICT (osm_id) WHERE osm_id IS NOT NULL DO UPDATE SET
                    h3_index = EXCLUDED.h3_index,
                    kind = EXCLUDED.kind,
                    claim_mode = EXCLUDED.claim_mode,
                    title = EXCLUDED.title,
                    reward = EXCLUDED.reward,
                    lat = EXCLUDED.lat,
                    lon = EXCLUDED.lon
                """
            )
            cur.executemany(
                finding_sql,
                [
                    (
                        f.h3_index,
                        f.kind,
                        f.claim_mode,
                        f.title,
                        f.osm_id,
                        json.dumps(f.reward),
                        f.lat,
                        f.lon,
                    )
                    for f in findings
                ],
            )
        conn.commit()
    return inserted_hexes
