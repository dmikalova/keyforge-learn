package web

import (
	"testing"

	"github.com/dmikalova/keyforge-learn/internal/content"
)

func TestCodexFrame(t *testing.T) {
	if got := siteFor(PageView{Codex: true}).Name; got != "Codex" {
		t.Errorf("Codex site name = %q", got)
	}

	if got := siteFor(PageView{}).Name; got != "Learn" {
		t.Errorf("learn site name = %q", got)
	}

	if f := frame(PageView{Codex: true}); f.Middle != nil || len(f.Actions) != 0 {
		t.Error("a Codex page has the learn header")
	}

	if f := frame(PageView{Codex: true, Section: "glossary"}); f.Middle != nil ||
		len(f.Actions) != 1 || f.Actions[0].Href != OverviewPath {
		t.Error("the Codex glossary header is not the Manage button alone")
	}

	if rulingsAction.Label != RulingsManager || rulingsAction.Href != CodexOrigin+OverviewPath {
		t.Errorf("menu item = %q %q", rulingsAction.Label, rulingsAction.Href)
	}
}

func TestBrowseCount(t *testing.T) {
	t.Parallel()

	kinds := []KindCount{
		{Kind: content.KindRule, Count: 144},
		{Kind: content.KindCardFAQ, Count: 93},
		{Kind: content.KindFAQ, Count: 33},
	}
	if got := BrowseCount(kinds); got != 177 {
		t.Errorf("BrowseCount = %d, want 177 without the Card FAQ", got)
	}
}
