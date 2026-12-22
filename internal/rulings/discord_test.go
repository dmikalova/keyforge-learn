package rulings

import (
	"context"
	"testing"
)

func TestDiscordReactions(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	if _, err := s.Import(ctx, []Imported{draft("sheet:31")}); err != nil {
		t.Fatal(err)
	}

	list, err := s.List(ctx, Filter{Text: "A note on sheet:31"})
	if err != nil || len(list) != 1 {
		t.Fatalf("list %+v, %v", list, err)
	}

	id := list[0].ID
	j1 := Reviewer{ID: "j1", Name: "Judge One", Judge: true}
	j2 := Reviewer{ID: "j2", Name: "Judge Two", Judge: true}

	for _, rv := range []Reviewer{j1, j2} {
		if _, err := s.AddReview(ctx, id, 1, rv, VerdictApprove, ""); err != nil {
			t.Fatal(err)
		}
	}

	// Only the verdict of j1 came from a reaction.
	if err := s.SetReviewDiscord(ctx, id, 1, "j1", VerdictApprove, "d1"); err != nil {
		t.Fatal(err)
	}

	got, err := s.DiscordReactions(ctx, map[string]int{id: 1, "not-an-id": 1})
	if err != nil || len(got) != 1 || len(got[id]) != 1 ||
		got[id][0] != (DiscordReaction{DiscordID: "d1", Role: RoleJudge, Verdict: VerdictApprove}) {
		t.Fatalf("reactions %+v, %v", got, err)
	}

	// A new revision has no verdicts yet.
	if got, err := s.DiscordReactions(ctx, map[string]int{id: 2}); err != nil || len(got) != 0 {
		t.Errorf("reactions of revision 2 %+v, %v", got, err)
	}

	if got, err := s.DiscordReactions(ctx, nil); err != nil || len(got) != 0 {
		t.Errorf("no rulings %+v, %v", got, err)
	}

	st, err := s.Statuses(ctx, []string{id, "not-an-id", "00000000-0000-4000-8000-000000000000"})
	if err != nil || len(st) != 1 || st[id] != StatusPublished {
		t.Errorf("statuses %v, %v", st, err)
	}

	if st, err := s.Statuses(ctx, nil); err != nil || len(st) != 0 {
		t.Errorf("no statuses %v, %v", st, err)
	}

	if err := s.SetReviewDiscord(ctx, "nope", 1, "j1", VerdictApprove, "d1"); err != ErrNotFound {
		t.Errorf("a bad ID: %v", err)
	}
}
