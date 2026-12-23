package rulings

import (
	"context"
	"errors"
	"testing"
)

func TestMoveKeys(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	timing := imported(PageGlossary+":"+TimingChart, "Steps.")
	timing.Kind = KindTiming

	_, err := s.Import(ctx, []Imported{
		imported(PageFAQ+":3", "Yes."),
		imported(legacyKfcRule+":leaves-play", "It leaves play."),
		timing,
		imported(PageSheet+":9", "A draft."),
	})
	if err != nil {
		t.Fatal(err)
	}

	moves, err := s.KeyMoves(ctx)
	if err != nil || len(moves) != 3 {
		t.Fatalf("moves = %+v, %v", moves, err)
	}

	if err := s.MoveKeys(ctx, moves); err != nil {
		t.Fatal(err)
	}

	for _, key := range []string{
		KeyFAQ + ":3", KeyGlossary + ":leaves-play", KeyTiming + ":timing-chart", PageSheet + ":9",
	} {
		if _, err := s.IDByKey(ctx, key); err != nil {
			t.Errorf("%s: %v", key, err)
		}
	}

	if again, err := s.KeyMoves(ctx); err != nil || len(again) != 0 {
		t.Errorf("a second run moves %+v, %v", again, err)
	}
}

// TestMoveKeysToSlugs checks the move of the glossary keys to slugs: a
// title with spaces, a page that takes the key of a rulebook entry, the
// record keys of the saved pages, and the way back.
func TestMoveKeysToSlugs(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	turnOrder := imported(KeyGlossary+":turn", "See Turn.")
	turnOrder.MBRHeading = "Turn Order"

	_, err := s.Import(ctx, []Imported{
		imported(KeyGlossary+":Lasting effects", "They last."),
		imported(KeyGlossary+":Turn", "A turn has five steps."),
		turnOrder,
		imported(KeyFAQ+":4", "No."),
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, p := range []string{PageGlossary + ":Lasting effects", PageGlossary + ":Turn"} {
		if err := s.SavePage(ctx, p, "Text."); err != nil {
			t.Fatal(err)
		}
	}

	// A page saved before the record_key column has none.
	if _, err := s.db.Exec(
		ctx,
		`UPDATE keyforge_learn.aa_pages SET record_key = NULL`,
	); err != nil {
		t.Fatal(err)
	}

	before := map[string]string{}
	for _, key := range []string{
		KeyGlossary + ":Lasting effects", KeyGlossary + ":Turn", KeyGlossary + ":turn",
	} {
		id, err := s.IDByKey(ctx, key)
		if err != nil {
			t.Fatalf("%s: %v", key, err)
		}

		before[key] = id
	}

	moves, err := s.KeyMoves(ctx)
	if err != nil || len(moves) != 3 {
		t.Fatalf("moves = %+v, %v", moves, err)
	}

	if err := s.MoveKeys(ctx, moves); err != nil {
		t.Fatal(err)
	}

	for old, key := range map[string]string{
		KeyGlossary + ":Lasting effects": KeyGlossary + ":lasting-effects",
		KeyGlossary + ":Turn":            KeyGlossary + ":turn",
		KeyGlossary + ":turn":            KeyGlossary + ":turn-order",
	} {
		if id, err := s.IDByKey(ctx, key); err != nil || id != before[old] {
			t.Errorf("%s -> %s: %s, %v", old, key, id, err)
		}
	}

	var linked string
	if err := s.db.QueryRow(ctx,
		`SELECT string_agg(r.import_key, ' ' ORDER BY r.import_key)
		 FROM keyforge_learn.rulings r WHERE `+aaLinked,
	).Scan(&linked); err != nil || linked != "mrb-faq:4 mrb-glossary:lasting-effects mrb-glossary:turn" {
		t.Errorf("records on AA after the move = %q, %v", linked, err)
	}

	back := make([]KeyMove, len(moves))
	for i, m := range moves {
		back[i] = KeyMove{ID: m.ID, Kind: m.Kind, From: m.To, To: m.From}
	}

	if err := s.MoveKeys(ctx, back); err != nil {
		t.Fatal(err)
	}

	for key, id := range before {
		if got, err := s.IDByKey(ctx, key); err != nil || got != id {
			t.Errorf("%s after the way back: %s, %v", key, got, err)
		}
	}
}

// TestKeyClash checks that a move to the key of another record stops the
// plan.
func TestKeyClash(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	_, err := s.Import(ctx, []Imported{
		imported(KeyFAQ+":Ward", "One."),
		imported(KeyFAQ+":ward", "Two."),
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := s.KeyMoves(ctx); !errors.Is(err, ErrKeyClash) {
		t.Errorf("err = %v, want ErrKeyClash", err)
	}
}
