package rulings

import (
	"slices"
	"testing"
)

func testMatcher() *Matcher {
	return NewMatcher(map[string]string{
		"anger-brobnar":    "Anger",
		"anger-untamed":    "Anger",
		"bumpsy":           "Bumpsy",
		"aemberlution":     "Æmberlution",
		"ant":              "Ant",
		"danger-zone":      "Danger Zone",
		"anger-management": "Anger Management",
	})
}

func TestMatcherText(t *testing.T) {
	m := testMatcher()

	rd := RuleData{Text: "I play Anger on Bumpsy. An ant is not a card here, and danger is a word."}
	if got := m.Cards(
		rd,
	); !slices.Equal(
		got,
		[]string{"anger-brobnar", "anger-untamed", "bumpsy"},
	) {
		t.Errorf("cards = %v", got)
	}
}

func TestMatcherPages(t *testing.T) {
	m := testMatcher()

	rd := RuleData{Text: "Anger and Bumpsy.", Pages: "•[[Aemberlution]]•Bumpsy•"}
	if got := m.Cards(rd); !slices.Equal(got, []string{"aemberlution", "bumpsy"}) {
		t.Errorf("cards = %v", got)
	}
}

func TestFromRuleData(t *testing.T) {
	m := testMatcher()
	rds := ParseRuleData(page)

	faq := FromRuleData(PageFAQ, rds[:1], m)[0]
	if faq.ImportKey != "aa-faq:0" || faq.Kind != KindFAQ || faq.Authority != AuthorityMBR ||
		faq.Status != StatusPublished || faq.Revision.RuledOn == nil {
		t.Errorf("faq = %+v", faq)
	}

	if !slices.Equal(faq.Revision.Cards, []string{"anger-brobnar", "anger-untamed", "bumpsy"}) {
		t.Errorf("faq cards = %v", faq.Revision.Cards)
	}

	archived := FromRuleData(PageCommentary, []RuleData{{Index: 12, Type: "ArchivedCommentary"}}, m)[0]
	if archived.ImportKey != "aa-commentary:12" || archived.Kind != KindCommentary ||
		archived.Authority != AuthorityCommunity || archived.Status != StatusWithdrawn {
		t.Errorf("archived = %+v", archived)
	}
}

func TestContentSame(t *testing.T) {
	a := FromRuleData(PageFAQ, ParseRuleData(page)[:1], testMatcher())[0].Revision
	b := a
	b.Cards = slices.Clone(a.Cards)

	if !a.Same(b) {
		t.Error("equal contents differ")
	}

	b.Answer += "!"
	if a.Same(b) {
		t.Error("a changed answer is the same")
	}
}
