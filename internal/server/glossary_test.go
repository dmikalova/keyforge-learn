package server

import (
	"strings"
	"testing"

	"github.com/dmikalova/keyforge-learn/internal/content"
	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

func TestSetRulings(t *testing.T) {
	c, err := content.Load()
	if err != nil {
		t.Fatal(err)
	}

	s := New(Options{Content: c, PreviewImages: blankImage})
	h := s.Handler()

	// Rulings without the glossary rules keep the embedded rulebook.
	faq := rulings.Ruling{Kind: rulings.KindFAQ, Latest: rulings.Revision{Content: rulings.Content{
		Question: "A question?", Answer: "An answer.",
	}}}
	s.SetRulings([]rulings.Ruling{faq})

	if _, body := get(t, h, "/glossary"); !strings.Contains(body, `id="exhaust-exhausted"`) {
		t.Fatal("the embedded glossary is gone")
	}

	rule := rulings.Ruling{
		Kind:       rulings.KindRule,
		MBRHeading: "Exhaust, Exhausted",
		Latest: rulings.Revision{
			Content: rulings.Content{
				Question: "Exhausted",
				Answer:   "An exhausted card cannot be used.",
			},
		},
	}
	s.SetRulings([]rulings.Ruling{faq, rule})

	_, body := get(t, h, "/glossary")
	for _, want := range []string{
		`id="exhausted"`, `data-ids="exhaust-exhausted"`, "An exhausted card cannot be used.",
		`data-kind="MRB General FAQ"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the glossary does not have %s", want)
		}
	}

	if strings.Contains(body, `id="golden-rule"`) {
		t.Error("the glossary still has the embedded entries")
	}
}
