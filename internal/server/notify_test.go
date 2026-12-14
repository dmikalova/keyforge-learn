package server

import (
	"context"
	"testing"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

func TestNotifyChanges(t *testing.T) {
	n := 0
	store := NotifyChanges(fakeRulings{}, func() { n++ })
	ctx := context.Background()

	if _, err := store.Import(ctx, nil); err != nil {
		t.Fatal(err)
	}

	// The fake refuses an unknown ruling, and a failed write changes nothing.
	if _, err := store.AddReview(
		ctx,
		"nope",
		1,
		rulings.Reviewer{},
		rulings.VerdictApprove,
		"",
	); err == nil {
		t.Fatal("the fake took a verdict on an unknown ruling")
	}

	if n != 1 {
		t.Errorf("changed ran %d times, want 1", n)
	}
}
