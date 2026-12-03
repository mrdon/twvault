// Command w32run is a spike: it loads a TWGS-era TradeWars program (Win32,
// Delphi 4) into twvault's experimental 32-bit machine and runs it until the
// first unimplemented instruction or API, logging every Win32 call.
//
//	w32run -log calls.log /path/to/TWGS/Game/TW2002.EXE
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/mrdon/twvault/internal/w32"
	"golang.org/x/arch/x86/x86asm"
)

func main() {
	logPath := flag.String("log", "w32run.log", "Win32 call log")
	root := flag.String("root", "", "host directory that stands for C:\\TWGS (holds Game\\)")
	keys := flag.String("keys", "", "input chunks separated by |, each sent when the game is idle (\\r = Enter)")
	screen := flag.String("screen", "", "write the game's output (raw ANSI) here")
	tracePath := flag.String("trace", "", "after the first input, log every instruction here")
	traceMax := flag.Int("trace-max", 2_000_000, "instruction trace limit")
	traceFrom := flag.String("trace-from", "", "start the trace when this address (hex) first executes, instead of at the first input")
	watch := flag.String("watch", "", "log writes to ADDR[:LEN] (hex)")
	dump := flag.String("dump", "", "at the end, write memory ADDR:LEN (hex) as dwords to FILE (ADDR:LEN=FILE)")
	password := flag.String("password", "pw1234", "with -login: the player's password")
	think := flag.Duration("think", 300*time.Millisecond, "with -login: quiet time before each answer")
	login := flag.String("login", "", "answer the TW2002 login prompts as this player (keys then run at each command prompt)")
	play := flag.Bool("play", false, "play interactively in this terminal (Ctrl-] hangs up)")
	secs := flag.Int("seconds", 20, "wall-clock limit")
	steps := flag.Uint64("steps", 200_000_000, "instruction limit")
	cmdline := flag.String("cmd", `TW3 SITE=twvault DATA=C%3A%5CTWGS%5CGAME%5CGAMEA CPU=80 IP=00000000 `, "command line arguments")
	flag.Parse()
	f, err := os.Create(*logPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	w := bufio.NewWriter(f)
	defer f.Close()
	defer w.Flush()

	m := w32.NewMachine(w)
	m.Root = *root
	m.CmdLine = `"C:\TWGS\GAME\TW2002.EXE" ` + *cmdline
	var cmds []string
	if *keys != "" {
		for _, k := range strings.Split(strings.ReplaceAll(*keys, `\r`, "\r"), "|") {
			cmds = append(cmds, k)
		}
	}
	m.Gate.Out = &strings.Builder{}
	if *login == "" {
		m.Gate.Keys = cmds
	} else {
		r := newResponder(m.Gate.Out, *login, *password, cmds)
		r.hangup = m.Gate.HangUp
		r.think = *think
		m.Gate.Respond = r.respond
		m.Gate.Answered = r.answered
	}
	m.MaxIdle = 40
	if *watch != "" {
		var lo, n uint32 = 0, 1
		a, l, _ := strings.Cut(*watch, ":")
		fmt.Sscanf(a, "%x", &lo)
		if l != "" {
			fmt.Sscanf(l, "%x", &n)
		}
		m.CPU.WatchLo, m.CPU.WatchHi = lo, lo+n
		m.CPU.Watch = func(c *w32.CPU, addr uint32, v byte) {
			fmt.Fprintf(w, "  WATCH T%d write [%08x]=%02x at eip %08x [%s]\n", m.ThreadID(), addr, v, c.LastEIP, m.ModuleAt(c.LastEIP))
		}
	}
	if *tracePath != "" {
		tf, err := os.Create(*tracePath)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		tw := bufio.NewWriter(tf)
		defer tf.Close()
		defer tw.Flush()
		n := 0
		trace := func(c *w32.CPU, in *x86asm.Inst) {
			if n >= *traceMax {
				return
			}
			n++
			fmt.Fprintf(tw, "T%d %08x %-40s eax=%08x ecx=%08x edx=%08x ebx=%08x esp=%08x ebp=%08x esi=%08x edi=%08x\n",
				m.ThreadID(), c.EIP, x86asm.IntelSyntax(*in, uint64(c.EIP), nil), c.R[0], c.R[1], c.R[2], c.R[3], c.R[4], c.R[5], c.R[6], c.R[7])
		}
		if *traceFrom == "" {
			m.Gate.OnInput = func() { m.SetTrace(trace) }
		} else {
			var from uint32
			fmt.Sscanf(*traceFrom, "%x", &from)
			on := false
			m.SetTrace(func(c *w32.CPU, in *x86asm.Inst) {
				if !on && c.EIP == from {
					on = true
				}
				if on {
					trace(c, in)
				}
			})
		}
	}
	if *play {
		restore := startPlay(m)
		defer restore()
	} else {
		m.Deadline(time.Duration(*secs) * time.Second)
	}
	err = m.Start(flag.Arg(0), *steps)
	m.FlushViews()
	if *screen != "" {
		os.WriteFile(*screen, []byte(m.Gate.Out.String()), 0o644)
	}
	c := m.CPU
	if *dump != "" {
		spec, file, _ := strings.Cut(*dump, "=")
		a, l, _ := strings.Cut(spec, ":")
		var lo, n uint32
		fmt.Sscanf(a, "%x", &lo)
		fmt.Sscanf(l, "%x", &n)
		var sb strings.Builder
		for x := lo; x < lo+n; x += 4 {
			fmt.Fprintf(&sb, "%08x %08x\n", x, c.R32(x))
		}
		os.WriteFile(file, []byte(sb.String()), 0o644)
	}
	fmt.Printf("stopped after %d instructions: %v\n", c.Steps, err)
	if err != nil {
		fmt.Printf("stack: %v\n", m.Stack())
	}
	fmt.Printf("eip=%08x [%s] eax=%08x ecx=%08x edx=%08x ebx=%08x esp=%08x ebp=%08x esi=%08x edi=%08x\n",
		c.LastEIP, m.ModuleAt(c.LastEIP), c.R[0], c.R[1], c.R[2], c.R[3], c.R[4], c.R[5], c.R[6], c.R[7])
}
