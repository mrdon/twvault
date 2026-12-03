package config

import (
	"strings"
	"testing"
	"time"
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

func TestGameRetention(t *testing.T) {
	base := map[string]string{"DATABASE_URL": "postgres://x", "TWMP_DEV": "1"}
	for v, want := range map[string]time.Duration{
		"": DefaultRetentionDays * 24 * time.Hour, "0": 0, "30": 30 * 24 * time.Hour,
	} {
		m := map[string]string{"TWMP_GAME_RETENTION_DAYS": v}
		for k, x := range base {
			m[k] = x
		}
		c, err := Load(env(m))
		if err != nil {
			t.Fatalf("%q: %v", v, err)
		}
		if c.GameRetention != want {
			t.Errorf("%q: got %v, want %v", v, c.GameRetention, want)
		}
	}
	for _, bad := range []string{"-1", "ninety"} {
		m := map[string]string{"TWMP_GAME_RETENTION_DAYS": bad}
		for k, x := range base {
			m[k] = x
		}
		if _, err := Load(env(m)); err == nil || !strings.Contains(err.Error(), "TWMP_GAME_RETENTION_DAYS") {
			t.Errorf("%q accepted: %v", bad, err)
		}
	}
}

func TestGameCaps(t *testing.T) {
	c, err := Load(env(map[string]string{"DATABASE_URL": "postgres://x", "TWMP_DEV": "1"}))
	if err != nil {
		t.Fatal(err)
	}
	if c.MaxGamesPerUser != DefaultMaxGamesPerUser || c.MaxGames != DefaultMaxGames {
		t.Errorf("defaults: %d %d", c.MaxGamesPerUser, c.MaxGames)
	}
	c, err = Load(env(map[string]string{"DATABASE_URL": "postgres://x", "TWMP_DEV": "1",
		"TWMP_MAX_GAMES_PER_USER": "0", "TWMP_MAX_GAMES": "50"}))
	if err != nil || c.MaxGamesPerUser != 0 || c.MaxGames != 50 {
		t.Errorf("set: %v %+v", err, c)
	}
	_, err = Load(env(map[string]string{"DATABASE_URL": "postgres://x", "TWMP_DEV": "1", "TWMP_MAX_GAMES": "-2"}))
	if err == nil || !strings.Contains(err.Error(), "TWMP_MAX_GAMES") {
		t.Errorf("negative cap accepted: %v", err)
	}
}
