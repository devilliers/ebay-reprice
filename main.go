// Command ebay-reprice is an interactive TUI for reviewing your active eBay
// fixed-price listings (price, watchers, views) and adjusting their prices.
//
// Usage:
//
//	ebay-reprice login    # one-time: grant consent, store refresh token
//	ebay-reprice          # launch the TUI
package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/devilliers/ebay-reprice/internal/analytics"
	"github.com/devilliers/ebay-reprice/internal/config"
	"github.com/devilliers/ebay-reprice/internal/model"
	"github.com/devilliers/ebay-reprice/internal/oauth"
	"github.com/devilliers/ebay-reprice/internal/trading"
	"github.com/devilliers/ebay-reprice/internal/tui"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	auth := oauth.New(cfg)

	cmd := ""
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}

	switch cmd {
	case "login":
		fmt.Println("Starting eBay consent flow…")
		if err := auth.Login(context.Background(), openBrowser); err != nil {
			return err
		}
		fmt.Println("✓ Authorized. Refresh token cached at", cfg.TokenPath)
		return nil

	case "", "tui":
		if !auth.Authorized() {
			return fmt.Errorf("not authorized yet — run `ebay-reprice login` first")
		}
		ds := &dataSource{
			trading:   trading.New(cfg, auth),
			analytics: analytics.New(cfg, auth),
		}
		p := tea.NewProgram(tui.New(ds), tea.WithAltScreen())
		_, err := p.Run()
		return err

	default:
		return fmt.Errorf("unknown command %q (use: login | tui)", cmd)
	}
}

// dataSource joins Trading API listings with Analytics page views.
type dataSource struct {
	trading   *trading.Client
	analytics *analytics.Client
}

func (d *dataSource) Load(ctx context.Context) ([]model.Listing, error) {
	listings, err := d.trading.ActiveListings(ctx)
	if err != nil {
		return nil, err
	}
	// Views are best-effort: if Analytics fails we still show listings.
	if views, verr := d.analytics.ViewsByListing(ctx, 30); verr == nil {
		for i := range listings {
			listings[i].Views = views[listings[i].ItemID]
		}
	}
	return listings, nil
}

func (d *dataSource) Reprice(ctx context.Context, itemID string, price float64, currency string) error {
	if currency == "" {
		currency = "GBP"
	}
	return d.trading.RevisePrice(ctx, itemID, price, currency)
}

func openBrowser(url string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", url).Start()
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	default:
		return exec.Command("xdg-open", url).Start()
	}
}
