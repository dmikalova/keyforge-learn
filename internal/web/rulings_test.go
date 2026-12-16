package web

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
	"time"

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
	}, []rulings.Ruling{
		{
			ID:        "d1",
			Status:    rulings.StatusDuplicate,
			UpdatedAt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
			Latest: rulings.Revision{Change: rulings.ChangeDuplicate, Note: "Same as this one.",
				Content: rulings.Content{Answer: "It takes 2 Æmber."}},
		},
	}, nil)

	if len(h) != 3 || h[0].Duplicate != "d1" {
		t.Fatalf("the duplicate is not first: %+v", h)
	}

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
		"Duplicate merged into this ruling",
		"It takes 2 Æmber.",
		"Same as this one.",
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

func TestPageList(t *testing.T) {
	got := pageList("[[Jargogle]] • Master Plan")
	if len(got) != 2 ||
		got[0] != (WikiLink{"Jargogle", "https://www.archonarcana.com/wiki/Jargogle"}) ||
		got[1].URL != "https://www.archonarcana.com/wiki/Master_Plan" {
		t.Errorf("links %+v", got)
	}

	q := `{{#cargo_query:tables=CardData|where=CardData.House="Mars"}}`
	if got := pageList(q); len(got) != 1 || got[0].URL != "" {
		t.Errorf("cargo %+v", got)
	}
}

func renderToString(t *testing.T, c interface {
	Render(context.Context, io.Writer) error
}) string {
	t.Helper()

	var b bytes.Buffer
	if err := c.Render(context.Background(), &b); err != nil {
		t.Fatal(err)
	}

	return b.String()
}

func TestRulingDetailEditorStep(t *testing.T) {
	item := NewRulingItem(rulings.Ruling{
		ID: "r1", Kind: rulings.KindCommentary, Status: rulings.StatusInReview, Revisions: 1,
		First:  rulings.ChangeNew,
		Latest: rulings.Revision{Number: 1, Change: rulings.ChangeNew},
	}, nil)
	v := RulingView{
		Item: item, Editable: true, Endable: true,
		Step:     rulings.Step{Role: rulings.RoleEditor, Approvals: 2},
		Progress: rulings.Progress{Approvers: []string{"Ann", "Bo"}},
	}
	out := renderToString(t, rulingDetail(v, "ruling"))

	for _, want := range []string{
		"<h2>Editor review</h2>",
		"Judge approvals: 2 of 2: ✅ Ann ✅ Bo",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q", want)
		}
	}

	if strings.Contains(out, "As an editor, you publish it") {
		t.Error("the page restates the role of the editor")
	}

	_, row, _ := strings.Cut(out, `value="approve"`)
	row, _, _ = strings.Cut(row, "</form>")

	for _, want := range []string{"Ask for changes", ">Later<", "Propose a change", "Mark as a duplicate", "Withdraw or delete"} {
		if !strings.Contains(row, want) {
			t.Errorf("the verdict row has no %q", want)
		}
	}
}

func TestReviewOverview(t *testing.T) {
	l := ReviewList{Counts: map[string]map[string]int{
		rulings.KindFAQ:        {rulings.StatusPublished: 3},
		rulings.KindCommentary: {rulings.StatusPublished: 4, rulings.StatusDraft: 2},
	}}
	out := renderToString(t, overview(l))

	for _, want := range []string{
		"<li>All rulings: 9</li>", "<li>FAQ: 3</li>", "<li>Commentary: 6</li>",
		"<li>Published: 7</li>", "<li>Draft: 2</li>", "<li>Proposal: 0</li>",
		"How the review works", "<dt>Ready to publish</dt>",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the overview has no %q", want)
		}
	}
}
