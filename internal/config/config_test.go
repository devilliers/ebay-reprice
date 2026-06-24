package config

import (
	"strings"
	"testing"
)

func TestLoadDefaults(t *testing.T) {
	t.Setenv("EBAY_CLIENT_ID", "app-id")
	t.Setenv("EBAY_CLIENT_SECRET", "cert-id")
	t.Setenv("EBAY_RU_NAME", "runame")
	// Force defaults for the optional vars.
	t.Setenv("EBAY_ENV", "")
	t.Setenv("EBAY_MARKETPLACE_ID", "")
	t.Setenv("EBAY_SITE_ID", "")
	t.Setenv("EBAY_CALLBACK_ADDR", "")

	c, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if c.Env != Production {
		t.Errorf("Env = %q, want production", c.Env)
	}
	if c.MarketplaceID != "EBAY_GB" {
		t.Errorf("MarketplaceID = %q, want EBAY_GB", c.MarketplaceID)
	}
	if c.SiteID != "3" {
		t.Errorf("SiteID = %q, want 3", c.SiteID)
	}
	if c.CallbackAddr != "localhost:8723" {
		t.Errorf("CallbackAddr = %q, want localhost:8723", c.CallbackAddr)
	}
	if c.TokenPath == "" {
		t.Error("TokenPath should default to a path")
	}
}

func TestLoadMissingRequired(t *testing.T) {
	t.Setenv("EBAY_CLIENT_ID", "")
	t.Setenv("EBAY_CLIENT_SECRET", "")
	t.Setenv("EBAY_RU_NAME", "")

	_, err := Load()
	if err == nil {
		t.Fatal("expected error for missing required vars")
	}
	for _, want := range []string{"EBAY_CLIENT_ID", "EBAY_CLIENT_SECRET", "EBAY_RU_NAME"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q should mention %s", err, want)
		}
	}
}

func TestHosts(t *testing.T) {
	prod := Config{Env: Production}
	o, tr, api, auth := prod.Hosts()
	if o != "https://api.ebay.com" || api != "https://api.ebay.com" {
		t.Errorf("prod api host wrong: %s / %s", o, api)
	}
	if tr != "https://api.ebay.com/ws/api.dll" {
		t.Errorf("prod trading host = %s", tr)
	}
	if auth != "https://auth.ebay.com" {
		t.Errorf("prod auth host = %s", auth)
	}

	sb := Config{Env: Sandbox}
	o2, tr2, _, auth2 := sb.Hosts()
	if !strings.Contains(o2, "sandbox") || !strings.Contains(tr2, "sandbox") || !strings.Contains(auth2, "sandbox") {
		t.Errorf("sandbox hosts should contain 'sandbox': %s %s %s", o2, tr2, auth2)
	}
}

func TestHostsOverride(t *testing.T) {
	c := Config{
		Env:                 Production,
		OAuthHostOverride:   "http://oauth.test",
		TradingHostOverride: "http://trading.test",
		APIHostOverride:     "http://api.test",
		AuthHostOverride:    "http://auth.test",
	}
	o, tr, api, auth := c.Hosts()
	if o != "http://oauth.test" || tr != "http://trading.test" ||
		api != "http://api.test" || auth != "http://auth.test" {
		t.Errorf("overrides not applied: %s %s %s %s", o, tr, api, auth)
	}
}

func TestScopes(t *testing.T) {
	s := Scopes()
	joined := strings.Join(s, " ")
	if !strings.Contains(joined, "sell.inventory") {
		t.Error("scopes missing sell.inventory")
	}
	if !strings.Contains(joined, "sell.analytics.readonly") {
		t.Error("scopes missing sell.analytics.readonly")
	}
}
