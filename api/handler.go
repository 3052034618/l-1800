package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/location-service/service"
)

type Handler struct {
	svc *service.LocationService
}

func NewHandler(svc *service.LocationService) *Handler {
	return &Handler{svc: svc}
}

type APIResponse struct {
	Success bool        `json:"success"`
	Data    interface{} `json:"data,omitempty"`
	Error   string      `json:"error,omitempty"`
}

func (h *Handler) AddLocation(w http.ResponseWriter, r *http.Request) {
	var loc service.Location
	if err := json.NewDecoder(r.Body).Decode(&loc); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	if err := h.svc.AddLocation(&loc); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeSuccess(w, http.StatusCreated, loc)
}

func (h *Handler) GetLocation(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "id is required")
		return
	}

	loc, exists := h.svc.GetLocation(id)
	if !exists {
		writeError(w, http.StatusNotFound, "location not found")
		return
	}

	writeSuccess(w, http.StatusOK, loc)
}

func (h *Handler) UpdateLocation(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "id is required")
		return
	}

	var loc service.Location
	if err := json.NewDecoder(r.Body).Decode(&loc); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	loc.ID = id

	if err := h.svc.UpdateLocation(&loc); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeSuccess(w, http.StatusOK, loc)
}

func (h *Handler) DeleteLocation(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "id is required")
		return
	}

	if err := h.svc.DeleteLocation(id); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeSuccess(w, http.StatusOK, map[string]string{"status": "deleted", "id": id})
}

func (h *Handler) ListLocations(w http.ResponseWriter, r *http.Request) {
	locations := h.svc.GetAllLocations()
	writeSuccess(w, http.StatusOK, locations)
}

func (h *Handler) QueryNearby(w http.ResponseWriter, r *http.Request) {
	query := service.NearbyQuery{}

	if err := json.NewDecoder(r.Body).Decode(&query); err != nil {
		lat, _ := strconv.ParseFloat(r.URL.Query().Get("lat"), 64)
		lng, _ := strconv.ParseFloat(r.URL.Query().Get("lng"), 64)
		radius, _ := strconv.ParseFloat(r.URL.Query().Get("radius_km"), 64)
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		sortBy := r.URL.Query().Get("sort_by")
		ascending := r.URL.Query().Get("ascending") != "false"

		query = service.NearbyQuery{
			Lat:       lat,
			Lng:       lng,
			RadiusKm:  radius,
			Limit:     limit,
			Page:      page,
			SortBy:    sortBy,
			Ascending: ascending,
		}
	}

	if query.Lat == 0 && query.Lng == 0 {
		writeError(w, http.StatusBadRequest, "lat and lng are required")
		return
	}

	result, err := h.svc.QueryNearby(query)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeSuccess(w, http.StatusOK, result)
}

func (h *Handler) QueryRect(w http.ResponseWriter, r *http.Request) {
	query := service.RectQuery{}

	if err := json.NewDecoder(r.Body).Decode(&query); err != nil {
		minLat, _ := strconv.ParseFloat(r.URL.Query().Get("min_lat"), 64)
		maxLat, _ := strconv.ParseFloat(r.URL.Query().Get("max_lat"), 64)
		minLng, _ := strconv.ParseFloat(r.URL.Query().Get("min_lng"), 64)
		maxLng, _ := strconv.ParseFloat(r.URL.Query().Get("max_lng"), 64)
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		sortBy := r.URL.Query().Get("sort_by")
		ascending := r.URL.Query().Get("ascending") != "false"

		query = service.RectQuery{
			MinLat:    minLat,
			MaxLat:    maxLat,
			MinLng:    minLng,
			MaxLng:    maxLng,
			Limit:     limit,
			Page:      page,
			SortBy:    sortBy,
			Ascending: ascending,
		}
	}

	result, err := h.svc.QueryRect(query)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeSuccess(w, http.StatusOK, result)
}

func (h *Handler) QueryNearest(w http.ResponseWriter, r *http.Request) {
	query := service.NearestQuery{}

	if err := json.NewDecoder(r.Body).Decode(&query); err != nil {
		lat, _ := strconv.ParseFloat(r.URL.Query().Get("lat"), 64)
		lng, _ := strconv.ParseFloat(r.URL.Query().Get("lng"), 64)
		k, _ := strconv.Atoi(r.URL.Query().Get("k"))
		maxRadius, _ := strconv.ParseFloat(r.URL.Query().Get("max_radius_km"), 64)

		query = service.NearestQuery{
			Lat:         lat,
			Lng:         lng,
			K:           k,
			MaxRadiusKm: maxRadius,
		}
	}

	if query.Lat == 0 && query.Lng == 0 {
		writeError(w, http.StatusBadRequest, "lat and lng are required")
		return
	}

	results, err := h.svc.QueryNearest(query)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeSuccess(w, http.StatusOK, results)
}

func (h *Handler) BatchAdd(w http.ResponseWriter, r *http.Request) {
	var locations []*service.Location
	if err := json.NewDecoder(r.Body).Decode(&locations); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	success, errors := h.svc.BatchAdd(locations)

	result := map[string]interface{}{
		"success_count": success,
		"error_count":   len(errors),
	}
	if len(errors) > 0 {
		errStrs := make([]string, len(errors))
		for i, err := range errors {
			errStrs[i] = err.Error()
		}
		result["errors"] = errStrs
	}

	writeSuccess(w, http.StatusOK, result)
}

