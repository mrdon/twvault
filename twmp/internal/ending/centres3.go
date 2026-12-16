package ending

import "strings"

// timeUp: the Time win's centrepiece. The game's last days tick by on
// the chronometer, time runs out, and the score tally fills for the
// top three, the winner's highest.
func timeUp(s *Stream, f *Facts, w *Trader, F *frame) {
	last := f.Days
	if last <= 0 {
		last = f.Day
	}
	last = max(last, 1)
	final := gold
	if !F.good {
		final = blood
	}
	clear := func() {
		for y := 6; y <= 13; y++ {
			s.at(y, 1).raw("\x1b[2K")
		}
	}
	for d := max(last-3, 1); d <= last; d++ {
		clear()
		if d < last {
			s.big(6, "DAY "+itoa(d), grad(7, 7, 7, 7, 8, 8, 8), &shadow, false)
			s.pause(260)
			continue
		}
		s.big(6, "DAY "+itoa(d), final, &shadow, false)
		s.pause(300)
	}
	for k := range 3 {
		fg := F.accent
		if k%2 == 1 {
			fg = 15
		}
		segs(s, 15, []seg{{"── ", 8}, {"TIME RUNS OUT", fg}, {" ──", 8}}, 0, 0)
		s.pause(160)
	}
	// The tally: the top three's scores counted up together.
	top := f.Traders
	if len(top) > 3 {
		top = top[:3]
	}
	var most int64
	for _, t := range top {
		most = max(most, t.Score)
	}
	const steps, bw = 5, 30
	for i := 1; i <= steps; i++ {
		for j, t := range top {
			y := 17 + j
			fg := 7
			if t.Name == w.Name {
				fg = F.mine
			}
			full := 0
			if most > 0 {
				full = int(jsRound(float64(bw) * float64(t.Score) / float64(most)))
			}
			n := int(jsRound(float64(full*i) / steps))
			score := int64(jsRound(float64(t.Score) * float64(i) / steps))
			s.put(y, 8, itoa(j+1), []int{F.accent, 7, 6}[j]).add("  "+padEnd(clip(t.Name, 14), 14), fg)
			s.put(y, 26, strings.Repeat("█", n), fg).add(strings.Repeat("░", bw-n), 8)
			s.put(y, 58, padStart(comma(score), 9), 15)
		}
		s.pause(90)
	}
	claim(s, f, w, 21, F.mine, " holds the highest score when time runs out: "+comma(w.Score)+".")
}
