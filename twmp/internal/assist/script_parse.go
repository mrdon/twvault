package assist

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"strings"
	"sync"

	"github.com/canonical/starlark/starlark"
	"github.com/canonical/starlark/syntax"
)

// Reading a script runs none of it. A player's script is untrusted, and
// it is read when saved and each time the helper starts (up to 50 of
// them), so meta must be a literal and main is found in the syntax tree;
// the code only runs when the player runs it, under the run's limits.

// fileOptions are the Starlark dialect scripts are written in: while
// loops are allowed (until the hold is full...), recursion and
// top-level loops are not.
var fileOptions = &syntax.FileOptions{While: true}

// parsed caches read scripts by their source's hash, so a helper start
// doesn't compile the player's scripts again. A Script is never changed
// once read (the cache hands out copies), so it is shared safely.
var parsed = struct {
	sync.Mutex
	m map[string]*Script
}{m: map[string]*Script{}}

// maxParsed bounds the cache: past it, it starts over.
const maxParsed = 2000

// ParseScript reads a script's source: it must parse and compile, set
// meta to a literal dict with a name, define main(answers) and declare a
// known condition. It runs none of the script.
func ParseScript(src string) (*Script, error) {
	if len(src) > MaxScriptSource {
		return nil, fmt.Errorf("The script is over %d KB.", MaxScriptSource>>10)
	}
	sum := sha256.Sum256([]byte(src))
	hash := hex.EncodeToString(sum[:])
	parsed.Lock()
	sc := parsed.m[hash]
	parsed.Unlock()
	if sc != nil {
		c := *sc
		return &c, nil
	}
	sc, err := parseScript(src, hash)
	if err != nil {
		return nil, err
	}
	parsed.Lock()
	if len(parsed.m) >= maxParsed {
		clear(parsed.m)
	}
	parsed.m[hash] = sc
	parsed.Unlock()
	c := *sc
	return &c, nil
}

func parseScript(src, hash string) (*Script, error) {
	f, prog, err := starlark.SourceProgramOptions(fileOptions, "script.star", src, isBuiltin)
	if err != nil {
		return nil, fmt.Errorf("Script error: %s", scriptError(err))
	}
	var md *starlark.Dict
	var main *syntax.DefStmt
	for _, st := range f.Stmts {
		switch st := st.(type) {
		case *syntax.AssignStmt:
			if id, ok := st.LHS.(*syntax.Ident); ok && id.Name == "meta" && st.Op == syntax.EQ {
				v, err := literal(st.RHS)
				if err != nil {
					return nil, fmt.Errorf("meta: %w", err)
				}
				if md, ok = v.(*starlark.Dict); !ok {
					return nil, errors.New(`The script needs a meta = {"name": ...} dict.`)
				}
			}
		case *syntax.DefStmt:
			if st.Name.Name == "main" {
				main = st
			}
		}
	}
	if main == nil || len(main.Params) != 1 {
		return nil, errors.New("The script needs a def main(answers).")
	}
	if _, ok := main.Params[0].(*syntax.Ident); !ok {
		return nil, errors.New("The script needs a def main(answers).")
	}
	if md == nil {
		return nil, errors.New(`The script needs a meta = {"name": ...} dict.`)
	}
	sc := &Script{Source: src, Hash: hash, When: WhenCommand, prog: prog}
	if sc.Name, err = metaString(md, "name"); err != nil {
		return nil, err
	}
	sc.Name = strings.TrimSpace(sc.Name)
	if sc.Name == "" || len(sc.Name) > maxScriptName {
		return nil, fmt.Errorf("meta's name: 1 to %d characters.", maxScriptName)
	}
	if sc.Description, err = metaString(md, "description"); err != nil {
		return nil, err
	}
	if w, err := metaString(md, "when"); err != nil {
		return nil, err
	} else if w != "" {
		if !slices.Contains(Whens, w) {
			return nil, fmt.Errorf("meta's when: one of %s.", strings.Join(Whens, ", "))
		}
		sc.When = w
	}
	if sc.RunsFrom, err = metaRunsFrom(md); err != nil {
		return nil, err
	}
	if v, ok, _ := md.Get(starlark.String("sectors")); ok {
		for _, x := range iterable(v) {
			n, err := starlark.AsInt32(x)
			if err != nil || n < 1 {
				return nil, errors.New("meta's sectors: a list of sector numbers.")
			}
			sc.Sectors = append(sc.Sectors, n)
		}
	}
	if sc.StopOn, err = metaStopOn(md); err != nil {
		return nil, err
	}
	if sc.Asks, err = metaAsks(md); err != nil {
		return nil, err
	}
	return sc, nil
}

// isBuiltin: a name the script may use without defining it.
func isBuiltin(name string) bool {
	_, ok := builtins()[name]
	return ok
}

// literal is a literal expression's value: strings, whole numbers,
// True/False/None, and lists, tuples and dicts of them. Anything else
// (a call, a name, arithmetic) is refused: reading meta runs nothing.
func literal(x syntax.Expr) (starlark.Value, error) {
	switch x := x.(type) {
	case *syntax.ParenExpr:
		return literal(x.X)
	case *syntax.Literal:
		switch v := x.Value.(type) {
		case string:
			if x.Token == syntax.STRING {
				return starlark.String(v), nil
			}
		case int64:
			return starlark.MakeInt64(v), nil
		case *big.Int:
			return starlark.MakeBigInt(v), nil
		}
	case *syntax.UnaryExpr:
		if x.Op == syntax.MINUS {
			if l, ok := x.X.(*syntax.Literal); ok {
				if v, ok := l.Value.(int64); ok {
					return starlark.MakeInt64(-v), nil
				}
			}
		}
	case *syntax.Ident:
		switch x.Name {
		case "True":
			return starlark.True, nil
		case "False":
			return starlark.False, nil
		case "None":
			return starlark.None, nil
		}
	case *syntax.ListExpr:
		return literals(x.List, func(vs []starlark.Value) starlark.Value { return starlark.NewList(vs) })
	case *syntax.TupleExpr:
		return literals(x.List, func(vs []starlark.Value) starlark.Value { return starlark.Tuple(vs) })
	case *syntax.DictExpr:
		d := starlark.NewDict(len(x.List))
		for _, e := range x.List {
			e := e.(*syntax.DictEntry)
			k, err := literal(e.Key)
			if err != nil {
				return nil, err
			}
			v, err := literal(e.Value)
			if err != nil {
				return nil, err
			}
			if err := d.SetKey(k, v); err != nil {
				return nil, err
			}
		}
		return d, nil
	}
	start, _ := x.Span()
	return nil, fmt.Errorf("line %d: only plain values (text, numbers, lists, dicts), nothing computed.", start.Line)
}

func literals(xs []syntax.Expr, mk func([]starlark.Value) starlark.Value) (starlark.Value, error) {
	vs := make([]starlark.Value, len(xs))
	for i, x := range xs {
		v, err := literal(x)
		if err != nil {
			return nil, err
		}
		vs[i] = v
	}
	return mk(vs), nil
}
