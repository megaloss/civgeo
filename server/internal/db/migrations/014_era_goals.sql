-- Permanent one-time Era reward claims. Account Reset deliberately keeps these rows.
-- The primary key is also the concurrency guard against duplicate reward grants.
CREATE TABLE IF NOT EXISTS player_era_rewards (
    player_id UUID NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    era INT NOT NULL CHECK (era IN (2, 3)),
    reward JSONB NOT NULL,
    claimed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (player_id, era)
);
