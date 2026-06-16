package service

import (
	"fmt"
	"time"

	"github.com/location-service/geohash"
	"github.com/location-service/index"
)

type LocationService struct {
	idx *index.SpatialIndex
}

type Location struct {
	ID        string                 `json:"id"`
	Lat       float64                `json:"lat"`
	Lng       float64                `json:"lng"`
	Data      map[string]interface{} `json:"data,omitempty"`
	UpdatedAt int64                  `json:"updated_at"`
}

type NearbyQuery struct {
	Lat        float64 `json:"lat"`
	Lng        float64 `json:"lng"`
	RadiusKm   float64 `json:"radius_km"`
	Limit      int     `json:"limit"`
	Page       int     `json:"page"`
	SortBy     string  `json:"sort_by"`
	Ascending  bool    `json:"ascending"`
}

type RectQuery struct {
	MinLat    float64 `json:"min_lat"`
	MaxLat    float64 `json:"max_lat"`
	MinLng    float64 `json:"min_lng"`
	MaxLng    float64 `json:"max_lng"`
	Limit     int     `json:"limit"`
	Page      int     `json:"page"`
	SortBy    string  `json:"sort_by"`
	Ascending bool    `json:"ascending"`
}

type NearestQuery struct {
	Lat          float64 `json:"lat"`
	Lng          float64 `json:"lng"`
	K            int     `json:"k"`
	MaxRadiusKm  float64 `json:"max_radius_km"`
}

type QueryResponse struct {
	Results    []LocationResult `json:"results"`
	Total      int              `json:"total"`
	Page       int              `json:"page"`
	PageSize   int              `json:"page_size"`
	TotalPages int              `json:"total_pages"`
}

type LocationResult struct {
	Location   Location `json:"location"`
	DistanceKm float64  `json:"distance_km"`
	GridHash   string   `json:"grid_hash"`
}

type ServiceStats struct {
	TotalObjects      int64   `json:"total_objects"`
	QueryCount        int64   `json:"query_count"`
	UpdateCount       int64   `json:"update_count"`
	GridQueryReduction float64 `json:"grid_query_reduction"`
}

func NewLocationService() *LocationService {
	return &LocationService{
		idx: index.NewSpatialIndex(),
	}
}

func (s *LocationService) AddLocation(loc *Location) error {
	if loc == nil {
		return fmt.Errorf("location cannot be nil")
	}
	if loc.ID == "" {
		return fmt.Errorf("location id is required")
	}
	if loc.Lat < -90 || loc.Lat > 90 {
		return fmt.Errorf("latitude must be between -90 and 90")
	}
	if loc.Lng < -180 || loc.Lng > 180 {
		return fmt.Errorf("longitude must be between -180 and 180")
	}

	if loc.UpdatedAt == 0 {
		loc.UpdatedAt = time.Now().UnixNano()
	}

	obj := &index.LocationObject{
		ID:        loc.ID,
		Lat:       loc.Lat,
		Lng:       loc.Lng,
		Data:      loc.Data,
		UpdatedAt: loc.UpdatedAt,
	}

	return s.idx.Add(obj)
}

func (s *LocationService) UpdateLocation(loc *Location) error {
	if loc == nil || loc.ID == "" {
		return fmt.Errorf("location and id cannot be nil")
	}
	if loc.Lat < -90 || loc.Lat > 90 {
		return fmt.Errorf("latitude must be between -90 and 90, got %f", loc.Lat)
	}
	if loc.Lng < -180 || loc.Lng > 180 {
		return fmt.Errorf("longitude must be between -180 and 180, got %f", loc.Lng)
	}

	if loc.UpdatedAt == 0 {
		loc.UpdatedAt = time.Now().UnixNano()
	}

	obj := &index.LocationObject{
		ID:        loc.ID,
		Lat:       loc.Lat,
		Lng:       loc.Lng,
		Data:      loc.Data,
		UpdatedAt: loc.UpdatedAt,
	}

	return s.idx.Update(obj)
}

func (s *LocationService) DeleteLocation(id string) error {
	if id == "" {
		return fmt.Errorf("id is required")
	}
	return s.idx.Remove(id)
}

func (s *LocationService) GetLocation(id string) (*Location, bool) {
	obj, exists := s.idx.Get(id)
	if !exists {
		return nil, false
	}

	return &Location{
		ID:        obj.ID,
		Lat:       obj.Lat,
		Lng:       obj.Lng,
		Data:      obj.Data,
		UpdatedAt: obj.UpdatedAt,
	}, true
}

func (s *LocationService) GetAllLocations() []Location {
	objs := s.idx.GetAll()
	result := make([]Location, 0, len(objs))
	for _, obj := range objs {
		result = append(result, Location{
			ID:        obj.ID,
			Lat:       obj.Lat,
			Lng:       obj.Lng,
			Data:      obj.Data,
			UpdatedAt: obj.UpdatedAt,
		})
	}
	return result
}

func (s *LocationService) QueryNearby(query NearbyQuery) (*QueryResponse, error) {
	if query.RadiusKm <= 0 {
		query.RadiusKm = 1.0
	}
	if query.Limit <= 0 {
		query.Limit = 100
	}
	if query.Page <= 0 {
		query.Page = 1
	}

	opts := index.QueryOptions{
		RadiusKm:     query.RadiusKm,
		Limit:        query.Limit,
		Offset:       (query.Page - 1) * query.Limit,
		SortBy:       query.SortBy,
		Ascending:    query.Ascending,
		UseGridCheck: true,
	}

	results, total, err := s.idx.QueryNearby(query.Lat, query.Lng, opts)
	if err != nil {
		return nil, err
	}

	return s.buildResponse(results, total, query.Page, query.Limit), nil
}

