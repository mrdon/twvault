package w32

import (
	"strings"
	"sync"
	"time"
)

// TWGSGate.dll replacement: the game's link to TWGS, done in Go.
// Argument counts come from spike/twgs-trace/gate_sigs.py.

var gateSigs = map[string]int{
	"GS_setGetPing": 2, "GS_setCloseEvent": 2, "GS_setGameEvent": 2, "GS_setInitEvent": 2,
	"GS_setGetInput": 2, "GS_setOpenEvent": 2, "GS_setInputRate": 1, "GS_setOutputRate": 1,
	"GS_setLatency": 1, "GS_getLatency": 0, "GS_gameEventPending": 0, "GS_gameEvent": 1,
	"GS_getServerMessage": 1, "GS_waitForObjects": 4, "GS_waitForObject": 2, "GS_setParameters": 3,
	"GS_channelOpen": 0, "GS_channel": 0, "GS_shutdownChannel": 1, "GS_closeChannel": 0,
	"GS_initChannel": 2, "GS_updatePing": 0, "GS_ready": 0, "GS_canSend": 0, "GS_sendString": 1,
	"GS_setInputEvent": 0, "GS_isValid": 0, "GS_destroyChannel": 0, "GS_getGameID": 0,
	"GS_registerUser": 1, "GS_getUserID": 0, "GS_unregisterUser": 0, "GS_userIsRegistered": 1,
	"GS_postGameEvent": 4, "GS_broadcastGameEvent": 7, "GS_sendGameEvent": 4, "GS_Initialized": 0,
	"GS_SetGameRestart": 1, "GS_GetGameRestart": 3, "GS_ClearGameRestart": 0, "GS_AddUnusedOutput": 1,
	"GS_AllocateSharedMemory": 3, "GS_FreeSharedMemory": 1, "GS_LockSharedMemory": 1,
	"GS_UnlockSharedMemory": 1, "GS_createChannelClient": 0, "GS_destroyChannelClient": 0,
}

// Gate holds the game's registered callbacks and its output.
type Gate struct {
	Callbacks map[string][2]uint32 // name -> (code, self)
	// Out, if set, collects all output (a transcript for tools like
	// w32run); left nil in a session, where it would grow without bound.
	Out       *strings.Builder
	userID    uint32
	// Keys are input chunks; each is delivered once the game is idle.
	Keys []string
	// KeyDelay is how long output must have been quiet before the next of
	// Keys is typed: like a person, not faster than the game's own timers
	// expect (TW2002 sets up some state on its first 250 ms tick).
	KeyDelay time.Duration
	lastOut  time.Time
	// Respond, if set, is asked for input when the game is idle and Keys is
	// empty; ok=false means nothing to send. Answered is called after a
	// Respond reply has been delivered.
	Respond  func() (reply string, ok bool)
	Answered func()
	// OnInput, if set, is called before each input chunk is delivered.
	OnInput func()
	// OnOutput, if set, receives game output as it is sent.
	OnOutput func(string)
	pumping  bool
	// inputReq is set by GS_setInputEvent: the game drained its buffer and
	// asks for more; the real gate's receive thread then calls GetInput.
	inputReq bool
	pump     *gthread
	player   uint32 // the player registered by this session (GS_registerUser)

	liveMu sync.Mutex
	live   []byte // typed keys (Type), delivered at once
	hangup bool   // the player dropped carrier (HangUp)
}

// HangUp drops the connection, as a modem losing carrier or a closed telnet
// session would: the gate fires the game's Close callback and the game logs
// the player out and exits by itself. Safe from any goroutine.
func (g *Gate) HangUp() {
	g.liveMu.Lock()
	g.hangup = true
	g.liveMu.Unlock()
}

func (g *Gate) hungUp() bool {
	g.liveMu.Lock()
	defer g.liveMu.Unlock()
	return g.hangup
}

// Type queues keys typed by a live player; safe from any goroutine.
func (g *Gate) Type(b []byte) {
	g.liveMu.Lock()
	g.live = append(g.live, b...)
	g.liveMu.Unlock()
}

func (g *Gate) takeLive() string {
	g.liveMu.Lock()
	defer g.liveMu.Unlock()
	k := string(g.live)
	g.live = nil
	return k
}

func (g *Gate) hasLive() bool {
	g.liveMu.Lock()
	defer g.liveMu.Unlock()
	return len(g.live) > 0
}

// quiet reports whether every thread but self is blocked.
func (m *Machine) quiet(self *gthread) bool {
	for _, t := range m.gthreads {
		if t != self && t.runnable() {
			return false
		}
	}
	return true
}

