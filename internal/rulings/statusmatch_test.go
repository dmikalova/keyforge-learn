package rulings

import "testing"

func TestStatusMatches(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		f      Filter
		status string
		want   bool
	}{
		{Filter{}, StatusPublished, true},
		{Filter{}, StatusDeleted, false},
		{Filter{Removed: true}, StatusDuplicate, true},
		{Filter{Status: StatusOpen}, StatusInReview, true},
		{Filter{Status: StatusOpen}, StatusPublished, false},
		{Filter{Status: StatusDeleted}, StatusDeleted, true},
		{Filter{Status: StatusDraft}, StatusIdea, false},
	} {
		if got := c.f.StatusMatches(c.status); got != c.want {
			t.Errorf("%+v matches %s = %v, want %v", c.f, c.status, got, c.want)
		}
	}
}
