package web

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/assist"
	"github.com/mrdon/twvault/twmp/internal/auth"
	"github.com/mrdon/twvault/twmp/internal/forwards"
	"github.com/mrdon/twvault/twmp/internal/helpers"
	"github.com/mrdon/twvault/twmp/internal/play"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// Close codes for a call that never reached the game. The browser can't
// see an HTTP error on a WebSocket, so these are sent after the upgrade;
// the reason carries the words to show. 4000+ is the private range.
const (
	closeBusy      websocket.StatusCode = 4001
	closeNotMember websocket.StatusCode = 4003
	closeNotFound  websocket.StatusCode = 4004
	closeNotReady  websocket.StatusCode = 4009
	closeOver      websocket.StatusCode = 4010
	closeRestart   websocket.StatusCode = 4011
	// closeResume: the server is restarting and kept the call; the page
	// calls back by itself and carries on (turns/suspend.go).
	closeResume websocket.StatusCode = 4013
)

const (
	msgBusy      = "Another player is on. Try again later."
	msgNotMember = "Join this game first."
	msgNotReady  = "Not ready yet. Try again in a minute."
	msgOver      = "This game is over."
	msgAwaiting  = "This game is over."
	msgNotFound  = "No such game."
	msgRestart   = "The server is restarting. Try again in a moment."
	msgResume    = "The server is restarting. Reconnecting…"
	msgHungUp    = "Hung up. Your call is saved."
	msgLoggedOff = "You logged off. Your progress is saved"
	msgGameOver  = "Game over: your ship was destroyed. Your progress is saved."
	msgBroken    = "Something went wrong. Try again."
	// msgLockedOut: called again the day their ship was destroyed.
	msgLockedOut = "Your ship was destroyed. You can play again"
)

// hangupGrace is how long a call whose browser has gone waits for the game
// to save and exit after Hangup before giving up on it.
const hangupGrace = 2 * time.Minute

// pingEvery keeps idle calls alive through proxies (nginx drops a quiet
// connection after 60s): a player can think a long time between keys.
const pingEvery = 30 * time.Second

func (s *Server) playRoutes(mux *http.ServeMux) {
	if s.play == nil {
		return
	}
	user := func(h http.HandlerFunc) http.Handler { return auth.RequireUser(h) }
	mux.Handle("GET /games/{id}/play", user(s.playPage))
	mux.Handle("GET /games/{id}/play/ws", user(s.playSocket))
	mux.Handle("POST /games/{id}/wait", user(s.askToWait))
	mux.Handle("POST /games/{id}/feedback", user(s.postFeedback))
}

type playData struct {
	U       *universes.Universe
	Helper  *helpers.Helper // the helper the call goes through, if any
	Problem string          // why the caller can't play; shown instead of the terminal
	Wait    *waitData       // someone else is on: shown instead of the terminal
	// PlayHere offers to end the player's own call held elsewhere (a
	// restart paused it) and play in this window (playHere).
	PlayHere bool
	// Saving is the work after the player's own last call (saving, the
	// rivals' moves), shown instead of the terminal while it runs; the
	// page reloads into the call once it's done.
	Saving *forwards.Job
	// Feedback shows the feedback box under the terminal: to anyone
	// signed in (feedback.go).
	Feedback bool
	// The player's saved helper layout ("" for none) and each layout's
	// skin as JSON, for assist.js (helper_prefs.go).
	HelperLayout, HelperSkins string
}

func (s *Server) playPage(w http.ResponseWriter, r *http.Request) {
	u := s.viewGame(w, r)
	if u == nil {
		return
	}
	d := playData{U: u, Feedback: signedIn(r)}
	d.HelperLayout, d.HelperSkins = s.helperPrefsAttrs(r)
	if h, ok := helpers.Lookup(u.PlayHelper()); ok {
		d.Helper = &h
	}
	status := http.StatusOK
	switch {
	case u.Status != universes.StatusReady:
		d.Problem, status = msgNotReady, http.StatusConflict
	case u.Role == "":
		d.Problem, status = msgNotMember, http.StatusForbidden
	case u.Awaiting:
		d.Problem, status = msgAwaiting, http.StatusConflict
	case u.Over():
		d.Problem, status = msgOver, http.StatusConflict
	default:
		s.checkLine(r, u, &d, r.URL.Query().Has("busy"))
	}
	s.render(w, r, status, "play", page{Title: u.Name, Nav: "games", Data: d})
}

