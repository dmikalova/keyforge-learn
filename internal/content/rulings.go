package content

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"html/template"
	"net/url"
	"regexp"
	"slices"
	"strings"

	kfui "github.com/dmikalova/keyforge-ui"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

// KindCommentary is a glossary entry of community commentary on a card.
const KindCommentary = "Community Commentary"

// splitHeadings are the rulebook FAQ headings that hold unrelated questions:
// the glossary shows each of their rulings as its own entry.
var splitHeadings = map[string]bool{"Timing": true}

// safeMD renders the Markdown of the rulings, which comes from Archon
// Arcana and the review: raw HTML in it does not render.
var safeMD = goldmark.New(
	goldmark.WithExtensions(extension.Table, extension.Typographer, extension.Footnote),
)

// footnoteID is an anchor of a footnote that goldmark writes: "fn:1" or
// "fnref:1".
var footnoteID = regexp.MustCompile(`(id="|href="#)(fn|fnref):`)

// glossaryRuling is one entry of the glossary from the rulings, before the
// render.
type glossaryRuling struct {
	title, kind string
	// alt is the ID of the entry in the rulebook glossary, if it differs.
	alt string
	// oldID is the ID of the title with its card numbers, so that a link
	// from before they were dropped still opens the entry.
	oldID string
	// aliases are extra search words, such as the rulebook heading of a
	// question.
	aliases string
	list    []rulings.Ruling
	// sort orders the entries of one kind.
	sort string
}

// Cards finds the cards of the rulings in the card dataset. A nil func
// finds no card.
type Cards struct {
	// Card gives the title and the image URL of a card ID.
	Card func(id string) (title, image string, ok bool)
	// ID gives the ID of a card title, or "".
	ID func(title string) string
	// Record gives the link to the record of a glossary title, or "". A
	// nil func links a title to a search.
	Record func(title string) string
	// House gives the house slug of a card ID, or "", for the gallery order
	// of the card images.
	House func(id string) string
}

func (c Cards) house(id string) string {
	if c.House == nil {
		return ""
	}

	return c.House(id)
}

func (c Cards) title(id string) string {
	if c.Card == nil {
		return ""
	}

	t, _, _ := c.Card(id)

	return t
}

func (c Cards) id(title string) string {
	if c.ID == nil {
		return ""
	}

	return c.ID(title)
}

// maxEntryCards is the most card images under one entry.
const maxEntryCards = 8

// cardHref marks a link to a card in the Markdown. cardLinks turns it into a
// search of the card with its card view on a hover.
const cardHref = "kfcard:"

var cardHrefAttr = regexp.MustCompile(`href="` + cardHref + `([^"]+)"`)

// FromRulings builds the glossary from the published rulings: the quick
// answers, the rules, the FAQs by their rulebook heading, the timing chart
// and the commentary by card. A link goes to another entry, or to a search
// of the Codex: never to Archon Arcana. It returns nil if the rulings have
// no rule yet, so the glossary stays the embedded rulebook until the first
// glossary import.
func FromRulings(list []rulings.Ruling, cards Cards) ([]Entry, error) {
	if !slices.ContainsFunc(
		list,
		func(r rulings.Ruling) bool { return r.Kind == rulings.KindRule },
	) {
		return nil, nil
	}

	groups := groupRulings(list, cards.title)

	out, links, records := entryIDs(groups)

	kindOf := map[string]string{}
	for _, e := range out {
		kindOf[e.ID] = e.Kind
	}

	// A card name searches all the entries of the card and shows the card
	// on a hover. A rule keeps the link to its entry.
	link := func(page string) string {
		if rid, ok := strings.CutPrefix(page, rulings.RecordPrefix); ok {
			if id, ok := records[strings.ToLower(rid)]; ok {
				return "#" + id
			}

			return ""
		}

		id, ok := links[rulings.NormTitle(page)]
		if ok && kindOf[id] != KindCardFAQ && kindOf[id] != KindFFG &&
			kindOf[id] != KindCommentary && kindOf[id] != KindOpen {
			return "#" + id
		}

		if cid := cards.id(page); cid != "" {
			return cardHref + cid
		}

		if ok {
			return "#" + id
		}

		return SearchHref(page)
	}

	for i, g := range groups {
		body := groupMarkdown(g, link)

		h, err := renderSafe(body)
		if err != nil {
			return nil, fmt.Errorf("render %s: %w", g.title, err)
		}

		e := &out[i]
		e.HTML, e.Text = cardLinks(h, cards), plain(body)

		for j := range g.list {
			e.Rulings = append(e.Rulings, g.list[j].ID)
		}
		e.Cards = entryCards(g, cards)

		e.Aliases = strings.TrimSpace(groups[i].aliases + " " + aliases[e.ID])
		for _, a := range e.AltIDs {
			e.Aliases = strings.TrimSpace(e.Aliases + " " + aliases[a])
		}
	}

	return out, nil
}

