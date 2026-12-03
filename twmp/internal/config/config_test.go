package config

import (
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/sitecfg"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestDevNeedsLocalhost(t *testing.T) {
	_, err := Load(env(map[string]string{
		"DATABASE_URL": "postgres://x", "TWMP_DEV": "1", "TWMP_BASE_URL": "https://twmp.apps.twdata.org",
	}))
	if err == nil || !strings.Contains(err.Error(), "never allowed in production") {
		t.Fatalf("dev mode on a public URL was accepted: %v", err)
	}
}

func TestDevDefaults(t *testing.T) {
	c, err := Load(env(map[string]string{"DATABASE_URL": "postgres://x", "TWMP_DEV": "true"}))
	if err != nil {
		t.Fatal(err)
	}
	if c.SecureCookies() || c.BaseURL.String() != "http://localhost:8090" {
		t.Fatalf("got base %s secure %v", c.BaseURL, c.SecureCookies())
	}
}

// In dev, the base URL follows the address the server listens on, so the
// play socket's origin check passes on any port; the localhost check
// still holds.
func TestDevBaseFromAddr(t *testing.T) {
	dev := map[string]string{"DATABASE_URL": "postgres://x", "TWMP_DEV": "1"}
	for addr, want := range map[string]string{
		"127.0.0.1:8093": "http://127.0.0.1:8093",
		":9000":          "http://localhost:9000",
		"0.0.0.0:9001":   "http://localhost:9001",
		"localhost:9002": "http://localhost:9002",
		"":               "http://localhost:8090",
	} {
		c, err := LoadFor(env(dev), addr)
		if err != nil || c.BaseURL.String() != want {
			t.Errorf("addr %q: base %v (%v), want %s", addr, c.BaseURL, err, want)
		}
	}
	if _, err := LoadFor(env(dev), "192.168.1.5:8090"); err == nil || !strings.Contains(err.Error(), "never allowed in production") {
		t.Errorf("dev on a LAN address was accepted: %v", err)
	}
	set := map[string]string{"DATABASE_URL": "postgres://x", "TWMP_DEV": "1", "TWMP_BASE_URL": "http://localhost:7000"}
	if c, err := LoadFor(env(set), "127.0.0.1:8093"); err != nil || c.BaseURL.String() != "http://localhost:7000" {
		t.Errorf("TWMP_BASE_URL set: %v %v", c.BaseURL, err)
	}
	prod := map[string]string{"DATABASE_URL": "postgres://x", "TWMP_SMTP_HOST": "smtp", "TWMP_MAIL_FROM": "x@y"}
	if _, err := LoadFor(env(prod), "127.0.0.1:8093"); err == nil || !strings.Contains(err.Error(), "TWMP_BASE_URL") {
		t.Errorf("outside dev, the address stood in for TWMP_BASE_URL: %v", err)
	}
}

func TestProductionRequirements(t *testing.T) {
	_, err := Load(env(map[string]string{}))
	for _, want := range []string{"DATABASE_URL", "TWMP_BASE_URL", "TWMP_SMTP_HOST"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("missing %s not reported: %v", want, err)
		}
	}
	c, err := Load(env(map[string]string{
		"DATABASE_URL": "postgres://x", "TWMP_BASE_URL": "https://twmp.example.org/",
		"TWMP_SMTP_HOST": "smtp.example.org", "TWMP_MAIL_FROM": "twmp <noreply@example.org>",
		"TWMP_ADMIN_EMAILS": " Don@Example.org, ", "TWMP_GITHUB_CLIENT_ID": "id",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if !c.SecureCookies() || !c.IsAdminEmail("don@example.org") || c.GitHub.Enabled() {
		t.Fatalf("config = %+v", c)
	}
}

func TestSettingsFromEnv(t *testing.T) {
	c, err := Load(env(map[string]string{"DATABASE_URL": "postgres://x", "TWMP_DEV": "1",
		"TWMP_GAME_RETENTION_DAYS": "30", "TWMP_MAX_GAMES": "0"}))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{sitecfg.GameRetentionDays: 30, sitecfg.MaxGames: 0}
	if len(c.Settings) != len(want) || c.Settings[sitecfg.GameRetentionDays] != 30 || c.Settings[sitecfg.MaxGames] != 0 {
		t.Errorf("got %v, want %v", c.Settings, want)
	}
	for _, bad := range []string{"-1", "ninety"} {
		_, err := Load(env(map[string]string{"DATABASE_URL": "postgres://x", "TWMP_DEV": "1", "TWMP_GAME_RETENTION_DAYS": bad}))
		if err == nil || !strings.Contains(err.Error(), "TWMP_GAME_RETENTION_DAYS") {
			t.Errorf("%q accepted: %v", bad, err)
		}
	}
}
