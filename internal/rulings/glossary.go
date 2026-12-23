package rulings

import (
	"regexp"
	"strings"
)

// PageGlossary is the Archon Arcana key prefix of a glossary page, such as
// aa-glossary:Ward. The saved page sources use it.
const PageGlossary = "aa-glossary"

// FeedKind reports whether the rulings feed has rulings of the kind. The
// glossary kinds are not rulings of a card.
func FeedKind(kind string) bool {
	return kind == KindFAQ || kind == KindRuling || kind == KindCommentary
}

// GlossaryFile is the file of the Archon Arcana glossary pages in the
// sources/rulings folder of keyforge-data.
const GlossaryFile = "archon-arcana-glossary.json"

// TimingChart is the Archon Arcana page of the timing chart.
const TimingChart = "Timing Chart"

// MBRVersion is the master rulebook that the embedded rulebook text is.
const MBRVersion = "Master Rulebook v18.4"

// drafted is the similarity under which the rulebook text of a rule becomes
// a draft to review: below it the two texts say different things.
const drafted = 0.9

// GlossaryPage is one Archon Arcana page of the glossary.
type GlossaryPage struct {
	Title string `json:"title"`
	Text  string `json:"text"`
	// Section is the labeled section of another page that the page shows
	// with {{#lst}}, such as the forge section of the Rules page.
	Section *PageSection `json:"section,omitempty"`
}

// PageSection is a labeled section of a page: <section begin=x />.
type PageSection struct {
	Page string `json:"page"`
	Name string `json:"name"`
	Text string `json:"text"`
}

// Body is the text of the rule of a page: the section that it shows, or
// its own body.
func (p GlossaryPage) Body() string {
	if p.Section != nil {
		return strings.TrimSpace(p.Section.Text)
	}

	return PageBody(p.Text)
}

// SectionPrefix starts the key of a saved section source.
const SectionPrefix = "aa-section:"

// SectionKey is the key of the saved source of a labeled section.
func SectionKey(page, name string) string { return SectionPrefix + page + "#" + name }

// lstCall is a labeled section transclusion: {{#lst:Page|section}}.
var lstCall = regexp.MustCompile(`\{\{#lst:([^|}]+)\|([^}]+)\}\}`)

// ShownSection is the page and the section that a page source shows with
// {{#lst}}, or false.
func ShownSection(source string) (page, name string, ok bool) {
	m := lstCall.FindStringSubmatch(source)
	if m == nil {
		return "", "", false
	}

	return strings.TrimSpace(m[1]), strings.TrimSpace(m[2]), true
}

// MBREntry is one entry of the master rulebook or a quick answer, with its
// body in Markdown.
type MBREntry struct {
	// ID is the anchor of the entry on the glossary page.
	ID    string
	Title string
	// Kind is KindRule, KindTiming, KindQuick, KindErrata, or KindFAQ for a
	// FAQ heading.
	Kind string
	// Section is the FAQ section of a FAQ heading.
	Section string
	Body    string
}

// mbrAliases are the Archon Arcana pages of the rulebook glossary entries
// that have another name there, by the normalized rulebook title.
var mbrAliases = map[string]string{
	"ability, card ability":                       "Ability",
	"as if it were yours/as if you controlled it": "As if it were yours",
	"chain bidding (optional rule)":               "Chain bidding",
	"chain handicap (optional rule)":              "Chain Handicap",
	"cost, at current cost":                       "Cost",
	"exhaust, exhausted":                          "Exhausted",
	"if you do and in order to":                   `"If You Do"`,
	"power counter +1, power status card":         "Power Counter +1",
	"preceding, repeat the preceding":             "Preceding",
	"using cards via other card abilities":        "Using Cards Via Other Abilities",
	"x":                                           "X (value)",
}

// NormTitle is the comparison key of a glossary title: lower case, without
// quotes or colons.
func NormTitle(t string) string {
	t = strings.ToLower(t)
	t = strings.NewReplacer(`"`, "", "“", "", "”", "", ":", "").Replace(t)

	return strings.Join(strings.Fields(t), " ")
}

// AAPageOf returns the Archon Arcana page of a rulebook entry, or "" if
// pages has none.
func AAPageOf(e MBREntry, pages map[string]string) string {
	if e.Kind == KindTiming {
		return pages[NormTitle(TimingChart)]
	}

	if p, ok := mbrAliases[NormTitle(e.Title)]; ok {
		return pages[NormTitle(p)]
	}

	return pages[NormTitle(e.Title)]
}

