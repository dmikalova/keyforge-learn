// Package content holds the guide and the glossary. The guide chapters are
// embedded Markdown written for this site. The glossary comes from the
// published rulings (FromRulings). Until the rulings have the glossary
// rules, it is the embedded KeyForge Master Rulebook (rulebook.md, a copy of
// the conversion in vex/docs) plus a few quick answers (quick.md), which the
// rulings import also reads.
package content

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/renderer/html"
)

//go:embed rulebook.md errata.md quick.md reference.md guide/*.md
var files embed.FS

// The kinds of glossary entry.
const (
	KindRule    = "MRB Glossary"
	KindQuick   = "Getting started"
	KindFAQ     = "MRB General FAQ"
	KindCardFAQ = "MRB Card FAQ"
	// KindFFG is an official FFG ruling outside the rulebook.
	KindFFG    = "FFG Ruling"
	KindTiming = "Timing Chart"
	// KindErrata is an official errata of the rulebook.
	KindErrata = "MRB Errata"
	// KindOpen is an open question that the rulebook does not resolve.
	KindOpen = "Open Question"
)

// Kinds are the kinds of glossary entry in the order of the About text:
// the official rules first.
var Kinds = []string{
	KindRule, KindErrata, KindFAQ, KindCardFAQ, KindTiming, KindFFG,
	KindCommentary, KindOpen, KindQuick,
}

// KindMeaning says what a kind of glossary entry is, for a reader of the
// gallery.
func KindMeaning(kind string) string {
	switch kind {
	case KindRule:
		return "A rule of the Master Rulebook glossary."
	case KindErrata:
		return "An official change to the text of a card."
	case KindFAQ:
		return "A general question of the Master Rulebook FAQ, word for word."
	case KindCardFAQ:
		return "A question about one card from the Master Rulebook FAQ, word for word."
	case KindTiming:
		return "A step of the timing chart of the Master Rulebook."
	case KindFFG:
		return "An official ruling of FFG outside the rulebook, such as an email answer."
	case KindCommentary:
		return "An answer from the community. It is not official."
	case KindOpen:
		return "A game state that the rulebook does not resolve, with each reasonable interpretation."
	case KindQuick:
		return "A short answer for a new player."
	}

	return ""
}

// Entry is one glossary entry.
type Entry struct {
	ID string
	// AltIDs are the IDs of the entry in the rulebook glossary, so that an
	// old link still opens it.
	AltIDs []string
	Title  string
	Kind   string
	// Aliases are extra search words, such as the words a new player uses.
	Aliases string
	HTML    template.HTML
	// Text is the plain text of the body, for search.
	Text string
	// Cards are the cards of the rulings of the entry.
	Cards []EntryCard
	// Rulings are the IDs of the rulings of the entry, for a link from a
	// record to its entry.
	Rulings []string
}

// EntryCard is a card of a glossary entry.
type EntryCard struct {
	ID, Title, Image string
}

// Chapter is one chapter of the guide.
type Chapter struct {
	Slug    string
	Number  int
	Title   string
	Summary string
	// Description is the description of the page for search engines.
	Description string
	HTML        template.HTML
}

// Content is the parsed guide and glossary.
type Content struct {
	Chapters []Chapter
	Entries  []Entry
	// Reference is the one-page quick reference (reference.md).
	Reference template.HTML
	byID      map[string]int
}

// Entry returns the glossary entry with id.
func (c *Content) Entry(id string) (Entry, bool) {
	i, ok := c.byID[id]
	if !ok {
		return Entry{}, false
	}

	return c.Entries[i], true
}

// Chapter returns the guide chapter with slug.
func (c *Content) Chapter(slug string) (int, bool) {
	i := slices.IndexFunc(c.Chapters, func(ch Chapter) bool { return ch.Slug == slug })

	return i, i >= 0
}

