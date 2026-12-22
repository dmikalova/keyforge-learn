package rulings

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

// TitlePlan is the planned glossary title of one commentary that cites a
// glossary rule.
type TitlePlan struct {
	Ruling Ruling
	// Rules are the glossary rules that the source cites.
	Rules []string
	// Cards are the titles of the cards of the commentary.
	Cards []string
	// Now is the title on the glossary now: the first card, or empty for
	// the start of the text.
	Now string
	// Title is the new title, or empty when the commentary keeps its card.
	Title string
	Why   string
}

// CommentaryTitles plans the glossary titles of the commentaries whose
// source cites a glossary rule. A commentary about the rule in general gets
// the rule as its title. A commentary about one card keeps the card. A
// commentary that already has a title, or that is removed, is not in the
// plan. cardTitle gives the title of a dataset card ID.
func CommentaryTitles(list []Ruling, cardTitle func(id string) string) []TitlePlan {
	rules := map[string]string{}

	for i := range list {
		r := &list[i]
		if r.Kind == KindRule && !Removed(r.Status) {
			t := strings.TrimSpace(Plain(r.Latest.Question))
			rules[NormTitle(t)] = t
			rules["record:"+r.ID] = t
		}
	}

	var out []TitlePlan

	for i := range list {
		r := list[i]
		if r.Kind != KindCommentary || r.EntryTitle != "" || Removed(r.Status) ||
			r.Status == StatusWithdrawn {
			continue
		}

		p := TitlePlan{Ruling: r, Rules: citedRules(r.Latest.AASource, rules)}
		if len(p.Rules) == 0 {
			continue
		}

		p.Cards = cardTitles(r.Latest.Cards, cardTitle)
		p.Now = firstTitle(r.Latest.Cards, cardTitle)
		p.Title, p.Why = planTitle(r, p)
		out = append(out, p)
	}

	return out
}

// citedRules returns the glossary rules that a RulesSource links, by their
// page title or their record ID.
func citedRules(source string, rules map[string]string) []string {
	var out []string

	for _, ref := range SourceRefs(source) {
		if ref.Page == "" {
			continue
		}

		page, _, _ := strings.Cut(ref.Page, "#")

		t, ok := rules[page]
		if !ok {
			t, ok = rules[NormTitle(strings.ReplaceAll(page, "_", " "))]
		}

		if ok && !slices.Contains(out, t) {
			out = append(out, t)
		}
	}

	return out
}

// cardTitles returns the distinct card titles. An evil twin is the same
// card as its original.
func cardTitles(ids []string, cardTitle func(id string) string) []string {
	var out []string

	for _, id := range ids {
		t := strings.TrimSpace(strings.TrimSuffix(cardTitle(id), "(Evil Twin)"))
		if t != "" && !slices.Contains(out, t) {
			out = append(out, t)
		}
	}

	slices.Sort(out)

	return out
}

func firstTitle(ids []string, cardTitle func(id string) string) string {
	for _, id := range ids {
		if t := cardTitle(id); t != "" {
			return t
		}
	}

	return ""
}

func planTitle(r Ruling, p TitlePlan) (title, why string) {
	text := strings.ToLower(Plain(r.Latest.Answer))

	switch {
	case len(p.Rules) > 1:
		return "", fmt.Sprintf("cites %d rules: pick one by hand", len(p.Rules))
	case CargoWhere(r.Latest.AAPages) != "":
		return p.Rules[0], "a card query: each card with the text"
	case len(p.Cards) == 0:
		return p.Rules[0], "no card"
	case len(p.Cards) == 1:
		return "", "about one card: " + p.Cards[0]
	case strings.Contains(text, "this card"):
		return "", "the text says \"this card\""
	}

	for _, c := range p.Cards {
		if strings.Contains(text, strings.ToLower(c)) {
			return "", "the text names its card " + c
		}
	}

	return p.Rules[0], fmt.Sprintf("%d cards, general text", len(p.Cards))
}

// SetEntryTitle sets the glossary title of a ruling. Empty uses the first
// card again.
func (s *Store) SetEntryTitle(ctx context.Context, id, title string) error {
	if !IsUUID(id) {
		return ErrNotFound
	}

	tag, err := s.db.Exec(ctx,
		`UPDATE keyforge_learn.rulings SET entry_title = $2, updated_at = now() WHERE id = $1`,
		id, strings.TrimSpace(title))
	if err != nil {
		return fmt.Errorf("set the entry title: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}

	return nil
}
