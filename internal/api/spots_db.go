package api

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// A spot "has" a genre when at least this share of its photographers shot it.
const genreShare = 0.25

// Spots where at least this share of photographers shot a hidden-by-default
// genre (transport) are left out unless that genre is asked for.
const hiddenShare = 0.5

const genreShareSQL = "0.25" // same as genreShare, for use inside SQL constants

// Photos per spot gallery.
const galleryLimit = 24

const spotCols = `s.id, ST_Y(s.geom), ST_X(s.geom), s.radius_m, s.photo_count, s.photographer_count,
	s.score, s.label, s.cover_thumb, s.hour_histogram, s.month_histogram,
	ARRAY(SELECT g.slug FROM spot_genres sg JOIN genres g ON g.id = sg.genre_id
	      WHERE sg.spot_id = s.id AND sg.share >= ` + genreShareSQL + ` ORDER BY sg.share DESC)`

// findSpots runs the search q describes: around a point when q.near is
// set, otherwise inside q.bbox. Best-scored spots come first.
func (s *Server) findSpots(ctx context.Context, q spotsQuery) ([]SpotView, error) {
	if q.near != nil {
		return s.spotsNear(ctx, q)
	}
	return s.spotsInBox(ctx, q)
}

// spotsInBox returns the spots inside q.bbox that pass the filters.
func (s *Server) spotsInBox(ctx context.Context, q spotsQuery) ([]SpotView, error) {
	b := q.bbox
	rows, err := s.Store.DB.Query(ctx, `SELECT `+spotCols+` FROM spots s
		WHERE s.geom && ST_MakeEnvelope($1,$2,$3,$4,4326) AND s.photographer_count >= $5`+genreFilter(7)+`
		ORDER BY s.score DESC LIMIT $6`, b[0], b[1], b[2], b[3], q.minPhotographers, q.limit, q.genre, q.includeHidden)
	if err != nil {
		return nil, err
	}
	return collectSpots(rows, false)
}

// spotsNear returns the spots within q.near's radius that pass the
// filters, each with its distance in metres.
func (s *Server) spotsNear(ctx context.Context, q spotsQuery) ([]SpotView, error) {
	p := q.near
	rows, err := s.Store.DB.Query(ctx, `SELECT `+spotCols+`,
			ST_Distance(s.geom::geography, ST_MakePoint($2,$1)::geography) AS d
		FROM spots s
		WHERE ST_DWithin(s.geom::geography, ST_MakePoint($2,$1)::geography, $3)
		  AND s.photographer_count >= $4`+genreFilter(6)+`
		ORDER BY s.score DESC LIMIT $5`, p.lat, p.lon, p.radiusM, q.minPhotographers, q.limit, q.genre, q.includeHidden)
	if err != nil {
		return nil, err
	}
	return collectSpots(rows, true)
}

// nodesInBox returns the map clusters at q.zoom whose centres are inside
// q.bbox (already widened beyond the view by parseNodesQuery), built from
// the spots that pass the filters. Clusters left with no spots are dropped.
func (s *Server) nodesInBox(ctx context.Context, q nodesQuery) ([]NodeView, error) {
	b := q.bbox
	rows, err := s.Store.DB.Query(ctx, `
		SELECT n.id,
		       sum(ST_Y(s.geom) * s.photographer_count) / sum(s.photographer_count),
		       sum(ST_X(s.geom) * s.photographer_count) / sum(s.photographer_count),
		       count(*), sum(s.photographer_count),
		       min(ST_X(s.geom)), min(ST_Y(s.geom)), max(ST_X(s.geom)), max(ST_Y(s.geom)),
		       (array_agg(s.id ORDER BY s.score DESC, s.id))[1],
		       (array_agg(s.label ORDER BY s.score DESC, s.id))[1]
		FROM spot_nodes n
		JOIN spot_ancestors a ON a.node_id = n.id
		JOIN spots s ON s.id = a.spot_id
		WHERE n.zoom = $5 AND n.geom && ST_MakeEnvelope($1,$2,$3,$4,4326)
		  AND s.photographer_count >= $6`+genreFilter(7)+`
		GROUP BY n.id
		ORDER BY sum(s.photographer_count) DESC`,
		b[0], b[1], b[2], b[3], q.zoom, q.minPhotographers, q.genre, q.includeHidden)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (NodeView, error) {
		var n NodeView
		err := r.Scan(&n.ID, &n.Lat, &n.Lon, &n.SpotCount, &n.Photographers,
			&n.Bounds[0], &n.Bounds[1], &n.Bounds[2], &n.Bounds[3], &n.TopSpotID, &n.TopLabel)
		return n, err
	})
}

