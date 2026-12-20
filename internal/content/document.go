package content

import (
	"bytes"
	"fmt"
	"html/template"
	"regexp"
	"strings"
	"unicode"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

// KindComprehensive is a glossary entry of the Comprehensive Timing Chart:
// one major section of it.
const KindComprehensive = "Comprehensive Timing"

// DocSection is one major section of a document: a ## heading with the
// text under it, up to the next ## heading.
type DocSection struct {
	// Slug is the link target of the heading on the document page.
	Slug  string
	Title string
	HTML  template.HTML
	// Text is the plain text of the section, for search.
	Text string
}

// DocAnchor is a place in a document that has its own share link: a
// heading or a timing point.
type DocAnchor struct {
	// Key is the last part of the share path, such as "P1a" or "4.1".
	Key string
	// ID is the id of the element on the document page.
	ID    string
	Title string
	// Section is the title of the major section of the anchor.
	Section string
	// Text is the text under the anchor, a line for each paragraph or list
	// item, up to the next anchor of the same or a higher level.
	Text string
}

// RenderedDoc is a document as HTML: the whole page, and each major section
// for the glossary.
type RenderedDoc struct {
	// Intro is the text between the # title and the first ## heading.
	Intro template.HTML
	// HTML is the text from the first ## heading on.
	HTML     template.HTML
	Sections []DocSection
	Anchors  []DocAnchor
}

// Anchor returns the anchor of a share key. The match ignores case.
func (d RenderedDoc) Anchor(key string) (DocAnchor, bool) {
	for _, a := range d.Anchors {
		if strings.EqualFold(a.Key, key) {
			return a, true
		}
	}

	return DocAnchor{}, false
}

// The ranks of the anchors: a lower rank holds the higher ones.
const (
	rankSection = iota
	rankSubsection
	rankPoint
	rankSubpoint
	rankText
)

// docItem is one block of the page: a heading, a line of a paragraph, or
// another block such as a list.
type docItem struct {
	node  ast.Node
	level int
	// code is the timing point code of a label line.
	code string
	rank int
}

// RenderDocument renders the Markdown of a document. A paragraph is split
// at its line breaks, so that each timing point is its own line with its
// indent level: a point such as T4 one step in, a subpoint such as T4a or
// the text of a point one more step in. Each heading and timing point gets
// an id and a link button to its share path under page. In the glossary
// sections, links inside the document go to page, and there are no ids or
// link buttons. Raw HTML does not render.
func RenderDocument(md, page string) (RenderedDoc, error) {
	src := []byte(md)
	doc := rulings.DocMarkdown.Parser().Parse(text.NewReader(src))
	r := rulings.DocMarkdown.Renderer()

	var (
		out     RenderedDoc
		full    bytes.Buffer
		intro   bytes.Buffer
		current *DocSection
		body    bytes.Buffer
		plainB  strings.Builder
		lines   []docLine
	)

	flush := func() {
		if current == nil {
			return
		}

		current.HTML = template.HTML(body.String())
		current.Text = strings.TrimSpace(plainB.String())
		out.Sections = append(out.Sections, *current)
		body.Reset()
		plainB.Reset()
	}

	point := 0

	for n := doc.FirstChild(); n != nil; {
		next := n.NextSibling()

		h, isHeading := n.(*ast.Heading)
		if isHeading && h.Level == 1 {
			n = next

			continue
		}

		if current == nil && (!isHeading || h.Level != 2) {
			if err := r.Render(&intro, src, n); err != nil {
				return out, fmt.Errorf("render the document: %w", err)
			}

			n = next

			continue
		}

		if isHeading && h.Level == 2 {
			flush()

			t := rulings.NodeText(h, src)
			current = &DocSection{Slug: rulings.HeadingSlug(t), Title: t}
		}

		for _, it := range docItems(n, src, &point) {
			pageHTML, err := renderItem(r, src, it, page, true)
			if err != nil {
				return out, err
			}

			full.WriteString(pageHTML)

			lines = append(lines, itemLine(it, src))

			pointLinks(it.node, page)

			sectionHTML, err := renderItem(r, src, it, page, false)
			if err != nil {
				return out, err
			}

			if _, ok := it.node.(*ast.Heading); !ok || it.rank != rankSection {
				body.WriteString(sectionHTML)
			}

			plainB.WriteString(rulings.NodeText(it.node, src) + " ")
		}

		n = next
	}

	flush()

	out.HTML = template.HTML(full.String())
	out.Intro = template.HTML(intro.String())
	out.Anchors = anchors(lines)

	return out, nil
}

// docItems splits a block into the items of the page. point is the level
// of the timing point that the text belongs to, 0 for none.
func docItems(n ast.Node, src []byte, point *int) []docItem {
	switch t := n.(type) {
	case *ast.Heading:
		*point = 0

		rank := rankSection
		if t.Level > 2 {
			rank = rankSubsection
		}

		return []docItem{{node: n, rank: rank}}
	case *ast.Paragraph:
		var out []docItem

		for _, line := range splitLines(t) {
			it := docItem{node: line, rank: rankText}

			if code := labelCode(line, src); code != "" {
				it.code = code
				it.level, it.rank = 1, rankPoint

				if unicode.IsLower(rune(code[len(code)-1])) {
					it.level, it.rank = 2, rankSubpoint
				}

				*point = it.level
			} else if *point > 0 {
				it.level = *point + 1
			}

			out = append(out, it)
		}

		return out
	case *ast.ThematicBreak:
		*point = 0

		return []docItem{{node: n, rank: rankText}}
	default:
		it := docItem{node: n, rank: rankText}
		if *point > 0 {
			it.level = *point + 1
		}

		return []docItem{it}
	}
}

// splitLines moves the parts of a paragraph between its hard line breaks
// into a new paragraph each.
func splitLines(p *ast.Paragraph) []*ast.Paragraph {
	var (
		out []*ast.Paragraph
		cur = ast.NewParagraph()
	)

	for c := p.FirstChild(); c != nil; {
		next := c.NextSibling()

		brk := false
		if t, ok := c.(*ast.Text); ok && t.HardLineBreak() {
			t.SetHardLineBreak(false)
			brk = true
		}

		cur.AppendChild(cur, c)

		if brk {
			out = append(out, cur)
			cur = ast.NewParagraph()
		}

		c = next
	}

	if cur.HasChildren() {
		out = append(out, cur)
	}

	return out
}

// labelCode is the timing point code of a line that starts with a bold
// label, such as "**P1a: Repeat Eligibility Check**", or "".
func labelCode(line ast.Node, src []byte) string {
	e, ok := line.FirstChild().(*ast.Emphasis)
	if !ok || e.Level != 2 {
		return ""
	}

	return rulings.TimingPointCode(rulings.NodeText(e, src))
}

// sectionNumber matches the number of a section heading, such as "4.1" in
// "§ 4.1 — Enter Play".
var sectionNumber = regexp.MustCompile(`^§\s*([0-9]+(?:\.[0-9]+)*)`)

// shareKey is the last part of the share path of an item, or "" for an
// item without one.
func shareKey(it docItem, src []byte) string {
	if it.code != "" {
		return it.code
	}

	h, ok := it.node.(*ast.Heading)
	if !ok {
		return ""
	}

	t := rulings.NodeText(h, src)
	if m := sectionNumber.FindStringSubmatch(t); m != nil {
		return m[1]
	}

	return strings.Trim(rulings.HeadingSlug(t), "-")
}

// itemID is the id of an item on the page.
func itemID(it docItem, src []byte) string {
	if it.code != "" {
		return it.code
	}

	if h, ok := it.node.(*ast.Heading); ok {
		return rulings.HeadingSlug(rulings.NodeText(h, src))
	}

	return ""
}

// renderItem writes one item. The page view has the ids, the indent
// classes and the link buttons; the section view has the indent classes.
func renderItem(
	r renderer.Renderer,
	src []byte,
	it docItem,
	page string,
	onPage bool,
) (string, error) {
	n := it.node
	n.RemoveAttributes()

	class := ""
	if it.level > 0 {
		class = fmt.Sprintf("tp-%d", it.level)
	}

	if it.code != "" {
		class = strings.TrimSpace("tp " + class)
	} else if _, ok := n.(*ast.Paragraph); ok && it.level > 0 {
		class = "tp-text " + class
	}

	_, isBlock := n.(*ast.Paragraph)
	_, isHeading := n.(*ast.Heading)

	if (isBlock || isHeading) && class != "" {
		n.SetAttributeString("class", []byte(class))
	}

	key := shareKey(it, src)

	if onPage && key != "" {
		n.SetAttributeString("id", []byte(itemID(it, src)))
	}

	var buf bytes.Buffer
	if err := r.Render(&buf, src, n); err != nil {
		return "", fmt.Errorf("render the document: %w", err)
	}

	html := strings.TrimRight(buf.String(), "\n")

	if onPage && key != "" && (isBlock || isHeading) {
		label := template.HTMLEscapeString(rulings.NodeText(n, src))
		if it.code != "" {
			label = it.code
		}

		btn := fmt.Sprintf(
			`<a class="doc-link" href="%s/%s" aria-label="Copy the link to %s" data-doc-link></a>`,
			template.HTMLEscapeString(page),
			template.HTMLEscapeString(key),
			label,
		)

		if i := strings.LastIndex(html, "</"); i >= 0 {
			html = html[:i] + btn + html[i:]
		}
	}

	if !isBlock && !isHeading && class != "" {
		html = `<div class="` + class + `">` + html + `</div>`
	}

	return html + "\n", nil
}

// pointLinks makes the links inside the document go to page, for a view
// outside the page.
func pointLinks(n ast.Node, page string) {
	_ = ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if l, ok := c.(*ast.Link); ok && entering && bytes.HasPrefix(l.Destination, []byte("#")) {
			l.Destination = append(
				append(make([]byte, 0, len(page)+len(l.Destination)), page...),
				l.Destination...)
		}

		return ast.WalkContinue, nil
	})
}

