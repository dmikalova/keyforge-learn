package rulings

import (
	"context"
	"errors"
	"testing"
)

func TestAgenticCheck(t *testing.T) {
	f := AgenticFile{Proposals: []AgenticInput{
		{Change: ChangeNew, Kind: "nope", Answer: "A.", Note: "Why."},
		{Change: ChangeWording, Answer: "A.", Note: "Why."},
		{Change: ChangeFlag, Ruling: "mrb-faq:1"},
		{Change: "merge", Ruling: "mrb-faq:1", Note: "Why."},
		{Change: ChangeNew, Kind: KindRule, Question: "Armor", Answer: "A.", Note: "Why."},
	}}

	got := f.Check()
	if len(got) != 5 {
		t.Fatalf("problems %q", got)
	}
}

func TestAgentic(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	if _, err := s.Import(ctx, []Imported{
		imported("mrb-faq:1", "Old text."),
		imported("mrb-faq:2", "Other text."),
	}); err != nil {
		t.Fatal(err)
	}

	f := AgenticFile{Batch: "test review", Proposals: []AgenticInput{
		{Change: ChangeWording, Ruling: "mrb-faq:1", Answer: "New text.", Note: "Clearer."},
		{Change: ChangeFlag, Ruling: "mrb-faq:2", Note: "Check it."},
		{Change: ChangeNew, Kind: KindFAQ, Question: "Q?", Answer: "A.", Note: "Missing."},
	}}

	bad := f
	bad.Proposals = append(bad.Proposals, AgenticInput{
		Change: ChangeFlag, Ruling: "mrb-faq:9", Note: "Gone.",
	})

	if _, err := s.AddAgentic(ctx, bad); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an unknown ruling: %v", err)
	}

	if n, err := s.AddAgentic(ctx, f); err != nil || n != 3 {
		t.Fatalf("add %d, %v", n, err)
	}

	open, err := s.OpenAgentic(ctx)
	if err != nil || len(open) != 3 {
		t.Fatalf("open %+v, %v", open, err)
	}

	// The proposals stay out of the rulings until a promotion.
	if w, err := s.Waiting(ctx); err != nil || len(w) != 0 {
		t.Fatalf("waiting %+v, %v", w, err)
	}

	j := Reviewer{ID: "j1", Name: "Agent Judge", Judge: true}

	for _, a := range open {
		if a.Stale() {
			t.Errorf("stale %+v", a)
		}

		switch a.Change {
		case ChangeWording:
			id, err := s.PromoteAgentic(ctx, a.ID, j)
			if err != nil {
				t.Fatal(err)
			}

			r, _, err := s.Get(ctx, id)
			if err != nil || r.Status != StatusDraft || r.Latest.Answer != "New text." ||
				r.Latest.Question != "Q mrb-faq:1" ||
				r.Latest.Note != "Agentic proposal (test review): Clearer." {
				t.Fatalf("after the promotion %+v, %v", r.Latest, err)
			}

			if _, err := s.PromoteAgentic(ctx, a.ID, j); !errors.Is(err, ErrAgenticDecided) {
				t.Errorf("a second promotion: %v", err)
			}
		case ChangeFlag:
			if err := s.DiscardAgentic(ctx, a.ID, j); err != nil {
				t.Fatal(err)
			}
		case ChangeNew:
			// A player cannot write a ruling, so the proposal stays open.
			if _, err := s.PromoteAgentic(
				ctx,
				a.ID,
				Reviewer{ID: "p"},
			); !errors.Is(
				err,
				ErrNotValid,
			) {
				t.Fatalf("a player promotes: %v", err)
			}

			if b, err := s.AgenticByID(ctx, a.ID); err != nil || b.Status != AgenticOpen {
				t.Fatalf("after a failed promotion %+v, %v", b, err)
			}
		}
	}

	open, err = s.OpenAgentic(ctx)
	if err != nil || len(open) != 1 || open[0].Change != ChangeNew {
		t.Fatalf("open after %+v, %v", open, err)
	}
}