func (h *Handler) BatchUpdate(w http.ResponseWriter, r *http.Request) {
	var locations []*service.Location
	if err := json.NewDecoder(r.Body).Decode(&locations); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	success, errors := h.svc.BatchUpdate(locations)

	result := map[string]interface{}{
		"success_count": success,
		"error_count":   len(errors),
	}
	if len(errors) > 0 {
		errStrs := make([]string, len(errors))
		for i, err := range errors {
			errStrs[i] = err.Error()
		}
		result["errors"] = errStrs
	}

	writeSuccess(w, http.StatusOK, result)
}

func (h *Handler) BatchDelete(w http.ResponseWriter, r *http.Request) {
	var ids []string
	if err := json.NewDecoder(r.Body).Decode(&ids); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	success, errors := h.svc.BatchDelete(ids)

	result := map[string]interface{}{
		"success_count": success,
		"error_count":   len(errors),
	}
	if len(errors) > 0 {
		errStrs := make([]string, len(errors))
		for i, err := range errors {
			errStrs[i] = err.Error()
		}
		result["errors"] = errStrs
	}

	writeSuccess(w, http.StatusOK, result)
}

func (h *Handler) GetStats(w http.ResponseWriter, r *http.Request) {
	stats := h.svc.Stats()
	writeSuccess(w, http.StatusOK, stats)
}

func (h *Handler) GetGeohash(w http.ResponseWriter, r *http.Request) {
	lat, err := strconv.ParseFloat(r.URL.Query().Get("lat"), 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid lat")
		return
	}
	lng, err := strconv.ParseFloat(r.URL.Query().Get("lng"), 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid lng")
		return
	}
	precision, _ := strconv.Atoi(r.URL.Query().Get("precision"))

	hash := h.svc.GetGeohash(lat, lng, precision)
	writeSuccess(w, http.StatusOK, map[string]interface{}{
		"geohash":   hash,
		"precision": len(hash),
		"lat":       lat,
		"lng":       lng,
	})
}

func (h *Handler) DecodeGeohash(w http.ResponseWriter, r *http.Request) {
	hash := r.PathValue("hash")
	if hash == "" {
		writeError(w, http.StatusBadRequest, "geohash is required")
		return
	}

	loc, err := h.svc.DecodeGeohash(hash)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeSuccess(w, http.StatusOK, map[string]interface{}{
		"geohash": hash,
		"lat":     loc.Lat,
		"lng":     loc.Lng,
	})
}

func (h *Handler) Distance(w http.ResponseWriter, r *http.Request) {
	lat1, _ := strconv.ParseFloat(r.URL.Query().Get("lat1"), 64)
	lng1, _ := strconv.ParseFloat(r.URL.Query().Get("lng1"), 64)
	lat2, _ := strconv.ParseFloat(r.URL.Query().Get("lat2"), 64)
	lng2, _ := strconv.ParseFloat(r.URL.Query().Get("lng2"), 64)

	dist := h.svc.Distance(lat1, lng1, lat2, lng2)
	writeSuccess(w, http.StatusOK, map[string]interface{}{
		"distance_km": dist,
		"point1":      map[string]float64{"lat": lat1, "lng": lng1},
		"point2":      map[string]float64{"lat": lat2, "lng": lng2},
	})
}

func writeSuccess(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(APIResponse{
		Success: true,
		Data:    data,
	})
}

func writeError(w http.ResponseWriter, status int, errMsg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(APIResponse{
		Success: false,
		Error:   errMsg,
	})
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/locations", h.AddLocation)
	mux.HandleFunc("GET /api/locations", h.ListLocations)
	mux.HandleFunc("GET /api/locations/{id}", h.GetLocation)
	mux.HandleFunc("PUT /api/locations/{id}", h.UpdateLocation)
	mux.HandleFunc("DELETE /api/locations/{id}", h.DeleteLocation)

	mux.HandleFunc("POST /api/locations/batch", h.BatchAdd)
	mux.HandleFunc("PUT /api/locations/batch", h.BatchUpdate)
	mux.HandleFunc("DELETE /api/locations/batch", h.BatchDelete)

	mux.HandleFunc("POST /api/query/nearby", h.QueryNearby)
	mux.HandleFunc("GET /api/query/nearby", h.QueryNearby)
	mux.HandleFunc("POST /api/query/rect", h.QueryRect)
	mux.HandleFunc("GET /api/query/rect", h.QueryRect)
	mux.HandleFunc("POST /api/query/nearest", h.QueryNearest)
	mux.HandleFunc("GET /api/query/nearest", h.QueryNearest)

	mux.HandleFunc("GET /api/stats", h.GetStats)

	mux.HandleFunc("GET /api/geohash", h.GetGeohash)
	mux.HandleFunc("GET /api/geohash/{hash}", h.DecodeGeohash)

	mux.HandleFunc("GET /api/distance", h.Distance)
}

func EnableCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func RequestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/static") {
		}
		next.ServeHTTP(w, r)
	})
}
