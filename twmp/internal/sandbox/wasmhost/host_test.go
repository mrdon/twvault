// Package wasmhost measures running the sandbox guest (../guest) as
// WebAssembly under wazero: speed against native, startup, memory caps,
// killing, and file system confinement. See twmp/docs/sandbox.md.
//
// Build the guest first, then run from this directory:
//
//	GOOS=wasip1 GOARCH=wasm go build -o /tmp/guest.wasm ../guest
//	GUEST_WASM=/tmp/guest.wasm go test -v -run . -timeout 30m
package wasmhost

import (
	"bytes"
	"context"
	"errors"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
	"github.com/tetratelabs/wazero/sys"
)

type host struct {
	rt       wazero.Runtime
	mod      wazero.CompiledModule
	compiled time.Duration
}

func newHost(t *testing.T, cfg wazero.RuntimeConfig) *host {
	t.Helper()
	path := os.Getenv("GUEST_WASM")
	if path == "" {
		t.Skip("set GUEST_WASM to a wasip1 build of ../guest")
	}
	bin, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	rt := wazero.NewRuntimeWithConfig(ctx, cfg)
	t.Cleanup(func() { rt.Close(ctx) })
	wasi_snapshot_preview1.MustInstantiate(ctx, rt)
	start := time.Now()
	mod, err := rt.CompileModule(ctx, bin)
	if err != nil {
		t.Fatal(err)
	}
	return &host{rt: rt, mod: mod, compiled: time.Since(start)}
}

// run instantiates a fresh guest with dir mounted as its only directory
// (at /w) and runs it to the end.
func (h *host) run(ctx context.Context, dir string, args ...string) (stdout, stderr string, d time.Duration, err error) {
	var out, errb bytes.Buffer
	cfg := wazero.NewModuleConfig().WithArgs(append([]string{"guest"}, args...)...).
		WithStdout(&out).WithStderr(&errb).
		WithSysWalltime().WithSysNanotime().WithSysNanosleep().
		WithFSConfig(wazero.NewFSConfig().WithDirMount(dir, "/w")).
		WithName("")
	start := time.Now()
	m, err := h.rt.InstantiateModule(ctx, h.mod, cfg)
	if m != nil {
		m.Close(ctx)
	}
	return out.String(), errb.String(), time.Since(start), err
}

func exitCode(err error) (uint32, bool) {
	var e *sys.ExitError
	if errors.As(err, &e) {
		return e.ExitCode(), true
	}
	return 0, false
}

func compiler() wazero.RuntimeConfig {
	return wazero.NewRuntimeConfigCompiler().WithCloseOnContextDone(true)
}

// The emulator's speed on a tight loop, and the time to start a guest.
func TestSpinSpeed(t *testing.T) {
	for _, c := range []struct {
		name string
		cfg  wazero.RuntimeConfig
	}{
		{"compiler", compiler()},
		{"compiler-no-close", wazero.NewRuntimeConfigCompiler()},
		{"interpreter", wazero.NewRuntimeConfigInterpreter().WithCloseOnContextDone(true)},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := newHost(t, c.cfg)
			t.Logf("compile: %v", h.compiled)
			start := time.Now()
			_, _, _, err := h.run(context.Background(), t.TempDir(), "escape")
			t.Logf("instantiate and run a trivial guest: %v (%v)", time.Since(start), err)
			// Go on wasm has one thread and no preemption, so the guest's
			// own timer to Stop the machine runs only when the machine
			// sleeps: the throttle's sleeps let it run.
			for _, share := range []string{"0.99", "0.25"} {
				out, _, _, err := h.run(context.Background(), t.TempDir(), "-maxbusy", share, "spin", "/w", "2")
				t.Logf("spin 2s at maxbusy %s: %s err=%v", share, strings.TrimSpace(out), err)
			}
		})
	}
}

// Replaying a recorded session (REC: a .twrec file), as a server does to
// render a clip or start a fork.
func TestReplay(t *testing.T) {
	rec := os.Getenv("REC")
	if rec == "" {
		t.Skip("set REC to a 1.03d recording")
	}
	h := newHost(t, compiler())
	dir := t.TempDir()
	b, err := os.ReadFile(rec)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(dir+"/s.twrec", b, 0o644)
	out, errs, d, err := h.run(context.Background(), dir, "replay", "/w/s.twrec", "/w/g")
	t.Logf("replay in %v: %s %s err=%v", d, strings.TrimSpace(out), errs, err)
}

// Creating a universe (BIGBANG and the first maintenance), the heaviest
// thing a game does, as WebAssembly.
func TestSetup(t *testing.T) {
	h := newHost(t, compiler())
	var ms runtime.MemStats
	out, errs, d, err := h.run(context.Background(), t.TempDir(), "setup", "/w")
	runtime.ReadMemStats(&ms)
	t.Logf("setup in %v: %s %s err=%v; host heap %d MB", d, strings.TrimSpace(out), errs, err, ms.HeapAlloc>>20)
	if !strings.Contains(out, `"cycles"`) || strings.Contains(out, `"err"`) {
		t.Fatalf("setup failed: %s %s %v", out, errs, err)
	}
}

// A guest stuck in a loop is killed by cancelling its context, even when
// nothing in it ever yields.
func TestKill(t *testing.T) {
	h := newHost(t, compiler())
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(time.Second, cancel)
	start := time.Now()
	_, _, _, err := h.run(ctx, t.TempDir(), "spin", "/w")
	late := time.Since(start) - time.Second
	t.Logf("killed %v after cancel: %v", late, err)
	if err == nil || late > time.Second {
		t.Fatalf("not killed promptly: %v after, err %v", late, err)
	}
}

// A guest's memory is capped: allocating past it fails the guest, not
// the host.
func TestMemoryLimit(t *testing.T) {
	const mb = 256
	h := newHost(t, compiler().WithMemoryLimitPages(mb<<20>>16))
	_, errs, d, err := h.run(context.Background(), t.TempDir(), "alloc")
	last, fatal := "", ""
	for _, l := range strings.Split(errs, "\n") {
		if strings.HasPrefix(l, "allocated") {
			last = l
		} else if strings.HasPrefix(l, "fatal") && fatal == "" {
			fatal = l
		}
	}
	t.Logf("after %v: %q, then %q; err=%v", d, last, fatal, err)
	if err == nil {
		t.Fatal("alloc ran to the end")
	}
	if code, ok := exitCode(err); ok {
		t.Logf("exit code %d", code)
	}
}

// The guest sees only its mounted directory.
func TestEscape(t *testing.T) {
	h := newHost(t, compiler())
	out, _, _, err := h.run(context.Background(), t.TempDir(), "escape")
	t.Logf("%s", out)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "err=<nil>") {
		t.Fatal("read a file outside the mount")
	}
}
