package rulings

import (
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// The kinds, authorities and statuses of a ruling. db/schema.hcl checks
// them too.
const (
	KindFAQ        = "faq"
	KindCommentary = "commentary"
	// KindRuling is an official ruling of FFG outside the FAQ, such as an
	// email answer.
	KindRuling = "ruling"
	// KindRule is one rule of the glossary. Its question is the name of the
	// rule, which is the title of its Archon Arcana page.
	KindRule = "rule"
	// KindTiming is the timing chart.
	KindTiming = "timing"
	// KindQuick is a quick answer of learn.keyforge.cards. It is never sent
	// to Archon Arcana.
	KindQuick = "quick"
	// KindErrata is an official errata of the master rulebook. Its
	// question is the name of the errata. It is never sent to Archon
	// Arcana.
	KindErrata = "errata"
	// KindOpen is an open question: a game state that the rulebook does not
	// resolve, with more than one reasonable answer. It is never sent to
	// Archon Arcana.
	KindOpen = "open_question"

	// SectionGeneral and SectionCard are the FAQ sections of the master
	// rulebook.
	SectionGeneral = "general"
	SectionCard    = "card"

	AuthorityMBR       = "mbr"
	AuthorityGG        = "gg"
	AuthorityFFG       = "ffg"
	AuthorityCommunity = "community"

	// StatusIdea is a proposal, which the site calls "Proposal": an idea
	// for a new ruling, or a published ruling that a reviewer brought up for
	// review. Any reviewer can write its wording, which makes it a draft.
	StatusIdea      = "idea"
	StatusDraft     = "draft"
	StatusInReview  = "in_review"
	StatusPublished = "published"
	StatusWithdrawn = "withdrawn"
	// StatusDeleted is a ruling that the review removed. The export removes
	// its block from Archon Arcana.
	StatusDeleted = "deleted"
	// StatusDuplicate is a ruling that the review merged into another one.
	// The export removes its block from Archon Arcana.
	StatusDuplicate = "duplicate"
	// StatusOpen is a filter, not a status: the proposals, the drafts and
	// the rulings ready to publish.
	StatusOpen = "open"

	ChangeImport   = "import"
	ChangeNew      = "new"
	ChangeWording  = "wording"
	ChangeMetadata = "metadata"
	// ChangeWithdraw, ChangeDelete and ChangeDuplicate propose to end a
	// ruling. The revision keeps the content; a withdrawal marks it as
	// archived for Archon Arcana.
	ChangeWithdraw  = "withdraw"
	ChangeDelete    = "delete"
	ChangeDuplicate = "duplicate"
	// ChangeFlag brings a published ruling up for review with a comment.
	// The revision keeps the content.
	ChangeFlag = "flag"
)

// The Archon Arcana pages that the import reads.
const (
	PageFAQ        = "aa-faq"
	PageCommentary = "aa-commentary"
	PageFFG        = "aa-ffg"
)

// Imported is one ruling as an import writes it: the ruling and the content
// of its newest revision.
type Imported struct {
	ImportKey string
	Kind      string
	Authority string
	Status    string
	// Change is the change of the first revision. Empty is ChangeImport.
	Change string
	// Note is the note of each revision that the import adds.
	Note     string
	Revision Content
	// Origin is the source text that a proposal rewrites.
	Origin Origin
	// MBRHeading and MBRSection place the ruling in the master rulebook.
	// They are context like the origin: a change adds no revision.
	MBRHeading string
	MBRSection string
	// Seed is true for an import that only makes a missing ruling: a sheet
	// row, a rulebook rule without an Archon Arcana page, a quick answer or
	// an erratum. Only the manual seed run writes it, and it never changes
	// an existing ruling.
	Seed bool
}

// Content is the content of one revision.
type Content struct {
	Question  string
	Answer    string
	RuledOn   *time.Time
	DateRaw   string
	AAType    string
	AASource  string
	AAPages   string
	AAOption1 string
	// Cards are the dataset card IDs, sorted.
	Cards []string
}

// aaDate is the RulesDate format that Archon Arcana uses most.
const aaDate = "01-02-2006"

// SetDate sets the ruling date from a YYYY-MM-DD day, or clears it for "".
// The same day as before keeps the raw value. A day in another format is
// ErrNotValid.
func (c *Content) SetDate(day string) error {
	day = strings.TrimSpace(day)

	// A raw date that ParseDate cannot read shows as no day: keep it.
	if (c.RuledOn == nil && day == "") ||
		(c.RuledOn != nil && c.RuledOn.Format(time.DateOnly) == day) {
		return nil
	}

	if day == "" {
		c.RuledOn, c.DateRaw = nil, ""

		return nil
	}

	t, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return ErrNotValid
	}

	c.RuledOn, c.DateRaw = &t, t.Format(aaDate)

	return nil
}

