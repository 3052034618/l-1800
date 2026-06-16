import json
from flask import Flask, request, jsonify
from flask_cors import CORS

from location_service import (
    LocationService, Location, NearbyQuery, RectQuery, NearestQuery
)

app = Flask(__name__)
CORS(app)

svc = LocationService()


def success_response(data=None, status=200):
    return jsonify({
        "success": True,
        "data": data
    }), status


def error_response(message, status=400):
    return jsonify({
        "success": False,
        "error": message
    }), status


@app.route('/api/locations', methods=['POST'])
def add_location():
    try:
        data = request.get_json()
        loc = Location(
            id=data.get('id', ''),
            lat=data.get('lat', 0),
            lng=data.get('lng', 0),
            data=data.get('data', {})
        )
        svc.add_location(loc)
        return success_response({
            "id": loc.id,
            "lat": loc.lat,
            "lng": loc.lng,
            "data": loc.data,
            "updated_at": loc.updated_at
        }, 201)
    except Exception as e:
        return error_response(str(e))


@app.route('/api/locations', methods=['GET'])
def list_locations():
    locations = svc.get_all_locations()
    return success_response([
        {
            "id": loc.id,
            "lat": loc.lat,
            "lng": loc.lng,
            "data": loc.data,
            "updated_at": loc.updated_at
        }
        for loc in locations
    ])


@app.route('/api/locations/<loc_id>', methods=['GET'])
def get_location(loc_id):
    loc = svc.get_location(loc_id)
    if loc is None:
        return error_response("location not found", 404)
    return success_response({
        "id": loc.id,
        "lat": loc.lat,
        "lng": loc.lng,
        "data": loc.data,
        "updated_at": loc.updated_at
    })


@app.route('/api/locations/<loc_id>', methods=['PUT'])
def update_location(loc_id):
    try:
        data = request.get_json()
        loc = Location(
            id=loc_id,
            lat=data.get('lat', 0),
            lng=data.get('lng', 0),
            data=data.get('data', {})
        )
        svc.update_location(loc)
        return success_response({
            "id": loc.id,
            "lat": loc.lat,
            "lng": loc.lng,
            "data": loc.data,
            "updated_at": loc.updated_at
        })
    except Exception as e:
        return error_response(str(e))


@app.route('/api/locations/<loc_id>', methods=['DELETE'])
def delete_location(loc_id):
    try:
        svc.delete_location(loc_id)
        return success_response({"status": "deleted", "id": loc_id})
    except Exception as e:
        return error_response(str(e))


@app.route('/api/locations/batch', methods=['POST'])
def batch_add():
    try:
        data = request.get_json()
        locations = []
        for item in data:
            locations.append(Location(
                id=item.get('id', ''),
                lat=item.get('lat', 0),
                lng=item.get('lng', 0),
                data=item.get('data', {})
            ))
        success, errors = svc.batch_add(locations)
        result = {
            "success_count": success,
            "error_count": len(errors)
        }
        if errors:
            result["errors"] = [str(e) for e in errors]
        return success_response(result)
    except Exception as e:
        return error_response(str(e))


@app.route('/api/locations/batch', methods=['PUT'])
def batch_update():
    try:
        data = request.get_json()
        locations = []
        for item in data:
            locations.append(Location(
                id=item.get('id', ''),
                lat=item.get('lat', 0),
                lng=item.get('lng', 0),
                data=item.get('data', {})
            ))
        success, errors = svc.batch_update(locations)
        result = {
            "success_count": success,
            "error_count": len(errors)
        }
        if errors:
            result["errors"] = [str(e) for e in errors]
        return success_response(result)
    except Exception as e:
        return error_response(str(e))


@app.route('/api/locations/batch', methods=['DELETE'])
def batch_delete():
    try:
        ids = request.get_json()
        success, errors = svc.batch_delete(ids)
        result = {
            "success_count": success,
            "error_count": len(errors)
        }
        if errors:
            result["errors"] = [str(e) for e in errors]
        return success_response(result)
    except Exception as e:
        return error_response(str(e))


