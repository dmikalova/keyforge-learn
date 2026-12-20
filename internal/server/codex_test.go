package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCodexHosts(t *testing.T) {
	ok := http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) },
	)
	h := codexHosts(ok)

	for _, c := range []struct {
		method, url string
		code        int
		to          string
	}{
		{"GET", "https://learn.keyforge.cards/rulings/review?x=1", 301, "https://codex.keyforge.cards/rulings/review?x=1"},
		{"POST", "https://learn.keyforge.cards/rulings/new", 308, "https://codex.keyforge.cards/rulings/new"},
		{"GET", "https://learn.keyforge.cards/glossary", http.StatusTeapot, ""},
		{"GET", "https://codex.keyforge.cards/", 302, "/rulings/review"},
		{"GET", "https://codex.keyforge.cards/glossary", 301, "https://learn.keyforge.cards/glossary"},
		{"GET", "https://codex.keyforge.cards/rulings/review", http.StatusTeapot, ""},
		{"GET", "https://codex.keyforge.cards/static/css/app.css", http.StatusTeapot, ""},
		{"POST", "https://codex.keyforge.cards/api/bot/assessments", http.StatusTeapot, ""},
		{"GET", "https://codex.keyforge.cards/robots.txt", 200, ""},
		{"GET", "https://example.com/rulings/review", http.StatusTeapot, ""},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(c.method, c.url, http.NoBody))

		if rec.Code != c.code || rec.Header().Get("Location") != c.to {
			t.Errorf("%s %s: %d %q", c.method, c.url, rec.Code, rec.Header().Get("Location"))
		}
	}
}