// gatePump runs on its own guest thread, as TWGSGate's receive thread does:
// it waits for input and hands it to the game's GetInput callback.
func gatePump(m *Machine, a []uint32) uint32 {
	buf := m.Alloc(1024)
	self := m.cur
	m.Gate.pump = self
	// A player connects: the real gate fires Init then Open on its thread.
	// Init starts a 10 s "connection never opened" timer that Open cancels.
	for _, ev := range []string{"GS_setInitEvent", "GS_setOpenEvent"} {
		m.block(func() bool { return m.quiet(self) }, 0xFFFFFFFF)
		if cb, ok := m.Gate.Callbacks[ev]; ok {
			m.logf("gate fires %s", ev)
			if _, err := m.CallGuest(cb[0], 0, cb[1], 0); err != nil {
				panic(err)
			}
		}
	}
	ready := func() bool {
		if m.Gate.hasLive() || m.Gate.hungUp() {
			return true
		}
		if !m.quiet(self) {
			return false
		}
		if len(m.Gate.Keys) > 0 {
			return time.Since(m.Gate.lastOut) >= m.Gate.KeyDelay
		}
		if m.Gate.Respond != nil {
			_, ok := m.Gate.Respond()
			return ok
		}
		return false
	}
	for {
		m.block(func() bool { return m.Gate.inputReq || ready() }, 0xFFFFFFFF)
		if m.Gate.hungUp() {
			m.logf("gate: carrier dropped, firing Close")
			if cb, ok := m.Gate.Callbacks["GS_setCloseEvent"]; ok {
				if _, err := m.CallGuest(cb[0], 0, cb[1], 0); err != nil {
					panic(err)
				}
			}
			m.block(func() bool { return false }, 0xFFFFFFFF) // the line is dead
		}
		var k string
		answered := false
		if m.Gate.hasLive() {
			k = m.Gate.takeLive()
		} else if ready() {
			if len(m.Gate.Keys) > 0 {
				k = m.Gate.Keys[0]
				m.Gate.Keys = m.Gate.Keys[1:]
			} else {
				k, _ = m.Gate.Respond()
				answered = true
			}
		}
		m.Gate.inputReq = false
		m.logf("gate IN %q", k)
		if m.Gate.OnInput != nil {
			m.Gate.OnInput()
		}
		m.CPU.WriteBytes(buf, []byte(k))
		cb := m.Gate.Callbacks["GS_setGetInput"]
		if _, err := m.CallGuest(cb[0], 0, cb[1], buf, uint32(len(k))); err != nil {
			panic(err)
		}
		if answered && m.Gate.Answered != nil {
			m.Gate.Answered()
		}
	}
}

func registerGate(m *Machine) {
	m.Gate = &Gate{Callbacks: map[string][2]uint32{}, userID: 1}
	d := "twgsgate.dll"
	ret1 := map[string]bool{"GS_isValid": true, "GS_ready": true, "GS_channelOpen": true, "GS_canSend": true,
		"GS_Initialized": true, "GS_createChannelClient": true, "GS_initChannel": true}
	for name, n := range gateSigs {
		name, n := name, n
		switch {
		case strings.HasPrefix(name, "GS_set") && strings.HasSuffix(name, "Event") && n == 2,
			name == "GS_setGetInput", name == "GS_setGetPing":
			m.def(d, name, n, func(m *Machine, a []uint32) uint32 {
				m.Gate.Callbacks[name] = [2]uint32{a[0], a[1]}
				if name == "GS_setGetInput" && !m.Gate.pumping {
					m.Gate.pumping = true
					m.startThread(m.thunk("twvault", "gatePump"), 0, false)
				}
				m.logf("gate: %s -> code=%08x [%s] self=%08x", name, a[0], m.ModuleAt(a[0]), a[1])
				return 0
			})
		case ret1[name]:
			m.def(d, name, n, ret(1))
		default:
			m.def(d, name, n, ret(0))
		}
	}
	m.def(d, "GS_sendString", 1, func(m *Machine, a []uint32) uint32 {
		s := m.CPU.CString(a[0])
		m.Gate.lastOut = time.Now()
		if m.Gate.Out != nil {
			m.Gate.Out.WriteString(s)
		}
		if m.Gate.OnOutput != nil {
			m.Gate.OnOutput(s)
		}
		m.logf("gate OUT %q", s)
		if s == "" {
			m.logf("    empty output; ret=%08x stack: %v len=%d refs=%d data=%q", m.CPU.R32(m.CPU.R[ESP]), stackOf(m.CPU),
				int32(m.CPU.R32(a[0]-4)), int32(m.CPU.R32(a[0]-8)), m.CPU.ReadBytes(a[0], 72))
		}
		return 1
	})
	m.def("twvault", "gatePump", 0, gatePump)
	// Who is in the game: TWGS keeps this across nodes so a player can't
	// log in twice. One session per machine for now.
	m.def(d, "GS_registerUser", 1, func(m *Machine, a []uint32) uint32 {
		m.Gate.player = a[0]
		return 1
	})
	m.def(d, "GS_unregisterUser", 0, func(m *Machine, a []uint32) uint32 {
		m.Gate.player = 0
		return 1
	})
	m.def(d, "GS_userIsRegistered", 1, func(m *Machine, a []uint32) uint32 {
		return b2u(a[0] != 0 && a[0] == m.Gate.player)
	})
	m.def(d, "GS_setInputEvent", 0, func(m *Machine, a []uint32) uint32 {
		m.Gate.inputReq = true
		// The gate's receive thread runs at once, as it would on Windows.
		m.scheduleTo(m.Gate.pump)
		return 1
	})
	m.def(d, "GS_getUserID", 0, func(m *Machine, a []uint32) uint32 { return m.Gate.userID })
	m.def(d, "GS_waitForObject", 2, func(m *Machine, a []uint32) uint32 { return m.wait(a[0], a[1]) })
	m.def(d, "GS_waitForObjects", 4, func(m *Machine, a []uint32) uint32 {
		r := m.waitMany(a[0], a[1], a[2] != 0, a[3])
		var desc []string
		for i := uint32(0); i < a[0]; i++ {
			h := m.CPU.R32(a[1] + 4*i)
			o := m.obj(h)
			if o == nil {
				desc = append(desc, sprintf("%x:?", h))
				continue
			}
			desc = append(desc, sprintf("%x:%s(manual=%v,sig=%v)", h, o.kind, o.manual, o.signal))
		}
		m.logf("GS_waitForObjects [%s] -> %d", strings.Join(desc, " "), r)
		return r
	})
}
