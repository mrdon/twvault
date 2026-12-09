package apikeys_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/apikeys"
	"github.com/mrdon/twvault/twmp/internal/db/testdb"
	"github.com/mrdon/twvault/twmp/internal/users"
)

const secret = "0123456789abcdef0123456789abcdef-test"

func TestKeyRoundTrip(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	u, err := users.Create(ctx, pool, "keys-"+testdb.Unique()+"@example.com", "", "")
	if err != nil {
		t.Fatal(err)
	}
	k, err := apikeys.New(pool, secret)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := k.Get(ctx, u.ID, apikeys.Anthropic); got != "" {
		t.Fatalf("key before one was set: %q", got)
	}
	if err := k.Set(ctx, u.ID, apikeys.Anthropic, "not a key"); err != apikeys.ErrBadKey {
		t.Fatalf("bad key: %v", err)
	}
	key := "sk-ant-api03-" + strings.Repeat("x", 30) + "WXYZ"
	if err := k.Set(ctx, u.ID, apikeys.Anthropic, " "+key+"\n"); err != nil {
		t.Fatal(err)
	}
	if got, err := k.Get(ctx, u.ID, apikeys.Anthropic); err != nil || got != key {
		t.Fatalf("got %q, %v", got, err)
	}
	if hint, _ := k.Hint(ctx, u.ID, apikeys.Anthropic); hint != "WXYZ" {
		t.Fatalf("hint %q", hint)
	}
	var sealed []byte
	if err := pool.QueryRow(ctx, `SELECT ciphertext FROM user_api_keys WHERE user_id = $1`, u.ID).Scan(&sealed); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, []byte("sk-ant")) {
		t.Fatal("the key is stored in the clear")
	}
	// Another server secret can't open it.
	other, _ := apikeys.New(pool, strings.Repeat("z", 40))
	if _, err := other.Get(ctx, u.ID, apikeys.Anthropic); err == nil {
		t.Fatal("opened under another secret")
	}
	// The model choice goes with the key: kept when it's replaced,
	// cleared when it's removed.
	if m, err := k.Model(ctx, u.ID, apikeys.Anthropic); err != nil || m != "" {
		t.Fatalf("model before a choice: %q %v", m, err)
	}
	if err := k.SetModel(ctx, u.ID, apikeys.Anthropic, "claude-opus-5-5"); err != nil {
		t.Fatal(err)
	}
	if err := k.Set(ctx, u.ID, apikeys.Anthropic, key); err != nil {
		t.Fatal(err)
	}
	if m, _ := k.Model(ctx, u.ID, apikeys.Anthropic); m != "claude-opus-5-5" {
		t.Fatalf("model after replacing the key: %q", m)
	}
	if err := k.Delete(ctx, u.ID, apikeys.Anthropic); err != nil {
		t.Fatal(err)
	}
	if got, _ := k.Get(ctx, u.ID, apikeys.Anthropic); got != "" {
		t.Fatalf("key after delete: %q", got)
	}
	if err := k.SetModel(ctx, u.ID, apikeys.Anthropic, "claude-opus-5-5"); err != apikeys.ErrNoKey {
		t.Fatalf("model with no key: %v", err)
	}
	if err := k.Set(ctx, u.ID, apikeys.Anthropic, key); err != nil {
		t.Fatal(err)
	}
	if m, _ := k.Model(ctx, u.ID, apikeys.Anthropic); m != "" {
		t.Fatalf("model survived removing the key: %q", m)
	}
}

func TestNoSecretNoKeys(t *testing.T) {
	k, err := apikeys.New(nil, "")
	if err != nil || k.Enabled() {
		t.Fatalf("enabled with no secret: %v", err)
	}
	if err := k.Set(context.Background(), "u", apikeys.Anthropic, "sk-ant-xxxxxxxxxxxxxxxxxxxx"); err != apikeys.ErrNoSecret {
		t.Fatalf("set: %v", err)
	}
	if _, err := apikeys.New(nil, "short"); err == nil {
		t.Fatal("short secret accepted")
	}
}
