package users

import (
	"errors"
	"strings"
	"unicode"
)

// Handle rules follow BBS custom: a short alias, letters first, spaces
// allowed ("Dread Pirate"), unique ignoring case. Kept to what fits on
// the TW2002 rankings screen.
const (
	HandleMin = 2
	HandleMax = 20
)

var (
	ErrHandleTaken    = errors.New("that handle is already taken")
	ErrHandleInvalid  = errors.New("handles are 2 to 20 letters, digits, spaces, dashes, dots or underscores, starting with a letter")
	ErrHandleReserved = errors.New("that handle is reserved")
)

// reserved handles would let someone pass as staff or the system.
var reserved = map[string]bool{
	"admin": true, "administrator": true, "sysop": true, "root": true,
	"system": true, "twmp": true, "moderator": true, "staff": true,
	"support": true, "the sysop": true,
}

// NormalizeHandle trims and collapses inner whitespace, then checks the
// rules. It returns the handle as it will be shown.
func NormalizeHandle(h string) (string, error) {
	h = strings.Join(strings.Fields(h), " ")
	n := len([]rune(h))
	if n < HandleMin || n > HandleMax {
		return "", ErrHandleInvalid
	}
	for i, r := range h {
		switch {
		case i == 0 && !unicode.IsLetter(r):
			return "", ErrHandleInvalid
		case r > unicode.MaxASCII:
			// ASCII only: the game and BBS-era fonts can't show the rest,
			// and look-alike letters would defeat case-insensitive uniqueness.
			return "", ErrHandleInvalid
		case unicode.IsLetter(r), unicode.IsDigit(r), strings.ContainsRune(" -_.", r):
		default:
			return "", ErrHandleInvalid
		}
	}
	if reserved[strings.ToLower(h)] {
		return "", ErrHandleReserved
	}
	return h, nil
}

// NormalizeEmail lowercases and trims an address and does a light
// sanity check; the real check is that a sign-in link reaches it.
func NormalizeEmail(e string) (string, bool) {
	e = strings.ToLower(strings.TrimSpace(e))
	at := strings.LastIndexByte(e, '@')
	if at < 1 || at == len(e)-1 || len(e) > 254 || strings.ContainsAny(e, " \t\r\n<>,;") {
		return "", false
	}
	if !strings.Contains(e[at+1:], ".") {
		return "", false
	}
	return e, true
}
