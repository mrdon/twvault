package replays

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

// A share link (/c/<token>) shows one highlight's clip to anyone who has
// it, signed in or not. Only the token's SHA-256 is stored, as with every
// token but invite links, so the player sees the link once, when they
// make it; making another replaces it, and revoking ends it.

// NewShareToken returns a new unguessable token and its hash.
func NewShareToken() (raw string, hash []byte) {
	b := make([]byte, 18)
	_, _ = rand.Read(b)
	raw = base64.RawURLEncoding.EncodeToString(b)
	return raw, HashShareToken(raw)
}

// HashShareToken is the stored form of a share token.
func HashShareToken(raw string) []byte {
	h := sha256.Sum256([]byte(raw))
	return h[:]
}
