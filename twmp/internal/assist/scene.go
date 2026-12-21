package assist

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"slices"
)

// Scenes are what Bridge's viewscreen animates (twmp/docs/bridge.md,
// "Scene interfaces", which the json names below follow): a draft's
// dry run (dryrun.go) or the course a move errand takes, as a document
// the browser lays out and plays. The document is built from the
// player's notebook alone, so fog of war holds in the picture too.

// Scene is one scene document.
type Scene struct {
	ID      string      `json:"id"`
	Kind    string      `json:"kind"` // SceneKindPlan or SceneKindMove
	Title   string      `json:"title"`
	Here    int         `json:"here"` // the sector it starts from
	World   SceneWorld  `json:"world"`
	Beats   []Beat      `json:"beats"`
	Steps   []SceneStep `json:"steps"`
	Unknown string      `json:"unknown"` // what couldn't be predicted, or ""
	// Fails: a plan the dry run predicts will fail, why (its failed
	// end), for a front end's headline; "" if it isn't predicted to.
	Fails string `json:"fails,omitempty"`
}

// Scene kinds.
const (
	SceneKindPlan = "plan" // a draft waiting for "engage"
	SceneKindMove = "move" // a Go to or Smart move under way
)

// SceneWorld is the known sectors that matter to the scene and the
// known warps between them, each warp a → b as [a, b] (a two-way warp
// is listed both ways).
type SceneWorld struct {
	Sectors []SceneSector `json:"sectors"`
	Warps   [][2]int      `json:"warps"`
}

// SceneSector is what the player knows of a sector. An unexplored one
// is Fog with no contents (only FedSpace and the StarDock, which every
// player knows, and a hazard the player marked).
type SceneSector struct {
	S         int    `json:"s"`
	Explored  bool   `json:"explored"`
	Fed       bool   `json:"fed,omitempty"`
	Port      string `json:"port,omitempty"` // what it trades, "BSS"; "" for none or a special port
	PortName  string `json:"port_name,omitempty"`
	Stardock  bool   `json:"stardock,omitempty"`
	Planets   int    `json:"planets,omitempty"`
	Hazard    string `json:"hazard,omitempty"`     // in a word: "mines", "fighters", "avoided"...
	HazardWhy string `json:"hazard_why,omitempty"` // why the helper keeps out, in a few words
	Fog       bool   `json:"fog,omitempty"`
	Guess     bool   `json:"guess,omitempty"` // a placeholder past the explored map: s is no real sector
}

// Beat is one timed thing the plan does, in order. Which fields are
// set depends on T (the beat* kinds).
type Beat struct {
	T        string `json:"t"`
	Path     []int  `json:"path,omitempty"`  // move: the sectors flown, the start first
	Turns    int    `json:"turns,omitempty"` // move: its turns; end: the plan's
	At       int    `json:"at,omitempty"`
	Why      string `json:"why,omitempty"`
	Instead  []int  `json:"instead,omitempty"` // avoid: the way round
	Label    string `json:"label,omitempty"`
	Estimate bool   `json:"estimate,omitempty"` // a guess from a port report ("~")
	From     *int   `json:"from,omitempty"`     // loop: the first beat it repeats
	To       *int   `json:"to,omitempty"`       // loop: the last
	Times    int    `json:"times,omitempty"`    // loop: how many rounds in all
	Kind     string `json:"kind,omitempty"`     // end: done, stopped or failed
	Guess    bool   `json:"guess,omitempty"`    // past the explored map: illustrative
	key      string // what makes two beats the same, for folding loops
}

// Beat kinds.
const (
	beatMove    = "move"
	beatAvoid   = "avoid"
	beatTrade   = "trade"
	beatBuy     = "buy"
	beatScan    = "scan"
	beatExplore = "explore"
	beatFind    = "find" // an illustrative find past the map (a pair)
	beatRisk    = "risk"
	beatAct     = "act" // another action: land, deploy, probe...
	beatLoop    = "loop"
	beatEnd     = "end"
)

