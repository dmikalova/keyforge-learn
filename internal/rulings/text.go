package rulings

import (
	"regexp"
	"strings"
)

var (
	wikiLink = regexp.MustCompile(`\[\[([^\]|]*)(?:\|([^\]]*))?\]\]`)
	extLink  = regexp.MustCompile(`\[(https?://[^\s\]]+)(?:\s+([^\]]*))?\]`)
	emphasis = regexp.MustCompile(`'{2,3}`)
	breakTag = regexp.MustCompile(`(?i)<\s*(br|/p|p)\s*/?>`)
	htmlTag  = regexp.MustCompile(`</?[a-zA-Z][^>]*>`)
	// refTag is a footnote, as MediaWiki writes it. A named ref that only
	// repeats another (<ref name="x" />) has no text and goes away.
	refTag        = regexp.MustCompile(`(?is)<ref(?:\s[^>]*)?>(.*?)</ref>`)
	refRepeat     = regexp.MustCompile(`(?i)<ref\s[^>]*/>`)
	referencesTag = regexp.MustCompile(`(?i)<references\s*/?>`)
	templates     = strings.NewReplacer(
		"{{Aember}}", "Æ", "{{aember}}", "Æ",
		// The other bonus icons read as their word, after the number.
		"{{Damage}}", " damage", "{{damage}}", " damage", "{{Draw}}", " draw", "{{draw}}", " draw",
		"{{Capture}}", " capture", "{{capture}}", " capture",
		"{{Discard}}", " discard", "{{discard}}", " discard",
		"{{House No Bg|House=", "",
	)
	manyLines = regexp.MustCompile(`\n{3,}`)
)

// Plain returns the text of wikitext for reading: link text, no emphasis
// marks and no HTML tags. An external link keeps its URL in brackets.
func Plain(wikitext string) string {
	s := refTag.ReplaceAllString(wikitext, " ($1)")
	s = templates.Replace(s)
	s = wikiLink.ReplaceAllStringFunc(s, func(m string) string {
		p := wikiLink.FindStringSubmatch(m)
		if p[2] != "" {
			return p[2]
		}

		return p[1]
	})
	s = extLink.ReplaceAllStringFunc(s, func(m string) string {
		p := extLink.FindStringSubmatch(m)
		if p[2] == "" {
			return p[1]
		}

		return p[2] + " (" + p[1] + ")"
	})
	s = emphasis.ReplaceAllString(s, "")
	s = breakTag.ReplaceAllString(s, "\n")
	s = htmlTag.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "}}", "")
	s = manyLines.ReplaceAllString(s, "\n\n")

	return strings.TrimSpace(s)
}

// sameText reports whether two texts differ at most in the spaces at the
// ends of their lines. The wiki shows such texts the same.
func sameText(a, b string) bool {
	return a == b || trimLineEnds(a) == trimLineEnds(b)
}

func trimLineEnds(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " \t\r")
	}

	return strings.Join(lines, "\n")
}