// Same reports whether two contents are equal, so an import adds a revision
// only for a change.
func (c Content) Same(o Content) bool {
	sameDate := (c.RuledOn == nil) == (o.RuledOn == nil) &&
		(c.RuledOn == nil || c.RuledOn.Equal(*o.RuledOn))

	return sameDate && sameText(c.Question, o.Question) && sameText(c.Answer, o.Answer) &&
		c.DateRaw == o.DateRaw &&
		c.AAType == o.AAType &&
		FileLinks(c.AASource) == FileLinks(o.AASource) &&
		c.AAPages == o.AAPages &&
		c.AAOption1 == o.AAOption1 &&
		slices.Equal(c.Cards, o.Cards)
}

// FromRuleData maps the templates of an Archon Arcana page to rulings. The
// FAQ page is the FAQ of the master rulebook. The FFG page holds the
// official FFG rulings: some of its entries have no RulesType, so the page
// sets the kind. The commentary page is community commentary, and its
// archived entries are withdrawn.
func FromRuleData(page string, rds []RuleData, m *Matcher) []Imported {
	out := make([]Imported, 0, len(rds))
	p, _ := PageByKey(page)

	for _, rd := range rds {
		im := Imported{
			ImportKey: p.Record + ":" + itoa(rd.Index),
			Kind:      KindCommentary,
			Authority: AuthorityCommunity,
			Status:    StatusPublished,
		}

		switch page {
		case PageFAQ:
			im.Kind, im.Authority = KindFAQ, AuthorityMBR
		case PageFFG:
			im.Kind, im.Authority = KindRuling, AuthorityFFG
		}

		if strings.HasPrefix(rd.Type, "Archived") {
			im.Status = StatusWithdrawn
		}

		q, a := rd.QuestionAnswer()
		im.Revision = Content{
			Question:  q,
			Answer:    a,
			DateRaw:   rd.Date,
			AAType:    rd.Type,
			AASource:  rd.Source,
			AAPages:   rd.Pages,
			AAOption1: rd.Option1,
			Cards:     m.Cards(rd),
		}

		if t, ok := ParseDate(rd.Date); ok {
			im.Revision.RuledOn = &t
		}

		out = append(out, im)
	}

	return out
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}

	var b []byte

	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}

	return string(b)
}

// MatchCard is what the matcher reads of a card.
type MatchCard struct {
	Title, Text, Type string
}

// Matcher finds the cards of a ruling by card title.
type Matcher struct {
	// byTitle maps a folded title to the IDs of every card with it.
	byTitle map[string][]string
	titles  []string
	cards   map[string]MatchCard
}

// minTitle is the shortest title that a text match finds. Shorter titles
// match ordinary words.
const minTitle = 4

