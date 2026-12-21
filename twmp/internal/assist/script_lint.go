package assist

import (
	"fmt"
	"slices"
	"strings"

	"github.com/canonical/starlark/syntax"
)

// Lint checks a script without running it, for the model's drafts: the
// problems it finds are sent back for a repair, and any left are shown
// with the draft. Beyond what ParseScript requires (it parses, every
// name is defined, meta is a valid literal, main(answers) exists): each
// call to a builtin or the script's own function uses arguments it
// has, and main reads only the asks meta declares.
func Lint(src string) []string {
	sc, err := ParseScript(src)
	if err != nil {
		return []string{err.Error()}
	}
	f, err := fileOptions.Parse("script.star", src, 0)
	if err != nil {
		return []string{err.Error()}
	}
	l := &linter{defs: map[string]*syntax.DefStmt{}}
	for _, a := range sc.Asks {
		l.asks = append(l.asks, a.ID)
	}
	for _, st := range f.Stmts {
		if d, ok := st.(*syntax.DefStmt); ok {
			l.defs[d.Name.Name] = d
		}
	}
	if m := l.defs["main"]; m != nil {
		if id, ok := m.Params[0].(*syntax.Ident); ok {
			l.answers = id.Name
		}
	}
	syntax.Walk(f, l.visit)
	if !l.adapts && slices.ContainsFunc(sc.RunsFrom, func(p string) bool { return p != sc.mainPrompt() }) {
		// Started away from its main prompt, its first action would
		// meet the wrong prompt: it must look where it is.
		l.problems = append(l.problems, "meta's runs_from lets it start at other prompts, but it never checks prompt() or landed() or calls to_command()")
	}
	return l.problems
}

type linter struct {
	defs     map[string]*syntax.DefStmt
	asks     []string
	answers  string // main's parameter
	inMain   bool
	adapts   bool // it calls prompt(), landed() or to_command()
	problems []string
}

func (l *linter) visit(n syntax.Node) bool {
	switch n := n.(type) {
	case *syntax.DefStmt:
		// Walk main's body knowing it is main's: answers is its name.
		was := l.inMain
		l.inMain = n.Name.Name == "main"
		for _, st := range n.Body {
			syntax.Walk(st, l.visit)
		}
		l.inMain = was
		return false
	case *syntax.WhileStmt:
		// The fork's Walk has no case for while (it panics): walk it here.
		syntax.Walk(n.Cond, l.visit)
		for _, st := range n.Body {
			syntax.Walk(st, l.visit)
		}
		return false
	case *syntax.CallExpr:
		l.call(n)
	case *syntax.IndexExpr:
		if id, ok := n.X.(*syntax.Ident); ok && l.inMain && id.Name == l.answers {
			if k, ok := n.Y.(*syntax.Literal); ok && k.Token == syntax.STRING {
				if key, _ := k.Value.(string); !slices.Contains(l.asks, key) {
					l.add(n, "%s[%q]: meta's asks have no id %q (they are: %s)", l.answers, key, key, list(l.asks))
				}
			}
		}
	}
	return true
}

func (l *linter) call(c *syntax.CallExpr) {
	id, ok := c.Fn.(*syntax.Ident)
	if !ok {
		return
	}
	if id.Name == "prompt" || id.Name == "landed" || id.Name == "to_command" {
		l.adapts = true
	}
	var params []string
	var required int
	variadic := false
	if d := l.defs[id.Name]; d != nil {
		for _, p := range d.Params {
			switch p := p.(type) {
			case *syntax.Ident:
				params = append(params, p.Name)
				required++
			case *syntax.BinaryExpr: // name = default
				if x, ok := p.X.(*syntax.Ident); ok {
					params = append(params, x.Name)
				}
			default: // *args, **kwargs
				variadic = true
			}
		}
	} else if ps, ok := builtinParams[id.Name]; ok {
		for _, p := range ps {
			name, opt := strings.CutSuffix(p, "?")
			params = append(params, name)
			if !opt {
				required++
			}
		}
	} else {
		return // Starlark's own (len, range...): Starlark checks them
	}
	if variadic {
		return
	}
	given := map[string]bool{}
	positional := 0
	for _, a := range c.Args {
		if b, ok := a.(*syntax.BinaryExpr); ok && b.Op == syntax.EQ {
			if k, ok := b.X.(*syntax.Ident); ok {
				if !slices.Contains(params, k.Name) {
					l.add(c, "%s has no argument %s (it takes: %s)", id.Name, k.Name, list(params))
				}
				given[k.Name] = true
			}
			continue
		}
		if u, ok := a.(*syntax.UnaryExpr); ok && (u.Op == syntax.STAR || u.Op == syntax.STARSTAR) {
			return // *args: can't tell
		}
		positional++
	}
	if positional > len(params) {
		l.add(c, "%s takes at most %d arguments (%s)", id.Name, len(params), list(params))
		return
	}
	for i, p := range params[:required] {
		if i >= positional && !given[p] {
			l.add(c, "%s needs %s", id.Name, p)
		}
	}
}

func (l *linter) add(n syntax.Node, format string, args ...any) {
	start, _ := n.Span()
	l.problems = append(l.problems, fmt.Sprintf("line %d: ", start.Line)+fmt.Sprintf(format, args...))
}

func list(xs []string) string {
	if len(xs) == 0 {
		return "none"
	}
	return strings.Join(xs, ", ")
}

// builtinParams are each builtin's parameters as script_builtins.go
// and script_library.go unpack them ("?": optional), for Lint. A test
// keeps the names in step with builtins().
var builtinParams = map[string][]string{
	"here": nil, "turns": nil, "credits": nil, "probes": nil, "prompt": nil, "scanner": nil,
	"holds": nil, "landed": nil, "planets": nil, "nearest_unexplored": nil, "underground_known": nil,
	"sector":           {"n"},
	"path_to":          {"n", "through_suspects?"},
	"pairs":            {"include_unsure?"},
	"known_map":        {"near?", "max_hops?"},
	"ssm_pairs":        nil,
	"sell_steal_ports": nil,
	"last_steal":       nil,
	"move":             {"n", "through_suspects?"},
	"trade":            {"buy?", "sell?", "haggle?"},
	"scan":             {"kind?"},
	"plot":             {"to"},
	"probe":            {"n"},
	"land":             {"planet?", "name?"},
	"planet":           {"take?", "leave?"},
	"liftoff":          nil,
	"to_command":       nil,
	"gear":             nil,
	"experience":       nil,
	"stardock":         nil,
	"gear_shop":        nil,
	"alignment":        nil,
	"fighters":         nil,
	"shields":          nil,
	"ship":             nil,
	"info":             nil,
	"genesis":          {"name"},
	"destroy_planet":   nil,
	"buy":              {"items"},
	"explore":          {"n?", "blind?"},
	"goto":             {"n"},
	"pair":             {"a", "b", "rounds?", "stop_at?"},
	"colonize":         {"sector", "planet", "name?", "trips?", "work_on?"},
	"trade_here":       {"buy?"},
	"trade_to":         {"sector"},
	"send_probes":      {"n?", "to?"},
	"status":           {"text"},
	"stop":             {"note?", "kind?"},
}

// The game actions' parameters come from their table (script_actions.go).
func init() {
	for name, ps := range gameParams() {
		builtinParams[name] = ps
	}
}
