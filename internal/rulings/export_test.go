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

func TestExportUnchanged(t *testing.T) {
	m := testMatcher()
	byIndex := map[int]Content{}

	for _, im := range FromRuleData(PageFAQ, ParseRuleData(page), m) {
		i, _ := atoi(strings.TrimPrefix(im.ImportKey, PageFAQ+":"))
		byIndex[i] = im.Revision
	}

	p, _ := PageByKey(PageFAQ)
	if out, n := Export(page, p, byIndex, nil); out != page || n != 0 {
		t.Errorf("an unchanged export differs: %d changed\n%s", n, out)
	}
}

func TestExportChangedAndAdded(t *testing.T) {
	p, _ := PageByKey(PageFFG)
	faq := FromRuleData(PageFFG, ParseRuleData(page)[:1], testMatcher())[0].Revision
	faq.Answer = "No."

	added := Content{Question: "New?", Answer: "Yes.", AAType: "FFGRuling"}

	out, n := Export(page, p, map[int]Content{0: faq}, []Content{added})
	if n != 1 {
		t.Errorf("changed = %d, want 1", n)
	}

	rds := ParseRuleData(out)
	if len(rds) != 3 {
		t.Fatalf("got %d templates, want 3:\n%s", len(rds), out)
	}

	if _, a := rds[0].QuestionAnswer(); a != "No." || rds[0].Date != "01-19-2019" {
		t.Errorf("changed block = %+v", rds[0])
	}

	if rds[1].Text != "A comment with no question." || !strings.Contains(out, "|RulesDate=2\n") {
		t.Errorf("the unchanged block changed: %+v", rds[1])
	}

	if rds[2].Section != "Ruling" || rds[2].Text != "New?//Yes." || rds[2].Type != "FFGRuling" {
		t.Errorf("added block = %+v", rds[2])
	}

	if !strings.HasPrefix(out, "<noinclude>\n{{RuleData\n|RulesText=An example.") {
		t.Error("the export changed the noinclude block")
	}
}

func TestExportParts(t *testing.T) {
	p, _ := PageByKey(PageCommentary)
	c := func(a string) Revision { return Revision{Answer: a} }
	list := []Ruling{
		{
			Kind:      KindCommentary,
			Status:    StatusPublished,
			ImportKey: "aa-commentary:3",
			Latest:    c("three"),
		},
		{
			Kind:      KindCommentary,
			Status:    StatusWithdrawn,
			ImportKey: "aa-commentary:4",
			Latest:    c("four"),
		},
		{
			Kind:      KindCommentary,
			Status:    StatusInReview,
			ImportKey: "aa-commentary:5",
			Latest:    c("five"),
		},
		{Kind: KindCommentary, Status: StatusPublished, Latest: c("new")},
		{Kind: KindCommentary, Status: StatusDraft, Latest: c("draft")},
		{Kind: KindFAQ, Status: StatusPublished, ImportKey: "aa-faq:3", Latest: c("faq")},
	}

	byIndex, added := ExportParts(p, list)
	if len(byIndex) != 2 || byIndex[3].Answer != "three" || byIndex[4].Answer != "four" {
		t.Errorf("byIndex = %+v", byIndex)
	}

	if len(added) != 1 || added[0].Answer != "new" {
		t.Errorf("added = %+v", added)
	}
}

func TestAAPageURLs(t *testing.T) {
	p, ok := PageByKey(PageCommentary)
	if !ok || p.URL() != "https://www.archonarcana.com/wiki/CardData:Commentary" ||
		p.EditURL() != "https://www.archonarcana.com/index.php?action=edit&title=CardData%3ACommentary" {
		t.Errorf("urls = %s %s", p.URL(), p.EditURL())
	}

	if _, ok := PageByKey("aa-nope"); ok {
		t.Error("an unknown page was found")
	}
}
