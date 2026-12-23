package server

import (
	"testing"
	"time"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
	"github.com/dmikalova/keyforge-learn/internal/web"
)

func TestSortRecords(t *testing.T) {
	t.Parallel()

	day := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	keyOrder := func() []rulings.Ruling {
		return []rulings.Ruling{
			{ID: "a", UpdatedAt: day.AddDate(0, 0, 2)},
			{ID: "b", UpdatedAt: day},
			{ID: "c", UpdatedAt: day.AddDate(0, 0, 5)},
		}
	}

	for order, want := range map[string]string{"": "abc", web.SortNewest: "cab", web.SortOldest: "bac"} {
		list := keyOrder()
		sortRecords(list, order)

		got := ""
		for i := range list {
			got += list[i].ID
		}

		if got != want {
			t.Errorf("sort %q = %s, want %s", order, got, want)
		}
	}
}

func TestFacetRecords(t *testing.T) {
	t.Parallel()

	list := []rulings.Ruling{
		{ID: "a", Kind: rulings.KindFAQ, Status: rulings.StatusPublished, Editors: []string{"Ann"}},
		{
			ID:      "b",
			Kind:    rulings.KindRuling,
			Status:  rulings.StatusPublished,
			Editors: []string{"Ann", "Bo"},
		},
		{ID: "c", Kind: rulings.KindFAQ, Status: rulings.StatusPublished},
	}
	l := web.ReviewList{Editor: "Ann"}

	shown := facetRecords(&l, rulings.Filter{Kind: rulings.KindFAQ}, list)
	if len(shown) != 1 || shown[0].ID != "a" {
		t.Errorf("shown = %v, want only a", shown)
	}

	// The editor chips ignore the editor filter; the kind chips keep it.
	if l.EditorCounts["Ann"] != 1 || l.EditorCounts["Bo"] != 0 {
		t.Errorf("editor counts = %v", l.EditorCounts)
	}

	if l.KindCounts[rulings.KindFAQ] != 1 || l.KindCounts[rulings.KindRuling] != 1 {
		t.Errorf("kind counts = %v", l.KindCounts)
	}
}
