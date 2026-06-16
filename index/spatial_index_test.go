package index

import (
	"math"
	"math/rand"
	"testing"
	"time"

	"github.com/location-service/geohash"
)

func TestSpatialIndex_Add(t *testing.T) {
	idx := NewSpatialIndex()

	obj := &LocationObject{
		ID:  "test1",
		Lat: 39.9042,
		Lng: 116.4074,
		Data: map[string]interface{}{
			"name": "Beijing",
		},
		UpdatedAt: time.Now().UnixNano(),
	}

	err := idx.Add(obj)
	if err != nil {
		t.Fatalf("Add error: %v", err)
	}

	if idx.Stats().TotalObjects != 1 {
		t.Errorf("Expected 1 object, got %d", idx.Stats().TotalObjects)
	}

	got, exists := idx.Get("test1")
	if !exists {
		t.Fatal("Expected to find object")
	}
	if got.ID != obj.ID || got.Lat != obj.Lat || got.Lng != obj.Lng {
		t.Errorf("Got %+v, expected %+v", got, obj)
	}
}

func TestSpatialIndex_AddInvalid(t *testing.T) {
	idx := NewSpatialIndex()

	tests := []*LocationObject{
		nil,
		{ID: "", Lat: 39.9, Lng: 116.4},
		{ID: "test", Lat: 100, Lng: 116.4},
		{ID: "test", Lat: 39.9, Lng: 200},
	}

	for i, obj := range tests {
		err := idx.Add(obj)
		if err == nil {
			t.Errorf("Test %d: expected error for invalid object", i)
		}
	}
}

func TestSpatialIndex_Update(t *testing.T) {
	idx := NewSpatialIndex()

	obj := &LocationObject{
		ID:  "test1",
		Lat: 39.9042,
		Lng: 116.4074,
		Data: map[string]interface{}{"name": "Beijing"},
	}
	idx.Add(obj)

	obj2 := &LocationObject{
		ID:  "test1",
		Lat: 39.9100,
		Lng: 116.4100,
		Data: map[string]interface{}{"name": "Beijing Updated"},
	}
	err := idx.Update(obj2)
	if err != nil {
		t.Fatalf("Update error: %v", err)
	}

	got, _ := idx.Get("test1")
	if got.Lat != 39.9100 || got.Lng != 116.4100 {
		t.Errorf("Update failed: got (%f, %f), expected (39.91, 116.41)", got.Lat, got.Lng)
	}
	if got.Data["name"] != "Beijing Updated" {
		t.Errorf("Update data failed: got %v", got.Data)
	}
}

func TestSpatialIndex_Remove(t *testing.T) {
	idx := NewSpatialIndex()

	obj := &LocationObject{
		ID:  "test1",
		Lat: 39.9042,
		Lng: 116.4074,
	}
	idx.Add(obj)

	err := idx.Remove("test1")
	if err != nil {
		t.Fatalf("Remove error: %v", err)
	}

	_, exists := idx.Get("test1")
	if exists {
		t.Error("Expected object to be removed")
	}
	if idx.Stats().TotalObjects != 0 {
		t.Errorf("Expected 0 objects, got %d", idx.Stats().TotalObjects)
	}
}

func TestSpatialIndex_QueryNearby(t *testing.T) {
	idx := NewSpatialIndex()

	centerLat, centerLng := 39.9042, 116.4074

	locations := []struct {
		ID     string
		Lat    float64
		Lng    float64
	}{
		{"close1", 39.9043, 116.4075},
		{"close2", 39.9041, 116.4073},
		{"far1", 39.9142, 116.4174},
		{"far2", 39.8942, 116.3974},
	}

	for _, loc := range locations {
		idx.Add(&LocationObject{
			ID:  loc.ID,
			Lat: loc.Lat,
			Lng: loc.Lng,
		})
	}

	opts := QueryOptions{
		RadiusKm:  0.5,
		Limit:     10,
		Offset:    0,
		SortBy:    "distance",
		Ascending: true,
	}

	results, total, err := idx.QueryNearby(centerLat, centerLng, opts)
	if err != nil {
		t.Fatalf("QueryNearby error: %v", err)
	}

	if total < 2 {
		t.Errorf("Expected at least 2 results within 0.5km, got %d", total)
	}

	if len(results) != total {
		t.Errorf("Expected %d results, got %d", total, len(results))
	}

	for i := 1; i < len(results); i++ {
		if results[i].DistanceKm < results[i-1].DistanceKm {
			t.Error("Results not sorted by distance ascending")
		}
	}
}

