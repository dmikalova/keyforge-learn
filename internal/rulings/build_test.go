package rulings

import (
	"errors"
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

	cases := []struct {
		name, live string
		ours       bool
		state      string
		inText     string
	}{
		{"ours", page, true, BlockOurs, "?//No."},
		{"aa", aaEdit, false, BlockAA, "Yes, always."},
		{"both", aaEdit, true, BlockBoth, "?//No."},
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
	if len(b.Changes) != 2 || b.Changes[0].State != BlockAANew || b.Changes[0].Index != 2 ||
		b.Changes[1].State != BlockNew || b.Changes[1].Index != -1 {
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

// TestBuildLinksAnExportedRuling checks a ruling that an export added to
// Archon Arcana: the live block is the ruling, not a new one, and the
// export does not add the ruling again.
func TestBuildLinksAnExportedRuling(t *testing.T) {
	p, _ := PageByKey(PageFAQ)
	list := append(buildRulings(t), Ruling{
		ID: "ours", Kind: KindFAQ, Status: StatusPublished,
		Latest: Revision{Content: Content{Question: "Shoulder?", Answer: "Yes.", AAType: "FAQ"}},
	})
	live := page + "\n==FAQ==\n{{RuleData\n|RulesText=Shoulder?//Yes, it does.\n}}"

	b := Build(live, page, p, list)
	if len(b.Changes) != 1 || b.Changes[0].State != BlockAALink ||
		b.Changes[0].RulingID != "ours" || b.Changes[0].Index != 2 {
		t.Fatalf("changes = %+v", b.Changes)
	}

	if b.Unimported != 0 || strings.Count(b.Text, "Shoulder?") != 1 {
		t.Errorf("unimported = %d, text:\n%s", b.Unimported, b.Text)
	}

	if b.Changes[0].Same {
		t.Error("a block with another answer is the same as the ruling")
	}

	same := page + "\n==FAQ==\n{{RuleData\n|RulesText=Shoulder?//Yes.\n|RulesType=FAQ\n}}"
	if b := Build(same, page, p, list); len(b.Changes) != 1 || !b.Changes[0].Same {
		t.Errorf("the exported block is not the same: %+v", b.Changes)
	}
}

// TestBuildLinksAGoneRuling checks a ruling whose block left the page and
// came back: the live block links to it, and the export never adds a gone
// ruling back.
func TestBuildLinksAGoneRuling(t *testing.T) {
	p, _ := PageByKey(PageFAQ)
	list := append(buildRulings(t),
		Ruling{
			ID:        "back",
			Kind:      KindFAQ,
			Status:    StatusPublished,
			ImportKey: PageFAQ + ":gone:back",
			Latest: Revision{
				Content: Content{Question: "Shoulder?", Answer: "Yes.", AAType: "FAQ"},
			},
		},
		Ruling{
			ID: "away", Kind: KindFAQ, Status: StatusPublished, ImportKey: PageFAQ + ":gone:away",
			Latest: Revision{Content: Content{Question: "Turnkey?", Answer: "No.", AAType: "FAQ"}},
		},
	)
	live := page + "\n==FAQ==\n{{RuleData\n|RulesText=Shoulder?//Yes.\n}}"

	b := Build(live, page, p, list)
	if len(b.Changes) != 1 || b.Changes[0].State != BlockAALink || b.Changes[0].RulingID != "back" {
		t.Fatalf("changes = %+v", b.Changes)
	}

	if strings.Contains(b.Text, "Turnkey?") {
		t.Errorf("the export adds a gone ruling back:\n%s", b.Text)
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

func TestBuildRemoved(t *testing.T) {
	p, _ := PageByKey(PageFAQ)
	list := buildRulings(t)
	list[0].Status = StatusDeleted

	b := Build(page, page, p, list)
	if len(b.Changes) != 1 || b.Changes[0].State != BlockRemoved || b.Changes[0].RulingID != "r0" {
		t.Fatalf("changes = %+v", b.Changes)
	}

	if strings.Contains(b.Text, "==FAQ==") || strings.Contains(b.Text, "Anger]] ready") {
		t.Errorf("the block or its heading stays:\n%s", b.Text)
	}

	if rds := ParseRuleData(b.Text); len(rds) != 1 || rds[0].Text != "A comment with no question." {
		t.Errorf("blocks = %+v", rds)
	}
}

func TestBuildShifted(t *testing.T) {
	p, _ := PageByKey(PageFAQ)
	list := buildRulings(t)
	list[1].Latest.Answer = "A changed comment."
	list[1].Latest.Question = ""

	// Somebody added a block before the others on Archon Arcana.
	live := strings.Replace(
		page,
		"==FAQ==\n",
		"==FAQ==\n{{RuleData\n|RulesText=First?//Yes.\n}}\n==FAQ==\n",
		1,
	)

	b := Build(live, page, p, list)
	if b.Unimported != 1 {
		t.Errorf("unimported = %d", b.Unimported)
	}

	if len(b.Changes) != 2 || b.Changes[0].State != BlockAANew || b.Changes[1].RulingID != "r1" ||
		b.Changes[1].Index != 2 {
		t.Fatalf("changes = %+v", b.Changes)
	}

	if !strings.Contains(b.Text, "|RulesText=A changed comment.") ||
		!strings.Contains(b.Text, "First?//Yes.") {
		t.Errorf("text =\n%s", b.Text)
	}
}

func TestInsertBlock(t *testing.T) {
	saved := "==FAQ==\n{{RuleData\n|RulesText=A?//1.\n}}\n==FAQ==\n{{RuleData\n|RulesText=C?//3.\n}}\n"
	live := "==FAQ==\n{{RuleData\n|RulesText=A?//1.\n}}\n==FAQ==\n{{RuleData\n|RulesText=B?//2.\n}}\n" +
		"==FAQ==\n{{RuleData\n|RulesText=C?//3.\n}}\n"

	out, n, err := InsertBlock(saved, live, 1)
	if err != nil || n != 1 || out != live {
		t.Fatalf("insert = %q, %d, %v", out, n, err)
	}

	if _, _, err := InsertBlock(saved, live, 0); !errors.Is(err, ErrNotFound) {
		t.Errorf("an imported block: %v", err)
	}

	// Of two blocks in a row that are new on Archon Arcana, only the second
	// goes into the import, at the index that the result gives.
	two := "==FAQ==\n{{RuleData\n|RulesText=A?//1.\n}}\n==FAQ==\n{{RuleData\n|RulesText=B?//2.\n}}\n" +
		"==FAQ==\n{{RuleData\n|RulesText=D?//4.\n}}\n==FAQ==\n{{RuleData\n|RulesText=C?//3.\n}}\n"
	want := "==FAQ==\n{{RuleData\n|RulesText=A?//1.\n}}\n==FAQ==\n{{RuleData\n|RulesText=D?//4.\n}}\n" +
		"==FAQ==\n{{RuleData\n|RulesText=C?//3.\n}}\n"

	out, n, err = InsertBlock(saved, two, 2)
	if err != nil || out != want {
		t.Fatalf("insert the second = %q, %d, %v", out, n, err)
	}

	if rd, ok := LiveBlock(out, n); !ok || rd.Text != "D?//4." {
		t.Errorf("block %d of the import = %+v", n, rd)
	}

	first := "==FAQ==\n{{RuleData\n|RulesText=Z?//0.\n}}\n" + saved
	if _, _, err := InsertBlock(saved, first, 0); !errors.Is(err, ErrNoPlace) {
		t.Errorf("a first block: %v", err)
	}
}

// TestReplaceBlockKeepsOurs checks that a block that only Archon Arcana
// changed gets the newest revision after its live text replaces the import.
func TestReplaceBlockKeepsOurs(t *testing.T) {
	p, _ := PageByKey(PageFAQ)
	aaEdit := strings.Replace(page, "?//Yes. See", "?//Yes, always. See", 1)

	saved, err := ReplaceBlock(page, aaEdit, 0)
	if err != nil || saved != aaEdit {
		t.Fatalf("replace = %q, %v", saved, err)
	}

	b := Build(aaEdit, saved, p, buildRulings(t))
	if len(b.Changes) != 1 || b.Changes[0].State != BlockOurs {
		t.Fatalf("changes = %+v", b.Changes)
	}

	if strings.Contains(b.Text, "Yes, always.") {
		t.Errorf("the export keeps the Archon Arcana text:\n%s", b.Text)
	}

	if _, err := ReplaceBlock(page, aaEdit, 9); !errors.Is(err, ErrNotFound) {
		t.Errorf("a missing block: %v", err)
	}
}

func TestBuildIgnoresLineEndSpaces(t *testing.T) {
	p, _ := PageByKey(PageFAQ)
	live := strings.Replace(page, "?//Yes. See", "?//Yes. \nSee", 1)
	saved := strings.Replace(page, "?//Yes. See", "?//Yes.\nSee", 1)

	list := buildRulings(t)
	for i := range list {
		list[i].Latest.Answer = strings.Replace(list[i].Latest.Answer, "Yes. See", "Yes.\nSee", 1)
	}

	if b := Build(live, saved, p, list); len(b.Changes) != 0 {
		t.Errorf("changes = %+v", b.Changes)
	}
}
