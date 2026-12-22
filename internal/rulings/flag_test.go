package rulings

import (
	"context"
	"errors"
	"testing"
)

func TestFlag(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	if _, err := s.Import(ctx, []Imported{
		imported("community-commentary:1", "Old text."),
		imported("community-commentary:2", "Other text."),
	}); err != nil {
		t.Fatal(err)
	}

	list, err := s.List(ctx, Filter{Text: "text."})
	if err != nil || len(list) != 2 {
		t.Fatalf("list %+v, %v", list, err)
	}

	first, second := list[0].ID, list[1].ID
	j := Reviewer{ID: "j1", Name: "Judge One", Judge: true}

	if err := s.Flag(ctx, first, 1, j, ""); !errors.Is(err, ErrNotValid) {
		t.Errorf("no comment: %v", err)
	}

	if err := s.Flag(ctx, first, 1, Reviewer{ID: "p"}, "Wrong."); !errors.Is(err, ErrNotYourStep) {
		t.Errorf("a player: %v", err)
	}

	if err := s.Flag(ctx, first, 1, j, "Wrong since the new rulebook."); err != nil {
		t.Fatal(err)
	}

	if err := s.Flag(ctx, first, 2, j, "Again."); !errors.Is(err, ErrNotYourStep) {
		t.Errorf("a second flag: %v", err)
	}

	r, revs, err := s.Get(ctx, first)
	if err != nil || r.Status != StatusIdea || r.Latest.Change != ChangeFlag ||
		r.Latest.Answer != "Old text." || len(revs) != 2 ||
		r.Latest.Note != "Wrong since the new rulebook." || r.Latest.AuthorName != "Judge One" {
		t.Fatalf("after the flag %+v, %v", r, err)
	}

	// The published text stays live while the ruling needs a write-up.
	pub, err := s.Published(ctx)
	if err != nil || len(pub) != 2 {
		t.Fatalf("published %d, %v", len(pub), err)
	}

	// A review request waits for a write-up, not for a review.
	if w, err := s.Waiting(ctx); err != nil || len(w) != 0 {
		t.Errorf("waiting %+v, %v", w, err)
	}

	// Another reviewer writes the wording, which makes a draft.
	j2 := Reviewer{ID: "j2", Name: "Judge Two", Judge: true}
	if err := s.Revise(ctx, first, 2, j2, Wording{Answer: "New text."}); err != nil {
		t.Fatal(err)
	}

	if r, _, err := s.Get(ctx, first); err != nil || r.Status != StatusDraft {
		t.Fatalf("after the write-up %+v, %v", r, err)
	}

	// The author or an editor closes a request with no change.
	if err := s.Flag(ctx, second, 1, j, "Check it."); err != nil {
		t.Fatal(err)
	}

	if err := s.Discard(ctx, second, 2, j2); !errors.Is(err, ErrNotYourStep) {
		t.Errorf("another judge closes it: %v", err)
	}

	if err := s.Discard(ctx, second, 2, j); err != nil {
		t.Fatal(err)
	}

	r, revs, err = s.Get(ctx, second)
	if err != nil || r.Status != StatusPublished || r.Latest.Answer != "Other text." ||
		len(revs) != 3 || r.Latest.Change != ChangeMetadata {
		t.Fatalf("after the close %+v, %v", r, err)
	}
}

func TestCreateIdea(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	j := Reviewer{ID: "j1", Name: "Judge One", Judge: true}

	if _, err := s.Create(ctx, Proposed{Kind: KindFAQ}, j); !errors.Is(err, ErrNotValid) {
		t.Errorf("no text: %v", err)
	}

	id, err := s.Create(ctx, Proposed{Kind: KindFAQ, Question: "Does exalt stack?"}, j)
	if err != nil {
		t.Fatal(err)
	}

	r, _, err := s.Get(ctx, id)
	if err != nil || r.Status != StatusIdea || !r.Open() {
		t.Fatalf("created %+v, %v", r, err)
	}

	if err := s.Revise(ctx, id, 1, j, Wording{
		Question: "Does exalt stack?", Answer: "Yes.",
	}); err != nil {
		t.Fatal(err)
	}

	if r, _, err := s.Get(ctx, id); err != nil || r.Status != StatusDraft {
		t.Fatalf("after the write-up %+v, %v", r, err)
	}
}
