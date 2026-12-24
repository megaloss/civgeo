package domain

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestRegionEventDTODoesNotExposeInternalParentBucket(t *testing.T) {
	raw, err := json.Marshal(RegionEventDTO{Seq: 7, ParentH3: "secret-parent", EventType: "FrontierExpanded", Payload: map[string]any{"direction": "north"}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "parent_h3") || strings.Contains(string(raw), "secret-parent") {
		t.Fatalf("event exposed internal parent bucket: %s", raw)
	}
}

func TestHexDTOStrictFogWireContract(t *testing.T) {
	node, owner, discoverer := "tree_oak", "secret-faction", "secret-player"
	yields := Resources{Wood: 99}
	nextHarvest := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	fog := HexDTO{
		H3Index: "fog-cell", ParentH3: "secret-parent", RegionID: "secret-region",
		TerrainType: "forest", BaseYields: &yields, ResourceNode: &node,
		OwnerFactionID: &owner, FirstDiscoveredBy: &discoverer,
		Visibility: "shrouded", InTerritory: true, IsFrontier: true, IsCommercial: true,
		MarketCommercialOK: true, MarketSpacingBlocked: true, NextHarvestAt: &nextHarvest,
		Center: LatLng{Lat: 52.1, Lon: 4.2}, Boundary: []LatLng{{Lat: 52, Lon: 4}},
	}
	raw, err := json.Marshal(fog)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	if len(fields) != 3 || fields["h3_index"] == nil || fields["boundary"] == nil || fields["visibility"] == nil {
		t.Fatalf("fog keys = %v, want exactly h3_index/boundary/visibility: %s", fields, raw)
	}
	for _, forbidden := range []string{
		"secret-parent", "secret-region", "forest", "tree_oak", "secret-faction", "secret-player",
		"terrain_type", "terrain_color", "center", "base_yields", "resource_node", "owner_faction_id",
		"first_discovered_by", "in_territory", "is_frontier", "is_commercial", "market_commercial_ok",
		"market_spacing_blocked", "next_harvest_at", "parent_h3", "region_id",
	} {
		if strings.Contains(string(raw), forbidden) {
			t.Fatalf("fog JSON contains %q: %s", forbidden, raw)
		}
	}

	active := fog
	active.Visibility = "active"
	raw, err = json.Marshal(active)
	if err != nil {
		t.Fatal(err)
	}
	fields = nil
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"terrain_type", "terrain_color", "center", "resource_node", "base_yields"} {
		if fields[key] == nil {
			t.Fatalf("active hex missing %s: %s", key, raw)
		}
	}
	if string(fields["terrain_color"]) != `"#2E6F38"` {
		t.Fatalf("active terrain color = %s", fields["terrain_color"])
	}
	if fields["parent_h3"] != nil || fields["region_id"] != nil {
		t.Fatalf("active hex exposed internal region fields: %s", raw)
	}

	unknown := fog
	unknown.Visibility = "unexpected"
	raw, err = json.Marshal(unknown)
	if err != nil {
		t.Fatal(err)
	}
	fields = nil
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	if len(fields) != 3 {
		t.Fatalf("unknown visibility was not fail-closed: %s", raw)
	}

	empty := HexDTO{H3Index: "empty", Visibility: "shrouded"}
	raw, err = json.Marshal(empty)
	if err != nil {
		t.Fatal(err)
	}
	fields = nil
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	if string(fields["boundary"]) != "[]" {
		t.Fatalf("nil fog boundary = %s, want []", fields["boundary"])
	}
}
