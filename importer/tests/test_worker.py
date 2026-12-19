import json
from pathlib import Path
import tempfile
import unittest

import h3

from importer.db import RELIC_SPRITE_KEYS, assign_finding_sprite_key
from importer.tiles import write_places_geojson
from importer.worker import compute_frontier_hexes


class WorkerHelpersTest(unittest.TestCase):
    def test_compute_frontier_hexes_marks_outer_rim_only(self) -> None:
        origin = h3.latlng_to_cell(52.016, 4.383, 10)
        disk = set(h3.grid_disk(origin, 5))

        frontier = compute_frontier_hexes(disk, rim_k=3)
        self.assertNotIn(origin, frontier)
        self.assertGreater(len(frontier), 0)

        # Cells at distance <= 2 from origin have their entire k=3 disk inside disk(5)
        inner = set(h3.grid_disk(origin, 2))
        self.assertTrue(inner.isdisjoint(frontier))

        # Cells at distance 5 sit on the outer edge and must be flagged
        ring5 = disk - set(h3.grid_disk(origin, 4))
        self.assertTrue(ring5.issubset(frontier))

    def test_write_places_geojson_merges_without_duplicates(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            out = Path(tmp) / "places.geojson"
            write_places_geojson([{"name": "Delft", "class": "city", "lat": 52.01, "lon": 4.36}], out)
            write_places_geojson(
                [
                    {"name": "Delft", "class": "city", "lat": 52.01, "lon": 4.36},
                    {"name": "Zoetermeer", "class": "town", "lat": 52.06, "lon": 4.49},
                ],
                out,
                merge_existing=True,
            )
            data = json.loads(out.read_text(encoding="utf-8"))
            names = [f["properties"]["name"] for f in data["features"]]
            self.assertEqual(names, ["Delft", "Zoetermeer"])

    def test_assign_finding_sprite_key_deterministic(self) -> None:
        self.assertEqual(len(RELIC_SPRITE_KEYS), 31)
        self.assertIsNone(assign_finding_sprite_key("resource_cache", "node/1", "8a1968b654c7fff", "Park"))
        k1 = assign_finding_sprite_key("rare_relic", "node/12345", "8a1968b654c7fff", "Nieuwe Kerk")
        k2 = assign_finding_sprite_key("rare_relic", "node/12345", "8a1968b654c7fff", "Nieuwe Kerk")
        self.assertIsNotNone(k1)
        self.assertEqual(k1, k2)
        self.assertIn(k1, RELIC_SPRITE_KEYS)


if __name__ == "__main__":
    unittest.main()
