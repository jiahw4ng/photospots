package api

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Routes that answer without touching the database.
func TestRouting(t *testing.T) {
	h := (&Server{Location: time.UTC}).Handler()
	cases := []struct {
		method, path string
		code         int
		body         string
	}{
		{"GET", "/healthz", 200, `"ok"`},
		{"GET", "/api/spots", 400, "pass bbox"},
		{"GET", "/api/spots?bbox=1,2,3", 400, "bbox must be"},
		{"GET", "/api/spots/abc", 400, "bad id"},
		{"GET", "/api/nope", 404, "no such endpoint"},
		{"POST", "/api/genres", 405, "method not allowed"},
		{"GET", "/api/sun?lat=1.3&lon=103.8&date=2026-06-21", 200, `"sunrise"`},
		{"GET", "/api/sun?lat=x&lon=103.8", 400, "must be numbers"},
		{"GET", "/", 200, "<!doctype html>"},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(c.method, c.path, nil))
		if rec.Code != c.code || !strings.Contains(rec.Body.String(), c.body) {
			t.Errorf("%s %s: got %d %q, want %d containing %q", c.method, c.path, rec.Code, rec.Body.String(), c.code, c.body)
		}
	}
}
