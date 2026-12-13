package rulings

import (
	"slices"
	"testing"
	"time"
)

const page = `<noinclude>
{{RuleData
|RulesText=An example.
|RulesType=FAQ
}}
</noinclude>
==FAQ==
{{RuleData
|RulesText=Does [[Anger]] ready {{Aember}} [[Bumpsy|the giant]]?//Yes. See [[Rule of Six#Limits|the rule]].
|RulesType=FAQ
|RulesDate=01-19-2019
|RulesSource=Rulebook
|RulesPages=
|RulesOption1=
}}
==Comment==
{{RuleData
|RulesText=A comment with no question.
|RulesType=Commentary
|RulesDate=2
|RulesPages=•[[Anger]]•[[Anger (Anomaly)]]•
}}`

func TestParseRuleData(t *testing.T) {
	rds := ParseRuleData(page)
	if len(rds) != 2 {
		t.Fatalf("got %d templates, want 2: %+v", len(rds), rds)
	}

	faq := rds[0]
	if faq.Index != 0 || faq.Section != "FAQ" || faq.Type != "FAQ" || faq.Source != "Rulebook" ||
		faq.Date != "01-19-2019" {
		t.Errorf("faq = %+v", faq)
	}

	q, a := faq.QuestionAnswer()
	if q != "Does [[Anger]] ready {{Aember}} [[Bumpsy|the giant]]?" ||
		a != "Yes. See [[Rule of Six#Limits|the rule]]." {
		t.Errorf("q = %q, a = %q", q, a)
	}

	if got := faq.PageNames(); !slices.Equal(got, []string{"Anger", "Bumpsy", "Rule of Six"}) {
		t.Errorf("faq pages = %v", got)
	}

	c := rds[1]
	if c.Index != 1 || c.Section != "Comment" || c.Type != "Commentary" {
		t.Errorf("comment = %+v", c)
	}

	if q, a := c.QuestionAnswer(); q != "" || a != "A comment with no question." {
		t.Errorf("comment q = %q, a = %q", q, a)
	}

	// RulesPages wins over the links of the text.
	if got := c.PageNames(); !slices.Equal(got, []string{"Anger", "Anger (Anomaly)"}) {
		t.Errorf("comment pages = %v", got)
	}
}

func TestParseDate(t *testing.T) {
	want := time.Date(2019, 1, 19, 0, 0, 0, 0, time.UTC)

	for _, raw := range []string{"01-19-2019", "1/19/2019", "2019-01-19", " 1-19-2019 "} {
		if got, ok := ParseDate(raw); !ok || !got.Equal(want) {
			t.Errorf("%q = %v, %v", raw, got, ok)
		}
	}

	for _, raw := range []string{"", "2", "soon"} {
		if _, ok := ParseDate(raw); ok {
			t.Errorf("%q parsed", raw)
		}
	}
}

func TestUnclosedTemplate(t *testing.T) {
	if rds := ParseRuleData("{{RuleData\n|RulesText=open"); len(rds) != 0 {
		t.Errorf("an unclosed template parsed: %+v", rds)
	}
}
