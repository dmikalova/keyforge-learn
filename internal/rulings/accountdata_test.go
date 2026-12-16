package rulings

import (
	"context"
	"strings"
	"testing"
)

func TestExportAndDeleteUser(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	j1 := Reviewer{ID: "j1", Name: "Judge One", Judge: true}
	j2 := Reviewer{ID: "j2", Name: "Judge Two", Judge: true}

	id, err := s.Create(ctx, Proposed{Kind: KindCommentary, Answer: "Mine."}, j1)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := s.AddReview(ctx, id, 1, j2, VerdictApprove, "Fine."); err != nil {
		t.Fatal(err)
	}

	if _, err := s.AddReview(ctx, id, 1, j1, VerdictApprove, ""); err != nil {
		t.Fatal(err)
	}

	if err := s.SetDiscordFollow(ctx, "j1", true); err != nil {
		t.Fatal(err)
	}

	d, err := s.ExportUser(ctx, "j1")
	if err != nil {
		t.Fatal(err)
	}

	if len(d.Revisions) != 1 || d.Revisions[0].Answer != "Mine." || len(d.Reviews) != 1 ||
		!d.DiscordFollow {
		t.Fatalf("export %+v", d)
	}

	if err := s.DeleteUser(ctx, "j1"); err != nil {
		t.Fatal(err)
	}

	d, err = s.ExportUser(ctx, "j1")
	if err != nil {
		t.Fatal(err)
	}

	if len(d.Revisions) != 0 || len(d.Reviews) != 0 || d.DiscordFollow {
		t.Errorf("export after the delete %+v", d)
	}

	_, revs, err := s.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}

	if revs[0].AuthorName != DeletedName {
		t.Errorf("author name %q", revs[0].AuthorName)
	}

	reviews, err := s.Reviews(ctx, id)
	if err != nil {
		t.Fatal(err)
	}

	approvals := map[string]bool{}

	for _, r := range reviews {
		approvals[r.ReviewerID] = true

		if r.ReviewerID == "j1" || r.ReviewerName == "Judge One" {
			t.Errorf("review keeps the person: %+v", r)
		}
	}

	if len(approvals) != 2 {
		t.Errorf("approvals %v, want 2 people", approvals)
	}

	for id := range approvals {
		if id != "j2" && !strings.HasPrefix(id, "deleted-") {
			t.Errorf("reviewer ID %q", id)
		}
	}
}
