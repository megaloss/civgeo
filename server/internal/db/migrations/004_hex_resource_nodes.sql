ALTER TABLE hexes
    ADD COLUMN IF NOT EXISTS resource_node TEXT;

CREATE INDEX IF NOT EXISTS idx_hexes_resource_node
    ON hexes(resource_node)
    WHERE resource_node IS NOT NULL;
