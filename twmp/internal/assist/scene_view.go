package assist

import (
	"fmt"

	"github.com/canonical/starlark/starlark"
)

// View.scene: the scene for what is on screen. A Go to or Smart move
// under way shows its course; else a draft shows its dry run, made
// once for the draft and the sector it would start from, and kept
// while the draft runs so the live run can follow it (bridge.md,
// "Scene interfaces").

// sceneCache is the scene last made and what it was made for.
type sceneCache struct {
	draft  *draft
	errand errand
	here   int
	doc    *Scene
}

// scene is View.scene, nil when there is none.
func (h *helper) scene() *Scene {
	if e, ok := h.errand.(*scriptErrand); ok && e.goes {
		if h.sceneAt.errand != e {
			h.sceneAt = sceneCache{errand: e, doc: h.moveScene(e)}
		}
		return h.sceneAt.doc
	}
	d := h.draft
	if d == nil {
		h.sceneAt = sceneCache{}
		return nil
	}
	idle := h.errand == nil
	if h.sceneAt.draft != d || idle && h.sceneAt.here != h.w.Here {
		if !idle && h.sceneAt.draft != d {
			return nil // a draft written while something else runs: shown once that ends
		}
		h.sceneAt = sceneCache{draft: d, here: h.w.Here, doc: h.safeScene(func() *Scene { return h.planScene(d.sc) })}
	}
	return h.sceneAt.doc
}

// moveScene is a move errand's course: its own script dry-run from
// here, the way it will fly.
func (h *helper) moveScene(e *scriptErrand) *Scene {
	to, _, _ := e.answers.Get(starlark.String("to"))
	n, _ := starlark.AsInt32(to)
	title := e.sc.Name
	switch {
	case n > 0 && e.sc.ID == bundledPrefix+"goto":
		title = fmt.Sprintf("Go to %d", n)
	case n > 0:
		title = fmt.Sprintf("%s to %d", e.sc.Name, n)
	}
	return h.safeScene(func() *Scene { return h.dryScene(e.sc, e.answers, SceneKindMove, title) })
}

// safeScene is make, or no scene when it panics: a bug in the preview
// must not cost the player the View.
func (h *helper) safeScene(make func() *Scene) (sc *Scene) {
	defer func() {
		if h.panics.recovered("scene", recover()) {
			sc = nil
		}
	}()
	return make()
}
