// Package cluster turns a cloud of photo locations into photo spots.
//
// Two ideas matter more than the algorithm itself:
//
//  1. We cluster photographer-locations, not photos. Each photographer counts
//     once per ~20 m cell, so one person uploading 400 shots of their balcony
//     cannot create a "spot" on their own.
//  2. Plain DBSCAN chains dense areas together (all of Marina Bay becomes one
//     blob). Any cluster wider than MaxRadius is re-clustered with a smaller
//     eps until it either splits or eps hits MinEps.
package cluster

import (
	"math"
	"sort"
)

// Point is a location in metres on a local flat projection.
type Point struct {
	X, Y         float64
	Photographer string
}

// Params tunes clustering; DefaultParams suits a city.
type Params struct {
	Eps              float64 // neighbourhood radius in metres for the first pass
	MinEps           float64 // never split below this radius
	MinPhotographers int     // distinct photographers needed to form a spot
	MaxRadius        float64 // clusters wider than this get split
}

var DefaultParams = Params{Eps: 60, MinEps: 15, MinPhotographers: 3, MaxRadius: 200}

// Run returns one slice of point indexes per spot. Noise points are dropped.
func Run(points []Point, p Params) [][]int {
	all := make([]int, len(points))
	for i := range all {
		all[i] = i
	}
	return split(points, all, p.Eps, p)
}

// split runs DBSCAN on idx with radius eps, and recursively re-clusters
// any cluster wider than p.MaxRadius with half the radius.
func split(points []Point, idx []int, eps float64, p Params) [][]int {
	var out [][]int
	for _, c := range dbscan(points, idx, eps, p.MinPhotographers) {
		if eps/2 >= p.MinEps && Radius(points, c) > p.MaxRadius {
			sub := split(points, c, eps/2, p)
			if len(sub) > 0 {
				out = append(out, sub...)
				continue
			}
			// Splitting dissolved it into noise: keep the wide cluster instead.
		}
		out = append(out, c)
	}
	return out
}

// Centroid returns the mean position of the cluster.
func Centroid(points []Point, c []int) (x, y float64) {
	for _, i := range c {
		x += points[i].X
		y += points[i].Y
	}
	n := float64(len(c))
	return x / n, y / n
}

// Radius is the 90th-percentile distance from the centroid, so one stray
// border point does not make a tight spot look huge.
func Radius(points []Point, c []int) float64 {
	cx, cy := Centroid(points, c)
	d := make([]float64, len(c))
	for k, i := range c {
		d[k] = math.Hypot(points[i].X-cx, points[i].Y-cy)
	}
	sort.Float64s(d)
	return d[int(float64(len(d)-1)*0.9)]
}
