package rulings

import (
	"regexp"
	"strings"
)

// sourceSep is the separator of two sources in RulesSource, as Archon
// Arcana writes it.
const sourceSep = "•"

var (
	// typedLink is a source as people type it: a title and a link in
	// parentheses, such as "Issue #34 (https://example.com/34)".
	typedLink = regexp.MustCompile(`^(.*?)\s*\((https?://[^\s)]+)\)$`)
	bareURL   = regexp.MustCompile(`^https?://\S+$`)
	// setRef is a card number after a card name in the rulebook text, such
	// as "(CotA 323)".
	setRef = regexp.MustCompile(
		`(?i)\s*\((?:cota|aoa|wc|mm|dt|woe|gr|as|toc|momu|dm|pv|dis|cc|vm\d*)\s*#?\d{1,3}\)`)
)

// SourceLink is one source of a ruling: a title, and a URL for a link.
type SourceLink struct {
	Title string `json:"title"`
	URL   string `json:"url,omitempty"`
}

// SourceWiki turns a source as people type it into RulesSource wikitext.
// Commas and • split the sources. "Title (https://…)" and a bare URL
// become links. Wikitext such as [[Page]] or [https://… Title] stays.
func SourceWiki(typed string) string {
	parts := splitSources(typed)
	out := make([]string, 0, len(parts))

	for _, p := range parts {
		switch {
		case bareURL.MatchString(p):
			out = append(out, "["+p+"]")
		case typedLink.MatchString(p):
			m := typedLink.FindStringSubmatch(p)
			out = append(out, "["+m[2]+" "+m[1]+"]")
		default:
			out = append(out, p)
		}
	}

	return strings.Join(out, sourceSep)
}

// SourceText turns RulesSource wikitext into the form people type, so that
// SourceWiki gives the same wikitext back.
func SourceText(wiki string) string {
	parts := splitSources(wiki)
	for i, p := range parts {
		m := extLink.FindStringSubmatch(p)

		switch {
		case m == nil || m[0] != p || strings.ContainsAny(m[2], ",•"):
			// A title with a comma stays wikitext, so that it stays one source.
		case m[2] == "":
			parts[i] = m[1]
		default:
			parts[i] = m[2] + " (" + m[1] + ")"
		}
	}

	return strings.Join(parts, ", ")
}

// SourceLinks are the sources of RulesSource wikitext as plain titles and
// link URLs.
func SourceLinks(wiki string) []SourceLink {
	parts := splitSources(wiki)
	out := make([]SourceLink, 0, len(parts))

	for _, p := range parts {
		if m := extLink.FindStringSubmatch(p); m != nil && m[0] == p {
			out = append(out, SourceLink{Title: cmpOr(Plain(m[2]), m[1]), URL: m[1]})

			continue
		}

		if t := Plain(p); t != "" {
			out = append(out, SourceLink{Title: t})
		}
	}

	return out
}

// SourceRef is one source of RulesSource wikitext: a link to an Archon
// Arcana page, an external link or plain text.
type SourceRef struct {
	// Page is the title of a page link, such as Upgrades for [[Upgrades]].
	Page string
	URL  string
	Text string
	// Raw is the wikitext of the source.
	Raw string
}

// SourceRefs are the sources of RulesSource wikitext, each as it is
// written.
func SourceRefs(wiki string) []SourceRef {
	parts := splitSources(wiki)
	out := make([]SourceRef, 0, len(parts))

	for _, p := range parts {
		if m := wikiLink.FindStringSubmatch(p); m != nil && m[0] == p {
			page := strings.TrimSpace(m[1])
			out = append(
				out,
				SourceRef{Page: page, Text: cmpOr(strings.TrimSpace(m[2]), page), Raw: p},
			)

			continue
		}

		if m := extLink.FindStringSubmatch(p); m != nil && m[0] == p {
			out = append(out, SourceRef{URL: m[1], Text: cmpOr(Plain(m[2]), m[1]), Raw: p})

			continue
		}

		if t := Plain(p); t != "" {
			out = append(out, SourceRef{Text: t, Raw: p})
		}
	}

	return out
}

// MergeSources joins two RulesSource values: the sources of a, then each
// source of b that a does not have. Two sources are the same if they link
// the same URL, or have the same text.
func MergeSources(a, b string) string {
	parts := splitSources(a)
	seen := map[string]bool{}

	for _, p := range parts {
		seen[sourceID(p)] = true
	}

	for _, p := range splitSources(b) {
		if id := sourceID(p); !seen[id] {
			seen[id] = true

			parts = append(parts, p)
		}
	}

	return strings.Join(parts, sourceSep)
}

// sourceID is the URL of a linked source, or its plain text in lower case.
func sourceID(p string) string {
	if m := extLink.FindStringSubmatch(p); m != nil && m[0] == p {
		return strings.TrimRight(m[1], "/")
	}

	return strings.ToLower(strings.Join(strings.Fields(Plain(p)), " "))
}

// WithoutSetRefs removes the card numbers such as "(CotA 323)" that some
// rulebook entries put after a card name.
func WithoutSetRefs(s string) string {
	return setRef.ReplaceAllString(s, "")
}

// splitSources splits sources at • and at commas outside brackets and
// parentheses, so that a comma in a link title stays.
func splitSources(s string) []string {
	var (
		out   []string
		depth int
		cur   strings.Builder
	)

	flush := func() {
		if t := strings.TrimSpace(cur.String()); t != "" {
			out = append(out, t)
		}

		cur.Reset()
	}

	for _, r := range s {
		switch {
		case r == '[' || r == '(':
			depth++
		case (r == ']' || r == ')') && depth > 0:
			depth--
		case r == '•' || (r == ',' && depth == 0):
			flush()

			continue
		}

		cur.WriteRune(r)
	}

	flush()

	return out
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}

	return b
}
