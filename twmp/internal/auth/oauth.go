package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"
	"golang.org/x/oauth2"

	"github.com/mrdon/twvault/twmp/internal/users"
)

// Profile is what a provider tells us about the person signing in.
type Profile struct {
	Subject       string // the provider's stable account id
	Email         string
	EmailVerified bool
	Name          string
	AvatarURL     string
}

// Provider is one social login. Google and GitHub differ only in their
// endpoints and how the profile is read, so tests can stand up a fake
// provider with httptest and the real flow runs unchanged.
type Provider struct {
	Name   string // "google", "github": used in URLs and the identities table
	Label  string // "Google", shown on buttons
	Config *oauth2.Config
	// Fetch reads the profile using a client that carries the token.
	Fetch func(ctx context.Context, client *http.Client) (Profile, error)
}

// Google signs in with Google's OpenID Connect userinfo endpoint. Reading
// userinfo over TLS with the fresh access token avoids verifying ID
// token signatures ourselves.
func Google(clientID, secret, redirectURL string) *Provider {
	return &Provider{
		Name: "google", Label: "Google",
		Config: &oauth2.Config{
			ClientID: clientID, ClientSecret: secret, RedirectURL: redirectURL,
			Scopes: []string{"openid", "email", "profile"},
			Endpoint: oauth2.Endpoint{
				AuthURL:  "https://accounts.google.com/o/oauth2/v2/auth",
				TokenURL: "https://oauth2.googleapis.com/token",
			},
		},
		Fetch: func(ctx context.Context, c *http.Client) (Profile, error) {
			return fetchGoogle(ctx, c, "https://openidconnect.googleapis.com/v1/userinfo")
		},
	}
}

// GitHub signs in with a GitHub OAuth app.
func GitHub(clientID, secret, redirectURL string) *Provider {
	return &Provider{
		Name: "github", Label: "GitHub",
		Config: &oauth2.Config{
			ClientID: clientID, ClientSecret: secret, RedirectURL: redirectURL,
			Scopes: []string{"read:user", "user:email"},
			Endpoint: oauth2.Endpoint{
				AuthURL:  "https://github.com/login/oauth/authorize",
				TokenURL: "https://github.com/login/oauth/access_token",
			},
		},
		Fetch: FetchGitHubFrom("https://api.github.com"),
	}
}

// FetchGitHubFrom reads a GitHub-shaped profile from api (the real API,
// or a fake one in tests).
func FetchGitHubFrom(api string) func(context.Context, *http.Client) (Profile, error) {
	return func(ctx context.Context, c *http.Client) (Profile, error) {
		return fetchGitHub(ctx, c, api)
	}
}

func fetchGoogle(ctx context.Context, c *http.Client, url string) (Profile, error) {
	var info struct {
		Sub           string `json:"sub"`
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
		Name          string `json:"name"`
		Picture       string `json:"picture"`
	}
	if err := getJSON(ctx, c, url, &info); err != nil {
		return Profile{}, err
	}
	return Profile{Subject: info.Sub, Email: info.Email, EmailVerified: info.EmailVerified,
		Name: info.Name, AvatarURL: info.Picture}, nil
}

// fetchGitHub reads /user, then /user/emails for the primary verified
// address: the public profile email may be blank or unverified.
func fetchGitHub(ctx context.Context, c *http.Client, api string) (Profile, error) {
	var u struct {
		ID        int64  `json:"id"`
		Login     string `json:"login"`
		Name      string `json:"name"`
		AvatarURL string `json:"avatar_url"`
	}
	if err := getJSON(ctx, c, api+"/user", &u); err != nil {
		return Profile{}, err
	}
	var emails []struct {
		Email    string `json:"email"`
		Primary  bool   `json:"primary"`
		Verified bool   `json:"verified"`
	}
	if err := getJSON(ctx, c, api+"/user/emails", &emails); err != nil {
		return Profile{}, err
	}
	p := Profile{Subject: strconv.FormatInt(u.ID, 10), Name: u.Name, AvatarURL: u.AvatarURL}
	if p.Name == "" {
		p.Name = u.Login
	}
	for _, e := range emails {
		if e.Primary && e.Verified {
			p.Email, p.EmailVerified = e.Email, true
		}
	}
	return p, nil
}

func getJSON(ctx context.Context, c *http.Client, url string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("%s: %s: %s", url, resp.Status, b)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(v)
}

// LoginOAuth resolves a provider profile to a user, linking or creating
// as needed:
//
//  1. a known identity signs in as its user;
//  2. if someone is already signed in (linking from the account page),
//     the identity is added to them;
//  3. otherwise a verified email matching an existing user links to them;
//  4. otherwise a new user is created with that verified email.
//
// Unverified emails never link or create accounts: anyone can type any
// address into a GitHub profile.
func (s *Service) LoginOAuth(ctx context.Context, provider string, p Profile, current *users.User) (*users.User, error) {
	if p.Subject == "" {
		return nil, errors.New("provider returned no account id")
	}
	var u *users.User
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		var err error
		u, err = s.resolveIdentity(ctx, tx, provider, p, current)
		if err != nil {
			return err
		}
		if p.EmailVerified {
			return s.bootstrapAdmin(ctx, tx, u.ID, p.Email)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if u.Disabled() {
		return nil, ErrDisabled
	}
	return u, nil
}

func (s *Service) resolveIdentity(ctx context.Context, tx pgx.Tx, provider string, p Profile, current *users.User) (*users.User, error) {
	ownerID, err := users.IdentityOwner(ctx, tx, provider, p.Subject)
	if err == nil {
		if current != nil && current.ID != ownerID {
			return nil, ErrIdentityTaken
		}
		return users.Get(ctx, tx, ownerID)
	}
	if !errors.Is(err, users.ErrNotFound) {
		return nil, err
	}
	u := current
	if u == nil {
		if !p.EmailVerified || p.Email == "" {
			return nil, ErrNoVerifiedEmail
		}
		u, err = users.ByVerifiedEmail(ctx, tx, p.Email)
		if errors.Is(err, users.ErrNotFound) {
			u, err = users.Create(ctx, tx, p.Email, p.Name, p.AvatarURL)
		}
		if err != nil {
			return nil, err
		}
	} else if p.EmailVerified && p.Email != "" {
		if err := s.addEmailIfFree(ctx, tx, u.ID, p.Email); err != nil {
			return nil, err
		}
	}
	if err := users.LinkIdentity(ctx, tx, u.ID, provider, p.Subject, p.Email); err != nil {
		return nil, err
	}
	if u.AvatarURL == "" && p.AvatarURL != "" {
		if _, err := tx.Exec(ctx, `UPDATE users SET avatar_url = $2 WHERE id = $1`, u.ID, p.AvatarURL); err != nil {
			return nil, err
		}
	}
	return u, nil
}

// addEmailIfFree records a linked provider's verified address on the
// current user unless another account already owns it.
func (s *Service) addEmailIfFree(ctx context.Context, tx pgx.Tx, userID, email string) error {
	owner, err := users.ByEmail(ctx, tx, email)
	if err == nil && owner.ID != userID {
		return nil
	}
	if err != nil && !errors.Is(err, users.ErrNotFound) {
		return err
	}
	return users.AddEmail(ctx, tx, userID, email, true)
}
