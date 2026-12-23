package content

import (
	"bytes"
	"fmt"
	"html/template"
	"regexp"
	"strings"

	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

// DocSection is one major section of a document: a ## heading with the
// text under it, up to the next ## heading.
type DocSection struct {
	// Slug is the link target of the heading on the document page.
	Slug  string
	Title string
	HTML  template.HTML
	// Text is the plain text of the section, for search.
	Text string
	// Points are the subsections of the section, such as § 2.1, for the
	// table of contents. The timing points are not in it.
	Points []DocTOCEntry
}

// DocTOCEntry is a link of the table of contents.
type DocTOCEntry struct {
	ID    string
	Title string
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
	// Preview is Text for a share preview: each line indented by its level
	// under the anchor, without the "(see …)" references.
	Preview string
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
	// changed marks an item of the edit preview with a changed line.
	changed bool
}

// RenderDocument renders the Markdown of a document. A paragraph is split
// at its line breaks, so that each timing point is its own line with its
// indent level: a point such as T4 one step in, a subpoint such as T4a or
// the text of a point one more step in. Each heading and timing point gets
// an id and a link button to its share path under page. In the glossary
// sections, links inside the document go to page, and there are no ids or
// link buttons. Raw HTML does not render.
func RenderDocument(md, page string) (RenderedDoc, error) {
	return renderDocument(md, page, nil)
}

// RenderDocumentChanges renders a document like RenderDocument, for the
// preview of an edit: each item that holds a line of changed, numbered
// from 1, gets the class doc-changed.
func RenderDocumentChanges(md, page string, changed map[int]bool) (RenderedDoc, error) {
	return renderDocument(md, page, changed)
}

func renderDocument(md, page string, changed map[int]bool) (RenderedDoc, error) {
	src := []byte(md)
	doc := rulings.DocMarkdown.Parser().Parse(text.NewReader(src))

	rulingLinks(doc)

	b := docBuilder{src: src, r: rulings.DocMarkdown.Renderer(), page: page, changed: changed}

	for n := doc.FirstChild(); n != nil; {
		next := n.NextSibling()

		if err := b.block(n); err != nil {
			return b.out, err
		}

		n = next
	}

	b.flush()

	b.out.HTML = template.HTML(b.full.String())
	b.out.Intro = template.HTML(b.intro.String())
	b.out.Anchors = anchors(b.lines)
	tocPoints(b.out.Sections, b.lines)

	return b.out, nil
}

// docBuilder holds the parts of a document render.
type docBuilder struct {
	src     []byte
	r       renderer.Renderer
	page    string
	changed map[int]bool

	out     RenderedDoc
	full    bytes.Buffer
	intro   bytes.Buffer
	current *DocSection
	body    bytes.Buffer
	plain   strings.Builder
	lines   []docLine
	point   int
}

// flush ends the current major section.
func (b *docBuilder) flush() {
	if b.current == nil {
		return
	}

	// The notes are only on the page, so a note mark of a section links
	// there.
	b.current.HTML = template.HTML(
		strings.ReplaceAll(b.body.String(), `href="#fn:`, `href="`+b.page+`#fn:`),
	)
	b.current.Text = strings.TrimSpace(b.plain.String())
	b.out.Sections = append(b.out.Sections, *b.current)
	b.body.Reset()
	b.plain.Reset()
}

// block adds one top-level block of the document.
func (b *docBuilder) block(n ast.Node) error {
	h, isHeading := n.(*ast.Heading)

	switch {
	case isHeading && h.Level == 1:
		return nil
	case b.current == nil && (!isHeading || h.Level != 2):
		if err := b.r.Render(&b.intro, b.src, n); err != nil {
			return fmt.Errorf("render the document: %w", err)
		}

		return nil
	}

	if _, ok := n.(*east.FootnoteList); ok {
		if err := b.r.Render(&b.full, b.src, n); err != nil {
			return fmt.Errorf("render the notes: %w", err)
		}

		return nil
	}

	if isHeading && h.Level == 2 {
		b.flush()

		t := rulings.NodeText(h, b.src)
		b.current = &DocSection{Slug: rulings.HeadingSlug(t), Title: t}
	}

	for _, it := range docItems(n, b.src, &b.point) {
		if err := b.item(it); err != nil {
			return err
		}
	}

	return nil
}

// item adds one item to the page and to its major section.
func (b *docBuilder) item(it docItem) error {
	it.changed = touches(it.node, b.src, b.changed)

	pageHTML, err := renderItem(b.r, b.src, it, b.page, true)
	if err != nil {
		return err
	}

	b.full.WriteString(pageHTML)
	b.lines = append(b.lines, itemLine(it, b.src))

	pointLinks(it.node, b.page)

	sectionHTML, err := renderItem(b.r, b.src, it, b.page, false)
	if err != nil {
		return err
	}

	if _, ok := it.node.(*ast.Heading); !ok || it.rank != rankSection {
		b.body.WriteString(sectionHTML)
	}

	b.plain.WriteString(rulings.NodeText(it.node, b.src) + " ")

	return nil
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
				it.level, it.rank = rulings.PointLevel(code), rankPoint
				if it.level == 2 {
					it.rank = rankSubpoint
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

	if it.changed {
		class = strings.TrimSpace(class + " doc-changed")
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

// rulingLinks makes each ruling link, such as "ruling:Ghostly_Hand", go to
// the glossary entry of the card or the rule.
func rulingLinks(doc ast.Node) {
	_ = ast.Walk(doc, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if l, ok := c.(*ast.Link); ok && entering {
			if title, ok := rulings.RulingTitle(string(l.Destination)); ok {
				l.Destination = []byte("/glossary#" + slug(title))
			}
		}

		return ast.WalkContinue, nil
	})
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

		var b, p strings.Builder

		// A point anchor shows its section line first, so its lines go one
		// step in. A section anchor starts its points at the margin.
		base := l.rank
		if l.rank == rankSection {
			base = rankPoint
		}

		for _, m := range lines[i+1:] {
			if m.key != "" && m.rank <= l.rank {
				break
			}

			if m.text != "" {
				b.WriteString(m.text + "\n")
				p.WriteString(previewLine(m.text, m.rank-base) + "\n")
			}
		}

		out = append(out, DocAnchor{
			Key:     l.key,
			ID:      l.id,
			Title:   l.text,
			Section: section,
			Text:    strings.TrimSpace(b.String()),
			Preview: strings.TrimRight(p.String(), "\n"),
		})
	}

	return out
}

// sectionDash is the number and the dash of a section title. The chart has
// "§ 4.1— Enter Play" without a space, so the contents set one space.
var sectionDash = regexp.MustCompile(`^§\s*([\d.]+)\s*—\s*`)

// tocPoints adds the subsections of each section to the table of
// contents, in the order of the page. The timing points made it too long
// to scan.
func tocPoints(sections []DocSection, lines []docLine) {
	i := -1

	for _, l := range lines {
		switch {
		case l.rank == rankSection:
			i++
		case i >= 0 && i < len(sections) && l.id != "" && l.rank == rankSubsection:
			sections[i].Points = append(sections[i].Points, DocTOCEntry{
				ID:    l.id,
				Title: sectionDash.ReplaceAllString(l.text, "§ $1 — "),
			})
		}
	}
}

// previewIndent is one step of the indent of a share preview. A chat
// keeps an em space at the start of a line, and drops a plain space.
const previewIndent = "\u2003\u2003"

// previewLine is a line of a share preview: depth steps in, without the
// "(see …)" references.
func previewLine(text string, depth int) string {
	lines := strings.Split(dropSeeRefs(text), "\n")
	for i, l := range lines {
		lines[i] = strings.Repeat(previewIndent, max(depth, 0)) + l
	}

	return strings.Join(lines, "\n")
}

// dropSeeRefs removes each "(see …)" reference, with the parentheses
// inside it, and the space before it.
func dropSeeRefs(s string) string {
	var b strings.Builder

	for {
		i := strings.Index(strings.ToLower(s), "(see ")
		if i < 0 {
			b.WriteString(s)

			return b.String()
		}

		end, depth := -1, 0

		for j, r := range s[i:] {
			if r == '(' {
				depth++
			} else if r == ')' {
				depth--
				if depth == 0 {
					end = i + j + 1

					break
				}
			}
		}

		if end < 0 {
			b.WriteString(s)

			return b.String()
		}

		b.WriteString(strings.TrimRight(s[:i], " "))
		s = s[end:]
	}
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
		title := info.Title + ": " + s.Title

		note := fmt.Sprintf(
			`<blockquote><p><strong>The %s is not an official rules document.</strong> `+
				`<a href="%s#%s">View the full CTC`+ExtMark+`</a> for additional context.</p></blockquote><hr>`,
			template.HTMLEscapeString(info.Title),
			template.HTMLEscapeString(page),
			template.HTMLEscapeString(s.Slug),
		)

		out = append(out, Entry{
			ID:      info.ID + "-" + strings.Trim(s.Slug, "-"),
			Title:   title,
			Kind:    KindTiming,
			Aliases: info.Title + " timing chart sequence timing point",
			HTML:    template.HTML(note) + trailingRule(s.HTML),
			Text:    s.Text,
		})
	}

	return out, nil
}

// trailingRule removes the rule that ends a section of the document. The
// entry puts its rule under the note at the top.
func trailingRule(h template.HTML) template.HTML {
	return template.HTML(strings.TrimSuffix(strings.TrimRight(string(h), "\n"), "<hr>"))
}

// touches reports whether a node holds one of the changed lines.
func touches(n ast.Node, src []byte, changed map[int]bool) bool {
	if len(changed) == 0 {
		return false
	}

	found := false
	line := func(offset int) {
		if changed[bytes.Count(src[:offset], []byte("\n"))+1] {
			found = true
		}
	}

	_ = ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering || found {
			return ast.WalkSkipChildren, nil
		}

		if t, ok := c.(*ast.Text); ok {
			line(t.Segment.Start)
		} else if c.Type() == ast.TypeBlock {
			for i := range c.Lines().Len() {
				line(c.Lines().At(i).Start)
			}
		}

		return ast.WalkContinue, nil
	})

	return found
}
