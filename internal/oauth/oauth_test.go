package oauth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/devilliers/ebay-reprice/internal/config"
)

func testCfg(t *testing.T) config.Config {
	t.Helper()
	return config.Config{
		Env:          config.Production,
		ClientID:     "app-id",
		ClientSecret: "cert-id",
		RuName:       "the-runame",
		CallbackAddr: "localhost:0",
		TokenPath:    filepath.Join(t.TempDir(), "token.json"),
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	cfg := testCfg(t)
	c := New(cfg)
	c.token = tokenSet{
		AccessToken:  "acc",
		RefreshToken: "ref",
		Expiry:       time.Now().Add(time.Hour).Round(time.Second),
	}
	if err := c.save(); err != nil {
		t.Fatalf("save: %v", err)
	}

	c2 := New(cfg) // New() loads from disk
	if c2.token.AccessToken != "acc" || c2.token.RefreshToken != "ref" {
		t.Errorf("loaded token = %+v", c2.token)
	}
	if !c2.Authorized() {
		t.Error("Authorized() should be true after loading a refresh token")
	}
}

func TestAccessTokenNotAuthorized(t *testing.T) {
	c := New(testCfg(t))
	if _, err := c.AccessToken(context.Background()); err == nil {
		t.Fatal("expected error when no refresh token present")
	}
}

func TestAccessTokenUsesCachedToken(t *testing.T) {
	c := New(testCfg(t))
	c.token = tokenSet{
		AccessToken:  "still-valid",
		RefreshToken: "ref",
		Expiry:       time.Now().Add(30 * time.Minute),
	}
	tok, err := c.AccessToken(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if tok != "still-valid" {
		t.Errorf("got %q, want cached token", tok)
	}
}

func TestAccessTokenRefreshesWhenExpired(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/identity/v1/oauth2/token" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); !strings.HasPrefix(got, "Basic ") {
			t.Errorf("missing basic auth header: %q", got)
		}
		_ = r.ParseForm()
		if r.Form.Get("grant_type") != "refresh_token" {
			t.Errorf("grant_type = %q", r.Form.Get("grant_type"))
		}
		if r.Form.Get("refresh_token") != "ref" {
			t.Errorf("refresh_token = %q", r.Form.Get("refresh_token"))
		}
		json.NewEncoder(w).Encode(map[string]any{
			"access_token": "fresh-token",
			"expires_in":   7200,
		})
	}))
	defer srv.Close()

	cfg := testCfg(t)
	cfg.OAuthHostOverride = srv.URL
	c := New(cfg)
	c.token = tokenSet{
		RefreshToken: "ref",
		AccessToken:  "old",
		Expiry:       time.Now().Add(-time.Minute), // expired
	}

	tok, err := c.AccessToken(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if tok != "fresh-token" {
		t.Errorf("got %q, want fresh-token", tok)
	}
	// Refresh token should be preserved across a refresh that omits it.
	if c.token.RefreshToken != "ref" {
		t.Errorf("refresh token lost: %q", c.token.RefreshToken)
	}
}

func TestExchangePersistsTokens(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.Form.Get("grant_type") != "authorization_code" {
			t.Errorf("grant_type = %q", r.Form.Get("grant_type"))
		}
		if r.Form.Get("code") != "the-code" {
			t.Errorf("code = %q", r.Form.Get("code"))
		}
		if r.Form.Get("redirect_uri") != "the-runame" {
			t.Errorf("redirect_uri = %q", r.Form.Get("redirect_uri"))
		}
		json.NewEncoder(w).Encode(map[string]any{
			"access_token":  "acc",
			"refresh_token": "ref",
			"expires_in":    7200,
		})
	}))
	defer srv.Close()

	cfg := testCfg(t)
	cfg.OAuthHostOverride = srv.URL
	c := New(cfg)
	if err := c.Exchange(context.Background(), "the-code"); err != nil {
		t.Fatal(err)
	}
	if !c.Authorized() {
		t.Error("should be authorized after exchange")
	}

	// Tokens must be persisted to disk.
	c2 := New(cfg)
	if c2.token.AccessToken != "acc" || c2.token.RefreshToken != "ref" {
		t.Errorf("tokens not persisted: %+v", c2.token)
	}
}

func TestExchangeErrorResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]any{
			"error":             "invalid_grant",
			"error_description": "bad code",
		})
	}))
	defer srv.Close()

	cfg := testCfg(t)
	cfg.OAuthHostOverride = srv.URL
	c := New(cfg)
	err := c.Exchange(context.Background(), "x")
	if err == nil || !strings.Contains(err.Error(), "invalid_grant") {
		t.Fatalf("expected invalid_grant error, got %v", err)
	}
}

func TestAuthURL(t *testing.T) {
	c := New(testCfg(t))
	raw := c.AuthURL("state123")
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if u.Host != "auth.ebay.com" {
		t.Errorf("host = %s, want auth.ebay.com", u.Host)
	}
	q := u.Query()
	if q.Get("client_id") != "app-id" {
		t.Errorf("client_id = %q", q.Get("client_id"))
	}
	if q.Get("redirect_uri") != "the-runame" {
		t.Errorf("redirect_uri = %q", q.Get("redirect_uri"))
	}
	if q.Get("response_type") != "code" {
		t.Errorf("response_type = %q", q.Get("response_type"))
	}
	if q.Get("state") != "state123" {
		t.Errorf("state = %q", q.Get("state"))
	}
	if !strings.Contains(q.Get("scope"), "sell.analytics.readonly") {
		t.Errorf("scope missing analytics: %q", q.Get("scope"))
	}
}
