package server

import (
	"encoding/json"
	"encoding/xml"
	"html"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

var (
	canonicalRe = regexp.MustCompile(`<link rel="canonical" href="([^"]*)"`)
	ogURLRe     = regexp.MustCompile(`<meta property="og:url" content="([^"]*)"`)
)

// TestCanonical checks the canonical link and og:url of each page type. A
// request from a Cloud Run host with a tracking parameter still gets the
// production URL without the query.
func TestCanonical(t *testing.T) {
	h := newHandler(t, nil)

	cases := []struct{ path, want string }{
		{"/", "https://learn.keyforge.cards/"},
		{"/?utm_source=x", "https://learn.keyforge.cards/"},
		{"/learn/setup", "https://learn.keyforge.cards/learn/setup"},
		{"/learn/setup?utm_source=x&fbclid=y", "https://learn.keyforge.cards/learn/setup"},
		{"/glossary", "https://codex.keyforge.cards/"},
		{"/glossary?q=taunt&utm_source=x", "https://codex.keyforge.cards/"},
	}

	for _, c := range cases {
		req := httptest.NewRequest(http.MethodGet, c.path, http.NoBody)
		req.Host = "keyforge-learn-abc123-uc.a.run.app"

		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		body := rec.Body.String()

		links := canonicalRe.FindAllStringSubmatch(body, -1)
		if len(links) != 1 || links[0][1] != c.want {
			t.Errorf("GET %s canonical = %v, want %q", c.path, links, c.want)
		}

		og := ogURLRe.FindAllStringSubmatch(body, -1)
		if len(og) != 1 || og[0][1] != c.want {
			t.Errorf("GET %s og:url = %v, want %q", c.path, og, c.want)
		}
	}
}

// TestNotFoundHasNoCanonical checks that an error page has no canonical URL.
func TestNotFoundHasNoCanonical(t *testing.T) {
	h := newHandler(t, nil)

	for _, p := range []string{"/nope", "/learn/nope"} {
		code, body := get(t, h, p)
		if code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", p, code)
		}

		if canonicalRe.MatchString(body) || ogURLRe.MatchString(body) {
			t.Errorf("GET %s has a canonical or og:url", p)
		}
	}
}

// TestSitemap checks that the sitemap is XML with the home page, each
// chapter and the other learn pages. The glossary is on Codex.
func TestSitemap(t *testing.T) {
	rec := httptest.NewRecorder()
	newHandler(
		t,
		nil,
	).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/sitemap.xml", http.NoBody))

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /sitemap.xml = %d", rec.Code)
	}

	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/xml") {
		t.Errorf("Content-Type = %q", ct)
	}

	var set struct {
		URLs []struct {
			Loc     string `xml:"loc"`
			LastMod string `xml:"lastmod"`
		} `xml:"url"`
	}

	if err := xml.Unmarshal(rec.Body.Bytes(), &set); err != nil {
		t.Fatalf("parse sitemap: %v", err)
	}

	got := make([]string, 0, len(set.URLs))

	for _, u := range set.URLs {
		got = append(got, u.Loc)

		if u.LastMod != "" {
			t.Errorf("%s has lastmod %q", u.Loc, u.LastMod)
		}
	}

	want := []string{
		"https://learn.keyforge.cards/",
		"https://learn.keyforge.cards/learn/the-goal",
		"https://learn.keyforge.cards/learn/setup",
		"https://learn.keyforge.cards/learn/your-turn",
		"https://learn.keyforge.cards/learn/cards",
		"https://learn.keyforge.cards/learn/using-cards",
		"https://learn.keyforge.cards/learn/aember",
		"https://learn.keyforge.cards/learn/first-game",
		"https://learn.keyforge.cards/local",
		"https://learn.keyforge.cards/reference",
	}

	if !slices.Equal(got, want) {
		t.Errorf("sitemap URLs = %v, want %v", got, want)
	}
}

// TestRobotsSitemap checks that robots.txt names the sitemap.
func TestRobotsSitemap(t *testing.T) {
	code, body := get(t, newHandler(t, nil), "/robots.txt")
	if code != http.StatusOK {
		t.Fatalf("GET /robots.txt = %d", code)
	}

	if !strings.Contains(body, "\nSitemap: https://learn.keyforge.cards/sitemap.xml\n") {
		t.Errorf("robots.txt has no Sitemap line:\n%s", body)
	}
}

