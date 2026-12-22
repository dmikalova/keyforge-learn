package rulings

import (
	"strings"
	"testing"
)

func TestRuleDataSpans(t *testing.T) {
	spans := ruleDataSpans(page)
	if len(spans) != len(ParseRuleData(page)) {
		t.Fatalf("got %d spans, want %d", len(spans), len(ParseRuleData(page)))
	}

	if s := page[spans[1][0]:spans[1][1]]; !strings.HasPrefix(
		s,
		"{{RuleData\n|RulesText=A comment",
	) ||
		!strings.HasSuffix(s, "}}") {
		t.Errorf("span 1 = %q", s)
	}
}

func TestExportRulings(t *testing.T) {
	p, _ := PageByKey(PageCommentary)
	c := func(a string) Revision { return Revision{Answer: a} }
	list := []Ruling{
		{
			Kind:      KindCommentary,
			Status:    StatusPublished,
			ImportKey: "community-commentary:3",
			Latest:    c("three"),
		},
		{
			Kind:      KindCommentary,
			Status:    StatusWithdrawn,
			ImportKey: "community-commentary:4",
			Latest:    c("four"),
		},
		{
			Kind:      KindCommentary,
			Status:    StatusInReview,
			ImportKey: "community-commentary:5",
			Latest:    c("five"),
		},
		{Kind: KindCommentary, Status: StatusPublished, Latest: c("new")},
		{Kind: KindCommentary, Status: StatusDraft, Latest: c("draft")},
		{Kind: KindFAQ, Status: StatusPublished, ImportKey: "mrb-faq:3", Latest: c("faq")},
	}

	byIndex, added, _ := exportRulings(p, list)
	if len(byIndex) != 2 || byIndex[3].Latest.Answer != "three" ||
		byIndex[4].Latest.Answer != "four" {
		t.Errorf("byIndex = %+v", byIndex)
	}

	if len(added) != 1 || added[0].Latest.Answer != "new" {
		t.Errorf("added = %+v", added)
	}
}

func TestAAPageURLs(t *testing.T) {
	p, ok := PageByKey(PageCommentary)
	if !ok || p.URL() != "https://www.archonarcana.com/wiki/CardData:Commentary" ||
		p.EditURL() != "https://www.archonarcana.com/w143/index.php?action=edit&title=CardData%3ACommentary" {
		t.Errorf("urls = %s %s", p.URL(), p.EditURL())
	}

	if _, ok := PageByKey("aa-nope"); ok {
		t.Error("an unknown page was found")
	}
}
