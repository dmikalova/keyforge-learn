package content

import (
	"slices"
	"strings"
	"testing"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

func TestRecords(t *testing.T) {
	t.Parallel()

	rule := ruling(rulings.KindRule, "mrb-glossary:Assault", "Assault (X)", "Deal X.")
	rule.ID = "r1"
	faq := ruling(rulings.KindFAQ, "mrb-faq:1", "Assault (X)", "A question.")
	faq.ID = "f1"
	timing := ruling(rulings.KindTiming, "timing-chart:Timing Chart", "", "Steps.")
	timing.ID = "t1"

	got := Records([]rulings.Ruling{faq, rule, timing})

	for title, want := range map[string]string{"Assault (X)": "r1", "assault": "r1", "Timing Chart": "t1"} {
		if r := got[rulings.NormTitle(title)]; r.ID != want {
			t.Errorf("Records[%q] = %+v, want %s", title, r, want)
		}
	}

	if r := got[rulings.NormTitle("Assault")]; r.Key != "mrb-glossary:Assault" {
		t.Errorf("key = %q", r.Key)
	}
}

func TestEntryTitleAndKind(t *testing.T) {
	t.Parallel()

	c := rulings.Content{Question: "How does it work?", Answer: "Well."}

	for _, tc := range []struct {
		kind, card, title, entry string
	}{
		{rulings.KindRule, "", "How does it work?", KindRule},
		{rulings.KindTiming, "", rulings.TimingChart, KindTiming},
		{rulings.KindCommentary, "Quadracorder", "Quadracorder", KindCommentary},
		{rulings.KindFAQ, "Anger", "Anger", KindCardFAQ},
		{rulings.KindRuling, "", "How does it work?", KindFFG},
	} {
		if got := EntryTitle(tc.kind, c, tc.card); got != tc.title {
			t.Errorf("EntryTitle(%s) = %q", tc.kind, got)
		}

		if got := EntryKind(tc.kind, tc.card != ""); got != tc.entry {
			t.Errorf("EntryKind(%s) = %q", tc.kind, got)
		}
	}
}

func TestRulingHTMLLinksAndSetRefs(t *testing.T) {
	t.Parallel()

	c := rulings.Content{
		Question: "Does [[Anger]] (CotA 001) work?",
		Answer:   "Yes, see [[Upgrades]] and [[Nowhere]].",
		AASource: "[[Upgrades]]",
	}
	cards := Cards{
		ID: func(t string) string {
			if t == "Anger" {
				return "anger"
			}

			return ""
		},
		Record: func(t string) string {
			if t == "Upgrades" {
				return "/manage/review/u1"
			}

			return ""
		},
	}

	h, err := RulingHTML(rulings.KindCommentary, c, cards)
	if err != nil {
		t.Fatal(err)
	}

	s := string(h)
	for _, want := range []string{`href="/manage/review/u1"`, `href="/?q=Nowhere"`, `peek/anger"`} {
		if !strings.Contains(s, want) {
			t.Errorf("no %s in %s", want, s)
		}
	}

	if strings.Contains(s, "CotA") {
		t.Errorf("set number kept: %s", s)
	}
}

func TestFromRulingsDropsSetRefsFromTitles(t *testing.T) {
	t.Parallel()

	list := []rulings.Ruling{
		ruling(rulings.KindRule, "mrb-glossary:Play", "Play", "Play a card."),
		ruling(
			rulings.KindFAQ,
			"mrb-faq:1",
			"Can I play Mimicry (CoTA 328) as Eureka! (AoA 128)?",
			"Yes.",
		),
	}

	entries, err := FromRulings(list, Cards{})
	if err != nil {
		t.Fatal(err)
	}

	for _, e := range entries {
		if e.Kind != KindFAQ {
			continue
		}

		if e.Title != "Can I play Mimicry as Eureka!?" {
			t.Errorf("title = %q", e.Title)
		}

		if !slices.Contains(e.AltIDs, "can-i-play-mimicry-cota-328-as-eureka-aoa-128") {
			t.Errorf("alt IDs = %v, id %s", e.AltIDs, e.ID)
		}

		return
	}

	t.Error("no FAQ entry")
}

func TestParseRulebookErrata(t *testing.T) {
	t.Parallel()

	md := "# ERRATA\n\nIntro.\n\n## GENERAL ERRATA\n\nGroup intro.\n\n### Fight Abilities\n\n" +
		"Fight text.\n\n### Reap Abilities\n\nReap text.\n\n" +
		"The following sections provide answers to frequently asked questions.\n\n" +
		"# GENERAL FAQ\n\nFAQ intro.\n\n## Alpha\n\n> Q?\n\nA.\n"

	var errata []rawEntry

	for _, e := range parseRulebook(md) {
		if e.kind == KindErrata {
			errata = append(errata, e)
		}
	}

	if len(errata) != 2 || errata[0].title != "Fight Abilities" ||
		errata[1].title != "Reap Abilities" {
		t.Fatalf("errata = %+v", errata)
	}

	if strings.TrimSpace(errata[1].body) != "Reap text." {
		t.Errorf("last errata body = %q", errata[1].body)
	}
}

func TestGalleryOrder(t *testing.T) {
	t.Parallel()

	type c struct{ house, title string }

	list := []c{
		{"", "Houseless"}, {"untamed", "Anger"}, {"darkness", "Dark"},
		{"brobnar", "zeta"}, {"brobnar", "Alpha"},
	}
	slices.SortFunc(
		list,
		func(a, b c) int { return GalleryOrder(a.house, a.title, b.house, b.title) },
	)

	want := []c{
		{"brobnar", "Alpha"}, {"brobnar", "zeta"}, {"untamed", "Anger"},
		{"darkness", "Dark"}, {"", "Houseless"},
	}
	if !slices.Equal(list, want) {
		t.Errorf("order = %v", list)
	}
}

func TestRecordsPageAliases(t *testing.T) {
	t.Parallel()

	rule := ruling(
		rulings.KindRule,
		"mrb-glossary:Constant Abilities",
		"Constant Abilities",
		"Always on.",
	)
	rule.ID = "c1"

	got := Records([]rulings.Ruling{rule})

	if r := got[rulings.NormTitle("Constant ability")]; r.ID != "c1" {
		t.Errorf("the redirect Constant ability = %+v, want c1", r)
	}

	if _, ok := got[rulings.NormTitle("Control")]; ok {
		t.Error("an alias of a missing record has a record")
	}
}

func TestParseRulebookInlineRule(t *testing.T) {
	t.Parallel()

	md := "# GLOSSARY\n\n## FIRST PLAYER\n\nOne player goes first.\n\n" +
		"First Turn Rule: During the first turn, play one card.\n\n## FLANK\n\nThe ends.\n"

	var got []string
	for _, e := range parseRulebook(md) {
		got = append(got, e.title+"|"+e.body)
	}

	want := []string{
		"First Player|One player goes first.\n\nFirst Turn Rule: During the first turn, play one card.\n",
		"First Turn Rule|During the first turn, play one card.\n",
		"Flank|The ends.\n",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("entries =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestRulingHTMLFootnote(t *testing.T) {
	t.Parallel()

	h, err := RulingHTML(rulings.KindRule, rulings.Content{
		Question: "Accolade",
		Answer:   "A badge.<ref>https://keyforging.com/deck-accolades/</ref>\n\n<references />",
	}, Cards{})
	if err != nil {
		t.Fatal(err)
	}

	s := string(h)
	if !strings.Contains(s, `class="footnote-ref"`) || strings.Contains(s, `id="fn:`) ||
		!strings.Contains(s, `<a href="https://keyforging.com/deck-accolades/">`) ||
		strings.Contains(s, "badge.https") {
		t.Errorf("RulingHTML = %s", s)
	}
}
