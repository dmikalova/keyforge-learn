package web

import (
	"testing"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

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

	for _, tc := range []struct {
		approvals              int
		change, proposal, want string
	}{
		{0, rulings.ChangeWithdraw, "edit", "Approve withdrawal"},
		{0, rulings.ChangeDelete, "edit", "Approve deletion"},
		{0, rulings.ChangeWording, "edit", "Approve edit"},
		{0, rulings.ChangeNew, "new", "Approve new community commentary"},
		{1, rulings.ChangeWording, "edit", "Publish edit"},
		{1, rulings.ChangeWithdraw, "edit", "Publish withdrawal"},
	} {
		r := RulingItem{
			Kind: rulings.KindCommentary, Proposal: tc.proposal,
			Latest: RevisionItem{Change: tc.change},
		}
		if got := approveLabel(r, tc.approvals); got != tc.want {
			t.Errorf("%d %s: %q", tc.approvals, tc.change, got)
		}
	}
}
