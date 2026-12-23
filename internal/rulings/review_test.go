package rulings

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

func draft(key string) Imported {
	im := imported(key, "A note on "+key)
	im.Kind, im.Authority, im.Status, im.Change = KindCommentary, AuthorityCommunity, StatusDraft, ChangeNew

	return im
}

func TestStepRole(t *testing.T) {
	judge := Reviewer{ID: "j", Judge: true}
	other := Reviewer{ID: "e"}

	cases := []struct {
		status string
		rv     Reviewer
		want   string
	}{
		{StatusDraft, judge, RoleJudge},
		{StatusDraft, other, ""},
		{StatusPublished, judge, ""},
	}

	for _, tc := range cases {
		if got := stepRole(tc.status, tc.rv); got != tc.want {
			t.Errorf("stepRole(%s, %+v) = %q, want %q", tc.status, tc.rv, got, tc.want)
		}
	}
}

func TestReviewFlow(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	if _, err := s.Import(
		ctx,
		[]Imported{draft("sheet:2"), draft("sheet:3"), imported("mrb-faq:0", "Yes.")},
	); err != nil {
		t.Fatal(err)
	}

	j1 := Reviewer{ID: "j1", Name: "Judge One", Judge: true}
	j2 := Reviewer{ID: "j2", Name: "Judge Two", Judge: true}
	j3 := Reviewer{ID: "j3", Name: "Judge Three", Judge: true}

	next := func(rv Reviewer) Queued {
		t.Helper()

		q, err := s.Next(ctx, rv)
		if err != nil {
			t.Fatalf("next for %s: %v", rv.ID, err)
		}

		return q
	}

	if _, err := s.Next(ctx, Reviewer{ID: "e1"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a reviewer who is not a judge got a draft: %v", err)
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

	if st, err := s.AddReview(ctx, id, 1, j1, VerdictApprove, ""); err != nil || st != StatusDraft {
		t.Fatalf("the same verdict again: %s, %v", st, err)
	}

	if _, err := s.AddReview(ctx, id, 1, j1, VerdictChanges, ""); !errors.Is(err, ErrNotYourStep) {
		t.Fatalf("a second verdict of one judge: %v", err)
	}

	if q := next(j2); q.Approvals != 1 {
		t.Fatalf("the same verdict counted twice: %+v", q)
	}

	// The judge who approved sees the other draft. The second judge sees
	// the half-approved draft first.
	if q := next(j1); q.Ruling.ImportKey != "sheet:3" || q.Waiting != 1 {
		t.Fatalf("j1 next %+v", q)
	}

	if q := next(j2); q.Ruling.ID != id || q.Approvals != 1 {
		t.Fatalf("j2 next %+v", q)
	}

	// A skip moves the ruling to the back of the queue of the reviewer, the
	// oldest skip first. A later approval replaces the skip.
	if _, err := s.AddReview(ctx, id, 1, j2, VerdictSkip, ""); err != nil {
		t.Fatal(err)
	}

	later := next(j2)
	if later.Ruling.ID == id || later.Waiting != 2 {
		t.Fatalf("j2 after a skip %+v", later)
	}

	if q := next(j1); q.Ruling.ImportKey != "sheet:3" {
		t.Fatalf("the skip of j2 changed the queue of j1: %+v", q)
	}

	if _, err := s.AddReview(ctx, later.Ruling.ID, 1, j2, VerdictSkip, ""); err != nil {
		t.Fatal(err)
	}

	if q := next(j2); q.Ruling.ID != id {
		t.Fatalf("j2 after two skips %+v", q)
	}

	if st, err := s.AddReview(
		ctx,
		id,
		1,
		j2,
		VerdictApprove,
		"Good.",
	); err != nil ||
		st != StatusPublished {
		t.Fatalf("the second approval does not publish: %s, %v", st, err)
	}

	if pub, err := s.Published(ctx); err != nil || !slices.ContainsFunc(pub, func(r Ruling) bool {
		return r.ID == id
	}) {
		t.Fatalf("the published list has no ruling with 2 judge approvals: %v", err)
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

	// A dismissal of the changes puts the ruling back in the queues. The
	// judge who asked for changes has given a verdict already.
	if err := s.DismissChanges(ctx, other, 2, j3); !errors.Is(err, ErrStale) {
		t.Fatalf("a dismissal of an old revision: %v", err)
	}

	if err := s.DismissChanges(ctx, other, 1, Reviewer{ID: "x"}); !errors.Is(err, ErrNotYourStep) {
		t.Fatalf("a dismissal without a role: %v", err)
	}

	if err := s.DismissChanges(ctx, other, 1, j3); err != nil {
		t.Fatal(err)
	}

	if err := s.DismissChanges(ctx, other, 1, j3); !errors.Is(err, ErrNotYourStep) {
		t.Fatalf("a second dismissal: %v", err)
	}

	if q := next(j1); q.Ruling.ID != other {
		t.Fatalf("j1 after the dismissal %+v", q)
	}

	if _, err := s.Next(ctx, j2); !errors.Is(err, ErrNotFound) {
		t.Fatalf("the judge who asked for changes got the ruling again: %v", err)
	}

	dis, err := s.Reviews(ctx, other)
	if err != nil || len(dis) != 1 || dis[0].DismissedName != "Judge Three" ||
		dis[0].DismissedAt == nil {
		t.Fatalf("dismissed reviews %+v, %v", dis, err)
	}

	revs, err := s.Reviews(ctx, id)
	if err != nil || len(revs) != 2 || revs[0].Note != "Good." ||
		revs[0].ReviewerName != "Judge Two" {
		t.Fatalf("reviews %+v, %v", revs, err)
	}
}

func TestStepFor(t *testing.T) {
	r := Ruling{Status: StatusDraft, Latest: Revision{Number: 2}}
	judge := Reviewer{ID: "j", Judge: true}

	cases := []struct {
		name    string
		reviews []Review
		want    Step
	}{
		{"no reviews", nil, Step{Role: RoleJudge}},
		{"old approvals do not count", []Review{
			{Revision: 1, ReviewerID: "j", Role: RoleJudge, Verdict: VerdictApprove},
		}, Step{Role: RoleJudge}},
		{"another approval", []Review{
			{Revision: 2, ReviewerID: "x", Role: RoleJudge, Verdict: VerdictApprove},
		}, Step{Role: RoleJudge, Approvals: 1}},
		{"own skip", []Review{
			{Revision: 2, ReviewerID: "j", Role: RoleJudge, Verdict: VerdictSkip},
		}, Step{Role: RoleJudge}},
		{"own approval", []Review{
			{Revision: 2, ReviewerID: "j", Role: RoleJudge, Verdict: VerdictApprove},
		}, Step{Approvals: 1, Done: true, Mine: VerdictApprove}},
		{"changes asked", []Review{
			{Revision: 2, ReviewerID: "x", Role: RoleJudge, Verdict: VerdictChanges},
		}, Step{Changes: true}},
		{"changes dismissed", []Review{
			{Revision: 2, ReviewerID: "x", Role: RoleJudge, Verdict: VerdictChanges,
				DismissedAt: &time.Time{}},
		}, Step{Role: RoleJudge}},
	}

	for _, tc := range cases {
		if got := StepFor(r, tc.reviews, judge); got != tc.want {
			t.Errorf("%s: got %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

func TestRevise(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	im := draft("sheet:4")
	im.Origin = Origin{Title: "Bad Penny Press: Issue #4", URL: "https://x/4", Text: "Q: A?"}

	if _, err := s.Import(ctx, []Imported{im}); err != nil {
		t.Fatal(err)
	}

	list, err := s.List(ctx, Filter{Text: "A note on sheet:4"})
	if err != nil || len(list) != 1 || list[0].Origin != im.Origin {
		t.Fatalf("list %+v, %v", list, err)
	}

	id := list[0].ID
	j1 := Reviewer{ID: "j1", Name: "Judge One", Judge: true}
	j2 := Reviewer{ID: "j2", Name: "Judge Two", Judge: true}

	if _, err := s.AddReview(ctx, id, 1, j1, VerdictApprove, ""); err != nil {
		t.Fatal(err)
	}

	if err := s.Revise(
		ctx,
		id,
		1,
		j2,
		Wording{Question: "Q sheet:4", Answer: "A note on sheet:4", Note: ""},
	); !errors.Is(
		err,
		ErrNoChange,
	) {
		t.Fatalf("an edit without a change: %v", err)
	}

	if err := s.Revise(
		ctx,
		id,
		1,
		j2,
		Wording{Question: "Q sheet:4", Answer: "A better note.", Note: "Clearer."},
	); err != nil {
		t.Fatal(err)
	}

	if err := s.Revise(
		ctx,
		id,
		1,
		j2,
		Wording{Question: "Q sheet:4", Answer: "Old base.", Note: ""},
	); !errors.Is(
		err,
		ErrStale,
	) {
		t.Fatalf("an edit of an old revision: %v", err)
	}

	r, revs, err := s.Get(ctx, id)
	if err != nil || len(revs) != 2 || r.Status != StatusDraft || r.First != ChangeNew ||
		r.Proposal() != "new" || r.Base != 1 || r.BaseAnswer != "A note on sheet:4" ||
		r.Latest.Answer != "A better note." || r.Latest.Change != ChangeWording ||
		r.Latest.AuthorID != "j2" || r.Latest.Note != "Clearer." {
		t.Fatalf("after the edit %+v, %d revisions, %v", r, len(revs), err)
	}

	// The approval of revision 1 does not count for revision 2.
	reviews, err := s.Reviews(ctx, id)
	if err != nil {
		t.Fatal(err)
	}

	if st := StepFor(r, reviews, j1); st.Role != RoleJudge || st.Approvals != 0 {
		t.Fatalf("step of j1 after the edit %+v", st)
	}

	// A new import keeps the edit, and a new origin adds no revision.
	im.Origin.Text = "Q: B?"
	if st, err := s.Import(ctx, []Imported{im}); err != nil || st.Same != 1 {
		t.Fatalf("import after the edit %+v, %v", st, err)
	}

	cards := &Cards{IDs: []string{"troll", "anger"}, Pages: "•Troll•Anger•"}
	if err := s.Revise(
		ctx,
		id,
		2,
		j2,
		Wording{Question: "Q sheet:4", Answer: "A better note.", Cards: cards},
	); err != nil {
		t.Fatal(err)
	}

	// A second edit of j2 that nobody reviewed replaces the first one, and
	// keeps its Why when the new one has none.
	if r, revs, _ := s.Get(ctx, id); !slices.Equal(r.Latest.Cards, []string{"anger", "troll"}) ||
		r.Latest.AAPages != "•Troll•Anger•" || r.Latest.Number != 2 || len(revs) != 2 ||
		r.Latest.Note != "Clearer." || r.Latest.AuthorID != "j2" {
		t.Errorf("revise the cards: %+v, %d revisions", r.Latest, len(revs))
	}

	testReviseAfterReview(t, s, id, j1, j2)
}

// testReviseAfterReview checks that an edit after a review, or of another
// reviewer, adds a revision, and that a skip does not count as a review.
func testReviseAfterReview(t *testing.T, s *Store, id string, j1, j2 Reviewer) {
	t.Helper()

	ctx := context.Background()

	if _, err := s.AddReview(ctx, id, 2, j1, VerdictSkip, ""); err != nil {
		t.Fatal(err)
	}

	if err := s.Revise(ctx, id, 2, j2,
		Wording{Question: "Q sheet:4", Answer: "A best note.", Note: "One word."}); err != nil {
		t.Fatal(err)
	}

	if r, _, _ := s.Get(ctx, id); r.Latest.Number != 2 || r.Latest.Note != "One word." {
		t.Errorf("an edit after a skip: %+v", r.Latest)
	}

	if err := s.Revise(ctx, id, 2, j1,
		Wording{Question: "Q sheet:4", Answer: "The note of j1.", Note: "Mine."}); err != nil {
		t.Fatal(err)
	}

	if r, _, _ := s.Get(ctx, id); r.Latest.Number != 3 || r.Latest.AuthorID != "j1" {
		t.Errorf("an edit of another reviewer: %+v", r.Latest)
	}

	if _, err := s.AddReview(ctx, id, 3, j2, VerdictApprove, ""); err != nil {
		t.Fatal(err)
	}

	if err := s.Revise(
		ctx,
		id,
		3,
		j1,
		Wording{
			Question: "Q sheet:4",
			Answer:   "The note of j1, again.",
			Note:     "Again.",
		},
	); err != nil {
		t.Fatal(err)
	}

	if r, _, _ := s.Get(ctx, id); r.Latest.Number != 4 {
		t.Errorf("an edit after an approval: %+v", r.Latest)
	}
}

func TestReviseImported(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	if _, err := s.Import(ctx, []Imported{draft("sheet:9")}); err != nil {
		t.Fatal(err)
	}

	if _, err := s.Import(
		ctx,
		[]Imported{imported("community-commentary:1", "Old text.")},
	); err != nil {
		t.Fatal(err)
	}

	list, err := s.List(ctx, Filter{Text: "Old text."})
	if err != nil || len(list) != 1 || list[0].Proposal() != "edit" || list[0].Base != 0 {
		t.Fatalf("list %+v, %v", list, err)
	}

	id := list[0].ID
	ed := Reviewer{ID: "e1", Name: "Editor", Judge: true}

	if err := s.Revise(
		ctx,
		id,
		1,
		ed,
		Wording{Question: "Q aa-commentary:1", Answer: "New text.", Note: ""},
	); err != nil {
		t.Fatal(err)
	}

	// The second edit of the author replaces the first: nobody reviewed it.
	if err := s.Revise(
		ctx,
		id,
		2,
		ed,
		Wording{Question: "Q aa-commentary:1", Answer: "Newer text.", Note: ""},
	); err != nil {
		t.Fatal(err)
	}

	// The base of an edit is the text on Archon Arcana: the import.
	r, _, err := s.Get(ctx, id)
	if err != nil || r.Status != StatusDraft || r.Proposal() != "edit" || r.Base != 1 ||
		r.BaseAnswer != "Old text." || r.Latest.Answer != "Newer text." {
		t.Fatalf("after the edits %+v, %v", r, err)
	}

	// The edit comes before the older new proposal.
	q, err := s.Next(ctx, Reviewer{ID: "j1", Judge: true})
	if err != nil || q.Ruling.ID != id || q.Waiting != 2 {
		t.Fatalf("next %+v, %v", q, err)
	}

	if w, err := s.Waiting(ctx); err != nil || len(w) != 2 || w[0].Ruling.ID != id {
		t.Fatalf("waiting %+v, %v", w, err)
	}

	// Only the author of the edit discards it.
	if err := s.Discard(
		ctx,
		id,
		2,
		Reviewer{ID: "j9", Judge: true},
	); !errors.Is(
		err,
		ErrNotYourStep,
	) {
		t.Errorf("a judge who did not write the edit: %v", err)
	}

	if err := s.Discard(ctx, id, 2, ed); err != nil {
		t.Fatal(err)
	}

	r, revs, err := s.Get(ctx, id)
	if err != nil || r.Status != StatusPublished || r.Latest.Answer != "Old text." ||
		len(revs) != 3 || r.Latest.Number != 3 {
		t.Fatalf("after the discard %+v, %d revisions, %v", r, len(revs), err)
	}

	if err := s.Discard(ctx, id, 3, ed); !errors.Is(err, ErrNotValid) {
		t.Errorf("a second discard: %v", err)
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

	xmin := func() string {
		var x string
		if err := s.db.QueryRow(ctx, `SELECT xmin::text FROM keyforge_learn.discord_servers
			WHERE guild_id = 'test-1'`).Scan(&x); err != nil {
			t.Fatal(err)
		}

		return x
	}

	before := xmin()

	if _, err := s.ReportServers(ctx, []Server{{ID: "test-1", Name: "MKLV private"}}); err != nil {
		t.Fatal(err)
	}

	if after := xmin(); after != before {
		t.Errorf("a report without a change wrote the row: xmin %s, then %s", before, after)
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

func TestRetract(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	if _, err := s.Import(ctx, []Imported{draft("sheet:5")}); err != nil {
		t.Fatal(err)
	}

	j1 := Reviewer{ID: "j1", Name: "Judge One", Judge: true}
	j2 := Reviewer{ID: "j2", Name: "Judge Two", Judge: true}

	q, err := s.Next(ctx, j1)
	if err != nil {
		t.Fatal(err)
	}

	id := q.Ruling.ID

	if _, err := s.AddReview(ctx, id, 1, j1, VerdictApprove, ""); err != nil {
		t.Fatal(err)
	}

	if _, err := s.Retract(ctx, id, 1, j1, VerdictChanges, ""); !errors.Is(err, ErrNotYourStep) {
		t.Fatalf("retract of a verdict that j1 did not give: %v", err)
	}

	if _, err := s.Retract(ctx, id, 2, j1, "", ""); !errors.Is(err, ErrStale) {
		t.Fatalf("retract on a stale revision: %v", err)
	}

	if st, err := s.Retract(ctx, id, 1, j1, VerdictApprove, RoleJudge); err != nil ||
		st != StatusDraft {
		t.Fatalf("retract of the approval: %s, %v", st, err)
	}

	if _, err := s.Retract(ctx, id, 1, j1, "", ""); !errors.Is(err, ErrNotYourStep) {
		t.Fatalf("a second retract: %v", err)
	}

	if st, err := s.AddReview(ctx, id, 1, j1, VerdictApprove, ""); err != nil ||
		st != StatusDraft {
		t.Fatalf("approval after the retract: %s, %v", st, err)
	}

	if st, err := s.AddReview(ctx, id, 1, j2, VerdictApprove, ""); err != nil ||
		st != StatusPublished {
		t.Fatalf("the second approval: %s, %v", st, err)
	}

	if _, err := s.Retract(ctx, id, 1, j2, "", ""); !errors.Is(err, ErrNotYourStep) {
		t.Fatalf("retract on a published ruling: %v", err)
	}
}

func TestProgressOf(t *testing.T) {
	r := Ruling{Latest: Revision{Number: 2}}
	got := ProgressOf(r, []Review{
		{Revision: 2, ReviewerName: "A", Role: RoleJudge, Verdict: VerdictApprove},
		{Revision: 1, ReviewerName: "Old", Role: RoleJudge, Verdict: VerdictApprove},
		{Revision: 2, ReviewerName: "B", Role: RoleJudge, Verdict: VerdictChanges},
		{Revision: 2, ReviewerName: "C", Role: RoleJudge, Verdict: VerdictChanges,
			DismissedAt: &time.Time{}},
		{Revision: 2, ReviewerName: "D", Role: RoleJudge, Verdict: VerdictSkip},
		{Revision: 2, ReviewerName: "E", Role: RoleEditor, Verdict: VerdictApprove},
	})

	if len(got.Approvers) != 1 || got.Approvers[0] != "A" || len(got.Asks) != 1 ||
		got.Asks[0] != (Ask{Name: "B"}) || got.Publisher != "E" {
		t.Fatalf("progress %+v", got)
	}
}

func TestCreate(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	j := Reviewer{ID: "j1", Name: "Judge One", Judge: true}

	if _, err := s.Create(
		ctx,
		Proposed{Kind: "nope", Answer: "A"},
		j,
	); !errors.Is(
		err,
		ErrNotValid,
	) {
		t.Fatalf("an unknown kind: %v", err)
	}

	pid, err := s.Create(
		ctx,
		Proposed{Kind: KindFAQ, Answer: "A"},
		Reviewer{ID: "p", Name: "Proposer"},
	)
	if err != nil {
		t.Fatalf("a proposer who is not a judge: %v", err)
	}

	if pr, _, err := s.Get(ctx, pid); err != nil || pr.Status != StatusDraft {
		t.Fatalf("the proposer's ruling: %+v %v", pr, err)
	}

	id, err := s.Create(ctx, Proposed{
		Kind: KindCommentary, Question: "Does Bumpsy lose?", Answer: "Bumpsy loses 1.",
		Note:  "From a game.",
		Cards: []string{"b", "a"},
	}, j)
	if err != nil {
		t.Fatal(err)
	}

	r, revs, err := s.Get(ctx, id)
	if err != nil || r.Status != StatusDraft || r.Authority != AuthorityCommunity ||
		r.Proposal() != "new" || len(revs) != 1 || revs[0].Question != "Does Bumpsy lose?" ||
		revs[0].AuthorName != "Judge One" || revs[0].Note != "From a game." ||
		len(r.Latest.Cards) != 2 || r.Latest.Cards[0] != "a" ||
		len(r.Editors) != 1 || r.Editors[0] != "Judge One" {
		t.Fatalf("created %+v %+v, %v", r, revs, err)
	}

	if r.Latest.AAType != "Commentary" || revs[0].AAType != "Commentary" {
		t.Errorf("AA type %q, revision %q", r.Latest.AAType, revs[0].AAType)
	}

	if err := s.Revise(
		ctx,
		id,
		1,
		Reviewer{ID: "j2", Name: "Judge Two", Judge: true},
		Wording{Question: "", Answer: "Bumpsy loses 1 Æmber.", Note: ""},
	); err != nil {
		t.Fatal(err)
	}

	if _, err := s.AddReview(ctx, id, 2, j, VerdictChanges, "Say which player."); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		reviews string
		want    int
	}{{ReviewsNoted, 1}, {ReviewsChanges, 1}, {"", 1}} {
		list, err := s.List(ctx, Filter{Reviews: tc.reviews, Text: "Bumpsy loses"})
		if err != nil || len(list) != tc.want {
			t.Fatalf("filter %q: %d, %v", tc.reviews, len(list), err)
		}

		if tc.reviews == "" && (len(list[0].Editors) != 2) {
			t.Fatalf("editors %v", list[0].Editors)
		}
	}

	if err := s.DismissChanges(ctx, id, 2, j); err != nil {
		t.Fatal(err)
	}

	if list, err := s.List(ctx, Filter{Reviews: ReviewsChanges}); err != nil || len(list) != 0 {
		t.Fatalf("dismissed changes still match: %d, %v", len(list), err)
	}
}

func TestProposeEnd(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	im := imported("ffg-ruling:0", "Yes.")
	im.Kind, im.Authority, im.Revision.AAType = KindRuling, AuthorityFFG, "FFGRuling"

	if _, err := s.Import(
		ctx,
		[]Imported{
			im,
			imported("mrb-faq:1", "No."),
			draft("sheet:2"),
			imported("mrb-faq:3", "Nope."),
		},
	); err != nil {
		t.Fatal(err)
	}

	byKey := func() map[string]Ruling {
		t.Helper()

		list, err := s.List(ctx, Filter{Removed: true})
		if err != nil {
			t.Fatal(err)
		}

		out := map[string]Ruling{}
		for i := range list {
			r := &list[i]

			out[r.ImportKey] = *r
		}

		return out
	}

	j1 := Reviewer{ID: "j1", Name: "Judge One", Judge: true}
	j2 := Reviewer{ID: "j2", Name: "Judge Two", Judge: true}

	publish := func(id string, rev int) string {
		t.Helper()

		var status string

		for _, rv := range []Reviewer{j1, j2} {
			st, err := s.AddReview(ctx, id, rev, rv, VerdictApprove, "")
			if err != nil {
				t.Fatalf("approve %s as %s: %v", id, rv.ID, err)
			}

			status = st
		}

		return status
	}

	rs := byKey()
	faq, other, sheet := rs["ffg-ruling:0"], rs["mrb-faq:1"], rs["sheet:2"]

	if err := s.ProposeEnd(
		ctx,
		faq.ID,
		1,
		j1,
		Ending{Change: ChangeWithdraw, Note: "Old."},
	); err != nil {
		t.Fatal(err)
	}

	if st := publish(faq.ID, 2); st != StatusWithdrawn {
		t.Errorf("withdraw: status = %s", st)
	}

	if r := byKey()["ffg-ruling:0"]; r.Latest.AAType != "ArchivedRuling" ||
		r.Latest.Change != ChangeWithdraw {
		t.Errorf("withdrawn revision = %+v", r.Latest)
	}

	if err := s.ProposeEnd(
		ctx,
		faq.ID,
		2,
		j1,
		Ending{Change: ChangeWithdraw},
	); !errors.Is(
		err,
		ErrNotYourStep,
	) {
		t.Errorf("withdraw twice: %v", err)
	}

	// Archon Arcana archives no rulebook FAQ, so a FAQ cannot be withdrawn.
	if err := s.ProposeEnd(
		ctx,
		other.ID,
		1,
		j1,
		Ending{Change: ChangeWithdraw},
	); !errors.Is(
		err,
		ErrNotValid,
	) {
		t.Errorf("withdraw a FAQ: %v", err)
	}

	if err := s.ProposeEnd(ctx, faq.ID, 2, j1, Ending{Change: ChangeDelete}); err != nil {
		t.Fatal(err)
	}

	if st := publish(faq.ID, 3); st != StatusDeleted {
		t.Errorf("delete: status = %s", st)
	}

	if list, _ := s.List(ctx, Filter{}); len(list) != 3 {
		t.Errorf("a list shows a deleted ruling: %d rulings", len(list))
	}

	for _, orig := range []string{sheet.ID, faq.ID, "nope"} {
		err := s.ProposeEnd(ctx, sheet.ID, 1, j1, Ending{Change: ChangeDuplicate, Original: orig})
		if !errors.Is(err, ErrBadOriginal) {
			t.Errorf("duplicate of %s: %v", orig, err)
		}
	}

	if err := s.ProposeEnd(
		ctx,
		sheet.ID,
		1,
		j1,
		Ending{Change: ChangeDuplicate, Original: other.ID},
	); err != nil {
		t.Fatal(err)
	}

	// An open proposal closes at once: nothing of it was published.
	if st := byKey()["sheet:2"].Status; st != StatusDuplicate {
		t.Errorf("duplicate of a proposal: status = %s", st)
	}

	dups, err := s.Duplicates(ctx, other.ID)
	if err != nil || len(dups) != 1 || dups[0].ID != sheet.ID ||
		dups[0].Latest.DuplicateOf != other.ID {
		t.Errorf("duplicates = %+v, %v", dups, err)
	}

	if err := s.Revise(
		ctx,
		sheet.ID,
		2,
		j1,
		Wording{Question: "Q", Answer: "A", Note: ""},
	); !errors.Is(
		err,
		ErrNotYourStep,
	) {
		t.Errorf("revise a duplicate: %v", err)
	}

	// A published duplicate waits for its review, and its text goes to the
	// original as an edit.
	third := byKey()["mrb-faq:3"]
	if err := s.ProposeEnd(ctx, third.ID, 1, j1, Ending{
		Change: ChangeDuplicate, Original: other.ID, Edit: true,
		Cards: &Cards{IDs: []string{"bumpsy", "anger"}, Pages: "•Anger•Bumpsy•"},
	}); err != nil {
		t.Fatal(err)
	}

	rs = byKey()
	if r := rs["mrb-faq:3"]; r.Status != StatusDraft || r.Latest.Change != ChangeDuplicate {
		t.Errorf("published duplicate = %s %s", r.Status, r.Latest.Change)
	}

	if r := rs["mrb-faq:1"]; r.Status != StatusDraft || r.Latest.Answer != "Nope." ||
		r.Latest.Change != ChangeWording || r.Latest.AuthorID != j1.ID ||
		!slices.Equal(
			r.Latest.Cards,
			[]string{"anger", "bumpsy"},
		) || r.Latest.AAPages != "•Anger•Bumpsy•" {
		t.Errorf("original after the merge = %s %+v", r.Status, r.Latest)
	}

	if st := publish(third.ID, 2); st != StatusDuplicate {
		t.Errorf("duplicate: status = %s", st)
	}

	if id, err := s.IDByKey(ctx, "mrb-faq:3"); err != nil || id != third.ID {
		t.Errorf("IDByKey = %s, %v", id, err)
	}

	if _, err := s.IDByKey(ctx, "mrb-faq:99"); !errors.Is(err, ErrNotFound) {
		t.Errorf("IDByKey of a missing key: %v", err)
	}
}

func TestListByMyReview(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	j1 := Reviewer{ID: "j1", Name: "Judge One", Judge: true}

	id, err := s.Create(ctx, Proposed{Kind: KindFAQ, Question: "Q?", Answer: "Mine to test."}, j1)
	if err != nil {
		t.Fatal(err)
	}

	j2 := Reviewer{ID: "j2", Name: "Judge Two", Judge: true}
	if _, err := s.AddReview(ctx, id, 1, j2, VerdictApprove, ""); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		reviews, me string
		want        int
	}{
		{ReviewsByMe, "j2", 1},
		{ReviewsByMe, "j1", 0},
		{ReviewsNotByMe, "j2", 0},
		{ReviewsNotByMe, "j3", 1},
		{ReviewsNoApproval, "", 0},
		{ReviewsOneApproval, "", 1},
		{ReviewsTwoApprovals, "", 0},
	} {
		list, err := s.List(ctx, Filter{Text: "Mine to test.", Reviews: tc.reviews, Me: tc.me})
		if err != nil || len(list) != tc.want {
			t.Errorf("%s %s: %d rulings, %v", tc.reviews, tc.me, len(list), err)
		}
	}

	list, err := s.List(ctx, Filter{Text: "Mine to test."})
	if err != nil || len(list) != 1 || len(list[0].Approvers) != 1 ||
		list[0].Approvers[0] != "Judge Two" {
		t.Fatalf("approvers %+v, %v", list, err)
	}
}

func TestDiscardEnding(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	if _, err := s.Import(ctx, []Imported{
		imported("mrb-faq:1", "No."), imported("mrb-faq:2", "Yes."),
	}); err != nil {
		t.Fatal(err)
	}

	list, err := s.List(ctx, Filter{})
	if err != nil {
		t.Fatal(err)
	}

	ids := map[string]string{}
	for i := range list {
		ids[list[i].ImportKey] = list[i].ID
	}

	j1 := Reviewer{ID: "j1", Name: "Judge One", Judge: true}
	j2 := Reviewer{ID: "j2", Name: "Judge Two", Judge: true}

	if err := s.ProposeEnd(ctx, ids["mrb-faq:1"], 1, j1, Ending{
		Change: ChangeDuplicate, Original: ids["mrb-faq:2"],
	}); err != nil {
		t.Fatal(err)
	}

	if err := s.Discard(ctx, ids["mrb-faq:1"], 2, j2); !errors.Is(err, ErrNotYourStep) {
		t.Errorf("discard of another judge: %v", err)
	}

	if err := s.Discard(ctx, ids["mrb-faq:1"], 2, j1); err != nil {
		t.Fatal(err)
	}

	ru, _, err := s.Get(ctx, ids["mrb-faq:1"])
	if err != nil {
		t.Fatal(err)
	}

	if ru.Status != StatusPublished || ru.Latest.Number != 3 ||
		ru.Latest.Change != ChangeMetadata || ru.Latest.Answer != "No." ||
		ru.Latest.DuplicateOf != "" {
		t.Errorf("after the discard: status %s, revision %+v", ru.Status, ru.Latest)
	}
}

func TestEditNote(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	if _, err := s.Import(ctx, []Imported{draft("sheet:6")}); err != nil {
		t.Fatal(err)
	}

	j1 := Reviewer{ID: "j1", Name: "Judge One", Judge: true}
	j2 := Reviewer{ID: "j2", Name: "Judge Two", Judge: true}

	q, err := s.Next(ctx, j1)
	if err != nil {
		t.Fatal(err)
	}

	id := q.Ruling.ID

	if _, err := s.AddReview(ctx, id, 1, j1, VerdictChanges, "Say when."); err != nil {
		t.Fatal(err)
	}

	if err := s.EditNote(ctx, id, 1, j1, "Say when it happens."); err != nil {
		t.Fatalf("edit of the own comment: %v", err)
	}

	if err := s.EditNote(ctx, id, 1, j2, "Not mine."); !errors.Is(err, ErrNotFound) {
		t.Fatalf("edit of the comment of another judge: %v", err)
	}

	if err := s.EditNote(ctx, id, 2, j1, "No revision."); !errors.Is(err, ErrNotFound) {
		t.Fatalf("edit on a revision without a verdict: %v", err)
	}

	reviews, err := s.Reviews(ctx, id)
	if err != nil {
		t.Fatal(err)
	}

	if len(reviews) != 1 || reviews[0].Note != "Say when it happens." ||
		reviews[0].Verdict != VerdictChanges {
		t.Errorf("reviews %+v", reviews)
	}
}
