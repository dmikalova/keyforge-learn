package rulings

// AlignBlocks matches the blocks of a new page source to the blocks of the
// old one. It returns, for each new block, the index of the old block, or
// -1 for a block that is new. Equal blocks match first, in order; then each
// changed block between them matches an old block of the same ruling. So a
// block that somebody added or removed on Archon Arcana does not move the
// import keys of the blocks after it. Last, a block that moved to another
// place on the page matches its old block out of order.
func AlignBlocks(old, cur []RuleData) []int {
	out := make([]int, len(cur))
	for i := range out {
		out[i] = -1
	}

	pairs := equalPairs(old, cur)
	pairs = append(pairs, [2]int{len(old), len(cur)})

	oi, ni := 0, 0
	for _, p := range pairs {
		matchGap(old[oi:p[0]], cur[ni:p[1]], oi, ni, out)

		if p[0] < len(old) {
			out[p[1]] = p[0]
		}

		oi, ni = p[0]+1, p[1]+1
	}

	matchMoved(old, cur, out)

	return out
}

// matchMoved matches each new block that is still unmatched with an old
// block that no new block took: an equal block first, then a block of the
// same ruling.
func matchMoved(old, cur []RuleData, out []int) {
	used := make([]bool, len(old))

	for _, j := range out {
		if j >= 0 {
			used[j] = true
		}
	}

	for _, same := range []func(a, b RuleData) bool{sameBlock, sameRuling} {
		for i, b := range cur {
			if out[i] >= 0 {
				continue
			}

			for j := range old {
				if !used[j] && same(old[j], b) {
					out[i], used[j] = j, true

					break
				}
			}
		}
	}
}

// equalPairs returns the longest run of equal blocks in both, as pairs of
// an old and a new index.
func equalPairs(old, cur []RuleData) [][2]int {
	n, m := len(old), len(cur)
	w := m + 1
	lcs := make([]int32, (n+1)*w)

	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			switch {
			case sameBlock(old[i], cur[j]):
				lcs[i*w+j] = lcs[(i+1)*w+j+1] + 1
			case lcs[(i+1)*w+j] >= lcs[i*w+j+1]:
				lcs[i*w+j] = lcs[(i+1)*w+j]
			default:
				lcs[i*w+j] = lcs[i*w+j+1]
			}
		}
	}

	var out [][2]int

	for i, j := 0, 0; i < n && j < m; {
		switch {
		case sameBlock(old[i], cur[j]):
			out = append(out, [2]int{i, j})
			i++
			j++
		case lcs[(i+1)*w+j] >= lcs[i*w+j+1]:
			i++
		default:
			j++
		}
	}

	return out
}

// matchGap matches the changed blocks between two equal ones: each new
// block takes the next old block of the same ruling.
func matchGap(old, cur []RuleData, oi, ni int, out []int) {
	next := 0

	for j, b := range cur {
		for k := next; k < len(old); k++ {
			if sameRuling(old[k], b) {
				out[ni+j] = oi + k
				next = k + 1

				break
			}
		}
	}
}

func sameBlock(a, b RuleData) bool {
	return sameText(a.Text, b.Text) && a.Type == b.Type && a.Date == b.Date &&
		a.Source == b.Source &&
		a.Pages == b.Pages &&
		a.Option1 == b.Option1
}
