package replays

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

// A share link (/c/<token>) shows one highlight's clip to anyone who has
// it, signed in or not. Links are looked up by the token's SHA-256. The
// token itself is kept too, like a game's invite link, so the player can
// copy the link again any time; making another replaces it, and revoking
// ends it. Links made before tokens were kept have only the hash.

// NewShareToken returns a new unguessable token.
func NewShareToken() string {
	b := make([]byte, 18)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// HashShareToken is the form a share token is looked up by.
func HashShareToken(raw string) []byte {
	h := sha256.Sum256([]byte(raw))
	return h[:]
}
