package rulings

import (
	"context"
	"testing"
)

func TestCachedListsFollowWrites(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	if _, err := s.Import(ctx, []Imported{draft("sheet:1")}); err != nil {
		t.Fatal(err)
	}

	waiting := func() []Queued {
		t.Helper()

		got, err := s.Waiting(ctx)
		if err != nil {
			t.Fatal(err)
		}

		return got
	}

	first := waiting()
	if len(first) != 1 {
		t.Fatalf("waiting = %d rulings, want 1", len(first))
	}

	// A copy for the caller: a change to it does not reach the cache.
	first[0].Ruling.ID = "changed"

	v1, err := s.Version(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if again := waiting(); len(again) != 1 || again[0].Ruling.ID == "changed" {
		t.Fatalf("the cached list changed: %+v", again)
	}

	if _, err := s.Import(ctx, []Imported{draft("sheet:2")}); err != nil {
		t.Fatal(err)
	}

	if got := waiting(); len(got) != 2 {
		t.Fatalf("after an import: waiting = %d rulings, want 2", len(got))
	}

	j := Reviewer{ID: "j1", Name: "Judge One", Judge: true}

	list := waiting()
	if _, err := s.AddReview(ctx, list[0].Ruling.ID, list[0].Ruling.Latest.Number, j,
		VerdictApprove, ""); err != nil {
		t.Fatal(err)
	}

	approvals := 0

	after := waiting()
	for i := range after {
		approvals += after[i].Approvals
	}

	if approvals != 1 {
		t.Fatalf("after a review: %d approvals, want 1", approvals)
	}

	if _, err := s.db.Exec(
		ctx,
		"DELETE FROM keyforge_learn.rulings WHERE import_key = 'sheet:2'",
	); err != nil {
		t.Fatal(err)
	}

	if got := waiting(); len(got) != 1 {
		t.Fatalf("after a delete: waiting = %d rulings, want 1", len(got))
	}

	v2, err := s.Version(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if v1 == v2 {
		t.Fatal("the version did not change after the writes")
	}
}
