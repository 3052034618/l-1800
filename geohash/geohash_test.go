package geohash

import (
	"math"
	"testing"
)

func TestEncode(t *testing.T) {
	tests := []struct {
		lat       float64
		lng       float64
		precision int
		expected  string
	}{
		{39.9042, 116.4074, 6, "wx4g0b"},
		{39.9042, 116.4074, 8, "wx4g0bme"},
		{31.2304, 121.4737, 6, "wtw37q"},
		{0, 0, 12, "s00000000000"},
	}

	for _, tt := range tests {
		result := Encode(tt.lat, tt.lng, tt.precision)
		if result != tt.expected {
			t.Errorf("Encode(%f, %f, %d) = %s, expected %s",
				tt.lat, tt.lng, tt.precision, result, tt.expected)
		}
	}
}

func TestDecode(t *testing.T) {
	tests := []struct {
		hash      string
		expectedLat float64
		expectedLng float64
	}{
		{"wx4g0b", 39.904, 116.407},
		{"wtw37q", 31.230, 121.473},
	}

	for _, tt := range tests {
		ll, _, err := Decode(tt.hash)
		if err != nil {
			t.Errorf("Decode(%s) error: %v", tt.hash, err)
			continue
		}
		if math.Abs(ll.Lat-tt.expectedLat) > 0.01 {
			t.Errorf("Decode(%s) lat = %f, expected ~%f", tt.hash, ll.Lat, tt.expectedLat)
		}
		if math.Abs(ll.Lng-tt.expectedLng) > 0.01 {
			t.Errorf("Decode(%s) lng = %f, expected ~%f", tt.hash, ll.Lng, tt.expectedLng)
		}
	}
}

func TestGetNeighbors(t *testing.T) {
	hash := "wx4g0b"
	neighbors, err := GetNeighbors(hash)
	if err != nil {
		t.Fatalf("GetNeighbors error: %v", err)
	}

	if len(neighbors) == 0 {
		t.Error("expected neighbors, got none")
	}

	for _, n := range neighbors {
		if n == hash {
			t.Error("neighbors should not include self")
		}
		if len(n) != len(hash) {
			t.Errorf("neighbor %s has different precision than %s", n, hash)
		}
	}
}

func TestGetNeighborsIncludingSelf(t *testing.T) {
	hash := "wx4g0b"
	neighbors, err := GetNeighborsIncludingSelf(hash)
	if err != nil {
		t.Fatalf("GetNeighborsIncludingSelf error: %v", err)
	}

	foundSelf := false
	for _, n := range neighbors {
		if n == hash {
			foundSelf = true
			break
		}
	}
	if !foundSelf {
		t.Error("expected self in neighbors")
	}
}

func TestPrecisionForRadius(t *testing.T) {
	tests := []struct {
		radius     float64
		minExpected int
		maxExpected int
	}{
		{1.0, 5, 6},
		{5.0, 4, 5},
		{10.0, 4, 5},
		{50.0, 3, 4},
		{0.1, 7, 8},
		{0.001, 9, 10},
	}

	for _, tt := range tests {
		p := PrecisionForRadius(tt.radius)
		if p < tt.minExpected || p > tt.maxExpected {
			t.Errorf("PrecisionForRadius(%f) = %d, expected between %d and %d",
				tt.radius, p, tt.minExpected, tt.maxExpected)
		}
	}
}

func TestDistanceHaversine(t *testing.T) {
	beijing := LatLng{Lat: 39.9042, Lng: 116.4074}
	shanghai := LatLng{Lat: 31.2304, Lng: 121.4737}

	dist := DistanceHaversine(beijing, shanghai)
	expectedDist := 1067.0

	if math.Abs(dist-expectedDist) > 50 {
		t.Errorf("Distance between Beijing and Shanghai = %f km, expected ~%f km",
			dist, expectedDist)
	}

	p1 := LatLng{Lat: 0, Lng: 0}
	distZero := DistanceHaversine(p1, p1)
	if distZero != 0 {
		t.Errorf("Distance to self should be 0, got %f", distZero)
	}
}

