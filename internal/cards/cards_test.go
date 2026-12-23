package cards

import (
	"slices"
	"testing"

	"github.com/dmikalova/keyforge-data/card"
)

func TestIDsByTitle(t *testing.T) {
	t.Parallel()

	s := NewSnapshot(&card.Dataset{Cards: []card.Card{
		{
			ID:    "b-anger",
			Title: "Anger",
		},
		{ID: "a-anger", Title: "Anger"},
		{ID: "x", Title: "Bumpsy"},
	}})

	if got := s.IDsByTitle(" anger "); !slices.Equal(got, []string{"a-anger", "b-anger"}) {
		t.Errorf("IDsByTitle = %v", got)
	}

	if got := s.IDsByTitle("Nope"); len(got) != 0 {
		t.Errorf("IDsByTitle of no card = %v", got)
	}
}
