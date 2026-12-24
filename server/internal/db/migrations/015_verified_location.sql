-- Raw reports are tracked separately from movement-verified gameplay location.
-- Legacy last_* coordinates came from unvalidated client reports. Preserve them
-- only as the next movement-validation baseline; do not inherit gameplay trust.
ALTER TABLE players ADD COLUMN IF NOT EXISTS last_reported_h3 TEXT;
ALTER TABLE players ADD COLUMN IF NOT EXISTS last_reported_lat DOUBLE PRECISION;
ALTER TABLE players ADD COLUMN IF NOT EXISTS last_reported_lon DOUBLE PRECISION;
ALTER TABLE players ADD COLUMN IF NOT EXISTS last_reported_at TIMESTAMPTZ;
ALTER TABLE players ADD COLUMN IF NOT EXISTS verified_location_at TIMESTAMPTZ;
ALTER TABLE players ADD COLUMN IF NOT EXISTS location_revalidation_required BOOLEAN NOT NULL DEFAULT FALSE;

UPDATE players
SET last_reported_h3 = last_h3,
    last_reported_lat = last_lat,
    last_reported_lon = last_lon,
    last_reported_at = last_location_at,
    -- Legacy activity time remains on last_location_at for the unchanged 72h/30d
    -- away rules. It is not proof of a verified position or nearby presence.
    verified_location_at = NULL,
    location_revalidation_required = FALSE,
    last_h3 = NULL,
    last_lat = NULL,
    last_lon = NULL
WHERE last_reported_h3 IS NULL
  AND last_reported_lat IS NULL
  AND last_reported_lon IS NULL
  AND last_reported_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_players_verified_location_at ON players(verified_location_at);
