-- Coins, Supermarkets (market), Treasury & P2P Trade

-- 1. Player coin balance (default 100 starting coins)
ALTER TABLE players
    ADD COLUMN IF NOT EXISTS coins INT NOT NULL DEFAULT 100;

-- 2. Pending Steward tax coins accumulated on Market structures
ALTER TABLE structures
    ADD COLUMN IF NOT EXISTS tax_coins_pending INT NOT NULL DEFAULT 0;

-- 3. Commercial/supermarket flag on hexes for Market placement validation (k <= 2)
ALTER TABLE hexes
    ADD COLUMN IF NOT EXISTS is_commercial BOOLEAN NOT NULL DEFAULT FALSE;

CREATE INDEX IF NOT EXISTS idx_hexes_commercial
    ON hexes (is_commercial)
    WHERE is_commercial = TRUE;

-- 4. Single-row economy tuning configuration
CREATE TABLE IF NOT EXISTS economy_config (
    id SMALLINT PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    market_tax_pct NUMERIC(4,2) NOT NULL DEFAULT 0.10,
    market_charter_wood INT NOT NULL DEFAULT 50,
    market_charter_stone INT NOT NULL DEFAULT 40,
    market_charter_coins INT NOT NULL DEFAULT 50,
    expedition_coin_reward INT NOT NULL DEFAULT 5,
    rare_relic_coin_reward INT NOT NULL DEFAULT 15,
    caravan_coin_reward INT NOT NULL DEFAULT 10,
    npc_sell_rate INT NOT NULL DEFAULT 8,
    npc_buy_rate INT NOT NULL DEFAULT 15,
    npc_daily_till_cap INT NOT NULL DEFAULT 60,
    listing_ttl_hours INT NOT NULL DEFAULT 72
);

INSERT INTO economy_config (id)
VALUES (1)
ON CONFLICT (id) DO NOTHING;

-- 5. Append-only coin audit ledger (players.id is UUID in schema 001_init.sql)
CREATE TABLE IF NOT EXISTS coin_ledger (
    id BIGSERIAL PRIMARY KEY,
    player_id UUID NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    delta INT NOT NULL,
    source TEXT NOT NULL,
    ref_id TEXT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_coin_ledger_player_created
    ON coin_ledger (player_id, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_coin_ledger_source_created
    ON coin_ledger (source, created_at DESC);

-- Seed initial ledger rows idempotently for existing players
INSERT INTO coin_ledger (player_id, delta, source)
SELECT p.id, 100, 'seed'
FROM players p
WHERE NOT EXISTS (
    SELECT 1 FROM coin_ledger cl
    WHERE cl.player_id = p.id AND cl.source = 'seed'
);

-- 6. Daily soft-taper minting & NPC till tracker (UTC date)
CREATE TABLE IF NOT EXISTS daily_coin_mint (
    day DATE NOT NULL,
    player_id UUID NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    source TEXT NOT NULL,
    coins_minted INT NOT NULL DEFAULT 0,
    PRIMARY KEY (day, player_id, source)
);

-- 7. P2P Market escrow listings (structures.id & players.id are UUID)
CREATE TABLE IF NOT EXISTS market_listings (
    id BIGSERIAL PRIMARY KEY,
    structure_id UUID NOT NULL REFERENCES structures(id) ON DELETE CASCADE,
    seller_id UUID NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    resource TEXT NOT NULL CHECK (resource IN ('wood', 'stone', 'food')),
    qty INT NOT NULL CHECK (qty > 0),
    price_coins INT NOT NULL CHECK (price_coins > 0),
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'sold', 'cancelled', 'expired')),
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_market_listings_active
    ON market_listings (structure_id, created_at DESC)
    WHERE status = 'active';

CREATE INDEX IF NOT EXISTS idx_market_listings_expiry
    ON market_listings (expires_at)
    WHERE status = 'active';
