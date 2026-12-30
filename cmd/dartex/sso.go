package main

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/pocketbase/dbx"
	"golang.org/x/oauth2"
)

const (
	ssoStartPath    = "/auth/sso/start"
	ssoCallbackPath = "/auth/sso/callback"
	ssoCookie       = "dartex_sso_state"
	ssoWindow       = 5 * time.Minute
)

type ssoAttempt struct {
	verifier, nonce, section string
	until                    time.Time
}

type ssoConfig struct {
	issuer, id, secret string
	console            *url.URL
	client             *http.Client

	mu       sync.Mutex
	attempts map[string]ssoAttempt
	oidc     *oidc.Provider
}

func loadSSOConfig() (*ssoConfig, error) {
	issuer := os.Getenv("DARTEX_SSO_ISSUER")
	origin := os.Getenv("DARTEX_SSO_CONSOLE_URL")
	id := os.Getenv("DARTEX_SSO_CLIENT_ID")
	secretFile := os.Getenv("DARTEX_SSO_CLIENT_SECRET_FILE")
	if issuer == "" && origin == "" && id == "" && secretFile == "" {
		return nil, nil
	}
	if _, err := authURL(issuer, false); err != nil {
		return nil, errors.New("DARTEX_SSO_ISSUER must be an HTTPS OpenID Connect issuer")
	}
	console, err := authURL(origin, true)
	if err != nil || console.Path != "" && console.Path != "/" {
		return nil, errors.New("DARTEX_SSO_CONSOLE_URL must be the HTTPS console origin or a loopback HTTP origin")
	}
	if id == "" || secretFile == "" {
		return nil, errors.New("configure the SSO client ID and secret file")
	}
	secret, err := os.ReadFile(secretFile)
	if err != nil || len(secret) > 8192 || strings.TrimSpace(string(secret)) == "" {
		return nil, errors.New("cannot read the SSO client secret")
	}
	console.Path, console.RawPath = "", ""
	return &ssoConfig{
		issuer: issuer, id: id, secret: strings.TrimRight(string(secret), "\r\n"), console: console,
		attempts: make(map[string]ssoAttempt),
		client: &http.Client{Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
	}, nil
}

func (cfg *ssoConfig) matches(r *http.Request) bool {
	return cfg != nil && strings.EqualFold(r.Host, cfg.console.Host)
}

// Discover lazily so that the local login works through an identity provider outage.
func (cfg *ssoConfig) provider(ctx context.Context) (*oidc.Provider, error) {
	cfg.mu.Lock()
	defer cfg.mu.Unlock()
	if cfg.oidc != nil {
		return cfg.oidc, nil
	}
	p, err := oidc.NewProvider(oidc.ClientContext(ctx, cfg.client), cfg.issuer)
	if err != nil {
		return nil, err
	}
	var metadata struct {
		Keys string `json:"jwks_uri"`
	}
	if err := p.Claims(&metadata); err != nil {
		return nil, err
	}
	for _, endpoint := range []string{p.Endpoint().AuthURL, p.Endpoint().TokenURL, metadata.Keys} {
		if _, err := authURL(endpoint, false); err != nil {
			return nil, errors.New("the issuer returned an invalid OIDC endpoint")
		}
	}
	cfg.oidc = p
	return p, nil
}

func (cfg *ssoConfig) clientConfig(provider *oidc.Provider) oauth2.Config {
	return oauth2.Config{
		ClientID: cfg.id, ClientSecret: cfg.secret, Endpoint: provider.Endpoint(),
		RedirectURL: cfg.console.String() + ssoCallbackPath, Scopes: []string{oidc.ScopeOpenID},
	}
}

func (cfg *ssoConfig) remember(state string, attempt ssoAttempt) bool {
	cfg.mu.Lock()
	defer cfg.mu.Unlock()
	for key, pending := range cfg.attempts {
		if !time.Now().Before(pending.until) {
			delete(cfg.attempts, key)
		}
	}
	if len(cfg.attempts) >= 256 {
		return false
	}
	cfg.attempts[state] = attempt
	return true
}

func (cfg *ssoConfig) consume(state string) (ssoAttempt, bool) {
	cfg.mu.Lock()
	defer cfg.mu.Unlock()
	attempt, ok := cfg.attempts[state]
	delete(cfg.attempts, state)
	return attempt, ok && time.Now().Before(attempt.until)
}

func (cfg *ssoConfig) attemptCookieName() string {
	if cfg.console.Scheme == "https" {
		return "__Host-" + ssoCookie
	}
	return ssoCookie
}

func (cfg *ssoConfig) attemptCookie(w http.ResponseWriter, state string, age int) {
	http.SetCookie(w, &http.Cookie{Name: cfg.attemptCookieName(), Value: state, Path: "/", MaxAge: age,
		HttpOnly: true, Secure: cfg.console.Scheme == "https", SameSite: http.SameSiteLaxMode})
}

func (s *Server) startSSO(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Referrer-Policy", "no-referrer")
	cfg := s.sso
	if !cfg.matches(r) {
		http.NotFound(w, r)
		return
	}
	s.Lock()
	initialized := len(s.state.Users) != 0
	s.Unlock()
	if !initialized {
		http.Error(w, "Create the first Dartex administrator locally.", http.StatusForbidden)
		return
	}
	provider, err := cfg.provider(r.Context())
	if err != nil {
		ssoFailure(w, r)
		return
	}
	if old, err := r.Cookie(cfg.attemptCookieName()); err == nil {
		cfg.consume(old.Value)
	}
	state := randomKey()
	attempt := ssoAttempt{verifier: oauth2.GenerateVerifier(), nonce: randomKey(), until: time.Now().Add(ssoWindow)}
	if section := r.URL.Query().Get("return"); strings.HasPrefix(section, "#") && len(section) <= 1024 {
		attempt.section = section[1:]
	}
	if !cfg.remember(state, attempt) {
		http.Error(w, "Too many pending sign-in attempts. Try again shortly.", http.StatusTooManyRequests)
		return
	}
	cfg.attemptCookie(w, state, int(ssoWindow.Seconds()))
	client := cfg.clientConfig(provider)
	http.Redirect(w, r, client.AuthCodeURL(state, oauth2.S256ChallengeOption(attempt.verifier), oidc.Nonce(attempt.nonce)), http.StatusSeeOther)
}

func (s *Server) finishSSO(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Referrer-Policy", "no-referrer")
	cfg := s.sso
	if !cfg.matches(r) {
		http.NotFound(w, r)
		return
	}
	cfg.attemptCookie(w, "", -1)
	state, code := r.URL.Query().Get("state"), r.URL.Query().Get("code")
	cookie, err := r.Cookie(cfg.attemptCookieName())
	if err != nil || state == "" || subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(state)) != 1 {
		ssoFailure(w, r)
		return
	}
	attempt, ok := cfg.consume(state)
	if !ok || code == "" || r.URL.Query().Has("error") {
		ssoFailure(w, r)
		return
	}
	identity, err := cfg.exchange(r.Context(), code, attempt)
	if err != nil {
		ssoFailure(w, r)
		return
	}

	s.Lock()
	defer s.Unlock()
	record, err := s.app.FindFirstRecordByFilter(accounts, "ssoissuer = {:issuer} && ssosubject = {:subject}",
		dbx.Params{"issuer": identity.Issuer, "subject": identity.Subject})
	if err != nil {
		ssoFailure(w, r)
		return
	}
	token, err := record.NewAuthToken()
	if err != nil {
		ssoFailure(w, r)
		return
	}
	s.app.Logger().Info("Console SSO sign-in", "account", record.GetString("username"))
	s.setSessionCookie(w, r, token, sessionMaxAge)
	target := url.URL{Path: "/", Fragment: attempt.section}
	http.Redirect(w, r, target.String(), http.StatusSeeOther)
}

