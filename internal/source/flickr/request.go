package flickr

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"photospots/internal/model"
)

// One page of search results, converted.
type result struct {
	Total, Pages int
	Photos       []model.Photo
}

// search fetches one page of photos in box uploaded within [from, to).
func (c *Client) search(ctx context.Context, box model.BBox, from, to time.Time, page int) (*result, error) {
	var res searchResponse
	if err := c.getWithRetry(ctx, c.searchParams(box, from, to, page), &res); err != nil {
		return nil, err
	}
	if res.Stat != "ok" {
		return nil, fmt.Errorf("flickr: error %d: %s", res.Code, res.Message)
	}
	return res.result(), nil
}

// searchParams builds a flickr.photos.search query for one page, asking only
// for street-level geotagged photos and the extras toPhoto needs.
func (c *Client) searchParams(box model.BBox, from, to time.Time, page int) url.Values {
	p := url.Values{}
	p.Set("method", "flickr.photos.search")
	p.Set("api_key", c.APIKey)
	p.Set("format", "json")
	p.Set("nojsoncallback", "1")
	p.Set("bbox", fmt.Sprintf("%f,%f,%f,%f", box.MinLon, box.MinLat, box.MaxLon, box.MaxLat))
	p.Set("has_geo", "1")
	p.Set("accuracy", "15") // street level or better; drops city-level geotags
	p.Set("content_type", "1")
	p.Set("media", "photos")
	p.Set("min_upload_date", strconv.FormatInt(from.Unix(), 10))
	p.Set("max_upload_date", strconv.FormatInt(to.Unix(), 10))
	p.Set("extras", "geo,date_taken,owner_name,views,url_m,license,tags")
	p.Set("sort", "date-posted-asc")
	p.Set("per_page", strconv.Itoa(perPage))
	p.Set("page", strconv.Itoa(page))
	return p
}

const maxAttempts = 4

// getWithRetry calls the API, retrying network errors, rate limits and
// server errors with growing pauses.
func (c *Client) getWithRetry(ctx context.Context, params url.Values, out any) error {
	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		c.pause(attempt)
		retry, err := c.get(ctx, params, out)
		if !retry {
			return err
		}
		lastErr = err
	}
	return lastErr
}

// pause waits before each call: the polite Delay, plus backoff on retries.
func (c *Client) pause(attempt int) {
	if attempt > 0 {
		time.Sleep(time.Duration(attempt*attempt) * 3 * time.Second)
	}
	time.Sleep(c.Delay)
}

// get makes one call and decodes the response into out. retry reports
// whether a failure is worth another attempt.
func (c *Client) get(ctx context.Context, params url.Values, out any) (retry bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"?"+params.Encode(), nil)
	if err != nil {
		return false, err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return true, err
	}
	defer resp.Body.Close()
	err = json.NewDecoder(resp.Body).Decode(out)
	if resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests || err != nil {
		if err != nil {
			return true, fmt.Errorf("flickr: HTTP %d: %w", resp.StatusCode, err)
		}
		return true, fmt.Errorf("flickr: HTTP %d", resp.StatusCode)
	}
	return false, nil
}

// searchResponse is the JSON flickr.photos.search returns.
type searchResponse struct {
	Stat    string `json:"stat"`
	Code    int    `json:"code"`
	Message string `json:"message"`
	Photos  struct {
		Page  int        `json:"page"`
		Pages int        `json:"pages"`
		Total flex       `json:"total"`
		Photo []apiPhoto `json:"photo"`
	} `json:"photos"`
}

// result converts the response to a result.
func (r *searchResponse) result() *result {
	out := &result{Total: r.Photos.Total.Int(), Pages: r.Photos.Pages}
	for _, ap := range r.Photos.Photo {
		out.Photos = append(out.Photos, toPhoto(ap))
	}
	return out
}

// apiPhoto is one photo in a search response.
type apiPhoto struct {
	ID          string `json:"id"`
	Owner       string `json:"owner"`
	Title       string `json:"title"`
	DateTaken   string `json:"datetaken"`
	Granularity flex   `json:"datetakengranularity"`
	Unknown     flex   `json:"datetakenunknown"`
	OwnerName   string `json:"ownername"`
	Views       flex   `json:"views"`
	Tags        string `json:"tags"`
	Latitude    flex   `json:"latitude"`
	Longitude   flex   `json:"longitude"`
	Accuracy    flex   `json:"accuracy"`
	URLM        string `json:"url_m"`
	License     flex   `json:"license"`
}

// flex decodes a JSON value that Flickr sends as either a string or a number.
type flex string

// UnmarshalJSON accepts both "123" and 123.
func (f *flex) UnmarshalJSON(b []byte) error {
	*f = flex(strings.Trim(string(b), `"`))
	return nil
}

// Int and Float parse the value, giving 0 when it isn't a number.
func (f flex) Int() int       { n, _ := strconv.Atoi(string(f)); return n }
func (f flex) Float() float64 { n, _ := strconv.ParseFloat(string(f), 64); return n }
