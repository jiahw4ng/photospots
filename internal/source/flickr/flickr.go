// Package flickr fetches geotagged photos via flickr.photos.search.
//
// Two API quirks drive the design:
//   - A geo search with no date filter only returns the last 12 hours, so we
//     always search by upload-date window.
//   - A single query returns at most ~4000 distinct results however many
//     pages you request, so when a (box, window) has more than that we split
//     the time window, and once the window is short, the box.
package flickr

import (
	"context"
	"net/http"
	"time"

	"photospots/internal/model"
)

const (
	endpoint   = "https://api.flickr.com/services/rest/"
	perPage    = 250
	maxResults = 4000
	minWindow  = 7 * 24 * time.Hour
	minBoxLat  = 0.001 // degrees; boxes this small aren't split further
)

// Client searches Flickr with one API key. Use New for the defaults.
type Client struct {
	APIKey string
	HTTP   *http.Client
	// Flickr allows 3600 calls/hour per key; 1.1 s keeps us safely under.
	Delay time.Duration
}

// New returns a client that stays under Flickr's rate limit.
func New(apiKey string) *Client {
	return &Client{APIKey: apiKey, HTTP: &http.Client{Timeout: 60 * time.Second}, Delay: 1100 * time.Millisecond}
}

// Fetch returns photos in box uploaded within [from, to).
func (c *Client) Fetch(ctx context.Context, box model.BBox, from, to time.Time, emit func([]model.Photo) error) error {
	first, err := c.search(ctx, box, from, to, 1)
	if err != nil {
		return err
	}
	if first.Total > maxResults && canSplit(box, from, to) {
		return c.fetchSplit(ctx, box, from, to, emit)
	}
	// A tiny box and short window can still hold more than maxResults:
	// take what the API returns.
	return c.emitPages(ctx, box, from, to, first, emit)
}

// canSplit reports whether the query can be made smaller: the window is
// still longer than minWindow, or the box is wider than minBoxLat.
func canSplit(box model.BBox, from, to time.Time) bool {
	return to.Sub(from) > minWindow || box.MaxLat-box.MinLat > minBoxLat
}

// fetchSplit fetches a query that has too many results in smaller parts:
// halves of the time window while it is long, otherwise quadrants of the box.
func (c *Client) fetchSplit(ctx context.Context, box model.BBox, from, to time.Time, emit func([]model.Photo) error) error {
	if to.Sub(from) > minWindow {
		mid := from.Add(to.Sub(from) / 2)
		if err := c.Fetch(ctx, box, from, mid, emit); err != nil {
			return err
		}
		return c.Fetch(ctx, box, mid, to, emit)
	}
	for _, q := range box.Quadrants() {
		if err := c.Fetch(ctx, q, from, to, emit); err != nil {
			return err
		}
	}
	return nil
}

// emitPages emits the first page and fetches the rest, up to maxResults.
func (c *Client) emitPages(ctx context.Context, box model.BBox, from, to time.Time, first *result, emit func([]model.Photo) error) error {
	if err := emit(first.Photos); err != nil {
		return err
	}
	for page := 2; page <= first.Pages && page*perPage <= maxResults; page++ {
		res, err := c.search(ctx, box, from, to, page)
		if err != nil {
			return err
		}
		if err := emit(res.Photos); err != nil {
			return err
		}
	}
	return nil
}
