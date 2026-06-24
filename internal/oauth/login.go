package oauth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"time"
)

// Login runs the interactive consent flow:
//  1. prints the eBay consent URL (and tries to open it),
//  2. starts a local HTTP server to catch the redirect,
//  3. exchanges the returned code for tokens.
//
// IMPORTANT: in the eBay developer portal, set your RuName's
// "auth accepted URL" to  http://<CallbackAddr>/callback  (matching
// EBAY_CALLBACK_ADDR). eBay appends ?code=...&state=... to that URL.
func (c *Client) Login(ctx context.Context, open func(string) error) error {
	stateBytes := make([]byte, 16)
	_, _ = rand.Read(stateBytes)
	state := hex.EncodeToString(stateBytes)

	ln, err := net.Listen("tcp", c.cfg.CallbackAddr)
	if err != nil {
		return fmt.Errorf("cannot bind %s for OAuth callback: %w", c.cfg.CallbackAddr, err)
	}
	defer ln.Close()

	codeCh := make(chan string, 1)
	errCh := make(chan error, 1)
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if e := q.Get("error"); e != "" {
			errCh <- fmt.Errorf("consent denied: %s %s", e, q.Get("error_description"))
			fmt.Fprintln(w, "Authorization failed — you can close this tab.")
			return
		}
		if q.Get("state") != state {
			errCh <- fmt.Errorf("state mismatch (possible CSRF)")
			fmt.Fprintln(w, "State mismatch — close this tab and retry.")
			return
		}
		codeCh <- q.Get("code")
		fmt.Fprintln(w, "Authorized! You can close this tab and return to the terminal.")
	})}
	go srv.Serve(ln)
	defer srv.Close()

	authURL := c.AuthURL(state)
	fmt.Println("Open this URL to authorize:\n\n  " + authURL + "\n")
	if open != nil {
		_ = open(authURL)
	}

	select {
	case <-ctx.Done():
		return ctx.Err()
	case err := <-errCh:
		return err
	case code := <-codeCh:
		// eBay may URL-encode the code; normalize before exchange.
		if dec, derr := url.QueryUnescape(code); derr == nil {
			code = dec
		}
		ec, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		return c.Exchange(ec, code)
	}
}
