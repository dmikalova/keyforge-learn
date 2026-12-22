package rulings

import (
	"context"
	"errors"
	"testing"
)

func TestDeleteOwn(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	j1 := Reviewer{ID: "j1", Name: "Judge One", Judge: true}
	j2 := Reviewer{ID: "j2", Name: "Judge Two", Judge: true}

	mine, err := s.Create(ctx, Proposed{Kind: KindCommentary, Answer: "Mine."}, j1)
	if err != nil {
		t.Fatal(err)
	}

	reviewed, err := s.Create(ctx, Proposed{Kind: KindCommentary, Answer: "Reviewed."}, j1)
	if err != nil {
		t.Fatal(err)
	}

	// The author's own approval is no interaction of another person.
	if _, err := s.AddReview(ctx, mine, 1, j1, VerdictApprove, ""); err != nil {
		t.Fatal(err)
	}

	if _, err := s.AddReview(ctx, reviewed, 1, j2, VerdictApprove, ""); err != nil {
		t.Fatal(err)
	}

	if err := s.DeleteOwn(ctx, mine, j2); !errors.Is(err, ErrNotYourStep) {
		t.Errorf("another judge deletes it: %v", err)
	}

	if err := s.DeleteOwn(ctx, reviewed, j1); !errors.Is(err, ErrNotYourStep) {
		t.Errorf("a ruling that another judge reviewed: %v", err)
	}

	if err := s.DeleteOwn(ctx, mine, j1); err != nil {
		t.Fatal(err)
	}

	if _, _, err := s.Get(ctx, mine); !errors.Is(err, ErrNotFound) {
		t.Errorf("after the delete: %v", err)
	}

	if _, err := s.Import(ctx, []Imported{imported("mrb-faq:1", "Old.")}); err != nil {
		t.Fatal(err)
	}

	list, err := s.List(ctx, Filter{Text: "Old."})
	if err != nil || len(list) != 1 {
		t.Fatalf("list %+v, %v", list, err)
	}

	if err := s.DeleteOwn(ctx, list[0].ID, j1); !errors.Is(err, ErrNotYourStep) {
		t.Errorf("an imported ruling: %v", err)
	}
}
