package content

import (
	"bytes"
	"fmt"
	"html/template"
	"strings"

	"github.com/yuin/goldmark/ast"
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

// RenderedDoc is a document as HTML: the whole page, and each major section
// for the glossary.
type RenderedDoc struct {
	// Intro is the text between the # title and the first ## heading.
	Intro template.HTML
	// HTML is the text from the first ## heading on.
	HTML     template.HTML
	Sections []DocSection
}

// RenderDocument renders the Markdown of a document. Each heading gets the
// id of its rulings.HeadingSlug, and each bold timing point label the id of
// its code, such as "P1a". In the sections, a link inside the document goes
// to the document page at page; raw HTML does not render.
func RenderDocument(md, page string) (RenderedDoc, error) {
	src := []byte(md)
	doc := rulings.DocMarkdown.Parser().Parse(text.NewReader(src))

	var (
		out     RenderedDoc
		full    bytes.Buffer
		intro   bytes.Buffer
		current *DocSection
		body    bytes.Buffer
		plainB  strings.Builder
	)

	r := rulings.DocMarkdown.Renderer()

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

	for n := doc.FirstChild(); n != nil; n = n.NextSibling() {
		h, isHeading := n.(*ast.Heading)
		if isHeading && h.Level == 1 {
			continue
		}

		markAnchors(n, src)

		if current != nil || isHeading && h.Level == 2 {
			if err := r.Render(&full, src, n); err != nil {
				return out, fmt.Errorf("render the document: %w", err)
			}
		}

		if isHeading && h.Level == 2 {
			flush()

			t := rulings.NodeText(h, src)
			current = &DocSection{Slug: rulings.HeadingSlug(t), Title: t}

			continue
		}

		if current == nil {
			if err := r.Render(&intro, src, n); err != nil {
				return out, fmt.Errorf("render the document: %w", err)
			}

			continue
		}

		// The glossary shows several sections on one page: links go to
		// the document page, and the timing point ids stay on that page.
		sectionView(n, page)

		if err := r.Render(&body, src, n); err != nil {
			return out, fmt.Errorf("render the document: %w", err)
		}

		plainB.WriteString(rulings.NodeText(n, src) + " ")
	}

	flush()

	out.HTML = template.HTML(full.String())
	out.Intro = template.HTML(intro.String())

	return out, nil
}

// markAnchors sets the id of each heading and bold timing point label.
func markAnchors(n ast.Node, src []byte) {
	_ = ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}

		switch t := c.(type) {
		case *ast.Heading:
			t.SetAttributeString("id", []byte(rulings.HeadingSlug(rulings.NodeText(t, src))))
		case *ast.Emphasis:
			if t.Level == 2 {
				if code := rulings.TimingPointCode(rulings.NodeText(t, src)); code != "" {
					t.SetAttributeString("id", []byte(code))
				}
			}
		}

		return ast.WalkContinue, nil
	})
}

// sectionView points the links inside the document to the document page
// and drops the ids, after the full page took them.
func sectionView(n ast.Node, page string) {
	_ = ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}

		switch t := c.(type) {
		case *ast.Link:
			if bytes.HasPrefix(t.Destination, []byte("#")) {
				t.Destination = append(
					append(make([]byte, 0, len(page)+len(t.Destination)), page...),
					t.Destination...)
			}
		case *ast.Heading, *ast.Emphasis:
			t.RemoveAttributes()
		}

		return ast.WalkContinue, nil
	})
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
