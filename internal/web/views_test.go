package web

import "testing"

func TestFrame(t *testing.T) {
	if got := siteFor(PageView{}).Name; got != "Learn" {
		t.Errorf("site name = %q", got)
	}

	if f := frame(PageView{}); f.Middle == nil {
		t.Error("a learn page has no header links")
	}

	if rulingsAction.Label != RulingsManager || rulingsAction.Href != CodexOrigin+"/manage" {
		t.Errorf("menu item = %q %q", rulingsAction.Label, rulingsAction.Href)
	}
}
