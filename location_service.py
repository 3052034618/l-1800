import time
from typing import Dict, List, Optional, Any, Tuple
from dataclasses import dataclass

import py_geohash as gh
from spatial_index import SpatialIndex, LocationObject, QueryResult, QueryOptions


@dataclass
class Location:
    id: str
    lat: float
    lng: float
    data: Dict[str, Any] = None
    updated_at: int = 0

    def __post_init__(self):
        if self.data is None:
            self.data = {}
        if self.updated_at == 0:
            self.updated_at = int(time.time_ns())


@dataclass
class NearbyQuery:
    lat: float
    lng: float
    radius_km: float = 1.0
    limit: int = 100
    page: int = 1
    sort_by: str = "distance"
    ascending: bool = True


@dataclass
class RectQuery:
    min_lat: float
    max_lat: float
    min_lng: float
    max_lng: float
    limit: int = 100
    page: int = 1
    sort_by: str = "distance"
    ascending: bool = True


@dataclass
class NearestQuery:
    lat: float
    lng: float
    k: int = 1
    max_radius_km: float = 10.0


@dataclass
class LocationResult:
    location: Location
    distance_km: float
    grid_hash: str


@dataclass
class QueryResponse:
    results: List[LocationResult]
    total: int
    page: int
    page_size: int
    total_pages: int


@dataclass
class ServiceStats:
    total_objects: int
    query_count: int
    update_count: int
    grid_query_reduction: float