def parse_nearby_query():
    if request.method == 'POST' and request.is_json:
        data = request.get_json()
        has_lat = 'lat' in data
        has_lng = 'lng' in data
        return NearbyQuery(
            lat=data.get('lat', 0),
            lng=data.get('lng', 0),
            radius_km=data.get('radius_km', 1.0),
            limit=data.get('limit', 100),
            page=data.get('page', 1),
            sort_by=data.get('sort_by', 'distance'),
            ascending=data.get('ascending', True)
        ), has_lat and has_lng
    has_lat = 'lat' in request.args
    has_lng = 'lng' in request.args
    return NearbyQuery(
        lat=float(request.args.get('lat', 0)),
        lng=float(request.args.get('lng', 0)),
        radius_km=float(request.args.get('radius_km', 1.0)),
        limit=int(request.args.get('limit', 100)),
        page=int(request.args.get('page', 1)),
        sort_by=request.args.get('sort_by', 'distance'),
        ascending=request.args.get('ascending', 'true').lower() != 'false'
    ), has_lat and has_lng


@app.route('/api/query/nearby', methods=['GET', 'POST'])
def query_nearby():
    try:
        query, has_coords = parse_nearby_query()
        if not has_coords:
            return error_response("lat and lng are required")

        result = svc.query_nearby(query)
        return success_response({
            "results": [
                {
                    "location": {
                        "id": r.location.id,
                        "lat": r.location.lat,
                        "lng": r.location.lng,
                        "data": r.location.data,
                        "updated_at": r.location.updated_at
                    },
                    "distance_km": r.distance_km,
                    "grid_hash": r.grid_hash
                }
                for r in result.results
            ],
            "total": result.total,
            "page": result.page,
            "page_size": result.page_size,
            "total_pages": result.total_pages
        })
    except Exception as e:
        return error_response(str(e))


def parse_rect_query():
    if request.method == 'POST' and request.is_json:
        data = request.get_json()
        return RectQuery(
            min_lat=data.get('min_lat', 0),
            max_lat=data.get('max_lat', 0),
            min_lng=data.get('min_lng', 0),
            max_lng=data.get('max_lng', 0),
            limit=data.get('limit', 100),
            page=data.get('page', 1),
            sort_by=data.get('sort_by', 'distance'),
            ascending=data.get('ascending', True)
        )
    return RectQuery(
        min_lat=float(request.args.get('min_lat', 0)),
        max_lat=float(request.args.get('max_lat', 0)),
        min_lng=float(request.args.get('min_lng', 0)),
        max_lng=float(request.args.get('max_lng', 0)),
        limit=int(request.args.get('limit', 100)),
        page=int(request.args.get('page', 1)),
        sort_by=request.args.get('sort_by', 'distance'),
        ascending=request.args.get('ascending', 'true').lower() != 'false'
    )


@app.route('/api/query/rect', methods=['GET', 'POST'])
def query_rect():
    try:
        query = parse_rect_query()
        result = svc.query_rect(query)
        return success_response({
            "results": [
                {
                    "location": {
                        "id": r.location.id,
                        "lat": r.location.lat,
                        "lng": r.location.lng,
                        "data": r.location.data,
                        "updated_at": r.location.updated_at
                    },
                    "distance_km": r.distance_km,
                    "grid_hash": r.grid_hash
                }
                for r in result.results
            ],
            "total": result.total,
            "page": result.page,
            "page_size": result.page_size,
            "total_pages": result.total_pages
        })
    except Exception as e:
        return error_response(str(e))


def parse_nearest_query():
    if request.method == 'POST' and request.is_json:
        data = request.get_json()
        has_lat = 'lat' in data
        has_lng = 'lng' in data
        return NearestQuery(
            lat=data.get('lat', 0),
            lng=data.get('lng', 0),
            k=data.get('k', 1),
            max_radius_km=data.get('max_radius_km', 10.0)
        ), has_lat and has_lng
    has_lat = 'lat' in request.args
    has_lng = 'lng' in request.args
    return NearestQuery(
        lat=float(request.args.get('lat', 0)),
        lng=float(request.args.get('lng', 0)),
        k=int(request.args.get('k', 1)),
        max_radius_km=float(request.args.get('max_radius_km', 10.0))
    ), has_lat and has_lng


