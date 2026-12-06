package commons

import (
	"context"
	"fmt"
	"maps"
	"net/url"
	"strconv"
	"strings"

	"photospots/internal/model"
)

// hit is one geosearch result. Its coordinates are the file's primary
// (camera) location, so we never need a separate coordinates lookup.
type hit struct {
	PageID   int `json:"pageid"`
	Lat, Lon float64
}

// search lists the files in box.
func (c *Client) search(ctx context.Context, box model.BBox) ([]hit, error) {
	p := url.Values{}
	p.Set("action", "query")
	p.Set("list", "geosearch")
	p.Set("gsnamespace", "6")
	p.Set("gslimit", strconv.Itoa(pageLimit))
	p.Set("gsbbox", fmt.Sprintf("%f|%f|%f|%f", box.MaxLat, box.MinLon, box.MinLat, box.MaxLon))
	var res struct {
		Query struct {
			Geosearch []hit `json:"geosearch"`
		} `json:"query"`
	}
	if err := c.get(ctx, p, &res); err != nil {
		return nil, err
	}
	return res.Query.Geosearch, nil
}

// metaValue is one extmetadata field; values may contain HTML.
type metaValue struct {
	Value string `json:"value"`
}

// page is a file page from an imageinfo query.
type page struct {
	PageID    int    `json:"pageid"`
	Title     string `json:"title"`
	ImageInfo []struct {
		User           string               `json:"user"`
		ThumbURL       string               `json:"thumburl"`
		DescriptionURL string               `json:"descriptionurl"`
		Mime           string               `json:"mime"`
		ExtMetadata    map[string]metaValue `json:"extmetadata"`
	} `json:"imageinfo"`
}

// details turns hits into photos: metadata from imageinfo, location from the hit.
func (c *Client) details(ctx context.Context, hits []hit) ([]model.Photo, error) {
	pages, err := c.imageInfo(ctx, hits)
	if err != nil {
		return nil, err
	}
	return toPhotos(pages, hits), nil
}

// imageInfo fetches the hits' image metadata, following continuations.
func (c *Client) imageInfo(ctx context.Context, hits []hit) (map[int]*page, error) {
	base := imageInfoParams(hits)
	pages := map[int]*page{}
	cont := map[string]string{}
	for {
		next, more, err := c.imageInfoPage(ctx, base, cont)
		if err != nil {
			return nil, err
		}
		mergePages(pages, next)
		if len(more) == 0 {
			return pages, nil
		}
		cont = more
	}
}

// imageInfoParams asks for the URL, uploader, type and selected metadata
// of the hits' files, with a 400 px thumbnail.
func imageInfoParams(hits []hit) url.Values {
	ids := make([]string, len(hits))
	for i, h := range hits {
		ids[i] = strconv.Itoa(h.PageID)
	}
	p := url.Values{}
	p.Set("action", "query")
	p.Set("pageids", strings.Join(ids, "|"))
	p.Set("prop", "imageinfo")
	p.Set("iiprop", "url|user|mime|extmetadata")
	p.Set("iiurlwidth", "400")
	p.Set("iiextmetadatafilter", "DateTimeOriginal|LicenseShortName|Artist|ObjectName")
	return p
}

// imageInfoPage makes one imageinfo call and returns its pages and the
// parameters that continue it (none when it is complete).
func (c *Client) imageInfoPage(ctx context.Context, base url.Values, cont map[string]string) ([]page, map[string]string, error) {
	p := maps.Clone(base)
	for k, v := range cont {
		p.Set(k, v)
	}
	var res struct {
		Continue map[string]any `json:"continue"`
		Query    struct {
			Pages []page `json:"pages"`
		} `json:"query"`
	}
	if err := c.get(ctx, p, &res); err != nil {
		return nil, nil, err
	}
	more := make(map[string]string, len(res.Continue))
	for k, v := range res.Continue {
		more[k] = fmt.Sprint(v)
	}
	return res.Query.Pages, more, nil
}

// mergePages adds pages to all. Continuations return the same pages with
// the props not yet sent.
func mergePages(all map[int]*page, pages []page) {
	for _, pg := range pages {
		if have, ok := all[pg.PageID]; ok {
			if len(have.ImageInfo) == 0 {
				have.ImageInfo = pg.ImageInfo
			}
			continue
		}
		all[pg.PageID] = &pg
	}
}
