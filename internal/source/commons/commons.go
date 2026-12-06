// Package commons fetches geotagged photos from Wikimedia Commons.
//
// Commons geosearch returns at most 500 files per bounding box and refuses
// boxes that are too big, so we split boxes recursively until each one
// returns fewer than 500 results.
package commons

import (
	"context"
	"net/http"
	"time"

	"photospots/internal/model"
)

const (
	endpoint  = "https://commons.wikimedia.org/w/api.php"
	pageLimit = 500
	// Boxes smaller than this (~30 m) are accepted even when full: they are
	// single points with hundreds of uploads (e.g. one bus stop).
	minBoxDeg = 0.0003
	// imageinfo accepts at most 50 pages per request.
	detailsBatch = 50
)

// Client imports photos from the Commons API. Use New for the defaults;
// tests point Endpoint at a fake server. Not safe for concurrent use: it
// slows itself down (Delay) when rate limited.
type Client struct {
	HTTP      *http.Client
	UserAgent string
	Delay     time.Duration // pause between requests, to be polite
	RetryBase time.Duration // unit for retry backoff
	Endpoint  string
	Log       func(format string, args ...any)

	// Optional checkpointing so an interrupted import resumes: boxes for
	// which IsDone returns true are skipped, and MarkDone is called once a
	// box (and everything inside it) has been fully imported.
	IsDone   func(model.BBox) bool
	MarkDone func(model.BBox) error
}

// New returns a client with a polite one-request-a-second pace.
func New() *Client {
	return &Client{
		HTTP:      &http.Client{Timeout: 60 * time.Second},
		UserAgent: "photospots/0.1 (hobby photo-spot finder)",
		Delay:     time.Second,
		RetryBase: time.Second,
		Endpoint:  endpoint,
	}
}

// logf logs through c.Log when it is set (VERBOSE=1), and is silent otherwise.
func (c *Client) logf(format string, args ...any) {
	if c.Log != nil {
		c.Log(format, args...)
	}
}

// Fetch walks the box and calls emit for each batch of photos found.
func (c *Client) Fetch(ctx context.Context, box model.BBox, emit func([]model.Photo) error) error {
	if c.IsDone != nil && c.IsDone(box) {
		return nil
	}
	if err := c.fetch(ctx, box, emit); err != nil {
		return err
	}
	if c.MarkDone != nil {
		return c.MarkDone(box)
	}
	return nil
}

// fetch imports one box, or its quadrants when the box is too big or too full.
func (c *Client) fetch(ctx context.Context, box model.BBox, emit func([]model.Photo) error) error {
	hits, err := c.search(ctx, box)
	c.logf("box %.4f,%.4f..%.4f,%.4f: %d files, err=%v", box.MinLon, box.MinLat, box.MaxLon, box.MaxLat, len(hits), err)
	if apiErrCode(err) == "toobig" || (err == nil && tooFull(box, hits)) {
		return c.splitFetch(ctx, box, emit)
	}
	if err != nil {
		return err
	}
	return c.emitDetails(ctx, hits, emit)
}

// tooFull reports whether geosearch probably cut the box's results off.
func tooFull(box model.BBox, hits []hit) bool {
	return len(hits) >= pageLimit && box.MaxLat-box.MinLat > minBoxDeg
}

// splitFetch fetches each quadrant of box in turn.
func (c *Client) splitFetch(ctx context.Context, box model.BBox, emit func([]model.Photo) error) error {
	for _, q := range box.Quadrants() {
		if err := c.Fetch(ctx, q, emit); err != nil {
			return err
		}
	}
	return nil
}

// emitDetails looks up the hits' metadata in batches and emits each batch as photos.
func (c *Client) emitDetails(ctx context.Context, hits []hit, emit func([]model.Photo) error) error {
	for start := 0; start < len(hits); start += detailsBatch {
		photos, err := c.details(ctx, hits[start:min(start+detailsBatch, len(hits))])
		if err != nil {
			return err
		}
		if err := emit(photos); err != nil {
			return err
		}
	}
	return nil
}
