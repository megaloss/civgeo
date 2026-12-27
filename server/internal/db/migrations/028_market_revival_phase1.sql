-- Market Revival Phase 1: personal timed Market Boosts, per-Market daily special claims,
-- and faction-wide Wanted Buy Orders with Coin escrow.

CREATE TABLE IF NOT EXISTS player_market_boosts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    player_id UUID NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    boost_kind TEXT NOT NULL,
    title TEXT NOT NULL,
    market_id UUID REFERENCES structures(id) ON DELETE SET NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_player_market_boosts_active ON player_market_boosts(player_id, expires_at DESC);
CREATE INDEX IF NOT EXISTS idx_player_market_boosts_daily ON player_market_boosts(player_id, created_at DESC);

CREATE TABLE IF NOT EXISTS market_daily_claims (
    player_id UUID NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    market_id UUID NOT NULL REFERENCES structures(id) ON DELETE CASCADE,
    day_key TEXT NOT NULL,
    offer_id TEXT NOT NULL,
    claimed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (player_id, market_id, day_key, offer_id)
);

CREATE TABLE IF NOT EXISTS market_buy_orders (
    id BIGSERIAL PRIMARY KEY,
    structure_id UUID NOT NULL REFERENCES structures(id) ON DELETE CASCADE,
    faction_id UUID NOT NULL REFERENCES factions(id) ON DELETE CASCADE,
    buyer_id UUID NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    resource TEXT NOT NULL CHECK (resource IN ('food', 'wood', 'stone')),
    qty INT NOT NULL CHECK (qty > 0),
    price_coins INT NOT NULL CHECK (price_coins > 0),
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'fulfilled', 'cancelled', 'expired')),
    fulfilled_by UUID REFERENCES players(id) ON DELETE SET NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_market_buy_orders_faction_active ON market_buy_orders(faction_id, status, expires_at);
