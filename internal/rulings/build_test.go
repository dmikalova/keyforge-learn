package rulings

import (
	"strings"
	"testing"
)

// buildRulings are the published rulings of the blocks of page, as the
// import made them, on the FAQ page.
func buildRulings(t *testing.T) []Ruling {
	t.Helper()

	var list []Ruling

	for i, im := range FromRuleData(PageFAQ, ParseRuleData(page), testMatcher()) {
		list = append(list, Ruling{
			ID: "r" + itoa(i), Kind: KindFAQ, Status: StatusPublished, ImportKey: im.ImportKey,
			Latest: Revision{Content: im.Revision},
		})
	}

	return list
}

func TestBuildUnchanged(t *testing.T) {
	p, _ := PageByKey(PageFAQ)

	b := Build(page, page, p, buildRulings(t))
	if len(b.Changes) != 0 || b.Unimported != 0 {
		t.Errorf("changes = %+v, unimported = %d", b.Changes, b.Unimported)
	}

	if want := strings.Replace(page, "}}\n==Comment==", "}}\n\n==Comment==", 1); b.Text != want {
		t.Errorf("text =\n%s", b.Text)
	}

	if len(b.Spacing) != 1 {
		t.Errorf("spacing = %+v", b.Spacing)
	}
}

func TestBuildStates(t *testing.T) {
	p, _ := PageByKey(PageFAQ)
	aaEdit := strings.Replace(page, "?//Yes. See", "?//Yes, always. See", 1)
	moved := strings.Replace(
		page,
		"Does [[Anger]] ready {{Aember}} [[Bumpsy|the giant]]?//Yes. See [[Rule of Six#Limits|the rule]].",
		"Something else entirely.",
		1,
	)

	cases := []struct {
		name, live string
		ours       bool
		state      string
		inText     string
	}{
		{"ours", page, true, BlockOurs, "?//No."},
		{"aa", aaEdit, false, BlockAA, "Yes, always."},
		{"both", aaEdit, true, BlockBoth, "?//No."},
		{"moved", moved, true, BlockMoved, "Something else entirely."},
	}

	for _, tc := range cases {
		list := buildRulings(t)
		if tc.ours {
			list[0].Latest.Answer = "No."
		}

		b := Build(tc.live, page, p, list)
		if len(b.Changes) != 1 || b.Changes[0].State != tc.state || b.Changes[0].RulingID != "r0" {
			t.Errorf("%s: changes = %+v", tc.name, b.Changes)

			continue
		}

		if !strings.Contains(b.Text, tc.inText) {
			t.Errorf("%s: no %q in\n%s", tc.name, tc.inText, b.Text)
		}

		if !strings.Contains(b.Text, "|RulesDate=2\n") {
			t.Errorf("%s: the unchanged block changed:\n%s", tc.name, b.Text)
		}
	}
}

func TestBuildNewAndUnimported(t *testing.T) {
	p, _ := PageByKey(PageFAQ)
	list := append(buildRulings(t), Ruling{
		ID: "new", Kind: KindFAQ, Status: StatusPublished,
		Latest: Revision{Content: Content{Question: "New?", Answer: "Yes.", AAType: "FAQ"}},
	})
	live := page + "\n==FAQ==\n{{RuleData\n|RulesText=Later?//No.\n}}"

	b := Build(live, page, p, list)
	if len(b.Changes) != 1 || b.Changes[0].State != BlockNew || b.Changes[0].Index != -1 {
		t.Fatalf("changes = %+v", b.Changes)
	}

	if b.Unimported != 1 {
		t.Errorf("unimported = %d", b.Unimported)
	}

	rds := ParseRuleData(b.Text)
	if len(rds) != 4 || rds[2].Text != "Later?//No." || rds[3].Text != "New?//Yes." {
		t.Errorf("blocks = %+v", rds)
	}

	if !strings.Contains(b.Text, "}}\n\n==FAQ==\n{{RuleData\n|RulesText=New?") {
		t.Errorf("no blank line before the new ruling:\n%s", b.Text)
	}
}

func TestLiveBlock(t *testing.T) {
	if rd, ok := LiveBlock(page, 1); !ok || rd.Text != "A comment with no question." {
		t.Errorf("block 1 = %+v %v", rd, ok)
	}

	if _, ok := LiveBlock(page, 2); ok {
		t.Error("found a block that is not there")
	}
}