// spotByID returns one spot, or pgx.ErrNoRows when there is none.
func (s *Server) spotByID(ctx context.Context, id int) (SpotView, error) {
	return scanSpot(s.Store.DB.QueryRow(ctx, `SELECT `+spotCols+` FROM spots s WHERE s.id = $1`, id), false)
}

// gallery returns one photo per photographer (so one prolific uploader
// can't fill the gallery), best first. Photos in genre come first, both
// when picking each photographer's photo and in the final order.
func (s *Server) gallery(ctx context.Context, spotID int, genre string) ([]PhotoView, error) {
	rows, err := s.Store.DB.Query(ctx, `
		SELECT title, photographer, thumb_url, page_url, license, source, taken_local, quality,
		       ARRAY(SELECT g.slug FROM photo_genres pg JOIN genres g ON g.id = pg.genre_id
		             WHERE pg.source = one_each.source AND pg.source_id = one_each.source_id
		               AND g.kind = 'genre' AND pg.score >= g.threshold ORDER BY pg.score DESC)
		FROM (
			SELECT DISTINCT ON (photographer) p.*,
			       EXISTS (SELECT 1 FROM photo_genres pg JOIN genres g ON g.id = pg.genre_id
			               WHERE pg.source = p.source AND pg.source_id = p.source_id
			                 AND g.slug = $2 AND pg.score >= g.threshold) AS in_genre
			FROM photos p
			WHERE p.spot_id = $1 AND p.status = 'ok' AND p.thumb_url <> ''
			ORDER BY photographer, in_genre DESC, quality DESC NULLS LAST, views DESC NULLS LAST, md5(source_id)
		) one_each
		ORDER BY in_genre DESC, quality DESC NULLS LAST, views DESC NULLS LAST, md5(source_id) LIMIT $3`,
		spotID, genre, galleryLimit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (PhotoView, error) {
		var p PhotoView
		err := r.Scan(&p.Title, &p.Photographer, &p.ThumbURL, &p.PageURL, &p.License, &p.Source, &p.TakenLocal,
			&p.Quality, &p.Genres)
		return p, err
	})
}

// genreFilter restricts to spots with the genre in parameter $n (empty: any),
// and hides spots dominated by a hidden-by-default genre unless that genre
// is the one asked for or parameter $n+1 (include_hidden) is true.
func genreFilter(n int) string {
	return fmt.Sprintf(`
	  AND ($%[1]d = '' OR EXISTS (SELECT 1 FROM spot_genres sg JOIN genres g ON g.id = sg.genre_id
	                              WHERE sg.spot_id = s.id AND g.slug = $%[1]d AND sg.share >= %[3]v))
	  AND ($%[2]d OR NOT EXISTS (SELECT 1 FROM spot_genres sg JOIN genres g ON g.id = sg.genre_id
	                             WHERE sg.spot_id = s.id AND g.hidden_by_default AND g.slug <> $%[1]d
	                               AND sg.share >= %[4]v))`, n, n+1, genreShare, hiddenShare)
}

// collectSpots scans every row into a SpotView and closes rows.
func collectSpots(rows pgx.Rows, withDist bool) ([]SpotView, error) {
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (SpotView, error) { return scanSpot(r, withDist) })
}

// scanSpot reads one row selected with spotCols, plus the distance column
// when withDist is set.
func scanSpot(r pgx.Row, withDist bool) (SpotView, error) {
	var sp SpotView
	dest := []any{&sp.ID, &sp.Lat, &sp.Lon, &sp.RadiusM, &sp.PhotoCount, &sp.PhotographerCount,
		&sp.Score, &sp.Label, &sp.CoverThumb, &sp.HourHistogram, &sp.MonthHistogram, &sp.Genres}
	if withDist {
		dest = append(dest, &sp.DistanceM)
	}
	err := r.Scan(dest...)
	return sp, err
}
