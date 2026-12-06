package cluster

import "math"

// grid is a uniform spatial hash with cell size eps.
type grid struct {
	points []Point
	eps    float64
	cells  map[[2]int][]int
}

// newGrid hashes the points in idx into cells of size eps.
func newGrid(points []Point, idx []int, eps float64) *grid {
	g := &grid{points: points, eps: eps, cells: make(map[[2]int][]int)}
	for _, i := range idx {
		k := g.key(points[i])
		g.cells[k] = append(g.cells[k], i)
	}
	return g
}

// key is the cell holding p.
func (g *grid) key(p Point) [2]int {
	return [2]int{int(math.Floor(p.X / g.eps)), int(math.Floor(p.Y / g.eps))}
}

// neighbours returns the indexes of the points within eps of point i,
// including i itself. Only the 3x3 surrounding cells need checking.
func (g *grid) neighbours(i int) []int {
	p := g.points[i]
	k := g.key(p)
	var out []int
	for dx := -1; dx <= 1; dx++ {
		for dy := -1; dy <= 1; dy++ {
			for _, j := range g.cells[[2]int{k[0] + dx, k[1] + dy}] {
				q := g.points[j]
				if math.Hypot(p.X-q.X, p.Y-q.Y) <= g.eps {
					out = append(out, j)
				}
			}
		}
	}
	return out
}