// SceneStep is a line of the plan in plain words and the beats it
// stands for, so the words and the picture agree.
type SceneStep struct {
	Text  string `json:"text"`
	Beats []int  `json:"beats"`
}

// buildScene finishes a scene: the world its beats touch, the steps,
// and an ID that changes only when the document does.
func (h *helper) buildScene(kind, title string, here int, beats []Beat, unknown string, salt string) *Scene {
	sc := &Scene{Kind: kind, Title: title, Here: here, Beats: beats, Unknown: unknown}
	if sc.Beats == nil {
		sc.Beats = []Beat{}
	}
	if n := len(sc.Beats); kind == SceneKindPlan && n > 0 && sc.Beats[n-1].T == beatEnd && sc.Beats[n-1].Kind == NoteFailed {
		sc.Fails = cmpStr(sc.Beats[n-1].Label, "it stops early")
	}
	sc.World = h.sceneWorld(here, sc.Beats)
	sc.Steps = h.sceneSteps(sc.Beats)
	b, _ := json.Marshal(sc)
	sum := sha256.Sum256(append([]byte(salt), b...))
	sc.ID = hex.EncodeToString(sum[:8])
	return sc
}

// sceneWorld is the sectors that matter: where it starts, every sector
// a beat names or flies through, and one warp off each of those.
func (h *helper) sceneWorld(here int, beats []Beat) SceneWorld {
	named := map[int]bool{}
	add := func(s int) {
		if s != 0 {
			named[s] = true
		}
	}
	add(here)
	for _, b := range beats {
		add(b.At)
		for _, s := range b.Path {
			add(s)
		}
		for _, s := range b.Instead {
			add(s)
		}
	}
	all := map[int]bool{}
	for s := range named {
		all[s] = true
		for _, n := range h.w.Warps(s) {
			all[n] = true
		}
	}
	var fog *dryFog
	if h.dry != nil {
		fog = &h.dry.fog
	}
	out := SceneWorld{Sectors: []SceneSector{}, Warps: [][2]int{}}
	for _, s := range slices.Sorted(maps.Keys(all)) {
		out.Sectors = append(out.Sectors, h.sceneSector(s))
		ws := warpsOf(h.w, s)
		if fog != nil {
			// Warps flown past the map: assumed two-way.
			ws = append(ws, fog.neighbours(s)...)
			slices.Sort(ws)
			ws = slices.Compact(ws)
		}
		for _, n := range ws {
			if all[n] {
				out.Warps = append(out.Warps, [2]int{s, n})
			}
		}
	}
	return out
}

// sceneSector is what the player knows of s, as the sector map shows
// it (nearby.go): contents only from what the game showed.
func (h *helper) sceneSector(s int) SceneSector {
	w := h.w
	if s < 0 && h.dry != nil {
		return h.dry.fogSector(s)
	}
	out := SceneSector{S: s, Fed: h.fedSpace(s), Stardock: s == w.StarDock()}
	if h.unsafe(s) {
		out.Hazard, out.HazardWhy = h.hazardWord(s), h.keepsOut(s)
	}
	v := h.sectorView(s)
	if v == nil {
		out.Fog = true
		return out
	}
	out.Explored = true
	if p := v.Port; p != nil && !v.PortDestroyed {
		out.PortName = p.Name
		if specialKind(p.Class, p.Trade) == "" {
			out.Port = p.Trade
		}
	} else if p := w.Ports[s]; p != nil {
		out.PortName, out.Port = p.Name, p.Trade
	}
	own := 0
	for _, p := range w.Estate.Planets {
		if p.Sector == s {
			own++
		}
	}
	out.Planets = max(len(v.Planets), own)
	return out
}

// hazardWord is why the helper keeps out of s, in a word for a label.
func (h *helper) hazardWord(s int) string {
	if z, ok := h.nb.Hazards[s]; ok {
		if z.Why == avoided {
			return "avoided"
		}
		return hazardWhy(z.Why)
	}
	switch {
	case h.w.Avoids[s]:
		return "avoided"
	case h.avoidNote(s):
		return hitNoted
	case h.w.Unsafe(s):
		return "others' fighters"
	}
	return "suspect"
}
