package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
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
		{"GET", "https://learn.keyforge.cards/rulings/review?x=1", 301, "https://codex.keyforge.cards/manage/all?x=1", ""},
		{"GET", "https://codex.keyforge.cards/manage/all?kind=faq", http.StatusTeapot, "", "/manage/all"},
		{"GET", "https://learn.keyforge.cards/rulings/review/abc", 301, "https://codex.keyforge.cards/manage/review/abc", ""},
		{"POST", "https://learn.keyforge.cards/rulings/new", 308, "https://codex.keyforge.cards/manage/new", ""},
		{"GET", "https://learn.keyforge.cards/rulings/comprehensive-timing-chart/3", 301,
			"https://codex.keyforge.cards/manage/documents/comprehensive-timing-chart/3", ""},
		{"GET", "https://learn.keyforge.cards/export/aa-faq", 301, "https://codex.keyforge.cards/manage/export/aa-faq", ""},
		{"GET", "https://learn.keyforge.cards/manage/queue", 301, "https://codex.keyforge.cards/manage/queue", ""},
		{"GET", "https://learn.keyforge.cards/glossary?q=ward", 301, "https://codex.keyforge.cards/?q=ward", ""},
		{"GET", "https://learn.keyforge.cards/comprehensive-timing-chart/P1", http.StatusTeapot, "", "/comprehensive-timing-chart/P1"},
		{"GET", "https://codex.keyforge.cards/", http.StatusTeapot, "", "/glossary"},
		{"GET", "https://codex.keyforge.cards/glossary?q=ward", 301, "https://codex.keyforge.cards/?q=ward", ""},
		{"GET", "https://codex.keyforge.cards/manage", http.StatusTeapot, "", "/manage"},
		{"GET", "https://codex.keyforge.cards/overview", 301, "https://codex.keyforge.cards/manage", ""},
		{"GET", "https://codex.keyforge.cards/review", 301, "https://codex.keyforge.cards/manage/review", ""},
		{"POST", "https://codex.keyforge.cards/review/abc/edit", 308, "https://codex.keyforge.cards/manage/review/abc/edit", ""},
		{"GET", "https://codex.keyforge.cards/manage/settings", http.StatusTeapot, "", "/manage/settings"},
		{"GET", "https://codex.keyforge.cards/manage/review/abc", http.StatusTeapot, "", "/manage/review/abc"},
		{"GET", "https://codex.keyforge.cards/learn/the-goal", 301, "https://learn.keyforge.cards/learn/the-goal", ""},
		{"GET", "https://codex.keyforge.cards/static/css/app.css", http.StatusTeapot, "", "/static/css/app.css"},
		{"POST", "https://codex.keyforge.cards/api/bot/assessments", http.StatusTeapot, "", "/api/bot/assessments"},
		{"GET", "https://codex.keyforge.cards/robots.txt", 200, "", ""},
		{"GET", "http://codex.localhost:8080/", http.StatusTeapot, "", "/glossary"},
		{"GET", "http://codex.localhost:8080/review/abc", 301, "/manage/review/abc", ""},
		{"GET", "https://example.com/manage/review", http.StatusTeapot, "", "/manage/review"},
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

// TestCodexGlossary checks the root of Codex: the public glossary, with the
// live search in the page and the Manage button at the top right for the
// readers with a Codex role.
func TestCodexGlossary(t *testing.T) {
	h := newHandler(t, nil)

	for path, want := range map[string][]string{
		"https://codex.keyforge.cards/": {
			`<link rel="canonical" href="https://codex.keyforge.cards/"`,
			`id="q"`,
			`action="/"`,
			`<label for="q">KeyForge rules search</label>`,
			`<a id="mk-manage" class="mk-icon-btn mk-text-btn" title="Open the Codex manager" href="/manage" data-mk-role=`,
			`<span>Manage</span></a>`,
		},
		"https://codex.keyforge.cards/robots.txt": {"Disallow: /manage\n"},
		"https://learn.keyforge.cards/learn/setup": {
			`action="/glossary"`,
		},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, http.NoBody))

		body := rec.Body.String()
		if rec.Code != http.StatusOK {
			t.Errorf("GET %s: %d", path, rec.Code)
		}

		for _, w := range want {
			if !strings.Contains(body, w) {
				t.Errorf("GET %s: no %q", path, w)
			}
		}

		if strings.Contains(body, "Disallow: /\n") {
			t.Errorf("GET %s: Codex blocks the glossary", path)
		}
	}
}
