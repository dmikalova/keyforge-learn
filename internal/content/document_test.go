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
		`<h2 id="-4--play-a-card-p">§ 4 — Play a Card (P)</h2>`,
		`<strong id="P1a">P1a: Repeat Eligibility Check`,
		`<strong id="T3b">T3b:</strong>`,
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
	if strings.Contains(sec, ` id="`) {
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
		es[4].Title != "§ 4 — Play a Card (P)" {
		t.Fatalf("titles: %q, %q", es[0].Title, es[4].Title)
	}

	if es[4].ID != "comprehensive-timing-chart-4--play-a-card-p" ||
		es[4].Kind != KindComprehensive {
		t.Fatalf("entry: %q %q", es[4].ID, es[4].Kind)
	}

	if !strings.Contains(es[4].Text, "Mimicry") {
		t.Error("the entry text has no Mimicry")
	}
}
