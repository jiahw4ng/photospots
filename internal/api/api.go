// Package api serves spots as JSON plus the map page.
package api

import (
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5"
	"github.com/sixdouglas/suncalc"
)

func (s *Server) Handler() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Compress(5))
	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, map[string]string{"status": "ok"}) })

	r.Route("/api", func(r chi.Router) {
		r.Use(middleware.Timeout(15 * time.Second))
		r.Get("/spots", s.listSpots)
		r.Get("/spots/{id}", s.getSpot)
		r.Get("/sun", s.sun)
		r.Get("/genres", s.listGenres)
		r.NotFound(func(w http.ResponseWriter, r *http.Request) {
			httpError(w, http.StatusNotFound, "no such endpoint")
		})
		r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
			httpError(w, http.StatusMethodNotAllowed, "method not allowed")
		})
	})

	r.Handle("/*", frontend())
	return r
}

// frontend serves the built React app, or a hint when it hasn't been built
// (a fresh clone, or `go run` without `make web-build`).
func frontend() http.Handler {
	dist, err := fs.Sub(webFS, "web/dist")
	if err == nil {
		_, err = fs.Stat(dist, "index.html")
	}
	if err != nil {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "frontend not built: run `make web-build`, then rebuild the server", http.StatusServiceUnavailable)
		})
	}
	return http.FileServerFS(dist)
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

// listSpots answers either ?bbox=minLon,minLat,maxLon,maxLat (map view) or
// ?lat=&lon=&radius_km= (near me, ranked by score).
func (s *Server) listSpots(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit := clampInt(q.Get("limit"), 200, 1, 2000)
	minPhotographers := clampInt(q.Get("min_photographers"), 3, 1, 1000)
	genre := q.Get("genre")
	includeHidden := q.Get("include_hidden") == "1" || q.Get("include_hidden") == "true"
	var rows pgx.Rows
	var err error
	withDist := false

	switch {
	case q.Get("bbox") != "":
		b, ok := parseFloats(q.Get("bbox"), 4)
		if !ok {
			httpError(w, http.StatusBadRequest, "bbox must be minLon,minLat,maxLon,maxLat")
			return
		}
		rows, err = s.Store.DB.Query(r.Context(), `SELECT `+spotCols+` FROM spots s
			WHERE s.geom && ST_MakeEnvelope($1,$2,$3,$4,4326) AND s.photographer_count >= $5`+genreFilter(7)+`
			ORDER BY s.score DESC LIMIT $6`, b[0], b[1], b[2], b[3], minPhotographers, limit, genre, includeHidden)
	case q.Get("lat") != "" && q.Get("lon") != "":
		lat, err1 := strconv.ParseFloat(q.Get("lat"), 64)
		lon, err2 := strconv.ParseFloat(q.Get("lon"), 64)
		if err1 != nil || err2 != nil {
			httpError(w, http.StatusBadRequest, "lat and lon must be numbers")
			return
		}
		radiusM := float64(clampInt(q.Get("radius_km"), 5, 1, 100)) * 1000
		withDist = true
		rows, err = s.Store.DB.Query(r.Context(), `SELECT `+spotCols+`,
				ST_Distance(s.geom::geography, ST_MakePoint($2,$1)::geography) AS d
			FROM spots s
			WHERE ST_DWithin(s.geom::geography, ST_MakePoint($2,$1)::geography, $3)
			  AND s.photographer_count >= $4`+genreFilter(6)+`
			ORDER BY s.score DESC LIMIT $5`, lat, lon, radiusM, minPhotographers, limit, genre, includeHidden)
	default:
		httpError(w, http.StatusBadRequest, "pass bbox, or lat and lon")
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	spots, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (SpotView, error) { return scanSpot(r, withDist) })
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, map[string]any{"spots": spots})
}

