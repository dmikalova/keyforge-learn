package rulings

import (
	"context"
	"testing"
)

// TestTwoJudgesPublish checks that a judge who wrote a ruling and approved
// it publishes it with one more judge approval: no other step follows.
func TestTwoJudgesPublish(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	author := Reviewer{ID: "b1", Name: "Author", Judge: true}
	j2 := Reviewer{ID: "j2", Name: "Judge Two", Judge: true}

	id, err := s.Create(ctx, Proposed{Kind: KindCommentary, Answer: "Bumpsy loses 1."}, author)
	if err != nil {
		t.Fatal(err)
	}

	if st, err := s.AddReview(ctx, id, 1, author, VerdictApprove, ""); err != nil ||
		st != StatusDraft {
		t.Fatalf("first approval: %q, %v", st, err)
	}

	if st, err := s.AddReview(ctx, id, 1, j2, VerdictApprove, ""); err != nil ||
		st != StatusPublished {
		t.Fatalf("second approval: %q, %v", st, err)
	}

	r, _, err := s.Get(ctx, id)
	if err != nil || r.Status != StatusPublished {
		t.Fatalf("after the judges %+v, %v", r, err)
	}

	reviews, err := s.Reviews(ctx, id)
	if err != nil {
		t.Fatal(err)
	}

	if st := StepFor(r, reviews, author); st.Role != "" {
		t.Fatalf("a published ruling waits for %+v", st)
	}
}
