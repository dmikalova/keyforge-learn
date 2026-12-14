package web

import "testing"

func TestFrameCrumb(t *testing.T) {
	for path, want := range map[string]string{
		QueuePath:      RulingsManager,
		ReviewPath:     RulingsManager,
		"/":            "",
		"/glossary":    "",
		"/learn/intro": "",
	} {
		if got := frame(PageView{Path: path}).Crumb; got != want {
			t.Errorf("crumb of %s = %q, want %q", path, got, want)
		}
	}

	if rulingsAction.Label != RulingsManager {
		t.Errorf("menu item = %q, want %q", rulingsAction.Label, RulingsManager)
	}
}
