import time
import threading
from typing import Dict, List, Optional, Tuple, Any
from dataclasses import dataclass, field

import py_geohash as gh


@dataclass
class LocationObject:
    id: str
    lat: float
    lng: float
    data: Dict[str, Any] = field(default_factory=dict)
    updated_at: int = 0

    def __post_init__(self):
        if self.updated_at == 0:
            self.updated_at = int(time.time_ns())


@dataclass
class QueryResult:
    object: LocationObject
    distance_km: float
    grid_hash: str
    grid_precision: int


@dataclass
class QueryOptions:
    radius_km: float = 1.0
    limit: int = 100
    offset: int = 0
    sort_by: str = "distance"
    ascending: bool = True
    use_grid_check: bool = True


@dataclass
class IndexStats:
    total_objects: int = 0
    query_count: int = 0
    update_count: int = 0
    grid_query_reduction: float = 0.0


class SpatialIndex:
    def __init__(self):
        self._lock = threading.RWLock() if hasattr(threading, 'RWLock') else threading.Lock()
        self._precisions = [p["precision"] for p in gh.DEFAULT_PRECISIONS]
        self._grids: Dict[int, Dict[str, Dict[str, LocationObject]]] = {}
        self._object_store: Dict[str, LocationObject] = {}
        self._stats = IndexStats()

        for p in self._precisions:
            self._grids[p] = {}

    def add(self, obj: LocationObject) -> None:
        if obj is None or obj.id == "":
            raise ValueError(f"Invalid location object: {obj}")
        if obj.lat < -90 or obj.lat > 90 or obj.lng < -180 or obj.lng > 180:
            raise ValueError(f"Invalid coordinates: lat={obj.lat}, lng={obj.lng}")

        with self._lock:
            if obj.id in self._object_store:
                return self._update_locked(obj)

            return self._add_locked(obj)

    def _insert_into_grids_locked(self, obj: LocationObject) -> None:
        for p in self._precisions:
            hash_str = gh.encode(obj.lat, obj.lng, p)
            grid = self._grids[p]
            if hash_str not in grid:
                grid[hash_str] = {}
            grid[hash_str][obj.id] = obj

    def _add_locked(self, obj: LocationObject) -> None:
        self._object_store[obj.id] = obj
        self._insert_into_grids_locked(obj)
        self._stats.total_objects += 1
        self._stats.update_count += 1

    def update(self, obj: LocationObject) -> None:
        if obj is None or obj.id == "":
            raise ValueError(f"Invalid location object: {obj}")
        if obj.lat < -90 or obj.lat > 90:
            raise ValueError(f"Invalid latitude: {obj.lat}, must be between -90 and 90")
        if obj.lng < -180 or obj.lng > 180:
            raise ValueError(f"Invalid longitude: {obj.lng}, must be between -180 and 180")

        with self._lock:
            if obj.id not in self._object_store:
                raise ValueError(f"Object not found: {obj.id}")

            return self._update_locked(obj)

    def _update_locked(self, obj: LocationObject) -> None:
        old_obj = self._object_store[obj.id]

        if old_obj.lat != obj.lat or old_obj.lng != obj.lng:
            self._remove_from_grids_locked(old_obj)
            self._object_store[obj.id] = obj
            self._insert_into_grids_locked(obj)
        else:
            self._object_store[obj.id] = obj

        self._stats.update_count += 1

    def remove(self, obj_id: str) -> None:
        with self._lock:
            if obj_id not in self._object_store:
                raise ValueError(f"Object not found: {obj_id}")

            obj = self._object_store[obj_id]
            self._remove_from_grids_locked(obj)
            del self._object_store[obj_id]
            self._stats.total_objects -= 1
            self._stats.update_count += 1

    def _remove_from_grids_locked(self, obj: LocationObject) -> None:
        for p in self._precisions:
            hash_str = gh.encode(obj.lat, obj.lng, p)
            grid = self._grids.get(p)
            if grid and hash_str in grid:
                cell = grid[hash_str]
                if obj.id in cell:
                    del cell[obj.id]
                if len(cell) == 0:
                    del grid[hash_str]

    def get(self, obj_id: str) -> Optional[LocationObject]:
        with self._lock:
            obj = self._object_store.get(obj_id)
            if obj is None:
                return None
            return LocationObject(
                id=obj.id,
                lat=obj.lat,
                lng=obj.lng,
                data=dict(obj.data),
                updated_at=obj.updated_at
            )

    def get_all(self) -> List[LocationObject]:
        with self._lock:
            result = []
            for obj in self._object_store.values():
                result.append(LocationObject(
                    id=obj.id,
                    lat=obj.lat,
                    lng=obj.lng,
                    data=dict(obj.data),
                    updated_at=obj.updated_at
                ))
            return result

    def query_nearby(self, lat: float, lng: float,
                     opts: Optional[QueryOptions] = None) -> Tuple[List[QueryResult], int]:
        if opts is None:
            opts = QueryOptions()

        with self._lock:
            self._stats.query_count += 1

            if opts.radius_km <= 0:
                opts.radius_km = 1.0
            if opts.limit <= 0:
                opts.limit = 100
            if not opts.sort_by:
                opts.sort_by = "distance"
            if not opts.use_grid_check:
                opts.use_grid_check = True

            precision = gh.precision_for_radius(opts.radius_km)
            if precision < 4:
                precision = 4

            center_hash = gh.encode(lat, lng, precision)

            search_hashes = []
            if opts.use_grid_check:
                hashes = gh.get_neighbors_including_self(center_hash)
                radius_bbox = gh.bounding_box_for_radius(lat, lng, opts.radius_km)
                expanded_hashes = self._expand_search_hashes(hashes, radius_bbox, precision)
                search_hashes = expanded_hashes
            else:
                search_hashes = [center_hash]

            candidates = self._collect_candidates(search_hashes, precision)

            total_examined = len(candidates)
            if self._stats.total_objects > 0:
                self._stats.grid_query_reduction = 1.0 - total_examined / self._stats.total_objects

            results = self._filter_and_sort_candidates(
                candidates, lat, lng, opts
            )

            total = len(results)
            start = opts.offset
            end = opts.offset + opts.limit

            if start > total:
                return [], total

            if end > total:
                end = total

            paged_results = results[start:end]

            cloned_results = []
            for r in paged_results:
                cloned_obj = LocationObject(
                    id=r.object.id,
                    lat=r.object.lat,
                    lng=r.object.lng,
                    data=dict(r.object.data),
                    updated_at=r.object.updated_at
                )
                cloned_results.append(QueryResult(
                    object=cloned_obj,
                    distance_km=r.distance_km,
                    grid_hash=r.grid_hash,
                    grid_precision=r.grid_precision
                ))

            return cloned_results, total

    def query_rect(self, bbox: gh.BoundingBox,
                   opts: Optional[QueryOptions] = None) -> Tuple[List[QueryResult], int]:
        if opts is None:
            opts = QueryOptions()

        with self._lock:
            self._stats.query_count += 1

            if opts.limit <= 0:
                opts.limit = 100

            center_lat, center_lng = bbox.center()
            diag_dist = gh.distance_haversine(
                bbox.min_lat, bbox.min_lng,
                bbox.max_lat, bbox.max_lng
            )
            radius_km = diag_dist / 2

            precision = gh.precision_for_radius(radius_km)
            if precision < 4:
                precision = 4

            center_hash = gh.encode(center_lat, center_lng, precision)
            initial_hashes = gh.get_neighbors_including_self(center_hash)
            search_hashes = self._expand_search_hashes(initial_hashes, bbox, precision)

            candidates = self._collect_candidates(search_hashes, precision)

            results = []
            for obj in candidates:
                if bbox.contains(obj.lat, obj.lng):
                    dist = gh.distance_haversine(center_lat, center_lng, obj.lat, obj.lng)
                    hash_str = gh.encode(obj.lat, obj.lng, precision)
                    results.append(QueryResult(
                        object=obj,
                        distance_km=dist,
                        grid_hash=hash_str,
                        grid_precision=precision
                    ))

            if opts.sort_by == "distance":
                results.sort(
                    key=lambda r: r.distance_km,
                    reverse=not opts.ascending
                )

            total = len(results)
            start = opts.offset
            end = opts.offset + opts.limit

            if start > total:
                return [], total
            if end > total:
                end = total

            paged_results = results[start:end]

            cloned_results = []
            for r in paged_results:
                cloned_obj = LocationObject(
                    id=r.object.id,
                    lat=r.object.lat,
                    lng=r.object.lng,
                    data=dict(r.object.data),
                    updated_at=r.object.updated_at
                )
                cloned_results.append(QueryResult(
                    object=cloned_obj,
                    distance_km=r.distance_km,
                    grid_hash=r.grid_hash,
                    grid_precision=r.grid_precision
                ))

            return cloned_results, total

    def query_nearest_neighbor(self, lat: float, lng: float, k: int = 1,
                                max_radius_km: float = 10.0) -> List[QueryResult]:
        if k <= 0:
            k = 1

        opts = QueryOptions(
            radius_km=max_radius_km,
            limit=k,
            offset=0,
            sort_by="distance",
            ascending=True,
            use_grid_check=True
        )

        results, _ = self.query_nearby(lat, lng, opts)

        if len(results) < k and max_radius_km < 100:
            opts.radius_km = max_radius_km * 2
            results, _ = self.query_nearby(lat, lng, opts)

        if len(results) > k:
            results = results[:k]

        return results

    def _expand_search_hashes(self, initial_hashes: List[str],
                               bbox: gh.BoundingBox, precision: int) -> List[str]:
        visited = set()
        queue = []
        result = []

        for h in initial_hashes:
            if h not in visited:
                visited.add(h)
                queue.append(h)

        while queue:
            hash_str = queue.pop(0)

            try:
                _, hash_bbox = gh.decode(hash_str)
            except ValueError:
                continue

            if not hash_bbox.intersects(bbox):
                continue

            result.append(hash_str)

            try:
                neighbors = gh.get_neighbors(hash_str)
            except ValueError:
                continue

            for neighbor in neighbors:
                if neighbor not in visited:
                    visited.add(neighbor)
                    queue.append(neighbor)

        return result

    def _collect_candidates(self, hashes: List[str], precision: int) -> List[LocationObject]:
        candidates = []
        seen = set()

        grid = self._grids.get(precision)
        if not grid:
            return candidates

        for hash_str in hashes:
            cell = grid.get(hash_str)
            if cell:
                for obj in cell.values():
                    if obj.id not in seen:
                        seen.add(obj.id)
                        candidates.append(obj)

        return candidates

    def _filter_and_sort_candidates(self, candidates: List[LocationObject],
                                     center_lat: float, center_lng: float,
                                     opts: QueryOptions) -> List[QueryResult]:
        results = []
        radius_bbox = gh.bounding_box_for_radius(center_lat, center_lng, opts.radius_km)

        for obj in candidates:
            if not radius_bbox.contains(obj.lat, obj.lng):
                continue

            dist = gh.distance_haversine(center_lat, center_lng, obj.lat, obj.lng)
            if dist <= opts.radius_km:
                precision = gh.precision_for_radius(opts.radius_km) if opts.radius_km > 0 else 6
                hash_str = gh.encode(obj.lat, obj.lng, precision)
                results.append(QueryResult(
                    object=obj,
                    distance_km=dist,
                    grid_hash=hash_str,
                    grid_precision=precision
                ))

        if opts.sort_by == "distance":
            results.sort(
                key=lambda r: r.distance_km,
                reverse=not opts.ascending
            )

        return results

    def batch_add(self, objects: List[LocationObject]) -> Tuple[int, List[Exception]]:
        errors = []
        success_count = 0

        for obj in objects:
            try:
                self.add(obj)
                success_count += 1
            except Exception as e:
                errors.append(ValueError(f"object {obj.id}: {e}"))

        return success_count, errors

    def batch_update(self, objects: List[LocationObject]) -> Tuple[int, List[Exception]]:
        errors = []
        success_count = 0

        for obj in objects:
            try:
                self.update(obj)
                success_count += 1
            except Exception as e:
                errors.append(ValueError(f"object {obj.id}: {e}"))

        return success_count, errors

    def batch_remove(self, ids: List[str]) -> Tuple[int, List[Exception]]:
        errors = []
        success_count = 0

        for obj_id in ids:
            try:
                self.remove(obj_id)
                success_count += 1
            except Exception as e:
                errors.append(ValueError(f"object {obj_id}: {e}"))

        return success_count, errors

    def stats(self) -> IndexStats:
        with self._lock:
            return IndexStats(
                total_objects=self._stats.total_objects,
                query_count=self._stats.query_count,
                update_count=self._stats.update_count,
                grid_query_reduction=self._stats.grid_query_reduction
            )

    def grid_count(self, precision: int) -> int:
        with self._lock:
            grid = self._grids.get(precision)
            return len(grid) if grid else 0
