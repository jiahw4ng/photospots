package main

import (
	"context"
	"log"

	"photospots/internal/model"
	"photospots/internal/store"
)

// importPhotos saves a batch from any source and logs it.
func importPhotos(ctx context.Context, st *store.Store, photos []model.Photo) error {
	if err := st.UpsertPhotos(ctx, photos); err != nil {
		return err
	}
	logImported(photos)
	return nil
}

// logImported writes one line per photo. New photos wait for the tagger
// (status pending) before they can appear on the map.
func logImported(photos []model.Photo) {
	for _, p := range photos {
		title := p.Title
		if len(title) > 60 {
			title = title[:60] + "…"
		}
		log.Printf("%s/%s imported %q by %s at %.5f,%.5f", p.Source, p.SourceID, title, p.Photographer, p.Lat, p.Lon)
	}
}
