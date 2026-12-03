//go:build js && wasm

// Command twweb-wasm is tw for the browser: the emulator and games compiled
// to WebAssembly, run entirely on the visitor's machine. It is loaded by
// web/static/worker.js inside a Web Worker, whose globalThis.fs is an
// in-memory filesystem (web/static/memfs.js), and exposes a small API on
// globalThis.tw:
//
//	tw.versions()               -> [{id, title, game, year, author}]
//	tw.start(id, name, hooks, opts)  install (on first use) and play a version;
//	                               hooks: {output(str), status(str), exit(errOrNull)};
//	                               opts (optional): {newUniverse: bool, nextDay: bool,
//	                               helper: id, mods: [id]}; nextDay moves the game on a
//	                               day (game.Session.NextDay) before the player joins
//	tw.input(Uint8Array)        keystrokes from the player
//	tw.hangup()                 drop carrier: the game saves and exits
//
// Output is UTF-8 text with explicit VGA colours (see internal/term),
// ready for xterm.js.
package main

import (
	"log/slog"
	"strings"
	"syscall/js"

	"github.com/mrdon/twvault/archives"
	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/internal/log"
)

// dataDir is where versions are installed in the browser's filesystem.
const dataDir = "/tw"

func main() {
	cfg := js.Global().Get("twConfig")
	if cfg.Truthy() {
		if b := cfg.Get("archiveBase"); b.Type() == js.TypeString {
			archives.BaseURL = b.String()
		}
		if b := cfg.Get("seedBase"); b.Type() == js.TypeString {
			seedBase = b.String()
		}
		if ks := cfg.Get("regKeys"); ks.Type() == js.TypeObject {
			keys := map[string]string{}
			for _, env := range game.RegKeyEnvs() {
				if k := ks.Get(env); k.Type() == js.TypeString {
					keys[env] = k.String()
				}
			}
			game.AddRegistered(keys)
		}
		if cfg.Get("debug").Truthy() {
			// /dev/console is MemFS's line-buffered console.debug sink.
			if err := log.Init("/dev/console", slog.LevelDebug); err != nil {
				js.Global().Get("console").Call("warn", "tw: log init: "+err.Error())
			}
		}
	}
	api := js.Global().Get("Object").New()
	api.Set("versions", js.FuncOf(func(js.Value, []js.Value) any { return versionList() }))
	api.Set("start", js.FuncOf(jsStart))
	api.Set("input", js.FuncOf(jsInput))
	api.Set("hangup", js.FuncOf(func(js.Value, []js.Value) any { hangUp(); return nil }))
	js.Global().Set("tw", api)
	if ready := js.Global().Get("twReady"); ready.Type() == js.TypeFunction {
		ready.Invoke()
	}
	log.Info("tw wasm ready", "versions", len(game.All()))
	select {} // serve calls from JS forever
}

func versionList() any {
	var out []any
	for _, v := range game.All() {
		var hs []any
		for _, h := range game.AllHelpers() {
			if h.WorksWith(v) {
				hs = append(hs, map[string]any{"id": h.ID, "name": h.Name, "year": h.Year, "author": h.Author})
			}
		}
		var ms []any
		for _, m := range game.ModsFor(v) {
			ms = append(ms, map[string]any{"id": m.ID, "name": m.Name, "year": m.Year, "author": m.Author,
				"desc": m.Desc, "hooks": m.Hooks(), "conflicts": strings.Join(m.Conflicts, ","), "destructive": m.Destructive})
		}
		out = append(out, map[string]any{
			"id": v.ID, "title": v.Title(), "game": v.Game(), "year": v.Year, "author": v.Author,
			"helpers": hs, "mods": ms, "nextDay": v.CanNextDay(),
		})
	}
	return out
}

func jsStart(_ js.Value, args []js.Value) any {
	if len(args) < 3 {
		return "start(id, name, hooks) needs three arguments"
	}
	opts := js.Undefined()
	if len(args) > 3 {
		opts = args[3]
	}
	var o startOpts
	if opts.Truthy() {
		o.newUniverse = opts.Get("newUniverse").Truthy()
		o.nextDay = opts.Get("nextDay").Truthy()
		if opts.Get("helper").Type() == js.TypeString {
			o.helper = opts.Get("helper").String()
		}
		// mods, if given (an array of IDs), become the game's sysop add-ons.
		if ms := opts.Get("mods"); ms.Type() == js.TypeObject {
			o.mods = []string{}
			for i := range ms.Length() {
				o.mods = append(o.mods, ms.Index(i).String())
			}
		}
	}
	if err := start(args[0].String(), args[1].String(), args[2], o); err != nil {
		return err.Error()
	}
	return nil
}

func jsInput(_ js.Value, args []js.Value) any {
	if len(args) < 1 {
		return nil
	}
	arr := args[0]
	p := make([]byte, arr.Get("length").Int())
	js.CopyBytesToGo(p, arr)
	input(p)
	return nil
}
