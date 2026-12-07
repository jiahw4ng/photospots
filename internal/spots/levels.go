package spots

import "photospots/internal/cluster"

// Zoom levels that get map clusters (spot_nodes). Closer in than
// MaxNodeZoom, the map shows spots themselves.
const (
	MinNodeZoom = 10
	MaxNodeZoom = 16
)

// Spots closer together than this on screen share a bubble.
const mergePx = 50

// nodeLevel is one zoom level of the cluster tree, indexed like the
// []newSpot it was built from.
type nodeLevel struct {
	zoom    int
	of      []int        // spot index -> node index
	centres [][2]float64 // node index -> lon, lat
}

// buildNodes groups spots into map clusters for every zoom from MaxNodeZoom
// out to MinNodeZoom. Spots weigh their distinct photographers, so a
// bubble sits nearest its busiest spots.
func buildNodes(spots []newSpot, proj cluster.Projector, centreLat float64) []nodeLevel {
	points := make([]cluster.Point, len(spots))
	weights := make([]float64, len(spots))
	for i, s := range spots {
		points[i].X, points[i].Y = proj.Forward(s.lon, s.lat)
		weights[i] = float64(photographers(s))
	}
	var radii []float64
	for z := MaxNodeZoom; z >= MinNodeZoom; z-- {
		radii = append(radii, cluster.MergeRadius(z, centreLat, mergePx))
	}
	levels := cluster.BuildLevels(points, weights, radii)
	out := make([]nodeLevel, len(levels))
	for li, l := range levels {
		centres := make([][2]float64, len(l.Groups))
		for k, g := range l.Groups {
			centres[k][0], centres[k][1] = proj.Inverse(g.X, g.Y)
		}
		out[li] = nodeLevel{zoom: MaxNodeZoom - li, of: l.Of, centres: centres}
	}
	return out
}

// photographers counts the distinct photographers in s.
func photographers(s newSpot) int {
	seen := map[string]bool{}
	for _, p := range s.photos {
		seen[p.Photographer] = true
	}
	return len(seen)
}
