// Package auth signs callers in without passwords: email magic links,
// Google and GitHub OAuth, and (in dev only) a shortcut. It owns
// server-side sessions, CSRF protection and the RequireUser/RequireRole
// middleware.
//
// Every secret that reaches a browser or inbox (session cookies, magic
// link tokens) is 32 random bytes, and only its SHA-256 is stored, so a
// database leak can't be replayed.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

// newToken returns a random URL-safe token and the hash to store.
func newToken() (raw string, hash []byte) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic("auth: no randomness: " + err.Error()) // crypto/rand never fails on supported platforms
	}
	raw = base64.RawURLEncoding.EncodeToString(b)
	return raw, hashToken(raw)
}

func hashToken(raw string) []byte {
	h := sha256.Sum256([]byte(raw))
	return h[:]
}
