package rulings

import (
	"context"
	"errors"
	"testing"
)

func draft(key string) Imported {
	im := imported(key, "A note on "+key)
	im.Kind, im.Authority, im.Status, im.Change = KindCommentary, AuthorityCommunity, StatusDraft, ChangeNew

	return im
}

func TestStepRole(t *testing.T) {
	judge := Reviewer{ID: "j", Judge: true}
	editor := Reviewer{ID: "e", Editor: true}
	both := Reviewer{ID: "b", Judge: true, Editor: true}

	cases := []struct {
		status, author string
		rv             Reviewer
		want           string
	}{
		{StatusDraft, "", judge, RoleJudge},
		{StatusDraft, "", editor, ""},
		{StatusInReview, "", editor, RoleEditor},
		{StatusInReview, "e", editor, ""},
		{StatusInReview, "", judge, ""},
		{StatusInReview, "", both, RoleEditor},
		{StatusPublished, "", both, ""},
	}

	for _, tc := range cases {
		if got := stepRole(tc.status, tc.author, tc.rv); got != tc.want {
			t.Errorf(
				"stepRole(%s, %q, %+v) = %q, want %q",
				tc.status,
				tc.author,
				tc.rv,
				got,
				tc.want,
			)
		}
	}
}

func TestReviewFlow(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	if _, err := s.Import(
		ctx,
		[]Imported{draft("sheet:2"), draft("sheet:3"), imported("aa-faq:0", "Yes.")},
	); err != nil {
		t.Fatal(err)
	}

	j1 := Reviewer{ID: "j1", Name: "Judge One", Judge: true}
	j2 := Reviewer{ID: "j2", Name: "Judge Two", Judge: true}
	ed := Reviewer{ID: "e1", Name: "Editor", Editor: true}

	next := func(rv Reviewer) Queued {
		t.Helper()

		q, err := s.Next(ctx, rv)
		if err != nil {
			t.Fatalf("next for %s: %v", rv.ID, err)
		}

		return q
	}

	if _, err := s.Next(ctx, ed); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an editor got a draft: %v", err)
	}

	if w, err := s.Waiting(ctx); err != nil || len(w) != 2 || w[0].Ruling.ImportKey != "sheet:2" ||
		w[0].Role != RoleJudge || w[1].Ruling.Latest.Answer != "A note on sheet:3" {
		t.Fatalf("waiting %+v, %v", w, err)
	}

	q := next(j1)
	if q.Ruling.ImportKey != "sheet:2" || q.Role != RoleJudge || q.Waiting != 2 ||
		q.Approvals != 0 {
		t.Fatalf("first queue item %+v", q)
	}

	id := q.Ruling.ID

	if _, err := s.AddReview(ctx, id, 2, j1, VerdictApprove, ""); !errors.Is(err, ErrStale) {
		t.Fatalf("a stale revision: %v", err)
	}

	if st, err := s.AddReview(ctx, id, 1, j1, VerdictApprove, ""); err != nil || st != StatusDraft {
		t.Fatalf("first approval: %s, %v", st, err)
	}

	if _, err := s.AddReview(ctx, id, 1, j1, VerdictApprove, ""); !errors.Is(err, ErrNotYourStep) {
		t.Fatalf("a second verdict of one judge: %v", err)
	}

	// The judge who approved sees the other draft. The second judge sees
	// the half-approved draft first.
	if q := next(j1); q.Ruling.ImportKey != "sheet:3" || q.Waiting != 1 {
		t.Fatalf("j1 next %+v", q)
	}

	if q := next(j2); q.Ruling.ID != id || q.Approvals != 1 {
		t.Fatalf("j2 next %+v", q)
	}

	// A skip hides the ruling, and a later approval replaces the skip.
	if _, err := s.AddReview(ctx, id, 1, j2, VerdictSkip, ""); err != nil {
		t.Fatal(err)
	}

	if q := next(j2); q.Ruling.ID == id {
		t.Fatal("a skipped ruling came back")
	}

	if st, err := s.AddReview(
		ctx,
		id,
		1,
		j2,
		VerdictApprove,
		"Good.",
	); err != nil ||
		st != StatusInReview {
		t.Fatalf("second approval: %s, %v", st, err)
	}

	if q := next(ed); q.Ruling.ID != id || q.Role != RoleEditor || q.Waiting != 1 {
		t.Fatalf("editor next %+v", q)
	}

	if st, err := s.AddReview(
		ctx,
		id,
		1,
		ed,
		VerdictApprove,
		"",
	); err != nil ||
		st != StatusPublished {
		t.Fatalf("editor approval: %s, %v", st, err)
	}

	// A "changes" verdict takes the ruling out of every queue.
	other := next(j2).Ruling.ID
	if _, err := s.AddReview(ctx, other, 1, j2, VerdictChanges, "Name the card."); err != nil {
		t.Fatal(err)
	}

	if _, err := s.Next(ctx, j1); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a ruling with changes asked stays in the queue: %v", err)
	}

	// The published ruling and the ruling with changes asked wait for
	// nothing.
	if w, err := s.Waiting(ctx); err != nil || len(w) != 0 {
		t.Fatalf("waiting %+v, %v", w, err)
	}

	revs, err := s.Reviews(ctx, id)
	if err != nil || len(revs) != 3 || revs[0].Role != RoleEditor || revs[1].Note != "Good." ||
		revs[1].ReviewerName != "Judge Two" {
		t.Fatalf("reviews %+v, %v", revs, err)
	}
}

func TestServers(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	t.Cleanup(func() {
		_, _ = s.db.Exec(
			context.Background(),
			"DELETE FROM keyforge_learn.discord_servers WHERE guild_id LIKE 'test-%'",
		)
	})

	on, err := s.ReportServers(
		ctx,
		[]Server{{ID: "test-1", Name: "MKLV"}, {ID: "test-2", Name: "KFJA"}},
	)
	if err != nil || len(on) != 0 {
		t.Fatalf("first report: %v, %v", on, err)
	}

	if err := s.SetAssessments(ctx, "test-1", true, "admin"); err != nil {
		t.Fatal(err)
	}

	if err := s.SetAssessments(ctx, "test-9", true, "admin"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an unknown server: %v", err)
	}

	on, err = s.ReportServers(ctx, []Server{{ID: "test-1", Name: "MKLV private"}})
	if err != nil || len(on) != 1 || on[0] != "test-1" {
		t.Fatalf("second report: %v, %v", on, err)
	}

	list, err := s.Servers(ctx)
	if err != nil || len(list) < 2 {
		t.Fatalf("servers: %v, %v", list, err)
	}

	for _, sv := range list {
		if sv.ID == "test-1" && (sv.Name != "MKLV private" || !sv.Assessments) {
			t.Errorf("test-1 = %+v", sv)
		}
	}
}
