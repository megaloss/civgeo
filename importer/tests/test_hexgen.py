import unittest

import h3
from shapely.geometry import LineString, Polygon

from importer.config import REGIONS
from importer.hexgen import (
    classify_terrain,
    generate_world,
    generate_world_from_features,
    is_commercial_tags,
    is_public_path_tags,
)
from importer.osm import generate_offline_demo_osm


class TestHexGen(unittest.TestCase):
    def test_pijnacker_delft_generation(self) -> None:
        region = REGIONS["pijnacker-delft"]
        osm_data = generate_offline_demo_osm(region)
        hexes, findings = generate_world(region, osm_data)

        # Pijnacker-Delft bbox at H3 res 10 should produce roughly ~2,000-3,500 cells
        self.assertGreaterEqual(len(hexes), 1800)
        self.assertLessEqual(len(hexes), 4000)

        terrains = {h.terrain_type for h in hexes}
        for expected in ("water", "forest", "park", "farmland", "urban", "grassland"):
            self.assertIn(expected, terrains)

        # Verify coordinates and WKT order (lon lat)
        for h in hexes[:25]:
            self.assertGreaterEqual(h.center_lat, 51.98)
            self.assertLessEqual(h.center_lat, 52.05)
            self.assertGreaterEqual(h.center_lon, 4.33)
            self.assertLessEqual(h.center_lon, 4.47)
            self.assertTrue(h.wkt_polygon.startswith("POLYGON(("))

        # Private POI must be excluded
        osm_ids = {f.osm_id for f in findings}
        self.assertNotIn("node/910099", osm_ids)

        # Water hexes must not host findings
        terrain_by_h3 = {h.h3_index: h.terrain_type for h in hexes}
        for f in findings:
            self.assertNotEqual(terrain_by_h3[f.h3_index], "water")

        # 3-5x thinner spacing: every non-water Res 8 sector hosts 1-2 findings at least 4 hexes apart
        non_water_res8 = {h3.cell_to_parent(h.h3_index, 8) for h in hexes if h.terrain_type != "water"}
        findings_by_res8: dict[str, list[str]] = {}
        for f in findings:
            s8 = h3.cell_to_parent(f.h3_index, 8)
            findings_by_res8.setdefault(s8, []).append(f.h3_index)
        self.assertEqual(set(findings_by_res8.keys()), non_water_res8)
        self.assertLess(len(findings), 160)
        for group in findings_by_res8.values():
            self.assertGreaterEqual(len(group), 1)
            self.assertLessEqual(len(group), 2)
            if len(group) == 2:
                self.assertGreaterEqual(h3.grid_distance(group[0], group[1]), 4)

        # Procedural terrain caches fill sparse sectors deterministically
        self.assertTrue(any(f.osm_id.startswith("proc/") for f in findings))

        # Verify both claim modes appear
        modes = {f.claim_mode for f in findings}
        self.assertIn("per_player", modes)
        self.assertIn("exclusive", modes)

        # Fixed sparse neighborhood resource nodes, zero overlap with findings, >= 2 spacing, plentiful trees
        node_hexes = [h for h in hexes if h.resource_node is not None]
        plain_hexes = [h for h in hexes if h.resource_node is None]
        self.assertGreater(len(node_hexes), len(hexes) // 18)
        self.assertLess(len(node_hexes), len(hexes) // 4)
        tree_nodes = [h for h in node_hexes if h.resource_node in ("tree_oak", "tree_pine")]
        self.assertGreaterEqual(len(tree_nodes) * 4, len(node_hexes))
        self.assertTrue(all(sum(h.base_yields.values()) == 0 for h in plain_hexes))
        self.assertTrue(all(sum(h.base_yields.values()) > 0 for h in node_hexes))

        finding_h3_set = {f.h3_index for f in findings}
        self.assertTrue(all(h.h3_index not in finding_h3_set for h in node_hexes))
        for i, h1 in enumerate(node_hexes):
            if h1.resource_node != "civic_study":
                self.assertEqual(h1.base_yields["science"], 0)
            if h1.resource_node == "food_fish":
                self.assertEqual(h1.terrain_type, "water")
                self.assertTrue(
                    any(terrain_by_h3.get(nb, "water") != "water" for nb in h3.grid_ring(h1.h3_index, 1))
                )
            for h2 in node_hexes[i + 1:]:
                self.assertGreaterEqual(h3.grid_distance(h1.h3_index, h2.h3_index), 2)

        # Commercial hexes marked strictly from curated OSM shop tags, without turning supermarket into finding
        self.assertNotIn("node/910010", osm_ids)
        supermarket_h3 = h3.latlng_to_cell(52.0180, 4.4360, region.h3_resolution)
        comm_by_h3 = {h.h3_index: h.is_commercial for h in hexes}
        self.assertTrue(comm_by_h3.get(supermarket_h3, False))
        self.assertGreaterEqual(sum(1 for h in hexes if h.is_commercial), 1)

    def test_public_path_tag_classification_and_generation(self) -> None:
        self.assertTrue(is_public_path_tags({"highway": "footway"}))
        self.assertTrue(is_public_path_tags({"highway": "cycleway"}))
        self.assertTrue(is_public_path_tags({"highway": "residential"}))
        self.assertTrue(is_public_path_tags({"highway": "path", "access": "permissive"}))
        self.assertTrue(is_public_path_tags({"highway": "service"}))
        self.assertFalse(is_public_path_tags({"highway": "motorway"}))
        self.assertFalse(is_public_path_tags({"highway": "trunk"}))
        self.assertFalse(is_public_path_tags({"highway": "primary"}))
        self.assertFalse(is_public_path_tags({"highway": "footway", "access": "private"}))
        self.assertFalse(is_public_path_tags({"highway": "path", "access": "no"}))
        self.assertFalse(is_public_path_tags({"highway": "cycleway", "foot": "no"}))
        self.assertFalse(is_public_path_tags({"highway": "service", "service": "driveway"}))
        self.assertFalse(is_public_path_tags({"highway": "service", "service": "parking_aisle"}))
        self.assertFalse(is_public_path_tags({"highway": "pedestrian", "indoor": "yes"}))
        self.assertFalse(is_public_path_tags({"building": "residential"}))

        region = REGIONS["pijnacker-delft"]
        path_line = LineString([(4.382, 52.015), (4.386, 52.017)])
        pois = [
            {
                "type": "public_path",
                "id": 999,
                "tags": {"highway": "footway"},
                "geom": path_line,
            },
        ]
        hexes, findings = generate_world_from_features(region, [], pois)
        marked = [h for h in hexes if h.has_public_path]
        self.assertGreaterEqual(len(marked), 2)
        self.assertTrue(any(not h.has_public_path for h in hexes))
        # public_path entries must never become findings
        self.assertFalse(any(f.osm_id == "public_path/999" for f in findings))

    def test_commercial_tag_classification(self) -> None:
        self.assertTrue(is_commercial_tags({"shop": "supermarket"}))
        self.assertTrue(is_commercial_tags({"shop": "bakery"}))
        self.assertFalse(is_commercial_tags({"building": "retail"}))
        self.assertFalse(is_commercial_tags({"building": "commercial"}))
        self.assertFalse(is_commercial_tags({"landuse": "commercial"}))
        self.assertFalse(is_commercial_tags({"landuse": "retail"}))
        self.assertFalse(is_commercial_tags({"amenity": "marketplace"}))
        self.assertFalse(is_commercial_tags({"landuse": "residential"}))
        self.assertFalse(is_commercial_tags({"amenity": "library"}))

    def test_dutch_terrain_classification(self) -> None:
        self.assertEqual(classify_terrain({"landuse": "basin"}), "water")
        self.assertEqual(classify_terrain({"natural": "scrub"}), "forest")
        self.assertEqual(classify_terrain({"landuse": "allotments"}), "park")
        self.assertEqual(classify_terrain({"landuse": "greenhouse_horticulture"}), "farmland")
        self.assertEqual(classify_terrain({"landuse": "institutional"}), "urban")
        self.assertIsNone(classify_terrain({"highway": "cycleway"}))

    def test_generate_world_from_features_and_cluster_thinning(self) -> None:
        region = REGIONS["pijnacker-delft"]
        poly = Polygon([(4.380, 52.014), (4.388, 52.014), (4.388, 52.019), (4.380, 52.019), (4.380, 52.014)])
        # Two POIs in the same Res 9 sector: landmark should win over cache
        pois = [
            {"type": "node", "id": 41, "lat": 52.0160, "lon": 4.3830, "tags": {"amenity": "cafe", "name": "Coffee"}},
            {"type": "area", "id": 42, "lat": 52.0162, "lon": 4.3832, "tags": {"historic": "monument", "name": "Test Monument"}},
        ]
        hexes, findings = generate_world_from_features(region, [(poly, "park")], pois)
        self.assertTrue(any(h.terrain_type == "park" for h in hexes))
        osm_ids = {f.osm_id for f in findings}
        self.assertIn("area/42", osm_ids)
        self.assertNotIn("node/41", osm_ids)


if __name__ == "__main__":
    unittest.main()
