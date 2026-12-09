// Package apikeys keeps players' own API keys for model providers
// (today Anthropic's, for drafting helper scripts). The server must use
// a key, so unlike session tokens it can't keep only a hash: each is
// sealed with AES-256-GCM under a key derived from the server's secret
// (TWMP_SECRET_KEY), bound to its owner, and only its last 4 characters
// are ever shown. Keys are never logged.
package apikeys

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Anthropic is the provider of Claude keys.
const Anthropic = "anthropic"

// MinSecret is the shortest server secret accepted.
const MinSecret = 32

var (
	ErrNoSecret = errors.New("keys can't be stored: the server has no TWMP_SECRET_KEY")
	ErrBadKey   = errors.New("that doesn't look like a Claude API key")
	ErrNoKey    = errors.New("set your Claude API key first")
	errSealed   = errors.New("the stored key can't be opened (was the server's secret changed?)")
)

// Keys stores players' keys. A nil Keys, or one with no secret, stores
// none: the feature is off.
type Keys struct {
	Pool *pgxpool.Pool
	aead cipher.AEAD
}

// New makes the store with the server's secret; "" turns keys off.
func New(pool *pgxpool.Pool, secret string) (*Keys, error) {
	k := &Keys{Pool: pool}
	if secret == "" {
		return k, nil
	}
	if len(secret) < MinSecret {
		return nil, errors.New("TWMP_SECRET_KEY must be at least 32 characters")
	}
	// The secret is any long random string: hashed, so its form doesn't
	// matter and the AES key is always 32 bytes.
	sum := sha256.Sum256([]byte("twmp apikeys v1\x00" + secret))
	block, err := aes.NewCipher(sum[:])
	if err != nil {
		return nil, err
	}
	if k.aead, err = cipher.NewGCM(block); err != nil {
		return nil, err
	}
	return k, nil
}

// Enabled says whether keys can be stored.
func (k *Keys) Enabled() bool { return k != nil && k.aead != nil }

// seal encrypts key for its owner: the user and provider are the
// additional data, so a row copied to another user won't open.
func (k *Keys) seal(userID, provider, key string) []byte {
	nonce := make([]byte, k.aead.NonceSize())
	_, _ = rand.Read(nonce)
	return k.aead.Seal(nonce, nonce, []byte(key), []byte(userID+"/"+provider))
}

func (k *Keys) open(userID, provider string, sealed []byte) (string, error) {
	n := k.aead.NonceSize()
	if len(sealed) < n {
		return "", errSealed
	}
	b, err := k.aead.Open(nil, sealed[:n], sealed[n:], []byte(userID+"/"+provider))
	if err != nil {
		return "", errSealed
	}
	return string(b), nil
}

// Set stores (or replaces) a player's key.
func (k *Keys) Set(ctx context.Context, userID, provider, key string) error {
	if !k.Enabled() {
		return ErrNoSecret
	}
	key = strings.TrimSpace(key)
	if provider == Anthropic && (!strings.HasPrefix(key, "sk-ant-") || len(key) < 20 || len(key) > 300 ||
		strings.ContainsAny(key, " \t\r\n")) {
		return ErrBadKey
	}
	_, err := k.Pool.Exec(ctx, `INSERT INTO user_api_keys (user_id, provider, ciphertext, hint)
		VALUES ($1, $2, $3, $4) ON CONFLICT (user_id, provider)
		DO UPDATE SET ciphertext = EXCLUDED.ciphertext, hint = EXCLUDED.hint, created_at = now()`,
		userID, provider, k.seal(userID, provider, key), key[len(key)-4:])
	return err
}

// Hint is the last 4 characters of a player's key, "" with none.
func (k *Keys) Hint(ctx context.Context, userID, provider string) (string, error) {
	if !k.Enabled() {
		return "", nil
	}
	var hint string
	err := k.Pool.QueryRow(ctx, `SELECT hint FROM user_api_keys WHERE user_id = $1 AND provider = $2`,
		userID, provider).Scan(&hint)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return hint, err
}

// Get is a player's key, "" with none.
func (k *Keys) Get(ctx context.Context, userID, provider string) (string, error) {
	if !k.Enabled() {
		return "", nil
	}
	var sealed []byte
	err := k.Pool.QueryRow(ctx, `SELECT ciphertext FROM user_api_keys WHERE user_id = $1 AND provider = $2`,
		userID, provider).Scan(&sealed)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return k.open(userID, provider, sealed)
}

// Model is the model a player chose to use with their key: "" with no
// choice or no key. The caller checks it's still one it offers.
func (k *Keys) Model(ctx context.Context, userID, provider string) (string, error) {
	if !k.Enabled() {
		return "", nil
	}
	var model string
	err := k.Pool.QueryRow(ctx, `SELECT model FROM user_api_keys WHERE user_id = $1 AND provider = $2`,
		userID, provider).Scan(&model)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return model, err
}

// SetModel stores the model a player chose, which the caller has
// checked; it goes with their key, so with none it's ErrNoKey.
// Replacing the key keeps it; removing the key clears it.
func (k *Keys) SetModel(ctx context.Context, userID, provider, model string) error {
	if !k.Enabled() {
		return ErrNoSecret
	}
	tag, err := k.Pool.Exec(ctx, `UPDATE user_api_keys SET model = $3 WHERE user_id = $1 AND provider = $2`,
		userID, provider, model)
	if err == nil && tag.RowsAffected() == 0 {
		err = ErrNoKey
	}
	return err
}

// Delete removes a player's key.
func (k *Keys) Delete(ctx context.Context, userID, provider string) error {
	if k == nil || k.Pool == nil {
		return nil
	}
	_, err := k.Pool.Exec(ctx, `DELETE FROM user_api_keys WHERE user_id = $1 AND provider = $2`, userID, provider)
	return err
}
