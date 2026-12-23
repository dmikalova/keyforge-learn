// Package content holds the guide: the chapters and the quick reference,
// as embedded Markdown written for this site. The rules glossary is on
// Codex (keyforge-codex).
package content

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/renderer/html"
)

//go:embed reference.md guide/*.md
var files embed.FS

// Chapter is one chapter of the guide.
type Chapter struct {
	Slug    string
	Number  int
	Title   string
	Summary string
	// Description is the description of the page for search engines.
	Description string
	HTML        template.HTML
}

// Content is the parsed guide.
type Content struct {
	Chapters []Chapter
	// Reference is the one-page quick reference (reference.md).
	Reference template.HTML
}

// Chapter returns the guide chapter with slug.
func (c *Content) Chapter(slug string) (int, bool) {
	i := slices.IndexFunc(c.Chapters, func(ch Chapter) bool { return ch.Slug == slug })

	return i, i >= 0
}

// Load parses the embedded content.
func Load() (*Content, error) {
	chapters, err := loadChapters()
	if err != nil {
		return nil, err
	}

	c := &Content{Chapters: chapters}

	ref, err := fs.ReadFile(files, "reference.md")
	if err != nil {
		return nil, err
	}

	// The page writes the "# " title itself.
	_, body, _ := strings.Cut(string(ref), "\n")
	if c.Reference, err = render(body); err != nil {
		return nil, fmt.Errorf("render reference.md: %w", err)
	}

	return c, nil
}

var md = goldmark.New(
	goldmark.WithExtensions(extension.Table, extension.Typographer),
	goldmark.WithRendererOptions(html.WithUnsafe()),
)

// render turns Markdown into HTML. The Markdown is this repository's own
// files, so raw HTML in it is trusted.
func render(src string) (template.HTML, error) {
	var buf bytes.Buffer
	if err := md.Convert([]byte(src), &buf); err != nil {
		return "", err
	}

	return template.HTML(buf.String()), nil
}

// loadChapters reads the guide chapters. A chapter file is named
// NN-slug.md. Its first line is "# Title". Its second paragraph, after a
// "> " marker, is the summary: the home page and the chapter show it, and it
// is the description of the page for search engines.
func loadChapters() ([]Chapter, error) {
	names, err := fs.Glob(files, "guide/*.md")
	if err != nil {
		return nil, err
	}

	slices.Sort(names)

	out := make([]Chapter, 0, len(names))

	for i, name := range names {
		b, err := fs.ReadFile(files, name)
		if err != nil {
			return nil, err
		}

		base := strings.TrimSuffix(path.Base(name), ".md")

		_, s, ok := strings.Cut(base, "-")
		if !ok {
			return nil, fmt.Errorf("%s: the name is not NN-slug.md", name)
		}

		title, rest, ok := strings.Cut(string(b), "\n")
		if !ok || !strings.HasPrefix(title, "# ") {
			return nil, fmt.Errorf("%s: the first line is not a # title", name)
		}

		rest = strings.TrimSpace(rest)

		summary, rest, _ := strings.Cut(rest, "\n\n")
		if !strings.HasPrefix(summary, "> ") {
			return nil, fmt.Errorf("%s: the second paragraph is not a > summary", name)
		}

		summary = strings.Join(strings.Fields(strings.ReplaceAll(summary, "\n> ", " ")[2:]), " ")

		h, err := render(rest)
		if err != nil {
			return nil, fmt.Errorf("render %s: %w", name, err)
		}

		out = append(out, Chapter{
			Slug:        s,
			Number:      i + 1,
			Title:       strings.TrimPrefix(title, "# "),
			Summary:     summary,
			Description: summary,
			HTML:        h,
		})
	}

	return out, nil
}
