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

// codexPrefixes start the paths of Codex.
var codexPrefixes = []string{
	web.ReviewPath, web.ExportPath, web.QueuePath, web.NewRulingPath,
	web.ServersPath, web.DocumentsPath, web.AgenticPath, web.OverviewPath,
	web.SettingsPath, web.ListPath,
}

// codexPath reports whether a path belongs to Codex, the rulings manager.
func codexPath(p string) bool {
	for _, prefix := range codexPrefixes {
		if p == prefix || strings.HasPrefix(p, prefix+"/") {
			return true
		}
	}

	return false
}

// legacyPath reports whether a path is an old learn address of Codex.
func legacyPath(p string) bool {
	return p == legacyPrefix || strings.HasPrefix(p, legacyPrefix+"/")
}

// fromLegacy is the Codex path of an old address: /rulings/review/x is
// /review/x, and /rulings/comprehensive-timing-chart is under /documents.
func fromLegacy(p string) string {
	rest := strings.TrimPrefix(p, legacyPrefix)

	for _, d := range rulings.Documents {
		if rest == "/"+d.ID || strings.HasPrefix(rest, "/"+d.ID+"/") {
			return web.DocumentsPath + rest
		}
	}

	if rest == "" || rest == "/" || rest == web.ReviewPath {
		return web.ListPath
	}

	return rest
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

// codexHosts sends each page to its host: the rulings manager to Codex, and
// the guide and the glossary to learn. The home page of Codex is the
// overview. A form post keeps its method (308).
func codexHosts(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		codex := isCodexHost(r.Host)

		switch {
		case sharedPath(p):
		case legacyPath(p) && (codex || r.Host == learnHost):
			moveTo(w, r, codexOrigin(r), fromLegacy(p))

			return
		case codex && p == web.HomePath:
			r.URL.Path = web.OverviewPath
		case codex && p == web.OverviewPath:
			moveTo(w, r, "", web.HomePath)

			return
		case codex && p == "/robots.txt":
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			_, _ = io.WriteString(w, "User-agent: *\nDisallow: /\n")

			return
		case codex && !codexPath(p):
			moveTo(w, r, web.Origin, p)

			return
		case r.Host == learnHost && codexPath(p):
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
