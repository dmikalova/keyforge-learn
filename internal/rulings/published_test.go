package rulings

import (
	"context"
	"testing"
)

func TestPublished(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	if _, err := s.Import(ctx, []Imported{
		imported("aa-faq:0", "Yes."), imported("aa-faq:1", "No."), draft("sheet:2"),
	}); err != nil {
		t.Fatal(err)
	}

	byKey := map[string]Ruling{}

	all, err := s.List(ctx, Filter{})
	if err != nil {
		t.Fatal(err)
	}

	for i := range all {
		r := &all[i]

		byKey[r.ImportKey] = *r
	}

	j1 := Reviewer{ID: "j1", Name: "Judge One", Judge: true}
	j2 := Reviewer{ID: "j2", Name: "Judge Two", Judge: true}
	ed := Reviewer{ID: "e1", Name: "Editor", Editor: true}

	// An edit in the review keeps the imported text published.
	if err := s.Revise(
		ctx,
		byKey["aa-faq:0"].ID,
		1,
		j1,
		Wording{Question: "Q aa-faq:0", Answer: "Yes, always.", Note: ""},
	); err != nil {
		t.Fatal(err)
	}

	// A published deletion takes the ruling out.
	one := byKey["aa-faq:1"].ID
	if err := s.ProposeEnd(ctx, one, 1, j1, Ending{Change: ChangeDelete}); err != nil {
		t.Fatal(err)
	}

	for _, rv := range []Reviewer{j1, j2, ed} {
		if _, err := s.AddReview(ctx, one, 2, rv, VerdictApprove, ""); err != nil {
			t.Fatal(err)
		}
	}

	// A proposal is published once an editor approves it.
	sheet := byKey["sheet:2"].ID
	for _, rv := range []Reviewer{j1, j2, ed} {
		if _, err := s.AddReview(ctx, sheet, 1, rv, VerdictApprove, ""); err != nil {
			t.Fatal(err)
		}
	}

	pub, err := s.Published(ctx)
	if err != nil {
		t.Fatal(err)
	}

	got := map[string]string{}
	for i := range pub {
		r := &pub[i]

		got[r.ImportKey] = r.Latest.Answer
	}

	if len(got) != 2 || got["aa-faq:0"] != "Yes." || got["sheet:2"] == "" {
		t.Errorf("published = %v", got)
	}
}
