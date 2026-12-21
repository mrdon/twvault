package assist_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/assist"
)

// A draft brings its dry run's scene, gone with the draft; a Go to
// brings its course's while it flies, gone when it arrives.
func TestViewScene(t *testing.T) {
	c := playWith(t, assist.Options{Scripts: scripts(), Writer: &versionWriter{}})
	c.g.reveal(2, 3)
	if v := c.ready(t); v.Scene != nil {
		t.Fatalf("a scene with no draft: %+v", v.Scene)
	}
	n := c.quiet()
	c.in <- assist.Input{Run: "ask", Answers: []string{"go to 2"}}
	v := c.v.after(t, n, "draft", func(v assist.View) bool { return strings.HasPrefix(v.Note, "Draft ready") })
	sc := v.Scene
	if sc == nil || sc.Kind != assist.SceneKindPlan || sc.Here != 1 || sc.Title != "Hop" {
		t.Fatalf("scene %+v", sc)
	}
	if b := sc.Beats[0]; b.T != "move" || !slices.Equal(b.Path, []int{1, 2}) || sc.Steps[0].Text != "Fly to 2 (1 turn)" {
		t.Fatalf("beats %+v steps %+v", sc.Beats, sc.Steps)
	}
	if v := c.runID(t, "draft:discard"); v.Scene != nil {
		t.Fatalf("scene after discard: %+v", v.Scene)
	}

	gate := c.gate()
	c.in <- assist.Input{Run: "goto", Answers: []string{"3", ""}}
	v = c.v.until(t, "going", func(v assist.View) bool { return v.Running != nil && v.Scene != nil })
	if sc := v.Scene; sc.Kind != assist.SceneKindMove || sc.Title != "Go to 3" || !slices.Equal(sc.Beats[0].Path, []int{1, 2, 3}) {
		t.Fatalf("move scene %+v", sc)
	}
	close(gate)
	v = c.v.until(t, "arrived", func(v assist.View) bool { return v.Ready && v.Running == nil && v.Note != "" })
	if v.Note != "Arrived at 3." || v.Scene != nil {
		t.Fatalf("note %q, scene %+v", v.Note, v.Scene)
	}
}
