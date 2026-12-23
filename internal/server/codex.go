package server

import (
	"net/http"
	"strings"

	"github.com/dmikalova/keyforge-learn/internal/web"
)

// codexPrefixes start the old addresses of Codex on learn: the rulings
// manager, its paths from before /manage, its paths from the time it was
// under /rulings, and the document pages.
var codexPrefixes = []string{
	"/manage", "/rulings", "/review", "/export", "/queue", "/new", "/servers",
	"/documents", "/agentic", "/overview", "/settings", "/all",
	"/comprehensive-timing-chart",
}

// underPrefix reports whether a path is a prefix or under it.
func underPrefix(p, prefix string) bool {
	return p == prefix || strings.HasPrefix(p, prefix+"/")
}

// codexPath is the Codex path of an old learn address, or "". Codex
// redirects its own old paths, so the path stays the same.
func codexPath(p string) string {
	if p == "/glossary" {
		return "/"
	}

	for _, prefix := range codexPrefixes {
		if underPrefix(p, prefix) {
			return p
		}
	}

	return ""
}

// toCodex sends each old Codex address to Codex. A form post keeps its
// method (308).
func toCodex(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		to := codexPath(r.URL.Path)
		if to == "" {
			next.ServeHTTP(w, r)

			return
		}

		code := http.StatusMovedPermanently
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			code = http.StatusPermanentRedirect
		}

		u := web.CodexOrigin + to
		if r.URL.RawQuery != "" {
			u += "?" + r.URL.RawQuery
		}

		http.Redirect(w, r, u, code)
	})
}
