package server

import (
	"bytes"
	"context"
	"testing"

	"github.com/dmikalova/keyforge-learn/internal/cards"
	"github.com/dmikalova/keyforge-learn/internal/rulings"
	"github.com/dmikalova/keyforge-learn/internal/web"
)

// TestCardCache checks that a record card renders once, renders again when
// its record changes, and that new card data clears the cache.
func TestCardCache(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	r := rulings.Ruling{
		ID: rulingID, Kind: rulings.KindCommentary, Status: rulings.StatusPublished,
		Latest: rulings.Revision{Number: 1, Content: rulings.Content{Answer: "Old text."}},
	}

	var c cardCache

	first, err := c.html(ctx, []rulings.Ruling{r}, nil, nil, web.Names{})
	if err != nil || !bytes.Contains(first[0], []byte("Old text.")) {
		t.Fatalf("first render = %s, %v", first, err)
	}

	again, err := c.html(ctx, []rulings.Ruling{r}, nil, nil, web.Names{})
	if err != nil || &again[0][0] != &first[0][0] {
		t.Error("an unchanged record renders again")
	}

	r.Approvers = []string{"Ann"}
	r.Status = rulings.StatusDraft
	r.Latest.Answer = "New text."

	changed, err := c.html(ctx, []rulings.Ruling{r}, nil, nil, web.Names{})
	if err != nil || !bytes.Contains(changed[0], []byte("New text.")) {
		t.Errorf("a changed record = %s, %v", changed, err)
	}

	snap := &cards.Snapshot{}
	if _, err := c.html(ctx, []rulings.Ruling{r}, snap, nil, web.Names{Cards: snap}); err != nil {
		t.Fatal(err)
	}

	if len(c.cards) != 1 || c.snap != snap {
		t.Errorf("new card data keeps %d cards from the old data", len(c.cards))
	}
}
