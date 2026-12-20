package rulings

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func docStore(t *testing.T) *Store {
	t.Helper()

	s := testStore(t)
	empty := func() {
		if _, err := s.db.Exec(context.Background(),
			"DELETE FROM keyforge_learn.document_revisions"); err != nil {
			t.Fatal(err)
		}
	}

	empty()
	t.Cleanup(empty)

	return s
}

func TestDocumentReview(t *testing.T) {
	s := docStore(t)
	ctx := context.Background()
	id := DocTimingChart
	judge := Reviewer{ID: "u-judge", Name: "judge"}
	editor := Reviewer{ID: "u-editor", Name: "editor"}

	seeded, err := s.SeedDocument(ctx, id, "# Chart\n\n## One\n\nText.\n")
	if err != nil || !seeded {
		t.Fatalf("seed: %v %v", seeded, err)
	}

	if again, err := s.SeedDocument(ctx, id, "# Chart\n\n## One\n\nText.\n"); err != nil || again {
		t.Fatalf("same seed: %v %v", again, err)
	}

	// Before any edit, a changed seed is a new published seed revision.
	if again, err := s.SeedDocument(ctx, id, "# Chart\n\n## One\n\nText!\n"); err != nil || !again {
		t.Fatalf("changed seed: %v %v", again, err)
	}

	n2, err := s.AddDocRevision(
		ctx,
		id,
		DocChange{Body: "# Chart\n\n## One\n\nNew text.\n", Base: 2},
		judge,
	)
	if err != nil || n2 != 3 {
		t.Fatalf("suggest: %d %v", n2, err)
	}

	n3, err := s.AddDocRevision(
		ctx,
		id,
		DocChange{Body: "# Chart\n\n## Two\n", Base: 2, Agentic: true},
		editor,
	)
	if err != nil {
		t.Fatal(err)
	}

	d, err := s.Document(ctx, id)
	if err != nil {
		t.Fatal(err)
	}

	if d.Published != 2 || len(d.Waiting(false)) != 1 || len(d.Waiting(true)) != 2 {
		t.Fatalf(
			"published %d, waiting %d/%d",
			d.Published,
			len(d.Waiting(false)),
			len(d.Waiting(true)),
		)
	}

	if r, _ := d.Revision(n3); r.Visible(false) || r.State != DocStateAgentic {
		t.Fatalf("agentic revision: %+v", r)
	}

	if err := s.DecideDoc(ctx, id, n3, DocPublish, "", editor); !errors.Is(err, ErrDocState) {
		t.Fatalf("publish of an agentic revision: %v", err)
	}

	if err := s.DecideDoc(ctx, id, n3, DocPromote, "", editor); err != nil {
		t.Fatal(err)
	}

	if err := s.DecideDoc(ctx, id, n2, DocPublish, "good", editor); err != nil {
		t.Fatal(err)
	}

	// Revision 4 started from revision 2, which is no longer published.
	if err := s.DecideDoc(ctx, id, n3, DocPublish, "", editor); !errors.Is(err, ErrDocStale) {
		t.Fatalf("publish of a stale revision: %v", err)
	}

	n4, err := s.AddDocRevision(
		ctx,
		id,
		DocChange{
			Body:     "# Chart\n\n## One\n\nNew text.\n\n## Two\n",
			Base:     n2,
			Replaces: n3,
		},
		editor,
	)
	if err != nil {
		t.Fatal(err)
	}

	d, err = s.Document(ctx, id)
	if err != nil {
		t.Fatal(err)
	}

	if r, _ := d.Revision(n3); r.State != DocStateReplaced || r.ReplacedBy != n4 {
		t.Fatalf("replaced revision: %+v", r)
	}

	if r, _ := d.Revision(n2); r.State != DocStatePublished || d.Published != n2 {
		t.Fatalf("published revision: %+v, document %d", r, d.Published)
	}

	if err := s.DecideDoc(ctx, id, n4, DocPublish, "", editor); err != nil {
		t.Fatal(err)
	}

	d, err = s.Document(ctx, id)
	if err != nil {
		t.Fatal(err)
	}

	if cur, _ := d.Current(); cur.Number != n4 || !strings.Contains(cur.Body, "## Two") {
		t.Fatalf("current: %+v", cur)
	}

	if again, err := s.SeedDocument(ctx, id, "# Other seed\n"); err != nil || again {
		t.Fatalf("seed after an edit: %v %v", again, err)
	}

	data, err := s.ExportUser(ctx, editor.ID)
	if err != nil || len(data.DocRevisions) != 2 || len(data.DocDecisions) != 3 {
		t.Fatalf(
			"export: %d revisions, %d decisions, %v",
			len(data.DocRevisions),
			len(data.DocDecisions),
			err,
		)
	}

	if err := s.DeleteUser(ctx, editor.ID); err != nil {
		t.Fatal(err)
	}

	data, err = s.ExportUser(ctx, editor.ID)
	if err != nil || len(data.DocRevisions)+len(data.DocDecisions) != 0 {
		t.Fatalf("export after delete: %+v %v", data, err)
	}
}

