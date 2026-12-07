// Package api serves spots as JSON plus the map page.
package api

import (
	"embed"
	"io/fs"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"photospots/internal/store"
)

// The React app, built by `make web-build` into web/dist (see web/README.md).
//
//go:embed web
var webFS embed.FS

// Server answers the HTTP API from the database and serves the frontend.
type Server struct {
	Store *store.Store
	Zones ZoneFinder // finds each spot's time zone for its sun times
}

// Handler returns the whole site: /healthz, the JSON API under /api, and
// the React app for every other path.
func (s *Server) Handler() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Compress(5))
	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, map[string]string{"status": "ok"}) })
	r.Route("/api", s.apiRoutes)
	r.Handle("/*", frontend())
	return r
}

// apiRoutes registers the /api endpoints. Requests time out after 15 s,
// and unknown paths or methods get JSON errors rather than the frontend.
func (s *Server) apiRoutes(r chi.Router) {
	r.Use(middleware.Timeout(15 * time.Second))
	r.Get("/spots", s.handleListSpots)
	r.Get("/spots/{id}", s.handleGetSpot)
	r.Get("/nodes", s.handleListNodes)
	r.Get("/sun", s.handleGetSun)
	r.Get("/genres", s.handleListGenres)
	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		httpError(w, http.StatusNotFound, "no such endpoint")
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		httpError(w, http.StatusMethodNotAllowed, "method not allowed")
	})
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
