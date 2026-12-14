package rulings

import (
	"slices"
	"strings"
)

// DiffLine is one line of a line diff. Old and New are the line numbers in
// the two texts, from 1, or 0 for a line that the text does not have.
type DiffLine struct {
	Op       string
	Text     string
	Old, New int
}

// Hunk is a run of changed lines with the same lines around it.
type Hunk []DiffLine

// lineDiffLimit is the most changed lines in the middle that LineDiff
// compares line by line, so that the table stays below about 64 MB.
const lineDiffLimit = 4000

// LineDiff returns the changes from a to b as hunks, each with up to
// context same lines before and after its changes. Equal texts give none.
func LineDiff(a, b string, context int) []Hunk {
	x, y := strings.Split(a, "\n"), strings.Split(b, "\n")

	pre := 0
	for pre < len(x) && pre < len(y) && x[pre] == y[pre] {
		pre++
	}

	suf := 0
	for suf < len(x)-pre && suf < len(y)-pre && x[len(x)-1-suf] == y[len(y)-1-suf] {
		suf++
	}

	lines := make([]DiffLine, 0, len(x)+len(y))
	for i := range pre {
		lines = append(lines, DiffLine{DiffSame, x[i], i + 1, i + 1})
	}

	lines = append(lines, lineLCS(x[pre:len(x)-suf], y[pre:len(y)-suf], pre)...)

	for k := range suf {
		i, j := len(x)-suf+k, len(y)-suf+k
		lines = append(lines, DiffLine{DiffSame, x[i], i + 1, j + 1})
	}

	return hunks(lines, context)
}

// lineLCS diffs the middle lines. off is the number of lines before them.
func lineLCS(x, y []string, off int) []DiffLine {
	var out []DiffLine

	if len(x) > lineDiffLimit || len(y) > lineDiffLimit {
		for i, l := range x {
			out = append(out, DiffLine{DiffDelete, l, off + i + 1, 0})
		}

		for j, l := range y {
			out = append(out, DiffLine{DiffInsert, l, 0, off + j + 1})
		}

		return out
	}

	w := len(y) + 1
	// lcs[i*w+j] is the length of the longest common run of x[i:] and y[j:].
	lcs := make([]int32, (len(x)+1)*w)

	for i, xl := range slices.Backward(x) {
		for j, yl := range slices.Backward(y) {
			if xl == yl {
				lcs[i*w+j] = lcs[(i+1)*w+j+1] + 1
			} else {
				lcs[i*w+j] = max(lcs[(i+1)*w+j], lcs[i*w+j+1])
			}
		}
	}

	i, j := 0, 0
	for i < len(x) || j < len(y) {
		switch {
		case i < len(x) && j < len(y) && x[i] == y[j]:
			out = append(out, DiffLine{DiffSame, x[i], off + i + 1, off + j + 1})
			i++
			j++
		case i < len(x) && (j == len(y) || lcs[(i+1)*w+j] >= lcs[i*w+j+1]):
			out = append(out, DiffLine{DiffDelete, x[i], off + i + 1, 0})
			i++
		default:
			out = append(out, DiffLine{DiffInsert, y[j], 0, off + j + 1})
			j++
		}
	}

	return out
}

// hunks keeps the changed lines and context same lines around each.
func hunks(lines []DiffLine, context int) []Hunk {
	keep := make([]bool, len(lines))

	for k, l := range lines {
		if l.Op == DiffSame {
			continue
		}

		for c := max(0, k-context); c <= min(len(lines)-1, k+context); c++ {
			keep[c] = true
		}
	}

	var (
		out []Hunk
		cur Hunk
	)

	for k, l := range lines {
		if !keep[k] {
			if len(cur) > 0 {
				out = append(out, cur)
				cur = nil
			}

			continue
		}

		cur = append(cur, l)
	}

	if len(cur) > 0 {
		out = append(out, cur)
	}

	return out
}
