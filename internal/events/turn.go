package events

import (
	"strings"
	"time"

	"golang.org/x/text/encoding/charmap"
)

// EchoTimeout is how long a turn of nothing but echo (a line answer the
// player is still typing) is held back once input stops, before it is
// written as a turn anyway.
const EchoTimeout = 5 * time.Second

// Waiting is called when the game waits for input, which the machine
// does over and over while it waits. What was sent and printed since the
// last turn becomes a turn, unless the output is only the echo of the
// keys (see isEcho): then the player is typing an answer, and the turn
// goes on until the game answers it. Once nothing is pending, the next
// queued send is typed.
func (l *Log) Waiting() {
	if l == nil {
		return
	}
	l.mu.Lock()
	l.atWait()
	keys, in := l.nextSend()
	l.mu.Unlock()
	// Typed without the lock: the input's tap calls Keys.
	if keys != nil {
		in(keys)
	}
}

// atWait cuts the pending turn at a wait, or holds it back while it is
// only echo.
func (l *Log) atWait() {
	if l.out.Len() == 0 && l.keys.Len() == 0 {
		return
	}
	now := l.now()
	if l.out.Len() != l.seenOut || l.keys.Len() != l.seenKeys {
		l.seenOut, l.seenKeys = l.out.Len(), l.keys.Len()
		if !isEcho(l.out.Bytes(), l.keys.Bytes()) {
			l.flushTurn()
			return
		}
		l.heldSince = now
		return
	}
	// Nothing new: the player stopped typing part way through a line.
	if now.Sub(l.heldSince) >= l.echoTimeout {
		l.flushTurn()
	}
}

// isEcho reports whether out, ANSI escapes aside, could be nothing but
// the game echoing keys: each character one that was typed (in either
// case), a '*' standing in for one (passwords), or the backspace, space,
// backspace that erases one. No output at all is echo too: the game has
// not read the keys yet, or ignored them. Anything else, a newline
// included, is the game answering. Output without keys is never echo.
func isEcho(out, keys []byte) bool {
	if len(keys) == 0 {
		return false
	}
	typed := map[byte]bool{}
	erase := false
	for _, k := range keys {
		switch k {
		case '\b', 0x7f:
			erase = true
		default:
			typed[lower(k)] = true
		}
	}
	n := 0
	for i := 0; i < len(out); i++ {
		c := out[i]
		switch {
		case c == 0x1b:
			i = skipEscape(out, i)
			continue
		case c == '\b' || c == 0x7f:
			if !erase {
				return false
			}
		case c == ' ' && erase:
		case c == '*':
		case c < ' ' || !typed[lower(c)]:
			return false
		}
		n++
	}
	// Echo is about as long as what was typed; erasing a key takes 3.
	return n <= 3*len(keys)
}

// skipEscape returns the index of the last byte of the escape sequence
// starting at out[i].
func skipEscape(out []byte, i int) int {
	if i+1 < len(out) && out[i+1] == '[' {
		i += 2
		for i < len(out) && (out[i] < '@' || out[i] > '~') {
			i++
		}
		return i
	}
	return i + 1
}

func lower(c byte) byte {
	if 'A' <= c && c <= 'Z' {
		return c + 'a' - 'A'
	}
	return c
}

// flushTurn writes the pending turn, if any, and its L2 events.
func (l *Log) flushTurn() {
	l.seenOut, l.seenKeys, l.heldSince = 0, 0, time.Time{}
	if l.out.Len() == 0 && l.keys.Len() == 0 {
		return
	}
	l.seq++
	out := decode(l.out.Bytes())
	row, col := l.scr.Cursor()
	line := l.scr.CursorLine()
	// Some prompts end with a newline, the answer typed below them.
	for y := row - 1; strings.TrimSpace(line) == "" && y >= 0 && y >= row-2; y-- {
		line = l.scr.Line(y)
	}
	t := &Turn{
		Seq:    l.seq,
		Keys:   decode(l.keys.Bytes()),
		Out:    out,
		Text:   Strip(out),
		Screen: l.scr.Lines(),
		Cursor: [2]int{row, col},
		Prompt: Prompt{Kind: ClassifyPrompt(line), Line: line},
	}
	l.prompt, l.promptLine = t.Prompt.Kind, t.Prompt.Line
	if l.inFlight {
		t.InReplyTo, l.inFlight, l.replyTo = l.replyTo, false, ""
	}
	l.out.Reset()
	l.keys.Reset()
	l.emit(TypeTurn, t)
	var evs []Semantic
	if l.dec != nil {
		evs = l.dec.Turn(t)
		for _, e := range evs {
			e.l2().Seq = l.seq
			l.write(typeOf(e), e)
		}
	}
	if l.acts != nil {
		l.acts.Turn(t, evs)
	}
	if l.active != nil {
		l.step(t, evs)
	}
	l.write(TypeTurnEnd, &TurnEnd{Seq: l.seq})
	if l.onTurn != nil {
		l.onTurn(l.seq)
	}
}

// typeOf is an L2 event's type name.
func typeOf(e Semantic) string {
	switch e.(type) {
	case *Status:
		return TypeStatus
	case *Sector:
		return TypeSector
	case *Port:
		return TypePort
	case *Trade:
		return TypeTrade
	case *Msg:
		return TypeMsg
	case *Notice:
		return TypeNotice
	case *Confirm:
		return TypeConfirm
	case *PlanetInfo:
		return TypePlanet
	case *Deploy:
		return TypeDeploy
	case *Buy:
		return TypeBuy
	case *Scan:
		return TypeScan
	case *Combat:
		return TypeCombat
	case *Course:
		return TypeCourse
	case *Encounter:
		return TypeEncounter
	case *Bank:
		return TypeBank
	case *News:
		return TypeNews
	case *Rankings:
		return TypeRankings
	case *Explored:
		return TypeExplored
	case *DeployedList:
		return TypeDeployed
	case *Avoids:
		return TypeAvoids
	case *WarpMap:
		return TypeWarpMap
	case *ShipSpec:
		return TypeShipSpec
	case *Game:
		return TypeGame
	case *Treasury:
		return TypeTreasury
	case *PlanetScan:
		return TypePlanetScan
	}
	panic("events: unknown semantic event")
}

func decode(b []byte) string {
	s, err := charmap.CodePage437.NewDecoder().Bytes(b)
	if err != nil {
		return string(b)
	}
	return string(s)
}
