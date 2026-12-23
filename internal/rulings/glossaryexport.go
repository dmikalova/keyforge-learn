package rulings

import (
	"cmp"
	"errors"
	"regexp"
	"slices"
	"strings"
)

// GlossaryCategory is the category of the Archon Arcana glossary pages.
const GlossaryCategory = "[[Category:Glossary]]"

// GlossaryChange is one glossary rule whose published text differs from its
// Archon Arcana page. Each rule is its own page, so each change is pasted on
// its own.
type GlossaryChange struct {
	RulingID string
	// Title is the title of the Archon Arcana page.
	Title string
	// New is true for a rulebook rule that has no Archon Arcana page yet.
	New bool
	// Live is the body of the page at the import. A new page has none.
	Live string
	// Ours is the published text of the rule.
	Ours string
	// Text is the page source to paste into the wiki editor. For a rule
	// that is a section of another page, it is the section text.
	Text string
	// SectionPage and SectionName are the page and the labeled section
	// that hold the text of a rule, such as the forge section of Rules.
	SectionPage, SectionName string
}

// URL is the address of the page on Archon Arcana.
func (c GlossaryChange) URL() string { return WikiURL(c.page()) }

// EditURL is the address of the source editor of the page.
func (c GlossaryChange) EditURL() string { return AAPage{Title: c.page()}.EditURL() }

// page is the page to edit: the page of the section, or the rule page.
func (c GlossaryChange) page() string {
	if c.SectionPage != "" {
		return c.SectionPage
	}

	return c.Title
}

// GlossaryChanges lists the published glossary rules that differ from the
// saved source of their page, and the rulebook rules without a page. pages
// maps an Archon Arcana key, such as "aa-glossary:Elusive", to the saved
// source. A glossary record without a saved page is a rulebook rule
// without a page.
// The changed pages come first, then the new ones, each by title.
func GlossaryChanges(list []Ruling, pages map[string]string) []GlossaryChange {
	var out []GlossaryChange

	// byRecord finds the page of a record key. A key from before the slugs
	// (cmd/record-keys) finds it by its slug too.
	byRecord := map[string]string{}

	for page := range pages {
		if k := PageRecordKey(page); k != "" {
			byRecord[k] = page
		}
	}

	for i := range list {
		r := &list[i]
		// The timing chart page is built from the rulebook (TimingChartWikitext).
		if r.Status != StatusPublished || r.Kind != KindRule {
			continue
		}

		ours := strings.TrimSpace(r.Latest.Answer)

		if !strings.HasPrefix(r.ImportKey, KeyGlossary+":") {
			continue
		}

		pageKey, ok := byRecord[KeySlug(r.ImportKey)]
		title := strings.TrimPrefix(pageKey, PageGlossary+":")
		source := pages[pageKey]

		if !ok {
			if IsCrossRef(ours) {
				continue
			}

			out = append(out, GlossaryChange{
				RulingID: r.ID,
				Title:    r.Latest.Question,
				New:      true,
				Ours:     ours,
				Text:     ours + "\n\n" + GlossaryCategory + "\n",
			})

			continue
		}

		if page, name, ok := ShownSection(source); ok {
			if live := strings.TrimSpace(pages[SectionKey(page, name)]); live != ours {
				out = append(out, GlossaryChange{
					RulingID:    r.ID,
					Title:       title,
					Live:        live,
					Ours:        ours,
					Text:        ours,
					SectionPage: page,
					SectionName: name,
				})
			}

			continue
		}

		if live := PageBody(source); live != ours {
			out = append(out, GlossaryChange{
				RulingID: r.ID,
				Title:    title,
				Live:     live,
				Ours:     ours,
				Text:     WithPageBody(source, ours),
			})
		}
	}

	slices.SortFunc(out, func(a, b GlossaryChange) int {
		if a.New != b.New {
			if a.New {
				return 1
			}

			return -1
		}

		return cmp.Compare(a.Title, b.Title)
	})

	return out
}

// WithPageBody puts a new body into a page source. It keeps the page parts
// that PageBody drops: the ones before the body stay at the top, and the
// rest, such as the categories, go after the new body.
func WithPageBody(source, body string) string {
	var head, tail []string

	inHead, end := true, 0

	for _, loc := range pageMeta.FindAllStringIndex(source, -1) {
		if strings.TrimSpace(source[end:loc[0]]) != "" {
			inHead = false
		}

		part := source[loc[0]:loc[1]]
		if inHead {
			head = append(head, part)
		} else {
			tail = append(tail, part)
		}

		end = loc[1]
	}

	var b strings.Builder

	if len(head) > 0 {
		b.WriteString(strings.Join(head, "\n") + "\n")
	}

	b.WriteString(strings.TrimSpace(body) + "\n")

	if len(tail) > 0 {
		b.WriteString("\n" + strings.Join(tail, "\n") + "\n")
	}

	return b.String()
}

// ErrLiveChanged is a live page that the export cannot change any more: a
// new page that somebody made, or a section that is gone.
var ErrLiveChanged = errors.New("archon arcana changed the page")

// sectionRe matches the labeled section name of a page source. Its group
// is the text of the section.
func sectionRe(name string) *regexp.Regexp {
	q := regexp.QuoteMeta(name)

	return regexp.MustCompile(
		`(?s)(<section\s+begin\s*=\s*"?` + q + `"?\s*/>)(.*?)(<section\s+end\s*=\s*"?` + q + `"?\s*/>)`,
	)
}

// SectionText returns the text of the labeled section name of a page
// source, or false.
func SectionText(source, name string) (string, bool) {
	m := sectionRe(name).FindStringSubmatch(source)
	if m == nil {
		return "", false
	}

	return m[2], true
}

// LiveText is the text of the live page that the change replaces: the
// section, or the page body. A new page has none.
func (c GlossaryChange) LiveText(live string) string {
	switch {
	case c.New:
		return ""
	case c.SectionName != "":
		t, _ := SectionText(live, c.SectionName)

		return strings.TrimSpace(t)
	}

	return PageBody(live)
}

// Apply returns the source of the live page with the published text of the
// rule in place of LiveText. It returns ErrLiveChanged for a new page that
// exists now, or a section that the live page no longer has.
func (c GlossaryChange) Apply(live string) (string, error) {
	switch {
	case c.New:
		if strings.TrimSpace(live) != "" {
			return "", ErrLiveChanged
		}

		return c.Text, nil
	case c.SectionName != "":
		m := sectionRe(c.SectionName).FindStringSubmatchIndex(live)
		if m == nil {
			return "", ErrLiveChanged
		}

		old := live[m[4]:m[5]]
		lead := old[:len(old)-len(strings.TrimLeft(old, " \t\n"))]
		trail := old[len(strings.TrimRight(old, " \t\n")):]

		return live[:m[4]] + lead + c.Ours + trail + live[m[5]:], nil
	}

	return WithPageBody(live, c.Ours), nil
}

// SameWords reports whether two texts have the same words, whatever the
// spaces and line breaks between them.
func SameWords(a, b string) bool {
	return strings.Join(strings.Fields(a), " ") == strings.Join(strings.Fields(b), " ")
}

// SavedKey is the key of the saved source that the change updates: the
// section, or the glossary page.
func (c GlossaryChange) SavedKey() string {
	if c.SectionName != "" {
		return SectionKey(c.SectionPage, c.SectionName)
	}

	return PageGlossary + ":" + c.Title
}

// EditTitle is the title of the Archon Arcana page that the change edits.
func (c GlossaryChange) EditTitle() string { return c.page() }
