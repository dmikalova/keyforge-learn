package web

import (
	"testing"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

func TestCiteSource(t *testing.T) {
	item := func(kind, q string, cards ...CardRef) RulingItem {
		return RulingItem{Kind: kind, Latest: RevisionItem{Question: q, Cards: cards}}
	}

	cases := []struct {
		r    RulingItem
		want string
	}{
		{item(rulings.KindRule, "Ward"), "[[Ward]]"},
		{
			item(rulings.KindFAQ, "Does it?", CardRef{ID: "nexus", Title: "Nexus"},
				CardRef{ID: "badger", Title: "Badger"}),
			"[[Nexus]] / [[Badger]] FAQ",
		},
		{
			item(rulings.KindCommentary, "", CardRef{ID: "x-eviltwin", Title: "Old Egad"}),
			"[[Old Egad (Evil Twin)]] Commentary",
		},
		{item(rulings.KindFAQ, "Can a  player pass?"), "FAQ: Can a player pass?"},
	}

	for i := range cases {
		tc := &cases[i]
		if got := CiteSource(tc.r); got != tc.want {
			t.Errorf("CiteSource = %q, want %q", got, tc.want)
		}
	}
}
