package spots

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"photospots/internal/model"
	"photospots/internal/store"
)

// replaceSpots swaps the box's spots and map clusters for spots and nodes
// in one transaction, so the map never shows a half-built region.
func replaceSpots(ctx context.Context, st *store.Store, box model.BBox, spots []newSpot, nodes []nodeLevel) error {
	tx, err := st.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op after Commit

	if err := clearSpots(ctx, tx, box); err != nil {
		return err
	}
	baseID, err := maxID(ctx, tx, "spots")
	if err != nil {
		return err
	}
	if err := stageSpots(ctx, tx, spots, baseID); err != nil {
		return err
	}
	if err := applyStagedSpots(ctx, tx); err != nil {
		return err
	}
	if err := writeNodes(ctx, tx, nodes, baseID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// clearSpots deletes the box's spots and map clusters, and detaches its
// photos from the spots. Deleting either removes their spot_ancestors rows.
func clearSpots(ctx context.Context, tx pgx.Tx, box model.BBox) error {
	env := []any{box.MinLon, box.MinLat, box.MaxLon, box.MaxLat}
	if _, err := tx.Exec(ctx, `DELETE FROM spots WHERE geom && ST_MakeEnvelope($1,$2,$3,$4,4326)`, env...); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM spot_nodes WHERE geom && ST_MakeEnvelope($1,$2,$3,$4,4326)`, env...); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE photos SET spot_id = NULL WHERE geom && ST_MakeEnvelope($1,$2,$3,$4,4326)`, env...)
	return err
}

// maxID is where new ids in table start, so other regions' rows keep theirs.
func maxID(ctx context.Context, tx pgx.Tx, table string) (int, error) {
	var id int
	err := tx.QueryRow(ctx, `SELECT coalesce(max(id), 0) FROM `+pgx.Identifier{table}.Sanitize()).Scan(&id)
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

// writeNodes stores the map clusters and which node each spot is in at each
// zoom. Spot i of the build has id baseSpotID+i+1, as in stageSpots.
func writeNodes(ctx context.Context, tx pgx.Tx, levels []nodeLevel, baseSpotID int) error {
	baseNodeID, err := maxID(ctx, tx, "spot_nodes")
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE node_geo (id int, zoom smallint, lon float8, lat float8) ON COMMIT DROP`); err != nil {
		return err
	}
	var nodeRows, ancestorRows [][]any
	next := baseNodeID
	for _, l := range levels {
		first := next + 1
		for _, c := range l.centres {
			next++
			nodeRows = append(nodeRows, []any{next, l.zoom, c[0], c[1]})
		}
		for i, node := range l.of {
			ancestorRows = append(ancestorRows, []any{baseSpotID + i + 1, l.zoom, first + node})
		}
	}
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"node_geo"}, []string{"id", "zoom", "lon", "lat"}, pgx.CopyFromRows(nodeRows)); err != nil {
		return fmt.Errorf("copy nodes: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO spot_nodes (id, zoom, geom)
		SELECT id, zoom, ST_SetSRID(ST_MakePoint(lon, lat), 4326) FROM node_geo`); err != nil {
		return fmt.Errorf("insert nodes: %w", err)
	}
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"spot_ancestors"}, []string{"spot_id", "zoom", "node_id"}, pgx.CopyFromRows(ancestorRows)); err != nil {
		return fmt.Errorf("copy spot ancestors: %w", err)
	}
	return nil
}
