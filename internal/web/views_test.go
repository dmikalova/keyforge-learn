package web

import (
	"testing"

	"github.com/dmikalova/keyforge-learn/internal/content"
)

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