// sameOrigin reports whether a WebSocket handshake comes from a page on
// this site. The socket is authenticated by cookie, so without this any
// site could open a game in a visitor's name.
func (s *Server) sameOrigin(r *http.Request) bool {
	o, err := url.Parse(r.Header.Get("Origin"))
	if err != nil {
		return false
	}
	if s.cfg.Dev && o.Host == r.Host {
		// Dev's base URL must be localhost, but a dev server may be opened
		// by another address (a LAN or VPN IP) to test from another machine.
		return true
	}
	return o.Scheme == s.cfg.BaseURL.Scheme && o.Host == s.cfg.BaseURL.Host
}

func (s *Server) playSocket(w http.ResponseWriter, r *http.Request) {
	if !s.sameOrigin(r) {
		// Usually a misconfigured server, not an attack: say how to fix it.
		log.Error("twmp: play socket refused: its Origin isn't TWMP_BASE_URL; set TWMP_BASE_URL to the URL players open",
			"origin", r.Header.Get("Origin"), "TWMP_BASE_URL", s.cfg.BaseURL.String())
		http.Error(w, "Cross-origin request refused.", http.StatusForbidden)
		return
	}
	u := s.viewGame(w, r)
	if u == nil {
		return
	}
	// Origin is checked above against the configured public URL, which
	// is stricter than the library's Host comparison behind a proxy.
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return // Accept has already answered
	}
	conn.SetReadLimit(16 << 10) // keystrokes, or a short paste
	ctx := r.Context()
	switch {
	case u.Status != universes.StatusReady:
		conn.Close(closeNotReady, msgNotReady)
		return
	case u.Role == "":
		conn.Close(closeNotMember, msgNotMember)
		return
	}
	// A newer call of the same player takes this one over: its socket
	// closes with the reason, and the game hangs up and saves.
	takenOver := make(chan struct{})
	var takeOnce sync.Once
	thisCall, prev, removeCall := s.calls.add(u.ID, auth.From(ctx).User.ID, func() { takeOnce.Do(func() { close(takenOver) }) })
	defer removeCall()
	sess, err := s.openTakingOver(ctx, prev, u.ID, auth.From(ctx).User.ID)
	switch {
	case errors.Is(err, play.ErrBusy):
		conn.Close(closeBusy, msgBusy)
		return
	case errors.Is(err, play.ErrNotMember):
		conn.Close(closeNotMember, msgNotMember)
		return
	case errors.Is(err, play.ErrAwaitingChoice):
		conn.Close(closeOver, msgAwaiting)
		return
	case errors.Is(err, play.ErrGameOver):
		conn.Close(closeOver, msgOver)
		return
	case errors.Is(err, play.ErrNotReady):
		conn.Close(closeNotReady, msgNotReady)
		return
	case errors.Is(err, play.ErrNotFound):
		conn.Close(closeNotFound, msgNotFound)
		return
	case errors.Is(err, play.ErrRestarting):
		conn.Close(closeRestart, msgRestart)
		return
	case err != nil:
		log.Error("twmp: open game session", "universe", u.ID, "err", err)
		conn.Close(websocket.StatusInternalError, msgBroken)
		return
	}
	if ls, ok := sess.(play.LocalScreener); ok && ls.LocalScreen() {
		// Before any screen bytes, so the page decodes them all right.
		if err := conn.Write(ctx, websocket.MessageText, []byte(msgPCScreen)); err != nil {
			sess.Hangup()
			return
		}
	}
	if tr, ok := sess.(play.TurnsReporter); ok {
		go sendTurns(ctx, conn, tr.TurnsLeft())
	}
	userID := auth.From(ctx).User.ID
	notebook := s.notebookFor(u, userID)
	var events *eventLog
	if notebook != nil {
		events = &eventLog{}
	}
	helperMsg, helperTyped, helperDone := startHelper(ctx, conn, sess, notebook, func() assist.Options {
		o := s.helperOptions(ctx, userID)
		o.Today = u.GameToday(time.Now())
		o.Regrowth = u.Settings.PortRegen()
		o.LastSteal = u.LastSteal()
		o.Game = s.gameRecord(u.ID, userID)
		o.OnPanic = func(where string, p any, stack []byte) {
			go panicFeedback(s.feedbackStore(), userID, u.ID, events, where, p, stack)
		}
		return o
	}, u.ID, events)
	if helperMsg == nil {
		events = nil // no helper on this call: nothing to keep
	} else if hm, ok := sess.(play.HelperMarker); ok {
		hm.MarkHelper("kelvin") // for the call's log row (/admin/activity)
	}
	// Feedback comes by HTTP (feedback.go), which finds the log here.
	s.calls.setEvents(thisCall, events)
	call(ctx, conn, sess, u.ID, takenOver, func(msg string) bool {
		return helperMsg != nil && helperMsg(msg)
	}, helperTyped)
	helperDone()
}

