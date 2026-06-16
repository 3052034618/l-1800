package index

import (
	"fmt"
	"sort"
	"sync"

	"github.com/location-service/geohash"
)

type LocationObject struct {
	ID        string
	Lat       float64
	Lng       float64
	Data      map[string]interface{}
	UpdatedAt int64
}

type IndexPrecision struct {
	Precision    int
	MaxRadiusKm  float64
	Description  string
}

var DefaultPrecisions = []IndexPrecision{
	{Precision: 1, MaxRadiusKm: 2500.0, Description: "全球级"},
	{Precision: 2, MaxRadiusKm: 630.0, Description: "大洲级"},
	{Precision: 3, MaxRadiusKm: 78.0, Description: "国家级"},
	{Precision: 4, MaxRadiusKm: 19.5, Description: "省级"},
	{Precision: 5, MaxRadiusKm: 2.4, Description: "城市级"},
	{Precision: 6, MaxRadiusKm: 0.61, Description: "区级"},
	{Precision: 7, MaxRadiusKm: 0.076, Description: "街道级"},
	{Precision: 8, MaxRadiusKm: 0.019, Description: "街区级"},
	{Precision: 9, MaxRadiusKm: 0.0024, Description: "建筑级"},
	{Precision: 10, MaxRadiusKm: 0.0006, Description: "房间级"},
	{Precision: 11, MaxRadiusKm: 0.000074, Description: "精确级"},
	{Precision: 12, MaxRadiusKm: 0.000019, Description: "亚米级"},
}

type GridMap map[string]map[string]*LocationObject

type SpatialIndex struct {
	mu          sync.RWMutex
	precisions  []int
	grids       map[int]GridMap
	objectStore map[string]*LocationObject
	stat        *IndexStats
}

type IndexStats struct {
	TotalObjects      int64
	QueryCount        int64
	UpdateCount       int64
	GridQueryReduction float64
}

func NewSpatialIndex() *SpatialIndex {
	precisions := make([]int, 0, len(DefaultPrecisions))
	for _, p := range DefaultPrecisions {
		precisions = append(precisions, p.Precision)
	}

	grids := make(map[int]GridMap)
	for _, p := range precisions {
		grids[p] = make(GridMap)
	}

	return &SpatialIndex{
		precisions:  precisions,
		grids:       grids,
		objectStore: make(map[string]*LocationObject),
		stat:        &IndexStats{},
	}
}

func (si *SpatialIndex) Add(obj *LocationObject) error {
	if obj == nil || obj.ID == "" {
		return fmt.Errorf("invalid location object: %v", obj)
	}
	if obj.Lat < -90 || obj.Lat > 90 || obj.Lng < -180 || obj.Lng > 180 {
		return fmt.Errorf("invalid coordinates: lat=%f, lng=%f", obj.Lat, obj.Lng)
	}

	si.mu.Lock()
	defer si.mu.Unlock()

	if _, exists := si.objectStore[obj.ID]; exists {
		return si.updateLocked(obj)
	}

	return si.addLocked(obj)
}

func (si *SpatialIndex) insertIntoGridsLocked(obj *LocationObject) {
	for _, p := range si.precisions {
		hash := geohash.Encode(obj.Lat, obj.Lng, p)
		grid, ok := si.grids[p]
		if !ok {
			grid = make(GridMap)
			si.grids[p] = grid
		}
		if grid[hash] == nil {
			grid[hash] = make(map[string]*LocationObject)
		}
		grid[hash][obj.ID] = obj
	}
}

func (si *SpatialIndex) addLocked(obj *LocationObject) error {
	si.objectStore[obj.ID] = obj
	si.insertIntoGridsLocked(obj)
	si.stat.TotalObjects++
	si.stat.UpdateCount++
	return nil
}

func (si *SpatialIndex) Update(obj *LocationObject) error {
	if obj == nil || obj.ID == "" {
		return fmt.Errorf("invalid location object: %v", obj)
	}
	if obj.Lat < -90 || obj.Lat > 90 || obj.Lng < -180 || obj.Lng > 180 {
		return fmt.Errorf("invalid coordinates: lat=%f, lng=%f", obj.Lat, obj.Lng)
	}

	si.mu.Lock()
	defer si.mu.Unlock()

	if _, exists := si.objectStore[obj.ID]; !exists {
		return fmt.Errorf("object not found: %s", obj.ID)
	}

	return si.updateLocked(obj)
}

