-- Iteration 10: Civilization Tech Tree (Eras I-VII) and repeatable endgame sinks.

CREATE TABLE IF NOT EXISTS player_techs (
    player_id   UUID NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    tech_id     TEXT NOT NULL,
    unlocked_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (player_id, tech_id)
);

CREATE INDEX IF NOT EXISTS idx_player_techs_player ON player_techs (player_id);

ALTER TABLE players
    ADD COLUMN IF NOT EXISTS golden_age_expires_at TIMESTAMPTZ NULL,
    ADD COLUMN IF NOT EXISTS future_tech_rank INT NOT NULL DEFAULT 0;

ALTER TABLE player_era_rewards
    DROP CONSTRAINT IF EXISTS player_era_rewards_era_check;
ALTER TABLE player_era_rewards
    ADD CONSTRAINT player_era_rewards_era_check CHECK (era BETWEEN 2 AND 7);
