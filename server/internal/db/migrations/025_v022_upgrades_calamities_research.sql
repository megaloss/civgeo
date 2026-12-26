-- v0.22.0: Two-step scaffolding upgrades, pure walk-to-research techs, and fairy-tale calamities

-- 1. Allow 'upgrading' status on structures & track upgrade scaffolding progress
ALTER TABLE structures DROP CONSTRAINT IF EXISTS structures_status_check;
ALTER TABLE structures ADD CONSTRAINT structures_status_check
    CHECK (status IN ('under_construction', 'active', 'upgrading'));

ALTER TABLE structures
    ADD COLUMN IF NOT EXISTS upgrade_target_level INT NULL,
    ADD COLUMN IF NOT EXISTS upgrade_cost JSONB NULL,
    ADD COLUMN IF NOT EXISTS upgrade_progress JSONB NULL,
    ADD COLUMN IF NOT EXISTS upgrade_coin_cost INT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS upgrade_coin_progress INT NOT NULL DEFAULT 0;

CREATE TABLE IF NOT EXISTS structure_upgrade_contributions (
    id BIGSERIAL PRIMARY KEY,
    structure_id UUID NOT NULL REFERENCES structures(id) ON DELETE CASCADE,
    player_id UUID NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    resources JSONB NOT NULL DEFAULT '{"food":0,"wood":0,"stone":0,"science":0}'::jsonb,
    coins INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_struct_upg_contrib_struct
    ON structure_upgrade_contributions (structure_id);

-- 2. Pure walk-to-research active project + saved progress per tech
CREATE TABLE IF NOT EXISTS player_tech_research (
    player_id UUID NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    tech_id TEXT NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT FALSE,
    required_meters DOUBLE PRECISION NOT NULL,
    walked_meters DOUBLE PRECISION NOT NULL DEFAULT 0,
    paid_science INT NOT NULL DEFAULT 0,
    paid_coins INT NOT NULL DEFAULT 0,
    paid_food INT NOT NULL DEFAULT 0,
    started_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (player_id, tech_id)
);
CREATE INDEX IF NOT EXISTS idx_player_tech_research_active
    ON player_tech_research (player_id) WHERE is_active = TRUE;

-- 3. Fairy-tale Structure Calamities (extends polder_storms cleanly)
ALTER TABLE polder_storms
    ADD COLUMN IF NOT EXISTS calamity_kind TEXT NOT NULL DEFAULT 'polder_storm';
