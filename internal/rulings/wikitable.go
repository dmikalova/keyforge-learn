package rulings

import "strings"

// wikiTables writes each wikitext table ({| … |}) as a Markdown table. The
// first row is the header. Run it after the links become Markdown, so that
// a pipe in a cell is a cell mark or an attribute mark, never a link mark.
func wikiTables(s string) string {
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))

	for i := 0; i < len(lines); i++ {
		if !strings.HasPrefix(strings.TrimSpace(lines[i]), "{|") {
			out = append(out, lines[i])

			continue
		}

		end := i + 1
		for end < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[end]), "|}") {
			end++
		}

		out = append(out, "", tableMarkdown(tableRows(lines[i+1:min(end, len(lines))])), "")
		i = end
	}

	return strings.Join(out, "\n")
}

// tableRows splits the lines inside a wikitext table into rows of cells.
func tableRows(lines []string) [][]string {
	var (
		rows [][]string
		row  []string
	)

	for _, l := range lines {
		t := strings.TrimSpace(l)

		switch {
		case strings.HasPrefix(t, "|+"):
			// A caption has no place in a Markdown table.
		case strings.HasPrefix(t, "|-"):
			if len(row) > 0 {
				rows = append(rows, row)
			}

			row = nil
		case strings.HasPrefix(t, "!"):
			row = append(row, splitCells(t[1:], "!!")...)
		case strings.HasPrefix(t, "|"):
			row = append(row, splitCells(t[1:], "||")...)
		case t != "" && len(row) > 0:
			// A line without a mark goes on in the cell before it.
			row[len(row)-1] += " " + t
		}
	}

	if len(row) > 0 {
		rows = append(rows, row)
	}

	return rows
}

// splitCells splits one line of cells and drops the attributes before a
// single pipe, as in `style="…" | text`.
func splitCells(line, sep string) []string {
	parts := strings.Split(line, sep)
	for i, p := range parts {
		if j := strings.LastIndex(p, "|"); j >= 0 {
			p = p[j+1:]
		}

		parts[i] = strings.TrimSpace(p)
	}

	return parts
}

// tableMarkdown writes rows as a Markdown table with the first row as the
// header. A short row gets empty cells.
func tableMarkdown(rows [][]string) string {
	if len(rows) == 0 {
		return ""
	}

	width := 0
	for _, r := range rows {
		width = max(width, len(r))
	}

	var b strings.Builder

	line := func(cells []string) {
		b.WriteString("|")

		for c := range width {
			cell := ""
			if c < len(cells) {
				cell = cells[c]
			}

			b.WriteString(" " + cell + " |")
		}

		b.WriteString("\n")
	}

	line(rows[0])
	line(strings.Split(strings.Repeat("---,", width-1)+"---", ","))

	for _, r := range rows[1:] {
		line(r)
	}

	return strings.TrimRight(b.String(), "\n")
}
