package content

import (
	"cmp"
	"strings"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

// Record is a ruling that a glossary title names.
type Record struct {
	ID, Key string
}

// Records maps each glossary title of the rulings, in rulings.NormTitle
// form, to its ruling: a rule by its term, its term without "(X)" and its
// rulebook heading, then the timing chart and the quick answers. The first
// ruling of a title wins, as the links of the glossary do.
func Records(list []rulings.Ruling) map[string]Record {
	out := map[string]Record{}

	add := func(title string, r *rulings.Ruling) {
		k := rulings.NormTitle(title)
		if _, ok := out[k]; k != "" && !ok {
			out[k] = Record{ID: r.ID, Key: r.ImportKey}
		}
	}

	for _, kind := range []string{rulings.KindRule, rulings.KindTiming, rulings.KindQuick} {
		for i := range list {
			r := &list[i]
			if r.Kind != kind {
				continue
			}

			q := rulings.Plain(r.Latest.Question)

			switch kind {
			case rulings.KindTiming:
				add(rulings.TimingChart, r)
			case rulings.KindRule:
				add(q, r)
				add(withoutParens(q), r)
				add(r.MBRHeading, r)
			default:
				add(q, r)
			}
		}
	}

	for alias, title := range rulings.PageAliases {
		if rec, ok := out[rulings.NormTitle(title)]; ok {
			if _, taken := out[rulings.NormTitle(alias)]; !taken {
				out[rulings.NormTitle(alias)] = rec
			}
		}
	}

	return out
}

// darkness is the house of the Certain Darkness cards, which the gallery
// puts after the other houses.
const darkness = "darkness"

// GalleryOrder compares two cards as the card gallery orders them: the
// cards with a house first, by house, then by title.
func GalleryOrder(houseA, titleA, houseB, titleB string) int {
	return cmp.Or(
		compareBool(houseA == "", houseB == ""),
		compareBool(houseA == darkness, houseB == darkness),
		cmp.Compare(houseA, houseB),
		cmp.Compare(strings.ToLower(titleA), strings.ToLower(titleB)),
	)
}

// compareBool orders false before true.
func compareBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	}

	return -1
}

// EntryKind is the glossary kind of a ruling of the kind: a FAQ with a
// card is a card FAQ.
func EntryKind(kind string, card bool) string {
	switch kind {
	case rulings.KindRuling:
		return KindFFG
	case rulings.KindRule:
		return KindRule
	case rulings.KindTiming:
		return KindTiming
	case rulings.KindQuick:
		return KindQuick
	case rulings.KindCommentary:
		return KindCommentary
	case rulings.KindOpen:
		return KindOpen
	case rulings.KindErrata:
		return KindErrata
	}

	if card {
		return KindCardFAQ
	}

	return KindFAQ
}

// EntryTitle is the title of the glossary entry of one ruling: the term of
// a rule, the timing chart, the first card, or the start of the question.
func EntryTitle(kind string, c rulings.Content, card string) string {
	q := rulings.Plain(c.Question)

	switch kind {
	case rulings.KindRule, rulings.KindQuick, rulings.KindErrata:
		return q
	case rulings.KindTiming:
		return rulings.TimingChart
	}

	return cmp.Or(card, shortText(q), shortText(rulings.Plain(c.Answer)))
}
