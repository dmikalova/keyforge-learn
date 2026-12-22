package rulings

import (
	"context"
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
		KeyFAQ + ":3", KeyGlossary + ":leaves-play", KeyTiming + ":" + TimingChart, PageSheet + ":9",
	} {
		if _, err := s.IDByKey(ctx, key); err != nil {
			t.Errorf("%s: %v", key, err)
		}
	}

	if again, err := s.KeyMoves(ctx); err != nil || len(again) != 0 {
		t.Errorf("a second run moves %+v, %v", again, err)
	}
}