// PageAliases are Archon Arcana redirect pages that sources link, by the
// glossary title that the redirect leads to. The AA API gives the
// redirects (action=query&redirects=1).
var PageAliases = map[string]string{
	"Action ability":   `"Action:" Ability`,
	"Cannot vs Must":   "Cannot",
	"Constant ability": "Constant Abilities",
	"Control":          "Control and Ownership",
	"Play (step)":      "Playing Cards",
	"Play: (ability)":  `"Play" Abilities`,
}

// mbrSections are the Archon Arcana pages of the rulebook sections outside
// the glossary that a glossary entry points to, by the normalized title.
var mbrSections = map[string]string{
	"turn sequence": "Turn",
}

// mdSeeOnly is a rulebook entry that only points to another entry.
var mdSeeOnly = regexp.MustCompile(`^See \[([^\]]+)\]\([^)]*\)\.?$`)

// CrossRefPattern matches the text of a ruling that only points to an
// Archon Arcana page. Go and Postgres read it the same way.
const CrossRefPattern = `^\s*See \[\[[^\]|]+(\|[^\]]+)?\]\]\.?\s*$`

var crossRef = regexp.MustCompile(CrossRefPattern)

// IsCrossRef reports whether the text of a ruling only points to an Archon
// Arcana page. Such a rule needs no page of its own.
func IsCrossRef(answer string) bool {
	return crossRef.MatchString(answer)
}

// crossRefPage returns the Archon Arcana page that a "See X." entry points
// to and the link text X, or "" if the entry is more or pages has no page.
func crossRefPage(e MBREntry, pages map[string]string) (page, label string) {
	m := mdSeeOnly.FindStringSubmatch(strings.TrimSpace(e.Body))
	if m == nil {
		return "", ""
	}

	label = m[1]
	if p, ok := mbrSections[NormTitle(label)]; ok {
		return pages[NormTitle(p)], label
	}

	return AAPageOf(MBREntry{Title: label, Kind: KindRule}, pages), label
}

// wikiLinkTo is a wiki link to a page with the given text.
func wikiLinkTo(page, label string) string {
	if page == label {
		return "[[" + page + "]]"
	}

	return "[[" + page + "|" + label + "]]"
}

// rulebookKey is the record key of a rulebook entry without an Archon Arcana
// page: its anchor, such as mrb-glossary:turn. An anchor that is the key of a
// page, such as Turn, gives the slug of the entry title, such as
// mrb-glossary:turn-order.
func rulebookKey(e MBREntry, pageKeys map[string]bool) string {
	if key := KeyGlossary + ":" + e.ID; !pageKeys[key] {
		return key
	}

	return GlossaryRecord(e.Title)
}

// GlossaryImports maps the glossary to rulings: each Archon Arcana page is a
// rule (the timing chart a timing), each rulebook rule without a page a
// seed rule, and each quick answer a seed quick answer. A page whose text differs from
// the rulebook is a draft with the rulebook text as its origin, so that a
// reviewer can bring the two together.
func GlossaryImports(pages []GlossaryPage, mbr, quick []MBREntry) []Imported {
	titles := map[string]string{}
	pageKeys := map[string]bool{}

	for _, p := range pages {
		titles[NormTitle(p.Title)] = p.Title
		pageKeys[GlossaryRecord(p.Title)] = true
	}

	byPage := map[string]MBREntry{}

	var out []Imported

	for _, e := range mbr {
		if e.Kind == KindErrata {
			out = append(out, Imported{
				ImportKey:  KeyErrata + ":" + e.ID,
				Seed:       true,
				Kind:       KindErrata,
				Authority:  AuthorityMBR,
				Status:     StatusPublished,
				MBRHeading: e.Title,
				Revision:   Content{Question: e.Title, Answer: WikiFromMarkdown(e.Body)},
			})

			continue
		}

		if p := AAPageOf(e, titles); p != "" {
			byPage[p] = e

			continue
		}

		answer := WikiFromMarkdown(e.Body)
		if p, label := crossRefPage(e, titles); p != "" {
			answer = "See " + wikiLinkTo(p, label) + "."
		}

		out = append(out, Imported{
			ImportKey:  rulebookKey(e, pageKeys),
			Seed:       true,
			Kind:       KindRule,
			Authority:  AuthorityMBR,
			Status:     StatusPublished,
			MBRHeading: e.Title,
			Revision:   Content{Question: e.Title, Answer: answer},
		})
	}

	for _, p := range pages {
		im := Imported{
			ImportKey: GlossaryRecord(p.Title),
			Kind:      KindRule,
			Authority: AuthorityMBR,
			Status:    StatusPublished,
			Revision:  Content{Question: p.Title, Answer: p.Body()},
		}
		if p.Title == TimingChart {
			im.Kind = KindTiming
		}

		if e, ok := byPage[p.Title]; ok {
			im.MBRHeading = e.Title

			text := WikiFromMarkdown(e.Body)
			if Similarity(im.Revision.Answer, text) < drafted {
				im.Status = StatusDraft
				im.Origin = Origin{Title: MBRVersion + ": " + e.Title, Text: Plain(text)}
				im.Note = "The text of " + MBRVersion + " differs from Archon Arcana. " +
					"The origin is the rulebook text."
			}
		}

		out = append(out, im)
	}

	for i, e := range quick {
		out = append(out, Imported{
			ImportKey: KeyQuick + ":" + itoa(i+1),
			Seed:      true,
			Kind:      KindQuick,
			Authority: AuthorityCommunity,
			Status:    StatusPublished,
			Revision:  Content{Question: e.Title, Answer: WikiFromMarkdown(e.Body)},
		})
	}

	return out
}

