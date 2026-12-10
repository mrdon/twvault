package scriptai

import (
	"encoding/json"
	"strings"

	"github.com/mrdon/twvault/twmp/internal/assist"
)

// The model hands over a script by calling write_script, never as text
// to parse: its reply is then only what it says to the player. Each
// call is checked (assist.ParseScript, assist.Lint); problems go back
// as the call's error result, for the model to fix and call again, up
// to maxRepairs times. A script shown ends the turn: its summary is
// what the player is told, with no further call.

const toolWrite = "write_script"

// maxRepairs is how many times a script with problems goes back.
const maxRepairs = 2

var writeTool = tool{
	Name:        toolWrite,
	Description: "Hand the player the whole Starlark script, every time (a change too), with what to tell them. The result lists problems to fix before calling again; with none, the script is shown and you are done.",
	InputSchema: inputSchema{Type: "object", Properties: map[string]any{
		"source":  map[string]any{"type": "string", "description": "The whole script."},
		"summary": map[string]any{"type": "string", "description": "One or two short sentences for the player. A new script: what it does. A change: only what changed and why, not what the script does. Then any assumption to check. Plain text, no Markdown."},
	}, Required: []string{"source", "summary"}},
}

// drafting is one Write's scripts as write_script hands them over.
type drafting struct {
	tries    int
	src      string   // the last script that loads ("" for none)
	summary  string   // what the model says with src
	problems []string // what Lint still finds in src
	loadErr  error    // why the last script handed over doesn't load
	found    int      // problems in the last script handed over
}

// write checks a write_script call: its result for the model, and
// whether that is an error to fix.
func (d *drafting) write(input json.RawMessage) (string, bool) {
	var in struct {
		Source  string `json:"source"`
		Summary string `json:"summary"`
	}
	if json.Unmarshal(input, &in) != nil || strings.TrimSpace(in.Source) == "" {
		return "Give the whole script as source.", true
	}
	d.tries++
	src := strings.TrimRight(in.Source, " \n") + "\n"
	problems := assist.Lint(src)
	if _, err := assist.ParseScript(src); err != nil {
		d.loadErr = err
		if len(problems) == 0 {
			problems = []string{err.Error()}
		}
	} else {
		d.src, d.summary, d.problems, d.loadErr = src, in.Summary, problems, nil
	}
	d.found = len(problems)
	switch {
	case len(problems) == 0 && d.loadErr == nil:
		return "Shown to the player.", false
	case d.tries > maxRepairs && d.loadErr == nil:
		return "Shown to the player, with these problems as warnings:\n- " + strings.Join(problems, "\n- "), false
	case d.tries > maxRepairs:
		return "It still doesn't load; don't call again. Tell the player you couldn't write it.", true
	}
	return "Problems:\n- " + strings.Join(problems, "\n- ") + "\nFix them and call write_script again with the whole script.", true
}