// entryIDs makes an entry with a unique ID for each group. It also returns
// the entry ID of each title that a link finds, and of each ruling ID.
func entryIDs(groups []*glossaryRuling) (out []Entry, links, records map[string]string) {
	ids := map[string]bool{}
	links = map[string]string{}
	// records are the entries of the rulings, for a source that cites a
	// Codex record.
	records = map[string]string{}
	out = make([]Entry, len(groups))

	for i, g := range groups {
		id := slug(g.title)
		for n := 2; ids[id]; n++ {
			id = fmt.Sprintf("%s-%d", slug(g.title), n)
		}

		ids[id] = true

		for j := range g.list {
			records[g.list[j].ID] = id
		}

		out[i] = Entry{ID: id, Title: g.title, Kind: g.kind, AltIDs: g.altIDs(id, ids)}

		// A link goes to the first entry of a title: the rule, not the FAQ
		// of the same name. "Assault" finds "Assault (X)".
		keys := []string{g.title, withoutParens(g.title)}
		if g.kind == KindRule && len(g.list) == 1 && g.list[0].MBRHeading != "" {
			keys = append(keys, g.list[0].MBRHeading)
		}

		for _, k := range keys {
			if _, ok := links[rulings.NormTitle(k)]; !ok {
				links[rulings.NormTitle(k)] = id
			}
		}
	}

	return out, links, records
}

// altIDs are the other IDs that open the entry of g with the ID id: its
// rulebook ID, and the ID of its title with card numbers if no entry has it.
func (g *glossaryRuling) altIDs(id string, ids map[string]bool) []string {
	var out []string

	if g.alt != "" && g.alt != id {
		out = append(out, g.alt)
	}

	if g.oldID != "" && g.oldID != id && !ids[g.oldID] {
		out = append(out, g.oldID)
	}

	return out
}

// kindOrder is the order of the kinds on the glossary page.
var kindOrder = []string{
	KindQuick, KindRule, KindErrata, KindFAQ, KindCardFAQ, KindFFG, KindCommentary, KindOpen,
	KindTiming,
}

