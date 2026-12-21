package rulings

import (
	"errors"
	"slices"
	"strings"
)

// The states of a BlockChange: who changed the block since the import.
const (
	// BlockOurs is a block that only the review changed. The export writes
	// the newest revision.
	BlockOurs = "ours"
	// BlockAA is a block that only Archon Arcana changed. The export keeps
	// the text of Archon Arcana.
	BlockAA = "aa"
	// BlockBoth is a block that both changed. The export writes the newest
	// revision.
	BlockBoth = "both"
	// BlockNew is a published ruling that the page does not have yet. The
	// export adds it at the end.
	BlockNew = "new"
	// BlockAANew is a block that Archon Arcana has and the import does not.
	// The export keeps it.
	BlockAANew = "aa-new"
	// BlockAALink is a block that Archon Arcana has and the import does
	// not, with the text of a published ruling of the review that has no
	// block yet, such as a ruling that an export added. Link them so that
	// the export does not add the ruling again.
	BlockAALink = "aa-link"
	// BlockRemoved is a block of a ruling that the review deleted or merged
	// into another. The export removes the block.
	BlockRemoved = "removed"
)

// BlockChange is one ruling block that differs between Archon Arcana and
// the review.
type BlockChange struct {
	State string
	// Index is the place of the block on the page, or -1 for a new block.
	Index    int
	RulingID string
	// Live and Export are the block on Archon Arcana and in the export. A
	// new block has no Live text.
	Live, Export string
	// Ours is the newest revision of the ruling as wikitext.
	Ours string
	// Same is true for a BlockAALink block that holds the newest revision
	// of its ruling, so it can be linked with no question.
	Same bool
}

// Built is the export of a page from its live source.
type Built struct {
	// Text is the page source to copy to Archon Arcana.
	Text    string
	Changes []BlockChange
	// Spacing are the whitespace changes: a blank line between rulings.
	Spacing []Hunk
	// Unimported is the number of blocks of the live page after the last
	// block of the import.
	Unimported int
}

// Build writes the export of a page from its live source. imported is the
// source that the import read. For each block it compares Archon Arcana,
// the import and the newest revision, so an edit on Archon Arcana stays
// unless the review changed the ruling too.
func Build(live, imported string, p AAPage, list []Ruling) Built {
	byIndex, added, gone := exportRulings(p, list)
	liveSpans, impSpans := ruleDataSpans(live), ruleDataSpans(imported)
	align := AlignBlocks(ParseRuleData(imported), ParseRuleData(live))

	var (
		out  Built
		b    strings.Builder
		last int
	)

	for i, sp := range liveSpans {
		j := -1
		if i < len(align) {
			j = align[i]
		}

		if j < 0 {
			block := live[sp[0]:sp[1]]
			change := BlockChange{State: BlockAANew, Index: i, Live: block, Export: block}

			fields := blockFields(block)
			if k := sameAsAdded(fields, added); k >= 0 {
				change.State, change.RulingID = BlockAALink, added[k].ID
				change.Ours = added[k].Latest.Wikitext()
				change.Same = sameWikitext(fields, added[k].Latest.Content)
				added = slices.Delete(added, k, k+1)
			} else if k := sameAsAdded(fields, gone); k >= 0 {
				change.State, change.RulingID = BlockAALink, gone[k].ID
				change.Ours = gone[k].Latest.Wikitext()
				change.Same = sameWikitext(fields, gone[k].Latest.Content)
				gone = slices.Delete(gone, k, k+1)
			} else {
				out.Unimported++
			}

			out.Changes = append(out.Changes, change)

			continue
		}

		r, ok := byIndex[j]
		if !ok || j >= len(impSpans) {
			continue
		}

		block := live[sp[0]:sp[1]]
		change, write := blockChange(r, block, imported[impSpans[j][0]:impSpans[j][1]])

		if change.State == "" {
			continue
		}

		change.Index = i

		if write {
			start, end := sp[0], sp[1]
			if change.State == BlockRemoved {
				start, end = sectionSpan(live, sp)
			}

			b.WriteString(live[last:start])
			b.WriteString(change.Export)
			last = end
		}

		out.Changes = append(out.Changes, change)
	}

	b.WriteString(live[last:])

	text := b.String()
	if len(added) > 0 {
		text = strings.TrimRight(text, "\n") + "\n"
		for i := range added {
			r := &added[i]

			w := r.Latest.Wikitext()
			text += "\n==" + p.Heading + "==\n" + w + "\n"
			out.Changes = append(out.Changes, BlockChange{
				State: BlockNew, Index: -1, RulingID: r.ID, Export: w, Ours: w,
			})
		}
	}

	out.Text = spaceRulings(text)
	out.Spacing = LineDiff(text, out.Text, 1)

	return out
}

// sameAsAdded is the index of the added ruling that a block holds, or -1.
func sameAsAdded(block RuleData, added []Ruling) int {
	for k := range added {
		ours, ok := LiveBlock(added[k].Latest.Wikitext(), 0)
		if !ok {
			continue
		}

		// The pages do not count: one page of the rulebook has many rulings.
		bq, ba := block.QuestionAnswer()
		oq, oa := ours.QuestionAnswer()

		if (bq != "" && bq == oq) || (ba != "" && ba == oa) ||
			prefix(block.Text, 40) == prefix(ours.Text, 40) {
			return k
		}
	}

	return -1
}

