package cluster

import "sort"

// Point labels during a scan; cluster ids are 0 and up.
const (
	unvisited = -2
	noise     = -1
)

// scan is the state of one DBSCAN pass.
type scan struct {
	points           []Point
	grid             *grid
	minPhotographers int
	label            map[int]int // point index -> cluster id, noise or unvisited
}

// dbscan clusters the subset idx. A point is "core" when its eps-neighbourhood
// holds at least minPhotographers distinct photographers.
func dbscan(points []Point, idx []int, eps float64, minPhotographers int) [][]int {
	s := &scan{points: points, grid: newGrid(points, idx, eps), minPhotographers: minPhotographers,
		label: make(map[int]int, len(idx))}
	for _, i := range idx {
		s.label[i] = unvisited
	}
	var clusters [][]int
	for _, i := range idx {
		if s.label[i] != unvisited {
			continue
		}
		nb := s.grid.neighbours(i)
		if !s.isCore(nb) {
			s.label[i] = noise
			continue
		}
		clusters = append(clusters, s.expand(i, nb, len(clusters)))
	}
	return clusters
}

// isCore reports whether a neighbourhood holds enough distinct photographers.
func (s *scan) isCore(nb []int) bool {
	seen := make(map[string]struct{}, s.minPhotographers)
	for _, j := range nb {
		seen[s.points[j].Photographer] = struct{}{}
		if len(seen) >= s.minPhotographers {
			return true
		}
	}
	return false
}

// expand grows cluster id from core point i and its neighbourhood nb, and
// returns the members in index order. Noise points reached on the way join
// as border points; core points spread the cluster further.
func (s *scan) expand(i int, nb []int, id int) []int {
	members := []int{i}
	s.label[i] = id
	queue := nb
	for len(queue) > 0 {
		j := queue[0]
		queue = queue[1:]
		if s.label[j] == noise {
			s.label[j] = id // border point
			members = append(members, j)
		}
		if s.label[j] != unvisited {
			continue
		}
		s.label[j] = id
		members = append(members, j)
		if jnb := s.grid.neighbours(j); s.isCore(jnb) {
			queue = append(queue, jnb...)
		}
	}
	sort.Ints(members)
	return members
}