// groupRulings puts the rulings into glossary entries, in page order.
func groupRulings(list []rulings.Ruling, cardTitle func(id string) string) []*glossaryRuling {
	var out []*glossaryRuling

	byKey := map[string]*glossaryRuling{}

	// raw is the question of the ruling with its card numbers, q without.
	var raw, q string

	add := func(key, title, kind, sortKey string, r rulings.Ruling) *glossaryRuling {
		if g, ok := byKey[key]; ok && key != "" {
			g.list = append(g.list, r)

			return g
		}

		g := &glossaryRuling{title: title, kind: kind, list: []rulings.Ruling{r}, sort: sortKey}
		if title == q && raw != q {
			g.oldID = slug(raw)
		}

		out = append(out, g)

		if key != "" {
			byKey[key] = g
		}

		return g
	}

	firstCard := func(r rulings.Ruling) string {
		for _, id := range r.Latest.Cards {
			if t := cardTitle(id); t != "" {
				return t
			}
		}

		return ""
	}

	for i := range list {
		r := list[i]
		raw = cmp.Or(rulings.Plain(r.Latest.Question), shortText(rulings.Plain(r.Latest.Answer)))
		q = strings.TrimSpace(rulings.WithoutSetRefs(raw))

		switch r.Kind {
		case rulings.KindQuick:
			add("", q, KindQuick, fmt.Sprintf("%08d", keyNumber(r.ImportKey)), r)
		case rulings.KindRule:
			g := add("", q, KindRule, rulings.NormTitle(q), r)
			if r.MBRHeading != "" {
				g.alt = slug(r.MBRHeading)
			}
		case rulings.KindTiming:
			add("", "Timing Chart", KindTiming, "", r)
		case rulings.KindErrata:
			add("", q, KindErrata, rulings.NormTitle(q), r)
		case rulings.KindCommentary:
			c := cmp.Or(r.EntryTitle, firstCard(r))
			if c == "" {
				add("", q, KindCommentary, rulings.NormTitle(q), r)
			} else {
				add("commentary:"+c, c, KindCommentary, rulings.NormTitle(c), r)
			}
		case rulings.KindOpen:
			c := cmp.Or(r.EntryTitle, firstCard(r))
			if c == "" {
				add("", q, KindOpen, rulings.NormTitle(q), r)
			} else {
				add("open:"+c, c, KindOpen, rulings.NormTitle(c), r)
			}
		case rulings.KindRuling:
			addFFG(r, q, firstCard(r), add)
		default:
			addFAQ(r, q, firstCard(r), add)
		}
	}

	slices.SortStableFunc(out, func(a, b *glossaryRuling) int {
		return cmp.Or(
			cmp.Compare(slices.Index(kindOrder, a.kind), slices.Index(kindOrder, b.kind)),
			cmp.Compare(a.sort, b.sort),
		)
	})

	return out
}

// addFFG adds an FFG ruling under its rulebook heading or its first card,
// or alone. The FFG rulings of one card share an entry.
func addFFG(
	r rulings.Ruling,
	q, card string,
	add func(key, title, kind, sortKey string, r rulings.Ruling) *glossaryRuling,
) {
	heading := cmp.Or(r.MBRHeading, card)
	if heading == "" {
		add("", q, KindFFG, rulings.NormTitle(q), r)

		return
	}

	add("ffg:"+heading, heading, KindFFG, rulings.NormTitle(heading), r)
}

// addFAQ adds a FAQ under its rulebook heading. A ruling
// that the rulebook does not have goes under its first card, or alone.
func addFAQ(
	r rulings.Ruling,
	q, card string,
	add func(key, title, kind, sortKey string, r rulings.Ruling) *glossaryRuling,
) {
	kind := KindCardFAQ
	if r.MBRSection == rulings.SectionGeneral || (r.MBRSection == "" && card == "") {
		kind = KindFAQ
	}

	heading := cmp.Or(r.MBRHeading, card)

	switch {
	case heading == "":
		add("", q, kind, rulings.NormTitle(q), r)
	case kind == KindFAQ:
		// A question as the title keeps an FAQ apart from the rule of the
		// same name, such as Elusive.
		g := add("", q, kind, rulings.NormTitle(q), r)
		g.alt, g.aliases = slug(heading), heading
	case splitHeadings[heading]:
		title := heading + ": " + cmp.Or(card, q)
		g := add("", title, kind, rulings.NormTitle(title), r)
		g.alt = slug(heading)
	default:
		add("faq:"+kind+":"+heading, heading, kind, rulings.NormTitle(heading), r)
	}
}

// shortWords is the most words of a title from the text of a ruling.
const shortWords = 8

// shortText is the start of a text, as the title of a ruling without a
// question or a card.
func shortText(s string) string {
	w := strings.Fields(s)
	if len(w) <= shortWords {
		return strings.Join(w, " ")
	}

	return strings.Join(w[:shortWords], " ") + "…"
}

// withoutParens drops a "(X)" at the end of a title, as in "Assault (X)".
func withoutParens(t string) string {
	if i := strings.LastIndex(t, " ("); i > 0 && strings.HasSuffix(t, ")") {
		return t[:i]
	}

	return t
}

