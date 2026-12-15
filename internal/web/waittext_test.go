package web

import (
	"testing"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

func TestInReviewSaysWhyNoPublish(t *testing.T) {
	t.Parallel()

	ed := rulings.Reviewer{ID: "e1", Editor: true}
	item := RulingItem{Status: rulings.StatusInReview, Latest: RevisionItem{AuthorID: "e1"}}

	if got := waitText(RulingView{Viewer: ed, Item: item}); got !=
		"You wrote this revision, so another editor publishes it." {
		t.Errorf("author: %q", got)
	}

	other := RulingView{Viewer: ed, Item: RulingItem{Status: rulings.StatusInReview}}
	other.Step.Mine = rulings.VerdictApprove

	if got := mineText(
		other,
	); got != "You approved this revision as a judge, so another editor publishes it." {
		t.Errorf("approver: %q", got)
	}

	judge := RulingView{Viewer: rulings.Reviewer{ID: "j1", Judge: true}, Item: item}
	if got := waitText(
		judge,
	); got != "It has its judge approvals and waits for an editor to publish it." {
		t.Errorf("judge: %q", got)
	}
}
