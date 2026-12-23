package web

import (
	"net/url"
	"strings"
	"testing"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

func TestFilterChips(t *testing.T) {
	t.Parallel()

	l := ReviewList{
		Status:     rulings.StatusOpen,
		Query:      url.Values{"status": {rulings.StatusOpen}, "q": {"fight"}, "done": {"saved"}},
		KindCounts: map[string]int{rulings.KindFAQ: 2, rulings.KindRule: 1},
		StatusCounts: map[string]int{
			rulings.StatusDraft: 3, rulings.StatusPublished: 4, rulings.StatusDeleted: 5,
			rulings.StatusOpen: 3,
		},
	}

	if got := l.FilterURL(
		"kind",
		rulings.KindFAQ,
	); got != ListPath+"?kind=faq&q=fight&status=open" {
		t.Errorf("kind URL = %s", got)
	}

	if got := l.FilterURL("status", rulings.StatusOpen); got != ListPath+"?q=fight" {
		t.Errorf("the URL of the chip that is on = %s, want it off", got)
	}

	if l.StatusTotal() != 7 || l.KindTotal() != 3 {
		t.Errorf("totals = %d, %d", l.StatusTotal(), l.KindTotal())
	}

	out := renderToString(t, filterChips(l))
	for _, want := range []string{
		`aria-current="true"`, `Drafts and proposals <span class="mk-n">3</span>`,
		`MRB FAQ <span class="mk-n">2</span>`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the chips have no %q:\n%s", want, out)
		}
	}

	if strings.Contains(out, statusLabel(rulings.StatusWithdrawn)) {
		t.Error("a status without records has a chip")
	}
}

func TestListShow(t *testing.T) {
	for _, tc := range []struct {
		show string
		want int
	}{
		{"", ListPage}, {"x", ListPage}, {"5", ListPage}, {"250", 250}, {"99999999", maxShow},
	} {
		if got := ListShow(tc.show); got != tc.want {
			t.Errorf("ListShow(%q) = %d, want %d", tc.show, got, tc.want)
		}
	}

	l := ReviewList{
		Query:   url.Values{"q": {"fight"}, "show": {"200"}},
		Items:   make([]RulingItem, 200),
		Matches: 450,
	}
	if got := l.MoreURL(ListPage); got != ListPath+"?q=fight&show=300#record-201" {
		t.Errorf("MoreURL = %q", got)
	}

	if got := l.FilterURL("kind", "faq"); got != ListPath+"?kind=faq&q=fight" {
		t.Errorf("a new filter keeps the show count: %q", got)
	}

	if l.More() != 250 {
		t.Errorf("More = %d, want 250", l.More())
	}
}