// endedMsg says how the game ended for the player: a normal log-off,
// with their turns left when the game showed them, or the game throwing
// them out.
func endedMsg(sess play.Session) string {
	var e play.Ending
	if en, ok := sess.(play.Ender); ok {
		e = en.Ending()
	}
	switch {
	case e.LockedOut == 1:
		return msgLockedOut + " tomorrow."
	case e.LockedOut > 1:
		return fmt.Sprintf("%s in %d days.", msgLockedOut, e.LockedOut)
	case e.Destroyed:
		return msgGameOver
	case e.HasTurns && e.TurnsLeft == 1:
		return msgLoggedOff + ": 1 turn left today."
	case e.HasTurns:
		return fmt.Sprintf("%s: %d turns left today.", msgLoggedOff, e.TurnsLeft)
	}
	return msgLoggedOff + "."
}

// suspended reports a call kept for the page to call back to.
func suspended(sess play.Session) bool {
	s, ok := sess.(play.Suspender)
	return ok && s.Suspended()
}

// sendTurns tells the page the player's turns left (the game's daily
// turns) each time the game shows a new count, until the call ends.
func sendTurns(ctx context.Context, conn *websocket.Conn, left <-chan int) {
	for {
		select {
		case <-ctx.Done():
			return
		case n := <-left:
			if conn.Write(ctx, websocket.MessageText, []byte(msgTurnsLeft+strconv.Itoa(n))) != nil {
				return
			}
		}
	}
}

// msgPCScreen tells the page the screen is a helper PC's, rendered as
// UTF-8, not the door's CP437.
const msgPCScreen = "screen:pc"

// msgTurnsLeft, then a number, is the player's turns left.
const msgTurnsLeft = "turns:"

// call pumps bytes between the browser and the game until the game ends.
// If the browser goes first, it hangs up for them and waits for the game
// to save, so ctx (which Open was given) outlives the game. Text frames
// other than "hangup" go to onText, if set; onKeys, if set, hears of
// each frame of keys typed.
//
// takenOver, closed, ends the call for a newer one of the same player:
// the socket closes saying so, and the game hangs up and saves.
func call(ctx context.Context, conn *websocket.Conn, sess play.Session, universe string, takenOver <-chan struct{}, onText func(string) bool, onKeys func([]byte)) {
	var once sync.Once
	var hungUp atomic.Bool
	hangup := func() { once.Do(sess.Hangup) }

	ended := make(chan error, 1)
	go func() { // game -> browser
		buf := make([]byte, 16<<10)
		sending := true
		for {
			n, err := sess.Read(buf)
			// Once the browser is gone, keep draining so the game is never
			// blocked on output while it saves.
			if n > 0 && sending && conn.Write(ctx, websocket.MessageBinary, buf[:n]) != nil {
				sending = false
			}
			if err != nil {
				ended <- err
				return
			}
		}
	}()

	gone := make(chan struct{})
	go func() { // browser -> game
		defer close(gone)
		for {
			typ, data, err := conn.Read(ctx)
			if err != nil {
				return
			}
			if typ == websocket.MessageText {
				if string(data) == "hangup" {
					hungUp.Store(true)
					hangup()
				} else if onText != nil {
					onText(string(data))
				}
				continue
			}
			// A write after the game has ended fails; Read reports the end.
			_, _ = sess.Write(data)
			if onKeys != nil {
				onKeys(data)
			}
		}
	}()

	tick := time.NewTicker(pingEvery)
	defer tick.Stop()
	for {
		select {
		case <-takenOver:
			takenOver = nil
			hungUp.Store(true)
			conn.Close(closeTakenOver, msgTakenOver)
			hangup()
		case err := <-ended:
			code, reason := websocket.StatusNormalClosure, endedMsg(sess)
			switch {
			case !errors.Is(err, io.EOF):
				log.Error("twmp: game session", "universe", universe, "err", err)
				code, reason = websocket.StatusInternalError, msgBroken
			case takenOver == nil:
				// Closed already, for the newer call.
				<-gone
				return
			case hungUp.Load():
				reason = msgHungUp
			case suspended(sess):
				code, reason = closeResume, msgResume
			}
			conn.Close(code, reason)
			<-gone
			return
		case <-gone:
			conn.CloseNow()
			hangup()
			select {
			case <-ended:
			case <-time.After(hangupGrace):
				log.Warn("twmp: game didn't end after hangup", "universe", universe)
			}
			return
		case <-tick.C:
			go func() {
				pctx, cancel := context.WithTimeout(ctx, pingEvery/2)
				defer cancel()
				if conn.Ping(pctx) != nil {
					conn.CloseNow() // the browser is gone: Read fails, then we hang up
				}
			}()
		}
	}
}