func TestBoundingBoxForRadius(t *testing.T) {
	lat, lng := 39.9042, 116.4074
	radius := 1.0

	bbox := BoundingBoxForRadius(lat, lng, radius)

	center := bbox.Center()
	if math.Abs(center.Lat-lat) > 0.0001 || math.Abs(center.Lng-lng) > 0.0001 {
		t.Errorf("BoundingBox center = (%f, %f), expected (%f, %f)",
			center.Lat, center.Lng, lat, lng)
	}

	latDelta := bbox.MaxLat - bbox.MinLat
	lngDelta := bbox.MaxLng - bbox.MinLng

	expectedLatDelta := 2.0 / 111.0
	if math.Abs(latDelta-expectedLatDelta) > 0.001 {
		t.Errorf("BoundingBox lat delta = %f, expected ~%f", latDelta, expectedLatDelta)
	}

	if lngDelta <= 0 {
		t.Error("BoundingBox lng delta should be positive")
	}
}

func TestBoundingBoxContains(t *testing.T) {
	bbox := BoundingBox{
		MinLat: 39.0, MaxLat: 40.0,
		MinLng: 116.0, MaxLng: 117.0,
	}

	inside := LatLng{Lat: 39.5, Lng: 116.5}
	outsideLat := LatLng{Lat: 41.0, Lng: 116.5}
	outsideLng := LatLng{Lat: 39.5, Lng: 118.0}
	onEdge := LatLng{Lat: 39.0, Lng: 116.0}

	if !bbox.Contains(inside) {
		t.Error("expected point inside bbox to be contained")
	}
	if bbox.Contains(outsideLat) {
		t.Error("expected point outside lat range to not be contained")
	}
	if bbox.Contains(outsideLng) {
		t.Error("expected point outside lng range to not be contained")
	}
	if !bbox.Contains(onEdge) {
		t.Error("expected point on edge to be contained")
	}
}

func TestBoundingBoxIntersects(t *testing.T) {
	bbox1 := BoundingBox{
		MinLat: 39.0, MaxLat: 40.0,
		MinLng: 116.0, MaxLng: 117.0,
	}

	overlapping := BoundingBox{
		MinLat: 39.5, MaxLat: 40.5,
		MinLng: 116.5, MaxLng: 117.5,
	}

	nonOverlapping := BoundingBox{
		MinLat: 41.0, MaxLat: 42.0,
		MinLng: 118.0, MaxLng: 119.0,
	}

	containing := BoundingBox{
		MinLat: 38.0, MaxLat: 41.0,
		MinLng: 115.0, MaxLng: 118.0,
	}

	if !bbox1.Intersects(overlapping) {
		t.Error("expected overlapping bboxes to intersect")
	}
	if bbox1.Intersects(nonOverlapping) {
		t.Error("expected non-overlapping bboxes to not intersect")
	}
	if !bbox1.Intersects(containing) {
		t.Error("expected containing bbox to intersect")
	}
}

func TestEncodeDecodeRoundTrip(t *testing.T) {
	testPoints := []LatLng{
		{Lat: 39.9042, Lng: 116.4074},
		{Lat: 31.2304, Lng: 121.4737},
		{Lat: 22.3193, Lng: 114.1694},
		{Lat: -33.8688, Lng: 151.2093},
		{Lat: 51.5074, Lng: -0.1278},
	}

	for _, p := range testPoints {
		for precision := 6; precision <= 12; precision += 2 {
			hash := Encode(p.Lat, p.Lng, precision)
			decoded, _, err := Decode(hash)
			if err != nil {
				t.Fatalf("Decode error for %s: %v", hash, err)
			}

			dist := DistanceHaversine(p, decoded)
			maxError := 1.0 / math.Pow(2, float64(precision)) * 10000

			if dist > maxError {
				t.Errorf("Roundtrip error for precision %d: %f km > %f km",
					precision, dist, maxError)
			}
		}
	}
}

func TestInvalidGeohash(t *testing.T) {
	_, _, err := Decode("invalid!")
	if err == nil {
		t.Error("expected error for invalid geohash character")
	}
}
