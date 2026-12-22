package rulings

import (
	"context"
	"testing"
)

func TestListTextTitle(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	paged := imported("community-commentary:1", "It counts the houses.", "quadracorder")
	paged.Revision.AAPages = "Quadracorder"
	headed := imported("community-commentary:2", "It goes under the heading.")
	headed.MBRHeading = "Upgrades"
	carded := imported("community-commentary:3", "No title in the text.", "anger")

	if _, err := s.Import(ctx, []Imported{paged, headed, carded}); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		f    Filter
		want string
	}{
		{"AA page", Filter{Text: "quadra"}, "community-commentary:1"},
		{"rulebook heading", Filter{Text: "upgrades"}, "community-commentary:2"},
		{"card title", Filter{Text: "Ange", TextCards: []string{"anger"}}, "community-commentary:3"},
	} {
		list, err := s.List(ctx, tc.f)
		if err != nil {
			t.Fatal(err)
		}

		if len(list) != 1 || list[0].ImportKey != tc.want {
			t.Errorf("%s: %d rulings, want %s", tc.name, len(list), tc.want)
		}
	}
}
