package web

import (
	"net/url"

	"github.com/dmikalova/mklv-ui/layout"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

// The pages of the side navigation of Codex. A page that is not in the
// navigation, such as a ruling, has no current link.
const (
	NavOverview   = "overview"
	NavRecords    = "records"
	NavPublished  = "published"
	NavOpen       = "open"
	NavQueue      = "queue"
	NavNew        = "new"
	NavTiming     = "timing"
	NavTimingEdit = "timing-edit"
	NavSettings   = "settings"
)

// navExport is the navigation page of the export of an Archon Arcana page,
// by its key, such as rulings.PageFAQ or rulings.DocTimingChart.
func navExport(key string) string { return "export:" + key }

// recordsNav is the navigation page of the list of rulings with a status
// filter.
func recordsNav(status string) string {
	switch status {
	case rulings.StatusPublished:
		return NavPublished
	case rulings.StatusOpen:
		return NavOpen
	}

	return NavRecords
}

// codexSideNav is the side navigation of Codex. It is the same on every
// Codex page: it shows each page that the reader may open, and marks the
// page current.
func codexSideNav(t Tabs, current string) layout.SideNav {
	link := func(href, label, page string) layout.NavLink {
		return layout.NavLink{Href: href, Label: label, Current: page != "" && page == current}
	}

	records := link(ListPath, "Records", NavRecords)
	records.Children = []layout.NavLink{
		link(ListPath+"?status="+rulings.StatusPublished, "Published", NavPublished),
		link(
			ListPath+"?status="+url.QueryEscape(rulings.StatusOpen),
			"Drafts and proposals",
			NavOpen,
		),
	}

	if t.Review || t.Agentic {
		records.Children = append(records.Children, link(QueuePath, "Review queue", NavQueue))
	}

	if t.Propose {
		n := link(NewRulingPath, "New proposal", NavNew)
		n.Icon = "plus"
		records.Children = append(records.Children, n)
	}

	timing := link(TimingChartReviewPath, "Timing Chart", NavTiming)
	if t.DocSuggest {
		timing.Children = []layout.NavLink{
			link(TimingChartReviewPath+"/edit", "Edit", NavTimingEdit),
		}
	}

	// A badge counts the changes that wait for an export.
	exportLink := func(href, label, key string) layout.NavLink {
		l := link(href, label, navExport(key))
		if n := t.Exports[key]; n > 0 {
			l.Badge = itoa(n)
		}

		return l
	}

	export := link(ExportPath+"/"+rulings.PageGlossary, "Export to Archon Arcana", "")
	export.Children = append(export.Children,
		exportLink(ExportPath+"/"+rulings.PageGlossary, "Glossary", rulings.PageGlossary))

	for _, p := range ExportPages {
		export.Children = append(export.Children, exportLink(ExportPath+"/"+p.Key, p.Name, p.Key))
	}

	export.Children = append(export.Children,
		exportLink(ExportPath+"/"+rulings.TimingChartPage.Key, "Timing Chart",
			rulings.TimingChartPage.Key),
		exportLink(TimingChartReviewPath+"/export", "Comprehensive Timing Chart",
			rulings.DocTimingChart),
	)

	settings := link(SettingsPath, "Settings", NavSettings)
	settings.Icon = "gear"

	links := []layout.NavLink{link(OverviewPath, "Manager overview", NavOverview), records, timing}
	if t.Export {
		links = append(links, export)
	}

	return layout.SideNav{
		Label: "Codex pages",
		Links: links,
		Groups: [][]layout.NavLink{{
			{Href: "https://keyforging.com/mrb", Label: "Master Rulebook", External: true},
			{
				Href:     Origin + DocPagePath(rulings.DocTimingChart),
				Label:    "Comprehensive Timing Chart",
				External: true,
			},
			{Href: CodexOrigin + "/", Label: "Codex", External: true},
		}},
		Footer: []layout.NavLink{settings},
	}
}