func TestSpatialIndex_QueryRect(t *testing.T) {
	idx := NewSpatialIndex()

	for i := 0; i < 20; i++ {
		idx.Add(&LocationObject{
			ID:  string(rune('A' + i)),
			Lat: 39.90 + float64(i)*0.001,
			Lng: 116.40 + float64(i)*0.001,
		})
	}

	bbox := geohash.BoundingBox{
		MinLat: 39.905, MaxLat: 39.910,
		MinLng: 116.405, MaxLng: 116.410,
	}

	opts := QueryOptions{
		Limit:  100,
		Offset: 0,
	}

	results, total, err := idx.QueryRect(bbox, opts)
	if err != nil {
		t.Fatalf("QueryRect error: %v", err)
	}

	if total < 5 {
		t.Errorf("Expected at least 5 results in rect, got %d", total)
	}

	for _, r := range results {
		if r.Object.Lat < bbox.MinLat || r.Object.Lat > bbox.MaxLat ||
			r.Object.Lng < bbox.MinLng || r.Object.Lng > bbox.MaxLng {
			t.Errorf("Result %s outside query bounds", r.Object.ID)
		}
	}
}

func TestSpatialIndex_QueryNearestNeighbor(t *testing.T) {
	idx := NewSpatialIndex()

	centerLat, centerLng := 39.9042, 116.4074

	idx.Add(&LocationObject{ID: "nearest", Lat: 39.9043, Lng: 116.4075})
	idx.Add(&LocationObject{ID: "far1", Lat: 39.9100, Lng: 116.4100})
	idx.Add(&LocationObject{ID: "far2", Lat: 39.9200, Lng: 116.4200})

	results, err := idx.QueryNearestNeighbor(centerLat, centerLng, 1, 5.0)
	if err != nil {
		t.Fatalf("QueryNearestNeighbor error: %v", err)
	}

	if len(results) != 1 {
		t.Errorf("Expected 1 result, got %d", len(results))
	}

	if results[0].Object.ID != "nearest" {
		t.Errorf("Expected 'nearest' as nearest, got %s", results[0].Object.ID)
	}
}

func TestSpatialIndex_Pagination(t *testing.T) {
	idx := NewSpatialIndex()

	for i := 0; i < 25; i++ {
		idx.Add(&LocationObject{
			ID:  string(rune('A' + i)),
			Lat: 39.9042 + float64(i)*0.0001,
			Lng: 116.4074 + float64(i)*0.0001,
		})
	}

	opts := QueryOptions{
		RadiusKm:  10.0,
		Limit:     10,
		Offset:    10,
		SortBy:    "distance",
		Ascending: true,
	}

	results, total, err := idx.QueryNearby(39.9042, 116.4074, opts)
	if err != nil {
		t.Fatalf("QueryNearby error: %v", err)
	}

	if total != 25 {
		t.Errorf("Expected 25 total results, got %d", total)
	}
	if len(results) != 10 {
		t.Errorf("Expected 10 results on page 2, got %d", len(results))
	}

	opts.Offset = 20
	results2, _, _ := idx.QueryNearby(39.9042, 116.4074, opts)
	if len(results2) != 5 {
		t.Errorf("Expected 5 results on page 3, got %d", len(results2))
	}
}

func TestSpatialIndex_BoundaryEdge(t *testing.T) {
	idx := NewSpatialIndex()

	hash := geohash.Encode(39.9042, 116.4074, 6)
	_, bbox, _ := geohash.Decode(hash)

	idx.Add(&LocationObject{
		ID:  "inside",
		Lat: (bbox.MinLat + bbox.MaxLat) / 2,
		Lng: (bbox.MinLng + bbox.MaxLng) / 2,
	})

	idx.Add(&LocationObject{
		ID:  "edge_north",
		Lat: bbox.MaxLat + 0.00001,
		Lng: (bbox.MinLng + bbox.MaxLng) / 2,
	})
	idx.Add(&LocationObject{
		ID:  "edge_east",
		Lat: (bbox.MinLat + bbox.MaxLat) / 2,
		Lng: bbox.MaxLng + 0.00001,
	})

	opts := QueryOptions{
		RadiusKm:     0.5,
		Limit:        10,
		UseGridCheck: true,
	}

	centerLat := (bbox.MinLat + bbox.MaxLat) / 2
	centerLng := (bbox.MinLng + bbox.MaxLng) / 2

	results, total, _ := idx.QueryNearby(centerLat, centerLng, opts)

	if total < 3 {
		t.Errorf("Boundary edge test: expected at least 3 results, got %d. Edge objects might not be found in adjacent grids.", total)
	}

	found := map[string]bool{}
	for _, r := range results {
		found[r.Object.ID] = true
	}

	for _, id := range []string{"inside", "edge_north", "edge_east"} {
		if !found[id] {
			t.Errorf("Boundary edge test: expected to find %s, but it was not returned", id)
		}
	}
}

func TestSpatialIndex_MovingObject(t *testing.T) {
	idx := NewSpatialIndex()

	obj := &LocationObject{
		ID:  "car1",
		Lat: 39.9042,
		Lng: 116.4074,
	}
	idx.Add(obj)

	initialHash := geohash.Encode(obj.Lat, obj.Lng, 6)

	for i := 0; i < 10; i++ {
		obj.Lat += 0.0001
		obj.Lng += 0.0001
		err := idx.Update(obj)
		if err != nil {
			t.Fatalf("Update moving object error: %v", err)
		}
	}

	finalHash := geohash.Encode(obj.Lat, obj.Lng, 6)

	if initialHash != finalHash {
		t.Logf("Object moved from geohash %s to %s", initialHash, finalHash)
	}

	opts := QueryOptions{
		RadiusKm: 0.5,
		Limit:    10,
	}
	results, _, _ := idx.QueryNearby(obj.Lat, obj.Lng, opts)
	if len(results) != 1 || results[0].Object.ID != "car1" {
		t.Error("Should find the moved object at its new location")
	}
}

