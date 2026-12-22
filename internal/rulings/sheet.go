package rulings

import (
	"fmt"
	"io"
	"slices"
	"strings"
)

// PageSheet is the import key prefix of the unofficial rulings sheet.
const PageSheet = "sheet"

// SheetStats counts the rows of the unofficial rulings sheet.
type SheetStats struct {
	// Rows is the number of rows without the header.
	Rows int
	// Uploaded rows are on the Archon Arcana commentary page already.
	Uploaded int
	// Empty rows have no ruling text.
	Empty int
}

// The columns of the unofficial rulings sheet.
const (
	sheetText = iota
	sheetCards
	sheetJudge
	sheetEditor
	sheetApproved
	sheetUploaded
	sheetComments
	sheetColumns
)

// FromSheet maps the unofficial rulings sheet, a TSV file, to new
// commentary proposals.
// Each row is a draft, keyed by its line in the sheet. The import skips
// the uploaded rows, because the commentary page has them. The reviews of
// the sheet go into the revision note: the reviewers have no accounts.
// bpp gives the origin of a row whose comment names a Bad Penny Press issue.
func FromSheet(
	r io.Reader,
	m *Matcher,
	bpp map[int]Origin,
) ([]Imported, SheetStats, error) {
	// The sheet has no quoting: a quote mark is part of the text.
	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, SheetStats{}, fmt.Errorf("read the sheet: %w", err)
	}

	var rows [][]string

	for line := range strings.Lines(string(raw)) {
		rows = append(rows, strings.Split(strings.TrimRight(line, "\r\n"), "\t"))
	}

	var (
		out []Imported
		st  SheetStats
	)

	for i, row := range rows {
		if i == 0 {
			continue
		}

		st.Rows++

		row = append(row, make([]string, sheetColumns)...)
		text := strings.TrimSpace(row[sheetText])

		switch {
		case strings.EqualFold(strings.TrimSpace(row[sheetUploaded]), "y"):
			st.Uploaded++

			continue
		case text == "":
			st.Empty++

			continue
		}

		pages := sheetPages(row[sheetCards])
		rd := RuleData{Text: text, Pages: pages}
		cards := m.Cards(rd)

		if extra := m.Cards(RuleData{Text: text}); len(extra) > 0 {
			cards = mergeSorted(cards, extra)
		}

		var origin Origin
		if n, ok := SheetIssue(row[sheetComments]); ok {
			origin = bpp[n]
		}

		out = append(out, Imported{
			// The line number of the row in the sheet, counting the header.
			ImportKey: PageSheet + ":" + itoa(i+1),
			Seed:      true,
			Kind:      KindCommentary,
			Authority: AuthorityCommunity,
			Status:    StatusDraft,
			Change:    ChangeNew,
			Note:      sheetNote(row),
			Origin:    origin,
			Revision: Content{
				Answer:  text,
				AAType:  "Commentary",
				AAPages: pages,
				Cards:   cards,
			},
		})
	}

	return out, st, nil
}

// sheetPages writes the card column as a RulesPages value: •A•B•.
func sheetPages(col string) string {
	var names []string

	for name := range strings.SplitSeq(col, ",") {
		if name = strings.TrimSpace(name); name != "" {
			names = append(names, name)
		}
	}

	if len(names) == 0 {
		return ""
	}

	return "•" + strings.Join(names, "•") + "•"
}

// sheetNote keeps the review columns of a row.
func sheetNote(row []string) string {
	parts := []string{"From the unofficial rulings sheet."}

	add := func(label, v string) {
		if v = strings.TrimSpace(v); v != "" {
			parts = append(parts, label+": "+v+".")
		}
	}

	add("Judge review", row[sheetJudge])
	add("Editor review", row[sheetEditor])
	add("Upload approved", row[sheetApproved])
	add("Comments", strings.Join(strings.Fields(row[sheetComments]), " "))

	return strings.Join(parts, " ")
}

func mergeSorted(a, b []string) []string {
	seen := make(map[string]bool, len(a)+len(b))
	out := make([]string, 0, len(a)+len(b))

	for _, s := range append(append([]string{}, a...), b...) {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}

	slices.Sort(out)

	return out
}
