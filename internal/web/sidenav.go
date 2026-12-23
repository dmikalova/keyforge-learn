package web

import (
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
// page current. The work comes first: the queue and a new record.
func codexSideNav(t Tabs, current string) layout.SideNav {
	link := func(href, label, page string) layout.NavLink {
		return layout.NavLink{Href: href, Label: label, Current: page != "" && page == current}
	}

	links := []layout.NavLink{link(OverviewPath, "Overview", NavOverview)}

	if t.Review || t.Agentic {
		q := link(QueuePath, "Review queue", NavQueue)
		if t.Waiting > 0 {
			q.Badge = itoa(t.Waiting)
		}

		links = append(links, q)
	}

	if t.Propose {
		n := link(NewRulingPath, "New record", NavNew)
		n.Icon = "plus"
		links = append(links, n)
	}

	records := link(ListPath, "Records", NavRecords)
	records.Current = current == NavRecords || current == NavPublished || current == NavOpen

	timing := link(TimingChartReviewPath, "Comprehensive Timing Chart", NavTiming)
	if t.DocSuggest {
		timing.Children = []layout.NavLink{
			link(TimingChartReviewPath+"/edit", "Suggest an edit", NavTimingEdit),
		}
	}

	links = append(links, records, timing)

	if t.Export {
		links = append(links, exportNav(t, link))
	}

	settings := link(SettingsPath, "Settings", NavSettings)
	settings.Icon = "gear"
	help := link(OverviewPath+"#how", "How Codex works", "")
	help.Icon = "help"

	return layout.SideNav{
		Label: "Codex pages",
		Links: links,
		Groups: [][]layout.NavLink{{
			{Href: CodexOrigin + "/", Label: "Gallery", External: true},
			{Href: "https://keyforging.com/mrb", Label: "Master Rulebook", External: true},
			{
				Href:     Origin + DocPagePath(rulings.DocTimingChart),
				Label:    "Public timing chart",
				External: true,
			},
		}},
		Footer: []layout.NavLink{help, settings},
	}
}

// exportNav is the Export link with a child for each Archon Arcana page. A
// child badge counts the changes that wait for its export, and the Export
// badge counts them all.
func exportNav(t Tabs, link func(href, label, page string) layout.NavLink) layout.NavLink {
	total := 0
	child := func(href, label, key string) layout.NavLink {
		l := link(href, label, navExport(key))
		if n := t.Exports[key]; n > 0 {
			l.Badge = itoa(n)
			total += n
		}

		return l
	}

	kids := []layout.NavLink{
		child(ExportPath+"/"+rulings.PageGlossary, "Glossary", rulings.PageGlossary),
	}
	for _, p := range ExportPages {
		kids = append(kids, child(ExportPath+"/"+p.Key, p.Name, p.Key))
	}

	kids = append(kids,
		child(ExportPath+"/"+rulings.TimingChartPage.Key, "Rulebook timing chart",
			rulings.TimingChartPage.Key),
		child(TimingChartReviewPath+"/export", "Comprehensive Timing Chart",
			rulings.DocTimingChart),
	)

	export := layout.NavLink{Label: "Export to Archon Arcana", Href: kids[0].Href, Children: kids}
	if total > 0 {
		export.Badge = itoa(total)
	}

	return export
}
