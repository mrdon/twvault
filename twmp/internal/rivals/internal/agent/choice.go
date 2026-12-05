package agent

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
)

// Option is one choice a rival weighs (a focus, an ambition) and its
// score, with how the score was reached so the log can say why.
type Option struct {
	Name  string
	Score int
	Why   string
	// Off: scored, for the log, but not to be chosen (a focus whose
	// goals don't exist yet).
	Off bool
}

// pickTop is how many of the best options the roll is among.
const pickTop = 3

// Pick chooses among the best few options with a weighted roll on the
// rival's seeded source, rather than always taking the best: the main
// lever against one optimised AI (victories.md, "Variety"), and still
// deterministic. Options under half the best don't take part, so a
// rival never does something far out of character on a bad roll. The
// zero Option when none can be chosen.
func Pick(opts []Option, r *rand.Rand) Option {
	var in []Option
	for _, o := range Ranked(opts) {
		if o.Off || o.Score <= 0 || len(in) == pickTop || len(in) > 0 && o.Score*2 < in[0].Score {
			continue
		}
		in = append(in, o)
	}
	if len(in) <= 1 {
		if len(in) == 0 {
			return Option{}
		}
		return in[0]
	}
	total := 0
	for _, o := range in {
		total += o.Score
	}
	n := r.IntN(total)
	for _, o := range in {
		if n < o.Score {
			return o
		}
		n -= o.Score
	}
	return in[len(in)-1]
}

// Ranked is opts best first; ties keep their given order, so the
// result never depends on anything but the scores and that order.
func Ranked(opts []Option) []Option {
	out := slices.Clone(opts)
	slices.SortStableFunc(out, func(a, b Option) int { return b.Score - a.Score })
	return out
}

// Brief lists options for a log line, best first: "trade 562;
// explore 300; raid 0 (no goals)".
func Brief(opts []Option) string {
	var b strings.Builder
	for i, o := range Ranked(opts) {
		if i > 0 {
			b.WriteString("; ")
		}
		fmt.Fprintf(&b, "%s %d", o.Name, o.Score)
		if o.Off {
			b.WriteString(" (no goals)")
		}
	}
	return b.String()
}
