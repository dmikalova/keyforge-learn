package rulings

import (
	"context"
	"testing"
)

// TestTwoPeoplePublish checks that an editor who wrote a ruling and approved
// it as a judge publishes it after one more judge approval.
func TestTwoPeoplePublish(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	both := Reviewer{ID: "b1", Name: "Both", Judge: true, Editor: true}
	j2 := Reviewer{ID: "j2", Name: "Judge Two", Judge: true}

	id, err := s.Create(ctx, Proposed{Kind: KindCommentary, Answer: "Bumpsy loses 1."}, both)
	if err != nil {
		t.Fatal(err)
	}

	for _, rv := range []Reviewer{both, j2} {
		if _, err := s.AddReview(ctx, id, 1, rv, VerdictApprove, ""); err != nil {
			t.Fatal(err)
		}
	}

	r, revs, err := s.Get(ctx, id)
	if err != nil || r.Status != StatusInReview {
		t.Fatalf("after the judges %+v, %v", r, err)
	}

	reviews, err := s.Reviews(ctx, id)
	if err != nil {
		t.Fatal(err)
	}

	if st := StepFor(r, reviews, both); st.Role != RoleEditor || st.Done {
		t.Fatalf("step of the editor who judged %+v (%d revisions)", st, len(revs))
	}

	status, err := s.AddReview(ctx, id, 1, both, VerdictApprove, "")
	if err != nil || status != StatusPublished {
		t.Fatalf("publish: %q, %v", status, err)
	}
}
