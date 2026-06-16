package main

import (
	"fmt"
	"log"
	"net/http"

	"github.com/location-service/api"
	"github.com/location-service/service"
)

func main() {
	svc := service.NewLocationService()
	handler := api.NewHandler(svc)

	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	root := api.EnableCORS(api.RequestLogger(mux))

	port := ":8080"
	fmt.Println(`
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

  Server running on http://localhost` + port + `
========================================
`)

	log.Fatal(http.ListenAndServe(port, root))
}