func (si *SpatialIndex) updateLocked(obj *LocationObject) error {
	oldObj := si.objectStore[obj.ID]

	if oldObj.Lat != obj.Lat || oldObj.Lng != obj.Lng {
		si.removeFromGridsLocked(oldObj)
		si.objectStore[obj.ID] = obj
		si.insertIntoGridsLocked(obj)
	} else {
		si.objectStore[obj.ID] = obj
	}

	si.stat.UpdateCount++
	return nil
}

func (si *SpatialIndex) Remove(id string) error {
	si.mu.Lock()
	defer si.mu.Unlock()

	obj, exists := si.objectStore[id]
	if !exists {
		return fmt.Errorf("object not found: %s", id)
	}

	si.removeFromGridsLocked(obj)
	delete(si.objectStore, id)
	si.stat.TotalObjects--
	si.stat.UpdateCount++

	return nil
}

func (si *SpatialIndex) removeFromGridsLocked(obj *LocationObject) {
	for _, p := range si.precisions {
		hash := geohash.Encode(obj.Lat, obj.Lng, p)
		if grid, ok := si.grids[p]; ok {
			if cell, ok := grid[hash]; ok {
				delete(cell, obj.ID)
				if len(cell) == 0 {
					delete(grid, hash)
				}
			}
		}
	}
}

func (si *SpatialIndex) Get(id string) (*LocationObject, bool) {
	si.mu.RLock()
	defer si.mu.RUnlock()

	obj, exists := si.objectStore[id]
	if !exists {
		return nil, false
	}

	clone := *obj
	clone.Data = make(map[string]interface{}, len(obj.Data))
	for k, v := range obj.Data {
		clone.Data[k] = v
	}

	return &clone, true
}

func (si *SpatialIndex) GetAll() []*LocationObject {
	si.mu.RLock()
	defer si.mu.RUnlock()

	result := make([]*LocationObject, 0, len(si.objectStore))
	for _, obj := range si.objectStore {
		clone := *obj
		clone.Data = make(map[string]interface{}, len(obj.Data))
		for k, v := range obj.Data {
			clone.Data[k] = v
		}
		result = append(result, &clone)
	}
	return result
}

type QueryResult struct {
	Object       *LocationObject
	DistanceKm   float64
	GridHash     string
	GridPrecision int
}

type QueryOptions struct {
	RadiusKm     float64
	Limit        int
	Offset       int
	SortBy       string
	Ascending    bool
	MinLat       float64
	MaxLat       float64
	MinLng       float64
	MaxLng       float64
	UseGridCheck bool
}

func (si *SpatialIndex) QueryNearby(lat, lng float64, opts QueryOptions) ([]QueryResult, int, error) {
	si.mu.RLock()
	defer si.mu.RUnlock()
	si.stat.QueryCount++

	if opts.RadiusKm <= 0 {
		opts.RadiusKm = 1.0
	}
	if opts.Limit <= 0 {
		opts.Limit = 100
	}
	if opts.SortBy == "" {
		opts.SortBy = "distance"
	}
	if opts.UseGridCheck == false {
		opts.UseGridCheck = true
	}

	precision := geohash.PrecisionForRadius(opts.RadiusKm)
	if precision < 4 {
		precision = 4
	}

	centerHash := geohash.Encode(lat, lng, precision)
	centerPoint := geohash.LatLng{Lat: lat, Lng: lng}

	var searchHashes []string
	if opts.UseGridCheck {
		hashes, err := geohash.GetNeighborsIncludingSelf(centerHash)
		if err != nil {
			return nil, 0, err
		}

		radiusBbox := geohash.BoundingBoxForRadius(lat, lng, opts.RadiusKm)
		expandedHashes := si.expandSearchHashes(hashes, radiusBbox, precision)
		searchHashes = expandedHashes
	} else {
		searchHashes = []string{centerHash}
	}

	candidates := si.collectCandidates(searchHashes, precision)

	totalExamined := len(candidates)
	si.stat.GridQueryReduction = 1.0 - float64(totalExamined)/float64(si.stat.TotalObjects+1)

	results := si.filterAndSortCandidates(candidates, centerPoint, opts)

	total := len(results)
	start := opts.Offset
	end := opts.Offset + opts.Limit
	if start > total {
		return []QueryResult{}, total, nil
	}
	if end > total {
		end = total
	}

	pagedResults := results[start:end]

	for _, r := range pagedResults {
		clone := *r.Object
		clone.Data = make(map[string]interface{}, len(r.Object.Data))
		for k, v := range r.Object.Data {
			clone.Data[k] = v
		}
		r.Object = &clone
	}

	return pagedResults, total, nil
}

