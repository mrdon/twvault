package ending

import "strings"

// standings is the shared final screen in the framing's colours: a
// ledger header, the winner's name big, their stats panel, and the top
// three's bars filling. With no winner, the name and panel give way to
// a line saying so.
func standings(s *Stream, f *Facts, F *frame) {
	w := f.winner()
	s.cls()
	rule := func(row int) {
		s.put(row, 1, "░░▒▒▓▓", F.band).add(strings.Repeat("█", 67), F.edge).add("▓▓▒▒░░", F.band)
	}
	rule(1)
	spaced := strings.Join(strings.Split(F.ledger, ""), " ")
	segs(s, 2, fit([]seg{{spaced, 15}, {"  ·  ", F.edge}, {up(f.Game), F.hi}}, 79, 2), 0, 0)
	rule(3)
	if w == nil {
		segs(s, 5, fit([]seg{{"── ", 8}, {"NOBODY FINISHED AHEAD IN THE " + up(f.Game), F.accent}, {" ──", 8}}, 79, 1), 14, 0)
		s.pause(250)
		top3(s, f, nil, F, 8)
		s.at(24, 1).color(7, 0)
		return
	}
	name := up(w.Name)
	next := 11
	switch {
	case fitsTall(name):
		s.big(5, name, F.nameGrad, &F.nameShadow, false)
		next = 13
	case fitsSmall(name):
		s.big(6, name, F.nameGrad, nil, true)
	default:
		// Too long for the big font: plain and bright.
		name = clip(name, 79)
		s.put(8, center(runeLen(name)), name, 15)
	}
	title := "VICTOR OF THE "
	if !F.good {
		title = "MASTER OF THE "
	}
	segs(s, next, fit([]seg{{"── ", 8}, {title + up(f.Game), F.accent}, {" ──", 8}}, 79, 1), 14, 0)
	const bx, bw = 6, 66
	by := next + 2
	s.box(by, bx, bw, 4, F.edge, 0, true)
	// v2 may reach the box's right edge, as the prototype's longest rank
	// did, but no further.
	row := func(y int, k1, v1, k2, v2 string) {
		s.put(by+y, bx+2, padEnd(k1, 10), F.hi).add(padEnd(clip(v1, 23), 23), 15)
		s.put(by+y, bx+37, padEnd(k2, 12), F.hi).add(clip(v2, bw+2-(37+12)), 15)
	}
	won := "Won by"
	if f.settled() {
		won = "Ahead by"
	}
	side := "Federation"
	if !F.good {
		side = "Underground"
	}
	row(1, won, f.Target.Label, "Ship", w.Ship)
	row(2, "Day", f.dayOf(), "Rank", w.Rank)
	row(3, "Credits", comma(w.wealth()), "Experience", comma(w.Experience))
	row(4, "Planets", itoa(w.Planets), "Alignment", side)
	s.pause(250)
	top3(s, f, w, F, by+7)
	s.at(24, 1).color(7, 0)
}

// top3 is the first three traders from row y0, bars filling.
func top3(s *Stream, f *Facts, w *Trader, F *frame, y0 int) {
	for i := 0; i < len(f.Traders) && i < 3; i++ {
		tr := &f.Traders[i]
		y := y0 + i
		if y > 24 {
			return
		}
		pct := min(max(tr.Pct, 0), 100)
		if w != nil && tr.Name == w.Name && !f.settled() {
			pct = 100
		}
		fg, barFg := 7, F.edge
		if i == 0 {
			fg, barFg = 15, F.accent
		}
		s.put(y, 4, itoa(i+1), []int{F.accent, 7, 6}[i]).add("  "+padEnd(clip(tr.Name, 11), 11), fg)
		bar(s, y, 20, 26, pct, barFg, 8, 4)
		room := 80 - 53 // the label runs from column 53
		if tr.Rival {
			room -= len(" (rival)")
		}
		s.put(y, 47, padStart(itoa(pct), 3)+"%", 15).add("  "+clip(tr.WinLabel, room), 7)
		if tr.Rival {
			s.add(" (rival)", 8)
		}
	}
}
