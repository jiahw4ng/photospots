package cluster

import (
	"math"
	"math/rand/v2"
	"testing"
)

func TestMergeRadius(t *testing.T) {
	// 50 px in Singapore: about 120 m at zoom 16, about 1.9 km at zoom 12.
	for _, c := range []struct {
		zoom int
		want float64
	}{{16, 119.4}, {12, 1910.6}} {
		if got := MergeRadius(c.zoom, 1.34, 50); math.Abs(got-c.want) > 0.5 {
			t.Errorf("MergeRadius(%d) = %.1f m, want %.1f", c.zoom, got, c.want)
		}
	}
}

func TestBuildLevelsMergesByRadius(t *testing.T) {
	points := []Point{{X: 0, Y: 0}, {X: 200, Y: 0}, {X: 5000, Y: 0}}
	levels := BuildLevels(points, []float64{1, 3, 1}, []float64{120, 240})
	if n := len(levels[0].Groups); n != 3 {
		t.Fatalf("at 120 m: %d groups, want 3", n)
	}
	l := levels[1]
	if len(l.Groups) != 2 || l.Of[0] != l.Of[1] || l.Of[0] == l.Of[2] {
		t.Fatalf("at 240 m: groups %v, Of %v; want the two near points together", l.Groups, l.Of)
	}
	// The merged group sits at the weighted centre: 1 at 0 m, 3 at 200 m.
	if c := l.Groups[l.Of[0]]; c.X != 150 || c.Y != 0 {
		t.Fatalf("merged centre = %+v, want (150, 0)", c)
	}
}

func TestBuildLevelsIsATree(t *testing.T) {
	points, weights := randomPoints(500, 1)
	radii := []float64{100, 200, 400, 800, 1600}
	levels := BuildLevels(points, weights, radii)
	for li, l := range levels {
		if len(l.Of) != len(points) {
			t.Fatalf("level %d: Of has %d entries, want %d", li, len(l.Of), len(points))
		}
		for i, g := range l.Of {
			if g < 0 || g >= len(l.Groups) {
				t.Fatalf("level %d: point %d in group %d of %d", li, i, g, len(l.Groups))
			}
		}
		if li == 0 {
			continue
		}
		// Every group one level finer must fall inside a single group here.
		parentOf := map[int]int{}
		for i, g := range levels[li-1].Of {
			if p, ok := parentOf[g]; ok && p != l.Of[i] {
				t.Fatalf("level %d: group %d of level %d is split between %d and %d", li, g, li-1, p, l.Of[i])
			}
			parentOf[g] = l.Of[i]
		}
		if len(l.Groups) > len(levels[li-1].Groups) {
			t.Fatalf("level %d has more groups (%d) than the level before (%d)", li, len(l.Groups), len(levels[li-1].Groups))
		}
	}
}

func TestBuildLevelsIgnoresInputOrder(t *testing.T) {
	points, weights := randomPoints(300, 2)
	radii := []float64{150, 600}
	want := BuildLevels(points, weights, radii)

	perm := rand.New(rand.NewPCG(3, 3)).Perm(len(points))
	shuffled := make([]Point, len(points))
	shuffledWeights := make([]float64, len(points))
	for i, j := range perm {
		shuffled[i], shuffledWeights[i] = points[j], weights[j]
	}
	got := BuildLevels(shuffled, shuffledWeights, radii)
	for li := range radii {
		for i, j := range perm {
			if got[li].Of[i] != want[li].Of[j] {
				t.Fatalf("level %d: point %d is in group %d after shuffling, %d before", li, j, got[li].Of[i], want[li].Of[j])
			}
		}
	}
}

// randomPoints scatters n weighted points over a 10 km square.
func randomPoints(n int, seed uint64) ([]Point, []float64) {
	r := rand.New(rand.NewPCG(seed, seed))
	points := make([]Point, n)
	weights := make([]float64, n)
	for i := range points {
		points[i] = Point{X: r.Float64() * 10000, Y: r.Float64() * 10000}
		weights[i] = float64(3 + r.IntN(50))
	}
	return points, weights
}