func (si *SpatialIndex) QueryRect(bbox geohash.BoundingBox, opts QueryOptions) ([]QueryResult, int, error) {
	si.mu.RLock()
	defer si.mu.RUnlock()
	si.stat.QueryCount++

	if opts.Limit <= 0 {
		opts.Limit = 100
	}

	center := bbox.Center()
	diagDist := geohash.DistanceHaversine(
		geohash.LatLng{Lat: bbox.MinLat, Lng: bbox.MinLng},
		geohash.LatLng{Lat: bbox.MaxLat, Lng: bbox.MaxLng},
	)
	radiusKm := diagDist / 2

	precision := geohash.PrecisionForRadius(radiusKm)
	if precision < 4 {
		precision = 4
	}

	centerHash := geohash.Encode(center.Lat, center.Lng, precision)
	initialHashes, err := geohash.GetNeighborsIncludingSelf(centerHash)
	if err != nil {
		return nil, 0, err
	}

	searchHashes := si.expandSearchHashesForRect(initialHashes, bbox, precision)
	candidates := si.collectCandidates(searchHashes, precision)

	results := make([]QueryResult, 0, len(candidates))
	for _, obj := range candidates {
		p := geohash.LatLng{Lat: obj.Lat, Lng: obj.Lng}
		if bbox.Contains(p) {
			dist := geohash.DistanceHaversine(center, p)
			hash := geohash.Encode(obj.Lat, obj.Lng, precision)
			results = append(results, QueryResult{
				Object:       obj,
				DistanceKm:   dist,
				GridHash:     hash,
				GridPrecision: precision,
			})
		}
	}

	if opts.SortBy == "distance" {
		sort.Slice(results, func(i, j int) bool {
			if opts.Ascending {
				return results[i].DistanceKm < results[j].DistanceKm
			}
			return results[i].DistanceKm > results[j].DistanceKm
		})
	}

	total := len(results)
	start := opts.Offset
	end := opts.Offset + opts.Limit
	if start > total {
		return []QueryResult{}, total, nil
	}
	if end > total {
		end = total
	}

	pagedResults := results[start:end]

	for _, r := range pagedResults {
		clone := *r.Object
		clone.Data = make(map[string]interface{}, len(r.Object.Data))
		for k, v := range r.Object.Data {
			clone.Data[k] = v
		}
		r.Object = &clone
	}

	return pagedResults, total, nil
}

func (si *SpatialIndex) QueryNearestNeighbor(lat, lng float64, k int, maxRadiusKm float64) ([]QueryResult, error) {
	if k <= 0 {
		k = 1
	}

	opts := QueryOptions{
		RadiusKm:  maxRadiusKm,
		Limit:     k,
		Offset:    0,
		SortBy:    "distance",
		Ascending: true,
		UseGridCheck: true,
	}

	results, _, err := si.QueryNearby(lat, lng, opts)
	if err != nil {
		return nil, err
	}

	if len(results) < k && maxRadiusKm < 100 {
		opts.RadiusKm = maxRadiusKm * 2
		results, _, err = si.QueryNearby(lat, lng, opts)
		if err != nil {
			return nil, err
		}
	}

	if len(results) > k {
		results = results[:k]
	}

	return results, nil
}

