package api

import (
	"context"
	"net/http"

	"github.com/jackc/pgx/v5"
)

const genreQuery = `
	SELECT
		g.slug,
		g.name,
		g.hidden_by_default,
		(
			SELECT count(*)
			FROM spot_genres sg 
			WHERE sg.genre_id = g.id AND sg.share >= $1
		) AS spots
	FROM genres g 
	WHERE g.kind = 'genre' 
	ORDER BY g.sort, g.id
`

// handleListGenres returns the genres users can filter by, with how many spots have each.
func (s *Server) handleListGenres(w http.ResponseWriter, r *http.Request) {
	genres, err := s.genres(r.Context())
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, map[string]any{"genres": genres})
}

// genres lists the filterable genres (not the reject kinds) in display order,
// each with the number of spots where it reaches genreShare.
func (s *Server) genres(ctx context.Context) ([]GenreView, error) {
	rows, err := s.Store.DB.Query(ctx, genreQuery, genreShare)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (GenreView, error) {
		var g GenreView
		err := r.Scan(&g.Slug, &g.Name, &g.HiddenByDefault, &g.Spots)
		return g, err
	})
}
