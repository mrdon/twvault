// Package gameart draws a game's default picture: a pixel-art ship, space
// port or planet on a starfield, built from parts chosen by the game's ID,
// as identicons and robot avatars are. It uses the ID alone, not the
// universe, so the picture gives nothing away and can be served for any ID
// without a lookup.
package gameart

import (
	"fmt"
	"hash/fnv"
	"math"
	"math/rand/v2"
	"strings"
)

// W and H are the picture's size in SVG units (16:10).
const W, H = 160, 100

// hues pairs a VGA bright colour with its dark half for shading.
var hues = [][2]string{
	{"#55ffff", "#00aaaa"}, {"#55ff55", "#00aa00"}, {"#ff5555", "#aa0000"},
	{"#ff55ff", "#aa00aa"}, {"#ffff55", "#aa5500"}, {"#5555ff", "#0000aa"},
	{"#ffffff", "#aaaaaa"},
}

var stars = []string{"#555555", "#555555", "#aaaaaa", "#ffffff"}

// Cell values in a sprite grid.
const (
	empty = iota
	body
	shade
	edge
	light
)

// grid is a sprite: rows of cells.
type grid [][]int

func newGrid(w, h int) grid {
	g := make(grid, h)
	for y := range g {
		g[y] = make([]int, w)
	}
	return g
}

// SVG returns the picture for the game with this ID.
func SVG(id string) []byte {
	h := fnv.New64a()
	h.Write([]byte(id))
	seed := h.Sum64()
	r := rand.New(rand.NewPCG(seed, seed>>17|1))

	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" width="%d" height="%d" shape-rendering="crispEdges">`, W, H, W*2, H*2)
	fmt.Fprintf(&b, `<rect width="%d" height="%d" fill="#000"/>`, W, H)
	for range 40 {
		fmt.Fprintf(&b, `<rect x="%d" y="%d" width="1" height="1" fill="%s"/>`, r.IntN(W), r.IntN(H), stars[r.IntN(len(stars))])
	}
	hue := hues[r.IntN(len(hues))]
	switch r.IntN(3) {
	case 0:
		draw(&b, ship(r), 6, hue)
	case 1:
		draw(&b, port(r), 6, [2]string{"#aaaaaa", "#555555"}, hue[0])
	default:
		draw(&b, planet(r), 4, hue)
	}
	b.WriteString(`</svg>`)
	return []byte(b.String())
}

// shipMask is half a ship, nose up (Bollinger's pixel spaceships): 0 is
// space, 1 hull or space, 2 hull or plating, 3 always plating. It is
// mirrored down the middle.
var shipMask = [][]int{
	{0, 0, 0, 0, 0, 0},
	{0, 0, 0, 0, 1, 1},
	{0, 0, 0, 0, 1, 3},
	{0, 0, 0, 1, 1, 3},
	{0, 0, 0, 1, 1, 3},
	{0, 0, 1, 1, 1, 3},
	{0, 1, 1, 1, 2, 2},
	{0, 1, 1, 1, 2, 2},
	{0, 1, 1, 1, 2, 2},
	{0, 1, 1, 1, 1, 3},
	{0, 0, 0, 1, 1, 1},
	{0, 0, 0, 0, 0, 0},
}

// ship builds a symmetric hull, then turns it to fly right.
func ship(r *rand.Rand) grid {
	n := len(shipMask)
	up := newGrid(12, n)
	for y, row := range shipMask {
		for x, m := range row {
			v := empty
			switch m {
			case 1:
				if r.IntN(2) == 0 {
					v = body
				}
			case 2:
				v = body
				if r.IntN(2) == 0 {
					v = shade
				}
			case 3:
				v = shade
			}
			up[y][x], up[y][11-x] = v, v
		}
	}
	up[1+r.IntN(3)][5] = light // the bridge
	up[1+r.IntN(3)][6] = up[1+r.IntN(3)][5]
	g := newGrid(n, 12)
	for y := range up {
		for x := range up[y] {
			g[x][n-1-y] = up[y][x]
		}
	}
	return outline(g)
}

