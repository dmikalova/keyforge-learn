package rulings

import (
	"regexp"
	"strings"
)

var (
	wikiFile = regexp.MustCompile(`\[\[(?i:File|Image):[^\]]*\]\]`)
	// boxNumber is the step number of a timing chart box, which the
	// heading after it does not need.
	boxNumber    = regexp.MustCompile(`<div class="box-number">\d+</div>`)
	wikiHeading  = regexp.MustCompile(`(?m)^=+\s*(.*?)\s*=+\s*$`)
	wikiBold     = regexp.MustCompile(`'''(.+?)'''`)
	wikiItalic   = regexp.MustCompile(`''(.+?)''`)
	wikiList     = regexp.MustCompile(`(?m)^([#*]+)\s*`)
	wikiTemplate = regexp.MustCompile(`\{\{[^{}]*\}\}`)
	// quoteLine is a line of a quote, as the rulebook errata write it:
	// "> " before each line. A leading > means nothing else in wikitext.
	quoteLine = regexp.MustCompile(`(?m)^>[ \t]?`)
	mdSpecial = strings.NewReplacer(`\`, `\\`, "`", "\\`", "<", "&lt;", ">", "&gt;")
)

// Markdown writes the wikitext of a ruling or a glossary page as Markdown:
// headings, bold, italics, lists, tables and links. link gives the target of a wiki
// link to a page, or "" for none. Images, templates other than the icons,
// and HTML tags go away, so the Markdown has no raw HTML.
func Markdown(wikitext string, link func(page string) string) string {
	s := PageBody(wikitext)
	s = wikiFile.ReplaceAllString(s, "")
	s = boxNumber.ReplaceAllString(s, "")
	s = templates.Replace(s)
	s = wikiTemplate.ReplaceAllString(s, "")
	s = breakTag.ReplaceAllString(s, "\n")
	s = htmlTag.ReplaceAllString(s, "")
	// The quote marks wait in a control character, so that the escape of >
	// keeps them.
	s = quoteLine.ReplaceAllString(s, "\x03")
	s = mdSpecial.Replace(s)
	s = strings.ReplaceAll(s, "\x03", "> ")
	s = wikiLink.ReplaceAllStringFunc(s, func(m string) string {
		p := wikiLink.FindStringSubmatch(m)
		page, text := strings.TrimSpace(p[1]), p[2]

		if text == "" {
			text = page
		}

		// A link to a section is a link inside the page, as in the timing
		// chart: the text is enough.
		if strings.Contains(page, "#") {
			return text
		}

		to := link(strings.ReplaceAll(page, "_", " "))
		if to == "" {
			return text
		}

		return "[" + text + "](" + to + ")"
	})
	s = extLink.ReplaceAllStringFunc(s, func(m string) string {
		p := extLink.FindStringSubmatch(m)
		if p[2] == "" {
			return "<" + p[1] + ">"
		}

		return "[" + p[2] + "](" + p[1] + ")"
	})
	s = wikiTables(s)
	s = wikiList.ReplaceAllStringFunc(s, func(m string) string {
		marks := strings.TrimSpace(m)
		indent := strings.Repeat("   ", len(marks)-1)

		if marks[len(marks)-1] == '#' {
			return indent + "1. "
		}

		return indent + "- "
	})
	s = wikiHeading.ReplaceAllString(s, "### $1")
	s = wikiBold.ReplaceAllString(s, "**$1**")
	s = wikiItalic.ReplaceAllString(s, "*$1*")

	return strings.TrimSpace(manyLines.ReplaceAllString(s, "\n\n")) + "\n"
}
