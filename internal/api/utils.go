package api

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// writeJSON sends v as a 200 JSON response. An encoding error can only be
// logged, since the status has already been sent.
func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("api: writing response: %v", err)
	}
}

// httpError sends {"error": msg} with the given status. The frontend's
// axios client shows msg to the user.
func httpError(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(map[string]string{"error": msg}); err != nil {
		log.Printf("api: writing error response: %v", err)
	}
}

// serverError logs err and sends a generic 500, so database details
// never reach the client.
func serverError(w http.ResponseWriter, err error) {
	log.Printf("api: %v", err)
	httpError(w, http.StatusInternalServerError, "internal error")
}

// parseFloats parses exactly n comma-separated numbers, such as a bbox.
func parseFloats(s string, n int) ([]float64, bool) {
	parts := strings.Split(s, ",")
	if len(parts) != n {
		return nil, false
	}
	out := make([]float64, n)
	for i, p := range parts {
		f, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil {
			return nil, false
		}
		out[i] = f
	}
	return out, true
}

// clampInt parses s and limits it to [lo, hi]; missing or invalid input
// gives def.
func clampInt(s string, def, lo, hi int) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return max(lo, min(hi, n))
}

var errLatLon = errors.New("lat and lon must be numbers")

// parseLatLon reads the lat and lon query parameters; ok is false unless
// both are numbers.
func parseLatLon(v url.Values) (lat, lon float64, ok bool) {
	lat, err1 := strconv.ParseFloat(v.Get("lat"), 64)
	lon, err2 := strconv.ParseFloat(v.Get("lon"), 64)
	return lat, lon, err1 == nil && err2 == nil
}
