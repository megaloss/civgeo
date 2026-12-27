-- Track scheduled daily fishing spot and weekly natural resource node rotations (fixed 05:00 CET).
ALTER TABLE economy_config
    ADD COLUMN IF NOT EXISTS last_fish_rotation_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS last_node_rotation_at TIMESTAMPTZ;
