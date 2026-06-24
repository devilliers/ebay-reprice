// Package trading is a minimal client for eBay's legacy Trading API (XML),
// covering exactly what this tool needs: listing the seller's active
// fixed-price listings (with watch counts) and revising a listing's price.
//
// Auth uses an OAuth user access token via the X-EBAY-API-IAF-TOKEN header,
// so no legacy Auth'n'Auth token is required.
package trading

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/devilliers/ebay-reprice/internal/config"
	"github.com/devilliers/ebay-reprice/internal/model"
)

const compatLevel = "1209"

// TokenSource provides a valid user access token on demand.
type TokenSource interface {
	AccessToken(ctx context.Context) (string, error)
}

// Client talks to the Trading API.
type Client struct {
	cfg    config.Config
	tokens TokenSource
	http   *http.Client
}

// New builds a Trading API client.
func New(cfg config.Config, tokens TokenSource) *Client {
	return &Client{cfg: cfg, tokens: tokens, http: &http.Client{Timeout: 60 * time.Second}}
}

func (c *Client) call(ctx context.Context, callName, body string, out any) error {
	token, err := c.tokens.AccessToken(ctx)
	if err != nil {
		return err
	}
	_, tradingHost, _, _ := c.cfg.Hosts()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tradingHost, bytes.NewBufferString(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "text/xml;charset=UTF-8")
	req.Header.Set("X-EBAY-API-CALL-NAME", callName)
	req.Header.Set("X-EBAY-API-SITEID", c.cfg.SiteID)
	req.Header.Set("X-EBAY-API-COMPATIBILITY-LEVEL", compatLevel)
	req.Header.Set("X-EBAY-API-IAF-TOKEN", token)

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s HTTP %d: %s", callName, resp.StatusCode, string(raw))
	}
	return xml.Unmarshal(raw, out)
}

// --- GetMyeBaySelling ---------------------------------------------------

type activeListResp struct {
	Ack    string `xml:"Ack"`
	Errors []struct {
		ShortMessage string `xml:"ShortMessage"`
		LongMessage  string `xml:"LongMessage"`
	} `xml:"Errors"`
	ActiveList struct {
		Pagination struct {
			TotalNumberOfPages int `xml:"TotalNumberOfPages"`
		} `xml:"PaginationResult"`
		Items []struct {
			ItemID            string `xml:"ItemID"`
			Title             string `xml:"Title"`
			SKU               string `xml:"SKU"`
			WatchCount        int    `xml:"WatchCount"`
			QuantityAvailable int    `xml:"QuantityAvailable"`
			SellingStatus     struct {
				CurrentPrice struct {
					Currency string  `xml:"currencyID,attr"`
					Value    float64 `xml:",chardata"`
				} `xml:"CurrentPrice"`
			} `xml:"SellingStatus"`
		} `xml:"Item"`
	} `xml:"ActiveList"`
}

// ActiveListings returns every active listing, following pagination.
func (c *Client) ActiveListings(ctx context.Context) ([]model.Listing, error) {
	var all []model.Listing
	page := 1
	for {
		body := fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<GetMyeBaySellingRequest xmlns="urn:ebay:apis:eBLBaseComponents">
  <ActiveList>
    <Include>true</Include>
    <Pagination>
      <EntriesPerPage>200</EntriesPerPage>
      <PageNumber>%d</PageNumber>
    </Pagination>
  </ActiveList>
  <DetailLevel>ReturnAll</DetailLevel>
</GetMyeBaySellingRequest>`, page)

		var r activeListResp
		if err := c.call(ctx, "GetMyeBaySelling", body, &r); err != nil {
			return nil, err
		}
		if r.Ack != "Success" && r.Ack != "Warning" && len(r.Errors) > 0 {
			return nil, fmt.Errorf("GetMyeBaySelling: %s — %s",
				r.Errors[0].ShortMessage, r.Errors[0].LongMessage)
		}
		for _, it := range r.ActiveList.Items {
			all = append(all, model.Listing{
				ItemID:   it.ItemID,
				Title:    it.Title,
				SKU:      it.SKU,
				Price:    it.SellingStatus.CurrentPrice.Value,
				Currency: it.SellingStatus.CurrentPrice.Currency,
				Quantity: it.QuantityAvailable,
				Watchers: it.WatchCount,
			})
		}
		if page >= r.ActiveList.Pagination.TotalNumberOfPages || len(r.ActiveList.Items) == 0 {
			break
		}
		page++
	}
	return all, nil
}

// --- ReviseFixedPriceItem ----------------------------------------------

type reviseResp struct {
	Ack    string `xml:"Ack"`
	Errors []struct {
		ShortMessage string `xml:"ShortMessage"`
		LongMessage  string `xml:"LongMessage"`
	} `xml:"Errors"`
}

// RevisePrice changes the Buy It Now price of a fixed-price listing.
func (c *Client) RevisePrice(ctx context.Context, itemID string, newPrice float64, currency string) error {
	body := fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<ReviseFixedPriceItemRequest xmlns="urn:ebay:apis:eBLBaseComponents">
  <Item>
    <ItemID>%s</ItemID>
    <StartPrice currencyID="%s">%s</StartPrice>
  </Item>
</ReviseFixedPriceItemRequest>`, itemID, currency, strconv.FormatFloat(newPrice, 'f', 2, 64))

	var r reviseResp
	if err := c.call(ctx, "ReviseFixedPriceItem", body, &r); err != nil {
		return err
	}
	if r.Ack != "Success" && r.Ack != "Warning" {
		if len(r.Errors) > 0 {
			return fmt.Errorf("revise failed: %s — %s", r.Errors[0].ShortMessage, r.Errors[0].LongMessage)
		}
		return fmt.Errorf("revise failed: ack=%s", r.Ack)
	}
	return nil
}
