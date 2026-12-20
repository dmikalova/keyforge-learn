package server

import (
	"io"
	"net/http"
	"strings"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
	"github.com/dmikalova/keyforge-learn/internal/web"
)

// The production hosts. Another host, such as a test or a Cloud Run URL,
// serves every path. A host that starts with "codex.", such as
// codex.localhost, is Codex for local work.
const (
	learnHost = "learn.keyforge.cards"
	codexHost = "codex.keyforge.cards"
)

// legacyPrefix starts each Codex path from the time it was a part of learn.
const legacyPrefix = "/rulings"

// oldPrefixes start the paths of Codex from the time before /manage.
var oldPrefixes = []string{
	"/review", "/export", "/queue", "/new", "/servers", "/documents",
	"/agentic", "/overview", "/settings", "/all",
}

// glossaryRoute is the route of the glossary page. The Codex root serves it.
const glossaryRoute = "/glossary"

// underPrefix reports whether a path is a prefix or under it.
func underPrefix(p, prefix string) bool {
	return p == prefix || strings.HasPrefix(p, prefix+"/")
}

// codexPath reports whether a path belongs to the rulings manager.
func codexPath(p string) bool { return underPrefix(p, web.ManagePath) }

// oldCodexPath is the /manage path of a Codex path from the time before
// /manage, or "".
func oldCodexPath(p string) string {
	if p == "/overview" {
		return web.OverviewPath
	}

	for _, prefix := range oldPrefixes {
		if underPrefix(p, prefix) {
			return web.ManagePath + p
		}
	}

	return ""
}

// legacyPath reports whether a path is an old learn address of Codex.
func legacyPath(p string) bool { return underPrefix(p, legacyPrefix) }

// fromLegacy is the Codex path of an old address: /rulings/review/x is
// /manage/review/x, and /rulings/comprehensive-timing-chart is under the
// documents.
func fromLegacy(p string) string {
	rest := strings.TrimPrefix(p, legacyPrefix)

	for _, d := range rulings.Documents {
		if underPrefix(rest, "/"+d.ID) {
			return web.DocumentsPath + rest
		}
	}

	if rest == "" || rest == "/" || rest == "/review" {
		return web.ListPath
	}

	return web.ManagePath + rest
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

func isCodexHost(host string) bool {
	return host == codexHost || strings.HasPrefix(host, "codex.")
}

// codexHosts sends each page to its host. Codex serves the glossary at
// its root and the rulings manager under /manage. Learn serves the guide.
// An old path moves to its new place, and a form post keeps its method
// (308).
func codexHosts(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		codex := isCodexHost(r.Host)
		learn := r.Host == learnHost

		switch {
		case sharedPath(p):
		case legacyPath(p) && (codex || learn):
			moveTo(w, r, codexOrigin(r), fromLegacy(p))

			return
		case codex && p == "/":
			r.URL.Path = glossaryRoute
		case codex && p == "/robots.txt":
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			_, _ = io.WriteString(w, "User-agent: *\nDisallow: "+web.ManagePath+"\n")

			return
		case (codex || learn) && p == glossaryRoute:
			moveTo(w, r, codexOrigin(r), "/")

			return
		case (codex || learn) && oldCodexPath(p) != "":
			moveTo(w, r, codexOrigin(r), oldCodexPath(p))

			return
		case codex && !codexPath(p):
			moveTo(w, r, web.Origin, p)

			return
		case learn && codexPath(p):
			moveTo(w, r, web.CodexOrigin, p)

			return
		}

		next.ServeHTTP(w, r)
	})
}

// codexOrigin is the origin of Codex for a request: the production one, or
// "" on a local Codex host.
func codexOrigin(r *http.Request) string {
	if r.Host == learnHost || r.Host == codexHost {
		return web.CodexOrigin
	}

	return ""
}

// moveTo sends a request to a path, with its query, on an origin ("" for
// the same one).
func moveTo(w http.ResponseWriter, r *http.Request, origin, path string) {
	code := http.StatusMovedPermanently
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		code = http.StatusPermanentRedirect
	}

	u := origin + path
	if r.URL.RawQuery != "" {
		u += "?" + r.URL.RawQuery
	}

	http.Redirect(w, r, u, code)
}