func (cfg *ssoConfig) exchange(ctx context.Context, code string, attempt ssoAttempt) (*oidc.IDToken, error) {
	provider, err := cfg.provider(ctx)
	if err != nil {
		return nil, err
	}
	client := cfg.clientConfig(provider)
	ctx = oidc.ClientContext(ctx, cfg.client)
	token, err := client.Exchange(ctx, code, oauth2.VerifierOption(attempt.verifier))
	if err != nil {
		return nil, err
	}
	raw, ok := token.Extra("id_token").(string)
	if !ok || raw == "" || len(raw) > 32<<10 {
		return nil, errors.New("the issuer returned no valid ID token")
	}
	identity, err := provider.Verifier(&oidc.Config{ClientID: cfg.id}).Verify(ctx, raw)
	if err != nil {
		return nil, err
	}
	var claims struct {
		Party string `json:"azp"`
	}
	if identity.Nonce != attempt.nonce || !validSSOSubject(identity.Subject) || identity.Claims(&claims) != nil ||
		(claims.Party != "" || len(identity.Audience) > 1) && claims.Party != cfg.id {
		return nil, errors.New("the ID token does not match this sign-in attempt")
	}
	return identity, nil
}

func validSSOSubject(subject string) bool {
	if subject == "" || len(subject) > 255 {
		return false
	}
	for _, r := range subject {
		if r < 0x21 || r > 0x7e {
			return false
		}
	}
	return true
}

func ssoFailure(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/?sso_error=1", http.StatusSeeOther)
}
