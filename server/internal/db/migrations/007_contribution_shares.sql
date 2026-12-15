CREATE TABLE IF NOT EXISTS structure_shares (
    structure_id UUID NOT NULL REFERENCES structures(id) ON DELETE CASCADE,
    player_id UUID NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    wood INT NOT NULL DEFAULT 0,
    stone INT NOT NULL DEFAULT 0,
    food INT NOT NULL DEFAULT 0,
    granary_food_fed INT NOT NULL DEFAULT 0,
    last_lapsed_decay_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (structure_id, player_id)
);

CREATE INDEX IF NOT EXISTS idx_structure_shares_player_id ON structure_shares(player_id);

ALTER TABLE factions
    ADD COLUMN IF NOT EXISTS last_inactivity_sweep_at TIMESTAMPTZ;

-- Non-destructive backfill from existing structure_contributions audit rows.
INSERT INTO structure_shares (structure_id, player_id, wood, stone, food, granary_food_fed, updated_at)
SELECT
    sc.structure_id,
    sc.player_id,
    COALESCE(SUM((sc.resources->>'wood')::int), 0),
    COALESCE(SUM((sc.resources->>'stone')::int), 0),
    COALESCE(SUM((sc.resources->>'food')::int), 0),
    0,
    MAX(sc.created_at)
FROM structure_contributions sc
JOIN structures st ON st.id = sc.structure_id
GROUP BY sc.structure_id, sc.player_id
ON CONFLICT (structure_id, player_id) DO NOTHING;