func (s *Server) getSpot(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		httpError(w, http.StatusBadRequest, "bad id")
		return
	}
	sp, err := scanSpot(s.Store.DB.QueryRow(r.Context(), `SELECT `+spotCols+` FROM spots s WHERE s.id = $1`, id), false)
	if errors.Is(err, pgx.ErrNoRows) {
		httpError(w, http.StatusNotFound, "no such spot")
		return
	} else if err != nil {
		serverError(w, err)
		return
	}
	// One photo per photographer (so one prolific uploader can't fill the
	// gallery), best first. With ?genre=, photos in that genre come first,
	// both when picking each photographer's photo and in the final order.
	rows, err := s.Store.DB.Query(r.Context(), `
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
		ORDER BY in_genre DESC, quality DESC NULLS LAST, views DESC NULLS LAST, md5(source_id) LIMIT 24`,
		id, r.URL.Query().Get("genre"))
	if err != nil {
		serverError(w, err)
		return
	}
	photos, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (PhotoView, error) {
		var p PhotoView
		err := r.Scan(&p.Title, &p.Photographer, &p.ThumbURL, &p.PageURL, &p.License, &p.Source, &p.TakenLocal,
			&p.Quality, &p.Genres)
		return p, err
	})
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, map[string]any{
		"spot":   sp,
		"photos": photos,
		"sun":    sunTimes(time.Now().In(s.Location), sp.Lat, sp.Lon),
	})
}

func (s *Server) listGenres(w http.ResponseWriter, r *http.Request) {
	rows, err := s.Store.DB.Query(r.Context(), `
		SELECT g.slug, g.name, g.hidden_by_default,
		       (SELECT count(*) FROM spot_genres sg WHERE sg.genre_id = g.id AND sg.share >= $1)
		FROM genres g WHERE g.kind = 'genre' ORDER BY g.sort, g.id`, genreShare)
	if err != nil {
		serverError(w, err)
		return
	}
	genres, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (GenreView, error) {
		var g GenreView
		err := r.Scan(&g.Slug, &g.Name, &g.HiddenByDefault, &g.Spots)
		return g, err
	})
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, map[string]any{"genres": genres})
}

func (s *Server) sun(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	lat, err1 := strconv.ParseFloat(q.Get("lat"), 64)
	lon, err2 := strconv.ParseFloat(q.Get("lon"), 64)
	if err1 != nil || err2 != nil {
		httpError(w, http.StatusBadRequest, "lat and lon must be numbers")
		return
	}
	day := time.Now().In(s.Location)
	if d := q.Get("date"); d != "" {
		t, err := time.ParseInLocation("2006-01-02", d, s.Location)
		if err != nil {
			httpError(w, http.StatusBadRequest, "date must be YYYY-MM-DD")
			return
		}
		day = t.Add(12 * time.Hour)
	}
	writeJSON(w, sunTimes(day, lat, lon))
}

// sunTimes uses suncalc's angles: golden hour while the sun is below 6°,
// blue hour approximated as civil twilight (sun between 0° and -6°).
func sunTimes(day time.Time, lat, lon float64) SunDayView {
	// suncalc keys the computation off the instant passed in; use local noon.
	noon := time.Date(day.Year(), day.Month(), day.Day(), 12, 0, 0, 0, day.Location())
	t := suncalc.GetTimes(noon, lat, lon)
	at := func(n suncalc.DayTimeName) time.Time { return t[n].Value.In(day.Location()) }
	return SunDayView{
		Date:          noon.Format("2006-01-02"),
		Sunrise:       at(suncalc.Sunrise),
		Sunset:        at(suncalc.Sunset),
		MorningBlue:   TimeWindowView{at(suncalc.Dawn), at(suncalc.Sunrise)},
		MorningGolden: TimeWindowView{at(suncalc.Sunrise), at(suncalc.GoldenHourEnd)},
		EveningGolden: TimeWindowView{at(suncalc.GoldenHour), at(suncalc.Sunset)},
		EveningBlue:   TimeWindowView{at(suncalc.Sunset), at(suncalc.Dusk)},
	}
}
