-- Roadside Inn (tavern) visitor hospitality cooldown tracking (v0.29.0).
CREATE TABLE IF NOT EXISTS tavern_visits (
    structure_id UUID NOT NULL REFERENCES structures(id) ON DELETE CASCADE,
    visitor_id   UUID NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    visited_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (structure_id, visitor_id)
);

CREATE INDEX IF NOT EXISTS idx_tavern_visits_visited_at ON tavern_visits(visited_at);
