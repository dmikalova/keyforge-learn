package web

import (
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/dmikalova/keyforge-learn/internal/cards"
	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

// ReviewPath is the path of the rulings review. Only a user with a rulings
// role of the login service sees it.
const ReviewPath = "/rulings/review"

// ExportPath is the path of the Archon Arcana export of a page.
const ExportPath = "/rulings/export"

// ExportView is the export of one Archon Arcana page.
type ExportView struct {
	Page rulings.AAPage
	// Text is the page source with the newest rulings.
	Text string
	// Changed and Added count the changed blocks and the new rulings.
	Changed, Added int
	// Imported is the day of the import that saved the page source.
	Imported string
	// Missing is true when no import saved the page source.
	Missing bool
}

// ExportPages are the pages of the export links.
var ExportPages = rulings.AAPages

// CardRef is a card of a ruling. A card without a dataset entry has no
// image and shows its ID.
type CardRef struct {
	ID    string
	Title string
	Image string
}

// View is the card as a peek trigger: its view shows on a hover and in a
// dialog on a click.
func (c CardRef) View() CardView {
	if c.Image == "" {
		return CardView{Title: c.Title}
	}

	return CardView{Title: c.Title, Image: c.Image, Gallery: galleryURL(c.ID)}
}

// RulingItem is one ruling as the review shows it.
type RulingItem struct {
	ID        string
	Kind      string
	Authority string
	Status    string
	ImportKey string
	Revisions int
	Latest    RevisionItem
	Origin    OriginItem
}

// OriginItem is the source text that a proposal rewrites.
type OriginItem struct {
	Title, URL string
	Paragraphs []string
}

// RulingView is the page of one ruling: why it exists, the step it waits
// for from the signed-in reviewer, the forms and the history.
type RulingView struct {
	Item      RulingItem
	Revisions []RevisionItem
	Reviews   []ReviewItem
	// Related are other rulings on the cards of the ruling.
	Related []RulingItem
	Step    rulings.Step
	// Editable is true while the ruling is in the review.
	Editable bool
	Error    string
	Done     string
}

// Why says how the newest revision came to be.
func (r RulingItem) Why() string {
	n := r.Latest.Number

	switch r.Latest.Change {
	case rulings.ChangeNew:
		return "New ruling proposal. Archon Arcana does not have it yet, so it is not an edit " +
			"of a ruling there."
	case rulings.ChangeImport:
		return "Imported from Archon Arcana without a change."
	case rulings.ChangeWording:
		return "Revision " + itoa(n) + " changes the wording of revision " + itoa(n-1) +
			". The history shows both."
	case rulings.ChangeMetadata:
		return "Revision " + itoa(n) + " changes the cards, the date or the source of revision " +
			itoa(n-1) + ". The wording is the same."
	}

	return ""
}

// RevisionItem is one revision as the review shows it.
type RevisionItem struct {
	Number   int
	Change   string
	Note     string
	Created  string
	Question string
	Answer   string
	RuledOn  string
	DateRaw  string
	AAType   string
	AASource string
	AAPages  string
	Cards    []CardRef
	// RawQuestion and RawAnswer are the wikitext, for the edit form.
	RawQuestion string
	RawAnswer   string
}

// ReviewList is the list page of the review.
type ReviewList struct {
	Kind, Status, Card, Text string
	Unmatched                bool
	// CardMissing is true when Card names no card of the dataset.
	CardMissing bool
	Items       []RulingItem
	// Total is the number of rulings, by kind and status.
	Counts map[string]map[string]int
	Tabs   Tabs
}

// Kinds, Statuses are the choices of the review filters.
var (
	ReviewKinds    = []string{rulings.KindFAQ, rulings.KindRuling, rulings.KindCommentary}
	ReviewStatuses = []string{
		rulings.StatusDraft, rulings.StatusInReview, rulings.StatusPublished,
		rulings.StatusWithdrawn,
	}
)

// Total returns the number of rulings of a kind, or of every kind for "".
func (l ReviewList) Total(kind string) int {
	n := 0

	for k, byStatus := range l.Counts {
		if kind != "" && k != kind {
			continue
		}

		for _, c := range byStatus {
			n += c
		}
	}

	return n
}

// NewRulingItem makes the view of a ruling. snap names the cards; a nil
// snap shows the card IDs.
func NewRulingItem(r rulings.Ruling, snap *cards.Snapshot) RulingItem {
	return RulingItem{
		ID:        r.ID,
		Kind:      r.Kind,
		Authority: r.Authority,
		Status:    r.Status,
		ImportKey: r.ImportKey,
		Revisions: r.Revisions,
		Latest:    NewRevisionItem(r.Latest, snap),
		Origin: OriginItem{
			Title:      r.Origin.Title,
			URL:        r.Origin.URL,
			Paragraphs: lines(r.Origin.Text),
		},
	}
}

func lines(s string) []string {
	var out []string

	for l := range strings.Lines(s) {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}

	return out
}

// NewRevisionItem makes the view of a revision, with the wikitext as plain
// text.
func NewRevisionItem(v rulings.Revision, snap *cards.Snapshot) RevisionItem {
	out := RevisionItem{
		Number:   v.Number,
		Change:   v.Change,
		Note:     v.Note,
		Created:  v.CreatedAt.UTC().Format(time.DateOnly),
		Question: rulings.Plain(v.Question),
		Answer:   rulings.Plain(v.Answer),
		DateRaw:  v.DateRaw,
		AAType:   v.AAType,
		AASource: rulings.Plain(v.AASource),
		AAPages:  pageList(rulings.Plain(v.AAPages)),

		RawQuestion: v.Question,
		RawAnswer:   v.Answer,
	}

	if v.RuledOn != nil {
		out.RuledOn = v.RuledOn.Format(time.DateOnly)
	}

	for _, id := range v.Cards {
		ref := CardRef{ID: id, Title: id}
		if c, ok := snap.Card(id); ok {
			ref.Title, ref.Image = c.Title, c.Image("")
		}

		out.Cards = append(out.Cards, ref)
	}

	return out
}

// pageList writes the bullet-separated AA pages as a list.
func pageList(s string) string {
	var out []string

	for p := range strings.SplitSeq(s, "•") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}

	return strings.Join(out, ", ")
}

// RulingURL is the review page of a ruling.
func RulingURL(id string) string { return ReviewPath + "/" + id }

// CardFilterURL is the review list of the rulings of a card.
func CardFilterURL(title string) string {
	return ReviewPath + "?card=" + url.QueryEscape(title)
}

func itoa(n int) string { return strconv.Itoa(n) }

// statusLabel is the name of a status for people.
func statusLabel(s string) string {
	switch s {
	case rulings.StatusInReview:
		return "in review"
	default:
		return s
	}
}

// authorityLabel is the name of an authority for people.
func authorityLabel(a string) string {
	switch a {
	case rulings.AuthorityMBR:
		return "Master rulebook FAQ"
	case rulings.AuthorityGG:
		return "Ghost Galaxy"
	case rulings.AuthorityFFG:
		return "FFG"
	case rulings.AuthorityCommunity:
		return "Community"
	}

	return a
}
