-- Expand player_relic_slots.slot_index check constraint for Home Hut Levels 5 & 6 (Slots 3 & 4).
ALTER TABLE player_relic_slots
    DROP CONSTRAINT IF EXISTS player_relic_slots_slot_index_check;

ALTER TABLE player_relic_slots
    ADD CONSTRAINT player_relic_slots_slot_index_check
    CHECK (slot_index BETWEEN 1 AND 4);
