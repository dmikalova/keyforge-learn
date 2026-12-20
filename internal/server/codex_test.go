package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCodexHosts(t *testing.T) {
	var got string

	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Path
		w.WriteHeader(http.StatusTeapot)
	})
	h := codexHosts(ok)

	for _, c := range []struct {
		method, url string
		code        int
		to, path    string
	}{
		{"GET", "https://learn.keyforge.cards/rulings/review?x=1", 301, "https://codex.keyforge.cards/all?x=1", ""},
		{"GET", "https://codex.keyforge.cards/all?kind=faq", http.StatusTeapot, "", "/all"},
		{"GET", "https://learn.keyforge.cards/rulings/review/abc", 301, "https://codex.keyforge.cards/review/abc", ""},
		{"POST", "https://learn.keyforge.cards/rulings/new", 308, "https://codex.keyforge.cards/new", ""},
		{"GET", "https://learn.keyforge.cards/rulings/comprehensive-timing-chart/3", 301,
			"https://codex.keyforge.cards/documents/comprehensive-timing-chart/3", ""},
		{"GET", "https://learn.keyforge.cards/export/aa-faq", 301, "https://codex.keyforge.cards/export/aa-faq", ""},
		{"GET", "https://learn.keyforge.cards/glossary", http.StatusTeapot, "", "/glossary"},
		{"GET", "https://learn.keyforge.cards/comprehensive-timing-chart/P1", http.StatusTeapot, "", "/comprehensive-timing-chart/P1"},
		{"GET", "https://codex.keyforge.cards/", http.StatusTeapot, "", "/overview"},
		{"GET", "https://codex.keyforge.cards/overview", 301, "/", ""},
		{"GET", "https://codex.keyforge.cards/review", http.StatusTeapot, "", "/review"},
		{"GET", "https://codex.keyforge.cards/settings", http.StatusTeapot, "", "/settings"},
		{"GET", "https://codex.keyforge.cards/glossary", 301, "https://learn.keyforge.cards/glossary", ""},
		{"GET", "https://codex.keyforge.cards/review/abc", http.StatusTeapot, "", "/review/abc"},
		{"GET", "https://codex.keyforge.cards/static/css/app.css", http.StatusTeapot, "", "/static/css/app.css"},
		{"POST", "https://codex.keyforge.cards/api/bot/assessments", http.StatusTeapot, "", "/api/bot/assessments"},
		{"GET", "https://codex.keyforge.cards/robots.txt", 200, "", ""},
		{"GET", "http://codex.localhost:8080/", http.StatusTeapot, "", "/overview"},
		{"GET", "https://example.com/review", http.StatusTeapot, "", "/review"},
	} {
		got = ""
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(c.method, c.url, http.NoBody))

		if rec.Code != c.code || rec.Header().Get("Location") != c.to || got != c.path {
			t.Errorf(
				"%s %s: %d %q %q",
				c.method,
				c.url,
				rec.Code,
				rec.Header().Get("Location"),
				got,
			)
		}
	}
}