// keyNumber is the number at the end of an import key, as in kfc-quick:3.
func keyNumber(key string) int {
	_, n, _ := strings.Cut(key, ":")

	v := 0
	for _, c := range n {
		if c < '0' || c > '9' {
			return 0
		}

		v = v*10 + int(c-'0')
	}

	return v
}

// groupMarkdown writes the body of an entry: the text of a rule, or each
// question and answer of a FAQ.
func groupMarkdown(g *glossaryRuling, link func(string) string) string {
	if g.kind == KindRule || g.kind == KindTiming || g.kind == KindQuick || g.kind == KindErrata {
		return glossaryMarkdown(g.list[0].Latest.Answer, link)
	}

	var b strings.Builder

	for i := range g.list {
		r := &g.list[i]
		if i > 0 {
			b.WriteString("\n")
		}

		if q := strings.TrimSpace(glossaryMarkdown(r.Latest.Question, link)); q != "" {
			for line := range strings.SplitSeq(q, "\n") {
				b.WriteString("> " + line + "\n")
			}

			b.WriteString("\n")
		}

		b.WriteString(glossaryMarkdown(r.Latest.Answer, link))

		b.WriteString(sourceLine(r.Latest.AASource, link))
	}

	return b.String()
}

// glossaryMarkdown is the Markdown of a question or an answer without the
// card numbers, such as "(WC 297)", that the rulebook puts after a card name.
// The Archon Arcana export keeps them.
func glossaryMarkdown(wiki string, link func(string) string) string {
	return rulings.WithoutSetRefs(rulings.Markdown(wiki, link))
}

// sourceLine is the source of a ruling under its answer, such as the rule
// that a commentary comes from, or "" for a ruling without a source.
func sourceLine(wiki string, link func(string) string) string {
	// A source page that only a search would find, such as an episode of
	// Crucible Cast, links Archon Arcana instead.
	srcLink := func(page string) string {
		if to := link(page); to != SearchHref(page) {
			return to
		}

		return ""
	}
	src := strings.Join(strings.Fields(rulings.SourceMarkdown(wiki, srcLink)), " ")
	if src == "" {
		return ""
	}

	return "\n*Source: " + src + "*\n"
}

// extArrow is the text mark of a link to another site in the Markdown of a
// source. MarkExternal draws it as the external link icon of mklv-ui.
const extArrow = "↗\ufe0e"

// ExtMark is the external link icon of mklv-ui, after the text of a link to
// another site.
const ExtMark = `<span class="mk-ext" aria-hidden="true"></span>`

// MarkExternal draws each text mark of a link to another site in HTML as
// the external link icon.
func MarkExternal(h string) string {
	return strings.ReplaceAll(strings.ReplaceAll(h, " "+extArrow, ExtMark), extArrow, ExtMark)
}

// renderSafe turns Markdown into HTML without raw HTML.
func renderSafe(src string) (template.HTML, error) {
	var buf bytes.Buffer
	if err := safeMD.Convert([]byte(src), &buf); err != nil {
		return "", err
	}

	// The glossary shows every entry on one page: the footnote anchors of
	// an entry get a prefix from its text, so that they stay its own.
	h := MarkExternal(buf.String())
	if strings.Contains(h, `class="footnote-ref"`) {
		sum := sha256.Sum256([]byte(src))
		h = footnoteID.ReplaceAllString(h, "${1}${2}-"+hex.EncodeToString(sum[:4])+":")
	}

	return template.HTML(h), nil
}

// RulebookText is the embedded rulebook Markdown.
func RulebookText() (string, error) {
	rb, err := files.ReadFile("rulebook.md")

	return string(rb), err
}

// RulebookEntries returns the embedded rulebook glossary, FAQ headings and
// timing chart, and the quick answers, for the glossary import.
func RulebookEntries() (mbr, quick []rulings.MBREntry, err error) {
	rb, err := files.ReadFile("rulebook.md")
	if err != nil {
		return nil, nil, err
	}

	qb, err := files.ReadFile("quick.md")
	if err != nil {
		return nil, nil, err
	}

	for _, r := range parseQuick(string(qb)) {
		quick = append(
			quick,
			rulings.MBREntry{ID: r.id, Title: r.title, Kind: rulings.KindQuick, Body: r.body},
		)
	}

	// errata.md has the card errata that the conversion of rulebook.md
	// dropped.
	eb, err := files.ReadFile("errata.md")
	if err != nil {
		return nil, nil, err
	}

	return append(ParseRulebook(string(rb)), ParseRulebook(string(eb))...), quick, nil
}

