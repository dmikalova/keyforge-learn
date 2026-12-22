package rulings

import (
	"context"
	"errors"
	"testing"
)

func TestOverwrite(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	me := Reviewer{ID: "me", Name: "Me", Judge: true, Editor: true}

	_, err := s.Import(
		ctx,
		[]Imported{draft("sheet:2"), draft("sheet:3"), imported("mrb-faq:0", "Yes.")},
	)
	if err != nil {
		t.Fatal(err)
	}

	id, err := s.IDByKey(ctx, "sheet:2")
	if err != nil {
		t.Fatal(err)
	}

	src := "[https://example.com/1 Issue 1]"
	o := Overwrite{
		Ruling: id, Base: 1, Question: "Can I?", Answer: "Yes.",
		Source: &src, Note: "The source, word for word.",
	}

	stale := Overwrite{Ruling: id, Base: 2, Answer: "x", Note: "x"}
	if _, err := s.Overwrite(ctx, stale, me); !errors.Is(err, ErrStale) {
		t.Fatalf("stale base err = %v", err)
	}

	if wrote, err := s.Overwrite(ctx, o, me); err != nil || !wrote {
		t.Fatalf("overwrite = %v, %v", wrote, err)
	}

	// The sheet row only seeds the draft: a new import keeps the overwrite.
	if st, err := s.Import(ctx, []Imported{draft("sheet:2")}); err != nil || st.Changed != 0 {
		t.Fatalf("second import = %+v, %v", st, err)
	}

	r, _, err := s.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}

	if r.Latest.Number != 2 || r.Latest.Question != "Can I?" || r.Latest.AASource != src ||
		r.Latest.AuthorID != "me" || r.Status != StatusDraft {
		t.Fatalf("latest = %+v", r.Latest)
	}

	// The draft has an edit of a person now: a second bulk edit needs Edited,
	// and adds a revision after the own edit without Replace.
	o = Overwrite{Ruling: id, Base: 2, Question: "Can I now?", Answer: "Yes.", Note: "Bulk."}
	if _, err := s.Overwrite(ctx, o, me); !errors.Is(err, ErrTouched) {
		t.Fatalf("edited draft err = %v", err)
	}

	o.Edited = true
	if wrote, err := s.Overwrite(ctx, o, me); err != nil || !wrote {
		t.Fatalf("edited overwrite = %v, %v", wrote, err)
	}

	if r, _, err = s.Get(ctx, id); err != nil || r.Latest.Number != 3 {
		t.Fatalf("new revision = %+v, %v", r.Latest, err)
	}

	// Replace takes the place of the own unreviewed edit.
	o = Overwrite{
		Ruling:   id,
		Base:     3,
		Question: "Q",
		Answer:   "A",
		Note:     "Replace.",
		Edited:   true,
		Replace:  true,
	}
	if _, err := s.Overwrite(ctx, o, me); err != nil {
		t.Fatal(err)
	}

	if r, _, err = s.Get(ctx, id); err != nil || r.Latest.Number != 3 || r.Latest.Answer != "A" {
		t.Fatalf("replaced revision = %+v, %v", r.Latest, err)
	}

	// A published ruling gets a draft edit.
	pub, err := s.IDByKey(ctx, "mrb-faq:0")
	if err != nil {
		t.Fatal(err)
	}

	o = Overwrite{
		Ruling:   pub,
		Base:     1,
		Question: "Q aa-faq:0?",
		Answer:   "Yes.",
		Note:     "Bulk.",
		Edited:   true,
	}
	if wrote, err := s.Overwrite(ctx, o, me); err != nil || !wrote {
		t.Fatalf("published overwrite = %v, %v", wrote, err)
	}

	if r, _, err = s.Get(ctx, pub); err != nil || r.Status != StatusDraft || r.Latest.Number != 2 {
		t.Fatalf("published after the edit = %s %+v, %v", r.Status, r.Latest, err)
	}

	other, err := s.IDByKey(ctx, "sheet:3")
	if err != nil {
		t.Fatal(err)
	}

	judge := Reviewer{ID: "j1", Name: "Judge One", Judge: true}
	if _, err := s.AddReview(ctx, other, 1, judge, VerdictApprove, ""); err != nil {
		t.Fatal(err)
	}

	o = Overwrite{Ruling: other, Base: 1, Answer: "No.", Note: "x"}
	if _, err := s.Overwrite(ctx, o, me); !errors.Is(err, ErrTouched) {
		t.Fatalf("reviewed draft err = %v", err)
	}
}