func TestSpatialIndex_LargeDataset(t *testing.T) {
	idx := NewSpatialIndex()

	r := rand.New(rand.NewSource(42))
	centerLat, centerLng := 39.9042, 116.4074

	for i := 0; i < 1000; i++ {
		lat := centerLat + (r.Float64()-0.5)*0.2
		lng := centerLng + (r.Float64()-0.5)*0.2
		idx.Add(&LocationObject{
			ID:  string(rune('A'+i%26)) + string(rune('A'+i/26%26)) + string(rune('0'+i%10)),
			Lat: lat,
			Lng: lng,
		})
	}

	stats := idx.Stats()
	if stats.TotalObjects != 1000 {
		t.Errorf("Expected 1000 objects, got %d", stats.TotalObjects)
	}

	start := time.Now()
	opts := QueryOptions{
		RadiusKm:  1.0,
		Limit:     100,
		SortBy:    "distance",
		Ascending: true,
	}
	results, total, err := idx.QueryNearby(centerLat, centerLng, opts)
	elapsed := time.Since(start)

	if err != nil {
		t.Fatalf("Query error: %v", err)
	}

	stats = idx.Stats()
	t.Logf("Query returned %d/%d results in %v", len(results), total, elapsed)
	t.Logf("Grid query reduction: %.2f%%", stats.GridQueryReduction*100)

	if stats.GridQueryReduction < 0.8 {
		t.Errorf("Grid query reduction should be > 80%%, got %.2f%%", stats.GridQueryReduction*100)
	}

	for i := 1; i < len(results); i++ {
		if results[i].DistanceKm < results[i-1].DistanceKm {
			t.Error("Results not properly sorted")
		}
	}
}

func TestSpatialIndex_BatchOperations(t *testing.T) {
	idx := NewSpatialIndex()

	objects := make([]*LocationObject, 100)
	for i := 0; i < 100; i++ {
		objects[i] = &LocationObject{
			ID:  string(rune('A' + i/10)) + string(rune('0' + i%10)),
			Lat: 39.9 + float64(i)*0.001,
			Lng: 116.4 + float64(i)*0.001,
		}
	}

	success, errors := idx.BatchAdd(objects)
	if success != 100 || len(errors) != 0 {
		t.Errorf("BatchAdd: expected 100 successes, got %d successes, %d errors", success, len(errors))
	}

	for i := 0; i < 50; i++ {
		objects[i].Lat += 0.0001
	}
	success, errors = idx.BatchUpdate(objects[:50])
	if success != 50 || len(errors) != 0 {
		t.Errorf("BatchUpdate: expected 50 successes, got %d successes, %d errors", success, len(errors))
	}

	ids := make([]string, 25)
	for i := 0; i < 25; i++ {
		ids[i] = objects[i].ID
	}
	success, errors = idx.BatchRemove(ids)
	if success != 25 || len(errors) != 0 {
		t.Errorf("BatchRemove: expected 25 successes, got %d successes, %d errors", success, len(errors))
	}

	if idx.Stats().TotalObjects != 75 {
		t.Errorf("Expected 75 objects after batch operations, got %d", idx.Stats().TotalObjects)
	}
}

func TestSpatialIndex_NearestExpansion(t *testing.T) {
	idx := NewSpatialIndex()

	idx.Add(&LocationObject{ID: "far", Lat: 39.95, Lng: 116.45})

	results, err := idx.QueryNearestNeighbor(39.9042, 116.4074, 1, 1.0)
	if err != nil {
		t.Fatalf("QueryNearestNeighbor error: %v", err)
	}

	if len(results) == 0 {
		t.Log("No results within 1km, expanding search radius...")
		results, err = idx.QueryNearestNeighbor(39.9042, 116.4074, 1, 10.0)
		if err != nil {
			t.Fatalf("Expanded query error: %v", err)
		}
	}

	if len(results) != 1 {
		t.Errorf("Expected to find 1 nearest neighbor after expansion, got %d", len(results))
	}
}

func TestSpatialIndex_PrecisionSelection(t *testing.T) {
	idx := NewSpatialIndex()

	for p := 4; p <= 12; p++ {
		gridCount := idx.GridCount(p)
		if gridCount != 0 {
			t.Errorf("Expected 0 grids at precision %d for empty index", p)
		}
	}

	idx.Add(&LocationObject{
		ID:  "test",
		Lat: 39.9042,
		Lng: 116.4074,
	})

	for p := 1; p <= 12; p++ {
		gridCount := idx.GridCount(p)
		if gridCount != 1 {
			t.Errorf("Expected 1 grid at precision %d, got %d", p, gridCount)
		}
	}
}
