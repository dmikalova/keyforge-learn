package rulings

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
)

// DocMarkdown is the Markdown parser of the documents: CommonMark, as the
// markdownlint of keyforge-data checks the source, with footnotes.
var DocMarkdown = goldmark.New(goldmark.WithExtensions(extension.Footnote))

// rulingScheme starts the destination of a link to the rulings of a card or
// a rule, such as "ruling:Ghostly_Hand".
const rulingScheme = "ruling:"

// titleMarks are the characters that a wiki title cannot have.
var titleMarks = strings.NewReplacer("[", "", "]", "", "|", "", "{", "", "}", "", "#", "")

// RulingTitle returns the card or rule title of a ruling link, such as
// "Ghostly Hand" for "ruling:Ghostly_Hand".
func RulingTitle(dest string) (string, bool) {
	t, ok := strings.CutPrefix(dest, rulingScheme)
	if !ok {
		return "", false
	}

	if u, err := url.PathUnescape(t); err == nil {
		t = u
	}

	t = strings.TrimSpace(titleMarks.Replace(strings.ReplaceAll(t, "_", " ")))

	return t, t != ""
}

// HeadingSlug is the link target of a heading in the document Markdown. It
// is the markdownlint slug, so the links of the source stay valid: lower
// case, without the punctuation, and a hyphen for each space.
func HeadingSlug(heading string) string {
	var b strings.Builder

	for _, r := range strings.ToLower(heading) {
		switch {
		case r == ' ':
			b.WriteByte('-')
		case r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r):
			b.WriteRune(r)
		}
	}

	return b.String()
}

// timingPoint matches the label of a timing point, such as "P1:", "T3a:" or
// "UF2: Fight".
var timingPoint = regexp.MustCompile(`^([A-Z]{1,3}[0-9]+[a-z]?):`)

// TimingPointCode returns the code of a bold timing point label, such as
// "P1a" for "P1a: Repeat Eligibility Check", or "".
func TimingPointCode(label string) string {
	if m := timingPoint.FindStringSubmatch(label); m != nil {
		return m[1]
	}

	return ""
}

// NodeText is the plain text of a Markdown node.
func NodeText(n ast.Node, src []byte) string {
	var b strings.Builder

	_ = ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}

		switch t := c.(type) {
		case *ast.Text:
			b.Write(t.Segment.Value(src))

			if t.SoftLineBreak() || t.HardLineBreak() {
				b.WriteByte(' ')
			}
		case *ast.String:
			b.Write(t.Value)
		case *ast.CodeSpan:
			for g := t.FirstChild(); g != nil; g = g.NextSibling() {
				if tx, ok := g.(*ast.Text); ok {
					b.Write(tx.Segment.Value(src))
				}
			}

			return ast.WalkSkipChildren, nil
		}

		return ast.WalkContinue, nil
	})

	return strings.TrimSpace(b.String())
}

// DocWikitext writes a document as the wikitext of its Archon Arcana page.
// The # title is the page title, so it is left out. Each bold timing point
// label gets an anchor with its code, such as #P1a.
func DocWikitext(md string) string {
	src := []byte(md)
	doc := DocMarkdown.Parser().Parse(text.NewReader(src))

	w := wikiWriter{
		src:      src,
		headings: map[string]string{},
		notes:    map[int]*east.Footnote{},
		used:     map[int]bool{},
	}

	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}

		switch t := n.(type) {
		case *ast.Heading:
			s := NodeText(t, src)
			w.headings[HeadingSlug(s)] = s
		case *east.Footnote:
			w.notes[t.Index] = t
		}

		return ast.WalkContinue, nil
	})

	var (
		b     strings.Builder
		point int
	)

	// The wiki page starts at the first section: the wiki shows the title,
	// and the byline above the first section is not on the AA page.
	c := doc.FirstChild()
	for c != nil {
		if h, ok := c.(*ast.Heading); ok && h.Level > 1 {
			break
		}

		c = c.NextSibling()
	}

	for ; c != nil; c = c.NextSibling() {
		block := w.indented(c, &point)
		if block != "" {
			b.WriteString(block)
			b.WriteString("\n\n")
		}
	}

	return strings.TrimRight(b.String(), "\n") + "\n"
}

// PointLevel is the indent level of a timing point: 1 for a point such as
// T3, 2 for a subpoint such as T3a.
func PointLevel(code string) int {
	if code != "" && unicode.IsLower(rune(code[len(code)-1])) {
		return 2
	}

	return 1
}

// labelLine matches a wiki line that starts with a timing point label.
var labelLine = regexp.MustCompile(`^<span id="([A-Za-z0-9]+)"></span>'''`)

// indented writes one top-level block with the indents of the Codex page:
// a timing point by its level, and the text under a point one step more.
// point is the level of the current timing point, 0 for none.
func (w wikiWriter) indented(n ast.Node, point *int) string {
	switch t := n.(type) {
	case *ast.Heading, *ast.ThematicBreak, *east.FootnoteList:
		*point = 0
	case *ast.Paragraph:
		lines := strings.Split(w.inlines(t), "<br>\n")
		for i, l := range lines {
			l = lineStart(strings.TrimSpace(l))

			level := 0
			if m := labelLine.FindStringSubmatch(l); m != nil {
				level = PointLevel(m[1])
				*point = level
			} else if *point > 0 {
				level = *point + 1
			}

			lines[i] = strings.Repeat(":", level) + l
		}

		return strings.Join(lines, "\n\n")
	case *ast.List:
		if *point > 0 {
			return w.block(n, strings.Repeat(":", *point+1))
		}
	}

	return w.block(n, "")
}

