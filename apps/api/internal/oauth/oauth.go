// Package oauth wires up Google / GitHub / LinkedIn providers behind a
// single Provider interface so the handler doesn't care which one is in play.
package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/github"
	"golang.org/x/oauth2/google"
)

type Profile struct {
	Sub       string
	Email     string
	Name      string
	AvatarURL string
}

type Provider interface {
	Name() string
	Config() *oauth2.Config
	FetchProfile(ctx context.Context, token *oauth2.Token) (*Profile, error)
}

// ─── Google ───────────────────────────────────────────────────────────

type googleProvider struct{ cfg *oauth2.Config }

func NewGoogle(clientID, clientSecret, redirect string) Provider {
	return &googleProvider{cfg: &oauth2.Config{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		RedirectURL:  redirect,
		Endpoint:     google.Endpoint,
		Scopes:       []string{"openid", "email", "profile"},
	}}
}

func (g *googleProvider) Name() string           { return "google" }
func (g *googleProvider) Config() *oauth2.Config { return g.cfg }

func (g *googleProvider) FetchProfile(ctx context.Context, t *oauth2.Token) (*Profile, error) {
	client := g.cfg.Client(ctx, t)
	resp, err := client.Get("https://openidconnect.googleapis.com/v1/userinfo")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, errFromResp(resp)
	}
	var p struct {
		Sub     string `json:"sub"`
		Email   string `json:"email"`
		Name    string `json:"name"`
		Picture string `json:"picture"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&p); err != nil {
		return nil, err
	}
	return &Profile{Sub: p.Sub, Email: p.Email, Name: p.Name, AvatarURL: p.Picture}, nil
}

// ─── GitHub ───────────────────────────────────────────────────────────

type githubProvider struct{ cfg *oauth2.Config }

func NewGitHub(clientID, clientSecret, redirect string) Provider {
	return &githubProvider{cfg: &oauth2.Config{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		RedirectURL:  redirect,
		Endpoint:     github.Endpoint,
		Scopes:       []string{"read:user", "user:email"},
	}}
}

func (g *githubProvider) Name() string           { return "github" }
func (g *githubProvider) Config() *oauth2.Config { return g.cfg }

func (g *githubProvider) FetchProfile(ctx context.Context, t *oauth2.Token) (*Profile, error) {
	client := g.cfg.Client(ctx, t)

	uResp, err := client.Get("https://api.github.com/user")
	if err != nil {
		return nil, err
	}
	defer uResp.Body.Close()
	if uResp.StatusCode != 200 {
		return nil, errFromResp(uResp)
	}
	var u struct {
		ID        int64  `json:"id"`
		Login     string `json:"login"`
		Email     string `json:"email"`
		Name      string `json:"name"`
		AvatarURL string `json:"avatar_url"`
	}
	if err := json.NewDecoder(uResp.Body).Decode(&u); err != nil {
		return nil, err
	}

	// GitHub may not return the email on /user if the user has it private; fall back.
	if u.Email == "" {
		eResp, err := client.Get("https://api.github.com/user/emails")
		if err == nil {
			defer eResp.Body.Close()
			var emails []struct {
				Email    string `json:"email"`
				Primary  bool   `json:"primary"`
				Verified bool   `json:"verified"`
			}
			if json.NewDecoder(eResp.Body).Decode(&emails) == nil {
				for _, e := range emails {
					if e.Primary && e.Verified {
						u.Email = e.Email
						break
					}
				}
			}
		}
	}

	name := u.Name
	if name == "" {
		name = u.Login
	}
	if u.Email == "" {
		return nil, errors.New("github: no verified email available")
	}
	return &Profile{
		Sub:       fmt.Sprintf("%d", u.ID),
		Email:     u.Email,
		Name:      name,
		AvatarURL: u.AvatarURL,
	}, nil
}

// ─── LinkedIn (skeleton, extensible) ──────────────────────────────────

type linkedinProvider struct{ cfg *oauth2.Config }

func NewLinkedIn(clientID, clientSecret, redirect string) Provider {
	return &linkedinProvider{cfg: &oauth2.Config{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		RedirectURL:  redirect,
		Endpoint: oauth2.Endpoint{
			AuthURL:  "https://www.linkedin.com/oauth/v2/authorization",
			TokenURL: "https://www.linkedin.com/oauth/v2/accessToken",
		},
		Scopes: []string{"openid", "profile", "email"},
	}}
}

func (l *linkedinProvider) Name() string           { return "linkedin" }
func (l *linkedinProvider) Config() *oauth2.Config { return l.cfg }

func (l *linkedinProvider) FetchProfile(ctx context.Context, t *oauth2.Token) (*Profile, error) {
	client := l.cfg.Client(ctx, t)
	resp, err := client.Get("https://api.linkedin.com/v2/userinfo")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, errFromResp(resp)
	}
	var p struct {
		Sub     string `json:"sub"`
		Email   string `json:"email"`
		Name    string `json:"name"`
		Picture string `json:"picture"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&p); err != nil {
		return nil, err
	}
	return &Profile{Sub: p.Sub, Email: p.Email, Name: p.Name, AvatarURL: p.Picture}, nil
}

// ─── Registry ─────────────────────────────────────────────────────────

type Registry struct{ m map[string]Provider }

func NewRegistry(ps ...Provider) *Registry {
	r := &Registry{m: map[string]Provider{}}
	for _, p := range ps {
		r.m[p.Name()] = p
	}
	return r
}

func (r *Registry) Get(name string) (Provider, bool) { p, ok := r.m[name]; return p, ok }

func errFromResp(r *http.Response) error {
	b, _ := io.ReadAll(r.Body)
	return fmt.Errorf("oauth provider %d: %s", r.StatusCode, string(b))
}
