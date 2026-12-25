-- v0.18.3: Real OSM walkable/cyclable road & path graph for accurate Expedition Trail routing.
-- Strictly additive & idempotent; never modifies or drops existing player/world data.

CREATE TABLE IF NOT EXISTS public_path_nodes (
    osm_node_id BIGINT PRIMARY KEY,
    lat DOUBLE PRECISION NOT NULL,
    lon DOUBLE PRECISION NOT NULL,
    h3_index TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_public_path_nodes_lat_lon
    ON public_path_nodes (lat, lon);

CREATE TABLE IF NOT EXISTS public_path_edges (
    id BIGSERIAL PRIMARY KEY,
    from_node_id BIGINT NOT NULL REFERENCES public_path_nodes(osm_node_id) ON DELETE CASCADE,
    to_node_id BIGINT NOT NULL REFERENCES public_path_nodes(osm_node_id) ON DELETE CASCADE,
    length_m DOUBLE PRECISION NOT NULL,
    coords JSONB NOT NULL,
    UNIQUE (from_node_id, to_node_id)
);

CREATE INDEX IF NOT EXISTS idx_public_path_edges_from
    ON public_path_edges (from_node_id);

CREATE INDEX IF NOT EXISTS idx_public_path_edges_to
    ON public_path_edges (to_node_id);
