ALTER TABLE hex_discoveries
    ADD COLUMN IF NOT EXISTS last_visited_at TIMESTAMPTZ NOT NULL DEFAULT now();

UPDATE hex_discoveries
SET last_visited_at = discovered_at
WHERE last_visited_at IS NULL;
