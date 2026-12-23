package rulings

import (
	"slices"
	"strings"
	"unicode"
)

// SimilarAt is the share of the words that two rulings must have in common,
// in order, to count as one ruling written twice.
const SimilarAt = 0.6

// Similarity is the share of the words of two wikitexts that they have in
// common, in order: 1 for the same words, 0 for no common word. It ignores
// case, punctuation and wiki markup.
func Similarity(a, b string) float64 {
	wa, wb := words(a), words(b)
	if len(wa)+len(wb) == 0 {
		return 1
	}

	return 2 * float64(lcs(wa, wb)) / float64(len(wa)+len(wb))
}

// TextOf is the question and the answer of a content as one text, for a
// comparison.
func TextOf(c Content) string {
	return strings.TrimSpace(c.Question + " " + c.Answer)
}

func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(Plain(s)), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	})
}

// lcs is the length of the longest common subsequence of two word lists.
func lcs(a, b []string) int {
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)

	for i := range a {
		for j := range b {
			switch {
			case a[i] == b[j]:
				cur[j+1] = prev[j] + 1
			case prev[j+1] >= cur[j]:
				cur[j+1] = prev[j+1]
			default:
				cur[j+1] = cur[j]
			}
		}

		prev, cur = cur, prev
	}

	return prev[len(b)]
}

// Find returns at most n rulings that match a search, the best first. A
// search for an import key, an import key from before the record IDs or an
// ID finds that ruling. Otherwise each word
// of the search must start a word of the text or the Archon Arcana pages
// of the ruling, and more matched words rank higher.
func Find(list []Ruling, query string, n int) []Ruling {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil
	}

	key, legacy := KeySlug(query), KeySlug(RecordID(strings.ToLower(query)))

	var byKey []Ruling

	for i := range list {
		r := &list[i]

		k := KeySlug(r.ImportKey)
		if k == key || k == legacy || strings.EqualFold(r.ID, query) {
			return []Ruling{*r}
		}

		// A part of a key, such as community-commentary:17, lists the
		// records whose key starts with it.
		if strings.Contains(key, ":") && k != "" && strings.HasPrefix(k, key) {
			byKey = append(byKey, *r)
		}
	}

	if len(byKey) > 0 {
		slices.SortFunc(byKey, func(a, b Ruling) int { return len(a.ImportKey) - len(b.ImportKey) })

		return byKey[:min(n, len(byKey))]
	}

	terms := words(query)
	type hit struct {
		r     Ruling
		score int
	}

	var hits []hit

	for i := range list {
		r := &list[i]

		ws := words(TextOf(r.Latest.Content) + " " + r.Latest.AAPages + " " + r.Latest.AASource)
		if score := prefixHits(terms, ws); score == len(terms) {
			hits = append(hits, hit{*r, len(ws)})
		}
	}

	// A shorter ruling with every word is the closer match.
	slices.SortStableFunc(hits, func(a, b hit) int { return a.score - b.score })

	out := make([]Ruling, 0, min(n, len(hits)))
	hs := hits[:min(n, len(hits))]
	for i := range hs {
		h := &hs[i]

		out = append(out, h.r)
	}

	return out
}

// prefixHits counts the terms that start a word.
func prefixHits(terms, ws []string) int {
	n := 0

	for _, t := range terms {
		if slices.ContainsFunc(ws, func(w string) bool { return strings.HasPrefix(w, t) }) {
			n++
		}
	}

	return n
}

// Open reports whether the ruling is a proposal in the review that was
// never published. Such a proposal can close at once as a duplicate.
func (r Ruling) Open() bool {
	return r.First == ChangeNew &&
		(r.Status == StatusIdea || r.Status == StatusDraft || r.Status == StatusInReview)
}

// keySep are the marks that a key can have between its words.
var keySep = strings.NewReplacer(" ", "-", "_", "-")

// KeySlug is the form of a record key for a match: lower case, with a dash
// between the words, so that mrb-glossary:Lasting effects and
// mrb-glossary:lasting-effects are the same key.
func KeySlug(key string) string {
	return keySep.Replace(strings.ToLower(strings.TrimSpace(key)))
}
