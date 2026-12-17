package replays

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// A highlight's text is stored as its own player reads it, in the
// second person ("Your ship was destroyed by Tester"). Anyone else (the
// game's feed, a published highlight, a share link) reads it about the
// player by handle ("Zed's ship was destroyed by Tester"). The words are
// turned at render time, so highlights stored before this read right
// too.

// TextFor is the highlight's text as viewerID reads it: as stored for
// its own player, about the player by name for anyone else.
func (h *Highlight) TextFor(viewerID string) string {
	if viewerID != "" && viewerID == h.UserID {
		return h.Text
	}
	return Told(h.Kind, h.Text, h.Player)
}

// subjectless are the kinds whose text starts with what the player did
// ("Destroyed the port Zaibon"): told of someone, it gets their name.
var subjectless = map[string]bool{
	KindAttack: true, KindMines: true, KindKill: true, KindEscape: true, KindPort: true,
	KindPlanet: true, KindClaim: true, KindCapture: true, KindRobbery: true, KindTheft: true, KindReward: true,
	KindTrade: true,
}

// Told turns a highlight's text, as tag.go writes it for its own
// player, into one about player. Text it doesn't recognise (a clip's
// title, which its player wrote) is kept as it is.
func Told(kind, text, player string) string {
	if player == "" {
		player = "A trader"
	}
	their := possessive(player)
	switch {
	case subjectless[kind]:
		return player + " " + lowerFirst(text)
	case kind == KindAmbush:
		return strings.Replace(text, " your ship", " "+their+" ship", 1)
	case kind == KindDeath:
		text = strings.Replace(text, "Your ship", their+" ship", 1)
		return strings.Replace(text, "; escaped in a pod", ", escaping in a pod", 1)
	case kind == KindBusted:
		return player + " was " + lowerFirst(text)
	case kind == KindRank:
		return player + " is " + lowerFirst(text)
	case kind == KindFed:
		const fed = "The Federation shot down your fighters"
		if rest, ok := strings.CutPrefix(text, fed); ok {
			return their + " fighters were shot down by the Federation" + rest
		}
	case kind == KindClip:
		if rest, ok := strings.CutPrefix(text, "Clip from your turn"); ok {
			return "Clip from " + their + " turn" + rest
		}
	}
	return text
}

func lowerFirst(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToLower(r)) + s[n:]
}