// NewMatcher indexes the cards by title. A title can name more than one
// card, such as the same card in two houses.
func NewMatcher(cards map[string]MatchCard) *Matcher {
	m := &Matcher{byTitle: map[string][]string{}, cards: cards}

	for id, c := range cards {
		f := fold(c.Title)
		if _, ok := m.byTitle[f]; !ok {
			m.titles = append(m.titles, f)
		}

		m.byTitle[f] = append(m.byTitle[f], id)
	}

	for _, ids := range m.byTitle {
		slices.Sort(ids)
	}

	// Longer titles first, so "Anger" does not shadow a longer title.
	slices.SortFunc(m.titles, func(a, b string) int { return len(b) - len(a) })

	return m
}

// Cards returns the sorted card IDs of a ruling, as Archon Arcana attaches
// a ruling to a card page: the pages of RulesPages, or else every card
// title that RulesText names as a whole word. A card query in RulesPages
// runs against the card text of the dataset. When RulesPages names only
// rules pages, such as Ward, the cards that RulesText links count.
func (m *Matcher) Cards(rd RuleData) []string {
	set := map[string]bool{}

	switch {
	case CargoWhere(rd.Pages) != "":
		if f, ok := parseWhere(CargoWhere(rd.Pages)); ok {
			for id, c := range m.cards {
				if f(c) {
					set[id] = true
				}
			}
		}
	case strings.TrimSpace(rd.Pages) != "":
		for _, name := range rd.PageNames() {
			m.addName(set, name)
		}

		// A RulesPages entry can be a bare name between bullets.
		for name := range strings.SplitSeq(rd.Pages, "•") {
			m.addName(set, strings.Trim(name, "[] "))
		}

		if len(set) == 0 {
			for _, name := range (RuleData{Text: rd.Text}).PageNames() {
				m.addName(set, name)
			}
		}
	default:
		text := fold(rd.Text)

		for _, t := range m.titles {
			if len(t) >= minTitle && wholeWord(text, t) {
				for _, id := range m.byTitle[t] {
					set[id] = true
				}
			}
		}
	}

	out := make([]string, 0, len(set))
	for id := range set {
		out = append(out, id)
	}

	slices.Sort(out)

	return out
}

// addName adds the cards of a page name. A name such as "Old Egad (Evil
// Twin)" or "Master of the Grey (Redemption)" is the page of a variant: an
// evil twin is the card with that flag, and another variant is the card.
func (m *Matcher) addName(set map[string]bool, name string) {
	ids := m.byTitle[fold(name)]

	if len(ids) == 0 {
		if i := strings.LastIndex(name, " ("); i > 0 && strings.HasSuffix(name, ")") {
			ids = m.byTitle[fold(name[:i])]

			if fold(name[i+2:len(name)-1]) == "evil twin" {
				ids = slices.DeleteFunc(slices.Clone(ids), func(id string) bool {
					return !strings.HasSuffix(id, "-eviltwin")
				})
			}
		}
	}

	for _, id := range ids {
		set[id] = true
	}
}

// fold lowercases a title and spells Æ as ae, as the wiki links sometimes do.
func fold(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, "æ", "ae")
	s = strings.ReplaceAll(s, "’", "'")

	return s
}

// wholeWord reports whether text has word as a whole word.
func wholeWord(text, word string) bool {
	for i := 0; ; {
		j := strings.Index(text[i:], word)
		if j < 0 {
			return false
		}

		start, end := i+j, i+j+len(word)
		if boundary(text, start-1, true) && boundary(text, end, false) {
			return true
		}

		i = start + 1
	}
}

// boundary reports whether the rune at i, before or after a match, is not a
// letter or a digit. Outside the text is a boundary.
func boundary(text string, i int, before bool) bool {
	if i < 0 || i >= len(text) {
		return true
	}

	var r rune
	if before {
		r, _ = utf8.DecodeLastRuneInString(text[:i+1])
	} else {
		r, _ = utf8.DecodeRuneInString(text[i:])
	}

	return !unicode.IsLetter(r) && !unicode.IsDigit(r)
}
