package rulings

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// DocMarkdown is the Markdown parser of the documents: CommonMark, as the
// markdownlint of keyforge-data checks the source.
var DocMarkdown = goldmark.New()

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
func DocWikitext(info DocumentInfo, md string) string {
	src := []byte(md)
	doc := DocMarkdown.Parser().Parse(text.NewReader(src))

	w := wikiWriter{src: src, headings: map[string]string{}}

	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if h, ok := n.(*ast.Heading); ok && entering {
			t := NodeText(h, src)
			w.headings[HeadingSlug(t)] = t
		}

		return ast.WalkContinue, nil
	})

	var b strings.Builder

	b.WriteString("<!-- This page is an export of learn.keyforge.cards, where the " + info.Title +
		" is edited and reviewed. An edit here is overwritten by the next export: " +
		"suggest the edit on learn.keyforge.cards. -->\n")

	for c := doc.FirstChild(); c != nil; c = c.NextSibling() {
		if h, ok := c.(*ast.Heading); ok && h.Level == 1 {
			continue
		}

		block := w.block(c, "")
		if block != "" {
			b.WriteString("\n")
			b.WriteString(block)
			b.WriteString("\n")
		}
	}

	return b.String()
}

type wikiWriter struct {
	src []byte
	// headings maps the slug of each heading to its text, for the links
	// inside the page.
	headings map[string]string
}

// block writes one block. prefix is the list marks of the list around it.
func (w wikiWriter) block(n ast.Node, prefix string) string {
	switch t := n.(type) {
	case *ast.Heading:
		eq := strings.Repeat("=", t.Level)
		return eq + " " + w.inlines(t) + " " + eq
	case *ast.Paragraph, *ast.TextBlock:
		return lineStart(w.inlines(t))
	case *ast.ThematicBreak:
		return "----"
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
	case *ast.Link:
		label := w.inlines(t)
		dest := string(t.Destination)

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
