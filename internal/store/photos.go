package store

import (
	"context"

	"github.com/jackc/pgx/v5"

	"photospots/internal/model"
)

const upsertPhotoSQL = `
	INSERT INTO photos (source, source_id, photographer, title, taken_local, taken_hour, taken_month,
	                    geom, thumb_url, page_url, license, views, tags, fetched_at)
	VALUES ($1,$2,$3,$4,$5,$6,$7, ST_SetSRID(ST_MakePoint($8,$9),4326), $10,$11,$12,$13,$14, now())
	ON CONFLICT (source, source_id) DO UPDATE SET
		photographer = EXCLUDED.photographer, title = EXCLUDED.title,
		taken_local = EXCLUDED.taken_local, taken_hour = EXCLUDED.taken_hour,
		taken_month = EXCLUDED.taken_month, geom = EXCLUDED.geom,
		thumb_url = EXCLUDED.thumb_url, page_url = EXCLUDED.page_url,
		license = EXCLUDED.license, views = EXCLUDED.views, tags = EXCLUDED.tags,
		fetched_at = now()`

// UpsertPhotos inserts or refreshes photos in one round trip. spot_id and
// the tagger's columns are left untouched.
func (s *Store) UpsertPhotos(ctx context.Context, photos []model.Photo) error {
	b := &pgx.Batch{}
	for _, p := range photos {
		hour, month := takenHourMonth(p)
		b.Queue(upsertPhotoSQL,
			p.Source, p.SourceID, p.Photographer, p.Title, p.TakenLocal, hour, month,
			p.Lon, p.Lat, p.ThumbURL, p.PageURL, p.License, p.Views, nonNil(p.Tags))
	}
	return s.DB.SendBatch(ctx, b).Close()
}

// takenHourMonth splits out the local hour and month the photo was taken,
// nil when unknown. The hour needs a time of day, not just a date.
func takenHourMonth(p model.Photo) (hour, month *int) {
	if p.TakenLocal == nil {
		return nil, nil
	}
	m := int(p.TakenLocal.Month())
	if !p.HasTime {
		return nil, &m
	}
	h := p.TakenLocal.Hour()
	return &h, &m
}

// nonNil keeps the NOT NULL tags column happy.
func nonNil(tags []string) []string {
	if tags == nil {
		return []string{}
	}
	return tags
}

// LocatedPhoto is the minimum the clusterer needs.
type LocatedPhoto struct {
	Source, SourceID, Photographer string
	Lon, Lat                       float64
}

// PhotosIn returns the tagged, accepted (status ok) photos in box. Pending
// and rejected photos never count towards a spot.
func (s *Store) PhotosIn(ctx context.Context, box model.BBox) ([]LocatedPhoto, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT source, source_id, photographer, ST_X(geom), ST_Y(geom) FROM photos
		WHERE geom && ST_MakeEnvelope($1,$2,$3,$4,4326) AND status = 'ok'`,
		box.MinLon, box.MinLat, box.MaxLon, box.MaxLat)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (LocatedPhoto, error) {
		var p LocatedPhoto
		err := r.Scan(&p.Source, &p.SourceID, &p.Photographer, &p.Lon, &p.Lat)
		return p, err
	})
}
