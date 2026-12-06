package cluster

import (
	"cmp"
	"math"
	"slices"
)

// Level is one zoom level of a cluster tree: which group each input point
// belongs to, and where each group sits.
type Level struct {
	Of     []int   // input point index -> group index
	Groups []Point // group centres, weighted by the points' weights
}

// MergeRadius is how many metres px screen pixels cover at zoom on a
// 256-pixel-tile web map (Leaflet, OSM) at latitude lat.
func MergeRadius(zoom int, lat, px float64) float64 {
	const metresPerPixelZoom0 = 2 * math.Pi * semiMajor / 256
	return metresPerPixelZoom0 * math.Cos(degToRad(lat)) / math.Exp2(float64(zoom)) * px
}

// BuildLevels groups points into a tree, one level per radius, finest
// first. Each level merges whole groups of the level before it, so a group
// always lies inside exactly one group of every coarser level.
//
// At each level the heaviest group not yet taken absorbs every group not
// yet taken within radius of it; ties go to the westernmost, then the
// southernmost, so the result does not depend on input order. Weights
// should be positive (such as distinct photographers).
func BuildLevels(points []Point, weights []float64, radii []float64) []Level {
	of := make([]int, len(points))
	for i := range of {
		of[i] = i
	}
	nodes, nodeWeights := slices.Clone(points), slices.Clone(weights)
	levels := make([]Level, 0, len(radii))
	for _, r := range radii {
		parent, groups, groupWeights := mergeWithin(nodes, nodeWeights, r)
		for i := range of {
			of[i] = parent[of[i]]
		}
		levels = append(levels, Level{Of: slices.Clone(of), Groups: groups})
		nodes, nodeWeights = groups, groupWeights
	}
	return levels
}

// mergeWithin runs one level of BuildLevels: it returns each node's new
// group, and the groups' centres and total weights.
func mergeWithin(nodes []Point, weights []float64, radius float64) (parent []int, groups []Point, groupWeights []float64) {
	all := make([]int, len(nodes))
	for i := range all {
		all[i] = i
	}
	order := slices.Clone(all)
	slices.SortFunc(order, func(a, b int) int {
		return cmp.Or(
			cmp.Compare(weights[b], weights[a]),
			cmp.Compare(nodes[a].X, nodes[b].X),
			cmp.Compare(nodes[a].Y, nodes[b].Y),
			cmp.Compare(a, b),
		)
	})
	g := newGrid(nodes, all, radius)
	parent = make([]int, len(nodes))
	for i := range parent {
		parent[i] = -1
	}
	for _, seed := range order {
		if parent[seed] >= 0 {
			continue
		}
		k := len(groups)
		var x, y, w float64
		for _, j := range g.neighbours(seed) {
			if parent[j] >= 0 {
				continue
			}
			parent[j] = k
			x += weights[j] * nodes[j].X
			y += weights[j] * nodes[j].Y
			w += weights[j]
		}
		groups = append(groups, Point{X: x / w, Y: y / w})
		groupWeights = append(groupWeights, w)
	}
	return parent, groups, groupWeights
}
