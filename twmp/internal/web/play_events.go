package web

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
)

// msgEvent, then one L2 event's JSON line (docs/events.md), is a game
// event for the page's Events and Messages tabs (assist-hud-events.js).
// The stream is the player's own, so it holds only what the game showed
// them: passing lines on keeps the fog of war.
const msgEvent = "event:"

// pageEvents are the event types the page lists: what happened, not the
// helper's working state (status, port, turn, done...), which the HUD
// already draws.
var pageEvents = map[string]bool{
	"msg": true, "notice": true, "news": true, "sector": true, "trade": true,
	"buy": true, "deploy": true, "combat": true, "encounter": true, "course": true,
	"bank": true,
}

// pageEvent reports whether line is an event the page lists. A trade's
// steps before its end are haggling, not news.
func pageEvent(line []byte) bool {
	var e struct {
		Type string `json:"type"`
		Step string `json:"step"`
	}
	if json.Unmarshal(line, &e) != nil || !pageEvents[e.Type] {
		return false
	}
	return e.Type != "trade" || e.Step == "done" || e.Step == "failed"
}

// teePage copies each line of r the page lists to send, as it passes on
// to the helper. send must not block for long: the helper waits on it.
func teePage(r io.Reader, send func([]byte)) io.Reader {
	pr, pw := io.Pipe()
	go func() {
		defer pw.Close()
		sc := bufio.NewScanner(io.TeeReader(r, pw))
		sc.Buffer(make([]byte, 64<<10), 1<<20)
		for sc.Scan() {
			if line := bytes.TrimSpace(sc.Bytes()); len(line) > 0 && pageEvent(line) {
				send(append([]byte(msgEvent), line...))
			}
		}
		// A line too long to read: the helper still gets the rest.
		_, _ = io.Copy(pw, r)
	}()
	return pr
}
