package analytics

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/devilliers/ebay-reprice/internal/config"
)

type fakeTokens struct{}

func (fakeTokens) AccessToken(context.Context) (string, error) { return "bearer-token", nil }

func newTestClient(t *testing.T, handler http.HandlerFunc) (*Client, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(handler)
	cfg := config.Config{
		Env:             config.Production,
		MarketplaceID:   "EBAY_GB",
		APIHostOverride: srv.URL,
	}
	return New(cfg, fakeTokens{}), srv
}

// eBay returns metric values as strings, and column order is described by header.
const trafficJSON = `{
  "header": {
    "dimensionKeys": [{"key": "LISTING"}],
    "metrics": [{"key": "LISTING_VIEWS_TOTAL"}]
  },
  "records": [
    {"dimensionValues": [{"value": "111"}], "metricValues": [{"value": "42"}]},
    {"dimensionValues": [{"value": "222"}], "metricValues": [{"value": "0"}]},
    {"dimensionValues": [{"value": "333"}], "metricValues": [{"value": "7"}]}
  ]
}`

func TestViewsByListing(t *testing.T) {
	c, srv := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer bearer-token" {
			t.Errorf("auth header = %q", r.Header.Get("Authorization"))
		}
		if r.Header.Get("X-EBAY-C-MARKETPLACE-ID") != "EBAY_GB" {
			t.Errorf("marketplace header = %q", r.Header.Get("X-EBAY-C-MARKETPLACE-ID"))
		}
		q := r.URL.Query()
		if q.Get("dimension") != "LISTING" {
			t.Errorf("dimension = %q", q.Get("dimension"))
		}
		if q.Get("metric") != "LISTING_VIEWS_TOTAL" {
			t.Errorf("metric = %q", q.Get("metric"))
		}
		if !strings.Contains(q.Get("filter"), "marketplace_ids:{EBAY_GB}") {
			t.Errorf("filter = %q", q.Get("filter"))
		}
		w.Write([]byte(trafficJSON))
	})
	defer srv.Close()

	views, err := c.ViewsByListing(context.Background(), 30)
	if err != nil {
		t.Fatal(err)
	}
	if views["111"] != 42 || views["222"] != 0 || views["333"] != 7 {
		t.Errorf("views = %v", views)
	}
}

// Even if eBay reorders dimensions/metrics, we select columns by header key.
func TestViewsColumnSelection(t *testing.T) {
	const reordered = `{
      "header": {
        "dimensionKeys": [{"key": "DAY"}, {"key": "LISTING"}],
        "metrics": [{"key": "SALES_CONVERSION_RATE"}, {"key": "LISTING_VIEWS_TOTAL"}]
      },
      "records": [
        {"dimensionValues": [{"value": "2024-01-01"}, {"value": "999"}],
         "metricValues": [{"value": "0.05"}, {"value": "13"}]}
      ]
    }`
	c, srv := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(reordered))
	})
	defer srv.Close()

	views, err := c.ViewsByListing(context.Background(), 7)
	if err != nil {
		t.Fatal(err)
	}
	if views["999"] != 13 {
		t.Errorf("expected views[999]=13 from correct column, got %v", views)
	}
}

func TestViewsHTTPError(t *testing.T) {
	c, srv := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		w.Write([]byte(`{"errors":[{"message":"insufficient scope"}]}`))
	})
	defer srv.Close()

	_, err := c.ViewsByListing(context.Background(), 30)
	if err == nil || !strings.Contains(err.Error(), "403") {
		t.Fatalf("expected 403 error, got %v", err)
	}
}
