ALTER TABLE players
    ADD COLUMN IF NOT EXISTS kin TEXT NULL;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'players_kin_check'
    ) THEN
        ALTER TABLE players
            ADD CONSTRAINT players_kin_check
            CHECK (kin IS NULL OR kin IN ('elf', 'dwarf', 'halfling', 'riverkin', 'arcankin', 'orc'));
    END IF;
END $$;
