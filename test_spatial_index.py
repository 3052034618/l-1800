import math
import random
import time
import unittest

import py_geohash as gh
from spatial_index import (
    SpatialIndex, LocationObject, QueryOptions
)


class TestSpatialIndex(unittest.TestCase):

    def test_add_and_get(self):
        idx = SpatialIndex()

        obj = LocationObject(
            id="test1",
            lat=39.9042,
            lng=116.4074,
            data={"name": "Beijing"}
        )

        idx.add(obj)
        self.assertEqual(idx.stats().total_objects, 1)

        got = idx.get("test1")
        self.assertIsNotNone(got)
        self.assertEqual(got.id, "test1")
        self.assertEqual(got.lat, 39.9042)
        self.assertEqual(got.lng, 116.4074)

    def test_add_invalid(self):
        idx = SpatialIndex()

        with self.assertRaises(ValueError):
            idx.add(None)

        with self.assertRaises(ValueError):
            idx.add(LocationObject(id="", lat=39.9, lng=116.4))

        with self.assertRaises(ValueError):
            idx.add(LocationObject(id="test", lat=100, lng=116.4))

    def test_update(self):
        idx = SpatialIndex()

        obj = LocationObject(id="test1", lat=39.9042, lng=116.4074, data={"name": "Beijing"})
        idx.add(obj)

        obj2 = LocationObject(id="test1", lat=39.9100, lng=116.4100, data={"name": "Updated"})
        idx.update(obj2)

        got = idx.get("test1")
        self.assertEqual(got.lat, 39.9100)
        self.assertEqual(got.lng, 116.4100)
        self.assertEqual(got.data["name"], "Updated")

    def test_remove(self):
        idx = SpatialIndex()

        obj = LocationObject(id="test1", lat=39.9042, lng=116.4074)
        idx.add(obj)

        idx.remove("test1")
        self.assertIsNone(idx.get("test1"))
        self.assertEqual(idx.stats().total_objects, 0)

    def test_query_nearby(self):
        idx = SpatialIndex()

        center_lat, center_lng = 39.9042, 116.4074

        locations = [
            ("close1", 39.9043, 116.4075),
            ("close2", 39.9041, 116.4073),
            ("far1", 39.9142, 116.4174),
            ("far2", 39.8942, 116.3974),
        ]

        for loc_id, lat, lng in locations:
            idx.add(LocationObject(id=loc_id, lat=lat, lng=lng))

        opts = QueryOptions(radius_km=0.5, limit=10, offset=0, sort_by="distance", ascending=True)
        results, total = idx.query_nearby(center_lat, center_lng, opts)

        self.assertGreaterEqual(total, 2)
        self.assertEqual(len(results), total)

        for i in range(1, len(results)):
            self.assertGreaterEqual(results[i].distance_km, results[i-1].distance_km)

    def test_query_rect(self):
        idx = SpatialIndex()

        for i in range(20):
            idx.add(LocationObject(
                id=f"obj_{i}",
                lat=39.90 + i * 0.001,
                lng=116.40 + i * 0.001
            ))

        bbox = gh.BoundingBox(39.905, 39.910, 116.405, 116.410)
        opts = QueryOptions(limit=100, offset=0)
        results, total = idx.query_rect(bbox, opts)

        self.assertGreaterEqual(total, 5)
        for r in results:
            self.assertTrue(bbox.contains(r.object.lat, r.object.lng))

    def test_query_nearest_neighbor(self):
        idx = SpatialIndex()

        center_lat, center_lng = 39.9042, 116.4074

        idx.add(LocationObject(id="nearest", lat=39.9043, lng=116.4075))
        idx.add(LocationObject(id="far1", lat=39.9100, lng=116.4100))
        idx.add(LocationObject(id="far2", lat=39.9200, lng=116.4200))

        results = idx.query_nearest_neighbor(center_lat, center_lng, 1, 5.0)
        self.assertEqual(len(results), 1)
        self.assertEqual(results[0].object.id, "nearest")

    def test_pagination(self):
        idx = SpatialIndex()

        for i in range(25):
            idx.add(LocationObject(
                id=f"obj_{i}",
                lat=39.9042 + i * 0.0001,
                lng=116.4074 + i * 0.0001
            ))

        opts = QueryOptions(radius_km=10.0, limit=10, offset=10, sort_by="distance", ascending=True)
        results, total = idx.query_nearby(39.9042, 116.4074, opts)

        self.assertEqual(total, 25)
        self.assertEqual(len(results), 10)

        opts.offset = 20
        results2, _ = idx.query_nearby(39.9042, 116.4074, opts)
        self.assertEqual(len(results2), 5)

    def test_boundary_edge(self):
        idx = SpatialIndex()

        hash_str = gh.encode(39.9042, 116.4074, 6)
        _, bbox = gh.decode(hash_str)

        idx.add(LocationObject(
            id="inside",
            lat=(bbox.min_lat + bbox.max_lat) / 2,
            lng=(bbox.min_lng + bbox.max_lng) / 2
        ))
        idx.add(LocationObject(
            id="edge_north",
            lat=bbox.max_lat + 0.00001,
            lng=(bbox.min_lng + bbox.max_lng) / 2
        ))
        idx.add(LocationObject(
            id="edge_east",
            lat=(bbox.min_lat + bbox.max_lat) / 2,
            lng=bbox.max_lng + 0.00001
        ))

        opts = QueryOptions(radius_km=0.5, limit=10, use_grid_check=True)
        center_lat = (bbox.min_lat + bbox.max_lat) / 2
        center_lng = (bbox.min_lng + bbox.max_lng) / 2

        results, total = idx.query_nearby(center_lat, center_lng, opts)

        self.assertGreaterEqual(total, 3,
            f"Expected at least 3 results, got {total}. Edge objects might not be found.")

        found = {r.object.id for r in results}
        for expected_id in ["inside", "edge_north", "edge_east"]:
            self.assertIn(expected_id, found,
                f"Expected to find {expected_id}, but it was not returned")

    def test_moving_object(self):
        idx = SpatialIndex()

        obj = LocationObject(id="car1", lat=39.9042, lng=116.4074)
        idx.add(obj)

        initial_hash = gh.encode(obj.lat, obj.lng, 6)

        for i in range(10):
            obj.lat += 0.0001
            obj.lng += 0.0001
            idx.update(obj)

        final_hash = gh.encode(obj.lat, obj.lng, 6)

        if initial_hash != final_hash:
            print(f"  Object moved from {initial_hash} to {final_hash}")

        opts = QueryOptions(radius_km=0.5, limit=10)
        results, _ = idx.query_nearby(obj.lat, obj.lng, opts)
        self.assertEqual(len(results), 1)
        self.assertEqual(results[0].object.id, "car1")

    def test_large_dataset(self):
        idx = SpatialIndex()

        random.seed(42)
        center_lat, center_lng = 39.9042, 116.4074

        for i in range(1000):
            lat = center_lat + (random.random() - 0.5) * 0.2
            lng = center_lng + (random.random() - 0.5) * 0.2
            idx.add(LocationObject(
                id=f"obj_{i:04d}",
                lat=lat,
                lng=lng
            ))

        stats = idx.stats()
        self.assertEqual(stats.total_objects, 1000)

        start = time.time()
        opts = QueryOptions(radius_km=1.0, limit=100, sort_by="distance", ascending=True)  
        results, total = idx.query_nearby(center_lat, center_lng, opts)
        elapsed = time.time() - start

        stats = idx.stats()
        print(f"  Query returned {len(results)}/{total} results in {elapsed*1000:.2f} ms") 
        print(f"  Grid query reduction: {stats.grid_query_reduction*100:.2f}%")

        self.assertGreater(stats.grid_query_reduction, 0.8,
            f"Grid query reduction should be > 80%, got {stats.grid_query_reduction*100:.2f}%")

    def test_batch_operations(self):
        idx = SpatialIndex()

        objects = []
        for i in range(100):
            objects.append(LocationObject(
                id=f"obj_{i:03d}",
                lat=39.9 + i * 0.001,
                lng=116.4 + i * 0.001
            ))

        success, errors = idx.batch_add(objects)
        self.assertEqual(success, 100)
        self.assertEqual(len(errors), 0)

        for i in range(50):
            objects[i].lat += 0.0001
        success, errors = idx.batch_update(objects[:50])
        self.assertEqual(success, 50)

        ids = [objects[i].id for i in range(25)]
        success, errors = idx.batch_remove(ids)
        self.assertEqual(success, 25)

        self.assertEqual(idx.stats().total_objects, 75)

    def test_precision_selection(self):
        idx = SpatialIndex()

        for p in range(4, 13):
            self.assertEqual(idx.grid_count(p), 0)

        idx.add(LocationObject(id="test", lat=39.9042, lng=116.4074))

        for p in range(1, 13):
            self.assertEqual(idx.grid_count(p), 1)


if __name__ == '__main__':
    unittest.main(verbosity=2)
