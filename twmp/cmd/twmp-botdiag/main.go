// Command twmp-botdiag looks into how a game's rivals played, from
// copies of its snapshots (the twmp-bot-review skill fetches them). It
// is a referee's tool: it reads every trader's records, so its output
// is for the developer, never for players or rivals.
//
//	twmp-botdiag state DIR...   # each trader, their fighters and planets, per game directory
//	twmp-botdiag replay -dir DIR -date 1992-12-22 -seed N -rival "Name:preset" [-turns 750] [-began 1992-12-17 -days 7] -out LOGDIR
//
// replay plays one rival's day on DIR (a scratch copy: it is changed)
// with the decision log on, as rivalplay would. Never point it at
// production data.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/internal/tw103d/census"
	"github.com/mrdon/twvault/internal/tw103d/twdata"
	"github.com/mrdon/twvault/twmp/internal/rivals"
	"github.com/mrdon/twvault/twmp/internal/universes"
	"github.com/mrdon/twvault/twmp/internal/victory"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: twmp-botdiag state DIR... | replay [flags]")
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "state":
		err = state(os.Args[2:])
	case "replay":
		err = replay(os.Args[2:])
	default:
		err = fmt.Errorf("unknown command %q", os.Args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "twmp-botdiag:", err)
		os.Exit(1)
	}
}

func state(dirs []string) error {
	for _, dir := range dirs {
		ps, err := twdata.Players.ReadAll(dir)
		if err != nil {
			return err
		}
		c, err := census.Read(dir)
		if err != nil {
			return err
		}
		fmt.Printf("== %s day=%d\n", dir, c.Day)
		for _, p := range ps {
			if p.Name == "" {
				continue
			}
			idx := -1
			if cp, ok := c.Player(p.Name); ok {
				idx = cp.Index
			}
			figs, fsec, planets := 0, 0, 0
			for _, f := range c.Fighters {
				if int(f.Owner.Player) == idx {
					figs += f.Count
					fsec++
				}
			}
			for _, pl := range c.Planets {
				if int(pl.Owner.Player) == idx {
					planets++
				}
			}
			fmt.Printf("%-14s sec=%-5d turns=%-4d figs=%-5d shields=%-4d holds=%-3d cred=%-9d exp=%-6d align=%-6d blown=%d killedBy=%d lastOn=%d deployed=%d/%dsec planets=%d\n",
				p.Name, p.InSector(), p.Turns, p.Fighters, p.Shields, p.Holds, twdata.Credits(p.Credits), p.Experience,
				p.Alignment, p.BlownUp, p.KilledBy, p.LastOn, figs, fsec, planets)
		}
		for _, pl := range c.Planets {
			fmt.Printf("  planet %d %q sec=%d owner=%d cit=%d treasury=%d\n", pl.Number, pl.Name, pl.Sector, pl.Owner.Player, pl.Citadel, pl.Treasury)
		}
	}
	return nil
}

func replay(args []string) error {
	fl := flag.NewFlagSet("replay", flag.ExitOnError)
	dir := fl.String("dir", "", "game directory (a scratch copy; it is changed)")
	out := fl.String("out", "", "log directory")
	date := fl.String("date", "", "game date to pin, YYYY-MM-DD (the night's .tw-maintenance)")
	seed := fl.Uint64("seed", 0, "the universe's rival_seed")
	rival := fl.String("rival", "", "name:preset")
	turns := fl.Int("turns", 0, "set the rival's turns first (rolling games grant them before play)")
	maxTurns := fl.Int("max", 0, "turns to spend at most (0: all)")
	began := fl.String("began", "", "victory day 1, YYYY-MM-DD (empty: no race)")
	days := fl.Int("days", 0, "victory days")
	cloaks := fl.Bool("cloaks", false, "rivals may cloak")
	endless := fl.Bool("endless", false, "the game has no end date (no Time win, no score race)")
	fl.Parse(args)
	name, preset, ok := strings.Cut(*rival, ":")
	p, known := rivals.Presets[preset]
	if *dir == "" || *out == "" || *date == "" || !ok || !known {
		return fmt.Errorf("need -dir, -out, -date and -rival name:preset (a known preset)")
	}
	v, err := universes.GameVersion("1.03d")
	if err != nil {
		return err
	}
	d, err := time.ParseInLocation("2006-01-02", *date, time.Local)
	if err != nil {
		return err
	}
	if err := game.PinCalendar(*dir, d); err != nil {
		return err
	}
	if *turns > 0 {
		if err := setTurns(*dir, name, *turns); err != nil {
			return err
		}
	}
	var wins rivals.Wins
	if *days > 0 {
		b, err := time.ParseInLocation("2006-01-02", *began, time.Local)
		if err != nil {
			return fmt.Errorf("-began: %w", err)
		}
		wins = rivals.Wins{Days: *days, Began: b, Sectors: victory.Sectors, Score: !*endless}
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		return err
	}
	f, err := os.Create(filepath.Join(*out, strings.ReplaceAll(strings.ToLower(name), " ", "_")+".log"))
	if err != nil {
		return err
	}
	defer f.Close()
	tap, err := os.Create(filepath.Join(*out, strings.ReplaceAll(strings.ToLower(name), " ", "_")+".events"))
	if err != nil {
		return err
	}
	defer tap.Close()
	rep, err := rivals.PlayDay(context.Background(), rivals.Day{Version: v, GameDir: *dir, Name: name, Ship: name,
		Persona: p, Seed: *seed, Date: game.GameNow(*dir), MaxTurns: *maxTurns, Wall: 10 * time.Minute, Wins: wins,
		Cloaks: *cloaks, Tap: tap, Logf: func(fm string, a ...any) { fmt.Fprintf(f, fm+"\n", a...) }})
	fmt.Fprintf(f, "REPORT err=%v %+v\n", err, rep)
	fmt.Printf("%s: used=%d left=%d stopped=%q focus=%s ambition=%s credits %d->%d profit=%d trades=%d attacks=%d planets=%d failures=%d last=%q err=%v\n",
		name, rep.TurnsUsed, rep.TurnsLeft, rep.Stopped, rep.Focus, rep.Ambition, rep.CreditsBefore, rep.CreditsAfter,
		rep.Profit, rep.Trades, rep.Attacks, rep.Planets, rep.Failures, rep.LastFailure, err)
	return nil
}

func setTurns(dir, name string, n int) error {
	ps, err := twdata.Players.ReadAll(dir)
	if err != nil {
		return err
	}
	for i, p := range ps {
		if p.Name == name {
			p.Turns = n
			return twdata.Players.Write(dir, i+twdata.Players.First, p)
		}
	}
	return fmt.Errorf("no trader %q", name)
}
