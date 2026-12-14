package rulings

import "strings"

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
	// BlockMoved is a block that does not match the import at its place, so
	// the page moved its blocks. The export keeps the text of Archon Arcana.
	BlockMoved = "moved"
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
	byIndex, added := exportRulings(p, list)
	liveSpans, impSpans := ruleDataSpans(live), ruleDataSpans(imported)

	var (
		out  Built
		b    strings.Builder
		last int
	)

	for i, sp := range liveSpans {
		r, ok := byIndex[i]
		if !ok || i >= len(impSpans) {
			continue
		}

		block := live[sp[0]:sp[1]]
		lrd := blockFields(block)
		ird := blockFields(imported[impSpans[i][0]:impSpans[i][1]])

		if sameWikitext(lrd, r.Latest.Content) {
			continue
		}

		change := BlockChange{
			Index: i, RulingID: r.ID, Live: block, Export: block, Ours: r.Latest.Wikitext(),
		}
		ours := !sameWikitext(ird, r.Latest.Content)
		aa := lrd != ird

		switch {
		case !sameRuling(lrd, ird):
			change.State = BlockMoved
		case ours && aa:
			change.State = BlockBoth
		case ours:
			change.State = BlockOurs
		default:
			change.State = BlockAA
		}

		if change.State == BlockOurs || change.State == BlockBoth {
			change.Export = change.Ours
			b.WriteString(live[last:sp[0]])
			b.WriteString(change.Export)
			last = sp[1]
		}

		out.Changes = append(out.Changes, change)
	}

	b.WriteString(live[last:])

	text := b.String()
	if len(added) > 0 {
		text = strings.TrimRight(text, "\n") + "\n"
		for _, r := range added {
			w := r.Latest.Wikitext()
			text += "\n==" + p.Heading + "==\n" + w + "\n"
			out.Changes = append(out.Changes, BlockChange{
				State: BlockNew, Index: -1, RulingID: r.ID, Export: w, Ours: w,
			})
		}
	}

	out.Text = spaceRulings(text)
	out.Spacing = LineDiff(text, out.Text, 1)
	out.Unimported = max(0, len(liveSpans)-len(impSpans))

	return out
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
