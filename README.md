# ebay-reprice

An interactive terminal UI for reviewing your **active eBay fixed-price
listings** — current price, **watchers**, and **page views** — and adjusting
the price of any item, all from the keyboard.

Built in Go with [Bubble Tea](https://github.com/charmbracelet/bubbletea).
Targets **eBay UK** (`EBAY_GB`, site ID `3`) by default.

## How it works

A single eBay **OAuth user token** drives everything:

| Data | API | Call |
|------|-----|------|
| Active listings + price + **watchers** | Trading API (XML) | `GetMyeBaySelling` (ActiveList) |
| **Page views** per listing | Sell Analytics API (REST) | `getTrafficReport` (`LISTING_VIEWS_TOTAL`) |
| Change a price | Trading API (XML) | `ReviseFixedPriceItem` |

The Trading API authenticates with the OAuth token via the
`X-EBAY-API-IAF-TOKEN` header, so no legacy Auth'n'Auth token is needed.

## One-time eBay developer setup

You need these once your developer application is approved:

1. **Create a production keyset** in the eBay developer portal →
   gives you an **App ID** (client_id), **Cert ID** (client_secret), Dev ID.
2. **Create a RuName** (redirect URL name). Set its *auth accepted URL* to:
   ```
   http://localhost:8723/callback
   ```
   (must match `EBAY_CALLBACK_ADDR`).
3. Make sure your keyset has the OAuth scopes:
   - `sell.inventory`
   - `sell.analytics.readonly`

## Configure

Set these environment variables (e.g. via a `.env` you keep out of git, or
direnv). See `.env.example`:

```sh
export EBAY_CLIENT_ID="your-app-id"
export EBAY_CLIENT_SECRET="your-cert-id"
export EBAY_RU_NAME="your-runame"
# optional overrides (UK defaults shown):
export EBAY_ENV="production"        # or "sandbox"
export EBAY_MARKETPLACE_ID="EBAY_GB"
export EBAY_SITE_ID="3"
export EBAY_CALLBACK_ADDR="localhost:8723"
```

## Use

```sh
# one-time: grant consent in the browser, caches a refresh token
go run . login

# launch the TUI
go run .
```

In the TUI:

| Key | Action |
|-----|--------|
| `↑` / `↓` | move between listings |
| `e` / `enter` | edit the selected listing's price |
| `enter` (while editing) | save the new price to eBay |
| `esc` | cancel editing |
| `r` | refresh listings + views |
| `q` | quit |

## Tests

```sh
go test ./...            # all unit tests
go test -race -cover ./...
```

The API clients are tested against `httptest` servers (no live eBay calls,
no credentials needed). The TUI's state machine is tested with a fake data
source. The interactive browser consent flow (`oauth.Login`) is the only
part not unit-covered.

## Notes / TODO

- Auction listings can't have their price revised once bids exist; this tool
  is built for fixed-price (Buy It Now) listings.
- `WatchCount` is read from `GetMyeBaySelling`; if eBay omits it for your
  account we may need to enrich via `GetItem`/`GetSellerList` — verify against
  the live account.
- Variation (multi-SKU) listings currently show the listing-level price only.
