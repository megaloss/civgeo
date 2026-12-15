ALTER TABLE structures
    ADD COLUMN IF NOT EXISTS build_radius INT NOT NULL DEFAULT 0;

UPDATE structures
SET build_radius = CASE kind
    WHEN 'hut' THEN 8
    WHEN 'watchtower' THEN 12
    WHEN 'outpost' THEN 18
    WHEN 'monument' THEN 25
    ELSE 0
END
WHERE build_radius = 0;

ALTER TABLE players
    ADD COLUMN IF NOT EXISTS home_structure_id UUID REFERENCES structures(id) ON DELETE SET NULL;

CREATE UNIQUE INDEX IF NOT EXISTS idx_structures_one_hut_per_builder
    ON structures(builder_id)
    WHERE kind = 'hut';

-- Non-destructive migration for existing live players:
-- grant a completed Home Hut on their current hex or nearest unoccupied non-water hex.
DO $$
DECLARE
    rec RECORD;
    ref_h3 TEXT;
    target_h3 TEXT;
    new_hut_id UUID;
BEGIN
    FOR rec IN
        SELECT p.id, p.faction_id, p.last_h3
        FROM players p
        WHERE p.home_structure_id IS NULL
          AND (
              p.last_h3 IS NOT NULL
              OR EXISTS (SELECT 1 FROM structures s WHERE s.builder_id = p.id)
          )
    LOOP
        ref_h3 := COALESCE(
            rec.last_h3,
            (SELECT s.h3_index FROM structures s WHERE s.builder_id = rec.id ORDER BY s.created_at ASC LIMIT 1)
        );

        target_h3 := NULL;
        IF ref_h3 IS NOT NULL THEN
            SELECT h.h3_index
            INTO target_h3
            FROM hexes h
            CROSS JOIN (SELECT geom FROM hexes WHERE h3_index = ref_h3) ref
            LEFT JOIN structures s ON s.h3_index = h.h3_index
            WHERE s.id IS NULL
              AND h.terrain_type <> 'water'
            ORDER BY (h.h3_index = ref_h3) DESC, ST_Distance(h.geom::geography, ref.geom::geography) ASC
            LIMIT 1;
        END IF;

        IF target_h3 IS NOT NULL THEN
            INSERT INTO structures (
                h3_index, faction_id, builder_id, kind, status,
                cost, progress, vision_radius, build_radius, completed_at
            )
            VALUES (
                target_h3,
                rec.faction_id,
                rec.id,
                'hut',
                'active',
                '{"food":0,"wood":15,"stone":5,"science":0}'::jsonb,
                '{"food":0,"wood":15,"stone":5,"science":0}'::jsonb,
                5,
                8,
                now()
            )
            RETURNING id INTO new_hut_id;

            INSERT INTO structure_contributions (structure_id, player_id, resources)
            VALUES (new_hut_id, rec.id, '{"food":0,"wood":15,"stone":5,"science":0}'::jsonb);

            UPDATE players
            SET home_structure_id = new_hut_id
            WHERE id = rec.id;
        END IF;
    END LOOP;
END $$;
