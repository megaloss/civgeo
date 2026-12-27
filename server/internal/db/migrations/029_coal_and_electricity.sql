-- Per-user Electricity Grid & Coal resource support (v0.26.0).

ALTER TABLE structures
    ADD COLUMN IF NOT EXISTS fuel_wood DOUBLE PRECISION NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS fuel_coal DOUBLE PRECISION NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS last_power_tick_at TIMESTAMPTZ;

ALTER TABLE players
    ADD COLUMN IF NOT EXISTS battery_charge_wh DOUBLE PRECISION NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS last_battery_tick_at TIMESTAMPTZ;

ALTER TABLE market_listings DROP CONSTRAINT IF EXISTS market_listings_resource_check;
ALTER TABLE market_listings ADD CONSTRAINT market_listings_resource_check
    CHECK (resource IN ('wood', 'stone', 'food', 'coal', 'relic'));

ALTER TABLE market_buy_orders DROP CONSTRAINT IF EXISTS market_buy_orders_resource_check;
ALTER TABLE market_buy_orders ADD CONSTRAINT market_buy_orders_resource_check
    CHECK (resource IN ('food', 'wood', 'stone', 'coal'));
