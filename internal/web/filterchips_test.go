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

// TestReviewChips checks the reviews chips and the other filters: no counts,
// the chip that is on, and a link that turns it off.
func TestReviewChips(t *testing.T) {
	t.Parallel()

	l := ReviewList{
		Reviews: rulings.ReviewsChanges,
		NotOnAA: true,
		Query:   url.Values{"reviews": {rulings.ReviewsChanges}, "notaa": {"1"}},
	}

	out := renderToString(t, filterChips(l))
	for _, want := range []string{
		`href="/manage/all?notaa=1" aria-current="true" title="Show the records with an open request for changes">Changes asked`,
		`href="/manage/all?reviews=changes" aria-current="true" title="Show the rulebook rules that have no Archon Arcana page">Rule not on Archon Arcana`,
		`href="/manage/all?notaa=1&amp;reviews=mine"`,
		`href="/manage/all?notaa=1&amp;reviews=changes&amp;unmatched=1"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the chips have no %q:\n%s", want, out)
		}
	}
}

// TestSortChips checks the sort chips: the key order is on by default, and
// the chip of the sort that is on links back to the key order.
func TestSortChips(t *testing.T) {
	t.Parallel()

	out := renderToString(t, filterChips(ReviewList{Query: url.Values{}}))
	if !strings.Contains(
		out,
		`aria-current="true" title="Show the records in the order of their keys">Key`,
	) {
		t.Errorf("the key order is not on by default:\n%s", out)
	}

	out = renderToString(
		t,
		filterChips(ReviewList{Sort: SortNewest, Query: url.Values{"sort": {SortNewest}}}),
	)
	if !strings.Contains(
		out,
		`href="/manage/all" aria-current="true" title="Show the most recently changed records first">Newest change`,
	) {
		t.Errorf("the newest chip is not on:\n%s", out)
	}
}

// TestEditorChips checks the editor chips: the most records first, and a
// chip for the picked editor even when no record passes with it.
func TestEditorChips(t *testing.T) {
	t.Parallel()

	l := ReviewList{
		Editor:       "Zed",
		EditorCounts: map[string]int{"Ann": 2, "Bo": 5},
		Query:        url.Values{"editor": {"Zed"}},
	}
	if got := strings.Join(l.Editors(), ","); got != "Bo,Ann,Zed" {
		t.Errorf("editors = %s, want Bo,Ann,Zed", got)
	}

	out := renderToString(t, filterChips(l))
	for _, want := range []string{
		`href="/manage/all?editor=Bo" title="Show the records with a revision by Bo">Bo <span class="mk-n">5</span>`,
		`href="/manage/all" aria-current="true" title="Show the records with a revision by Zed">Zed <span class="mk-n">0</span>`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the chips have no %q:\n%s", want, out)
		}
	}

	if out := renderToString(
		t,
		filterChips(ReviewList{Query: url.Values{}}),
	); strings.Contains(
		out,
		`aria-label="Editor"`,
	) {
		t.Error("the editor row shows without editors")
	}
}
