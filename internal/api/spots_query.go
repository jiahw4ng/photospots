package api

import (
	"errors"
	"net/url"
)

// spotsQuery is a parsed /api/spots request: a map view (bbox) or a point
// to search around (near), plus filters.
type spotsQuery struct {
	bbox             []float64 // minLon, minLat, maxLon, maxLat
	near             *nearPoint
	limit            int
	minPhotographers int
	genre            string
	includeHidden    bool
}

// nearPoint is a "near me" search: a centre and a radius in metres.
type nearPoint struct {
	lat, lon, radiusM float64
}

// parseSpotsQuery validates the query string; its errors are meant for the client.
func parseSpotsQuery(v url.Values) (spotsQuery, error) {
	q := spotsQuery{
		limit:            clampInt(v.Get("limit"), 200, 1, 2000),
		minPhotographers: clampInt(v.Get("min_photographers"), 3, 1, 1000),
		genre:            v.Get("genre"),
		includeHidden:    v.Get("include_hidden") == "1" || v.Get("include_hidden") == "true",
	}
	switch {
	case v.Get("bbox") != "":
		b, ok := parseFloats(v.Get("bbox"), 4)
		if !ok {
			return q, errors.New("bbox must be minLon,minLat,maxLon,maxLat")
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
