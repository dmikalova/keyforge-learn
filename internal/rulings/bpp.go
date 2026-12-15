package rulings

import (
	"cmp"
	"regexp"
	"strconv"
	"strings"
)

// Origin is the source text that a proposed ruling rewrites, such as a
// judge answer in the Bad Penny Press newsletter.
type Origin struct {
	Title string
	URL   string
	// Text is the source as plain text, one paragraph for each line.
	Text string
}

// Source is the RulesSource wikitext of a ruling from the origin: a link to
// the Bad Penny Press issue, or "" for an origin without a URL. A ruling
// without its own source uses it, so a draft from the issue names it.
func (o Origin) Source() string {
	if o.URL == "" {
		return ""
	}

	return "[" + o.URL + " " + cmp.Or(o.Title, o.URL) + "]"
}

// BPPFile is the Bad Penny Press source in keyforge-data sources/rulings.
const BPPFile = "bad-penny-press-ask-a-judge.md"

var (
	bppHeading = regexp.MustCompile(`(?m)^## (.+)$`)
	bppNumber  = regexp.MustCompile(`Issue\s*#?\s*(\d+)`)
	bppSource  = regexp.MustCompile(`(?m)^Source: <([^>]+)>\s*$`)
	mdLink     = regexp.MustCompile(`\[([^\]]+)\]\([^)]+\)`)
	sheetBPP   = regexp.MustCompile(`(?i)\bBPP\b\D{0,12}?(\d+)`)
)

// The one issue whose heading spells its number.
var bppWords = map[string]int{"Issue Number Sixty One": 61}

// ParseBPP returns the issues of the Bad Penny Press file by issue number.
// The test issue has no number and is left out.
func ParseBPP(md string) map[int]Origin {
	out := map[int]Origin{}
	heads := bppHeading.FindAllStringSubmatchIndex(md, -1)

	for i, h := range heads {
		title := md[h[2]:h[3]]

		end := len(md)
		if i+1 < len(heads) {
			end = heads[i+1][0]
		}

		n, ok := bppIssue(title)
		if !ok {
			continue
		}

		body := md[h[1]:end]
		o := Origin{Title: "Bad Penny Press: " + strings.TrimSpace(title)}

		if m := bppSource.FindStringSubmatchIndex(body); m != nil {
			o.URL = body[m[2]:m[3]]
			body = body[:m[0]] + body[m[1]:]
		}

		o.Text = plainMarkdown(body)
		out[n] = o
	}

	return out
}

func bppIssue(title string) (int, bool) {
	for words, n := range bppWords {
		if strings.HasPrefix(title, words) {
			return n, true
		}
	}

	m := bppNumber.FindStringSubmatch(title)
	if m == nil {
		return 0, false
	}

	n, err := strconv.Atoi(m[1])

	return n, err == nil
}

// SheetIssue returns the Bad Penny Press issue that a sheet comment names,
// such as "BPP Issue 12".
func SheetIssue(comment string) (int, bool) {
	m := sheetBPP.FindStringSubmatch(comment)
	if m == nil {
		return 0, false
	}

	n, err := strconv.Atoi(m[1])

	return n, err == nil
}

// plainMarkdown keeps the link text and drops the emphasis marks. It keeps
// one paragraph for each line.
func plainMarkdown(s string) string {
	s = mdLink.ReplaceAllString(s, "$1")
	s = strings.NewReplacer("**", "", "*", "", "__", "").Replace(s)

	var paras []string

	for line := range strings.Lines(s) {
		if line = strings.TrimSpace(line); line != "" {
			paras = append(paras, line)
		}
	}

	return strings.Join(paras, "\n")
}