class LocationService:
    def __init__(self):
        self._idx = SpatialIndex()

    def add_location(self, loc: Location) -> None:
        if loc is None:
            raise ValueError("location cannot be None")
        if loc.id == "":
            raise ValueError("location id is required")
        if loc.lat < -90 or loc.lat > 90:
            raise ValueError("latitude must be between -90 and 90")
        if loc.lng < -180 or loc.lng > 180:
            raise ValueError("longitude must be between -180 and 180")

        if loc.updated_at == 0:
            loc.updated_at = int(time.time_ns())

        obj = LocationObject(
            id=loc.id,
            lat=loc.lat,
            lng=loc.lng,
            data=loc.data,
            updated_at=loc.updated_at
        )

        self._idx.add(obj)

    def update_location(self, loc: Location) -> None:
        if loc is None or loc.id == "":
            raise ValueError("location and id cannot be None")
        if loc.lat < -90 or loc.lat > 90:
            raise ValueError(f"latitude must be between -90 and 90, got {loc.lat}")
        if loc.lng < -180 or loc.lng > 180:
            raise ValueError(f"longitude must be between -180 and 180, got {loc.lng}")

        if loc.updated_at == 0:
            loc.updated_at = int(time.time_ns())

        obj = LocationObject(
            id=loc.id,
            lat=loc.lat,
            lng=loc.lng,
            data=loc.data,
            updated_at=loc.updated_at
        )

        self._idx.update(obj)

    def delete_location(self, obj_id: str) -> None:
        if obj_id == "":
            raise ValueError("id is required")
        self._idx.remove(obj_id)

    def get_location(self, obj_id: str) -> Optional[Location]:
        obj = self._idx.get(obj_id)
        if obj is None:
            return None

        return Location(
            id=obj.id,
            lat=obj.lat,
            lng=obj.lng,
            data=dict(obj.data),
            updated_at=obj.updated_at
        )

    def get_all_locations(self) -> List[Location]:
        objs = self._idx.get_all()
        return [
            Location(
                id=obj.id,
                lat=obj.lat,
                lng=obj.lng,
                data=dict(obj.data),
                updated_at=obj.updated_at
            )
            for obj in objs
        ]

    def query_nearby(self, query: NearbyQuery) -> QueryResponse:
        if query.radius_km <= 0:
            query.radius_km = 1.0
        if query.limit <= 0:
            query.limit = 100
        if query.page <= 0:
            query.page = 1

        opts = QueryOptions(
            radius_km=query.radius_km,
            limit=query.limit,
            offset=(query.page - 1) * query.limit,
            sort_by=query.sort_by,
            ascending=query.ascending,
            use_grid_check=True
        )

        results, total = self._idx.query_nearby(query.lat, query.lng, opts)
        return self._build_response(results, total, query.page, query.limit)

    def query_rect(self, query: RectQuery) -> QueryResponse:
        if query.min_lat >= query.max_lat:
            raise ValueError("min_lat must be less than max_lat")
        if query.min_lng >= query.max_lng:
            raise ValueError("min_lng must be less than max_lng")
        if query.limit <= 0:
            query.limit = 100
        if query.page <= 0:
            query.page = 1

        bbox = gh.BoundingBox(
            query.min_lat, query.max_lat,
            query.min_lng, query.max_lng
        )

        opts = QueryOptions(
            limit=query.limit,
            offset=(query.page - 1) * query.limit,
            sort_by=query.sort_by,
            ascending=query.ascending
        )

        results, total = self._idx.query_rect(bbox, opts)
        return self._build_response(results, total, query.page, query.limit)

    def query_nearest(self, query: NearestQuery) -> List[LocationResult]:
        if query.k <= 0:
            query.k = 1
        if query.max_radius_km <= 0:
            query.max_radius_km = 10.0

        results = self._idx.query_nearest_neighbor(
            query.lat, query.lng, query.k, query.max_radius_km
        )

        return [
            LocationResult(
                location=Location(
                    id=r.object.id,
                    lat=r.object.lat,
                    lng=r.object.lng,
                    data=dict(r.object.data),
                    updated_at=r.object.updated_at
                ),
                distance_km=r.distance_km,
                grid_hash=r.grid_hash
            )
            for r in results
        ]

    def batch_add(self, locations: List[Location]) -> Tuple[int, List[Exception]]:
        objs = []
        for loc in locations:
            if loc.updated_at == 0:
                loc.updated_at = int(time.time_ns())
            objs.append(LocationObject(
                id=loc.id,
                lat=loc.lat,
                lng=loc.lng,
                data=loc.data,
                updated_at=loc.updated_at
            ))
        return self._idx.batch_add(objs)

    def batch_update(self, locations: List[Location]) -> Tuple[int, List[Exception]]:
        objs = []
        for loc in locations:
            if loc.updated_at == 0:
                loc.updated_at = int(time.time_ns())
            objs.append(LocationObject(
                id=loc.id,
                lat=loc.lat,
                lng=loc.lng,
                data=loc.data,
                updated_at=loc.updated_at
            ))
        return self._idx.batch_update(objs)

    def batch_delete(self, ids: List[str]) -> Tuple[int, List[Exception]]:
        return self._idx.batch_remove(ids)

    def stats(self) -> ServiceStats:
        s = self._idx.stats()
        return ServiceStats(
            total_objects=s.total_objects,
            query_count=s.query_count,
            update_count=s.update_count,
            grid_query_reduction=s.grid_query_reduction
        )

    def get_geohash(self, lat: float, lng: float, precision: int = 12) -> str:
        if precision <= 0:
            precision = 12
        return gh.encode(lat, lng, precision)

    def decode_geohash(self, hash_str: str) -> Location:
        (lat, lng), _ = gh.decode(hash_str)
        return Location(id="", lat=lat, lng=lng)

    def distance(self, lat1: float, lng1: float, lat2: float, lng2: float) -> float:
        return gh.distance_haversine(lat1, lng1, lat2, lng2)

    def _build_response(self, results: List[QueryResult],
                         total: int, page: int, page_size: int) -> QueryResponse:
        location_results = [
            LocationResult(
                location=Location(
                    id=r.object.id,
                    lat=r.object.lat,
                    lng=r.object.lng,
                    data=dict(r.object.data),
                    updated_at=r.object.updated_at
                ),
                distance_km=r.distance_km,
                grid_hash=r.grid_hash
            )
            for r in results
        ]

        total_pages = total // page_size
        if total % page_size != 0:
            total_pages += 1

        return QueryResponse(
            results=location_results,
            total=total,
            page=page,
            page_size=page_size,
            total_pages=total_pages
        )
