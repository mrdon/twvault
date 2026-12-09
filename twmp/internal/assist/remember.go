package assist

import (
	"fmt"
	"strconv"
)

// The player's last answer to a question becomes its next default, so
// a count typed once needn't be typed again (Keep turns and Stop at %
// were the first such; colonize's trips and group keep theirs in their
// own notes). Sector targets are never remembered: the next errand goes
// somewhere else, and the player would first have to erase the old one.
// Answers are kept in the notebook by a key naming the question:
// "rounds", "explore", "probes", "script:<id>:<ask>".

// lastOr is the remembered answer to a question, else def.
func (h *helper) lastOr(key, def string) string {
	if a, ok := h.nb.Last[key]; ok && a != "" {
		return a
	}
	return def
}

// lastCount is lastOr for a count.
func (h *helper) lastCount(key string, def int) int {
	if n, err := strconv.Atoi(h.nb.Last[key]); err == nil && n > 0 {
		return n
	}
	return def
}

// remember keeps an answer as the question's next default.
func (h *helper) remember(key string, answer any) {
	if h.nb.Last == nil {
		h.nb.Last = map[string]string{}
	}
	h.nb.Last[key] = fmt.Sprint(answer)
}

// Keys of the remembered counts.
const (
	lastRounds  = "rounds"
	lastExplore = "explore"
	lastProbes  = "probes"
)
