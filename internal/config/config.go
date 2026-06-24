// Package config loads runtime configuration from the environment.
//
// Credentials are NEVER hard-coded. Populate them via environment variables
// (or a .env file you keep out of version control) once your eBay developer
// keyset and RuName have been approved.
package config

import (
	"fmt"
	"os"
	"path/filepath"
)

// Environment selects between eBay production and sandbox hosts.
type Environment string

const (
	Production Environment = "production"
	Sandbox    Environment = "sandbox"
)

// Config is the fully resolved runtime configuration.
type Config struct {
	Env          Environment
	ClientID     string // eBay App ID (OAuth client_id)
	ClientSecret string // eBay Cert ID (OAuth client_secret)
	RuName       string // eBay redirect URL name (used as the OAuth redirect_uri)
	// CallbackAddr is the local address the tool listens on to capture the
	// OAuth authorization code redirect, e.g. "localhost:8723".
	CallbackAddr string

	// Marketplace / site. Defaults are set for eBay UK.
	MarketplaceID string // REST marketplace id, e.g. EBAY_GB
	SiteID        string // Trading API site id, e.g. "3" for the UK

	// TokenPath is where the refresh/access tokens are cached on disk.
	TokenPath string

	// Host overrides (used by tests / advanced setups). When non-empty they
	// replace the host derived from Env.
	OAuthHostOverride   string
	TradingHostOverride string
	APIHostOverride     string
	AuthHostOverride    string
}

// Hosts returns the API hosts for the configured environment.
func (c Config) Hosts() (oauthHost, tradingHost, apiHost, authHost string) {
	if c.Env == Sandbox {
		oauthHost = "https://api.sandbox.ebay.com"
		tradingHost = "https://api.sandbox.ebay.com/ws/api.dll"
		apiHost = "https://api.sandbox.ebay.com"
		authHost = "https://auth.sandbox.ebay.com"
	} else {
		oauthHost = "https://api.ebay.com"
		tradingHost = "https://api.ebay.com/ws/api.dll"
		apiHost = "https://api.ebay.com"
		authHost = "https://auth.ebay.com"
	}
	if c.OAuthHostOverride != "" {
		oauthHost = c.OAuthHostOverride
	}
	if c.TradingHostOverride != "" {
		tradingHost = c.TradingHostOverride
	}
	if c.APIHostOverride != "" {
		apiHost = c.APIHostOverride
	}
	if c.AuthHostOverride != "" {
		authHost = c.AuthHostOverride
	}
	return
}

// Scopes are the OAuth scopes this tool requests.
func Scopes() []string {
	return []string{
		"https://api.ebay.com/oauth/api_scope/sell.inventory",
		"https://api.ebay.com/oauth/api_scope/sell.analytics.readonly",
	}
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// Load reads configuration from the environment, applying eBay-UK defaults.
func Load() (Config, error) {
	home, _ := os.UserHomeDir()
	defaultToken := filepath.Join(home, ".config", "ebay-reprice", "token.json")

	c := Config{
		Env:           Environment(env("EBAY_ENV", string(Production))),
		ClientID:      os.Getenv("EBAY_CLIENT_ID"),
		ClientSecret:  os.Getenv("EBAY_CLIENT_SECRET"),
		RuName:        os.Getenv("EBAY_RU_NAME"),
		CallbackAddr:  env("EBAY_CALLBACK_ADDR", "localhost:8723"),
		MarketplaceID: env("EBAY_MARKETPLACE_ID", "EBAY_GB"),
		SiteID:        env("EBAY_SITE_ID", "3"),
		TokenPath:     env("EBAY_TOKEN_PATH", defaultToken),
	}

	var missing []string
	if c.ClientID == "" {
		missing = append(missing, "EBAY_CLIENT_ID")
	}
	if c.ClientSecret == "" {
		missing = append(missing, "EBAY_CLIENT_SECRET")
	}
	if c.RuName == "" {
		missing = append(missing, "EBAY_RU_NAME")
	}
	if len(missing) > 0 {
		return c, fmt.Errorf("missing required env vars: %v (see README)", missing)
	}
	return c, nil
}
