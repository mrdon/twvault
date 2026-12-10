package assist

import (
	"strings"
	"testing"
)

// ScriptAPI is hand-written: every builtin a script can call must be in
// it, or the model and the scripts page don't know of it.
func TestScriptAPIListsEveryBuiltin(t *testing.T) {
	for name := range builtins() {
		if !strings.Contains(ScriptAPI, name+"(") {
			t.Errorf("ScriptAPI doesn't document %s()", name)
		}
	}
}