func (si *SpatialIndex) expandSearchHashes(initialHashes []string, bbox geohash.BoundingBox, precision int) []string {
	visited := make(map[string]bool)
	queue := make([]string, 0, len(initialHashes))
	result := make([]string, 0, len(initialHashes))

	for _, h := range initialHashes {
		if !visited[h] {
			visited[h] = true
			queue = append(queue, h)
		}
	}

	for len(queue) > 0 {
		hash := queue[0]
		queue = queue[1:]

		_, hashBbox, err := geohash.Decode(hash)
		if err != nil {
			continue
		}

		if !hashBbox.Intersects(bbox) {
			continue
		}

		result = append(result, hash)

		neighbors, err := geohash.GetNeighbors(hash)
		if err != nil {
			continue
		}

		for _, neighbor := range neighbors {
			if !visited[neighbor] {
				visited[neighbor] = true
				queue = append(queue, neighbor)
			}
		}
	}

	return result
}

func (si *SpatialIndex) expandSearchHashesForRect(initialHashes []string, rect geohash.BoundingBox, precision int) []string {
	return si.expandSearchHashes(initialHashes, rect, precision)
}

func (si *SpatialIndex) collectCandidates(hashes []string, precision int) []*LocationObject {
	candidates := make([]*LocationObject, 0)
	seen := make(map[string]bool)

	grid, ok := si.grids[precision]
	if !ok {
		return candidates
	}

	for _, hash := range hashes {
		if cell, ok := grid[hash]; ok {
			for _, obj := range cell {
				if !seen[obj.ID] {
					seen[obj.ID] = true
					candidates = append(candidates, obj)
				}
			}
		}
	}

	return candidates
}

func (si *SpatialIndex) filterAndSortCandidates(
	candidates []*LocationObject,
	center geohash.LatLng,
	opts QueryOptions,
) []QueryResult {
	results := make([]QueryResult, 0, len(candidates))
	radiusBbox := geohash.BoundingBoxForRadius(center.Lat, center.Lng, opts.RadiusKm)

	for _, obj := range candidates {
		p := geohash.LatLng{Lat: obj.Lat, Lng: obj.Lng}

		if !radiusBbox.Contains(p) {
			continue
		}

		dist := geohash.DistanceHaversine(center, p)
		if dist <= opts.RadiusKm {
			hash := geohash.Encode(obj.Lat, obj.Lng, opts.RadiusKm > 0 ?
				geohash.PrecisionForRadius(opts.RadiusKm) : 6)
			results = append(results, QueryResult{
				Object:       obj,
				DistanceKm:   dist,
				GridHash:     hash,
				GridPrecision: geohash.PrecisionForRadius(opts.RadiusKm),
			})
		}
	}

	if opts.SortBy == "distance" {
		sort.Slice(results, func(i, j int) bool {
			if opts.Ascending {
				return results[i].DistanceKm < results[j].DistanceKm
			}
			return results[i].DistanceKm > results[j].DistanceKm
		})
	}

	return results
}

func (si *SpatialIndex) BatchAdd(objects []*LocationObject) (int, []error) {
	var errors []error
	successCount := 0

	for _, obj := range objects {
		if err := si.Add(obj); err != nil {
			errors = append(errors, fmt.Errorf("object %s: %w", obj.ID, err))
		} else {
			successCount++
		}
	}

	return successCount, errors
}

func (si *SpatialIndex) BatchUpdate(objects []*LocationObject) (int, []error) {
	var errors []error
	successCount := 0

	for _, obj := range objects {
		if err := si.Update(obj); err != nil {
			errors = append(errors, fmt.Errorf("object %s: %w", obj.ID, err))
		} else {
			successCount++
		}
	}

	return successCount, errors
}

func (si *SpatialIndex) BatchRemove(ids []string) (int, []error) {
	var errors []error
	successCount := 0

	for _, id := range ids {
		if err := si.Remove(id); err != nil {
			errors = append(errors, fmt.Errorf("object %s: %w", id, err))
		} else {
			successCount++
		}
	}

	return successCount, errors
}

func (si *SpatialIndex) Stats() IndexStats {
	si.mu.RLock()
	defer si.mu.RUnlock()

	return *si.stat
}

func (si *SpatialIndex) GridCount(precision int) int {
	si.mu.RLock()
	defer si.mu.RUnlock()

	if grid, ok := si.grids[precision]; ok {
		return len(grid)
	}
	return 0
}
