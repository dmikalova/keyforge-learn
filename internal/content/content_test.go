package content

import (
	"strings"
	"testing"
)

func TestLoad(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}

	kinds := map[string]int{}
	for _, e := range c.Entries {
		kinds[e.Kind]++

		if e.ID == "" || e.Title == "" || e.Text == "" {
			t.Errorf("empty entry: %+v", e)
		}
	}

	for _, k := range []string{KindRule, KindQuick, KindFAQ, KindCardFAQ, KindTiming} {
		if kinds[k] == 0 {
			t.Errorf("no %s entries", k)
		}
	}

	if len(c.Chapters) < 5 {
		t.Errorf("chapters = %d", len(c.Chapters))
	}

	// The summary is the search engine description too: one full sentence of
	// a length that search results show.
	for _, ch := range c.Chapters {
		if n := len([]rune(ch.Summary)); n < 80 || n > 170 || ch.Description != ch.Summary ||
			strings.Contains(ch.Summary, "> ") {
			t.Errorf("chapter %s summary (%d characters) = %q", ch.Slug, n, ch.Summary)
		}
	}

	for _, id := range []string{"æmber", "elusive", "taunt", "fight", "splash-attack-x", "timing-chart"} {
		if _, ok := c.Entry(id); !ok {
			t.Errorf("no entry %q", id)
		}
	}

	if id, ok := aliasMissing(c); ok {
		t.Errorf("alias for unknown entry %q", id)
	}
}

// aliasMissing returns an alias key that names no entry.
func aliasMissing(c *Content) (string, bool) {
	for id := range aliases {
		if _, ok := c.Entry(id); !ok {
			return id, true
		}
	}

	return "", false
}

func TestTitles(t *testing.T) {
	cases := map[string]string{
		`"ACTION:" ABILITY`:                           `"Action:" Ability`,
		"ÆMBER BONUS ICON":                            "Æmber Bonus Icon",
		"SPLASH-ATTACK (X)":                           "Splash-Attack (X)",
		"AS IF IT WERE YOURS/AS IF YOU CONTROLLED IT": "As If It Were Yours/As If You Controlled It",
		"MOVEMENT BETWEEN ZONES":                      "Movement between Zones",
	}
	for in, want := range cases {
		if got := displayTitle(in, KindRule); got != want {
			t.Errorf("displayTitle(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCleanBody(t *testing.T) {
	got := cleanBody(
		"I play Mimicry 328 and see [Bonus Icons](#bonus-icons) or [setup](#game-setup).\n## Sub",
	)
	for _, want := range []string{"I play Mimicry and", "](/glossary#bonus-icons)", "](/learn/setup)", "### Sub"} {
		if !strings.Contains(got, want) {
			t.Errorf("cleanBody = %q, missing %q", got, want)
		}
	}
}

func TestRulebookImagesBecomeLive(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}

	e, ok := c.Entry("ready-and-exhausted")
	if !ok {
		t.Fatal("no ready-and-exhausted entry")
	}

	h := string(e.HTML)
	if !strings.Contains(h, "<kf-ready") || strings.Contains(h, "<em>A ready card") ||
		strings.Contains(h, "rulebook-images") {
		t.Errorf("ready-and-exhausted = %s", h)
	}
}

func TestRulebookDrawingCards(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}

	d, ok := c.Entry("drawing-cards")
	if !ok || !strings.HasPrefix(d.Text, "Each time a player is instructed to draw a card") {
		t.Errorf("drawing-cards = %+v, %v", d.Text, ok)
	}

	b, ok := c.Entry("draw-bonus-icon")
	if !ok || strings.Contains(b.Text, "draw a card") {
		t.Errorf("draw-bonus-icon = %q, %v", b.Text, ok)
	}
}
