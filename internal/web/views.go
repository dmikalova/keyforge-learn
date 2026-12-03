package web

import (
	"strings"

	"github.com/dmikalova/keyforge-learn/internal/content"
)

// PageView is what every page needs for its shell.
type PageView struct {
	Title       string
	Description string
	// Base is the scheme and host the client used, for the Open Graph image.
	// Path is the page's path.
	Base string
	Path string
	// Canonical is the canonical URL of the page and its og:url. It is empty
	// on an error page.
	Canonical string
	// Section marks the current part of the site in the header: "learn" or
	// "glossary".
	Section string
	// Query is the glossary search from the URL.
	Query string
	// Feedback shows the feedback button.
	Feedback bool
}

// Origin is the scheme and host of the production site. A canonical URL
// always uses it, never the request host: a Cloud Run host must not leak.
const Origin = "https://learn.keyforge.cards"

// Canonical returns the canonical URL of a routed path. No query parameter
// picks the content of a page, so the URL has no query.
func Canonical(path string) string {
	return Origin + path
}

// KindCount is one filter chip of the glossary.
type KindCount struct {
	Kind  string
	Count int
}

// KindCounts counts the entries of each kind, in a fixed order.
func KindCounts(entries []content.Entry) []KindCount {
	order := []string{
		content.KindQuick,
		content.KindRule,
		content.KindFAQ,
		content.KindCardFAQ,
		content.KindTiming,
	}
	n := map[string]int{}

	for _, e := range entries {
		n[e.Kind]++
	}

	out := make([]KindCount, 0, len(order))

	for _, k := range order {
		if n[k] > 0 {
			out = append(out, KindCount{Kind: k, Count: n[k]})
		}
	}

	return out
}

// kindClass is the CSS class of a kind tag.
func kindClass(kind string) string {
	return "tag-" + strings.ReplaceAll(strings.ToLower(kind), " ", "-")
}

// ariaCurrent is the aria-current value of a navigation link.
func ariaCurrent(on bool) string {
	if on {
		return "page"
	}

	return "false"
}
