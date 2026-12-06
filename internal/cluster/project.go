package cluster

import "math"

// Projector maps lon/lat to metres around a reference latitude
// (equirectangular). Accurate to well under 1% across a city-sized region.
type Projector struct{ lat0, k float64 }

const earthRadius = 6371008.8

// NewProjector returns a projection that is accurate near refLat, such as
// the middle of the region.
func NewProjector(refLat float64) Projector {
	return Projector{lat0: refLat, k: math.Cos(refLat * math.Pi / 180)}
}

// Forward converts lon/lat in degrees to x/y in metres.
func (p Projector) Forward(lon, lat float64) (x, y float64) {
	return lon * math.Pi / 180 * earthRadius * p.k, lat * math.Pi / 180 * earthRadius
}

// Inverse converts x/y in metres back to lon/lat in degrees.
func (p Projector) Inverse(x, y float64) (lon, lat float64) {
	return x / (earthRadius * p.k) * 180 / math.Pi, y / earthRadius * 180 / math.Pi
}
