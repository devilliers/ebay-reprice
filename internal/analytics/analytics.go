// Package analytics is a minimal client for eBay's Sell Analytics API.
// It fetches per-listing page views via getTrafficReport so each listing
// in the TUI can show how many views it received over a recent window.
package analytics

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/devilliers/ebay-reprice/internal/config"
)

// TokenSource provides a valid user access token on demand.
type TokenSource interface {
	AccessToken(ctx context.Context) (string, error)
}

// Client talks to the Sell Analytics API.
type Client struct {
	cfg    config.Config
	tokens TokenSource
	http   *http.Client
}

// New builds an Analytics client.
func New(cfg config.Config, tokens TokenSource) *Client {
	return &Client{cfg: cfg, tokens: tokens, http: &http.Client{Timeout: 60 * time.Second}}
}

type trafficResp struct {
	Header struct {
		DimensionKeys []struct {
			Key string `json:"key"`
		} `json:"dimensionKeys"`
		Metrics []struct {
			Key string `json:"key"`
		} `json:"metrics"`
	} `json:"header"`
	Records []struct {
		DimensionValues []struct {
			Value string `json:"value"`
		} `json:"dimensionValues"`
		MetricValues []struct {
			// eBay returns metric values as strings (e.g. "150"), even numeric ones.
			Value string `json:"value"`
		} `json:"metricValues"`
	} `json:"records"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

// ViewsByListing returns a map of listing/item ID -> total page views over the
// last `days` days. Listings with no traffic simply won't appear in the map.
func (c *Client) ViewsByListing(ctx context.Context, days int) (map[string]int, error) {
	token, err := c.tokens.AccessToken(ctx)
	if err != nil {
		return nil, err
	}
	_, _, apiHost, _ := c.cfg.Hosts()

	end := time.Now()
	start := end.AddDate(0, 0, -days)
	dateRange := fmt.Sprintf("[%s..%s]", start.Format("20060102"), end.Format("20060102"))
	filter := fmt.Sprintf("marketplace_ids:{%s},date_range:%s", c.cfg.MarketplaceID, dateRange)

	q := url.Values{
		"dimension": {"LISTING"},
		"metric":    {"LISTING_VIEWS_TOTAL"},
		"filter":    {filter},
	}
	endpoint := apiHost + "/sell/analytics/v1/traffic_report?" + q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-EBAY-C-MARKETPLACE-ID", c.cfg.MarketplaceID)
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("traffic_report HTTP %d: %s", resp.StatusCode, string(raw))
	}

	var r trafficResp
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, err
	}
	if len(r.Errors) > 0 {
		return nil, fmt.Errorf("traffic_report: %s", r.Errors[0].Message)
	}

	// Find which column holds LISTING views and which dimension is the id.
	viewsCol := indexOfMetric(r, "LISTING_VIEWS_TOTAL")
	idCol := indexOfDimension(r, "LISTING")

	out := make(map[string]int, len(r.Records))
	for _, rec := range r.Records {
		if idCol >= len(rec.DimensionValues) || viewsCol >= len(rec.MetricValues) {
			continue
		}
		id := rec.DimensionValues[idCol].Value
		if id == "" {
			continue
		}
		raw := rec.MetricValues[viewsCol].Value
		if raw == "" {
			out[id] = 0
			continue
		}
		if f, err := strconv.ParseFloat(raw, 64); err == nil {
			out[id] = int(f)
		}
	}
	return out, nil
}

func indexOfMetric(r trafficResp, key string) int {
	for i, m := range r.Header.Metrics {
		if m.Key == key {
			return i
		}
	}
	return 0
}

func indexOfDimension(r trafficResp, key string) int {
	for i, d := range r.Header.DimensionKeys {
		if d.Key == key {
			return i
		}
	}
	return 0
}
