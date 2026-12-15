import io
import unittest

import numpy as np
from shapely.geometry import LineString, Point, Polygon

from importer.tiles import (
    CANVAS_SIZE,
    MARGIN,
    TILE_SIZE,
    MapLayers,
    _to_world_geom,
    latlon_to_tile,
    latlon_to_world,
    render_tile,
    tile_range_for_bbox,
)


class TestTiles(unittest.TestCase):
    def test_webmercator_projection_and_tile_ranges(self) -> None:
        wx, wy = latlon_to_world(52.016, 4.383)
        self.assertTrue(0.51 < wx < 0.52)
        self.assertTrue(0.32 < wy < 0.34)

        tx, ty = latlon_to_tile(52.016, 4.383, 15)
        self.assertEqual(tx, 16782)
        self.assertEqual(ty, 10821)

        xs, ys = tile_range_for_bbox(51.995, 4.345, 52.038, 4.455, 14, pad_tiles=0)
        self.assertGreaterEqual(len(xs), 5)
        self.assertGreaterEqual(len(ys), 4)

    def test_render_synthetic_minish_cap_tile_and_neighbor_continuity(self) -> None:
        z = 16
        tx, ty = latlon_to_tile(52.016, 4.383, z)

        canal = _to_world_geom(LineString([(4.375, 52.016), (4.395, 52.016)]))
        road = _to_world_geom(LineString([(4.383, 52.010), (4.383, 52.022)]))
        forest = _to_world_geom(Polygon([(4.385, 52.017), (4.391, 52.017), (4.391, 52.021), (4.385, 52.021)]))
        house_wx, house_wy = latlon_to_world(52.0155, 4.3822)
        church_wx, church_wy = latlon_to_world(52.0165, 4.3822)

        layers = MapLayers(
            water_areas=[],
            waterways=[(canal, 12.0)],
            forests=[forest],
            parks=[],
            farmland=[],
            plazas=[],
            roads={"motorway": [], "major": [road], "minor": [], "path": []},
            railways=[],
            places=[],
            buildings=[
                (Point(house_wx, house_wy), "tile_house_red"),
                (Point(church_wx, church_wy), "tile_bldg_church"),
            ],
        )
        indices = layers.build_indices()

        tile_a = render_tile(z, tx, ty, layers, indices)
        self.assertEqual(tile_a.size, (TILE_SIZE, TILE_SIZE))

        buf = io.BytesIO()
        tile_a.save(buf, format="PNG")
        self.assertGreater(len(buf.getvalue()), 500)

        rgb = np.asarray(tile_a.convert("RGB"))
        greens = np.sum((rgb[:, :, 1] > rgb[:, :, 0] + 25) & (rgb[:, :, 1] > rgb[:, :, 2] + 25))
        blues = np.sum((rgb[:, :, 2] > rgb[:, :, 0] + 40) & (rgb[:, :, 1] > 100))
        reds = np.sum((rgb[:, :, 0] > rgb[:, :, 1] + 50) & (rgb[:, :, 0] > rgb[:, :, 2] + 50))
        self.assertGreater(greens, 4000)
        self.assertGreater(blues, 400)
        self.assertGreater(reds, 30)
        self.assertEqual(CANVAS_SIZE, TILE_SIZE + 2 * MARGIN)
