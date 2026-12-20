package web

import (
	"github.com/dmikalova/mklv-ui/layout"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

// codexSideNav is the side navigation of Codex. sub are the pages under the
// link of the tab under. A parent link is current only when none of its
// pages is. Only an admin sees the servers link. A ruling page has no
// current link.
func codexSideNav(t Tabs, under string, sub []layout.NavLink) layout.SideNav {
	subCurrent := false

	for _, l := range sub {
		subCurrent = subCurrent || l.Current
	}

	link := func(href, label, id string) layout.NavLink {
		l := layout.NavLink{Href: href, Label: label, Current: t.Current == id}
		if id == under {
			l.Children = sub
			l.Current = l.Current && !subCurrent
		}

		return l
	}

	n := layout.SideNav{
		Label: "Codex pages",
		Links: []layout.NavLink{link(ListPath, "All rulings", TabRulings)},
	}

	if t.Review {
		n.Links = append(n.Links, link(QueuePath, "Review drafts", TabQueue))
	}

	if t.Propose {
		n.Links = append(n.Links, link(NewRulingPath, "New proposal", TabNew))
	}

	if t.Agentic {
		n.Links = append(n.Links, link(AgenticPath, "Agentic proposals", TabAgentic))
	}

	n.Links = append(n.Links,
		link(TimingChartReviewPath, "Comprehensive Timing Chart", TabDocument),
		link(ExportPath+"/"+ExportPages[0].Key, "Archon Arcana export", TabExport),
	)

	if t.Admin {
		n.Links = append(n.Links, link(ServersPath, "Discord servers", TabServers))
	}

	n.Links = append(n.Links, layout.NavLink{
		Href: "https://keyforging.com/mrb", Label: "Master Rulebook", External: true,
	})

	return n
}

// docNav are the pages of a document, under its link. The link itself goes
// to the suggestions and the history, so current "review" marks the link.
func docNav(info rulings.DocumentInfo, rights DocRights, current string) []layout.NavLink {
	base := DocReviewPath(info.ID)

	var out []layout.NavLink

	if rights.Suggest {
		out = append(out, layout.NavLink{
			Href: base + "/edit", Label: "Suggest an edit", Current: current == "edit",
		})
	}

	return append(out,
		layout.NavLink{
			Href: base + "/export", Label: "Export to Archon Arcana", Current: current == "export",
		},
		layout.NavLink{Href: Origin + DocPagePath(info.ID), Label: "Published page"},
	)
}

// exportNav are the Archon Arcana export pages, under the export link.
func exportNav(current string) []layout.NavLink {
	var out []layout.NavLink

	for _, p := range ExportPages {
		out = append(out, layout.NavLink{
			Href: ExportPath + "/" + p.Key, Label: p.Name, Current: p.Key == current,
		})
	}

	return append(out,
		layout.NavLink{
			Href: ExportPath + "/" + rulings.PageGlossary, Label: "Glossary",
			Current: current == rulings.PageGlossary,
		},
		layout.NavLink{
			Href: ExportPath + "/" + rulings.TimingChartPage.Key, Label: "Timing Chart",
			Current: current == rulings.TimingChartPage.Key,
		},
	)
}
