-- Structure Lifecycle (Cancel, Demolish, Sale, Relocate) & Shared Home Hexes

-- 1. Structure sale & sole-funded tracking columns
ALTER TABLE structures
    ADD COLUMN IF NOT EXISTS is_for_sale BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS sale_price_coins INT NULL,
    ADD COLUMN IF NOT EXISTS sale_resources_json JSONB NULL,
    ADD COLUMN IF NOT EXISTS sole_funded BOOLEAN NOT NULL DEFAULT FALSE;

-- 2. Allow multiple players to share a Home Hut hex while keeping non-hut hexes unique
ALTER TABLE structures
    DROP CONSTRAINT IF EXISTS structures_h3_index_key;

CREATE UNIQUE INDEX IF NOT EXISTS idx_structures_unique_non_hut_h3
    ON structures (h3_index)
    WHERE kind <> 'hut';

CREATE INDEX IF NOT EXISTS idx_structures_h3_index
    ON structures (h3_index);

-- 3. Relocation fee & sale mode tuning in economy_config
ALTER TABLE economy_config
    ADD COLUMN IF NOT EXISTS structure_relocate_coins INT NOT NULL DEFAULT 15,
    ADD COLUMN IF NOT EXISTS structure_sale_mode TEXT NOT NULL DEFAULT 'resources'
        CHECK (structure_sale_mode IN ('resources', 'coins'));

-- 4. Idempotent backfill of sole_funded for existing structures
UPDATE structures st
SET sole_funded = TRUE
WHERE st.kind = 'hut'
   OR (
       SELECT COUNT(DISTINCT ss.player_id)
       FROM structure_shares ss
       WHERE ss.structure_id = st.id
         AND (ss.wood + ss.stone + ss.food) > 0
   ) = 1;
