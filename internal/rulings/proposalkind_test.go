package rulings

import (
	"context"
	"errors"
	"testing"
)

// TestCommentaryKeepsItsQuestion checks that a new commentary proposal in
// question and answer form keeps its question.
func TestCommentaryKeepsItsQuestion(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	j := Reviewer{ID: "j1", Name: "Judge", Judge: true}

	id, err := s.Create(ctx, Proposed{
		Kind: KindCommentary, Question: "Does Badger steal?", Answer: "No.",
	}, j)
	if err != nil {
		t.Fatal(err)
	}

	r, _, err := s.Get(ctx, id)
	if err != nil || r.Latest.Question != "Does Badger steal?" {
		t.Fatalf("question = %q, %v", r.Latest.Question, err)
	}
}

// TestProposalChangesKind checks that an edit changes the kind of a new
// proposal, also with the same text, and not of an imported ruling.
func TestProposalChangesKind(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	j := Reviewer{ID: "j1", Name: "Judge", Judge: true}

	id, err := s.Create(ctx, Proposed{Kind: KindCommentary, Answer: "Exalt stacks."}, j)
	if err != nil {
		t.Fatal(err)
	}

	err = s.Revise(ctx, id, 1, j, Wording{Answer: "Exalt stacks.", Kind: KindFAQ})
	if err != nil {
		t.Fatal(err)
	}

	r, _, err := s.Get(ctx, id)
	if err != nil || r.Kind != KindFAQ || r.Authority != AuthorityMBR ||
		r.Latest.AAType != KindAAType(KindFAQ) {
		t.Fatalf("after the kind edit %s %s %q, %v", r.Kind, r.Authority, r.Latest.AAType, err)
	}

	if _, err := s.Import(ctx, []Imported{{
		ImportKey: PageCommentary + ":1", Kind: KindCommentary, Authority: AuthorityCommunity,
		Status: StatusPublished, Revision: Content{Answer: "Imported."},
	}}); err != nil {
		t.Fatal(err)
	}

	imported, err := s.IDByKey(ctx, PageCommentary+":1")
	if err != nil {
		t.Fatal(err)
	}

	err = s.Revise(ctx, imported, 1, j, Wording{Answer: "Imported.", Kind: KindFAQ})
	if !errors.Is(err, ErrNotYourStep) {
		t.Fatalf("an imported ruling changed its kind: %v", err)
	}
}
