package ending

import "strings"

// Defeat is the ending for anyone but the winner (viewer: their trader
// name, which may be missing from Traders, as for one who joined late):
// "Signal lost". The link breaks up into static; DEFEAT, bleeding, dust
// falling from it; the news, and how close they came; NO CARRIER. Then
// the final standings in the winner's framing. With no winner, the news
// is that time ran out with nobody ahead.
func Defeat(f Facts, viewer string) *Stream {
	w := f.winner()
	me := f.find(viewer)
	F := framing(w)
	s := newStream()
	r := rng(21)
	s.cls()
	s.typ(2, center(28), "<< SUBSPACE LINK UNSTABLE >>", 12, 18)
	s.pause(200)
	// Static: rows of noise in greys, then wiped band by band.
	for y := 5; y <= 16; y++ {
		s.at(y, 1)
		for range 79 {
			v := r()
			fg := 15
			if v < 0.5 {
				fg = 8
			} else if v < 0.85 {
				fg = 7
			}
			ch := "▓"
			if v < 0.35 {
				ch = " "
			} else if v < 0.65 {
				ch = "░"
			} else if v < 0.88 {
				ch = "▒"
			}
			s.color(fg, 0).raw(ch)
		}
	}
	s.pause(150)
	for y := 5; y <= 16; y++ {
		s.at(y, 1).raw("\x1b[K")
		s.pause(20)
	}
	s.put(2, 1, strings.Repeat(" ", 79), 7)
	// DEFEAT, a letter at a time.
	s.bigLetters(4, "DEFEAT", blood, &shadow, 110)
	s.pause(200)
	// Dust falls from it.
	var prev [][2]int
	for fr := range 5 {
		for _, p := range prev {
			s.put(p[0], p[1], " ", 7)
		}
		prev = prev[:0]
		for range 16 {
			y := 12 + pick(r, 2) + fr
			x := 13 + pick(r, 54)
			if y > 16 {
				continue
			}
			ch, fg := "∙", 8
			if r() < 0.5 {
				ch = "░"
			}
			if fr < 2 {
				fg = 4
			}
			s.put(y, x, ch, fg)
			prev = append(prev, [2]int{y, x})
		}
		s.pause(90)
	}
	for _, p := range prev {
		s.put(p[0], p[1], " ", 7)
	}
	news(s, &f, w)
	s.pause(300)
	finish(s, &f, me)
	s.pause(600)
	s.put(23, center(10), "NO CARRIER", 8)
	s.pause(300)
	s.prompt("[ Press any key for the standings ]", 7, false)
	s.mark("final")
	standings(s, &f, F)
	s.pause(300)
	s.prompt(F.last, F.prompt, true)
	return s.end()
}

// news is who won (or that nobody did), rows 14 and 15.
func news(s *Stream, f *Facts, w *Trader) {
	var day string
	if f.Days > 0 {
		day = "Day " + itoa(f.Day) + " of " + itoa(f.Days) + "."
	} else {
		day = "Day " + itoa(f.Day) + "."
	}
	switch {
	case w == nil:
		segs(s, 14, fit([]seg{{"Time is up in the ", 7}, {up(f.Game), 15}, {". Nobody finishes ahead.", 7}}, 79, 1), 20, 0)
		segs(s, 15, []seg{{"The end date came with no trader in front. " + day, 8}}, 0, 0)
	case f.settled():
		segs(s, 14, fit([]seg{{up(w.Name), 12}, {" finishes ahead in the ", 7}, {up(f.Game), 15}, {" by ", 7}, {f.Target.Label, 14}, {".", 7}}, 79, 0), 20, 0)
		segs(s, 15, []seg{{"The game ran to its end date. " + day, 8}}, 0, 0)
	default:
		segs(s, 14, fit([]seg{{up(w.Name), 12}, {" has won the ", 7}, {up(f.Game), 15}, {" by ", 7}, {f.Target.Label, 14}, {".", 7}}, 79, 0), 20, 0)
		segs(s, 15, fit([]seg{{capFirst(f.Target.Desc) + ", " + f.Target.Hold + ". " + day, 8}}, 79, 0), 0, 0)
	}
}

// finish is the viewer's place, and a bar of how close they came.
func finish(s *Stream, f *Facts, me *Trader) {
	const bx, bw = 12, 54
	s.box(17, bx, bw, 3, 8, 0, true)
	if me == nil {
		s.put(19, bx+3, "You have no finish in this game.", 7)
		return
	}
	pct := min(max(me.Pct, 0), 100)
	s.put(18, bx+3, "Your finish  ", 7).add(ordinal(f.place(me.Name))+" of "+itoa(len(f.Traders)), 15)
	s.put(18, bx+31, clip(me.WinLabel, bw-30), 11)
	s.put(19, bx+3, "", 7)
	bar(s, 19, bx+3, 40, pct, 12, 8, 5)
	s.put(19, bx+45, padStart(itoa(pct), 3)+"%", 15)
	s.put(20, bx+3, clip(capFirst(me.Note), bw-2), 8)
}