// Load parses the embedded content.
func Load() (*Content, error) {
	rb, err := fs.ReadFile(files, "rulebook.md")
	if err != nil {
		return nil, err
	}

	qb, err := fs.ReadFile(files, "quick.md")
	if err != nil {
		return nil, err
	}

	eb, err := fs.ReadFile(files, "errata.md")
	if err != nil {
		return nil, err
	}

	raw := parseQuick(string(qb))
	raw = append(raw, parseRulebook(string(rb))...)
	raw = append(raw, parseRulebook(string(eb))...)

	c := &Content{byID: map[string]int{}}
	titles := map[string]string{}

	for _, r := range raw {
		if _, dup := titles[norm(r.title)]; !dup {
			titles[norm(r.title)] = r.id
		}
	}

	for _, r := range raw {
		id := r.id
		for n := 2; ; n++ {
			if _, taken := c.byID[id]; !taken {
				break
			}

			id = fmt.Sprintf("%s-%d", r.id, n)
		}

		body := linkRelated(r.body, titles)

		h, err := render(body)
		if err != nil {
			return nil, fmt.Errorf("render %s: %w", r.title, err)
		}

		c.byID[id] = len(c.Entries)
		c.Entries = append(c.Entries, Entry{
			ID:      id,
			Title:   r.title,
			Kind:    r.kind,
			Aliases: aliases[id],
			HTML:    h,
			Text:    plain(body),
		})
	}

	chapters, err := loadChapters()
	if err != nil {
		return nil, err
	}

	c.Chapters = chapters

	ref, err := fs.ReadFile(files, "reference.md")
	if err != nil {
		return nil, err
	}

	// The page writes the "# " title itself.
	_, body, _ := strings.Cut(string(ref), "\n")
	if c.Reference, err = render(body); err != nil {
		return nil, fmt.Errorf("render reference.md: %w", err)
	}

	return c, nil
}

// rawEntry is an entry before rendering.
type rawEntry struct {
	id, title, kind, body string
}

// The rulebook sections that become glossary entries, by their "# " heading.
var sectionKinds = map[string]string{
	"GLOSSARY":               KindRule,
	"GENERAL FAQ":            KindFAQ,
	"CARD-SPECIFIC FAQ":      KindCardFAQ,
	"APPENDIX: TIMING CHART": KindTiming,
	"ERRATA":                 KindErrata,
}

// faqIntro starts the paragraph at the end of the errata that introduces
// the FAQ sections. It is not a part of an errata.
const faqIntro = "The following sections provide answers"

// lostLines puts back the rulebook lines that the PDF conversion dropped.
// Without the DRAWING CARDS heading, its text is a part of DRAW BONUS ICON.
var lostLines = strings.NewReplacer(
	"\n\ncard of their deck and add it to their hand.",
	"\n\n## DRAWING CARDS\n\nEach time a player is instructed to draw a card, they take the top "+
		"card of their deck and add it to their hand.",
)

// parseRulebook splits the glossary, the FAQs and the timing chart into
// entries. Each "## " heading is one entry. The timing chart is one entry.
func parseRulebook(src string) []rawEntry {
	var (
		out     []rawEntry
		kind    string
		cur     *rawEntry
		body    strings.Builder
		timing  strings.Builder
		inIntro bool
	)

	flush := func() {
		if cur != nil {
			cur.body = cleanBody(body.String())
			out = append(out, *cur)
			cur = nil
		}

		body.Reset()
	}

	for line := range strings.SplitSeq(lostLines.Replace(src), "\n") {
		if h, ok := strings.CutPrefix(line, "# "); ok {
			flush()

			kind = sectionKinds[strings.TrimSpace(h)]
			inIntro = true

			continue
		}

		if kind == "" {
			continue
		}

		if kind == KindTiming {
			timing.WriteString(line + "\n")

			continue
		}

		// An errata is a "### " heading: a "## " heading is a group of them.
		if kind == KindErrata {
			if strings.HasPrefix(line, "## ") || strings.HasPrefix(line, faqIntro) {
				flush()

				inIntro = true

				continue
			}

			line = strings.Replace(line, "### ", "## ", 1)
		}

		if h, ok := strings.CutPrefix(line, "## "); ok {
			flush()

			inIntro = false
			title := displayTitle(h, kind)
			cur = &rawEntry{id: slug(title), title: title, kind: kind}

			continue
		}

		if !inIntro {
			body.WriteString(line + "\n")
		}
	}

	flush()

	out = withInlineRules(out)

	if timing.Len() > 0 {
		out = append(out, rawEntry{
			id:    "timing-chart",
			title: "Timing Chart",
			kind:  KindTiming,
			body:  cleanBody(timing.String()),
		})
	}

	return out
}

// inlineRules are rules that the rulebook glossary writes as a paragraph of
// another entry, such as "First Turn Rule: …" in FIRST PLAYER. Each also gets
// a glossary entry of its own.
var inlineRules = []string{"First Turn Rule"}

// withInlineRules adds an entry after the entry that holds each inline rule.
// The holding entry keeps the paragraph.
func withInlineRules(entries []rawEntry) []rawEntry {
	out := make([]rawEntry, 0, len(entries))

	for _, e := range entries {
		out = append(out, e)

		if e.kind != KindRule {
			continue
		}

		for _, name := range inlineRules {
			for para := range strings.SplitSeq(e.body, "\n\n") {
				if text, ok := strings.CutPrefix(strings.TrimSpace(para), name+": "); ok {
					out = append(
						out,
						rawEntry{id: slug(name), title: name, kind: KindRule, body: text + "\n"},
					)
				}
			}
		}
	}

	return out
}

