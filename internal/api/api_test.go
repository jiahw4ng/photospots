package api

import (
	"math"
	"net/http/httptest"
	"net/url"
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
		{"GET", "/api/nodes?zoom=12", 400, "bbox must be"},
		{"GET", "/api/nodes?bbox=103.6,1.2,104,1.5", 400, "zoom must be"},
		{"GET", "/api/nope", 404, "no such endpoint"},
		{"POST", "/api/genres", 405, "method not allowed"},
		{"GET", "/api/sun?lat=1.3&lon=103.8&date=2026-06-21", 200, `"sunrise"`},
		{"GET", "/api/sun?lat=x&lon=103.8", 400, "must be numbers"},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(c.method, c.path, nil))
		if rec.Code != c.code || !strings.Contains(rec.Body.String(), c.body) {
			t.Errorf("%s %s: got %d %q, want %d containing %q", c.method, c.path, rec.Code, rec.Body.String(), c.code, c.body)
		}
	}
}

// "/" serves the React app once `make web-build` has run, and a hint before.
func TestFrontend(t *testing.T) {
	rec := httptest.NewRecorder()
	(&Server{Location: time.UTC}).Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	body := rec.Body.String()
	built := rec.Code == 200 && strings.Contains(body, "<!doctype html>")
	hint := rec.Code == 503 && strings.Contains(body, "make web-build")
	if !built && !hint {
		t.Fatalf("GET /: got %d %q, want the app or the build hint", rec.Code, body)
	}
}

// /api/nodes searches half a view beyond each edge, so clusters whose
// centres are just off-screen still show.
func TestNodesQueryPadsBBox(t *testing.T) {
	q, err := parseNodesQuery(url.Values{"bbox": {"103.6,1.2,104,1.5"}, "zoom": {"12"}})
	if err != nil {
		t.Fatal(err)
	}
	want := []float64{103.4, 1.05, 104.2, 1.65}
	for i := range want {
		if math.Abs(q.bbox[i]-want[i]) > 1e-9 {
			t.Fatalf("bbox = %v, want %v", q.bbox, want)
		}
	}
	if b := padBBox([]float64{0, -80, 10, 80}, 0.5); b[1] != -90 || b[3] != 90 {
		t.Errorf("padBBox did not clamp latitude: %v", b)
	}
}
