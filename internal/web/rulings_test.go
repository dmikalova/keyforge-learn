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

	var b bytes.Buffer
	if err := diffBox(r).Render(context.Background(), &b); err != nil {
		t.Fatal(err)
	}

	if !bytes.Contains(b.Bytes(), []byte("It steals <del>1 </del><ins>2 </ins>Æmber.")) {
		t.Errorf("diff %s", b.String())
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
