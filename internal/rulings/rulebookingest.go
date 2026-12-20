package rulings

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The kinds of rulebook defect. A PDF conversion makes them.
const (
	// DefectStray is a line of one or two characters, such as a lone "a".
	DefectStray = "stray line"
	// DefectSplit is a paragraph that ends mid-sentence, with the rest of
	// the sentence in the next paragraph: an extra blank line.
	DefectSplit = "split paragraph"
	// DefectNoHeading is an Archon Arcana glossary page without a rulebook
	// heading. Its text is often merged into the entry before it.
	DefectNoHeading = "no heading"
)

// RulebookDefect is one likely conversion error in a rulebook Markdown.
type RulebookDefect struct {
	// Line is the 1-based line, or 0 for a missing heading.
	Line int
	Kind string
	Text string
}

func (d RulebookDefect) String() string {
	if d.Line == 0 {
		return fmt.Sprintf("%s: %s", d.Kind, d.Text)
	}

	return fmt.Sprintf("line %d: %s: %s", d.Line, d.Kind, d.Text)
}

// structural is a Markdown line that is not prose: a heading, a list item,
// a table row, HTML, a quote or an image.
var structural = regexp.MustCompile(`^\s*(#|[-*+] |\d+[.)] |\||<|>|!\[)`)

// RulebookDefects returns the likely conversion errors of a rulebook
// Markdown. aaTitles are the Archon Arcana glossary page titles; a page
// that no rule of entries names is a missing heading.
func RulebookDefects(md string, entries []MBREntry, aaTitles []string) []RulebookDefect {
	lines := strings.Split(md, "\n")

	var out []RulebookDefect

	inComment := false

	// prev is the last prose line before a blank line, and prevAt its line.
	prev, prevAt, blank := "", 0, false

	for i, raw := range lines {
		line := strings.TrimSpace(raw)

		if strings.HasPrefix(line, "<!--") {
			inComment = !strings.Contains(line, "-->")

			continue
		}

		if inComment {
			inComment = !strings.Contains(line, "-->")

			continue
		}

		if line == "" {
			blank = true

			continue
		}

		if structural.MatchString(line) {
			prev, blank = "", false

			continue
		}

		if utf8.RuneCountInString(line) <= 2 {
			out = append(out, RulebookDefect{Line: i + 1, Kind: DefectStray, Text: line})

			continue
		}

		if blank && prev != "" && openEnd(prev) && lowerStart(line) {
			out = append(out, RulebookDefect{
				Line: prevAt, Kind: DefectSplit, Text: tail(prev) + " ¶ " + head(line),
			})
		}

		prev, prevAt, blank = line, i+1, false
	}

	named := map[string]bool{}

	for _, e := range entries {
		if e.Kind == KindRule || e.Kind == KindTiming {
			named[NormTitle(e.Title)] = true
			if a, ok := mbrAliases[NormTitle(e.Title)]; ok {
				named[NormTitle(a)] = true
			}
		}
	}

	for _, t := range aaTitles {
		if !named[NormTitle(t)] {
			out = append(out, RulebookDefect{Kind: DefectNoHeading, Text: t})
		}
	}

	return out
}

// openEnd reports whether a prose line stops mid-sentence.
func openEnd(s string) bool {
	r, _ := utf8.DecodeLastRuneInString(strings.TrimRight(s, "_* "))

	return unicode.IsLetter(r) || r == ','
}

func lowerStart(s string) bool {
	r, _ := utf8.DecodeRuneInString(strings.TrimLeft(s, "_* "))

	return unicode.IsLower(r)
}

func tail(s string) string {
	if f := strings.Fields(s); len(f) > 6 {
		return "…" + strings.Join(f[len(f)-6:], " ")
	}

	return s
}

func head(s string) string {
	if f := strings.Fields(s); len(f) > 6 {
		return strings.Join(f[:6], " ") + "…"
	}

	return s
}

// RulebookChanges compares the glossary rules of two rulebooks and returns
// the agentic proposals for the changes: new wording for a changed rule, a
// new rule, and a review request for a rule that is gone. Each wording or
// flag names its ruling by "mbr:" and the old heading.
func RulebookChanges(batch string, old, cur []MBREntry) AgenticFile {
	f := AgenticFile{Batch: batch}

	before := map[string]MBREntry{}
	for _, e := range old {
		if e.Kind == KindRule {
			before[NormTitle(e.Title)] = e
		}
	}

	seen := map[string]bool{}

	for _, e := range cur {
		if e.Kind != KindRule {
			continue
		}

		key := NormTitle(e.Title)
		seen[key] = true

		o, ok := before[key]

		switch {
		case !ok:
			f.Proposals = append(f.Proposals, AgenticInput{
				Change: ChangeNew, Kind: KindRule, Question: e.Title,
				Answer: WikiFromMarkdown(e.Body),
				Note:   batch + " adds the rule " + e.Title + ".",
			})
		case squash(o.Body) != squash(e.Body):
			f.Proposals = append(f.Proposals, AgenticInput{
				Change: ChangeWording, Ruling: "mbr:" + o.Title,
				Answer: WikiFromMarkdown(e.Body),
				Note:   batch + " changes the text of " + e.Title + ".",
			})
		}
	}

	for _, e := range old {
		if e.Kind == KindRule && !seen[NormTitle(e.Title)] {
			f.Proposals = append(f.Proposals, AgenticInput{
				Change: ChangeFlag, Ruling: "mbr:" + e.Title,
				Note: batch + " has no rule " + e.Title + ". Check if it moved or is gone.",
			})
		}
	}

	return f
}

// squash makes two texts equal if only their white space differs.
func squash(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
