package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/oauthex"
	"github.com/pocketbase/dbx"
)

const (
	mcpPath         = "/mcp"
	mcpMetadataPath = "/.well-known/oauth-protected-resource/mcp"
	scopeWiki       = "wiki.read"
	scopeCollectors = "collection.read"
	scopeRun        = "collection.run"
)

type mcpConfig struct {
	resource                                *url.URL
	issuer, introspection, clientID, secret string
	client                                  *http.Client
}

func loadMCPConfig() (*mcpConfig, error) {
	resource, issuer := os.Getenv("DARTEX_MCP_URL"), os.Getenv("DARTEX_MCP_ISSUER")
	introspection, clientID := os.Getenv("DARTEX_MCP_INTROSPECTION_URL"), os.Getenv("DARTEX_MCP_CLIENT_ID")
	secretFile := os.Getenv("DARTEX_MCP_CLIENT_SECRET_FILE")
	if resource == "" && issuer == "" && introspection == "" && clientID == "" && secretFile == "" {
		return nil, nil
	}
	target, err := authURL(resource, true)
	if err != nil || target.Path != mcpPath || target.EscapedPath() != mcpPath {
		return nil, errors.New("DARTEX_MCP_URL must be an HTTPS /mcp endpoint or a loopback HTTP /mcp endpoint")
	}
	if _, err := authURL(issuer, false); err != nil {
		return nil, errors.New("DARTEX_MCP_ISSUER must be the HTTPS OAuth issuer")
	}
	if _, err := authURL(introspection, false); err != nil {
		return nil, errors.New("DARTEX_MCP_INTROSPECTION_URL must be an HTTPS endpoint")
	}
	if clientID == "" || secretFile == "" {
		return nil, errors.New("configure the MCP introspection client ID and secret file")
	}
	secret, err := os.ReadFile(secretFile)
	if err != nil || len(secret) > 8192 || strings.TrimSpace(string(secret)) == "" {
		return nil, errors.New("cannot read the MCP introspection client secret")
	}
	return &mcpConfig{
		resource: target, issuer: issuer, introspection: introspection, clientID: clientID,
		secret: strings.TrimRight(string(secret), "\r\n"),
		client: &http.Client{Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
	}, nil
}

func authURL(raw string, allowLoopback bool) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	loopback := slices.Contains([]string{"localhost", "127.0.0.1", "::1"}, u.Hostname())
	if u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" ||
		(u.Scheme != "https" && !(allowLoopback && loopback && u.Scheme == "http")) {
		return nil, errors.New("invalid authentication URL")
	}
	return u, nil
}

func (cfg *mcpConfig) verifyToken(ctx context.Context, s *Server, token string) (*auth.TokenInfo, error) {
	if len(token) > 8192 {
		return nil, auth.ErrInvalidToken
	}
	form := url.Values{"token": {token}, "token_type_hint": {"access_token"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.introspection, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, auth.ErrInvalidToken
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.SetBasicAuth(url.QueryEscape(cfg.clientID), url.QueryEscape(cfg.secret))
	res, err := cfg.client.Do(req)
	if err != nil {
		return nil, auth.ErrInvalidToken
	}
	defer res.Body.Close()
	var result struct {
		Active   bool
		Issuer   string          `json:"iss"`
		Subject  string          `json:"sub"`
		Audience json.RawMessage `json:"aud"`
		Expiry   int64           `json:"exp"`
		Scope    string          `json:"scope"`
		Type     string          `json:"token_type"`
	}
	if res.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(res.Body, 32<<10)).Decode(&result) != nil {
		return nil, auth.ErrInvalidToken
	}
	expiration := time.Unix(result.Expiry, 0)
	if !result.Active || result.Issuer != cfg.issuer || result.Subject == "" || !strings.EqualFold(result.Type, "Bearer") ||
		!time.Now().Before(expiration) || !validMCPAudience(result.Audience, cfg.resource.String()) {
		return nil, auth.ErrInvalidToken
	}
	record, err := s.app.FindFirstRecordByFilter(accounts, "mcpissuer = {:issuer} && mcpsubject = {:subject}",
		dbx.Params{"issuer": cfg.issuer, "subject": result.Subject})
	if err != nil {
		return nil, auth.ErrInvalidToken
	}
	return &auth.TokenInfo{UserID: record.Id, Scopes: strings.Fields(result.Scope), Expiration: expiration,
		Extra: map[string]any{"subject": result.Subject}}, nil
}

func validMCPAudience(raw json.RawMessage, expected string) bool {
	var audiences []string
	if json.Unmarshal(raw, &audiences) == nil {
		return slices.Contains(audiences, expected)
	}
	var audience string
	return json.Unmarshal(raw, &audience) == nil && audience == expected
}

func (cfg *mcpConfig) metadata() http.Handler {
	return auth.ProtectedResourceMetadataHandler(&oauthex.ProtectedResourceMetadata{
		Resource: cfg.resource.String(), AuthorizationServers: []string{cfg.issuer},
		ScopesSupported: []string{scopeWiki, scopeCollectors, scopeRun},
		ResourceName:    "Dartex", BearerMethodsSupported: []string{"header"},
	})
}
