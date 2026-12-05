package spots

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"photospots/internal/model"
	"photospots/internal/store"
)

// replaceSpots swaps the box's spots for spots in one transaction, so the
// map never shows a half-built region.
func replaceSpots(ctx context.Context, st *store.Store, box model.BBox, spots []newSpot) error {
	tx, err := st.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op after Commit

	if err := clearSpots(ctx, tx, box); err != nil {
		return err
	}
	baseID, err := maxSpotID(ctx, tx)
	if err != nil {
		return err
	}
	if err := stageSpots(ctx, tx, spots, baseID); err != nil {
		return err
	}
	if err := applyStagedSpots(ctx, tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// clearSpots deletes the box's spots and detaches its photos from them.
func clearSpots(ctx context.Context, tx pgx.Tx, box model.BBox) error {
	env := []any{box.MinLon, box.MinLat, box.MaxLon, box.MaxLat}
	if _, err := tx.Exec(ctx, `DELETE FROM spots WHERE geom && ST_MakeEnvelope($1,$2,$3,$4,4326)`, env...); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE photos SET spot_id = NULL WHERE geom && ST_MakeEnvelope($1,$2,$3,$4,4326)`, env...)
	return err
}

// maxSpotID is where new ids start, so other regions' spots keep theirs.
func maxSpotID(ctx context.Context, tx pgx.Tx) (int, error) {
	var id int
	err := tx.QueryRow(ctx, `SELECT coalesce(max(id), 0) FROM spots`).Scan(&id)
	return id, err
}

// stageSpots copies the new spots and their photo assignments into temp
// tables (assign, spot_geo) that the aggregate queries read.
func stageSpots(ctx context.Context, tx pgx.Tx, spots []newSpot, baseID int) error {
	if _, err := tx.Exec(ctx, `
		CREATE TEMP TABLE assign (source text, source_id text, spot_id int) ON COMMIT DROP;
		CREATE TEMP TABLE spot_geo (spot_id int, lon float8, lat float8, radius real) ON COMMIT DROP`); err != nil {
		return err
	}
	var assignRows, geoRows [][]any
	for i, s := range spots {
		id := baseID + i + 1
		geoRows = append(geoRows, []any{id, s.lon, s.lat, s.radius})
		for _, p := range s.photos {
			assignRows = append(assignRows, []any{p.Source, p.SourceID, id})
		}
	}
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"assign"}, []string{"source", "source_id", "spot_id"}, pgx.CopyFromRows(assignRows)); err != nil {
		return fmt.Errorf("copy assignments: %w", err)
	}
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"spot_geo"}, []string{"spot_id", "lon", "lat", "radius"}, pgx.CopyFromRows(geoRows)); err != nil {
		return fmt.Errorf("copy spot geometry: %w", err)
	}
	return nil
}

// applyStagedSpots points photos at their new spots, then builds the spots
// and their genre shares from those photos (sql.go).
func applyStagedSpots(ctx context.Context, tx pgx.Tx) error {
	if _, err := tx.Exec(ctx, `
		UPDATE photos p SET spot_id = a.spot_id FROM assign a
		WHERE p.source = a.source AND p.source_id = a.source_id`); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, statsSQL); err != nil {
		return fmt.Errorf("compute spot stats: %w", err)
	}
	if _, err := tx.Exec(ctx, spotGenresSQL); err != nil {
		return fmt.Errorf("compute spot genres: %w", err)
	}
	return nil
}