// port builds a station with four-way symmetry: a hub, spokes, modules
// and a docking ring with gaps, plus a few lights.
func port(r *rand.Rand) grid {
	const n, c = 15, 7
	g := newGrid(n, n)
	ring := 4.5 + r.Float64()
	for y := 0; y <= c; y++ {
		for x := 0; x <= c; x++ {
			d := math.Hypot(float64(x-c), float64(y-c))
			v := empty
			switch {
			case d <= 1.5:
				v = body
			case math.Abs(d-ring) < .6 && r.IntN(6) > 0:
				v = shade
			case (x == c || y == c) && d < ring:
				v = body
			case d > 1.5 && d < ring-1 && r.IntN(3) == 0:
				v = body
			case d > ring+.6 && d < c && (x == c || y == c):
				v = shade // docking arms
			}
			if v != empty && r.IntN(9) == 0 && d > 1.5 {
				v = light
			}
			for _, p := range [][2]int{{x, y}, {n - 1 - x, y}, {x, n - 1 - y}, {n - 1 - x, n - 1 - y}} {
				g[p[1]][p[0]] = v
			}
		}
	}
	return outline(g)
}

// planet builds a lit sphere with bands or craters, sometimes ringed.
func planet(r *rand.Rand) grid {
	const n, rad = 25, 9.5
	g := newGrid(n, n)
	c := float64(n-1) / 2
	banded := r.IntN(2) == 0
	bands := make([]bool, n)
	for i := range bands {
		bands[i] = r.IntN(3) == 0
	}
	for y := range n {
		for x := range n {
			dx, dy := float64(x)-c, float64(y)-c
			if math.Hypot(dx, dy) > rad {
				continue
			}
			v := body
			if banded && bands[y] || !banded && r.IntN(7) == 0 {
				v = shade
			}
			if math.Hypot(dx+3, dy+3) > rad { // the night side, lit from the top left
				v = edge
			}
			g[y][x] = v
		}
	}
	if r.IntN(2) == 0 {
		tilt := .25 + r.Float64()*.3
		for x := range n {
			dx := float64(x) - c
			y0 := int(math.Round(c + dx*tilt))
			for _, y := range []int{y0, y0 + 1} {
				if y < 0 || y >= n {
					continue
				}
				// The ring passes behind the planet on its left half.
				if dx < 0 && g[y][x] != empty && g[y][x] != light {
					continue
				}
				g[y][x] = light
			}
		}
	}
	return g
}

// outline edges every space cell that touches the sprite.
func outline(g grid) grid {
	out := newGrid(len(g[0]), len(g))
	for y := range g {
		for x := range g[y] {
			out[y][x] = g[y][x]
			if g[y][x] != empty {
				continue
			}
			for _, d := range [][2]int{{0, 1}, {1, 0}, {0, -1}, {-1, 0}} {
				ny, nx := y+d[1], x+d[0]
				if ny >= 0 && ny < len(g) && nx >= 0 && nx < len(g[y]) && g[ny][nx] != empty && g[ny][nx] != edge {
					out[y][x] = edge
					break
				}
			}
		}
	}
	return out
}

// draw centres the sprite, s units to a cell. lights takes the hue's
// colour when one is given (a port's beacons), yellow otherwise.
func draw(b *strings.Builder, g grid, s int, hue [2]string, lights ...string) {
	lit := "#ffff55"
	if len(lights) > 0 {
		lit = lights[0]
	}
	colors := map[int]string{body: hue[0], shade: hue[1], edge: "#222244", light: lit}
	ox, oy := (W-len(g[0])*s)/2, (H-len(g)*s)/2
	for y, row := range g {
		for x, v := range row {
			if v != empty {
				fmt.Fprintf(b, `<rect x="%d" y="%d" width="%d" height="%d" fill="%s"/>`, ox+x*s, oy+y*s, s, s, colors[v])
			}
		}
	}
}
