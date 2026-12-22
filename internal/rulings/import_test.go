package rulings

import (
	"slices"
	"testing"
)

func testMatcher() *Matcher {
	return NewMatcher(map[string]MatchCard{
		"anger-brobnar": {
			Title: "Anger",
			Text:  "Ready and fight with a friendly creature.",
			Type:  "action",
		},
		"anger-untamed": {
			Title: "Anger",
			Text:  "Ready and fight with a friendly creature.",
			Type:  "action",
		},
		"bumpsy": {
			Title: "Bumpsy",
			Text:  "Play: Your opponent loses 1A.",
			Type:  "creature",
		},
		"aemberlution": {Title: "Æmberlution", Type: "action"},
		"ant":          {Title: "Ant", Type: "creature"},
		"danger-zone": {
			Title: "Danger Zone",
			Text:  "Each creature gains Reap: Steal 1A.",
			Type:  "artifact",
		},
		"anger-management":       {Title: "Anger Management", Type: "upgrade"},
		"oldegad-logos":          {Title: "Old Egad", Type: "creature"},
		"oldegad-logos-eviltwin": {Title: "Old Egad", Type: "creature"},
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
	if faq.ImportKey != "mrb-faq:0" || faq.Kind != KindFAQ || faq.Authority != AuthorityMBR ||
		faq.Status != StatusPublished || faq.Revision.RuledOn == nil {
		t.Errorf("faq = %+v", faq)
	}

	if !slices.Equal(faq.Revision.Cards, []string{"anger-brobnar", "anger-untamed", "bumpsy"}) {
		t.Errorf("faq cards = %v", faq.Revision.Cards)
	}

	archived := FromRuleData(PageCommentary, []RuleData{{Index: 12, Type: "ArchivedCommentary"}}, m)[0]
	if archived.ImportKey != "community-commentary:12" || archived.Kind != KindCommentary ||
		archived.Authority != AuthorityCommunity || archived.Status != StatusWithdrawn {
		t.Errorf("archived = %+v", archived)
	}

	// An FFG page entry without a RulesType is still an FFG ruling.
	ffg := FromRuleData(PageFFG, []RuleData{{Index: 4, Text: "Q//A", Date: "04-19-2021"}}, m)[0]
	if ffg.ImportKey != "ffg-ruling:4" || ffg.Kind != KindRuling || ffg.Authority != AuthorityFFG ||
		ffg.Status != StatusPublished || ffg.Revision.AAType != "" || ffg.Revision.RuledOn == nil {
		t.Errorf("ffg = %+v", ffg)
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

func TestMatcherVariantsAndLinks(t *testing.T) {
	m := testMatcher()

	cases := []struct {
		rd   RuleData
		want []string
	}{
		{RuleData{Pages: "•Old Egad (Evil Twin)•"}, []string{"oldegad-logos-eviltwin"}},
		{RuleData{Pages: "•Anger (Redemption)•"}, []string{"anger-brobnar", "anger-untamed"}},
		{
			RuleData{Pages: "•Ward•", Text: "Play [[Bumpsy]] with [[Ward|a ward]]."},
			[]string{"bumpsy"},
		},
		{RuleData{Pages: "•Ward•Bumpsy•", Text: "Play [[Anger]]."}, []string{"bumpsy"}},
	}

	for _, tc := range cases {
		if got := m.Cards(tc.rd); !slices.Equal(got, tc.want) {
			t.Errorf("%q %q: cards = %v, want %v", tc.rd.Pages, tc.rd.Text, got, tc.want)
		}
	}
}

func TestMatcherCargoQuery(t *testing.T) {
	m := testMatcher()

	query := func(where string) RuleData {
		return RuleData{Pages: "{{#cargo_query:\ntables=CardData\n|fields=CardData.Name\n|where=" +
			where + "\n|limit=2500\n}}"}
	}

	cases := []struct {
		where string
		want  []string
	}{
		{
			`CardData.Text LIKE '%Reap:%' AND CardData.Type NOT LIKE '%Creature%'`,
			[]string{"danger-zone"},
		},
		{
			`(CardData.Text LIKE '%ready and fight%' OR CardData.Name = 'Bumpsy') AND CardData.Name NOT LIKE 'Anger'`,
			[]string{"bumpsy"},
		},
		{`CardData.Text LIKE '%[[Cannot_vs_Must|cannot]] play%'`, []string{}},
		{`CardData.Power > 3`, []string{}},
	}

	for _, tc := range cases {
		if got := m.Cards(query(tc.where)); !slices.Equal(got, tc.want) {
			t.Errorf("%s: cards = %v, want %v", tc.where, got, tc.want)
		}
	}
}
