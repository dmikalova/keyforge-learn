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

	// A search without a prefix, such as lasting-effects or Lasting Effects,
	// can be the end of a key: those records come before the text matches.
	named := keyEnds(list, key)
	if len(named) >= n {
		return named[:n]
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

	out := named

	for i := range hits {
		if len(out) == n {
			break
		}

		h := &hits[i]
		if !slices.ContainsFunc(named, func(r Ruling) bool { return r.ID == h.r.ID }) {
			out = append(out, h.r)
		}
	}

	return out
}

// minKeyStart is the shortest search that lists the keys that start with
// it: a short word, such as "a", starts too many keys.
const minKeyStart = 4

// keyEnds returns the rulings whose key ends in the slug, after its prefix:
// the keys that are the slug first, then the keys that start with it, each
// shortest first. Only a slug of minKeyStart or more marks lists the keys
// that start with it.
func keyEnds(list []Ruling, slug string) []Ruling {
	if slug == "" || strings.Contains(slug, ":") {
		return nil
	}

	var exact, start []Ruling

	for i := range list {
		r := &list[i]

		_, rest, ok := strings.Cut(KeySlug(r.ImportKey), ":")

		switch {
		case !ok:
		case rest == slug:
			exact = append(exact, *r)
		case len(slug) >= minKeyStart && strings.HasPrefix(rest, slug):
			start = append(start, *r)
		}
	}

	byLen := func(a, b Ruling) int { return len(a.ImportKey) - len(b.ImportKey) }
	slices.SortStableFunc(exact, byLen)
	slices.SortStableFunc(start, byLen)

	return append(exact, start...)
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

// KeySlug is the stored form of a record key: lower case letters and digits,
// one dash between the words, and no other marks, such as
// mrb-glossary:lasting-effects for mrb-glossary:Lasting effects. The colons
// between the parts stay.
func KeySlug(key string) string {
	parts := strings.Split(strings.ToLower(strings.TrimSpace(key)), ":")
	for i, p := range parts {
		parts[i] = slugPart(p)
	}

	return strings.Join(parts, ":")
}

// slugPart is one part of a key slug. A space, "_" or "/" is a word break,
// as a dash is. Other marks, such as quotes and dots, drop out.
func slugPart(s string) string {
	var b strings.Builder

	dash := false

	for _, c := range s {
		switch {
		case unicode.IsLetter(c) || unicode.IsDigit(c):
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}

			dash = false

			b.WriteRune(c)
		case c == ' ' || c == '-' || c == '_' || c == '/':
			dash = true
		}
	}

	return b.String()
}
