package assist

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

// Lint knows every builtin's arguments, and only builtins'.
func TestLintKnowsEveryBuiltin(t *testing.T) {
	got := slices.Sorted(maps.Keys(builtinParams))
	want := slices.Sorted(maps.Keys(builtins()))
	if !slices.Equal(got, want) {
		t.Fatalf("builtinParams %v\nbuiltins     %v", got, want)
	}
}

// The helper's own scripts lint clean, but for their answers: the menu
// item gives them, not asks.
func TestBundledLintClean(t *testing.T) {
	for _, sc := range Bundled() {
		p := slices.DeleteFunc(Lint(sc.Source), func(s string) bool { return strings.Contains(s, "meta's asks") })
		if len(p) > 0 {
			t.Errorf("%s: %q", sc.Name, p)
		}
	}
}

func TestLint(t *testing.T) {
	head := "meta = {\"name\": \"x\", \"asks\": [{\"id\": \"to\", \"default\": 2}]}\n"
	for body, want := range map[string]string{
		"def main(a):\n    mvoe(2)\n":                       "undefined: mvoe",
		"def main(a):\n    trade(sel = \"organics\")\n":     "line 3: trade has no argument sel (it takes: buy, sell, haggle)",
		"def main(a):\n    move()\n":                        "line 3: move needs n",
		"def main(a):\n    move(1, 2, 3)\n":                 "line 3: move takes at most 2 arguments (n, through_suspects)",
		"def main(a):\n    goto(a[\"home\"])\n":             `line 3: a["home"]: meta's asks have no id "home" (they are: to)`,
		"def f(x):\n    pass\ndef main(a):\n    f(y = 1)\n": "line 5: f has no argument y (it takes: x)",
	} {
		p := Lint(head + body)
		if !slices.ContainsFunc(p, func(s string) bool { return strings.Contains(s, want) }) {
			t.Errorf("%q: %q, want %q", body, p, want)
		}
	}
	clean := head + "def hop(n, quiet = False):\n    return move(n)\n" +
		"def main(a):\n    hop(a[\"to\"], quiet = True)\n    trade(buy = \"fuel_ore\", haggle = \"best\")\n    print(len([1]))\n"
	if p := Lint(clean); len(p) != 0 {
		t.Errorf("clean: %q", p)
	}
}
