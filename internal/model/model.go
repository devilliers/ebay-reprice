// Package model holds the shared data types used across the app.
package model

// Listing is a single active eBay fixed-price listing, enriched with
// engagement metrics (watchers from the Trading API, views from Analytics).
type Listing struct {
	ItemID   string  // eBay item ID (same value Analytics calls listing_id)
	Title    string  // listing title
	Price    float64 // current Buy It Now price
	Currency string  // ISO currency, e.g. GBP
	Quantity int     // available quantity
	Watchers int     // watch count (Trading API: WatchCount)
	Views    int     // page views over the report window (Analytics)
	SKU      string  // seller SKU if present
}
