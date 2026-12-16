package ending

import "strings"

// The victory ending is built in layers, each one of a small set:
//
//	framing by the winner's alignment (1.03d: 0 or more good, below evil)
//	  good: the Federation. An official relay, ordered and calm, blue,
//	        white and gold; signed by the Council.
//	  evil: the Underground. A hijacked frequency, glitches and static,
//	        red, black and magenta; signed by no one.
//	x centrepiece by win type (centres.go)
//	+ the shared final standings, in the framing's colours.

// frame is a framing's palette and words.
type frame struct {
	good                        bool
	band, edge, accent, dim, hi int
	mine, prompt                int
	nameGrad                    []paint
	nameShadow                  paint
	head, ledger, sign          string
	more, last                  string
}

var (
	federation = &frame{
		good: true, band: 1, edge: 9, accent: 14, dim: 8, hi: 11, mine: 11, prompt: 11,
		nameGrad:   []paint{solid(15), solid(15), solid(11), solid(11), solid(3), solid(3), tex('▓', 3)},
		nameShadow: tex('░', 1),
		head:       "FEDERATION RECORD OF VICTORY", ledger: "FEDERATION ROLL OF HONOUR",
		sign: "── Office of the Federation Council, Sol ──",
		more: "[ Press any key to continue ]", last: "[ Press any key for the podium ]",
	}
	underground = &frame{
		band: 4, edge: 13, accent: 12, dim: 8, hi: 13, mine: 13, prompt: 13,
		nameGrad:   []paint{solid(15), solid(12), solid(12), solid(4), solid(4), tex('▓', 4), tex('▒', 5)},
		nameShadow: tex('░', 5),
		head:       "UNDERGROUND FREQUENCY 13.13", ledger: "THE UNDERGROUND LEDGER",
		sign: "-- this broadcast never happened --",
		more: "-=[ hit a key, if you dare ]=-", last: "-=[ hit a key: the podium ]=-",
	}
)

// framing is the frame for a result led by t (nil: nobody, the
// Federation's).
func framing(t *Trader) *frame {
	if t != nil && t.Alignment < 0 {
		return underground
	}
	return federation
}

// Victory is the winner's ending: the framing's opening, the
// centrepiece for the win, then the final standings. With no winner it
// is Defeat's ending, for nobody.
func Victory(f Facts) *Stream {
	w := f.winner()
	if w == nil {
		return Defeat(f, "")
	}
	F := framing(w)
	s := newStream()
	if F.good {
		fedOpen(s, &f, w, F)
	} else {
		ugOpen(s, &f, w, F)
	}
	s.cls()
	c, ok := centres[f.Target.Win]
	if !ok {
		c = centre{title(f.Target.Label), caption}
	}
	chrome(s, &f, F, c.title)
	c.draw(s, &f, w, F)
	s.pause(300)
	s.prompt(F.more, F.prompt, false)
	s.mark("final")
	standings(s, &f, F)
	s.pause(300)
	s.prompt(F.last, F.prompt, true)
	return s.end()
}

// chrome is the centrepiece's header and foot, in the framing's look.
func chrome(s *Stream, f *Facts, F *frame, title string) {
	if F.good {
		s.box(1, 1, 76, 1, F.edge, F.band, false)
		segs(s, 2, fit([]seg{{F.head, 15}, {" · ", F.edge}, {up(f.Game), 14}}, 74, 2), 0, 0)
		s.color(7, 0)
	} else {
		// A torn header: a jagged rule under a pirate call sign.
		segs(s, 1, fit([]seg{{"▓▒░ ", 4}, {F.head, 13}, {" · ", 4}, {up(f.Game), 12}, {" ░▒▓", 4}}, 79, 3), 0, 0)
		r := rng(31)
		var line strings.Builder
		for range 79 {
			if r() < 0.5 {
				line.WriteString("▄")
			} else {
				line.WriteString("▀")
			}
		}
		s.put(2, 1, line.String(), 4)
	}
	segs(s, 4, []seg{{title, F.accent}}, 0, 0)
	segs(s, 24, []seg{{F.sign, F.dim}}, 0, 0)
}

// ---- openings: screen one, who is speaking and what they say.