var (
	descRe = regexp.MustCompile(`<meta name="description" content="([^"]*)"`)
	ldRe   = regexp.MustCompile(`<script type="application/ld\+json">([^<]*)</script>`)
)

// TestDescriptions checks that each indexed page has a description of 120
// to 160 characters, so a search engine shows all of it, and that no two
// pages have the same one.
func TestDescriptions(t *testing.T) {
	h := newHandler(t, nil)
	seen := map[string]string{}

	for _, u := range sitemapLocs(t, h) {
		p := strings.TrimPrefix(u, "https://learn.keyforge.cards")
		_, body := get(t, h, p)

		m := descRe.FindStringSubmatch(body)
		if m == nil {
			t.Errorf("GET %s has no description", p)

			continue
		}

		d := html.UnescapeString(m[1])
		if n := utf8.RuneCountInString(d); n < 120 || n > 160 {
			t.Errorf("GET %s description has %d characters: %q", p, n, d)
		}

		if other, ok := seen[d]; ok {
			t.Errorf("GET %s has the description of %s", p, other)
		}

		seen[d] = p
	}
}

// TestBreadcrumbs checks the BreadcrumbList of a chapter: the home page,
// then the chapter, with canonical URLs. Other pages have none.
func TestBreadcrumbs(t *testing.T) {
	h := newHandler(t, nil)
	_, body := get(t, h, "/learn/setup")

	m := ldRe.FindStringSubmatch(body)
	if m == nil {
		t.Fatal("GET /learn/setup has no JSON-LD")
	}

	var ld struct {
		Type  string `json:"@type"`
		Items []struct {
			Position int    `json:"position"`
			Name     string `json:"name"`
			Item     string `json:"item"`
		} `json:"itemListElement"`
	}

	if err := json.Unmarshal([]byte(m[1]), &ld); err != nil {
		t.Fatalf("parse JSON-LD: %v", err)
	}

	if ld.Type != "BreadcrumbList" || len(ld.Items) != 2 ||
		ld.Items[0].Item != "https://learn.keyforge.cards/" ||
		ld.Items[1].Name != "Set up" || ld.Items[1].Position != 2 ||
		ld.Items[1].Item != "https://learn.keyforge.cards/learn/setup" {
		t.Errorf("breadcrumbs = %+v", ld)
	}

	// Every learn page under the home page has breadcrumbs. The home page
	// and the glossary, which is on Codex, have none.
	for p, want := range map[string]bool{
		"/": false, "/glossary": false, "/reference": true, "/local": true,
	} {
		if _, body := get(t, h, p); strings.Contains(body, "BreadcrumbList") != want {
			t.Errorf("GET %s: breadcrumbs %v, want %v", p, !want, want)
		}
	}
}

// sitemapLocs returns the URLs of the sitemap.
func sitemapLocs(t *testing.T, h http.Handler) []string {
	t.Helper()

	_, body := get(t, h, "/sitemap.xml")

	var set struct {
		URLs []struct {
			Loc string `xml:"loc"`
		} `xml:"url"`
	}

	if err := xml.Unmarshal([]byte(body), &set); err != nil {
		t.Fatalf("parse sitemap: %v", err)
	}

	out := make([]string, 0, len(set.URLs))
	for _, u := range set.URLs {
		out = append(out, u.Loc)
	}

	return out
}

// TestHomeWebSite checks that the home page has a WebSite with the glossary
// search as its SearchAction.
func TestHomeWebSite(t *testing.T) {
	_, body := get(t, newHandler(t, nil), "/")
	m := ldRe.FindStringSubmatch(body)
	if m == nil {
		t.Fatal("GET / has no JSON-LD")
	}
	var ld struct {
		Type   string `json:"@type"`
		URL    string `json:"url"`
		Action struct {
			Target string `json:"target"`
		} `json:"potentialAction"`
	}
	if err := json.Unmarshal([]byte(m[1]), &ld); err != nil {
		t.Fatalf("parse JSON-LD: %v", err)
	}
	if ld.Type != "WebSite" || ld.URL != "https://learn.keyforge.cards/" ||
		ld.Action.Target != "https://codex.keyforge.cards/?q={search_term_string}" {
		t.Errorf("JSON-LD = %+v", ld)
	}
}