// ParseRulebook returns the glossary, FAQ headings and timing chart of a
// rulebook in the Markdown form of rulebook.md.
func ParseRulebook(md string) []rulings.MBREntry {
	kinds := map[string]string{
		KindRule: rulings.KindRule, KindTiming: rulings.KindTiming, KindErrata: rulings.KindErrata,
		KindFAQ: rulings.KindFAQ, KindCardFAQ: rulings.KindFAQ,
	}

	var mbr []rulings.MBREntry

	for _, r := range parseRulebook(md) {
		e := rulings.MBREntry{ID: slug(r.title), Title: r.title, Kind: kinds[r.kind], Body: r.body}

		switch r.kind {
		case KindFAQ:
			e.Section = rulings.SectionGeneral
		case KindCardFAQ:
			e.Section = rulings.SectionCard
		}

		mbr = append(mbr, e)
	}

	return mbr
}

// SearchHref is the link to a search of the Codex.
func SearchHref(q string) string { return "/?q=" + url.QueryEscape(q) }

// cardLinks turns each card link of h into a search of the card that shows
// the card view of the gallery on a hover (peek.js of mklv-ui).
func cardLinks(h template.HTML, cards Cards) template.HTML {
	return template.HTML(cardHrefAttr.ReplaceAllStringFunc(string(h), func(m string) string {
		id := cardHrefAttr.FindStringSubmatch(m)[1]
		title := cmp.Or(cards.title(id), id)

		return `href="` + template.HTMLEscapeString(SearchHref(title)) +
			`" data-mk-peek="` + template.HTMLEscapeString(kfui.PeekURL(id)) +
			`" data-mk-peek-touch="tap"`
	}))
}

// entryCards are the cards of the rulings of an entry, each once, for the
// images under it.
func entryCards(g *glossaryRuling, cards Cards) []EntryCard {
	var out []EntryCard

	seen := map[string]bool{}

	for i := range g.list {
		for _, id := range g.list[i].Latest.Cards {
			if seen[id] || len(out) == maxEntryCards || cards.Card == nil {
				continue
			}

			if t, img, ok := cards.Card(id); ok && img != "" {
				seen[id] = true
				out = append(out, EntryCard{ID: id, Title: t, Image: img})
			}
		}
	}

	slices.SortStableFunc(out, func(a, b EntryCard) int {
		return GalleryOrder(cards.house(a.ID), a.Title, cards.house(b.ID), b.Title)
	})

	return out
}

// RulingHTML renders one ruling as its glossary entry shows it: the
// question as a quote, the answer, the FFG mark and the source. A card name
// searches the Codex and shows the card on a hover.
func RulingHTML(kind string, c rulings.Content, cards Cards) (template.HTML, error) {
	g := &glossaryRuling{kind: KindFAQ, list: []rulings.Ruling{{Kind: kind}}}
	g.list[0].Latest.Content = c

	switch kind {
	case rulings.KindRule:
		g.kind = KindRule
	case rulings.KindTiming:
		g.kind = KindTiming
	case rulings.KindQuick:
		g.kind = KindQuick
	case rulings.KindErrata:
		g.kind = KindErrata
	}

	link := func(page string) string {
		// A cited Codex record shows its text: the manager links it in the
		// sources.
		if strings.HasPrefix(page, rulings.RecordPrefix) {
			return ""
		}

		if id := cards.id(page); id != "" {
			return cardHref + id
		}

		if cards.Record != nil {
			if href := cards.Record(page); href != "" {
				return href
			}
		}

		return SearchHref(page)
	}

	h, err := renderSafe(groupMarkdown(g, link))
	if err != nil {
		return "", err
	}

	return cardLinks(h, cards), nil
}
