import math
from typing import Tuple, List, Optional

BASE32_CHARS = "0123456789bcdefghjkmnpqrstuvwxyz"
MAX_PRECISION = 12
EARTH_RADIUS_KM = 6371.0

BITS = [16, 8, 4, 2, 1]
BASE32_LOOKUP = {c: i for i, c in enumerate(BASE32_CHARS)}


class BoundingBox:
    def __init__(self, min_lat: float, max_lat: float, min_lng: float, max_lng: float):
        self.min_lat = min_lat
        self.max_lat = max_lat
        self.min_lng = min_lng
        self.max_lng = max_lng

    def contains(self, lat: float, lng: float) -> bool:
        return (self.min_lat <= lat <= self.max_lat and
                self.min_lng <= lng <= self.max_lng)

    def intersects(self, other: 'BoundingBox') -> bool:
        return not (self.max_lat < other.min_lat or self.min_lat > other.max_lat or
                    self.max_lng < other.min_lng or self.min_lng > other.max_lng)

    def center(self) -> Tuple[float, float]:
        return ((self.min_lat + self.max_lat) / 2,
                (self.min_lng + self.max_lng) / 2)

    def __repr__(self):
        return f"BoundingBox({self.min_lat}, {self.max_lat}, {self.min_lng}, {self.max_lng})"


def encode(lat: float, lng: float, precision: int = 12) -> str:
    if precision <= 0:
        precision = 12
    if precision > MAX_PRECISION:
        precision = MAX_PRECISION

    lat_range = [-90.0, 90.0]
    lng_range = [-180.0, 180.0]

    is_even_bit = True
    bit = 0
    ch = 0
    result = []

    while len(result) < precision:
        if is_even_bit:
            mid = (lng_range[0] + lng_range[1]) / 2
            if lng >= mid:
                ch |= BITS[bit]
                lng_range[0] = mid
            else:
                lng_range[1] = mid
        else:
            mid = (lat_range[0] + lat_range[1]) / 2
            if lat >= mid:
                ch |= BITS[bit]
                lat_range[0] = mid
            else:
                lat_range[1] = mid

        is_even_bit = not is_even_bit
        if bit < 4:
            bit += 1
        else:
            result.append(BASE32_CHARS[ch])
            bit = 0
            ch = 0

    return ''.join(result)


def decode(hash_str: str) -> Tuple[Tuple[float, float], BoundingBox]:
    hash_str = hash_str.lower()

    lat_range = [-90.0, 90.0]
    lng_range = [-180.0, 180.0]

    is_even_bit = True

    for c in hash_str:
        if c not in BASE32_LOOKUP:
            raise ValueError(f"Invalid geohash character: {c}")

        cd = BASE32_LOOKUP[c]

        for i in range(5):
            mask = BITS[i]
            if is_even_bit:
                mid = (lng_range[0] + lng_range[1]) / 2
                if cd & mask:
                    lng_range[0] = mid
                else:
                    lng_range[1] = mid
            else:
                mid = (lat_range[0] + lat_range[1]) / 2
                if cd & mask:
                    lat_range[0] = mid
                else:
                    lat_range[1] = mid
            is_even_bit = not is_even_bit

    lat = (lat_range[0] + lat_range[1]) / 2
    lng = (lng_range[0] + lng_range[1]) / 2
    bbox = BoundingBox(lat_range[0], lat_range[1], lng_range[0], lng_range[1])

    return (lat, lng), bbox


def get_neighbors(hash_str: str) -> List[str]:
    _, bbox = decode(hash_str)

    lat_delta = bbox.max_lat - bbox.min_lat
    lng_delta = bbox.max_lng - bbox.min_lng
    center_lat, center_lng = bbox.center()

    precision = len(hash_str)
    neighbors = []

    directions = [
        (-lat_delta, -lng_delta), (-lat_delta, 0), (-lat_delta, lng_delta),
        (0, -lng_delta),                         (0, lng_delta),
        (lat_delta, -lng_delta),  (lat_delta, 0),  (lat_delta, lng_delta),
    ]

    for d_lat, d_lng in directions:
        neighbor_lat = center_lat + d_lat
        neighbor_lng = center_lng + d_lng

        if neighbor_lat < -90 or neighbor_lat > 90:
            continue

        if neighbor_lng < -180:
            neighbor_lng += 360
        elif neighbor_lng > 180:
            neighbor_lng -= 360

        neighbor_hash = encode(neighbor_lat, neighbor_lng, precision)
        if neighbor_hash != hash_str:
            neighbors.append(neighbor_hash)

    return neighbors


def get_neighbors_including_self(hash_str: str) -> List[str]:
    neighbors = get_neighbors(hash_str)
    result = [hash_str]
    result.extend(neighbors)
    return result


def precision_for_radius(radius_km: float) -> int:
    errors = [
        2500.0, 630.0, 78.0, 19.5, 2.4, 0.61,
        0.076, 0.019, 0.0024, 0.0006, 0.000074, 0.000019
    ]

    for p in range(1, MAX_PRECISION + 1):
        if errors[p - 1] < radius_km:
            if p > 1:
                return p - 1
            return 1
    return MAX_PRECISION


def distance_haversine(lat1: float, lng1: float, lat2: float, lng2: float) -> float:
    lat1_rad = math.radians(lat1)
    lat2_rad = math.radians(lat2)
    lat_diff = math.radians(lat2 - lat1)
    lng_diff = math.radians(lng2 - lng1)

    a = (math.sin(lat_diff / 2) ** 2 +
         math.cos(lat1_rad) * math.cos(lat2_rad) *
         math.sin(lng_diff / 2) ** 2)

    c = 2 * math.atan2(math.sqrt(a), math.sqrt(1 - a))

    return EARTH_RADIUS_KM * c


def bounding_box_for_radius(lat: float, lng: float, radius_km: float) -> BoundingBox:
    lat_delta = radius_km / 111.0

    lat_rad = math.radians(lat)
    cos_lat = math.cos(lat_rad)
    lng_delta = radius_km / (111.0 * cos_lat) if cos_lat != 0 else lat_delta

    return BoundingBox(
        lat - lat_delta, lat + lat_delta,
        lng - lng_delta, lng + lng_delta
    )


DEFAULT_PRECISIONS = [
    {"precision": 1, "max_radius_km": 2500.0, "description": "全球级"},
    {"precision": 2, "max_radius_km": 630.0, "description": "大洲级"},
    {"precision": 3, "max_radius_km": 78.0, "description": "国家级"},
    {"precision": 4, "max_radius_km": 19.5, "description": "省级"},
    {"precision": 5, "max_radius_km": 2.4, "description": "城市级"},
    {"precision": 6, "max_radius_km": 0.61, "description": "区级"},
    {"precision": 7, "max_radius_km": 0.076, "description": "街道级"},
    {"precision": 8, "max_radius_km": 0.019, "description": "街区级"},
    {"precision": 9, "max_radius_km": 0.0024, "description": "建筑级"},
    {"precision": 10, "max_radius_km": 0.0006, "description": "房间级"},
    {"precision": 11, "max_radius_km": 0.000074, "description": "精确级"},
    {"precision": 12, "max_radius_km": 0.000019, "description": "亚米级"},
]
