package web

import (
	"testing"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

func TestInReviewWaitsForAnEditor(t *testing.T) {
	t.Parallel()

	item := RulingItem{Status: rulings.StatusInReview}
	judge := RulingView{Viewer: rulings.Reviewer{ID: "j1", Judge: true}, Item: item}

	if got := waitText(
		judge,
	); got != "It has its judge approvals and waits for an editor to publish it." {
		t.Errorf("judge: %q", got)
	}
}

func TestOpenNote(t *testing.T) {
	t.Parallel()

	for status, want := range map[string]string{
		rulings.StatusIdea:      "Check exalt.",
		rulings.StatusDraft:     "Check exalt.",
		rulings.StatusPublished: "",
	} {
		r := RulingItem{Status: status, Latest: RevisionItem{Note: "Check exalt."}}
		if got := r.OpenNote(); got != want {
			t.Errorf("%s: %q", status, got)
		}
	}
}

func TestDoneTextNamesTheDeletedRuling(t *testing.T) {
	t.Parallel()

	if got := DoneText(
		"deleted",
		RulingName(rulings.Ruling{ImportKey: "community-commentary:150"}),
	); got !=
		"Deleted community-commentary:150." {
		t.Errorf("key: %q", got)
	}

	ru := rulings.Ruling{}
	ru.Latest.Question = "Does Mark of Dis stay on a creature after its control changes?"

	if got := DoneText("deleted", RulingName(ru)); got !=
		`Deleted "Does Mark of Dis stay on a creature…".` {
		t.Errorf("text: %q", got)
	}
}

func TestApproveLabel(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct{ role, change, proposal, want string }{
		{rulings.RoleJudge, rulings.ChangeWithdraw, "edit", "Approve withdrawal"},
		{rulings.RoleJudge, rulings.ChangeDelete, "edit", "Approve deletion"},
		{rulings.RoleJudge, rulings.ChangeWording, "edit", "Approve edit"},
		{rulings.RoleJudge, rulings.ChangeNew, "new", "Approve new community commentary"},
		{rulings.RoleEditor, rulings.ChangeWording, "edit", "Publish edit"},
		{rulings.RoleEditor, rulings.ChangeWithdraw, "edit", "Publish withdrawal"},
	} {
		r := RulingItem{
			Kind: rulings.KindCommentary, Proposal: tc.proposal,
			Latest: RevisionItem{Change: tc.change},
		}
		if got := approveLabel(r, tc.role); got != tc.want {
			t.Errorf("%s %s: %q", tc.role, tc.change, got)
		}
	}
}
