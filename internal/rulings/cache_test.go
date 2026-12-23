package rulings

import (
	"context"
	"reflect"
	"slices"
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

func TestUnremovedMatchesList(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	same := func(step string) {
		t.Helper()

		want, err := s.List(ctx, Filter{})
		if err != nil {
			t.Fatal(err)
		}

		got, err := s.Unremoved(ctx)
		if err != nil {
			t.Fatal(err)
		}

		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: Unremoved differs from List:\n got %+v\nwant %+v", step, got, want)
		}
	}

	if _, err := s.Import(ctx, []Imported{
		draft("sheet:1"), draft("sheet:2"), imported(KeyFAQ+":0", "Yes.", "anger-brobnar"),
	}); err != nil {
		t.Fatal(err)
	}

	same("first read")

	list, err := s.List(ctx, Filter{})
	if err != nil {
		t.Fatal(err)
	}

	i := slices.IndexFunc(list, func(r Ruling) bool { return r.Status == StatusDraft })

	j := Reviewer{ID: "j1", Name: "Judge One", Judge: true}
	if _, err := s.AddReview(
		ctx,
		list[i].ID,
		list[i].Latest.Number,
		j,
		VerdictApprove,
		"",
	); err != nil {
		t.Fatal(err)
	}

	same("after a review")

	if _, err := s.Import(
		ctx,
		[]Imported{imported(KeyFAQ+":0", "No.", "anger-brobnar", "ganger-chieftain")},
	); err != nil {
		t.Fatal(err)
	}

	same("after a new revision with new cards")

	if _, err := s.db.Exec(
		ctx,
		"UPDATE keyforge_learn.rulings SET status = 'deleted' WHERE import_key = 'sheet:2'",
	); err != nil {
		t.Fatal(err)
	}

	same("after a ruling is removed")

	if _, err := s.db.Exec(
		ctx,
		"DELETE FROM keyforge_learn.rulings WHERE import_key = 'sheet:1'",
	); err != nil {
		t.Fatal(err)
	}

	same("after a delete")
}