// MBRQuestion is one question of the rulebook FAQ.
type MBRQuestion struct {
	Section, Heading, Question string
}

// MBRQuestions splits the FAQ headings into their questions: each "> " line
// of a heading starts one.
func MBRQuestions(faq []MBREntry) []MBRQuestion {
	var out []MBRQuestion

	for _, e := range faq {
		if e.Kind != KindFAQ {
			continue
		}

		for line := range strings.SplitSeq(e.Body, "\n") {
			if q, ok := strings.CutPrefix(line, "> "); ok {
				out = append(out, MBRQuestion{Section: e.Section, Heading: e.Title, Question: q})
			}
		}
	}

	return out
}

// faqMatch is the similarity at which a FAQ ruling is a rulebook question.
const faqMatch = 0.6

// SetFAQHeadings sets the rulebook heading and section of each FAQ ruling
// from the rulebook question that is most like its question.
func SetFAQHeadings(ims []Imported, qs []MBRQuestion) {
	for i := range ims {
		if ims[i].Kind != KindFAQ {
			continue
		}

		best, at := -1, faqMatch

		for j, q := range qs {
			if s := Similarity(ims[i].Revision.Question, q.Question); s >= at {
				best, at = j, s
			}
		}

		if best >= 0 {
			ims[i].MBRHeading, ims[i].MBRSection = qs[best].Heading, qs[best].Section
		}
	}
}

var (
	// pageMeta are the templates, categories and parser calls of a glossary
	// page that are not its text.
	pageMeta = regexp.MustCompile(
		`(?i)\{\{(RulesVersion|RulesQuery|SEO|Sharing)\}\}|\{\{#[^}]*\}\}|\[\[Category:[^\]]*\]\]|` +
			`<templatestyles[^>]*/>|__NOTOC__`,
	)
	mdBold    = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	mdItalic  = regexp.MustCompile(`(^|[^\w*])[_*]([^_*\n]+)[_*]`)
	mdGlossLn = regexp.MustCompile(`\[([^\]]+)\]\(/glossary#[^)]*\)`)
	mdLinkLn  = regexp.MustCompile(`\[([^\]]+)\]\((https?://[^)]+)\)`)
	mdOther   = regexp.MustCompile(`\[([^\]]+)\]\([^)]*\)`)
	mdBullet  = regexp.MustCompile(`(?m)^[-*] `)
	mdNumber  = regexp.MustCompile(`(?m)^\d+\. `)
	mdHeading = regexp.MustCompile(`(?m)^#{1,6} (.*)$`)
)

// PageBody is the text of a glossary page without its templates and
// categories.
func PageBody(text string) string {
	return strings.TrimSpace(
		manyLines.ReplaceAllString(pageMeta.ReplaceAllString(text, ""), "\n\n"),
	)
}

// WikiFromMarkdown writes the rulebook Markdown of an entry as wikitext:
// bold, italics, links, lists and headings. Raw HTML goes away.
func WikiFromMarkdown(md string) string {
	// The list marks wait in control characters, so that the italics do
	// not read a bullet star.
	s := htmlTag.ReplaceAllString(md, "")
	s = mdBullet.ReplaceAllString(s, "\x01 ")
	s = mdNumber.ReplaceAllString(s, "\x02 ")
	s = mdHeading.ReplaceAllString(s, "=== $1 ===")
	s = mdBold.ReplaceAllString(s, "'''$1'''")
	s = mdItalic.ReplaceAllString(s, "$1''$2''")
	s = mdGlossLn.ReplaceAllString(s, "[[$1]]")
	s = mdLinkLn.ReplaceAllString(s, "[$2 $1]")
	s = mdOther.ReplaceAllString(s, "$1")
	s = strings.NewReplacer("\x01", "*", "\x02", "#").Replace(s)

	return strings.TrimSpace(manyLines.ReplaceAllString(s, "\n\n"))
}
