// Package oauth implements eBay's user-token Authorization Code grant flow,
// caches the refresh token on disk, and transparently mints fresh access
// tokens when they expire.
//
// A single user access token is used for BOTH the Trading API (via the
// X-EBAY-API-IAF-TOKEN header) and the REST Sell APIs (via Bearer auth),
// so this is the only auth path in the app.
package oauth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/devilliers/ebay-reprice/internal/config"
)

type tokenSet struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	Expiry       time.Time `json:"expiry"`
}

// Client mints and refreshes eBay user access tokens.
type Client struct {
	cfg   config.Config
	http  *http.Client
	token tokenSet
}

// New builds an OAuth client and loads any cached token from disk.
func New(cfg config.Config) *Client {
	c := &Client{cfg: cfg, http: &http.Client{Timeout: 30 * time.Second}}
	c.load()
	return c
}

func (c *Client) load() {
	b, err := os.ReadFile(c.cfg.TokenPath)
	if err != nil {
		return
	}
	_ = json.Unmarshal(b, &c.token)
}

func (c *Client) save() error {
	if err := os.MkdirAll(filepath.Dir(c.cfg.TokenPath), 0o700); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(c.token, "", "  ")
	return os.WriteFile(c.cfg.TokenPath, b, 0o600)
}

func (c *Client) basicAuth() string {
	raw := c.cfg.ClientID + ":" + c.cfg.ClientSecret
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(raw))
}

// Authorized reports whether we hold a refresh token (i.e. consent was granted).
func (c *Client) Authorized() bool { return c.token.RefreshToken != "" }

// AccessToken returns a valid access token, refreshing it if needed.
func (c *Client) AccessToken(ctx context.Context) (string, error) {
	if c.token.RefreshToken == "" {
		return "", fmt.Errorf("not authorized: run `ebay-reprice login` first")
	}
	if c.token.AccessToken != "" && time.Now().Before(c.token.Expiry.Add(-60*time.Second)) {
		return c.token.AccessToken, nil
	}
	if err := c.refresh(ctx); err != nil {
		return "", err
	}
	return c.token.AccessToken, nil
}

func (c *Client) refresh(ctx context.Context) error {
	oauthHost, _, _, _ := c.cfg.Hosts()
	form := url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {c.token.RefreshToken},
		"scope":         {strings.Join(config.Scopes(), " ")},
	}
	return c.tokenRequest(ctx, oauthHost, form)
}

// AuthURL builds the consent URL the user opens in their browser.
func (c *Client) AuthURL(state string) string {
	_, _, _, authHost := c.cfg.Hosts()
	q := url.Values{
		"client_id":     {c.cfg.ClientID},
		"redirect_uri":  {c.cfg.RuName}, // eBay uses the RuName as redirect_uri
		"response_type": {"code"},
		"scope":         {strings.Join(config.Scopes(), " ")},
		"state":         {state},
	}
	return authHost + "/oauth2/authorize?" + q.Encode()
}

// Exchange swaps an authorization code for a token set and persists it.
func (c *Client) Exchange(ctx context.Context, code string) error {
	oauthHost, _, _, _ := c.cfg.Hosts()
	form := url.Values{
		"grant_type":   {"authorization_code"},
		"code":         {code},
		"redirect_uri": {c.cfg.RuName},
	}
	return c.tokenRequest(ctx, oauthHost, form)
}

func (c *Client) tokenRequest(ctx context.Context, host string, form url.Values) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		host+"/identity/v1/oauth2/token", strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", c.basicAuth())

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	var out struct {
		AccessToken      string `json:"access_token"`
		RefreshToken     string `json:"refresh_token"`
		ExpiresIn        int    `json:"expires_in"`
		Error            string `json:"error"`
		ErrorDescription string `json:"error_description"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK || out.Error != "" {
		return fmt.Errorf("oauth token request failed (%d): %s %s",
			resp.StatusCode, out.Error, out.ErrorDescription)
	}

	c.token.AccessToken = out.AccessToken
	c.token.Expiry = time.Now().Add(time.Duration(out.ExpiresIn) * time.Second)
	if out.RefreshToken != "" { // refresh grant doesn't always return a new one
		c.token.RefreshToken = out.RefreshToken
	}
	return c.save()
}
