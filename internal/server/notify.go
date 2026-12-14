package server

import (
	"context"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

// notifying calls changed after each write that can change the published
// rulings: a verdict, which can publish or end a ruling, and an import.
type notifying struct {
	Rulings

	changed func()
}

// NotifyChanges wraps a store so that changed runs after each write that
// can change the published rulings, such as a publication.
func NotifyChanges(store Rulings, changed func()) Rulings {
	return notifying{Rulings: store, changed: changed}
}

func (n notifying) AddReview(
	ctx context.Context, id string, revision int, rv rulings.Reviewer, verdict, note string,
) (string, error) {
	status, err := n.Rulings.AddReview(ctx, id, revision, rv, verdict, note)
	if err == nil {
		n.changed()
	}

	return status, err
}

func (n notifying) Import(
	ctx context.Context,
	ims []rulings.Imported,
) (rulings.ImportStats, error) {
	st, err := n.Rulings.Import(ctx, ims)
	if err == nil {
		n.changed()
	}

	return st, err
}
