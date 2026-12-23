package web

import (
	"bytes"
	"context"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dmikalova/mklv-ui/layout"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

func TestRulingItemEdit(t *testing.T) {
	r := NewRulingItem(rulings.Ruling{
		Kind: rulings.KindCommentary, Status: rulings.StatusDraft, Revisions: 2,
		First: rulings.ChangeImport, Base: 1, BaseAnswer: "It steals 1 Æmber.",
		Latest: rulings.Revision{Number: 2, Change: rulings.ChangeWording,
			Content: rulings.Content{Answer: "It steals 2 Æmber."}},
	}, Names{})

	if r.Label() != "Edit Community Commentary" || !r.Changes() ||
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
	}, Names{})

	if len(h) != 3 || h[0].Duplicate != "d1" {
		t.Fatalf("the duplicate is not first: %+v", h)
	}

	var b bytes.Buffer
	if err := history(h, "", "", "").Render(context.Background(), &b); err != nil {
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
	if r.Label() != "Community Commentary" {
		t.Errorf("published label %q", r.Label())
	}

	n := NewRulingItem(rulings.Ruling{
		Kind: rulings.KindRuling, Status: rulings.StatusDraft, Revisions: 1,
		First: rulings.ChangeNew, Latest: rulings.Revision{Number: 1, Change: rulings.ChangeNew},
	}, Names{})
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

func TestRulingDetailLastJudgeStep(t *testing.T) {
	item := NewRulingItem(rulings.Ruling{
		ID: "r1", Kind: rulings.KindCommentary, Status: rulings.StatusDraft, Revisions: 1,
		First:  rulings.ChangeNew,
		Latest: rulings.Revision{Number: 1, Change: rulings.ChangeNew},
	}, Names{})
	v := RulingView{
		Item: item, Editable: true, Endable: true,
		Step:     rulings.Step{Role: rulings.RoleJudge, Approvals: 1},
		Progress: rulings.Progress{Approvers: []string{"Ann"}},
	}
	out := renderToString(t, rulingDetail(v, "ruling"))

	for _, want := range []string{
		`<h2 id="review-heading">Review</h2>`,
		`title="Approved by Ann. The second approval publishes it."`,
		"1 of 2 approvals",
		"it publishes now",
		"Publish draft</button>",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q", want)
		}
	}

	if strings.Contains(out, "As an editor, you publish it") {
		t.Error("the page restates the role of the editor")
	}

	_, row, _ := strings.Cut(out, `class="act-row"`)
	row, _, _ = strings.Cut(row, `id="edit-form"`)

	for _, want := range []string{
		"Ask for changes", "Later <kbd>n</kbd>", `aria-label="Edit draft"`,
		`aria-label="Merge into another record"`, `aria-label="Withdraw or delete"`,
	} {
		if !strings.Contains(row, want) {
			t.Errorf("the verdict row has no %q", want)
		}
	}
}

func TestOverviewPage(t *testing.T) {
	o := OverviewView{Counts: RulingCounts{
		rulings.KindFAQ:        {rulings.StatusPublished: 3},
		rulings.KindCommentary: {rulings.StatusPublished: 4, rulings.StatusDraft: 2},
	}}
	o.Tabs.Current = TabOverview
	o.Tabs.Review, o.Tabs.Waiting = true, 1
	o.Tabs.Propose, o.Asks = true, 2
	out := renderToString(t, OverviewPage(PageView{Codex: true}, o))

	for _, want := range []string{
		`title="List every record">All <span class="mk-n">9</span>`,
		`href="/manage/all?kind=faq"`, `>MRB FAQ <span class="mk-n">3</span>`,
		`>Community Commentary <span class="mk-n">6</span>`,
		`href="/manage/all?status=published"`, `>Published <span class="mk-n">7</span>`,
		`>Draft <span class="mk-n">2</span>`, `>Proposal <span class="mk-n">0</span>`,
		`<strong>1</strong> <span>record waits for your review`,
		`<strong>2</strong> <span>drafts have asks for changes`, "New record",
		"The workflow of a record", "<dt>Judge</dt>",
		`aria-current="page"><span class="mk-sidenav-label">Overview`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the overview has no %q", want)
		}
	}
}

