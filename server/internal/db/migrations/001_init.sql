CREATE EXTENSION IF NOT EXISTS postgis;
CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE IF NOT EXISTS schema_migrations (
    version TEXT PRIMARY KEY,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS regions (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    min_lat DOUBLE PRECISION NOT NULL,
    max_lat DOUBLE PRECISION NOT NULL,
    min_lon DOUBLE PRECISION NOT NULL,
    max_lon DOUBLE PRECISION NOT NULL,
    h3_resolution INT NOT NULL DEFAULT 10,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS factions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    slug TEXT UNIQUE NOT NULL,
    name TEXT NOT NULL,
    color TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO factions (slug, name, color)
VALUES ('settlers', 'Pijnacker-Delft Settlers', '#2E7D32')
ON CONFLICT (slug) DO NOTHING;

CREATE TABLE IF NOT EXISTS players (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    username TEXT UNIQUE NOT NULL,
    password_hash TEXT NOT NULL,
    faction_id UUID NOT NULL REFERENCES factions(id),
    resources JSONB NOT NULL DEFAULT '{"food":20,"wood":20,"stone":10,"science":0}'::jsonb,
    era_score INT NOT NULL DEFAULT 0,
    last_h3 TEXT,
    last_lat DOUBLE PRECISION,
    last_lon DOUBLE PRECISION,
    last_location_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS hexes (
    h3_index TEXT PRIMARY KEY,
    parent_h3 TEXT NOT NULL,
    region_id TEXT NOT NULL REFERENCES regions(id),
    terrain_type TEXT NOT NULL,
    base_yields JSONB NOT NULL,
    owner_faction_id UUID REFERENCES factions(id),
    first_discovered_by UUID REFERENCES players(id),
    first_discovered_at TIMESTAMPTZ,
    center_lat DOUBLE PRECISION NOT NULL,
    center_lon DOUBLE PRECISION NOT NULL,
    geom GEOMETRY(Polygon, 4326) NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_hexes_parent_h3 ON hexes(parent_h3);
CREATE INDEX IF NOT EXISTS idx_hexes_region_id ON hexes(region_id);
CREATE INDEX IF NOT EXISTS idx_hexes_geom ON hexes USING GIST(geom);

CREATE TABLE IF NOT EXISTS hex_discoveries (
    player_id UUID NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    h3_index TEXT NOT NULL REFERENCES hexes(h3_index) ON DELETE CASCADE,
    discovered_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (player_id, h3_index)
);

CREATE TABLE IF NOT EXISTS findings (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    h3_index TEXT NOT NULL REFERENCES hexes(h3_index) ON DELETE CASCADE,
    kind TEXT NOT NULL,
    claim_mode TEXT NOT NULL CHECK (claim_mode IN ('per_player', 'exclusive')),
    title TEXT NOT NULL,
    osm_id TEXT,
    reward JSONB NOT NULL,
    lat DOUBLE PRECISION NOT NULL,
    lon DOUBLE PRECISION NOT NULL,
    claimed_by UUID REFERENCES players(id),
    claimed_at TIMESTAMPTZ,
    expires_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_findings_h3 ON findings(h3_index);
CREATE UNIQUE INDEX IF NOT EXISTS idx_findings_osm_id ON findings(osm_id) WHERE osm_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS finding_claims (
    finding_id UUID NOT NULL REFERENCES findings(id) ON DELETE CASCADE,
    player_id UUID NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    claimed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (finding_id, player_id)
);

CREATE TABLE IF NOT EXISTS structures (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    h3_index TEXT UNIQUE NOT NULL REFERENCES hexes(h3_index) ON DELETE CASCADE,
    faction_id UUID NOT NULL REFERENCES factions(id),
    builder_id UUID NOT NULL REFERENCES players(id),
    kind TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('under_construction', 'active')),
    cost JSONB NOT NULL,
    progress JSONB NOT NULL,
    vision_radius INT NOT NULL DEFAULT 2,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    completed_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_structures_faction_id ON structures(faction_id);

CREATE TABLE IF NOT EXISTS structure_contributions (
    id BIGSERIAL PRIMARY KEY,
    structure_id UUID NOT NULL REFERENCES structures(id) ON DELETE CASCADE,
    player_id UUID NOT NULL REFERENCES players(id),
    resources JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS region_events (
    seq BIGSERIAL PRIMARY KEY,
    parent_h3 TEXT NOT NULL,
    event_type TEXT NOT NULL,
    payload JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_region_events_parent_seq ON region_events(parent_h3, seq);
