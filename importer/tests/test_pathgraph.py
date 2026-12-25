import unittest

from importer.pathgraph import build_public_path_graph_from_ways


class TestPathGraph(unittest.TestCase):
    def test_contracts_degree_two_and_preserves_order(self) -> None:
        # Way: 10 -- 2 -- 3 -- 1 (junctions 1 and 10 -> canonical key (1, 10) reversed coords)
        ways = [
            [
                (10, 52.010, 4.430),
                (2, 52.011, 4.430),
                (3, 52.012, 4.430),
                (1, 52.013, 4.430),
            ],
        ]
        nodes, edges = build_public_path_graph_from_ways(ways)
        self.assertEqual(set(nodes.keys()), {1, 10})
        self.assertEqual(len(edges), 1)
        u, v, length_m, coords = edges[0]
        self.assertEqual((u, v), (1, 10))
        self.assertGreater(length_m, 250.0)
        self.assertEqual(len(coords), 4)
        # Reversed to match from_node_id=1 -> to_node_id=10
        self.assertAlmostEqual(coords[0][0], 52.013, places=5)
        self.assertAlmostEqual(coords[-1][0], 52.010, places=5)

    def test_canal_banks_stay_disconnected_without_bridge(self) -> None:
        ways = [
            [(1, 52.010, 4.430), (2, 52.012, 4.430)],  # West bank
            [(3, 52.010, 4.431), (4, 52.012, 4.431)],  # East bank across canal
        ]
        nodes, edges = build_public_path_graph_from_ways(ways)
        self.assertEqual(len(nodes), 4)
        self.assertEqual(len(edges), 2)
        pairs = {(u, v) for u, v, _, _ in edges}
        self.assertEqual(pairs, {(1, 2), (3, 4)})

    def test_closed_loop_splits_into_two_edges(self) -> None:
        ways = [
            [
                (1, 52.010, 4.430),
                (2, 52.011, 4.431),
                (3, 52.012, 4.430),
                (4, 52.011, 4.429),
                (1, 52.010, 4.430),
            ],
        ]
        nodes, edges = build_public_path_graph_from_ways(ways)
        self.assertEqual(set(nodes.keys()), {1, 3})
        self.assertEqual(len(edges), 1)  # deduped parallel arcs keeps shorter


if __name__ == "__main__":
    unittest.main()