type wikiWriter struct {
	src []byte
	// headings maps the slug of each heading to its text, for the links
	// inside the page.
	headings map[string]string
	// notes are the footnotes by number. used marks the ones that a
	// <ref> already holds, so a later reference only names it.
	notes map[int]*east.Footnote
	used  map[int]bool
}

// block writes one block. prefix is the list marks of the list around it.
func (w wikiWriter) block(n ast.Node, prefix string) string {
	switch t := n.(type) {
	case *ast.Heading:
		eq := strings.Repeat("=", t.Level)
		return eq + " " + w.inlines(t) + " " + eq
	case *ast.Paragraph:
		// Each line of a paragraph is its own wiki paragraph, as on the page:
		// no <br> in the source.
		lines := strings.Split(w.inlines(t), "<br>\n")
		for i, l := range lines {
			lines[i] = lineStart(strings.TrimSpace(l))
		}

		return strings.Join(lines, "\n\n")
	case *ast.TextBlock:
		return lineStart(w.inlines(t))
	case *ast.ThematicBreak:
		return "----"
	case *east.FootnoteList:
		// Each <ref> holds the text of its note, and Cite lists them here.
		return "----\n<references />"
	case *ast.List:
		mark := "*"
		if t.IsOrdered() {
			mark = "#"
		}

		var items []string
		for c := t.FirstChild(); c != nil; c = c.NextSibling() {
			items = append(items, w.item(c, prefix+mark))
		}

		return strings.Join(items, "\n")
	case *ast.Blockquote:
		var parts []string
		for c := t.FirstChild(); c != nil; c = c.NextSibling() {
			parts = append(parts, w.inlines(c))
		}

		return "<blockquote>" + strings.Join(parts, "<br><br>") + "</blockquote>"
	case *ast.FencedCodeBlock, *ast.CodeBlock:
		var b strings.Builder

		lines := n.Lines()
		for i := range lines.Len() {
			seg := lines.At(i)
			b.Write(seg.Value(w.src))
		}

		return "<pre>" + escapeWiki(strings.TrimRight(b.String(), "\n")) + "</pre>"
	default:
		return ""
	}
}

// item writes one list item: its text after the marks, then its sublists.
func (w wikiWriter) item(n ast.Node, marks string) string {
	var (
		texts []string
		subs  []string
	)

	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		if _, ok := c.(*ast.List); ok {
			subs = append(subs, w.block(c, marks))
		} else {
			texts = append(texts, w.inlines(c))
		}
	}

	// A new line ends a list item in wikitext, so its breaks stay on one line.
	var out strings.Builder
	out.WriteString(marks + " " + strings.ReplaceAll(strings.Join(texts, "<br>"), "<br>\n", "<br>"))
	for _, s := range subs {
		out.WriteString("\n" + s)
	}

	return out.String()
}

// inlines writes the inline children of a node.
func (w wikiWriter) inlines(n ast.Node) string {
	var b strings.Builder

	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		w.inline(&b, c)
	}

	return strings.TrimSpace(b.String())
}

func (w wikiWriter) inline(b *strings.Builder, n ast.Node) {
	switch t := n.(type) {
	case *ast.Text:
		b.WriteString(escapeWiki(string(t.Segment.Value(w.src))))

		switch {
		case t.HardLineBreak():
			b.WriteString("<br>\n")
		case t.SoftLineBreak():
			b.WriteByte(' ')
		}
	case *ast.String:
		b.WriteString(escapeWiki(string(t.Value)))
	case *ast.CodeSpan:
		b.WriteString("<code>" + escapeWiki(NodeText(t, w.src)) + "</code>")
	case *ast.Emphasis:
		q := "''"
		if t.Level == 2 {
			q = "'''"

			if code := TimingPointCode(NodeText(t, w.src)); code != "" {
				b.WriteString(`<span id="` + code + `"></span>`)
			}
		}

		b.WriteString(q + w.inlines(t) + q)
	case *east.FootnoteLink:
		name := `"n` + strconv.Itoa(t.Index) + `"`
		fn, ok := w.notes[t.Index]

		if !ok || w.used[t.Index] {
			b.WriteString("<ref name=" + name + " />")

			return
		}

		w.used[t.Index] = true

		var parts []string
		for c := fn.FirstChild(); c != nil; c = c.NextSibling() {
			parts = append(parts, w.inlines(c))
		}

		b.WriteString("<ref name=" + name + ">" + strings.Join(parts, " ") + "</ref>")
	case *east.FootnoteBacklink:
	case *ast.Link:
		label := w.inlines(t)
		dest := string(t.Destination)

		if title, ok := RulingTitle(dest); ok {
			b.WriteString("[[" + title + "|" + label + "]]")

			return
		}

		if slug, ok := strings.CutPrefix(dest, "#"); ok {
			target := slug
			if h, ok := w.headings[slug]; ok {
				target = h
			}

			b.WriteString("[[#" + target + "|" + label + "]]")

			return
		}

		b.WriteString("[" + dest + " " + label + "]")
	case *ast.AutoLink:
		b.Write(t.URL(w.src))
	default:
		b.WriteString(w.inlines(n))
	}
}

// wikiEscapes turn the characters that wikitext reads as markup into
// entities.
var wikiEscapes = strings.NewReplacer(
	"[", "&#91;", "]", "&#93;", "{", "&#123;", "}", "&#125;",
	"<", "&lt;", ">", "&gt;", "''", "&#39;&#39;", "~~~", "&#126;~~", "|", "&#124;",
)

func escapeWiki(s string) string { return wikiEscapes.Replace(s) }

// lineStart keeps a paragraph that starts with a list or a heading mark of
// wikitext a paragraph.
func lineStart(s string) string {
	if s != "" && strings.ContainsRune("*#:;= ", rune(s[0])) || strings.HasPrefix(s, "----") {
		return "<nowiki/>" + s
	}

	return s
}
