// Package config reads twmp's settings from the environment. Every
// setting is an env var so Dokku's config:set is the only knob in
// production; errors name the variable so a bad deploy says what to fix.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config is everything the server needs at boot.
type Config struct {
	DatabaseURL string
	// BaseURL is the public origin, used to build magic links and OAuth
	// redirect URLs. Its scheme also decides whether cookies are Secure.
	BaseURL *url.URL
	// Dev enables the dev-login shortcut and logging magic links. It is
	// refused unless BaseURL is localhost, so it can't leak into prod.
	Dev         bool
	AdminEmails []string // granted admin on sign-in (bootstrap)

	SMTP       SMTP
	Google     OAuthClient
	GitHub     OAuthClient
	MagicTTL   time.Duration
	SessionTTL time.Duration
	// GameRetention: a game nobody has touched for this long is deleted,
	// files and all. 0 keeps games forever.
	GameRetention time.Duration
	// MaxGamesPerUser and MaxGames cap games per owner and on the whole
	// server; 0 means no limit.
	MaxGamesPerUser int
	MaxGames        int
}

// SMTP configures outgoing mail. An empty Host means "log instead of
// send", which is only allowed in dev.
type SMTP struct {
	Host     string
	Port     int
	Username string
	Password string
	From     string
	Security string // "", "tls", "starttls" or "none"
}

// OAuthClient is one social login provider's app credentials. A provider
// with no client id is hidden from the sign-in page.
type OAuthClient struct {
	ClientID     string
	ClientSecret string
}

// Enabled reports whether the provider is configured.
func (o OAuthClient) Enabled() bool { return o.ClientID != "" && o.ClientSecret != "" }

// Load reads the environment. lookup is os.Getenv in production and a
// map in tests.
func Load(lookup func(string) string) (*Config, error) {
	var errs []error
	c := &Config{
		DatabaseURL: lookup("DATABASE_URL"),
		Dev:         truthy(lookup("TWMP_DEV")),
		AdminEmails: splitEmails(lookup("TWMP_ADMIN_EMAILS")),
		Google:      OAuthClient{lookup("TWMP_GOOGLE_CLIENT_ID"), lookup("TWMP_GOOGLE_CLIENT_SECRET")},
		GitHub:      OAuthClient{lookup("TWMP_GITHUB_CLIENT_ID"), lookup("TWMP_GITHUB_CLIENT_SECRET")},
		MagicTTL:    15 * time.Minute,
		SessionTTL:  30 * 24 * time.Hour,
	}
	ret, err := loadRetention(lookup("TWMP_GAME_RETENTION_DAYS"))
	if err != nil {
		errs = append(errs, err)
	}
	c.GameRetention = ret
	if c.MaxGamesPerUser, err = loadCount(lookup, "TWMP_MAX_GAMES_PER_USER", DefaultMaxGamesPerUser); err != nil {
		errs = append(errs, err)
	}
	if c.MaxGames, err = loadCount(lookup, "TWMP_MAX_GAMES", DefaultMaxGames); err != nil {
		errs = append(errs, err)
	}
	if c.DatabaseURL == "" {
		errs = append(errs, errors.New("DATABASE_URL is not set (on Dokku: dokku postgres:link twmp-db twmp)"))
	}
	base := lookup("TWMP_BASE_URL")
	if base == "" && c.Dev {
		base = "http://localhost:8090"
	}
	u, err := parseBase(base)
	if err != nil {
		errs = append(errs, err)
	}
	c.BaseURL = u
	if c.Dev && u != nil && !IsLocalhost(u.Hostname()) {
		errs = append(errs, fmt.Errorf("TWMP_DEV is set but TWMP_BASE_URL %s is not localhost: dev mode is never allowed in production", base))
	}
	smtp, err := loadSMTP(lookup)
	if err != nil {
		errs = append(errs, err)
	}
	c.SMTP = smtp
	if smtp.Host == "" && !c.Dev {
		errs = append(errs, errors.New("TWMP_SMTP_HOST is not set: sign-in emails can't be sent (set TWMP_DEV=1 locally to log links instead)"))
	}
	if smtp.Host != "" && smtp.From == "" {
		errs = append(errs, errors.New("TWMP_MAIL_FROM is not set (e.g. \"twmp <noreply@twdata.org>\")"))
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return c, nil
}

// DefaultRetentionDays is how long an untouched game is kept when
// TWMP_GAME_RETENTION_DAYS is not set.
const DefaultRetentionDays = 14

func loadRetention(v string) (time.Duration, error) {
	days := DefaultRetentionDays
	if v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return 0, fmt.Errorf("TWMP_GAME_RETENTION_DAYS %q must be a whole number of days (0 keeps games forever)", v)
		}
		days = n
	}
	return time.Duration(days) * 24 * time.Hour, nil
}

// Defaults for the game caps.
const (
	DefaultMaxGamesPerUser = 3
	DefaultMaxGames        = 1000
)

func loadCount(lookup func(string) string, name string, def int) (int, error) {
	v := lookup(name)
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("%s %q must be a whole number (0 means no limit)", name, v)
	}
	return n, nil
}

func parseBase(base string) (*url.URL, error) {
	if base == "" {
		return nil, errors.New("TWMP_BASE_URL is not set (e.g. https://twmp.apps.twdata.org)")
	}
	u, err := url.Parse(strings.TrimRight(base, "/"))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("TWMP_BASE_URL %q must be an absolute http(s) URL", base)
	}
	return u, nil
}

func loadSMTP(lookup func(string) string) (SMTP, error) {
	s := SMTP{
		Host:     lookup("TWMP_SMTP_HOST"),
		Port:     587,
		Username: lookup("TWMP_SMTP_USERNAME"),
		Password: lookup("TWMP_SMTP_PASSWORD"),
		From:     lookup("TWMP_MAIL_FROM"),
		Security: strings.ToLower(lookup("TWMP_SMTP_SECURITY")),
	}
	if p := lookup("TWMP_SMTP_PORT"); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n <= 0 || n > 65535 {
			return s, fmt.Errorf("TWMP_SMTP_PORT %q is not a port number", p)
		}
		s.Port = n
	}
	switch s.Security {
	case "", "tls", "starttls", "none":
	default:
		return s, fmt.Errorf("TWMP_SMTP_SECURITY %q must be tls, starttls or none", s.Security)
	}
	return s, nil
}

// SecureCookies reports whether cookies need the Secure flag: always,
// except plain-http localhost during development.
func (c *Config) SecureCookies() bool { return c.BaseURL.Scheme == "https" }

// IsAdminEmail reports whether email is in the bootstrap admin list.
func (c *Config) IsAdminEmail(email string) bool {
	email = strings.ToLower(strings.TrimSpace(email))
	for _, e := range c.AdminEmails {
		if e == email {
			return true
		}
	}
	return false
}

// IsLocalhost reports whether host is a loopback name.
func IsLocalhost(host string) bool {
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

func truthy(v string) bool {
	switch strings.ToLower(v) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

func splitEmails(v string) []string {
	var out []string
	for _, e := range strings.Split(v, ",") {
		if e = strings.ToLower(strings.TrimSpace(e)); e != "" {
			out = append(out, e)
		}
	}
	return out
}

// Getenv adapts os.Getenv for Load.
func Getenv(name string) string { return os.Getenv(name) }