func TestOriginDiff(t *testing.T) {
	o := newOriginItem(
		rulings.Origin{Title: "MRB", Text: `There is no limit to the number of "counters".`},
		"There is no limit to the number “counters”.",
	)

	var del []string
	for _, p := range o.Diff {
		if p.Op == rulings.DiffDelete {
			del = append(del, strings.TrimSpace(p.Text))
		}
	}

	if !rulings.Changed(o.Diff) || len(del) != 1 || del[0] != "of" ||
		slices.ContainsFunc(
			o.Diff,
			func(p rulings.DiffPart) bool { return p.Op == rulings.DiffInsert },
		) {
		t.Errorf("diff: %+v", o.Diff)
	}
}

// TestCodexSideNav checks that the side navigation is the same on every
// page and shows only the pages of the reader's roles.
func TestCodexSideNav(t *testing.T) {
	t.Parallel()

	labels := func(n []layout.NavLink) []string {
		var out []string

		var walk func([]layout.NavLink)
		walk = func(ls []layout.NavLink) {
			for _, l := range ls {
				out = append(out, l.Label)
				walk(l.Children)
			}
		}
		walk(n)

		return out
	}

	all := Tabs{Review: true, Propose: true, Export: true, DocSuggest: true}
	viewer := Tabs{}

	got := strings.Join(labels(codexSideNav(all, NavOverview).Links), ", ")
	want := "Overview, Review queue, New record, Records, Comprehensive Timing Chart, " +
		"Suggest an edit, Export to Archon Arcana, Glossary, FAQ, FFG rulings, Card commentary, " +
		"Rulebook timing chart, Comprehensive Timing Chart"

	if got != want {
		t.Errorf("links = %s\nwant %s", got, want)
	}

	if a, b := labels(
		codexSideNav(all, NavTiming).Links,
	), labels(
		codexSideNav(all, navExport(rulings.DocTimingChart)).Links,
	); strings.Join(
		a,
		",",
	) != strings.Join(
		b,
		",",
	) {
		t.Errorf("the navigation changes between pages: %v and %v", a, b)
	}

	got = strings.Join(labels(codexSideNav(viewer, "").Links), ", ")
	for _, hidden := range []string{"Review queue", "New record", "Suggest an edit", "Export to Archon Arcana"} {
		if strings.Contains(got, hidden) {
			t.Errorf("a viewer sees %q: %s", hidden, got)
		}
	}

	var current []string

	var walk func([]layout.NavLink)
	walk = func(ls []layout.NavLink) {
		for _, l := range ls {
			if l.Current {
				current = append(current, l.Label)
			}

			walk(l.Children)
		}
	}
	walk(codexSideNav(all, "").Links)

	if len(current) > 0 {
		t.Errorf("a page outside the navigation marks %v current", current)
	}

	for _, page := range []string{NavRecords, NavPublished, NavOpen} {
		r := codexSideNav(viewer, page).Links[1]
		if r.Label != "Records" || !r.Current {
			t.Errorf("page %s: link %+v, want the current Records link", page, r)
		}
	}

	n := codexSideNav(viewer, NavSettings)
	if len(n.Footer) != 2 || n.Footer[1].Label != "Settings" || !n.Footer[1].Current {
		t.Errorf("footer = %+v, want the current Settings link", n.Footer)
	}
}

func TestCodexSideNavExportBadges(t *testing.T) {
	t.Parallel()

	n := codexSideNav(
		Tabs{Export: true, Exports: map[string]int{rulings.PageFAQ: 3, rulings.PageFFG: 0}},
		"",
	)

	badges := map[string]string{}

	for _, l := range n.Links {
		for _, c := range l.Children {
			badges[c.Label] = c.Badge
		}
	}

	if badges["FAQ"] != "3" || badges["FFG rulings"] != "" || badges["Glossary"] != "" {
		t.Errorf("badges = %v", badges)
	}
}
