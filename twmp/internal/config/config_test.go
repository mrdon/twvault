package config

import (
	"strings"
	"testing"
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
