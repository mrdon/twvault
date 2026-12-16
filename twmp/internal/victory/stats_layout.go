package victory

import (
	"math"
	"slices"
)

// The territory view's map: 1.03d keeps no coordinates, only warps, so
// the sectors are laid out by a force-directed layout (Fruchterman and
// Reingold) of the warp graph: warps pull, sectors push apart. It is
// seeded, so a game's map is always the same, and worked out once, when
// the stats are first viewed (stats_backfill.go).

// Map size, in the page's SVG units.
const (
	mapW, mapH = 960, 600
	mapMargin  = 14
	layoutRuns = 300
)

// layout places sectors 1..len(warps)-1 (warps[0] unused): xy[s-1].
func layout(warps [][]int) [][2]int {
	n := len(warps) - 1
	if n <= 0 {
		return nil
	}
	x, y := make([]float64, n), make([]float64, n)
	seed := uint32(2002)
	rnd := func() float64 {
		seed = seed*1664525 + 1013904223
		return float64(seed>>8) / float64(1<<24)
	}
	for i := range n {
		x[i], y[i] = rnd()*mapW, rnd()*mapH
	}
	k := math.Sqrt(mapW * mapH / float64(n))
	cell := 2 * k
	cols, rows := int(mapW/cell)+3, int(mapH/cell)+3
	dx, dy := make([]float64, n), make([]float64, n)
	bucket := make([][]int, cols*rows)
	at := func(v, size float64, limit int) int {
		return min(max(int(v/size)+1, 0), limit-1)
	}
	temp := mapW / 10.0
	for run := range layoutRuns {
		for i := range bucket {
			bucket[i] = bucket[i][:0]
		}
		for i := range n {
			b := at(y[i], cell, rows)*cols + at(x[i], cell, cols)
			bucket[b] = append(bucket[b], i)
			dx[i], dy[i] = 0, 0
		}
		// Repulsion from sectors nearby (a cell either way): far ones
		// barely push, and leaving them out keeps it fast.
		for i := range n {
			cx, cy := at(x[i], cell, cols), at(y[i], cell, rows)
			for gy := max(cy-1, 0); gy <= min(cy+1, rows-1); gy++ {
				for gx := max(cx-1, 0); gx <= min(cx+1, cols-1); gx++ {
					for _, j := range bucket[gy*cols+gx] {
						if j == i {
							continue
						}
						ex, ey := x[i]-x[j], y[i]-y[j]
						d := math.Hypot(ex, ey)
						if d < 0.01 {
							ex, ey, d = rnd()-0.5, rnd()-0.5, 0.01
						}
						if d < cell {
							f := k * k / d
							dx[i] += ex / d * f
							dy[i] += ey / d * f
						}
					}
				}
			}
		}
		// Warps pull, each pair once (a two-way warp is listed twice).
		for s := 1; s <= n; s++ {
			for _, t := range warps[s] {
				if t < 1 || t > n || (t < s && slices.Contains(warps[t], s)) {
					continue
				}
				i, j := s-1, t-1
				ex, ey := x[i]-x[j], y[i]-y[j]
				d := math.Max(math.Hypot(ex, ey), 0.01)
				f := d * d / k
				dx[i] -= ex / d * f
				dy[i] -= ey / d * f
				dx[j] += ex / d * f
				dy[j] += ey / d * f
			}
		}
		// A little gravity, so pieces with few warps stay on the map.
		for i := range n {
			dx[i] += (mapW/2 - x[i]) * 0.01
			dy[i] += (mapH/2 - y[i]) * 0.01
			d := math.Max(math.Hypot(dx[i], dy[i]), 0.01)
			step := math.Min(d, temp)
			x[i] = math.Min(math.Max(x[i]+dx[i]/d*step, 0), mapW)
			y[i] = math.Min(math.Max(y[i]+dy[i]/d*step, 0), mapH)
		}
		temp = mapW / 10.0 * (1 - float64(run+1)/layoutRuns)
		temp = math.Max(temp, 0.5)
	}
	// Fit to the map, inside its margin.
	minX, maxX, minY, maxY := x[0], x[0], y[0], y[0]
	for i := range n {
		minX, maxX = math.Min(minX, x[i]), math.Max(maxX, x[i])
		minY, maxY = math.Min(minY, y[i]), math.Max(maxY, y[i])
	}
	sx := (mapW - 2*mapMargin) / math.Max(maxX-minX, 1)
	sy := (mapH - 2*mapMargin) / math.Max(maxY-minY, 1)
	out := make([][2]int, n)
	for i := range n {
		out[i] = [2]int{int(math.Round(mapMargin + (x[i]-minX)*sx)), int(math.Round(mapMargin + (y[i]-minY)*sy))}
	}
	return out
}
