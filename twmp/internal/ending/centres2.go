package ending

import "strings"

// planet is a sphere lit from the left (11x5).
var planetArt = []string{"  ▄█████▄  ", "▐████████▓▌", "█████████▓▒", "▐██████▓▓▒▌", "  ▀▓▓▓▒▒▀  "}

func planet(s *Stream, y, x, body int) {
	for i, row := range planetArt {
		var cs []*cell
		for _, ch := range row {
			switch ch {
			case ' ':
				cs = append(cs, nil)
			case '▓':
				cs = append(cs, &cell{ch, body & 7, 0})
			case '▒':
				cs = append(cs, &cell{ch, 8, 0})
			default:
				cs = append(cs, &cell{ch, body, 0})
			}
		}
		s.cells(y+i, x, cs)
	}
}

// banner is its owner's flag on a pole above a planet; flag 0 draws the
// pole bare.
func banner(s *Stream, y, x, flag int) {
	top, under := "    ", "    "
	if flag != 0 {
		top, under = "████", "▀▀▀▀"
	}
	s.put(y-3, x+5, "▐", 7).add(top, flag)
	s.put(y-2, x+5, "▐", 7).add(under, flag)
	s.put(y-1, x+5, "▐", 7)
}

// lastWord is a name's last word: "Baron Bob" is "Bob".
func lastWord(name string) string {
	f := strings.Fields(name)
	if len(f) == 0 {
		return name
	}
	return f[len(f)-1]
}

// capitals: each rival's capital, its flag struck and the winner's run
// up. The game has no capital names to give, so they are made up.
func capitals(s *Stream, f *Facts, w *Trader, F *frame) {
	type capital struct {
		name, owner   string
		flag, body, x int
	}
	var caps []capital
	rivals := others(f, w, 2)
	for i, t := range rivals {
		name := []string{lastWord(t.Name) + "'s Rest", "Velvet"}[i]
		caps = append(caps, capital{clip(name, 14), clip(t.Name, 14), []int{9, 6}[i], []int{10, 14}[i], []int{10, 37}[i]})
	}
	home := capital{clip("Harbor "+lastWord(w.Name), 14), clip(w.Name, 14), F.mine, 11, 64}
	caps = append(caps, home)
	for _, c := range caps {
		planet(s, 10, c.x, c.body)
		banner(s, 10, c.x, c.flag)
		s.put(16, c.x+5-runeLen(c.name)/2, c.name, 7)
		s.put(17, c.x+5-(runeLen(c.owner)+2)/2, "("+c.owner+")", 8)
	}
	s.pause(400)
	by := "by " + clip(w.Name, 12)
	for _, c := range caps[:len(rivals)] {
		// Under attack: the planet flashes, the flag comes down.
		for range 2 {
			planet(s, 10, c.x, 12)
			s.pause(110)
			planet(s, 10, c.x, c.body)
			s.pause(90)
		}
		banner(s, 10, c.x, 0)
		s.pause(250)
		banner(s, 10, c.x, F.mine)
		s.put(17, c.x-2, strings.Repeat(" ", 15), 7)
		s.put(17, c.x+1, "CAPTURED", F.accent)
		s.put(18, c.x+5-runeLen(by)/2, by, 8)
		s.pause(300)
	}
	s.put(18, home.x+3, "HELD", F.accent)
	claim(s, f, w, 21, F.mine, " holds every capital in the game, their own among them.")
}

// money: the credit count rolling up in the small big font while
// credits fall, then where they are kept.
func money(s *Stream, f *Facts, w *Trader, F *frame) {
	r := rng(61)
	total := w.wealth()
	steps := []float64{0.1, 0.3, 0.55, 0.78, 0.93, 1}
	var drops [][2]int
	for i, frac := range steps {
		for _, d := range drops {
			s.put(d[0], d[1], " ", 7)
		}
		kept := drops[:0]
		for _, d := range drops {
			if d[0]+2 < 21 {
				kept = append(kept, [2]int{d[0] + 2, d[1]})
			}
		}
		drops = kept
		for range 6 {
			y := 6 + pick(r, 2)
			drops = append(drops, [2]int{y, 3 + pick(r, 75)})
		}
		fg := 6
		if i%2 == 1 {
			fg = 14
		}
		for _, d := range drops {
			if d[0] < 8 || d[0] > 12 {
				s.put(d[0], d[1], "$", fg)
			}
		}
		n := comma(int64(jsRound(float64(total) * frac)))
		for y := 8; y <= 11; y++ {
			s.at(y, 1).raw("\x1b[2K")
		}
		s.big(8, n, grad(15, 14, 14, 14, 6, 6, 6), nil, true)
		if i < 4 {
			s.pause(60)
		} else {
			s.pause(200)
		}
	}
	for _, d := range drops {
		s.put(d[0], d[1], " ", 7)
	}
	segs(s, 13, []seg{{"CREDITS", F.accent}}, 0, 0)
	line := func(y int, k string, v int64) {
		s.put(y, 22, k+strings.Repeat(".", max(0, 24-runeLen(k))), 8).add(padStart(comma(v), 12), 15)
		s.pause(150)
	}
	line(15, "Aboard ship ", w.Credits)
	line(16, "Galactic Bank ", w.Bank)
	line(17, "Citadel treasuries ", w.Treasuries)
	claim(s, f, w, 20, F.accent, " passes "+comma(f.Target.Amount)+" credits"+holding("them", f.Target.HoldDays)+".")
}

// exp: the game's own rank ladder (good titles or evil, by the
// framing), its top eight rungs to the winner's level, the winner
// climbing it.
func exp(s *Stream, f *Facts, w *Trader, F *frame) {
	names := goodRanks
	if !F.good {
		names = evilRanks
	}
	top := max(rankLevel(w.Experience), 1)
	var ladder []string
	var pts []int64
	for l := max(top-7, 1); l <= top; l++ {
		ladder = append(ladder, names[l])
		pts = append(pts, floors[l])
	}
	const y0, col = 6, 28
	for i := range ladder {
		k := len(ladder) - 1 - i
		s.put(y0+2*i, col, "│", 8).add(" "+padEnd(ladder[k], 20), 8)
		s.put(y0+2*i, col+23, padStart(comma(pts[k]), 7), 8)
	}
	s.pause(300)
	for k := range ladder {
		y := y0 + 2*(len(ladder)-1-k)
		if k > 0 {
			py := y + 2
			s.put(py, col-3, "  ", 0).put(py, col, "│", 8).add(" "+padEnd(ladder[k-1], 20), 7)
		}
		s.put(y, col-3, "»", F.accent).put(y, col, "█", F.mine).add(" "+padEnd(ladder[k], 20), 15)
		s.put(y, col+23, padStart(comma(pts[k]), 7), F.accent)
		if k < len(ladder)-1 {
			s.pause(260)
		} else {
			s.pause(400)
		}
	}
	tag := " " + comma(w.Experience)
	s.put(y0, col+32, "« "+clip(up(w.Name), 80-(col+32)-2-runeLen(tag))+tag, F.mine)
	claim(s, f, w, 22, F.mine, " passes "+comma(f.Target.Amount)+" experience points"+holding("it", f.Target.HoldDays)+".")
}
