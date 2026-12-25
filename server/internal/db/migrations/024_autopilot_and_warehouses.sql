-- Iteration v0.21.0: Pocket Autopilot and Per-Player Warehouses

ALTER TABLE players
    ADD COLUMN IF NOT EXISTS autopilot_enabled BOOLEAN NOT NULL DEFAULT FALSE;

CREATE TABLE IF NOT EXISTS warehouse_lockers (
    structure_id UUID NOT NULL REFERENCES structures(id) ON DELETE CASCADE,
    player_id UUID NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    stored_resources JSONB NOT NULL DEFAULT '{"food":0,"wood":0,"stone":0,"science":0}'::jsonb,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (structure_id, player_id)
);

CREATE INDEX IF NOT EXISTS idx_warehouse_lockers_player
    ON warehouse_lockers (player_id);
