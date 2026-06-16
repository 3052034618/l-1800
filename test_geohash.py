import math
import unittest

import py_geohash as gh


class TestGeohash(unittest.TestCase):

    def test_encode(self):
        self.assertEqual(gh.encode(39.9042, 116.4074, 6), "wx4g0b")
        self.assertEqual(gh.encode(39.9042, 116.4074, 8)[:6], "wx4g0b")
        self.assertEqual(gh.encode(31.2304, 121.4737, 6), "wtw3sj")

    def test_decode(self):
        ll, _ = gh.decode("wx4g0b")
        self.assertAlmostEqual(ll[0], 39.904, places=2)
        self.assertAlmostEqual(ll[1], 116.407, places=2)

    def test_get_neighbors(self):
        neighbors = gh.get_neighbors("wx4g0b")
        self.assertGreater(len(neighbors), 0)
        self.assertNotIn("wx4g0b", neighbors)

    def test_get_neighbors_including_self(self):
        result = gh.get_neighbors_including_self("wx4g0b")
        self.assertIn("wx4g0b", result)

    def test_precision_for_radius(self):
        self.assertGreaterEqual(gh.precision_for_radius(1.0), 5)
        self.assertLessEqual(gh.precision_for_radius(1.0), 6)
        self.assertGreaterEqual(gh.precision_for_radius(0.1), 6)

    def test_distance_haversine(self):
        dist = gh.distance_haversine(39.9042, 116.4074, 31.2304, 121.4737)
        self.assertAlmostEqual(dist, 1067.0, delta=50)

        dist_zero = gh.distance_haversine(0, 0, 0, 0)
        self.assertEqual(dist_zero, 0)

    def test_bounding_box_for_radius(self):
        bbox = gh.bounding_box_for_radius(39.9042, 116.4074, 1.0)
        center = bbox.center()
        self.assertAlmostEqual(center[0], 39.9042, places=4)
        self.assertAlmostEqual(center[1], 116.4074, places=4)

    def test_bounding_box_contains(self):
        bbox = gh.BoundingBox(39.0, 40.0, 116.0, 117.0)
        self.assertTrue(bbox.contains(39.5, 116.5))
        self.assertFalse(bbox.contains(41.0, 116.5))
        self.assertTrue(bbox.contains(39.0, 116.0))

    def test_bounding_box_intersects(self):
        bbox1 = gh.BoundingBox(39.0, 40.0, 116.0, 117.0)
        overlapping = gh.BoundingBox(39.5, 40.5, 116.5, 117.5)
        non_overlapping = gh.BoundingBox(41.0, 42.0, 118.0, 119.0)

        self.assertTrue(bbox1.intersects(overlapping))
        self.assertFalse(bbox1.intersects(non_overlapping))

    def test_encode_decode_roundtrip(self):
        test_points = [
            (39.9042, 116.4074),
            (31.2304, 121.4737),
            (22.3193, 114.1694),
            (-33.8688, 151.2093),
            (51.5074, -0.1278),
        ]

        for lat, lng in test_points:
            for precision in [6, 8, 10, 12]:
                hash_str = gh.encode(lat, lng, precision)
                (decoded_lat, decoded_lng), _ = gh.decode(hash_str)
                dist = gh.distance_haversine(lat, lng, decoded_lat, decoded_lng)
                max_error = 1.0 / math.pow(2, precision) * 10000
                self.assertLess(dist, max_error,
                    f"Roundtrip error for precision {precision}: {dist} > {max_error}")

    def test_invalid_geohash(self):
        with self.assertRaises(ValueError):
            gh.decode("invalid!")


if __name__ == '__main__':
    unittest.main(verbosity=2)