func TestHeadingSlug(t *testing.T) {
	for in, want := range map[string]string{
		"§ 2 — Forge a Key (K)":                  "-2--forge-a-key-k",
		"§ 4.1— Enter Play / Put Into Play (PU)": "-41-enter-play--put-into-play-pu",
		"Basic KeyForge Timing":                  "basic-keyforge-timing",
	} {
		if got := HeadingSlug(in); got != want {
			t.Errorf("HeadingSlug(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTimingPointCode(t *testing.T) {
	for in, want := range map[string]string{
		"P1a: Repeat Eligibility Check": "P1a",
		"UF2:":                          "UF2",
		"T1: New Turn":                  "T1",
		"Omni:":                         "",
		"Sequence:":                     "",
	} {
		if got := TimingPointCode(in); got != want {
			t.Errorf("TimingPointCode(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDocWikitext(t *testing.T) {
	got := DocWikitext(TimingChartSeed)

	for _, want := range []string{
		"== § 4 — Play a Card (P) ==",
		"=== § 4.1— Enter Play / Put Into Play (PU) ===",
		"\n::<span id=\"P1a\"></span>'''P1a: Repeat Eligibility Check (“The Mimicry Clause”)'''\n\n",
		"\n:<span id=\"T1\"></span>'''T1: New Turn'''\n\n::It is considered to be a new turn,",
		"[[#§ 2 — Forge a Key (K)|§ 2 — Forge a Key (K)]]",
		"* '''Sequence:''' The series of timing points for any given game event process.<br>(''ex.",
		"[https://discord.gg/rpqr5h7QN3 KeyChain Discord server]",
		"----",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the wikitext has no %q", want)
		}
	}

	if strings.Contains(got, "'''<br>\n") {
		t.Error("a paragraph line ends in <br>")
	}

	if strings.Contains(got, "= Comprehensive Timing Chart =") {
		t.Error("the wikitext has the page title as a heading")
	}

	if !strings.HasPrefix(got, "== Overview ==\n") {
		t.Errorf("the wikitext does not start at the first section: %.80q", got)
	}

	if strings.Contains(got, "\n:This document is created") {
		t.Error("the overview text is indented")
	}

	for line := range strings.SplitSeq(got, "\n") {
		if strings.HasPrefix(line, "(") && strings.Contains(line, "ex.") {
			t.Errorf("a list item broke onto its own line: %q", line)
		}
	}
}

func TestEscapeWiki(t *testing.T) {
	got := lineStart(escapeWiki("* [x] {{y}} a''b <i>"))
	want := "<nowiki/>* &#91;x&#93; &#123;&#123;y&#125;&#125; a&#39;&#39;b &lt;i&gt;"

	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestDocWikitextNotes(t *testing.T) {
	md := "# T\n\n## A\n\n**P1: Play**[^why] again[^why] and [Ghostly Hand](ruling:Ghostly_Hand).\n\n[^why]: See [the FAQ](ruling:Library_Access).\n"
	got := DocWikitext(md)

	for _, want := range []string{
		`<ref name="n1">See [[Library Access|the FAQ]].</ref>`,
		`<ref name="n1" />`,
		`[[Ghostly Hand|Ghostly Hand]]`,
		"----\n<references />",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("DocWikitext has no %q:\n%s", want, got)
		}
	}
}

func TestRulingTitle(t *testing.T) {
	if got, ok := RulingTitle("ruling:Ghostly_Hand"); !ok || got != "Ghostly Hand" {
		t.Errorf("RulingTitle = %q, %v", got, ok)
	}

	if _, ok := RulingTitle("https://x"); ok {
		t.Error("RulingTitle took a web link")
	}
}
