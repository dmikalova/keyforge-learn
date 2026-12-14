package rulings

import (
	"net/url"
	"strings"
)

// AAPage is an Archon Arcana page that the import reads and the export
// writes back.
type AAPage struct {
	// Key is the import key prefix, such as "aa-faq".
	Key string
	// Title is the wiki title of the page.
	Title string
	// Name is the page name for people.
	Name string
	// Kind is the kind of each ruling of the page.
	Kind string
	// Heading is the section heading above a new ruling.
	Heading string
	// File is the page source in keyforge-data sources/rulings.
	File string
}

// AAPages are the Archon Arcana pages of the rulings, in import order.
var AAPages = []AAPage{
	{PageFAQ, "CardData:FAQ", "FAQ", KindFAQ, "FAQ", "archon-arcana-faqs.wiki"},
	{
		PageFFG,
		"CardData:FFGRuling",
		"FFG rulings",
		KindRuling,
		"Ruling",
		"archon-arcana-ffg-rulings.wiki",
	},
	{
		PageCommentary, "CardData:Commentary", "Card commentary", KindCommentary, "Comment",
		"archon-arcana-card-commentary.wiki",
	},
}

// PageByKey returns the page of an import key prefix.
func PageByKey(key string) (AAPage, bool) {
	for _, p := range AAPages {
		if p.Key == key {
			return p, true
		}
	}

	return AAPage{}, false
}

const aaBase = "https://www.archonarcana.com/"

// URL is the address of the page on Archon Arcana.
func (p AAPage) URL() string { return WikiURL(p.Title) }

// WikiURL is the address of a page of Archon Arcana by its title, such as
// a card title.
func WikiURL(title string) string {
	return aaBase + "wiki/" + url.PathEscape(strings.ReplaceAll(title, " ", "_"))
}

// RawURL is the address of the wikitext of the page. The wiki host lets a
// script read it.
func (p AAPage) RawURL() string { return p.URL() + "?action=raw" }

// EditURL is the address of the source editor of the page.
func (p AAPage) EditURL() string {
	return aaBase + "index.php?" + url.Values{"title": {p.Title}, "action": {"edit"}}.Encode()
}

// ExportParts splits the rulings of a page kind for Export. A published or
// withdrawn ruling of the page replaces its block. A draft or a ruling in
// review keeps the block of the import, because its newest revision is not
// published. A published ruling from outside the AA pages, such as the
// unofficial rulings sheet, is new on the page.
func ExportParts(p AAPage, list []Ruling) (byIndex map[int]Content, added []Content) {
	byIndex = map[int]Content{}

	for _, r := range list {
		if r.Kind != p.Kind {
			continue
		}

		prefix, n, _ := strings.Cut(r.ImportKey, ":")
		if _, onPage := PageByKey(prefix); !onPage {
			if r.Status == StatusPublished {
				added = append(added, r.Latest.Content)
			}

			continue
		}

		if prefix != p.Key || !importOwned(r.Status) {
			continue
		}

		if i, ok := atoi(n); ok {
			byIndex[i] = r.Latest.Content
		}
	}

	return byIndex, added
}

// Export returns the page source with the newest content of each ruling.
// A block keeps its exact text when its content did not change, so a diff
// on the wiki shows only the real changes. New rulings go at the end, each
// under the page heading. Changed counts the blocks that differ.
func Export(source string, p AAPage, byIndex map[int]Content, added []Content) (string, int) {
	var (
		b       strings.Builder
		last    int
		changed int
	)

	for i, sp := range ruleDataSpans(source) {
		c, ok := byIndex[i]
		if !ok {
			continue
		}

		if sameWikitext(fields(source[sp[0]+len("{{RuleData"):sp[1]-2]), c) {
			continue
		}

		b.WriteString(source[last:sp[0]])
		b.WriteString(c.Wikitext())

		last = sp[1]
		changed++
	}

	b.WriteString(source[last:])

	out := b.String()
	if len(added) > 0 {
		out = strings.TrimRight(out, "\n") + "\n"
		for _, c := range added {
			out += "\n==" + p.Heading + "==\n" + c.Wikitext() + "\n"
		}
	}

	return out, changed
}

// Wikitext is the content as a {{RuleData}} template.
func (c Content) Wikitext() string {
	text := c.Answer
	if c.Question != "" {
		text = c.Question + "//" + c.Answer
	}

	return "{{RuleData\n|RulesText=" + text + "\n|RulesType=" + c.AAType + "\n|RulesDate=" + c.DateRaw +
		"\n|RulesSource=" + c.AASource + "\n|RulesPages=" + c.AAPages +
		"\n|RulesOption1=" + c.AAOption1 + "\n}}"
}

// sameWikitext reports whether a block of the page holds the content. It
// ignores the cards, which the import derives.
func sameWikitext(rd RuleData, c Content) bool {
	q, a := rd.QuestionAnswer()

	return q == c.Question && a == c.Answer && rd.Type == c.AAType && rd.Date == c.DateRaw &&
		rd.Source == c.AASource && rd.Pages == c.AAPages && rd.Option1 == c.AAOption1
}

// ruleDataSpans returns the start and the end of each {{RuleData}} template
// outside <noinclude>, in the order of ParseRuleData.
func ruleDataSpans(page string) [][2]int {
	skip := noinclude.FindAllStringIndex(page, -1)

	var out [][2]int

	for i := 0; i < len(page); {
		j := strings.Index(page[i:], "{{RuleData")
		if j < 0 {
			break
		}

		start := i + j
		if end, ok := within(skip, start); ok {
			i = end

			continue
		}

		end := closing(page, start)
		if end < 0 {
			break
		}

		out = append(out, [2]int{start, end})
		i = end
	}

	return out
}

// within returns the end of the span that holds pos.
func within(spans [][]int, pos int) (int, bool) {
	for _, s := range spans {
		if pos >= s[0] && pos < s[1] {
			return s[1], true
		}
	}

	return 0, false
}

func atoi(s string) (int, bool) {
	if s == "" {
		return 0, false
	}

	n := 0

	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, false
		}

		n = n*10 + int(r-'0')
	}

	return n, true
}
