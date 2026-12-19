package service

import (
	"strings"
	"testing"
)

func TestRelicCatalogAndTitleFormatting(t *testing.T) {
	if len(RelicCatalog) != 31 {
		t.Fatalf("expected 31 canonical collectible relic sprites, got %d", len(RelicCatalog))
	}
	seen := make(map[string]bool, len(RelicCatalog))
	for _, entry := range RelicCatalog {
		if !strings.HasPrefix(entry.Key, "relic_") {
			t.Fatalf("expected relic_ prefix on %q", entry.Key)
		}
		if seen[entry.Key] {
			t.Fatalf("duplicate relic key %q", entry.Key)
		}
		seen[entry.Key] = true
		if entry.DisplayName == "" {
			t.Fatalf("empty display name for %q", entry.Key)
		}
	}

	osmID := "way/123456"
	k1 := DeterministicRelicSpriteKey(&osmID, "uuid-a")
	k2 := DeterministicRelicSpriteKey(&osmID, "uuid-b")
	if k1 != k2 {
		t.Fatalf("expected deterministic key from osm_id, got %s vs %s", k1, k2)
	}
	if !seen[k1] {
		t.Fatalf("resolved key %q not in RelicCatalog", k1)
	}

	if got := FormatRelicTitle("relic_17_copper_kettle", "Koningshof"); got != "Copper Kettle of Koningshof" {
		t.Fatalf("unexpected formatted title: %q", got)
	}
	if got := FormatRelicTitle("relic_delft_blue_vase", "Nieuwe Kerk"); got != "Delft Blue Vase of Nieuwe Kerk" {
		t.Fatalf("unexpected curated formatted title: %q", got)
	}
	if got := ResolveFindingSpriteKey("resource_cache", nil, nil, "uuid-c"); got != "relic_treasure_chest" {
		t.Fatalf("expected resource_cache to use relic_treasure_chest, got %q", got)
	}
}