// docLine is one item as text, for the share previews.
type docLine struct {
	key, id, text string
	rank          int
}

func itemLine(it docItem, src []byte) docLine {
	l := docLine{key: shareKey(it, src), id: itemID(it, src), rank: it.rank}

	if list, ok := it.node.(*ast.List); ok {
		var parts []string

		for c := list.FirstChild(); c != nil; c = c.NextSibling() {
			parts = append(parts, "• "+rulings.NodeText(c, src))
		}

		l.text = strings.Join(parts, "\n")

		return l
	}

	l.text = rulings.NodeText(it.node, src)

	return l
}

// anchors makes an anchor of each line with a share key. Its text is the
// lines after it, up to the next anchor of the same or a lower rank.
func anchors(lines []docLine) []DocAnchor {
	var (
		out     []DocAnchor
		section string
	)

	for i, l := range lines {
		if l.rank == rankSection {
			section = l.text
		}

		if l.key == "" {
			continue
		}

		var b strings.Builder

		for _, m := range lines[i+1:] {
			if m.key != "" && m.rank <= l.rank {
				break
			}

			if m.text != "" {
				b.WriteString(m.text + "\n")
			}
		}

		out = append(out, DocAnchor{
			Key:     l.key,
			ID:      l.id,
			Title:   l.text,
			Section: section,
			Text:    strings.TrimSpace(b.String()),
		})
	}

	return out
}

// DocumentEntries makes a glossary entry of each major section of the
// published document. page is the path of the document page.
func DocumentEntries(info rulings.DocumentInfo, md, page string) ([]Entry, error) {
	d, err := RenderDocument(md, page)
	if err != nil {
		return nil, err
	}

	out := make([]Entry, 0, len(d.Sections))

	for _, s := range d.Sections {
		title := s.Title
		if !strings.HasPrefix(title, "§") {
			title = info.Title + ": " + title
		}

		link := fmt.Sprintf(`<p><a href="%s#%s">Open in the full %s</a></p>`,
			template.HTMLEscapeString(page), template.HTMLEscapeString(s.Slug),
			template.HTMLEscapeString(info.Title))

		out = append(out, Entry{
			ID:      info.ID + "-" + strings.Trim(s.Slug, "-"),
			Title:   title,
			Kind:    KindComprehensive,
			Aliases: info.Title + " timing chart sequence timing point",
			HTML:    s.HTML + template.HTML(link),
			Text:    s.Text,
		})
	}

	return out, nil
}
