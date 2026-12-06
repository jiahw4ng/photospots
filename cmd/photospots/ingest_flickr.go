package main

import (
	"context"
	"errors"
	"log"
	"os"
	"time"

	"photospots/internal/model"
	"photospots/internal/source/flickr"
	"photospots/internal/store"
)

// Flickr's geotagged photos start here.
var flickrEpoch = time.Date(2004, 1, 1, 0, 0, 0, 0, time.UTC)

// ingestFlickr fetches uploads year by year, saving progress after each year
// so an interrupted run resumes and a later run only fetches new uploads.
func ingestFlickr(ctx context.Context, st *store.Store, region model.Region, since string) error {
	key := os.Getenv("FLICKR_API_KEY")
	if key == "" {
		return errors.New("set FLICKR_API_KEY (get one at https://www.flickr.com/services/apps/create/)")
	}
	if err := st.Migrate(ctx); err != nil {
		return err
	}
	stateKey := "flickr:" + region.Name + ":uploaded_until"
	from, err := flickrStart(ctx, st, stateKey, since)
	if err != nil {
		return err
	}
	to := time.Now().UTC()
	log.Printf("flickr: fetching uploads %s → %s", from.Format("2006-01-02"), to.Format("2006-01-02"))
	total, err := ingestFlickrYears(ctx, st, flickr.New(key), region, stateKey, from, to)
	log.Printf("flickr: %d photos", total)
	return err
}

// ingestFlickrYears fetches [from, to) a year at a time, saving the end of
// each finished year under stateKey.
func ingestFlickrYears(ctx context.Context, st *store.Store, client *flickr.Client, region model.Region,
	stateKey string, from, to time.Time) (total int, err error) {
	for cur := from; cur.Before(to); {
		next := earliest(cur.AddDate(1, 0, 0), to)
		n, err := ingestFlickrWindow(ctx, st, client, region, cur, next)
		total += n
		if err != nil {
			return total, err
		}
		log.Printf("flickr: %s: %d photos", cur.Format("2006"), n)
		if err := st.SetState(ctx, stateKey, next.Format(time.RFC3339)); err != nil {
			return total, err
		}
		cur = next
	}
	return total, nil
}

// flickrStart is -since if given, else where the last run stopped, else
// the start of Flickr.
func flickrStart(ctx context.Context, st *store.Store, stateKey, since string) (time.Time, error) {
	if since != "" {
		return time.Parse("2006-01-02", since)
	}
	if v, _ := st.GetState(ctx, stateKey); v != "" {
		return time.Parse(time.RFC3339, v)
	}
	return flickrEpoch, nil
}

// ingestFlickrWindow imports the photos uploaded in [from, to) and returns how many.
func ingestFlickrWindow(ctx context.Context, st *store.Store, c *flickr.Client, region model.Region, from, to time.Time) (int, error) {
	n := 0
	err := c.Fetch(ctx, region.BBox, from, to, func(ph []model.Photo) error {
		n += len(ph)
		return importPhotos(ctx, st, ph)
	})
	return n, err
}

// earliest returns the earlier of a and b.
func earliest(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
