package main

import (
	"regexp"
	"strings"
	"time"
)

// responder answers TW2002's login prompts (the same flow as twxproxy-db's
// twgs_player.py), then sends one scripted command per command prompt.
type responder struct {
	// think is how long output must be quiet before answering, like a
	// person (and the game's own timers) would expect.
	think      time.Duration
	lastLen    int
	lastChange time.Time
	hangup     func() // called for a "{hangup}" command
	out        *strings.Builder
	since      int
	rules      []rule
	cmds       []string
	next       string // the reply respond() last offered
	cmd        bool   // that reply is a scripted command
	menu       bool   // that reply answered the main menu
	played     bool   // the player has entered the game once
}

type rule struct {
	re    *regexp.Regexp
	reply string // "" = command prompt: send the next scripted command
}

var ansi = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)

var warpRe = regexp.MustCompile(`Warps to Sector\(s\) :\s*\(?(\d+)`)

func newResponder(out *strings.Builder, name, password string, cmds []string) *responder {
	r := &responder{out: out, cmds: cmds}
	add := func(re, reply string) { r.rules = append(r.rules, rule{regexp.MustCompile(re), reply}) }
	add(`What is your name\?\s*$`, name+"\r")
	add(`Enter your choice:\s*$`, "{menu}") // T to play, X once back after quitting
	add(`Confirmed\? \(Y/N\)\?\s*$`, "Y")
	// After T the game waits for ENTER behind a prompt it never sends.
	add(`(?s)^\s*T\s*$`, "\r")
	add(`Use ANSI graphics\?\s*$`, "Y")
	add(`Show today's log\? \(Y/N\) \[N\]\s*$`, "N")
	add(`start a new character in this game\?\s+\(Type Y or N\)\s*$`, "Y")
	add(`Repeat password to verify\.\s+Password\?\s*$`, password+"\r")
	add(`Password\?\s*$`, password+"\r")
	add(`Use \(N\)ew Name or \(B\)BS Name \[B\] \?\s*$`, "B")
	add(`What do you want to name your ship\? \(30 letters\)\s*$`, "Traceship\r")
	add(`What do you want to name your home planet\?[^\n]*\n[^\n]*\n?$`, "Tracehome\r")
	add(`is what you want\?\s*$`, "Y")
	add(`Planet command \(\?=help\) \[D\]\s*$`, "Q")
	add(`Do you wish to engage a Cloaking Device\?\s*$`, "N")
	add(`\[Pause\]\s*$`, " ")
	add(`Command \[TL=[^\]]*\]:\[\d+\] \(\?=Help\)\? :\s*$`, "")
	return r
}

func (r *responder) respond() (string, bool) {
	text := r.out.String()
	if len(text) != r.lastLen {
		r.lastLen, r.lastChange = len(text), time.Now()
	}
	if time.Since(r.lastChange) < r.think {
		return "", false
	}
	if r.since > len(text) {
		r.since = len(text)
	}
	tail := ansi.ReplaceAllString(strings.ReplaceAll(text[r.since:], "\r", ""), "")
	for _, ru := range r.rules {
		if !ru.re.MatchString(tail) {
			continue
		}
		if ru.reply == "{menu}" {
			reply := "T"
			if r.played {
				reply = "X\r"
			}
			r.next, r.cmd, r.menu = reply, false, true
			return reply, true
		}
		if ru.reply != "" {
			r.next, r.cmd, r.menu = ru.reply, false, false
			return ru.reply, true
		}
		if len(r.cmds) == 0 {
			return "", false
		}
		c := r.cmds[0]
		if c == "{hangup}" {
			if r.hangup != nil {
				r.hangup()
			}
			return "", false
		}
		if strings.Contains(c, "{warp}") {
			// First warp of the latest sector display.
			plain := ansi.ReplaceAllString(text, "")
			if i := strings.LastIndex(plain, "Warps to Sector(s) :"); i >= 0 {
				if m := warpRe.FindStringSubmatch(plain[i:]); m != nil {
					c = strings.ReplaceAll(c, "{warp}", m[1])
				}
			}
		}
		r.next, r.cmd = c, true
		return c, true
	}
	return "", false
}

func (r *responder) answered() {
	r.since = r.out.Len()
	if r.menu {
		r.played = true
	}
	if r.cmd && len(r.cmds) > 0 {
		r.cmds = r.cmds[1:]
	}
}
