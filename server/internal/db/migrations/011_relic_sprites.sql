-- Iteration 6: Deterministic Relic sprite keys on findings & claim provenance metadata

ALTER TABLE findings
    ADD COLUMN IF NOT EXISTS sprite_key TEXT NULL;

ALTER TABLE finding_claims
    ADD COLUMN IF NOT EXISTS consumed_for TEXT NULL,
    ADD COLUMN IF NOT EXISTS consumed_at TIMESTAMPTZ NULL;

CREATE INDEX IF NOT EXISTS idx_findings_sprite_key
    ON findings(sprite_key)
    WHERE sprite_key IS NOT NULL;

UPDATE findings
SET sprite_key = (ARRAY[
    'relic_amber_pendant_necklace',
    'relic_ancient_hourglass',
    'relic_bronze_bell',
    'relic_bronze_skeleton_key',
    'relic_bronze_spyglass',
    'relic_canal_compass',
    'relic_cartographers_astrolabe',
    'relic_carved_oak_shield',
    'relic_copper_kettle',
    'relic_cyan_crystal_prism',
    'relic_delft_blue_vase',
    'relic_emerald_signet_ring',
    'relic_golden_compass',
    'relic_golden_river_chalice',
    'relic_golden_sickle',
    'relic_golden_tulip',
    'relic_iron_gauntlet',
    'relic_leather_grimoire',
    'relic_monk_rosary',
    'relic_mossy_stone_sundial',
    'relic_obsidian_arrowhead',
    'relic_pewter_tankard',
    'relic_polder_plowshare',
    'relic_polder_windmill_crest',
    'relic_quill_and_inkwell',
    'relic_scholars_ancient_scroll',
    'relic_scout_cloak',
    'relic_silver_wayfarer_lantern',
    'relic_viking_horn',
    'relic_wind_vane',
    'relic_winged_boots'
])[(('x' || substr(md5(COALESCE(NULLIF(osm_id, ''), id::text)), 1, 7))::bit(28)::int % 31) + 1]
WHERE kind IN ('ancient_ruin', 'rare_relic')
  AND (sprite_key IS NULL OR sprite_key = '');
