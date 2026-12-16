package ending

import "strings"

// A centrepiece is screen two of a victory: how the game was won. A new
// win (a score win at the time limit, say) gets its own here: write its
// draw func and add it to centres under the win's ID. A win with none
// gets caption, a plain screen of its words.
type centre struct {
	title string
	draw  func(s *Stream, f *Facts, w *Trader, F *frame)
}

var centres = map[string]centre{
	"area":       {"AREA  OF  CONTROL", area},
	"bases":      {"PLANET  BASES", bases},
	"capitals":   {"CAPITALS", capitals},
	"money":      {"MOST  MONEY", money},
	"experience": {"MOST  EXPERIENCE", exp},
}

// title spaces a win's label out as the centrepieces' titles are.
func title(label string) string {
	return strings.Join(strings.Fields(up(label)), "  ")
}

// claim is the centrepiece's last line: the winner's name, then what
// they did (rest); settled at the end date, how close they came.
func claim(s *Stream, f *Facts, w *Trader, row, fg int, rest string) {
	name := up(w.Name)
	if f.settled() {
		rest = " finishes ahead, " + itoa(w.Pct) + "% of the way to " + f.Target.Desc + "."
		if runeLen(name+rest) > 79 {
			rest = " finishes ahead, " + itoa(w.Pct) + "% of the way to " + strings.ToLower(f.Target.Label) + "."
		}
	}
	segs(s, row, fit([]seg{{name, fg}, {rest, 7}}, 79, 0), 12, 0)
}

// caption is the centrepiece of a win with no art of its own.
func caption(s *Stream, f *Facts, w *Trader, F *frame) {
	segs(s, 12, fit([]seg{{f.Target.Label, F.accent}}, 79, 0), 0, 0)
	segs(s, 14, fit([]seg{{capFirst(f.Target.Desc), 7}}, 79, 0), 0, 0)
	claim(s, f, w, 21, F.mine, " wins, "+f.Target.Hold+".")
}

// others are the top traders bar the winner, at most n.
func others(f *Facts, w *Trader, n int) []*Trader {
	var out []*Trader
	for i := range f.Traders {
		if t := &f.Traders[i]; t.Name != w.Name && len(out) < n {
			out = append(out, t)
		}
	}
	return out
}

// area: a 30x12 map of sectors, two columns each, filling from the
// winner's home in waves to their share; rivals hold a few pockets.
func area(s *Stream, f *Facts, w *Trader, F *frame) {
	const W, H, x0, y0 = 30, 12, 11, 7
	r := rng(51)
	var grid [H][W]int
	rivals := others(f, w, 2)
	// Rival pockets (1, 2), drawn first.
	pocket := func(cx, cy, n, v int) {
		for range n {
			x := cx + pick(r, 5) - 2
			y := cy + pick(r, 3) - 1
			if y >= 0 && y < H && x >= 0 && x < W {
				grid[y][x] = v
			}
		}
	}
	if len(rivals) > 0 {
		pocket(25, 2, 14, 1)
	}
	if len(rivals) > 1 {
		pocket(5, 9, 10, 2)
	}
	for y := range H {
		s.at(y0+y, x0)
		for x := range W {
			v := grid[y][x]
			fg := 8
			switch v {
			case 1:
				fg = 9
			case 2:
				fg = 6
			}
			ch := "· "
			if v != 0 {
				ch = "■ "
			}
			s.color(fg, 0).raw(ch)
		}
	}
	s.pause(300)
	// Waves out from the winner's home: each wave takes the empty
	// neighbours of what it holds, a few left out at random.
	held := [][2]int{{14, 6}}
	grid[6][14] = 3
	s.put(y0+6, x0+28, "█", 15).pause(150).put(y0+6, x0+28, "■", F.mine)
	share := float64(f.Target.Amount) / 100
	if f.settled() {
		share = float64(w.Sectors) / 1000
	}
	share = min(max(share, 0), 1)
	const total = W * H
	target := int(jsRound(total * share))
	count, wave := 1, 0
	show := func() {
		s.put(20, center(40), padEnd("Sectors guarded: "+itoa(int(jsRound(float64(100*count)/total)))+"%  ", 24), 7).
			add("target "+itoa(int(f.Target.Amount))+"%", 8)
	}
	for count < target && wave < 14 {
		wave++
		var add [][2]int
	grow:
		for _, h := range held {
			for _, d := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}, {2, 0}, {-2, 0}} {
				nx, ny := h[0]+d[0], h[1]+d[1]
				if nx < 0 || ny < 0 || nx >= W || ny >= H || grid[ny][nx] == 3 || r() < 0.25 {
					continue
				}
				if grid[ny][nx] != 0 && r() < 0.7 {
					continue // a rival pocket holds out
				}
				grid[ny][nx] = 3
				add = append(add, [2]int{nx, ny})
				if count+len(add) >= target {
					break grow
				}
			}
		}
		// Draw the wave a row at a time, runs together.
		sortCells(add)
		for i := 0; i < len(add); {
			j := i
			for j+1 < len(add) && add[j+1][1] == add[i][1] && add[j+1][0] == add[j][0]+1 {
				j++
			}
			s.put(y0+add[i][1], x0+2*add[i][0], strings.Repeat("■ ", j-i+1), F.mine)
			i = j + 1
		}
		held = append(held, add...)
		count += len(add)
		show()
		s.pause(70)
	}
	claim(s, f, w, 21, F.mine, "'s fighters guard "+itoa(int(f.Target.Amount))+"% of the galaxy, "+itoa(f.Target.Each)+" or more in each.")
	legend := []seg{{"■", F.mine}, {" " + clip(w.Name, 14) + "   ", 7}}
	for i, t := range rivals {
		legend = append(legend, seg{"■", []int{9, 6}[i]}, seg{" " + clip(t.Name, 14) + "   ", 7})
	}
	legend = append(legend, seg{"·", 8}, seg{" nobody", 7})
	segs(s, 22, legend, 0, 0)
}