// blockChange compares a live block with the imported block and the newest
// revision of its ruling. It returns no state when the block is the newest
// revision, and true when the export writes Export in place of the block.
func blockChange(r Ruling, block, importedBlock string) (BlockChange, bool) {
	change := BlockChange{RulingID: r.ID, Live: block, Export: block, Ours: r.Latest.Wikitext()}

	if Removed(r.Status) {
		change.State, change.Export, change.Ours = BlockRemoved, "", ""

		return change, true
	}

	lrd, ird := blockFields(block), blockFields(importedBlock)
	if sameWikitext(lrd, r.Latest.Content) {
		return change, false
	}

	ours := !sameWikitext(ird, r.Latest.Content)
	aa := !sameBlock(lrd, ird)

	switch {
	case ours && aa:
		change.State = BlockBoth
	case ours:
		change.State = BlockOurs
	default:
		change.State = BlockAA

		return change, false
	}

	change.Export = change.Ours

	return change, true
}

// sectionSpan widens the span of a block to its heading when the heading
// holds only this block, so that a removed block leaves no empty section.
func sectionSpan(page string, sp [2]int) (int, int) {
	before := strings.TrimRight(page[:sp[0]], " \t\n")
	nl := strings.LastIndexByte(before, '\n') + 1

	head := before[nl:]
	if !strings.HasPrefix(head, "==") || !strings.HasSuffix(head, "==") {
		return sp[0], sp[1]
	}

	rest := strings.TrimLeft(page[sp[1]:], " \t\n")
	if rest != "" && !strings.HasPrefix(rest, "==") {
		return sp[0], sp[1]
	}

	// Drop the line break after the block too, so no blank line stays.
	end := sp[1]
	if strings.HasPrefix(page[end:], "\n") {
		end++
	}

	return nl, end
}

// blockFields reads the fields of one {{RuleData}} block.
func blockFields(block string) RuleData {
	return fields(block[len("{{RuleData") : len(block)-2])
}

// sameRuling reports whether two blocks hold one ruling: the same pages,
// question, answer or start of the text. A small edit keeps one of them.
func sameRuling(a, b RuleData) bool {
	aq, aa := a.QuestionAnswer()
	bq, ba := b.QuestionAnswer()

	return (a.Pages != "" && a.Pages == b.Pages) ||
		(aq != "" && aq == bq) ||
		aa == ba ||
		prefix(a.Text, 40) == prefix(b.Text, 40)
}

func prefix(s string, n int) string {
	for i := range s {
		if n == 0 {
			return s[:i]
		}

		n--
	}

	return s
}

// spaceRulings puts a blank line between a ruling block and the heading
// after it, so that the rulings on the page stand apart.
func spaceRulings(s string) string {
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))

	for i, l := range lines {
		out = append(out, l)

		if l == "}}" && i+1 < len(lines) && strings.HasPrefix(lines[i+1], "==") {
			out = append(out, "")
		}
	}

	return strings.Join(out, "\n")
}

// LiveBlock returns the block with the index i of a page source, or false.
func LiveBlock(source string, i int) (RuleData, bool) {
	for _, rd := range ParseRuleData(source) {
		if rd.Index == i {
			return rd, true
		}
	}

	return RuleData{}, false
}

// ErrNoPlace is a new live block with no imported block before it, so the
// saved import has no place for it.
var ErrNoPlace = errors.New("the block has no imported block before it")

// InsertBlock adds the live block i, which the saved import does not have,
// to the saved source after the imported block of the live block before it.
// It returns the new saved source and the index of the block in it.
func InsertBlock(saved, live string, i int) (string, int, error) {
	align := AlignBlocks(ParseRuleData(saved), ParseRuleData(live))
	liveSpans, savedSpans := ruleDataSpans(live), ruleDataSpans(saved)

	if i < 0 || i >= len(align) || i >= len(liveSpans) || align[i] >= 0 {
		return "", 0, ErrNotFound
	}

	k := i - 1
	for k >= 0 && align[k] < 0 {
		k--
	}

	if k < 0 {
		return "", 0, ErrNoPlace
	}

	// Take only block i, with the heading before it. The other new blocks
	// between k and i stay new, so they keep their own import and link.
	at := savedSpans[align[k]][1]
	text := live[liveSpans[i-1][1]:liveSpans[i][1]]

	return saved[:at] + text + saved[at:], align[k] + 1, nil
}

// ReplaceBlock puts the live block i in place of its imported block in the
// saved source. The export then counts the live text as seen, so it writes
// the newest revision over it.
func ReplaceBlock(saved, live string, i int) (string, error) {
	align := AlignBlocks(ParseRuleData(saved), ParseRuleData(live))
	liveSpans, savedSpans := ruleDataSpans(live), ruleDataSpans(saved)

	if i < 0 || i >= len(align) || i >= len(liveSpans) || align[i] < 0 ||
		align[i] >= len(savedSpans) {
		return "", ErrNotFound
	}

	sp, lp := savedSpans[align[i]], liveSpans[i]

	return saved[:sp[0]] + live[lp[0]:lp[1]] + saved[sp[1]:], nil
}
