-- Bind JWTs to server-side session state. Existing pre-epoch tokens have an
-- implicit epoch of zero, so existing accounts start at one and are revoked once.
ALTER TABLE players ADD COLUMN IF NOT EXISTS auth_epoch BIGINT;
UPDATE players SET auth_epoch = 1 WHERE auth_epoch IS NULL;
ALTER TABLE players ALTER COLUMN auth_epoch SET DEFAULT 0;
ALTER TABLE players ALTER COLUMN auth_epoch SET NOT NULL;
