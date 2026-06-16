package geohash

import (
	"bytes"
	"fmt"
	"math"
	"strings"
)

const (
	Base32Chars = "0123456789bcdefghjkmnpqrstuvwxyz"
	MaxPrecision = 12
	EarthRadiusKm = 6371.0
)

var (
	bits = []int{16, 8, 4, 2, 1}
	base32Lookup map[rune]int
)

func init() {
	base32Lookup = make(map[rune]int, 32)
	for i, c := range Base32Chars {
		base32Lookup[c] = i
	}
}

type BoundingBox struct {
	MinLat, MaxLat float64
	MinLng, MaxLng float64
}

type LatLng struct {
	Lat, Lng float64
}

func Encode(lat, lng float64, precision int) string {
	if precision <= 0 {
		precision = 12
	}
	if precision > MaxPrecision {
		precision = MaxPrecision
	}

	var buf bytes.Buffer
	var latRange = [2]float64{-90.0, 90.0}
	var lngRange = [2]float64{-180.0, 180.0}

	var isEvenBit = true
	var bit, ch int

	for buf.Len() < precision {
		if isEvenBit {
			mid := (lngRange[0] + lngRange[1]) / 2
			if lng >= mid {
				ch |= bits[bit]
				lngRange[0] = mid
			} else {
				lngRange[1] = mid
			}
		} else {
			mid := (latRange[0] + latRange[1]) / 2
			if lat >= mid {
				ch |= bits[bit]
				latRange[0] = mid
			} else {
				latRange[1] = mid
			}
		}

		isEvenBit = !isEvenBit
		if bit < 4 {
			bit++
		} else {
			buf.WriteByte(Base32Chars[ch])
			bit = 0
			ch = 0
		}
	}

	return buf.String()
}

func Decode(hash string) (LatLng, BoundingBox, error) {
	hash = strings.ToLower(hash)
	var latRange = [2]float64{-90.0, 90.0}
	var lngRange = [2]float64{-180.0, 180.0}

	var isEvenBit = true

	for _, c := range hash {
		cd, ok := base32Lookup[c]
		if !ok {
			return LatLng{}, BoundingBox{}, fmt.Errorf("invalid geohash character: %c", c)
		}

		for i := 0; i < 5; i++ {
			mask := bits[i]
			if isEvenBit {
				mid := (lngRange[0] + lngRange[1]) / 2
				if cd&mask != 0 {
					lngRange[0] = mid
				} else {
					lngRange[1] = mid
				}
			} else {
				mid := (latRange[0] + latRange[1]) / 2
				if cd&mask != 0 {
					latRange[0] = mid
				} else {
					latRange[1] = mid
				}
			}
			isEvenBit = !isEvenBit
		}
	}

	lat := (latRange[0] + latRange[1]) / 2
	lng := (lngRange[0] + lngRange[1]) / 2
	bbox := BoundingBox{
		MinLat: latRange[0],
		MaxLat: latRange[1],
		MinLng: lngRange[0],
		MaxLng: lngRange[1],
	}

	return LatLng{Lat: lat, Lng: lng}, bbox, nil
}

func GetNeighbors(hash string) ([]string, error) {
	_, bbox, err := Decode(hash)
	if err != nil {
		return nil, err
	}

	latDelta := bbox.MaxLat - bbox.MinLat
	lngDelta := bbox.MaxLng - bbox.MinLng
	centerLat := (bbox.MinLat + bbox.MaxLat) / 2
	centerLng := (bbox.MinLng + bbox.MaxLng) / 2

	precision := len(hash)
	neighbors := make([]string, 0, 8)

	directions := []struct{ dLat, dLng float64 }{
		{-latDelta, -lngDelta}, {-latDelta, 0}, {-latDelta, lngDelta},
		{0, -lngDelta},                    {0, lngDelta},
		{latDelta, -lngDelta},  {latDelta, 0},  {latDelta, lngDelta},
	}

	for _, d := range directions {
		neighborLat := centerLat + d.dLat
		neighborLng := centerLng + d.dLng

		if neighborLat < -90 || neighborLat > 90 {
			continue
		}
		if neighborLng < -180 {
			neighborLng += 360
		} else if neighborLng > 180 {
			neighborLng -= 360
		}

		neighborHash := Encode(neighborLat, neighborLng, precision)
		if neighborHash != hash {
			neighbors = append(neighbors, neighborHash)
		}
	}

	return neighbors, nil
}

func GetNeighborsIncludingSelf(hash string) ([]string, error) {
	neighbors, err := GetNeighbors(hash)
	if err != nil {
		return nil, err
	}
	result := make([]string, 0, len(neighbors)+1)
	result = append(result, hash)
	result = append(result, neighbors...)
	return result, nil
}

func PrecisionForRadius(radiusKm float64) int {
	errors := []float64{
		2500.0,
		630.0,
		78.0,
		19.5,
		2.4,
		0.61,
		0.076,
		0.019,
		0.0024,
		0.0006,
		0.000074,
		0.000019,
	}

	for p := 1; p <= MaxPrecision; p++ {
		if errors[p-1] < radiusKm {
			if p > 1 {
				return p - 1
			}
			return 1
		}
	}
	return MaxPrecision
}

func DistanceHaversine(p1, p2 LatLng) float64 {
	lat1Rad := degToRad(p1.Lat)
	lat2Rad := degToRad(p2.Lat)
	latDiff := degToRad(p2.Lat - p1.Lat)
	lngDiff := degToRad(p2.Lng - p1.Lng)

	a := math.Sin(latDiff/2)*math.Sin(latDiff/2) +
		math.Cos(lat1Rad)*math.Cos(lat2Rad)*
			math.Sin(lngDiff/2)*math.Sin(lngDiff/2)

	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))

	return EarthRadiusKm * c
}

func degToRad(deg float64) float64 {
	return deg * math.Pi / 180
}

func BoundingBoxForRadius(lat, lng, radiusKm float64) BoundingBox {
	latDelta := radiusKm / 111.0

	latRad := degToRad(lat)
	cosLat := math.Cos(latRad)
	lngDelta := radiusKm / (111.0 * cosLat)

	return BoundingBox{
		MinLat: lat - latDelta,
		MaxLat: lat + latDelta,
		MinLng: lng - lngDelta,
		MaxLng: lng + lngDelta,
	}
}

func (bb BoundingBox) Contains(p LatLng) bool {
	return p.Lat >= bb.MinLat && p.Lat <= bb.MaxLat &&
		p.Lng >= bb.MinLng && p.Lng <= bb.MaxLng
}

func (bb BoundingBox) Intersects(other BoundingBox) bool {
	return !(bb.MaxLat < other.MinLat || bb.MinLat > other.MaxLat ||
		bb.MaxLng < other.MinLng || bb.MinLng > other.MaxLng)
}

func (bb BoundingBox) Center() LatLng {
	return LatLng{
		Lat: (bb.MinLat + bb.MaxLat) / 2,
		Lng: (bb.MinLng + bb.MaxLng) / 2,
	}
}
