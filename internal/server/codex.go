package server

import (
	"io"
	"net/http"
	"strings"

	"github.com/dmikalova/keyforge-learn/internal/web"
)

// The production hosts. Another host, such as a test or a Cloud Run URL,
// serves every path.
const (
	learnHost = "learn.keyforge.cards"
	codexHost = "codex.keyforge.cards"
)

// codexPath reports whether a path belongs to Codex, the rulings manager.
func codexPath(p string) bool {
	return p == "/rulings" || strings.HasPrefix(p, "/rulings/")
}

// sharedPath reports whether both hosts serve a path: the files, the APIs
// and the health check.
func sharedPath(p string) bool {
	for _, prefix := range []string{"/static/", "/api/", "/internal/", "/og/"} {
		if strings.HasPrefix(p, prefix) {
			return true
		}
	}

	return p == "/health" || p == "/favicon.svg"
}

// codexHosts sends each page to its host: the rulings manager to
// codex.keyforge.cards, and the guide and the glossary to
// learn.keyforge.cards. A form post keeps its method (308).
func codexHosts(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path

		switch {
		case sharedPath(p):
		case r.Host == codexHost && p == "/":
			http.Redirect(w, r, web.ReviewPath, http.StatusFound)

			return
		case r.Host == codexHost && p == "/robots.txt":
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			_, _ = io.WriteString(w, "User-agent: *\nDisallow: /\n")

			return
		case r.Host == codexHost && !codexPath(p):
			moveTo(w, r, web.Origin)

			return
		case r.Host == learnHost && codexPath(p):
			moveTo(w, r, web.CodexOrigin)

			return
		}

		next.ServeHTTP(w, r)
	})
}

// moveTo sends a request to the same path and query on another origin.
func moveTo(w http.ResponseWriter, r *http.Request, origin string) {
	code := http.StatusMovedPermanently
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		code = http.StatusPermanentRedirect
	}

	u := origin + r.URL.Path
	if r.URL.RawQuery != "" {
		u += "?" + r.URL.RawQuery
	}

	http.Redirect(w, r, u, code)
}
