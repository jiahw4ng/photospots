package api

import (
	"errors"
	"net/url"
	"strconv"

	"photospots/internal/spots"
)

// spotFilters are the filters /api/spots and /api/nodes share.
type spotFilters struct {
	minPhotographers int
	genre            string
	includeHidden    bool
}

// spotsQuery is a parsed /api/spots request: a map view (bbox) or a point
// to search around (near), plus filters.
type spotsQuery struct {
	spotFilters
	bbox  []float64 // minLon, minLat, maxLon, maxLat
	near  *nearPoint
	limit int
}

// nodesQuery is a parsed /api/nodes request: the map clusters at zoom
// inside bbox, counting only the spots that pass the filters.
type nodesQuery struct {
	spotFilters
	bbox []float64
	zoom int
}

// nearPoint is a "near me" search: a centre and a radius in metres.
type nearPoint struct {
	lat, lon, radiusM float64
}

// parseSpotsQuery validates the query string; its errors are meant for the client.
func parseSpotsQuery(v url.Values) (spotsQuery, error) {
	q := spotsQuery{spotFilters: parseFilters(v), limit: clampInt(v.Get("limit"), 200, 1, 2000)}
	switch {
	case v.Get("bbox") != "":
		b, err := parseBBox(v)
		if err != nil {
			return q, err
		}
		q.bbox = b
	case v.Get("lat") != "" && v.Get("lon") != "":
		lat, lon, ok := parseLatLon(v)
		if !ok {
			return q, errLatLon
		}
		q.near = &nearPoint{lat: lat, lon: lon, radiusM: float64(clampInt(v.Get("radius_km"), 5, 1, 100)) * 1000}
	default:
		return q, errors.New("pass bbox, or lat and lon")
	}
	return q, nil
}

// parseNodesQuery validates an /api/nodes query string. Zooms outside the
// levels that have clusters are clamped to the nearest one.
func parseNodesQuery(v url.Values) (nodesQuery, error) {
	q := nodesQuery{spotFilters: parseFilters(v)}
	b, err := parseBBox(v)
	if err != nil {
		return q, err
	}
	z, err := strconv.Atoi(v.Get("zoom"))
	if err != nil {
		return q, errors.New("zoom must be a whole number")
	}
	q.bbox, q.zoom = b, max(spots.MinNodeZoom, min(spots.MaxNodeZoom, z))
	return q, nil
}

// parseFilters reads the filter parameters, with defaults for missing ones.
func parseFilters(v url.Values) spotFilters {
	return spotFilters{
		minPhotographers: clampInt(v.Get("min_photographers"), 3, 1, 1000),
		genre:            v.Get("genre"),
		includeHidden:    v.Get("include_hidden") == "1" || v.Get("include_hidden") == "true",
	}
}

// parseBBox reads ?bbox=minLon,minLat,maxLon,maxLat.
func parseBBox(v url.Values) ([]float64, error) {
	b, ok := parseFloats(v.Get("bbox"), 4)
	if !ok {
		return nil, errors.New("bbox must be minLon,minLat,maxLon,maxLat")
	}
	return b, nil
}
