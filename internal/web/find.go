package web

import (
	"slices"
	"strings"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

// FindPath answers the search for an original ruling with JSON.
const FindPath = ReviewPath + "/find"

// Found is one match of the search for an original ruling.
type Found struct {
	ID     string `json:"id"`
	URL    string `json:"url"`
	Label  string `json:"label"`
	Key    string `json:"key,omitempty"`
	Status string `json:"status"`
	Cards  string `json:"cards,omitempty"`
	Text   string `json:"text"`
	// Source is the RulesSource wikitext that cites the ruling.
	Source string `json:"source"`
}

// foundTextLen is the most characters of the text that a match shows.
const foundTextLen = 200

// NewFound makes a match from a ruling.
func NewFound(r RulingItem) Found {
	titles := make([]string, 0, len(r.Latest.Cards))
	for _, c := range r.Latest.Cards {
		titles = append(titles, c.Title)
	}

	text := r.Latest.Answer
	if r.Latest.Question != "" {
		text = "Q: " + r.Latest.Question + " A: " + text
	}

	if t := []rune(text); len(t) > foundTextLen {
		text = string(t[:foundTextLen]) + "…"
	}

	return Found{
		ID: r.ID, URL: RulingURL(r.ID), Label: r.Label(), Key: r.ImportKey,
		Status: statusLabel(r.Status), Cards: strings.Join(titles, ", "), Text: text,
		Source: CiteSource(r),
	}
}

// CiteSource is the RulesSource wikitext that cites a ruling as Archon
// Arcana shows it: the page of a rule, or the card pages and the kind of a
// FAQ, a ruling or a commentary, such as "[[Nexus]] / [[Badger]] FAQ".
func CiteSource(r RulingItem) string {
	q := strings.Join(strings.Fields(r.Latest.Question), " ")

	switch r.Kind {
	case rulings.KindRule, rulings.KindTiming:
		if q != "" {
			return "[[" + q + "]]"
		}
	case rulings.KindFAQ, rulings.KindRuling, rulings.KindCommentary:
		if len(r.Latest.Cards) > 0 {
			pages := make([]string, 0, len(r.Latest.Cards))
			for _, c := range r.Latest.Cards {
				if p := "[[" + CardPageName(c.ID, c.Title) + "]]"; !slices.Contains(pages, p) {
					pages = append(pages, p)
				}
			}

			return strings.Join(pages, " / ") + " " + aaKindLabel(r.Kind)
		}
	}

	if t := []rune(q); len(t) > citeLen {
		q = string(t[:citeLen]) + "…"
	}

	if q == "" {
		return aaKindLabel(r.Kind)
	}

	return aaKindLabel(r.Kind) + ": " + q
}

// aaKindLabel is the name of a kind in a source as Archon Arcana writes it,
// such as "FAQ". The Codex names of the kinds can differ.
func aaKindLabel(k string) string {
	switch k {
	case rulings.KindFAQ:
		return "FAQ"
	case rulings.KindRule:
		return "Rule"
	case rulings.KindQuick:
		return "Quick answer"
	case rulings.KindCommentary:
		return "Commentary"
	case rulings.KindTiming:
		return "Timing chart"
	}

	return rulingKindLabel(k)
}

// citeLen is the most characters of a question in a cited source.
const citeLen = 80
