-- Iteration v0.23.0: Daily 06:00 CET (fixed UTC+1 / 05:00 UTC) Relic Slot Expiration
ALTER TABLE player_relic_slots
    ADD COLUMN IF NOT EXISTS expires_at TIMESTAMPTZ;

UPDATE player_relic_slots
SET expires_at = CASE
    WHEN (now() AT TIME ZONE 'UTC')::time < time '05:00:00'
        THEN (date_trunc('day', now() AT TIME ZONE 'UTC') + interval '5 hours') AT TIME ZONE 'UTC'
    ELSE (date_trunc('day', now() AT TIME ZONE 'UTC') + interval '29 hours') AT TIME ZONE 'UTC'
END
WHERE expires_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_player_relic_slots_expires_at
    ON player_relic_slots (expires_at);
