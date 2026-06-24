package trading

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/devilliers/ebay-reprice/internal/config"
)

type fakeTokens struct{ tok string }

func (f fakeTokens) AccessToken(context.Context) (string, error) { return f.tok, nil }

func newTestClient(t *testing.T, handler http.HandlerFunc) (*Client, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(handler)
	cfg := config.Config{
		Env:                 config.Production,
		SiteID:              "3",
		TradingHostOverride: srv.URL,
	}
	return New(cfg, fakeTokens{tok: "iaf-token"}), srv
}

const pageTemplate = `<?xml version="1.0" encoding="UTF-8"?>
<GetMyeBaySellingResponse xmlns="urn:ebay:apis:eBLBaseComponents">
  <Ack>Success</Ack>
  <ActiveList>
    <PaginationResult><TotalNumberOfPages>%d</TotalNumberOfPages></PaginationResult>
    %s
  </ActiveList>
</GetMyeBaySellingResponse>`

func item(id, title string, price float64, watch, qty int) string {
	return fmt.Sprintf(`<Item>
      <ItemID>%s</ItemID>
      <Title>%s</Title>
      <WatchCount>%d</WatchCount>
      <QuantityAvailable>%d</QuantityAvailable>
      <SellingStatus><CurrentPrice currencyID="GBP">%.2f</CurrentPrice></SellingStatus>
    </Item>`, id, title, watch, qty, price)
}

func TestActiveListingsParsing(t *testing.T) {
	c, srv := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		// Verify required headers.
		if r.Header.Get("X-EBAY-API-CALL-NAME") != "GetMyeBaySelling" {
			t.Errorf("call name = %q", r.Header.Get("X-EBAY-API-CALL-NAME"))
		}
		if r.Header.Get("X-EBAY-API-IAF-TOKEN") != "iaf-token" {
			t.Errorf("missing IAF token header")
		}
		if r.Header.Get("X-EBAY-API-SITEID") != "3" {
			t.Errorf("site id = %q", r.Header.Get("X-EBAY-API-SITEID"))
		}
		body := item("111", "Widget", 9.99, 5, 2) + item("222", "Gadget", 19.50, 0, 1)
		fmt.Fprintf(w, pageTemplate, 1, body)
	})
	defer srv.Close()

	ls, err := c.ActiveListings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(ls) != 2 {
		t.Fatalf("got %d listings, want 2", len(ls))
	}
	if ls[0].ItemID != "111" || ls[0].Title != "Widget" || ls[0].Price != 9.99 ||
		ls[0].Watchers != 5 || ls[0].Quantity != 2 || ls[0].Currency != "GBP" {
		t.Errorf("listing[0] = %+v", ls[0])
	}
	if ls[1].Watchers != 0 || ls[1].Price != 19.50 {
		t.Errorf("listing[1] = %+v", ls[1])
	}
}

func TestActiveListingsPagination(t *testing.T) {
	var pages int
	c, srv := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		pages++
		raw, _ := io.ReadAll(r.Body)
		switch {
		case strings.Contains(string(raw), "<PageNumber>1</PageNumber>"):
			fmt.Fprintf(w, pageTemplate, 2, item("1", "A", 1, 0, 1))
		case strings.Contains(string(raw), "<PageNumber>2</PageNumber>"):
			fmt.Fprintf(w, pageTemplate, 2, item("2", "B", 2, 0, 1))
		default:
			t.Errorf("unexpected page request: %s", raw)
		}
	})
	defer srv.Close()

	ls, err := c.ActiveListings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if pages != 2 {
		t.Errorf("requested %d pages, want 2", pages)
	}
	if len(ls) != 2 {
		t.Fatalf("got %d listings across pages, want 2", len(ls))
	}
}

func TestRevisePriceSuccess(t *testing.T) {
	c, srv := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-EBAY-API-CALL-NAME") != "ReviseFixedPriceItem" {
			t.Errorf("call name = %q", r.Header.Get("X-EBAY-API-CALL-NAME"))
		}
		raw, _ := io.ReadAll(r.Body)
		s := string(raw)
		if !strings.Contains(s, "<ItemID>333</ItemID>") {
			t.Errorf("missing item id in body: %s", s)
		}
		if !strings.Contains(s, `<StartPrice currencyID="GBP">12.34</StartPrice>`) {
			t.Errorf("missing/incorrect price in body: %s", s)
		}
		fmt.Fprint(w, `<?xml version="1.0"?><ReviseFixedPriceItemResponse xmlns="urn:ebay:apis:eBLBaseComponents"><Ack>Success</Ack></ReviseFixedPriceItemResponse>`)
	})
	defer srv.Close()

	if err := c.RevisePrice(context.Background(), "333", 12.34, "GBP"); err != nil {
		t.Fatal(err)
	}
}

func TestRevisePriceFailure(t *testing.T) {
	c, srv := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<?xml version="1.0"?><ReviseFixedPriceItemResponse xmlns="urn:ebay:apis:eBLBaseComponents">
		  <Ack>Failure</Ack>
		  <Errors><ShortMessage>Bad price</ShortMessage><LongMessage>Price too low</LongMessage></Errors>
		</ReviseFixedPriceItemResponse>`)
	})
	defer srv.Close()

	err := c.RevisePrice(context.Background(), "333", 0.01, "GBP")
	if err == nil || !strings.Contains(err.Error(), "Bad price") {
		t.Fatalf("expected failure error, got %v", err)
	}
}

func TestCallHTTPError(t *testing.T) {
	c, srv := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		fmt.Fprint(w, "boom")
	})
	defer srv.Close()

	_, err := c.ActiveListings(context.Background())
	if err == nil || !strings.Contains(err.Error(), "500") {
		t.Fatalf("expected HTTP 500 error, got %v", err)
	}
}
