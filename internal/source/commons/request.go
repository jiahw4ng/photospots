package commons

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// apiError is an error the API reported in its response body.
type apiError struct{ Code, Info string }

// Error implements error.
func (e *apiError) Error() string { return "commons: " + e.Code + ": " + e.Info }

// apiErrCode returns the API's error code if err is an apiError, else "".
func apiErrCode(err error) string {
	var e *apiError
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// Temporary server-side conditions worth waiting out.
var retryable = map[string]bool{
	"maxlag":                          true,
	"cirrussearch-too-busy-error":     true,
	"ratelimited":                     true,
	"readonly":                        true,
	"internal_api_error_DBQueryError": true,
}

const maxAttempts = 10

// get calls the API and decodes the response into out, waiting out network
// errors, rate limits and temporary API conditions.
func (c *Client) get(ctx context.Context, params url.Values, out any) error {
	params.Set("format", "json")
	params.Set("formatversion", "2")
	params.Set("maxlag", "5")
	var lastErr error
	var wait time.Duration
	for n := 1; n <= maxAttempts; n++ {
		if err := sleep(ctx, c.Delay+wait); err != nil {
			return err
		}
		a := c.attempt(ctx, params, out, n)
		if !a.retry {
			return a.err
		}
		lastErr, wait = a.err, a.wait
	}
	return lastErr
}

// outcome is what one request achieved: a final result (err, nil on
// success), or a failure to retry after wait.
type outcome struct {
	err   error
	retry bool
	wait  time.Duration
}

// attempt makes request number n.
func (c *Client) attempt(ctx context.Context, params url.Values, out any, n int) outcome {
	backoff := time.Duration(n) * 2 * c.RetryBase
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Endpoint+"?"+params.Encode(), nil)
	if err != nil {
		return outcome{err: err}
	}
	req.Header.Set("User-Agent", c.UserAgent)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		c.logf("request failed (attempt %d): %v", n, err)
		return outcome{err: err, retry: true, wait: backoff}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		c.logf("HTTP %d (attempt %d), retry-after=%q", resp.StatusCode, n, resp.Header.Get("Retry-After"))
	}
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable {
		return c.slowDown(resp, backoff)
	}
	return c.decode(resp, out, n, backoff)
}

// slowDown honours Retry-After, and slows down for the rest of the run.
func (c *Client) slowDown(resp *http.Response, backoff time.Duration) outcome {
	wait := backoff
	if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && s > 0 {
		wait = time.Duration(s)*time.Second + time.Second
	}
	c.Delay = min(c.Delay*2, 5*time.Second)
	return outcome{err: fmt.Errorf("commons: HTTP %d (rate limited)", resp.StatusCode), retry: true, wait: wait}
}

// decode reads a response that wasn't rate limited: bad or unreadable
// responses and busy-API errors are retried, other API errors are final.
func (c *Client) decode(resp *http.Response, out any, n int, backoff time.Duration) outcome {
	raw, err := readJSON(resp.Body)
	if resp.StatusCode != http.StatusOK || err != nil {
		if err != nil {
			return outcome{err: fmt.Errorf("commons: HTTP %d: %w", resp.StatusCode, err), retry: true, wait: backoff}
		}
		return outcome{err: fmt.Errorf("commons: HTTP %d", resp.StatusCode), retry: true, wait: backoff}
	}
	if apiErr := envelopeError(raw); apiErr != nil {
		if retryable[apiErr.Code] {
			c.logf("API busy (%s), attempt %d; retrying", apiErr.Code, n)
			return outcome{err: apiErr, retry: true, wait: time.Duration(n) * 5 * c.RetryBase}
		}
		return outcome{err: apiErr}
	}
	return outcome{err: json.Unmarshal(raw, out)}
}

// readJSON reads one JSON value, leaving it undecoded.
func readJSON(r io.Reader) (json.RawMessage, error) {
	var raw json.RawMessage
	err := json.NewDecoder(r).Decode(&raw)
	return raw, err
}

// envelopeError returns the API's {"error": ...}, if the response is one.
func envelopeError(raw json.RawMessage) *apiError {
	var env struct {
		Error *apiError `json:"error"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil
	}
	return env.Error
}

// sleep waits for d, or returns early with ctx's error when ctx is cancelled.
func sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
