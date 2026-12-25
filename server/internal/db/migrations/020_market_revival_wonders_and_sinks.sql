-- Iteration 12: Market Revival (P2P Relic Trading), Harvest Festivals, Relic Synthesis & Faction Wonders.

ALTER TABLE market_listings
    DROP CONSTRAINT IF EXISTS market_listings_resource_check;
ALTER TABLE market_listings
    ADD CONSTRAINT market_listings_resource_check CHECK (resource IN ('wood', 'stone', 'food', 'relic'));

ALTER TABLE market_listings
    ADD COLUMN IF NOT EXISTS finding_claim_id UUID NULL REFERENCES finding_claims(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS relic_title TEXT NULL,
    ADD COLUMN IF NOT EXISTS relic_sprite_key TEXT NULL;

ALTER TABLE factions
    ADD COLUMN IF NOT EXISTS festival_buff_expires_at TIMESTAMPTZ NULL;

ALTER TABLE players
    ADD COLUMN IF NOT EXISTS last_relic_synth_at TIMESTAMPTZ NULL;

CREATE TABLE IF NOT EXISTS faction_wonders (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    faction_id       UUID NOT NULL REFERENCES factions(id) ON DELETE CASCADE,
    slug             TEXT NOT NULL,
    title            TEXT NOT NULL,
    description      TEXT NOT NULL,
    sprite_key       TEXT NOT NULL,
    perk_summary     TEXT NOT NULL,
    wood_target      INT NOT NULL DEFAULT 0,
    wood_progress    INT NOT NULL DEFAULT 0,
    stone_target     INT NOT NULL DEFAULT 0,
    stone_progress   INT NOT NULL DEFAULT 0,
    food_target      INT NOT NULL DEFAULT 0,
    food_progress    INT NOT NULL DEFAULT 0,
    science_target   INT NOT NULL DEFAULT 0,
    science_progress INT NOT NULL DEFAULT 0,
    coins_target     INT NOT NULL DEFAULT 0,
    coins_progress   INT NOT NULL DEFAULT 0,
    completed_at     TIMESTAMPTZ NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (faction_id, slug)
);

CREATE TABLE IF NOT EXISTS faction_wonder_contributions (
    wonder_id   UUID NOT NULL REFERENCES faction_wonders(id) ON DELETE CASCADE,
    player_id   UUID NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    total_units INT NOT NULL DEFAULT 0,
    PRIMARY KEY (wonder_id, player_id)
);

INSERT INTO faction_wonders (
    faction_id, slug, title, description, sprite_key, perk_summary,
    wood_target, stone_target, food_target, science_target, coins_target
)
SELECT f.id, w.slug, w.title, w.description, w.sprite_key, w.perk_summary,
       w.wood_target, w.stone_target, w.food_target, w.science_target, w.coins_target
FROM factions f
CROSS JOIN (VALUES
    ('great_windmill', 'The Great Windmill', 'A colossal golden-thatched windmill crowning the polders.', 'wonder_great_windmill', '+20% Farm & Workshop output faction-wide', 500, 350, 400, 200, 100),
    ('grand_observatory', 'The Grand Observatory', 'Ivory dome & brass telescope charting every distant horizon.', 'wonder_grand_observatory', '+15% Science & expanded horizon aura', 450, 500, 250, 600, 180),
    ('horizon_spire', 'The Horizon Spire', 'Radiant citadel spire crowning the Civilization Hall of Fame.', 'wonder_horizon_spire', 'Civilization Victory + Hall of Fame glory', 900, 900, 600, 1000, 350)
) AS w(slug, title, description, sprite_key, perk_summary, wood_target, stone_target, food_target, science_target, coins_target)
ON CONFLICT (faction_id, slug) DO NOTHING;
