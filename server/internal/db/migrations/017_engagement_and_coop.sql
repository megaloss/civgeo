-- Iteration 8: Timed Wandering Spawns, Daily Contracts, Walk Streaks & Weekly Faction Projects.
-- Strictly additive & idempotent; never modifies or drops existing player/world data.

ALTER TABLE players ADD COLUMN IF NOT EXISTS streak_days INT NOT NULL DEFAULT 0;
ALTER TABLE players ADD COLUMN IF NOT EXISTS streak_last_active_day DATE NULL;
ALTER TABLE players ADD COLUMN IF NOT EXISTS streak_grace_used_week TEXT NULL;

CREATE TABLE IF NOT EXISTS wandering_spawns (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    h3_index TEXT NOT NULL REFERENCES hexes(h3_index) ON DELETE CASCADE,
    kind TEXT NOT NULL,
    title TEXT NOT NULL,
    reward_resources JSONB NOT NULL,
    reward_coins INT NOT NULL DEFAULT 0,
    reward_era INT NOT NULL DEFAULT 0,
    spawned_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_wandering_spawns_expires_at ON wandering_spawns(expires_at);

CREATE TABLE IF NOT EXISTS wandering_spawn_claims (
    spawn_id UUID NOT NULL REFERENCES wandering_spawns(id) ON DELETE CASCADE,
    player_id UUID NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    claimed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (spawn_id, player_id)
);

CREATE TABLE IF NOT EXISTS daily_contracts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    player_id UUID NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    contract_day DATE NOT NULL,
    slot INT NOT NULL CHECK (slot IN (1, 2, 3)),
    kind TEXT NOT NULL,
    title TEXT NOT NULL,
    target INT NOT NULL,
    progress INT NOT NULL DEFAULT 0,
    reward_resources JSONB NOT NULL,
    reward_coins INT NOT NULL DEFAULT 0,
    reward_era INT NOT NULL DEFAULT 0,
    claimed_at TIMESTAMPTZ NULL,
    UNIQUE (player_id, contract_day, slot)
);
CREATE INDEX IF NOT EXISTS idx_daily_contracts_player_day ON daily_contracts(player_id, contract_day);

CREATE TABLE IF NOT EXISTS faction_weekly_projects (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    faction_id UUID NOT NULL REFERENCES factions(id) ON DELETE CASCADE,
    week_key TEXT NOT NULL,
    title TEXT NOT NULL,
    description TEXT NOT NULL,
    target_wood INT NOT NULL,
    target_stone INT NOT NULL,
    target_food INT NOT NULL,
    target_walk_m INT NOT NULL,
    progress_wood INT NOT NULL DEFAULT 0,
    progress_stone INT NOT NULL DEFAULT 0,
    progress_food INT NOT NULL DEFAULT 0,
    progress_walk_m INT NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'active',
    completed_at TIMESTAMPTZ NULL,
    buff_expires_at TIMESTAMPTZ NULL,
    UNIQUE (faction_id, week_key)
);

CREATE TABLE IF NOT EXISTS faction_weekly_contributions (
    project_id UUID NOT NULL REFERENCES faction_weekly_projects(id) ON DELETE CASCADE,
    player_id UUID NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    wood INT NOT NULL DEFAULT 0,
    stone INT NOT NULL DEFAULT 0,
    food INT NOT NULL DEFAULT 0,
    walk_m INT NOT NULL DEFAULT 0,
    reward_claimed BOOLEAN NOT NULL DEFAULT FALSE,
    PRIMARY KEY (project_id, player_id)
);
