-- Iteration 4: Frontier edge flags and background OSM map expansion queue

ALTER TABLE hexes
    ADD COLUMN IF NOT EXISTS is_frontier BOOLEAN NOT NULL DEFAULT FALSE;

CREATE INDEX IF NOT EXISTS idx_hexes_frontier
    ON hexes (is_frontier)
    WHERE is_frontier = TRUE;

CREATE TABLE IF NOT EXISTS map_expansion_jobs (
    id BIGSERIAL PRIMARY KEY,
    triggered_by_structure_id UUID NULL REFERENCES structures(id) ON DELETE SET NULL,
    region_slug TEXT NOT NULL DEFAULT 'pijnacker-delft',
    center_h3 TEXT NOT NULL,
    direction TEXT NOT NULL DEFAULT '',
    bbox_min_lat DOUBLE PRECISION NOT NULL,
    bbox_min_lon DOUBLE PRECISION NOT NULL,
    bbox_max_lat DOUBLE PRECISION NOT NULL,
    bbox_max_lon DOUBLE PRECISION NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'running', 'completed', 'failed')),
    new_hex_count INT NOT NULL DEFAULT 0,
    error_message TEXT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    completed_at TIMESTAMPTZ NULL
);

CREATE INDEX IF NOT EXISTS idx_map_expansion_jobs_pending
    ON map_expansion_jobs (status, created_at)
    WHERE status = 'pending';
