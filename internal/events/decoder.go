package events

import (
	"strings"
	"sync"
)

// Decoder turns what a game does into semantic (L2) events. Decoders
// are per game version, since data files differ; the text a game prints
// mostly does not, so most share the text parsers. One decoder is made
// per session and is only called with the log's lock held.
type Decoder interface {
	// File sees each read or write the game makes, unmerged and with
	// all its data, before the turn whose output it led to.
	File(op FileOp)
	// Turn returns the L2 events for a turn just built, including any
	// from the file I/O before it. The log fills in seq.
	Turn(t *Turn) []Semantic
}

// FileOp is one read or write.
type FileOp struct {
	Write bool
	Name  string // as the game named it
	Off   int64
	Data  []byte
}

// Session is what a decoder is told about the game it decodes.
type Session struct {
	Version string // twvault version ID
	Player  string // the BBS user name; the game may use an alias
	// Dir is the game's directory (the emulated C:), or "" when not
	// known. A decoder may read the program's own constant tables
	// there (1.03d's ship class names, which a game may patch), once, at
	// the start. Never data files: what the game reads of those comes
	// through File, which keeps fog of war and replays exact.
	Dir string
}

// Factory makes a decoder for a session.
type Factory func(Session) Decoder

var (
	regMu    sync.Mutex
	registry = map[string]Factory{}
	fallback Factory
)

// Register makes f the decoder factory for the given version IDs.
func Register(f Factory, versions ...string) {
	regMu.Lock()
	defer regMu.Unlock()
	for _, v := range versions {
		registry[strings.ToLower(v)] = f
	}
}

// RegisterDefault makes f the factory for versions without their own.
func RegisterDefault(f Factory) {
	regMu.Lock()
	fallback = f
	regMu.Unlock()
}

// registeredAs is the key a version's decoder or actions are under in
// reg: its ID, or for a registered copy ("1.03d-reg", see twvault's
// internal/game/versions_registered.go) without its own entry, the ID
// of the copy it registers. Registering unlocks features of the same
// program; the game's screens and prompts are the same.
func registeredAs[F any](version string, reg map[string]F) string {
	id := strings.ToLower(version)
	if _, ok := reg[id]; !ok {
		if base, ok := strings.CutSuffix(id, "-reg"); ok {
			return base
		}
	}
	return id
}

// decoderFor returns a decoder for the session, or nil.
func decoderFor(s Session) Decoder {
	regMu.Lock()
	f, ok := registry[registeredAs(s.Version, registry)]
	if !ok {
		f = fallback
	}
	regMu.Unlock()
	if f == nil {
		return nil
	}
	return f(s)
}
