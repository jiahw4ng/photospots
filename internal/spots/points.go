package spots

import (
	"math"

	"photospots/internal/cluster"
	"photospots/internal/store"
)

// One photographer counts once per cell of this size when clustering.
const dedupCell = 20.0 // metres

// pointSet is what gets clustered: one point per photographer per cell, and
// for each point the photos it stands for.
type pointSet struct {
	points  []cluster.Point
	members [][]int // point index -> indexes into the photos slice
}

// photographerPoints collapses each photographer's photos into one point per
// dedupCell, so one person's 400 shots of a balcony count once.
func photographerPoints(photos []store.LocatedPhoto, proj cluster.Projector) pointSet {
	type cellKey struct {
		who  string
		x, y int64
	}
	var set pointSet
	pointOf := map[cellKey]int{}
	for i, p := range photos {
		x, y := proj.Forward(p.Lon, p.Lat)
		k := cellKey{p.Photographer, int64(math.Floor(x / dedupCell)), int64(math.Floor(y / dedupCell))}
		pi, ok := pointOf[k]
		if !ok {
			pi = len(set.points)
			pointOf[k] = pi
			set.points = append(set.points, cluster.Point{X: x, Y: y, Photographer: p.Photographer})
			set.members = append(set.members, nil)
		}
		set.members[pi] = append(set.members[pi], i)
	}
	return set
}

// newSpot is one cluster, ready to be written.
type newSpot struct {
	lon, lat float64
	radius   float32 // metres
	photos   []store.LocatedPhoto
}

// describeSpots turns clusters of points back into places and the photos in them.
func describeSpots(clusters [][]int, set pointSet, photos []store.LocatedPhoto, proj cluster.Projector) []newSpot {
	spots := make([]newSpot, 0, len(clusters))
	for _, c := range clusters {
		cx, cy := cluster.Centroid(set.points, c)
		lon, lat := proj.Inverse(cx, cy)
		s := newSpot{lon: lon, lat: lat, radius: float32(cluster.Radius(set.points, c))}
		for _, pi := range c {
			for _, phi := range set.members[pi] {
				s.photos = append(s.photos, photos[phi])
			}
		}
		spots = append(spots, s)
	}
	return spots
}

// photosIn counts the photos in all spots.
func photosIn(spots []newSpot) int {
	n := 0
	for _, s := range spots {
		n += len(s.photos)
	}
	return n
}