@app.route('/api/query/nearest', methods=['GET', 'POST'])
def query_nearest():
    try:
        query, has_coords = parse_nearest_query()
        if not has_coords:
            return error_response("lat and lng are required")

        results = svc.query_nearest(query)
        return success_response([
            {
                "location": {
                    "id": r.location.id,
                    "lat": r.location.lat,
                    "lng": r.location.lng,
                    "data": r.location.data,
                    "updated_at": r.location.updated_at
                },
                "distance_km": r.distance_km,
                "grid_hash": r.grid_hash
            }
            for r in results
        ])
    except Exception as e:
        return error_response(str(e))


@app.route('/api/stats', methods=['GET'])
def get_stats():
    stats = svc.stats()
    return success_response({
        "total_objects": stats.total_objects,
        "query_count": stats.query_count,
        "update_count": stats.update_count,
        "grid_query_reduction": stats.grid_query_reduction
    })


@app.route('/api/geohash', methods=['GET'])
def get_geohash():
    try:
        lat = float(request.args.get('lat', 0))
        lng = float(request.args.get('lng', 0))
        precision = int(request.args.get('precision', 12))
        hash_str = svc.get_geohash(lat, lng, precision)
        return success_response({
            "geohash": hash_str,
            "precision": len(hash_str),
            "lat": lat,
            "lng": lng
        })
    except Exception as e:
        return error_response(str(e))


@app.route('/api/geohash/<hash_str>', methods=['GET'])
def decode_geohash(hash_str):
    try:
        loc = svc.decode_geohash(hash_str)
        return success_response({
            "geohash": hash_str,
            "lat": loc.lat,
            "lng": loc.lng
        })
    except Exception as e:
        return error_response(str(e))


@app.route('/api/distance', methods=['GET'])
def get_distance():
    try:
        lat1 = float(request.args.get('lat1', 0))
        lng1 = float(request.args.get('lng1', 0))
        lat2 = float(request.args.get('lat2', 0))
        lng2 = float(request.args.get('lng2', 0))
        dist = svc.distance(lat1, lng1, lat2, lng2)
        return success_response({
            "distance_km": dist,
            "point1": {"lat": lat1, "lng": lng1},
            "point2": {"lat": lat2, "lng": lng2}
        })
    except Exception as e:
        return error_response(str(e))


@app.route('/', methods=['GET'])
def root():
    return success_response({
        "name": "Location Service API",
        "version": "1.0.0",
        "description": "Geohash-based spatial index service",
        "endpoints": {
            "locations": {
                "POST /api/locations": "Add location",
                "GET /api/locations": "List all locations",
                "GET /api/locations/{id}": "Get location by ID",
                "PUT /api/locations/{id}": "Update location",
                "DELETE /api/locations/{id}": "Delete location",
                "POST /api/locations/batch": "Batch add",
                "PUT /api/locations/batch": "Batch update",
                "DELETE /api/locations/batch": "Batch delete"
            },
            "queries": {
                "GET/POST /api/query/nearby": "Query nearby by radius",
                "GET/POST /api/query/rect": "Query by rectangle",
                "GET/POST /api/query/nearest": "Query K nearest neighbors"
            },
            "utilities": {
                "GET /api/stats": "Service statistics",
                "GET /api/geohash?lat=&lng=": "Get geohash for point",
                "GET /api/geohash/{hash}": "Decode geohash",
                "GET /api/distance": "Calculate distance between two points"
            }
        }
    })


if __name__ == '__main__':
    print("""
========================================
  Location Service Server Starting
========================================
  Geohash-based Spatial Index Service

  Endpoints:
  POST   /api/locations           - Add location
  GET    /api/locations           - List all locations
  GET    /api/locations/{id}      - Get location by ID
  PUT    /api/locations/{id}      - Update location
  DELETE /api/locations/{id}      - Delete location

  POST   /api/locations/batch     - Batch add
  PUT    /api/locations/batch     - Batch update
  DELETE /api/locations/batch     - Batch delete

  GET/POST /api/query/nearby      - Query nearby by radius
  GET/POST /api/query/rect        - Query by rectangle
  GET/POST /api/query/nearest     - Query K nearest neighbors

  GET    /api/stats               - Service statistics
  GET    /api/geohash?lat=&lng=   - Get geohash for point
  GET    /api/geohash/{hash}      - Decode geohash
  GET    /api/distance            - Calculate distance

  Server running on http://localhost:8080
========================================
    """)
    app.run(host='0.0.0.0', port=8080, debug=True)