func (s *LocationService) QueryRect(query RectQuery) (*QueryResponse, error) {
	if query.MinLat >= query.MaxLat {
		return nil, fmt.Errorf("min_lat must be less than max_lat")
	}
	if query.MinLng >= query.MaxLng {
		return nil, fmt.Errorf("min_lng must be less than max_lng")
	}
	if query.Limit <= 0 {
		query.Limit = 100
	}
	if query.Page <= 0 {
		query.Page = 1
	}

	bbox := geohash.BoundingBox{
		MinLat: query.MinLat,
		MaxLat: query.MaxLat,
		MinLng: query.MinLng,
		MaxLng: query.MaxLng,
	}

	opts := index.QueryOptions{
		Limit:     query.Limit,
		Offset:    (query.Page - 1) * query.Limit,
		SortBy:    query.SortBy,
		Ascending: query.Ascending,
	}

	results, total, err := s.idx.QueryRect(bbox, opts)
	if err != nil {
		return nil, err
	}

	return s.buildResponse(results, total, query.Page, query.Limit), nil
}

func (s *LocationService) QueryNearest(query NearestQuery) ([]LocationResult, error) {
	if query.K <= 0 {
		query.K = 1
	}
	if query.MaxRadiusKm <= 0 {
		query.MaxRadiusKm = 10.0
	}

	results, err := s.idx.QueryNearestNeighbor(query.Lat, query.Lng, query.K, query.MaxRadiusKm)
	if err != nil {
		return nil, err
	}

	locationResults := make([]LocationResult, 0, len(results))
	for _, r := range results {
		locationResults = append(locationResults, LocationResult{
			Location: Location{
				ID:        r.Object.ID,
				Lat:       r.Object.Lat,
				Lng:       r.Object.Lng,
				Data:      r.Object.Data,
				UpdatedAt: r.Object.UpdatedAt,
			},
			DistanceKm: r.DistanceKm,
			GridHash:   r.GridHash,
		})
	}

	return locationResults, nil
}

func (s *LocationService) BatchAdd(locations []*Location) (int, []error) {
	objs := make([]*index.LocationObject, 0, len(locations))
	for _, loc := range locations {
		if loc.UpdatedAt == 0 {
			loc.UpdatedAt = time.Now().UnixNano()
		}
		objs = append(objs, &index.LocationObject{
			ID:        loc.ID,
			Lat:       loc.Lat,
			Lng:       loc.Lng,
			Data:      loc.Data,
			UpdatedAt: loc.UpdatedAt,
		})
	}
	return s.idx.BatchAdd(objs)
}

func (s *LocationService) BatchUpdate(locations []*Location) (int, []error) {
	objs := make([]*index.LocationObject, 0, len(locations))
	for _, loc := range locations {
		if loc.UpdatedAt == 0 {
			loc.UpdatedAt = time.Now().UnixNano()
		}
		objs = append(objs, &index.LocationObject{
			ID:        loc.ID,
			Lat:       loc.Lat,
			Lng:       loc.Lng,
			Data:      loc.Data,
			UpdatedAt: loc.UpdatedAt,
		})
	}
	return s.idx.BatchUpdate(objs)
}

func (s *LocationService) BatchDelete(ids []string) (int, []error) {
	return s.idx.BatchRemove(ids)
}

func (s *LocationService) Stats() ServiceStats {
	stats := s.idx.Stats()
	return ServiceStats{
		TotalObjects:       stats.TotalObjects,
		QueryCount:         stats.QueryCount,
		UpdateCount:        stats.UpdateCount,
		GridQueryReduction: stats.GridQueryReduction,
	}
}

func (s *LocationService) GetGeohash(lat, lng float64, precision int) string {
	if precision <= 0 {
		precision = 12
	}
	return geohash.Encode(lat, lng, precision)
}

func (s *LocationService) DecodeGeohash(hash string) (Location, error) {
	ll, _, err := geohash.Decode(hash)
	if err != nil {
		return Location{}, err
	}
	return Location{
		Lat: ll.Lat,
		Lng: ll.Lng,
	}, nil
}

func (s *LocationService) Distance(lat1, lng1, lat2, lng2 float64) float64 {
	p1 := geohash.LatLng{Lat: lat1, Lng: lng1}
	p2 := geohash.LatLng{Lat: lat2, Lng: lng2}
	return geohash.DistanceHaversine(p1, p2)
}

func (s *LocationService) buildResponse(results []index.QueryResult, total, page, pageSize int) *QueryResponse {
	locationResults := make([]LocationResult, 0, len(results))
	for _, r := range results {
		locationResults = append(locationResults, LocationResult{
			Location: Location{
				ID:        r.Object.ID,
				Lat:       r.Object.Lat,
				Lng:       r.Object.Lng,
				Data:      r.Object.Data,
				UpdatedAt: r.Object.UpdatedAt,
			},
			DistanceKm: r.DistanceKm,
			GridHash:   r.GridHash,
		})
	}

	totalPages := total / pageSize
	if total%pageSize != 0 {
		totalPages++
	}

	return &QueryResponse{
		Results:    locationResults,
		Total:      total,
		Page:       page,
		PageSize:   pageSize,
		TotalPages: totalPages,
	}
}
