-- Iteration 3: 4-tier Home Hut upgrades, spendable finding_claims relics, and Relic Display Slots

ALTER TABLE structures
    ADD COLUMN IF NOT EXISTS level INT NOT NULL DEFAULT 1;

ALTER TABLE players
    ADD COLUMN IF NOT EXISTS beacon_buff_expires_at TIMESTAMPTZ;

ALTER TABLE finding_claims
    ADD COLUMN IF NOT EXISTS id UUID NOT NULL DEFAULT gen_random_uuid(),
    ADD COLUMN IF NOT EXISTS consumed_for TEXT NULL,
    ADD COLUMN IF NOT EXISTS consumed_at TIMESTAMPTZ NULL;

CREATE UNIQUE INDEX IF NOT EXISTS idx_finding_claims_id ON finding_claims(id);

-- Backfill exclusive rare_relic claims recorded only on findings.claimed_by
INSERT INTO finding_claims (finding_id, player_id, claimed_at)
SELECT f.id, f.claimed_by, COALESCE(f.claimed_at, now())
FROM findings f
WHERE f.claim_mode = 'exclusive'
  AND f.claimed_by IS NOT NULL
ON CONFLICT (finding_id, player_id) DO NOTHING;

CREATE TABLE IF NOT EXISTS player_relic_slots (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    player_id UUID NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    slot_index INT NOT NULL CHECK (slot_index IN (1, 2)),
    finding_claim_id UUID NOT NULL REFERENCES finding_claims(id) ON DELETE CASCADE,
    relic_kind TEXT NOT NULL CHECK (relic_kind IN ('ancient_ruin', 'rare_relic')),
    relic_title TEXT NOT NULL,
    buff_type TEXT NOT NULL,
    buff_value DOUBLE PRECISION NOT NULL,
    slotted_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (player_id, slot_index),
    UNIQUE (finding_claim_id)
);

CREATE INDEX IF NOT EXISTS idx_player_relic_slots_player ON player_relic_slots(player_id);
