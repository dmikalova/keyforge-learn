package web

import (
	"strings"

	"github.com/a-h/templ"
	kfui "github.com/dmikalova/keyforge-ui"
	"github.com/dmikalova/login/client"
	"github.com/dmikalova/mklv-ui/icons"
	"github.com/dmikalova/mklv-ui/layout"

	"github.com/dmikalova/keyforge-learn/internal/content"
)

// PageView is what every page adds to the frame.
type PageView struct {
	// Title is the page title, before " · Learn KeyForge". Empty is the
	// title of the site.
	Title       string
	Description string
	// Path is the routed path of the page. The canonical URL is Origin and
	// Path.
	Path string
	// Section marks the current part of the site in the header: "learn" or
	// "glossary".
	Section string
	// Query is the glossary search from the URL.
	Query string
	// Feedback shows the feedback form.
	Feedback bool
	// Head is more content for the head, such as JSON-LD.
	Head templ.Component
	// OGPath is the path of the link preview of the page, such as the preview
	// of a chapter. Empty is the Learn preview of keyforge-ui.
	OGPath string
	// NoOGImage leaves the image out of the link preview, so that a chat
	// shows the text of the page as a compact card.
	NoOGImage bool
}

// Origin is the scheme and host of the production site. A canonical URL
// always uses it, never the request host: a Cloud Run host must not leak.
const Origin = "https://learn.keyforge.cards"

// CodexOrigin is the origin of Codex, the rulings manager. The learn service
// serves it too, by the host.
const CodexOrigin = "https://codex.keyforge.cards"

// Canonical returns the canonical URL of a routed path. No query parameter
// picks the content of a page, so the URL has no query.
func Canonical(path string) string {
	return Origin + path
}

// The texts of the head. Each description has 120 to 160 characters, so a
// search engine shows all of it.
const (
	// HomeDescription is the description of the home page and the site.
	HomeDescription = "Learn to play KeyForge in about ten minutes with a short " +
		"illustrated guide. Then search the Master Rulebook, the FAQ and quick " +
		"answers as you play."
	// GlossaryDescription is the description of the glossary.
	GlossaryDescription = "Search every KeyForge rule, keyword, timing step and " +
		"FAQ of the Master Rulebook. The search finds the answer as you type, " +
		"also with a typo."
	// ReferenceDescription is the description of the quick reference.
	ReferenceDescription = "A one-page KeyForge quick reference to print: set " +
		"up, the turn steps, card types, fighting, keywords, bonus icons, " +
		"tokens and the houses."
)

// frame returns the part of the page shell that the page gives: the title,
// the canonical path, the link preview and the header middle.
func frame(v PageView) layout.Page {
	return layout.Page{
		Title:       v.Title,
		Description: v.Description,
		Path:        v.Path,
		OG:          pageOG(v),
		Head:        v.Head,
		Crumb:       crumb(v.Path),
		Middle:      headerNav(v),
		Wide:        true,
		Actions:     []layout.Action{rulingsAction},
	}
}

// RulingsManager is the name of the rulings pages, in the menu and in the
// header after the site name.
const RulingsManager = "Codex"

// crumb returns the part name of the header: Codex on the rulings
// pages, and none on the other pages.
func crumb(path string) string {
	if strings.HasPrefix(path, "/rulings/") {
		return RulingsManager
	}

	return ""
}

// rulingsAction is the Codex item of the menu. The pages are public and
// cached, so the browser shows it only to a user with a rulings role
// (data-mk-role). The rulings pages check the role again.
var rulingsAction = layout.Action{
	ItemID:   "mk-rulings",
	Label:    RulingsManager,
	Icon:     icons.Document(icons.Size(18)),
	Href:     CodexOrigin + ReviewPath,
	MenuOnly: true,
	Attrs: templ.Attributes{
		"hidden": true,
		"data-mk-role": strings.Join([]string{
			client.RoleRulingsJudge, client.RoleRulingsEditor,
			client.RoleRulingsProposer, client.RoleRulingsViewer,
		}, " "),
	},
}

// Breadcrumbs returns the BreadcrumbList JSON-LD of a chapter: the home
// page, then the chapter.
func Breadcrumbs(title, path string) templ.Component {
	return layout.JSONLD(layout.Breadcrumbs(
		layout.Crumb{Name: Site.Title, URL: Canonical("/")},
		layout.Crumb{Name: title, URL: Canonical(path)},
	))
}

// HomeJSONLD is the structured data of the home page: a WebSite with the
// glossary search as its SearchAction.
func HomeJSONLD() templ.Component {
	return layout.JSONLD(layout.WebSite(
		Site.Title,
		Canonical("/"),
		HomeDescription,
		Canonical("/glossary")+"?q={search_term_string}",
	))
}

// KindCount is one filter chip of the glossary.
type KindCount struct {
	Kind  string
	Count int
}

// KindCounts counts the entries of each kind, in a fixed order.
func KindCounts(entries []content.Entry) []KindCount {
	order := []string{
		content.KindQuick,
		content.KindRule,
		content.KindFAQ,
		content.KindCardFAQ,
		content.KindTiming,
		content.KindComprehensive,
		content.KindCommentary,
	}
	n := map[string]int{}

	for _, e := range entries {
		n[e.Kind]++
	}

	out := make([]KindCount, 0, len(order))

	for _, k := range order {
		if n[k] > 0 {
			out = append(out, KindCount{Kind: k, Count: n[k]})
		}
	}

	return out
}

// BrowseCount is the number of entries that the glossary shows before a
// search: every kind but the Card FAQ, which shows on a search or its chip.
func BrowseCount(kinds []KindCount) int {
	n := 0

	for _, k := range kinds {
		if k.Kind != content.KindCardFAQ {
			n += k.Count
		}
	}

	return n
}

// kindClass is the CSS class of a kind tag.
func kindClass(kind string) string {
	return "tag-" + strings.ReplaceAll(strings.ToLower(kind), " ", "-")
}

// ariaCurrent is the aria-current value of a navigation link.
func ariaCurrent(on bool) string {
	if on {
		return "page"
	}

	return "false"
}

// ogImage is the link preview of every page: the Learn preview of
// keyforge-ui, at its versioned URL.
var ogImage = func() layout.OG {
	a, _ := kfui.AppByID(kfui.Learn)

	return a.OG()
}()

// OGFile is the static name of the link preview. The old URL
// /static/img/og.jpg serves it, for the link previews that other sites keep.
var OGFile = func() string {
	a, _ := kfui.AppByID(kfui.Learn)

	return a.PreviewFile()
}()

// pageOG is the link preview of a page: its own image at OGPath, or the
// Learn preview.
func pageOG(v PageView) layout.OG {
	o := ogImage
	if v.OGPath != "" {
		o.Image = Origin + v.OGPath
	}

	if v.NoOGImage {
		o.Image = ""
	}

	return o
}

// ChapterOGPath is the path of the link preview of a chapter.
func ChapterOGPath(slug string) string { return "/og/c/" + slug + ".jpg" }
