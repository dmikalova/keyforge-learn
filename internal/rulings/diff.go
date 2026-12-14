package rulings

import (
	"slices"
	"strings"
	"unicode"
)

// The operations of a DiffPart.
const (
	DiffSame   = "="
	DiffDelete = "-"
	DiffInsert = "+"
)

// DiffPart is a run of words that two texts share, or that only one has.
type DiffPart struct {
	Op   string `json:"op"`
	Text string `json:"text"`
}

// diffLimit is the most words of a text that Diff compares word by word.
// Longer texts show as one deletion and one insertion.
const diffLimit = 2000

// Diff returns the word changes from a to b. The parts keep the spaces, so
// the texts of the DiffSame and DiffInsert parts make b.
func Diff(a, b string) []DiffPart {
	x, y := diffWords(a), diffWords(b)
	if len(x) > diffLimit || len(y) > diffLimit {
		return compact([]DiffPart{{DiffDelete, a}, {DiffInsert, b}})
	}

	// lcs[i][j] is the length of the longest common run of x[i:] and y[j:].
	lcs := make([][]int, len(x)+1)
	for i := range lcs {
		lcs[i] = make([]int, len(y)+1)
	}

	for i, v := range slices.Backward(x) {
		for j := len(y) - 1; j >= 0; j-- {
			if v == y[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}

	var out []DiffPart

	i, j := 0, 0
	for i < len(x) || j < len(y) {
		switch {
		case i < len(x) && j < len(y) && x[i] == y[j]:
			out = append(out, DiffPart{DiffSame, x[i]})
			i++
			j++
		case j < len(y) && (i == len(x) || lcs[i][j+1] > lcs[i+1][j]):
			out = append(out, DiffPart{DiffInsert, y[j]})
			j++
		default:
			out = append(out, DiffPart{DiffDelete, x[i]})
			i++
		}
	}

	return compact(out)
}

// Changed reports whether a diff has a deletion or an insertion.
func Changed(parts []DiffPart) bool {
	for _, p := range parts {
		if p.Op != DiffSame {
			return true
		}
	}

	return false
}

// diffWords splits s into words, each with the spaces after it.
func diffWords(s string) []string {
	var (
		out []string
		b   strings.Builder
	)

	space := false

	for _, r := range s {
		if space && !unicode.IsSpace(r) {
			out = append(out, b.String())
			b.Reset()
		}

		space = unicode.IsSpace(r)
		b.WriteRune(r)
	}

	if b.Len() > 0 {
		out = append(out, b.String())
	}

	return out
}

// compact joins the next parts of one operation and drops the empty parts.
func compact(parts []DiffPart) []DiffPart {
	var out []DiffPart

	for _, p := range parts {
		if p.Text == "" {
			continue
		}

		if n := len(out); n > 0 && out[n-1].Op == p.Op {
			out[n-1].Text += p.Text

			continue
		}

		out = append(out, p)
	}

	return out
}
