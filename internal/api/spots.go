package api

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

// handleListSpots answers either ?bbox=minLon,minLat,maxLon,maxLat (map view) or
// ?lat=&lon=&radius_km= (near me), ranked by score either way.
func (s *Server) handleListSpots(w http.ResponseWriter, r *http.Request) {
	q, err := parseSpotsQuery(r.URL.Query())
	if err != nil {
		httpError(w, http.StatusBadRequest, err.Error())
		return
	}
	spots, err := s.findSpots(r.Context(), q)
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, map[string]any{"spots": spots})
}

// handleListNodes answers ?zoom=&bbox= with the map clusters in view, and
// takes the same filters as /api/spots.
func (s *Server) handleListNodes(w http.ResponseWriter, r *http.Request) {
	q, err := parseNodesQuery(r.URL.Query())
	if err != nil {
		httpError(w, http.StatusBadRequest, err.Error())
		return
	}
	nodes, err := s.nodesInBox(r.Context(), q)
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, map[string]any{"nodes": nodes})
}

// handleGetSpot returns one spot, its gallery and today's sun times. With
// ?genre=, the gallery puts photos in that genre first.
func (s *Server) handleGetSpot(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		httpError(w, http.StatusBadRequest, "bad id")
		return
	}
	sp, err := s.spotByID(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		httpError(w, http.StatusNotFound, "no such spot")
		return
	} else if err != nil {
		serverError(w, err)
		return
	}
	photos, err := s.gallery(r.Context(), id, r.URL.Query().Get("genre"))
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, map[string]any{
		"spot":   sp,
		"photos": photos,
		"sun":    sunTimes(time.Now().In(s.zoneAt(sp.Lat, sp.Lon)), sp.Lat, sp.Lon),
	})
}
