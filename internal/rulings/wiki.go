// Package rulings holds the KeyForge rulings and their review.
//
// A ruling has append-only revisions. The first revisions come from the
// Archon Arcana FAQ and Card Commentary pages, which hold each ruling as a
// {{RuleData}} template.
package rulings

import (
	"regexp"
	"strings"
	"time"
)

// RuleData is one {{RuleData}} template of an Archon Arcana page. Every field
// is the raw wikitext of the page.
type RuleData struct {
	// Index is the position of the template on its page, from 0.
	Index int
	// Section is the heading above the template, such as "FAQ".
	Section string
	Type    string
	Text    string
	Date    string
	Source  string
	Pages   string
	Option1 string
}

// ParseRuleData returns the {{RuleData}} templates of a page in page order.
// It skips the templates inside <noinclude>, which document the template.
func ParseRuleData(page string) []RuleData {
	page = noinclude.ReplaceAllString(page, "")

	var (
		out     []RuleData
		section string
	)

	for i := 0; i < len(page); {
		if h := heading.FindStringSubmatchIndex(page[i:]); h != nil && h[0] == 0 {
			section = strings.TrimSpace(page[i+h[2] : i+h[3]])
			i += h[1]

			continue
		}

		if !strings.HasPrefix(page[i:], "{{RuleData") {
			next := strings.IndexAny(page[i+1:], "{=")
			if next < 0 {
				break
			}

			i += next + 1

			continue
		}

		end := closing(page, i)
		if end < 0 {
			break
		}

		rd := fields(page[i+len("{{RuleData") : end-2])
		rd.Index, rd.Section = len(out), section
		out = append(out, rd)
		i = end
	}

	return out
}

var (
	noinclude = regexp.MustCompile(`(?s)<noinclude>.*?</noinclude>`)
	heading   = regexp.MustCompile(`(?m)^==+\s*([^=\n]+?)\s*==+\s*$`)
)

// closing returns the index after the }} that closes the {{ at start, or -1.
func closing(s string, start int) int {
	depth := 0

	for i := start; i+1 < len(s); i++ {
		switch s[i : i+2] {
		case "{{":
			depth++
			i++
		case "}}":
			depth--
			i++

			if depth == 0 {
				return i + 1
			}
		}
	}

	return -1
}

// fields splits the body of a template on the | that are not inside a
// nested template or a link.
func fields(body string) RuleData {
	var (
		rd    RuleData
		parts []string
		depth int
		last  int
	)

	for i := 0; i < len(body); i++ {
		switch {
		case strings.HasPrefix(body[i:], "{{"), strings.HasPrefix(body[i:], "[["):
			depth++
			i++
		case strings.HasPrefix(body[i:], "}}"), strings.HasPrefix(body[i:], "]]"):
			depth--
			i++
		case body[i] == '|' && depth == 0:
			parts = append(parts, body[last:i])
			last = i + 1
		}
	}

	parts = append(parts, body[last:])

	for _, p := range parts {
		k, v, ok := strings.Cut(p, "=")
		if !ok {
			continue
		}

		v = strings.TrimSpace(v)

		switch strings.TrimSpace(k) {
		case "RulesType":
			rd.Type = v
		case "RulesText":
			rd.Text = v
		case "RulesDate":
			rd.Date = v
		case "RulesSource":
			rd.Source = v
		case "RulesPages":
			rd.Pages = v
		case "RulesOption1":
			rd.Option1 = v
		}
	}

	return rd
}

// QuestionAnswer splits a FAQ text on the first //. A text without // is
// all answer.
func (r RuleData) QuestionAnswer() (question, answer string) {
	q, a, ok := strings.Cut(r.Text, "//")
	if !ok {
		return "", strings.TrimSpace(r.Text)
	}

	return strings.TrimSpace(q), strings.TrimSpace(a)
}

// dateFormats are the date formats of the RulesDate field.
var dateFormats = []string{"01-02-2006", "1-2-2006", "01/02/2006", "1/2/2006", "2006-01-02"}

// ParseDate reads a RulesDate value. It returns false for an empty or an
// unknown value. Keep the raw value too: it is the truth.
func ParseDate(raw string) (time.Time, bool) {
	raw = strings.TrimSpace(raw)

	for _, f := range dateFormats {
		if t, err := time.Parse(f, raw); err == nil {
			return t, true
		}
	}

	return time.Time{}, false
}

// link matches a wiki link and captures its target.
var link = regexp.MustCompile(`\[\[([^\]|#]+)(?:#[^\]|]*)?(?:\|[^\]]*)?\]\]`)

// PageNames returns the pages that the ruling attaches to, as Archon Arcana
// does: the •-separated names of RulesPages, or else the link targets of
// RulesText. Each name is in its wiki form, such as "Anger".
func (r RuleData) PageNames() []string {
	src := r.Text
	if strings.TrimSpace(r.Pages) != "" {
		src = r.Pages
	}

	var out []string

	seen := map[string]bool{}

	for _, m := range link.FindAllStringSubmatch(src, -1) {
		name := strings.TrimSpace(strings.ReplaceAll(m[1], "_", " "))
		if name == "" || strings.Contains(name, ":") || seen[name] {
			continue
		}

		seen[name] = true
		out = append(out, name)
	}

	return out
}
