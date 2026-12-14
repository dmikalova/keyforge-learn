package web

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

func TestRulingItemEdit(t *testing.T) {
	r := NewRulingItem(rulings.Ruling{
		Kind: rulings.KindCommentary, Status: rulings.StatusDraft, Revisions: 2,
		First: rulings.ChangeImport, Base: 1, BaseAnswer: "It steals 1 Æmber.",
		Latest: rulings.Revision{Number: 2, Change: rulings.ChangeWording,
			Content: rulings.Content{Answer: "It steals 2 Æmber."}},
	}, nil)

	if r.Label() != "Edit Commentary" || !r.Changes() ||
		!strings.Contains(r.Why(), "the Archon Arcana text (revision 1)") {
		t.Fatalf("item %q %v %q", r.Label(), r.Changes(), r.Why())
	}

	h := NewHistory(rulings.Ruling{}, []rulings.Revision{
		{Number: 2, Change: rulings.ChangeWording, AuthorName: "Judge Two", Note: "Clearer.",
			Answer: "It steals 2 Æmber."},
		{Number: 1, Change: rulings.ChangeImport, Answer: "It steals 1 Æmber."},
	}, []rulings.Review{
		{Revision: 2, ReviewerName: "Judge One", Role: rulings.RoleJudge,
			Verdict: rulings.VerdictChanges, Note: "Say who steals."},
	}, nil)

	var b bytes.Buffer
	if err := history(h).Render(context.Background(), &b); err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{
		"It steals <del>1 </del><ins>2 </ins>Æmber.",
		"wording change by Judge Two",
		"<strong>Note:</strong> Clearer.",
		"Say who steals.",
		"2 revisions, 1 review",
	} {
		if !bytes.Contains(b.Bytes(), []byte(want)) {
			t.Errorf("history has no %q", want)
		}
	}

	r.Status = rulings.StatusPublished
	if r.Label() != "Commentary" {
		t.Errorf("published label %q", r.Label())
	}

	n := NewRulingItem(rulings.Ruling{
		Kind: rulings.KindRuling, Status: rulings.StatusDraft, Revisions: 1,
		First: rulings.ChangeNew, Latest: rulings.Revision{Number: 1, Change: rulings.ChangeNew},
	}, nil)
	if n.Label() != "New FFG Ruling" || n.Changes() {
		t.Errorf("new item %q %v", n.Label(), n.Changes())
	}
}