// parseQuick reads quick.md: each "## " heading is one quick answer.
func parseQuick(src string) []rawEntry {
	var (
		out  []rawEntry
		cur  *rawEntry
		body strings.Builder
	)

	flush := func() {
		if cur != nil {
			cur.body = strings.TrimSpace(body.String()) + "\n"
			out = append(out, *cur)
		}

		body.Reset()
	}

	for line := range strings.SplitSeq(src, "\n") {
		if h, ok := strings.CutPrefix(line, "## "); ok {
			flush()

			t := strings.TrimSpace(h)
			cur = &rawEntry{id: slug(t), title: t, kind: KindQuick}

			continue
		}

		if cur != nil {
			body.WriteString(line + "\n")
		}
	}

	flush()

	return out
}

var (
	// cardNumber is a collector number that the PDF conversion left after a
	// card name, as in "Mimicry 328".
	cardNumber = regexp.MustCompile(`(\p{Lu}[\p{L}!'’-]*) \d{3}\b`)
	// image is a rulebook image with the caption line after it.
	image = regexp.MustCompile(
		`!\[[^\]]*\]\(keyforge-master-rulebook-images/_?([a-zA-Z0-9_]+)\.jpe?g\)\n*(?:_[^\n]*_\n)?`,
	)
	// anchor is a link to a rulebook heading.
	anchor = regexp.MustCompile(`\]\(#([a-z0-9-]+)\)`)
)

// cleanBody fixes the conversion leftovers of one entry body.
func cleanBody(b string) string {
	b = strings.TrimSpace(b) + "\n"
	b = cardNumber.ReplaceAllString(b, "$1")
	b = image.ReplaceAllStringFunc(b, func(m string) string {
		return rulebookImages[image.FindStringSubmatch(m)[1]]
	})
	b = anchor.ReplaceAllStringFunc(b, func(m string) string {
		id := anchor.FindStringSubmatch(m)[1]
		if to, ok := guideAnchors[id]; ok {
			return "](" + to + ")"
		}

		return "](/glossary#" + id + ")"
	})

	// The entry title is the page's heading, so the body's headings go one
	// level down.
	lines := strings.Split(b, "\n")
	for i, l := range lines {
		if strings.HasPrefix(l, "#") {
			lines[i] = "###" + strings.TrimLeft(l, "#")
		}
	}

	return strings.Join(lines, "\n")
}

// guideAnchors send rulebook links to the rules outside the glossary to the
// guide chapter that covers them.
var guideAnchors = map[string]string{
	"game-setup":    "/learn/setup",
	"turn-sequence": "/learn/your-turn",
	"card-anatomy":  "/learn/cards",
}

// related is a "Related Topics:" line.
var related = regexp.MustCompile(`(?m)^\**Related Topics?:?\**:?\s*(.*)$`)

// linkRelated turns the names on a "Related Topics:" line into links.
func linkRelated(body string, titles map[string]string) string {
	return related.ReplaceAllStringFunc(body, func(line string) string {
		names := related.FindStringSubmatch(line)[1]

		var links []string

		for n := range strings.SplitSeq(names, ",") {
			n = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(n), "."))
			if n == "" {
				continue
			}

			if id, ok := titles[norm(n)]; ok {
				links = append(links, "["+n+"](#"+id+")")
			} else {
				links = append(links, n)
			}
		}

		return "**Related:** " + strings.Join(links, ", ")
	})
}

// small are the words that stay lower case in a title.
var small = map[string]bool{
	"a": true, "an": true, "and": true, "as": true, "at": true, "between": true,
	"for": true, "in": true, "of": true, "or": true,
	"the": true, "to": true, "via": true, "with": true,
}

// displayTitle turns an all-caps glossary heading into title case. The FAQ
// headings are already in title case.
func displayTitle(h, kind string) string {
	h = strings.TrimSpace(h)
	if kind != KindRule && kind != KindTiming {
		return cardNumber.ReplaceAllString(h, "$1")
	}

	words := strings.Fields(strings.ToLower(h))
	for i, w := range words {
		if i > 0 && small[w] {
			continue
		}

		words[i] = upperFirst(w)
	}

	return strings.Join(words, " ")
}