// sortCells orders cells by row, then column (an insertion sort: a
// wave is small).
func sortCells(a [][2]int) {
	for i := 1; i < len(a); i++ {
		for j := i; j > 0 && (a[j][1] < a[j-1][1] || a[j][1] == a[j-1][1] && a[j][0] < a[j-1][0]); j-- {
			a[j], a[j-1] = a[j-1], a[j]
		}
	}
}

// citadel is a tower's tiers, level 1 widest; the art has four.
var citadel = []struct {
	w    int
	rows [2]string
}{
	{12, [2]string{"▐█▓▓▓▓▓▓▓▓█▌", "▐█▒■▒■▒■▒■█▌"}},
	{10, [2]string{"▐█▓▓▓▓▓▓█▌", "▐█▒■▒■▒■█▌"}},
	{8, [2]string{"▐█▓▓▓▓█▌", "▐█■▒▒■█▌"}},
	{6, [2]string{"▄████▄", "█▓■■▓█"}},
}

// citadelLevel draws one tower's level lv, its base on row base at x.
func citadelLevel(s *Stream, base, x, lv int, F *frame) {
	c := citadel[lv-1]
	col := x + (12-c.w)/2
	y := base - 2*lv + 1
	for i, row := range c.rows {
		s.at(y+i, col)
		for _, ch := range row {
			fg := 15
			switch ch {
			case '■':
				fg = F.accent
			case '▒':
				fg = 8
			case '▓':
				fg = 7
			}
			s.color(fg, 0).raw(string(ch))
		}
	}
}

// bases: the winner's planets' citadels rising together, level by level.
func bases(s *Stream, f *Facts, w *Trader, F *frame) {
	n := min(max(int(f.Target.Amount), 1), 3)
	xs := [][]int{{34}, {22, 46}, {10, 34, 58}}[n-1]
	fallback := []string{"Bastion", "Ironhold", "Cinder"}
	top := min(max(f.Target.Level, 1), len(citadel))
	const base = 18
	// The ground: a curve of planet under each.
	for i, x := range xs {
		name := fallback[i]
		if i < len(w.Bases) && w.Bases[i] != "" {
			name = clip(w.Bases[i], 16)
		}
		s.put(base+1, x-3, "▄▄▓▓████████████▓▓▄▄", []int{2, 6, 3}[i])
		s.put(base+2, x-1, padEnd(padStart(name, 8+runeLen(name)/2), 16), 7)
	}
	s.pause(300)
	for lv := 1; lv <= top; lv++ {
		s.put(5, center(18), padEnd("CITADEL LEVEL "+itoa(lv), 18), 15)
		for _, x := range xs {
			citadelLevel(s, base, x, lv, F)
			s.pause(90)
		}
		s.pause(200)
	}
	// Beacons on top.
	for k := range 3 {
		star := 15
		if k%2 == 1 {
			star = F.accent
		}
		for _, x := range xs {
			s.put(base-2*top, x+5, "│", 7).put(base-2*top-1, x+5, "*", star)
		}
		s.pause(180)
	}
	rest := " holds " + f.Target.Desc + "."
	if d := f.Target.HoldDays; d == 1 {
		rest = " holds " + f.Target.Desc + ", for a day."
	} else if d > 1 {
		rest = " holds " + f.Target.Desc + ", " + itoa(d) + " days running."
	}
	claim(s, f, w, 22, F.accent, rest)
}