func fedOpen(s *Stream, f *Facts, w *Trader, F *frame) {
	s.cls()
	s.box(1, 1, 76, 1, F.edge, F.band, false)
	segs(s, 2, []seg{{" FEDERATION SUBSPACE RELAY ", 15}, {"·", F.edge}, {" PRIORITY ONE · ALL TRADERS ", 14}}, 0, 0)
	for range 2 {
		s.put(6, 4, "■ INCOMING TRANSMISSION", 15).pause(200)
		s.put(6, 4, "■ INCOMING TRANSMISSION", 9).pause(150)
	}
	s.put(6, 4, "■ INCOMING TRANSMISSION", 15)
	s.put(7, 4, "Authenticating Council seal ", 8).add(strings.Repeat("░", 20), 8)
	for i := 1; i <= 10; i++ {
		s.put(7, 32, strings.Repeat("█", 2*i), 9).pause(40)
	}
	s.put(7, 54, "VERIFIED", 14).pause(250)
	const L, ms = 4, 14
	segs(s, 10, fit([]seg{{"TO ALL TRADERS OF THE ", 15}, {up(f.Game), 11}, {":", 15}}, 80-L, 1), ms, L)
	segs(s, 12, []seg{{"The Federation Council has certified the census of day ", 7}, {itoa(f.Day), 15}, {".", 7}}, ms, L)
	verb := " is victorious by "
	if f.settled() {
		verb = " finishes ahead at the end date, by "
	}
	segs(s, 13, fit([]seg{{w.Rank + " ", 7}, {up(w.Name), 14}, {verb, 7}, {f.Target.Label, 11}, {".", 7}}, 80-L, 1), ms, L)
	segs(s, 15, []seg{{"Let the record show it.", 8}}, ms, L)
	s.pause(300)
	s.prompt(F.more, F.prompt, false)
}

func ugOpen(s *Stream, f *Facts, w *Trader, F *frame) {
	r := rng(41)
	s.cls()
	// The Federation's relay, cut into.
	s.box(1, 1, 76, 1, 9, 1, false)
	segs(s, 2, []seg{{" FEDERATION SUBSPACE RELAY · ROUTINE TRAFFIC ", 15}}, 0, 0)
	s.pause(400)
	for y := 8; y <= 11; y++ {
		s.at(y, 1)
		for range 79 {
			v := r()
			fg := 13
			if v < 0.5 {
				fg = 5
			} else if v < 0.8 {
				fg = 4
			}
			ch := "▓"
			if v < 0.4 {
				ch = " "
			} else if v < 0.7 {
				ch = "░"
			} else if v < 0.9 {
				ch = "▒"
			}
			s.color(fg, 0).raw(ch)
		}
	}
	s.pause(120)
	for y := 1; y <= 13; y++ {
		s.at(y, 1).raw("\x1b[K")
	}
	s.typ(3, center(27), "<<< SIGNAL  HIJACKED >>>", 12, 16)
	// The call sign, torn sideways, then snapping true.
	cells := bigCells("UNDERGROUND", grad(13, 13, 5, 5, 4, 4, 4), nil, true)
	x0 := center(len(cells[0]))
	draw := func(offs [4]int) {
		for i, row := range cells {
			s.at(6+i, 1).raw("\x1b[2K")
			s.cells(6+i, x0+offs[i], row)
		}
	}
	draw([4]int{3, -4, 6, -2})
	s.pause(160)
	draw([4]int{-2, 2, -3, 1})
	s.pause(120)
	draw([4]int{0, 0, 0, 0})
	s.pause(200)
	const L, ms = 6, 14
	segs(s, 12, fit([]seg{{"To every smuggler, pirate and cutthroat in the ", 7}, {up(f.Game), 12}, {":", 7}}, 80-L, 1), ms, L)
	verb := " has taken it all, by "
	if f.settled() {
		verb = " outlasted them all, by "
	}
	segs(s, 14, fit([]seg{{up(w.Name), 13}, {verb, 7}, {f.Target.Label, 12}, {".", 7}}, 80-L, 0), ms, L)
	segs(s, 15, []seg{{"The Feds can file their census. It changes nothing.", 7}}, ms, L)
	segs(s, 17, []seg{{"Raise a glass. Then hide it.", 8}}, ms, L)
	s.pause(300)
	s.prompt(F.more, F.prompt, false)
}
