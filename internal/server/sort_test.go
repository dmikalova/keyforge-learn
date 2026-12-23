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
