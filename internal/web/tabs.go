package web

import (
	"github.com/dmikalova/mklv-ui/layout"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

// codexTabBar is the main tab bar of Codex. Only an admin sees the servers
// tab. A ruling page has no current tab.
func codexTabBar(t Tabs) layout.TabBar {
	tab := func(href, label, id string) layout.Tab {
		return layout.Tab{Href: href, Label: label, Current: t.Current == id}
	}

	b := layout.TabBar{
		Label: "Codex pages",
		Tabs:  []layout.Tab{tab(ListPath, "All rulings", TabRulings)},
	}

	if t.Review {
		b.Tabs = append(b.Tabs, tab(QueuePath, "Review drafts", TabQueue))
	}

	if t.Propose {
		b.Tabs = append(b.Tabs, tab(NewRulingPath, "New proposal", TabNew))
	}

	b.Tabs = append(b.Tabs,
		tab(ExportPath+"/"+ExportPages[0].Key, "Export", TabExport),
		tab(TimingChartReviewPath, "Comprehensive Timing Chart", TabDocument),
	)

	if t.Agentic {
		b.Tabs = append(b.Tabs, tab(AgenticPath, "Agentic proposals", TabAgentic))
	}

	if t.Admin {
		b.Tabs = append(b.Tabs, tab(ServersPath, "Discord servers", TabServers))
	}

	b.Tabs = append(b.Tabs, layout.Tab{
		Href: "https://keyforging.com/mrb", Label: "Master Rulebook", External: true,
	})

	return b
}

// docTabBar is the tab bar of the pages of a document.
func docTabBar(info rulings.DocumentInfo, rights DocRights, current string) layout.TabBar {
	base := DocReviewPath(info.ID)
	b := layout.TabBar{Label: info.Title + " pages", Sub: true}

	b.Tabs = append(
		b.Tabs,
		layout.Tab{Href: base, Label: "Suggestions and history", Current: current == "review"},
	)

	if rights.Suggest {
		b.Tabs = append(
			b.Tabs,
			layout.Tab{Href: base + "/edit", Label: "Suggest an edit", Current: current == "edit"},
		)
	}

	b.Tabs = append(
		b.Tabs,
		layout.Tab{
			Href:    base + "/export",
			Label:   "Export to Archon Arcana",
			Current: current == "export",
		},
		layout.Tab{Href: Origin + DocPagePath(info.ID), Label: "Published page"},
	)

	return b
}

// exportTabBar is the tab bar of the Archon Arcana export pages.
func exportTabBar(current string) layout.TabBar {
	b := layout.TabBar{Label: "Archon Arcana pages", Sub: true}

	for _, p := range ExportPages {
		b.Tabs = append(
			b.Tabs,
			layout.Tab{Href: ExportPath + "/" + p.Key, Label: p.Name, Current: p.Key == current},
		)
	}

	b.Tabs = append(b.Tabs,
		layout.Tab{
			Href: ExportPath + "/" + rulings.PageGlossary, Label: "Glossary",
			Current: current == rulings.PageGlossary,
		},
		layout.Tab{
			Href: ExportPath + "/" + rulings.TimingChartPage.Key, Label: "Timing Chart",
			Current: current == rulings.TimingChartPage.Key,
		},
	)

	return b
}
