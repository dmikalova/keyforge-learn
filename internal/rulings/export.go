package rulings

import (
	"fmt"
	"net/url"
	"strings"
)

// AAPage is an Archon Arcana page that the import reads and the export
// writes back.
type AAPage struct {
	// Key is the Archon Arcana key of the page, such as "aa-faq". The
	// saved page source and the export address use it.
	Key string
	// Record is the record prefix of the import keys of its blocks, such as
	// "mrb-faq".
	Record string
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
	{PageFAQ, KeyFAQ, "CardData:FAQ", "FAQ", KindFAQ, "FAQ", "archon-arcana-faqs.wiki"},
	{
		PageFFG,
		KeyRuling,
		"CardData:FFGRuling",
		"FFG rulings",
		KindRuling,
		"Ruling",
		"archon-arcana-ffg-rulings.wiki",
	},
	{
		PageCommentary,
		KeyCommentary,
		"CardData:Commentary",
		"Card commentary",
		KindCommentary,
		"Comment",
		"archon-arcana-card-commentary.wiki",
	},
}

// PageByRecord returns the page of a record prefix.
func PageByRecord(prefix string) (AAPage, bool) {
	for _, p := range AAPages {
		if p.Record == prefix {
			return p, true
		}
	}

	return AAPage{}, false
}

// PageByKey returns the page of an Archon Arcana page key.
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

// PageURL is the address of a wiki link target, which can name a section,
// such as "Crucible_Cast#Episode_4".
func PageURL(target string) string {
	page, section, ok := strings.Cut(target, "#")
	if !ok {
		return WikiURL(page)
	}

	return WikiURL(page) + "#" + url.PathEscape(strings.ReplaceAll(section, " ", "_"))
}

// RawURL is the address of the wikitext of the page. The wiki host lets a
// script read it.
func (p AAPage) RawURL() string { return p.URL() + "?action=raw" }

// AAVersion is the MediaWiki version in the script path of Archon Arcana,
// such as /w143 for MediaWiki 1.43. An upgrade moves the script path.
const AAVersion = 143

// EditURL is the address of the source editor of the page. The editor is
// under the script path: /index.php sends the reader to the main page.
func (p AAPage) EditURL() string {
	return fmt.Sprintf("%sw%d/index.php?", aaBase, AAVersion) + url.Values{
		"title": {strings.ReplaceAll(p.Title, " ", "_")}, "action": {"edit"},
	}.Encode()
}

// exportRulings returns the rulings of the page by block index, the
// published rulings that are new on the page, and the published rulings
// whose block is gone from the page.
func exportRulings(p AAPage, list []Ruling) (byIndex map[int]Ruling, added, gone []Ruling) {
	byIndex = map[int]Ruling{}

	for i := range list {
		r := &list[i]

		if r.Kind != p.Kind {
			continue
		}

		prefix, n, _ := strings.Cut(r.ImportKey, ":")
		// A ruling whose block is gone can link to a block with its text
		// again, but the export does not add it back: Archon Arcana removed
		// it.
		if prefix == p.Record && strings.HasPrefix(n, "gone:") {
			if r.Status == StatusPublished {
				gone = append(gone, *r)
			}

			continue
		}

		if _, onPage := PageByRecord(prefix); !onPage {
			if r.Status == StatusPublished {
				added = append(added, *r)
			}

			continue
		}

		if prefix != p.Record || (!importOwned(r.Status) && !Removed(r.Status)) {
			continue
		}

		if i, ok := atoi(n); ok {
			byIndex[i] = *r
		}
	}

	return byIndex, added, gone
}

// HasBlock reports whether a ruling has a block on an Archon Arcana page: a
// key of a page that is not gone.
func HasBlock(r Ruling) bool {
	page, n, _ := strings.Cut(r.ImportKey, ":")
	_, onPage := PageByRecord(page)

	return onPage && !strings.HasPrefix(n, "gone:")
}

// Removed reports whether the review removed a ruling of the status, so
// that the lists hide it and the export removes its block.
func Removed(status string) bool {
	return status == StatusDeleted || status == StatusDuplicate
}

// Wikitext is the content as a {{RuleData}} template.
func (c Content) Wikitext() string {
	text := c.Answer
	if c.Question != "" {
		text = c.Question + "//" + c.Answer
	}

	return "{{RuleData\n|RulesText=" + text + "\n|RulesType=" + c.AAType + "\n|RulesDate=" + c.DateRaw +
		"\n|RulesSource=" + FileLinks(
		c.AASource,
	) + "\n|RulesPages=" + c.AAPages +
		"\n|RulesOption1=" + c.AAOption1 + "\n}}"
}

// sameWikitext reports whether a block of the page holds the content. It
// ignores the cards, which the import derives.
func sameWikitext(rd RuleData, c Content) bool {
	q, a := rd.QuestionAnswer()

	return sameText(q, c.Question) && sameText(a, c.Answer) && rd.Type == c.AAType &&
		rd.Date == c.DateRaw &&
		rd.Source == FileLinks(c.AASource) &&
		rd.Pages == c.AAPages &&
		rd.Option1 == c.AAOption1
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
