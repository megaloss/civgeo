-- Iteration 9 (Phase 3): 3-Beacon Expedition Trails & PvE Polder Storms.
-- Strictly additive & idempotent; never modifies or drops existing player/world data.

CREATE TABLE IF NOT EXISTS expedition_trails (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    player_id UUID NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    status TEXT NOT NULL DEFAULT 'active',
    waypoints JSONB NOT NULL,
    current_step INT NOT NULL DEFAULT 0,
    started_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL,
    completed_at TIMESTAMPTZ NULL,
    reward_coins INT NOT NULL DEFAULT 20,
    reward_science INT NOT NULL DEFAULT 12,
    reward_era INT NOT NULL DEFAULT 20
);
CREATE INDEX IF NOT EXISTS idx_expedition_trails_player_status ON expedition_trails(player_id, status);

CREATE TABLE IF NOT EXISTS polder_storms (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    faction_id UUID NOT NULL REFERENCES factions(id) ON DELETE CASCADE,
    structure_id UUID NOT NULL REFERENCES structures(id) ON DELETE CASCADE,
    h3_index TEXT NOT NULL,
    title TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'active',
    reward_coins INT NOT NULL DEFAULT 20,
    reward_era INT NOT NULL DEFAULT 15,
    steward_bonus_food INT NOT NULL DEFAULT 15,
    started_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL,
    resolved_by UUID NULL REFERENCES players(id) ON DELETE SET NULL,
    resolved_at TIMESTAMPTZ NULL
);
CREATE INDEX IF NOT EXISTS idx_polder_storms_faction_status ON polder_storms(faction_id, status, expires_at);
