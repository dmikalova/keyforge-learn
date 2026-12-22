package content

import (
	"strings"
	"testing"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

func TestRenderDocument(t *testing.T) {
	d, err := RenderDocument(rulings.TimingChartSeed, "/comprehensive-timing-chart")
	if err != nil {
		t.Fatal(err)
	}

	// Overview, § 1 to § 15 and the addendum.
	if len(d.Sections) != 17 {
		t.Fatalf("got %d sections", len(d.Sections))
	}

	page := string(d.HTML)
	for _, want := range []string{
		`<h2 id="-4--play-a-card-p">§ 4 — Play a Card (P)<a class="doc-link" href="/comprehensive-timing-chart/4"`,
		`<p class="tp tp-1" id="P1"><strong>P1: Reveal &amp; Eligibility Check</strong><a class="doc-link"`,
		`<p class="tp tp-2" id="P1a"><strong>P1a: Repeat Eligibility Check`,
		`<p class="tp-text tp-3">If a card is being played as a copy`,
		`<p class="tp tp-2" id="T3b"><strong>T3b:</strong>`,
		`<h3 id="-41-enter-play--put-into-play-pu">`,
		`href="#-2--forge-a-key-k"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the page has no %q", want)
		}
	}

	if strings.Contains(page, "<h1") ||
		strings.Contains(page, "Event Organizers Association.</p>") {
		t.Error("the page body has the # title")
	}

	if !strings.Contains(string(d.Intro), "Event Organizers Association") {
		t.Errorf("intro: %q", d.Intro)
	}

	sec := string(d.Sections[1].HTML)
	if strings.Contains(sec, ` id="`) || strings.Contains(sec, "doc-link") {
		t.Error("a glossary section keeps the ids of the page")
	}

	if !strings.Contains(sec, `href="/comprehensive-timing-chart#-2--forge-a-key-k"`) {
		t.Error("a glossary section link does not go to the page")
	}
}

func TestDocumentEntries(t *testing.T) {
	info, _ := rulings.DocumentByID(rulings.DocTimingChart)

	es, err := DocumentEntries(info, rulings.TimingChartSeed, "/comprehensive-timing-chart")
	if err != nil {
		t.Fatal(err)
	}

	if es[0].Title != "Comprehensive Timing Chart: Overview" ||
		es[4].Title != "Comprehensive Timing Chart: § 4 — Play a Card (P)" {
		t.Fatalf("titles: %q, %q", es[0].Title, es[4].Title)
	}

	if es[4].ID != "comprehensive-timing-chart-4--play-a-card-p" ||
		es[4].Kind != KindTiming {
		t.Fatalf("entry: %q %q", es[4].ID, es[4].Kind)
	}

	if !strings.Contains(es[4].Text, "Mimicry") {
		t.Error("the entry text has no Mimicry")
	}

	if !strings.HasPrefix(
		string(es[4].HTML),
		"<blockquote><p><strong>The Comprehensive Timing Chart "+
			"is not an official rules document.</strong> <a href=\"/comprehensive-timing-chart#-4--play-a-card-p\">",
	) {
		t.Errorf("the entry does not start with the note: %.200s", es[4].HTML)
	}

	h := strings.TrimSpace(string(es[0].HTML))
	if !strings.Contains(h, "</blockquote><hr>") || strings.HasSuffix(h, "<hr>") {
		t.Errorf("the rule is not under the note only: %.100s … %s", h, h[max(0, len(h)-60):])
	}
}

func TestDocumentAnchors(t *testing.T) {
	d, err := RenderDocument(rulings.TimingChartSeed, "/comprehensive-timing-chart")
	if err != nil {
		t.Fatal(err)
	}

	a, ok := d.Anchor("t4")
	if !ok || a.ID != "T4" || a.Section != "§ 1 — Turn Sequence (T)" ||
		!strings.HasPrefix(a.Text, "T4a: Start of") || strings.Contains(a.Text, "T5") {
		t.Fatalf("T4: %+v", a)
	}

	a, ok = d.Anchor("4.1")
	if !ok || a.ID != "-41-enter-play--put-into-play-pu" || !strings.Contains(a.Text, "PU1") {
		t.Fatalf("4.1: %+v", a)
	}

	a, ok = d.Anchor("4")
	if !ok || !strings.Contains(a.Text, "PU1") || strings.Contains(a.Text, "\nU1:") {
		t.Fatalf("4: %+v", a)
	}

	if _, ok := d.Anchor("overview"); !ok {
		t.Error("no overview anchor")
	}

	a, _ = d.Anchor("t7")
	if !strings.HasPrefix(a.Preview, previewIndent+"T7a:") || strings.Contains(a.Preview, "(see") {
		t.Errorf("T7 preview: %q", a.Preview)
	}
}

func TestDocumentTOC(t *testing.T) {
	d, err := RenderDocument(rulings.TimingChartSeed, "/comprehensive-timing-chart")
	if err != nil {
		t.Fatal(err)
	}

	var titles []string
	for _, s := range d.Sections {
		for _, p := range s.Points {
			titles = append(titles, p.Title)
		}
	}

	got := strings.Join(titles, "|")
	if !strings.Contains(got, "§ 2.1 — Unforge a Key (KU)") ||
		!strings.Contains(got, "§ 4.1 — Enter Play") || strings.Contains(got, "T5") {
		t.Errorf("the table of contents has the subsections only: %s", got)
	}
}

func TestDropSeeRefs(t *testing.T) {
	got := dropSeeRefs("draws cards (see § 6 — Drawing Cards (C)) now (See P1).")
	if got != "draws cards now." {
		t.Errorf("got %q", got)
	}
}

func TestRenderDocumentNotes(t *testing.T) {
	md := "# T\n\n## A\n\n**P1: Play**[^1] [Ghostly Hand](ruling:Ghostly_Hand).\n\n[^1]: A note.\n"

	d, err := RenderDocument(md, "/doc")
	if err != nil {
		t.Fatal(err)
	}

	page := string(d.HTML)
	for _, want := range []string{`href="/glossary#ghostly-hand"`, `class="footnotes"`, `href="#fn:1"`} {
		if !strings.Contains(page, want) {
			t.Errorf("the page has no %q:\n%s", want, page)
		}
	}

	sec := string(d.Sections[0].HTML)
	if !strings.Contains(sec, `href="/doc#fn:1"`) || strings.Contains(sec, "footnotes") {
		t.Errorf("the section notes are wrong:\n%s", sec)
	}
}
