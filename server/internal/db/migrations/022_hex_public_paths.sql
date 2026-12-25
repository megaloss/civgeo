-- v0.18.0: Public-path classification for safe curved expedition loops and wandering spawns.
-- Strictly additive & idempotent; never modifies or drops existing player/world data.

ALTER TABLE hexes
    ADD COLUMN IF NOT EXISTS has_public_path BOOLEAN NOT NULL DEFAULT FALSE;

CREATE INDEX IF NOT EXISTS idx_hexes_public_path
    ON hexes (has_public_path)
    WHERE has_public_path = TRUE;

ALTER TABLE expedition_trails
    ADD COLUMN IF NOT EXISTS route_points JSONB NOT NULL DEFAULT '[]'::jsonb;
