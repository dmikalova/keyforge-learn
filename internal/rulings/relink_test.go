package rulings

import (
	"context"
	"testing"
)

// TestImportRelinksAGoneRuling checks that a block that left the page and
// came back with the same text gets its old ruling, not a second one.
func TestImportRelinksAGoneRuling(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	im := func(i int) Imported {
		return Imported{
			ImportKey: PageCommentary + ":" + itoa(i), Kind: KindCommentary,
			Authority: AuthorityCommunity, Status: StatusPublished,
			Revision: Content{Answer: "Turnkey does not resolve."},
		}
	}

	if _, err := s.Import(ctx, []Imported{im(0)}); err != nil {
		t.Fatal(err)
	}

	id, err := s.IDByKey(ctx, PageCommentary+":0")
	if err != nil {
		t.Fatal(err)
	}

	page := "{{RuleData\n|RulesText=Turnkey does not resolve.\n}}"
	if err := s.SavePage(ctx, PageCommentary, page); err != nil {
		t.Fatal(err)
	}

	// The block leaves the page, then comes back in another place.
	if err := s.SyncPage(ctx, PageCommentary, "{{RuleData\n|RulesText=Other.\n}}"); err != nil {
		t.Fatal(err)
	}

	st, err := s.Import(ctx, []Imported{im(1)})
	if err != nil {
		t.Fatal(err)
	}

	got, err := s.IDByKey(ctx, PageCommentary+":1")
	if err != nil || got != id || st.Added != 0 {
		t.Fatalf(
			"the block got ruling %q (added %d), want the old ruling %q: %v",
			got,
			st.Added,
			id,
			err,
		)
	}
}
