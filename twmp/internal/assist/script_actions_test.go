package assist

import (
	"os"
	"strings"
	"testing"
)

// The game actions' table restates the event API's named actions
// (docs/events.md is their only list): every action it offers must be
// one, and each of its arguments one the docs name for it.
func TestGameActionsMatchTheEventDocs(t *testing.T) {
	b, err := os.ReadFile("../../../docs/events.md")
	if err != nil {
		t.Fatal(err)
	}
	// The actions' table is under "### done", before the next "## ".
	_, doc, _ := strings.Cut(string(b), "\n### done\n")
	doc, _, _ = strings.Cut(doc, "\n## ")
	rows := map[string]string{} // action: its arguments column
	for _, l := range strings.Split(doc, "\n") {
		if !strings.HasPrefix(l, "| `") {
			continue
		}
		cols := strings.Split(l, "|") // "", name, prompts, arguments, ...
		if len(cols) < 5 {
			continue
		}
		name := strings.Trim(strings.TrimSpace(cols[1]), "`")
		if _, seen := rows[name]; !seen {
			rows[name] = cols[3]
		}
	}
	for _, ga := range gameActions {
		args, ok := rows[ga.name]
		if !ok {
			t.Errorf("%s: no such named action in docs/events.md", ga.name)
			continue
		}
		for _, gp := range ga.params {
			if !strings.Contains(args, "`"+gp.name+"`") && !strings.Contains(args, "`"+gp.name+":") {
				t.Errorf("%s: docs/events.md names no argument %s (%s)", ga.name, gp.name, args)
			}
		}
	}
}
