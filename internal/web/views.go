package web

import (
	"strings"

	"github.com/dmikalova/keyforge-learn/internal/content"
)

// PageView is what every page needs for its shell.
type PageView struct {
	Title       string
	Description string
	// Base is the scheme and host, Path the page's path, for the canonical
	// and Open Graph URLs.
	Base string
	Path string
	// Section marks the current part of the site in the header: "learn" or
	// "glossary".
	Section string
	// Query is the glossary search from the URL.
	Query string
	// Feedback shows the feedback button.
	Feedback bool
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
