package assist

import (
	"fmt"
	"slices"
	"strings"
)

// Beats as they come, folded and put into words.

// beats is a scene's beats as a dry run makes them.
type beats []Beat

// add appends b: a warp that carries on from the last move joins it,
// and an avoid already said for this leg isn't said again.
func (bs *beats) add(b Beat) {
	n := len(*bs)
	if n > 0 && b.T == beatMove {
		last := &(*bs)[n-1]
		if last.T == beatMove && last.Guess == b.Guess && len(last.Path) > 0 && len(b.Path) > 0 && last.Path[len(last.Path)-1] == b.Path[0] {
			last.Path = append(last.Path, b.Path[1:]...)
			last.Turns += b.Turns
			last.key = beatKey(*last)
			return
		}
	}
	if b.T == beatAvoid {
		for i := n - 1; i >= 0 && ((*bs)[i].T == beatMove || (*bs)[i].T == beatAvoid); i-- {
			if (*bs)[i].T == beatAvoid && (*bs)[i].At == b.At {
				return
			}
		}
	}
	b.key = beatKey(b)
	*bs = append(*bs, b)
}

// beatKey is what makes two beats the same round of a loop: what and
// where, not the amounts a trade guesses.
func beatKey(b Beat) string {
	k := fmt.Sprintf("%s@%d%v", b.T, b.At, b.Path)
	if b.T == beatTrade {
		return k
	}
	return k + b.Label
}

// Loops fold once they repeat this often.
const minLoopRounds = 2

// maxLoopBeats is the longest round a fold looks for.
const maxLoopBeats = 12

// fold folds rounds that repeat into one round and a loop beat after
// it. capped: the dry run stopped before the loop did (its count is a
// floor).
func fold(in []Beat, capped bool) []Beat {
	var out []Beat
	for i := 0; i < len(in); {
		p, k := bestRun(in, i)
		if k < minLoopRounds {
			out = append(out, in[i])
			i++
			continue
		}
		from, to := len(out), len(out)+p-1
		out = append(out, in[i:i+p]...)
		label := "x " + plural(k, "round")
		if rest := in[i+p*k:]; capped && (len(rest) == 0 || len(rest) == 1 && rest[0].T == beatEnd) {
			label = fmt.Sprintf("x %d+ rounds", k)
		}
		guess := !slices.ContainsFunc(in[i:i+p], func(b Beat) bool { return !b.Guess })
		out = append(out, Beat{T: beatLoop, From: &from, To: &to, Times: k, Label: label, Guess: guess})
		i += p * k
	}
	return out
}

// bestRun is the round length starting at i that repeats over the most
// beats, and how many times it runs.
func bestRun(in []Beat, i int) (period, times int) {
	best := 0
	for p := 1; p <= maxLoopBeats && i+2*p <= len(in); p++ {
		k := 1
		for i+(k+1)*p <= len(in) && sameRun(in[i:i+p], in[i+k*p:i+(k+1)*p]) {
			k++
		}
		if k >= minLoopRounds && k*p > best {
			best, period, times = k*p, p, k
		}
	}
	return period, times
}

func sameRun(a, b []Beat) bool {
	return slices.EqualFunc(a, b, func(x, y Beat) bool { return x.key == y.key && x.T != beatEnd })
}

// sceneSteps puts the beats into plain words, each line pointing at its
// beats. An avoid joins the move that goes round it.
func (h *helper) sceneSteps(bs []Beat) []SceneStep {
	steps := []SceneStep{}
	at := map[int]int{} // beat index -> step index
	var avoids []int
	for i := 0; i < len(bs); i++ {
		b := bs[i]
		if n, k := searchRun(bs, i); n > 0 {
			ids := []int{}
			for j := i; j < i+k; j++ {
				ids = append(ids, j)
				at[j] = len(steps)
			}
			text := fmt.Sprintf("Explore ~%s past the map (illustrative)", plural(n, "unknown sector"))
			if slices.ContainsFunc(bs[i:i+k], func(b Beat) bool { return b.T == beatScan }) {
				text = fmt.Sprintf("Explore ~%s past the map, scanning ahead (illustrative)", plural(n, "unknown sector"))
			}
			steps = append(steps, SceneStep{Text: text, Beats: ids})
			i += k - 1
			continue
		}
		if b.T == beatAvoid {
			avoids = append(avoids, i)
			continue
		}
		text := h.stepText(b, at)
		ids := []int{i}
		if b.T == beatMove && len(avoids) > 0 {
			var round []string
			for _, j := range avoids {
				round = append(round, fmt.Sprint(bs[j].At))
				at[j] = len(steps)
			}
			text = strings.Replace(text, " (", ", around "+strings.Join(round, ", ")+" (", 1)
			ids, avoids = append(avoids, i), nil
		}
		at[i] = len(steps)
		steps = append(steps, SceneStep{Text: text, Beats: ids})
	}
	for _, j := range avoids {
		steps = append(steps, SceneStep{Text: fmt.Sprintf("Keep out of %d: %s", bs[j].At, bs[j].Why), Beats: []int{j}})
	}
	return steps
}

