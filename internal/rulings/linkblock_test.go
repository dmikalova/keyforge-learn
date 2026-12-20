package rulings

import (
	"context"
	"errors"
	"testing"
)

func TestLinkBlock(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	if _, err := s.Import(ctx, []Imported{
		imported("kfc-faq:1", "Ours."),
		imported("aa-faq:0", "Imported."),
	}); err != nil {
		t.Fatal(err)
	}

	ours, err := s.IDByKey(ctx, "kfc-faq:1")
	if err != nil {
		t.Fatal(err)
	}

	if err := s.LinkBlock(ctx, ours, "aa-faq:3"); err != nil {
		t.Fatal(err)
	}

	if id, err := s.IDByKey(ctx, "aa-faq:3"); err != nil || id != ours {
		t.Errorf("the key finds %q, %v", id, err)
	}

	// A ruling with an Archon Arcana block keeps it.
	if err := s.LinkBlock(ctx, ours, "aa-faq:4"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a second link: %v", err)
	}

	if err := s.LinkBlock(ctx, "not-an-id", "aa-faq:5"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a bad ID: %v", err)
	}
}
