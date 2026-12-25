import hashlib
import json

import psycopg

from importer.config import RegionConfig
from importer.hexgen import FindingRecord, HexRecord


RELIC_SPRITE_KEYS: tuple[str, ...] = (
    "relic_amber_pendant_necklace",
    "relic_ancient_hourglass",
    "relic_bronze_bell",
    "relic_bronze_skeleton_key",
    "relic_bronze_spyglass",
    "relic_canal_compass",
    "relic_cartographers_astrolabe",
    "relic_carved_oak_shield",
    "relic_copper_kettle",
    "relic_cyan_crystal_prism",
    "relic_delft_blue_vase",
    "relic_emerald_signet_ring",
    "relic_golden_compass",
    "relic_golden_river_chalice",
    "relic_golden_sickle",
    "relic_golden_tulip",
    "relic_iron_gauntlet",
    "relic_leather_grimoire",
    "relic_monk_rosary",
    "relic_mossy_stone_sundial",
    "relic_obsidian_arrowhead",
    "relic_pewter_tankard",
    "relic_polder_plowshare",
    "relic_polder_windmill_crest",
    "relic_quill_and_inkwell",
    "relic_scholars_ancient_scroll",
    "relic_scout_cloak",
    "relic_silver_wayfarer_lantern",
    "relic_viking_horn",
    "relic_wind_vane",
    "relic_winged_boots",
)


def assign_finding_sprite_key(
    kind: str,
    osm_id: str | None,
    h3_index: str,
    title: str,
) -> str | None:
    """Deterministically assign one of 31 collectible relic sprites for ruins and rare relics."""
    if kind not in ("ancient_ruin", "rare_relic"):
        return None
    seed = osm_id.strip() if osm_id and osm_id.strip() else f"{h3_index}:{title}"
    digest_hex = hashlib.md5(seed.encode("utf-8")).hexdigest()[:7]
    return RELIC_SPRITE_KEYS[int(digest_hex, 16) % len(RELIC_SPRITE_KEYS)]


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
                            is_commercial, has_public_path, center_lat, center_lon, geom
                        )
                        VALUES (
                            %s, %s, %s, %s, %s::jsonb, %s,
                            %s, %s, %s, %s, ST_GeomFromText(%s, 4326)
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
                            h.is_commercial,
                            h.has_public_path,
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
                        is_commercial, has_public_path, center_lat, center_lon, geom
                    )
                    VALUES (
                        %s, %s, %s, %s, %s::jsonb, %s,
                        %s, %s, %s, %s, ST_GeomFromText(%s, 4326)
                    )
                    ON CONFLICT (h3_index) DO UPDATE SET
                        parent_h3 = EXCLUDED.parent_h3,
                        region_id = EXCLUDED.region_id,
                        terrain_type = EXCLUDED.terrain_type,
                        base_yields = EXCLUDED.base_yields,
                        resource_node = EXCLUDED.resource_node,
                        is_commercial = EXCLUDED.is_commercial,
                        has_public_path = EXCLUDED.has_public_path,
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
                            h.is_commercial,
                            h.has_public_path,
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
                    h3_index, kind, claim_mode, title, osm_id, sprite_key, reward, lat, lon
                )
                VALUES (%s, %s, %s, %s, %s, %s, %s::jsonb, %s, %s)
                ON CONFLICT (osm_id) WHERE osm_id IS NOT NULL DO NOTHING
                """
                if expand_region_bounds
                else """
                INSERT INTO findings (
                    h3_index, kind, claim_mode, title, osm_id, sprite_key, reward, lat, lon
                )
                VALUES (%s, %s, %s, %s, %s, %s, %s::jsonb, %s, %s)
                ON CONFLICT (osm_id) WHERE osm_id IS NOT NULL DO UPDATE SET
                    h3_index = EXCLUDED.h3_index,
                    kind = EXCLUDED.kind,
                    claim_mode = EXCLUDED.claim_mode,
                    title = EXCLUDED.title,
                    sprite_key = COALESCE(findings.sprite_key, EXCLUDED.sprite_key),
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
                        assign_finding_sprite_key(f.kind, f.osm_id, f.h3_index, f.title),
                        json.dumps(f.reward),
                        f.lat,
                        f.lon,
                    )
                    for f in findings
                ],
            )
        conn.commit()
    return inserted_hexes