// searchRun is the search past the map that starts at beat i: how
// many placeholder sectors it explores and how many beats it takes (a
// run of guessed scans, moves and explores); 0 if none starts there.
func searchRun(bs []Beat, i int) (sectors, n int) {
	for j := i; j < len(bs) && bs[j].Guess; j++ {
		switch bs[j].T {
		case beatExplore:
			sectors++
		case beatScan, beatMove:
			// Part of the search only on the way into a new sector.
			if !leadsToExplore(bs, j) {
				return runOf(sectors, j-i)
			}
		default:
			return runOf(sectors, j-i)
		}
		n = j - i + 1
	}
	return runOf(sectors, n)
}

// leadsToExplore is whether beat j (a scan or a move) goes on, through
// a move, into a guessed explore.
func leadsToExplore(bs []Beat, j int) bool {
	for k := j + 1; k < len(bs) && k <= j+2; k++ {
		switch {
		case bs[k].T == beatExplore && bs[k].Guess:
			return bs[k-1].T == beatMove
		case bs[k].T != beatMove || bs[j].T == beatMove:
			return false
		}
	}
	return false
}

func runOf(sectors, n int) (int, int) {
	if sectors == 0 {
		return 0, 0
	}
	return sectors, n
}

// guessText is a beat past the map in words: no sector numbers, since
// the placeholders are none.
func (h *helper) guessText(b Beat) string {
	switch b.T {
	case beatMove:
		to := b.Path[len(b.Path)-1]
		switch {
		case to > 0:
			return fmt.Sprintf("Fly back to %d the way it came (%s, assumed)", to, plural(b.Turns, "turn"))
		case b.Label != "":
			return fmt.Sprintf("Fly %s (%s, assumed)", b.Label, plural(b.Turns, "turn"))
		case h.dry != nil && h.dry.fog.inPair(to):
			return fmt.Sprintf("Cross to the pair's other port (%s)", plural(b.Turns, "turn"))
		}
		return fmt.Sprintf("Fly on into unknown sectors (%s, illustrative)", plural(b.Turns, "turn"))
	case beatFind:
		return "Find " + b.Label
	case beatTrade:
		return "Trade at the pair's port (illustrative)"
	}
	return upFirst(b.T + " (illustrative)")
}

// stepText is one beat in words.
func (h *helper) stepText(b Beat, at map[int]int) string {
	if b.Guess && b.T != beatLoop {
		return h.guessText(b)
	}
	switch b.T {
	case beatMove:
		return fmt.Sprintf("Fly to %d (%s)", b.Path[len(b.Path)-1], plural(b.Turns, "turn"))
	case beatTrade:
		return fmt.Sprintf("Trade at %d: %s", b.At, b.Label)
	case beatBuy:
		return fmt.Sprintf("Buy at %s: %s", h.placeName(b.At), b.Label)
	case beatScan:
		return fmt.Sprintf("%s at %d", upFirst(b.Label), b.At)
	case beatExplore:
		return fmt.Sprintf("Explore %d: %s", b.At, b.Label)
	case beatRisk:
		return fmt.Sprintf("At %d: %s", b.At, b.Why)
	case beatAct:
		return fmt.Sprintf("%s at %d", upFirst(b.Label), b.At)
	case beatLoop:
		from, to := at[*b.From]+1, at[*b.To]+1
		if from == to {
			return fmt.Sprintf("Repeat step %d, %s", from, b.Label)
		}
		return fmt.Sprintf("Repeat steps %d-%d, %s", from, to, b.Label)
	case beatEnd:
		return fmt.Sprintf("Ends: %s (%s)", strings.TrimSuffix(b.Label, "."), plural(b.Turns, "turn"))
	}
	return b.Label
}

// placeName is a sector as a step names it: "StarDock (1)".
func (h *helper) placeName(s int) string {
	if s != 0 && s == h.w.StarDock() {
		return fmt.Sprintf("StarDock (%d)", s)
	}
	return fmt.Sprint(s)
}

func upFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
