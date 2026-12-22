package rulings

import (
	"context"
	"errors"
	"testing"
)

func TestOverwrite(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	if _, err := s.Import(ctx, []Imported{draft("sheet:2"), draft("sheet:3")}); err != nil {
		t.Fatal(err)
	}

	id, err := s.IDByKey(ctx, "sheet:2")
	if err != nil {
		t.Fatal(err)
	}

	o := Overwrite{
		Ruling: id, Base: 1, Question: "Can I?", Answer: "Yes.",
		Source: "[https://example.com/1 Issue 1]", Note: "The source, word for word.",
	}

	if _, err := s.Overwrite(
		ctx,
		Overwrite{Ruling: id, Base: 2, Answer: "x", Note: "x"},
	); !errors.Is(
		err,
		ErrStale,
	) {
		t.Fatalf("stale base err = %v", err)
	}

	if wrote, err := s.Overwrite(ctx, o); err != nil || !wrote {
		t.Fatalf("overwrite = %v, %v", wrote, err)
	}

	o.Base = 2
	if wrote, err := s.Overwrite(ctx, o); err != nil || wrote {
		t.Fatalf("same text again = %v, %v", wrote, err)
	}

	// The sheet row seeds the draft once: a new import keeps the overwrite.
	if st, err := s.Import(ctx, []Imported{draft("sheet:2")}); err != nil || st.Changed != 0 {
		t.Fatalf("second import = %+v, %v", st, err)
	}

	r, _, err := s.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}

	if r.Latest.Question != "Can I?" || r.Latest.Answer != "Yes." ||
		r.Latest.AASource != o.Source || r.Latest.AuthorID != "" || r.Status != StatusDraft {
		t.Fatalf("latest = %+v", r.Latest)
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
	if _, err := s.Overwrite(ctx, o); !errors.Is(err, ErrTouched) {
		t.Fatalf("reviewed draft err = %v", err)
	}
}
