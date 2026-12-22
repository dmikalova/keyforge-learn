package rulings

import "strings"

// Held is a new Archon Arcana block that the import does not write, because
// it looks like an open proposal. The export page of its page offers to
// import it and close the proposal into it.
type Held struct {
	Import   Imported
	Proposal Ruling
	// Share is the Similarity of the block and the proposal.
	Share float64
}

// HoldLikeProposals splits the imports into the ones to write and the new
// blocks of the AA rule pages that look like a proposal of list that is
// open. have holds the import keys of the store: a block with one is not new.
func HoldLikeProposals(ims []Imported, have map[string]bool, list []Ruling) ([]Imported, []Held) {
	var open []Ruling

	for i := range list {
		if list[i].Open() {
			open = append(open, list[i])
		}
	}

	var (
		keep []Imported
		held []Held
	)

	for _, im := range ims {
		if have[im.ImportKey] || !onAAPage(im.ImportKey) {
			keep = append(keep, im)

			continue
		}

		if h, ok := likeProposal(im, open); ok {
			held = append(held, h)

			continue
		}

		keep = append(keep, im)
	}

	return keep, held
}

func onAAPage(key string) bool {
	page, _, ok := strings.Cut(key, ":")
	if !ok {
		return false
	}

	_, ok = PageByRecord(page)

	return ok
}

// likeProposal is the open proposal that is most like the import.
func likeProposal(im Imported, open []Ruling) (Held, bool) {
	text := TextOf(im.Revision)

	var best Held

	for i := range open {
		if p := Similarity(text, TextOf(open[i].Latest.Content)); p >= SimilarAt && p > best.Share {
			best = Held{Import: im, Proposal: open[i], Share: p}
		}
	}

	return best, best.Share > 0
}
