package rulings

import (
	"context"
	"slices"
	"testing"
)

func TestDiscordFollow(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	if on, err := s.DiscordFollow(ctx, "u1"); err != nil || on {
		t.Fatalf("default %v, %v", on, err)
	}

	for _, id := range []string{"u2", "u1", "u1"} {
		if err := s.SetDiscordFollow(ctx, id, true); err != nil {
			t.Fatal(err)
		}
	}

	if ids, err := s.DiscordFollowers(ctx); err != nil || !slices.Equal(ids, []string{"u1", "u2"}) {
		t.Fatalf("followers %v, %v", ids, err)
	}

	if err := s.SetDiscordFollow(ctx, "u1", false); err != nil {
		t.Fatal(err)
	}

	if on, err := s.DiscordFollow(ctx, "u1"); err != nil || on {
		t.Errorf("after off %v, %v", on, err)
	}
}