// upperFirst capitalizes the first letter of w, after any quote or bracket,
// and each part after a slash or a hyphen.
func upperFirst(w string) string {
	r := []rune(w)
	start := true

	for i, c := range r {
		switch {
		case c == '/' || c == '-' || c == '(':
			start = true
		case start && (c >= 'a' && c <= 'z' || c == 'æ'):
			r[i] = unicode.ToUpper(c)
			start = false
		case c != '"' && c != '“':
			start = false
		}
	}

	return string(r)
}

// slug makes the anchor of a title, the same way as the rulebook's own
// anchors: lower case, spaces to hyphens, other punctuation dropped.
func slug(title string) string {
	var b strings.Builder

	for _, c := range strings.ToLower(title) {
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9':
			b.WriteRune(c)
		case c == 'æ':
			b.WriteString("æ")
		case c == ' ' || c == '-' || c == '/':
			b.WriteByte('-')
		case c > 127 && (c >= 'à' && c <= 'ÿ' || c >= 'Ā' && c <= 'ž'):
			b.WriteRune(c)
		}
	}

	s := strings.Trim(b.String(), "-")
	for strings.Contains(s, "--") {
		s = strings.ReplaceAll(s, "--", "-")
	}

	return s
}

// norm is the lookup key of a title for "Related Topics" links.
func norm(t string) string {
	t = strings.ToLower(t)
	t = strings.NewReplacer(`"`, "", "“", "", "”", "", ":", "").Replace(t)

	return strings.Join(strings.Fields(t), " ")
}

var md = goldmark.New(
	goldmark.WithExtensions(extension.Table, extension.Typographer),
	goldmark.WithRendererOptions(html.WithUnsafe()),
)

// render turns Markdown into HTML. The Markdown is this repository's own
// files, so raw HTML in it is trusted.
func render(src string) (template.HTML, error) {
	var buf bytes.Buffer
	if err := md.Convert([]byte(src), &buf); err != nil {
		return "", err
	}

	return template.HTML(MarkExternal(buf.String())), nil
}

var (
	mdLink   = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
	mdMarks  = regexp.MustCompile("[*_`>#]+")
	mdSpaces = regexp.MustCompile(`\s+`)
)

// plain is the text of Markdown without its marks.
func plain(src string) string {
	s := mdLink.ReplaceAllString(src, "$1")
	s = mdMarks.ReplaceAllString(s, " ")

	return strings.TrimSpace(mdSpaces.ReplaceAllString(s, " "))
}

// loadChapters reads the guide chapters. A chapter file is named
// NN-slug.md. Its first line is "# Title". Its second paragraph, after a
// "> " marker, is the summary: the home page and the chapter show it, and it
// is the description of the page for search engines.
func loadChapters() ([]Chapter, error) {
	names, err := fs.Glob(files, "guide/*.md")
	if err != nil {
		return nil, err
	}

	slices.Sort(names)

	out := make([]Chapter, 0, len(names))

	for i, name := range names {
		b, err := fs.ReadFile(files, name)
		if err != nil {
			return nil, err
		}

		base := strings.TrimSuffix(path.Base(name), ".md")

		_, s, ok := strings.Cut(base, "-")
		if !ok {
			return nil, fmt.Errorf("%s: the name is not NN-slug.md", name)
		}

		title, rest, ok := strings.Cut(string(b), "\n")
		if !ok || !strings.HasPrefix(title, "# ") {
			return nil, fmt.Errorf("%s: the first line is not a # title", name)
		}

		rest = strings.TrimSpace(rest)

		summary, rest, _ := strings.Cut(rest, "\n\n")
		if !strings.HasPrefix(summary, "> ") {
			return nil, fmt.Errorf("%s: the second paragraph is not a > summary", name)
		}

		summary = strings.Join(strings.Fields(strings.ReplaceAll(summary, "\n> ", " ")[2:]), " ")

		h, err := render(rest)
		if err != nil {
			return nil, fmt.Errorf("render %s: %w", name, err)
		}

		out = append(out, Chapter{
			Slug:        s,
			Number:      i + 1,
			Title:       strings.TrimPrefix(title, "# "),
			Summary:     summary,
			Description: summary,
			HTML:        h,
		})
	}

	return out, nil
}

// rulebookImages replace the images of the PDF conversion with live
// equivalents: the shared token art and real card images (web.Expand). An
// image that is not here is dropped.
var rulebookImages = map[string]string{
	"page_9_Picture_51": `<kf-icon name="token/chain-tracker" alt="The chain tracker" size="large"></kf-icon>` + "\n\n",
	"page_20_Picture_4": `<kf-ready card="pandulftheprovoker-sanctum"></kf-ready>` + "\n\n",
}
