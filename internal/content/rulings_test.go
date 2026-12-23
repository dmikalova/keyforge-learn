package content

import (
	"slices"
	"strings"
	"testing"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

func ruling(kind, key, q, a string) rulings.Ruling {
	return rulings.Ruling{Kind: kind, ImportKey: key, Latest: rulings.Revision{
		Content: rulings.Content{Question: q, Answer: a},
	}}
}

func TestFromRulings(t *testing.T) {
	if es, err := FromRulings(
		[]rulings.Ruling{ruling(rulings.KindFAQ, "mrb-faq:1", "Q?", "A.")},
		Cards{},
	); es != nil ||
		err != nil {
		t.Fatalf("no rules = %v %v", es, err)
	}

	exhausted := ruling(
		rulings.KindRule,
		"mrb-glossary:Exhausted",
		"Exhausted",
		"See [[Ready and Exhausted]].",
	)
	exhausted.MBRHeading = "Exhaust, Exhausted"
	alphaFAQ := ruling(
		rulings.KindFAQ,
		"mrb-faq:2",
		"Can I play [[Mimicry]]?",
		"No, [[Alpha]] stops it.",
	)
	alphaFAQ.MBRHeading, alphaFAQ.MBRSection = "Alpha", rulings.SectionGeneral
	tolas := ruling(rulings.KindFAQ, "mrb-faq:3", "Does [[Tolas]] trigger?", "Yes.")
	tolas.MBRHeading, tolas.MBRSection = "Timing", rulings.SectionGeneral
	tolas.Latest.Cards = []string{"tolas"}
	ffg := ruling(rulings.KindRuling, "ffg-ruling:1", "Who wins?", "The owner.")
	ffg.Latest.Cards = []string{"tolas"}
	comment := ruling(
		rulings.KindCommentary,
		"community-commentary:1",
		"",
		"Tolas is fun to play with many creatures around.",
	)
	comment.Latest.Cards = []string{"tolas"}
	comment.Latest.AASource = "[[Alpha]]•[[Crucible_Cast#Episode_4|Crucible Cast 4]]"

	list := []rulings.Ruling{
		comment,
		ffg,
		tolas,
		alphaFAQ,
		ruling(rulings.KindRule, "mrb-glossary:Alpha", "Alpha", "Play it first. See [[Assault]]."),
		ruling(rulings.KindRule, "mrb-glossary:Assault (X)", "Assault (X)", "Deal X damage."),
		exhausted,
		ruling(
			rulings.KindTiming,
			"timing-chart:Timing Chart",
			"Timing Chart",
			"==Forge==\n#Forge.",
		),
		ruling(rulings.KindQuick, "getting-started:2", "Second?", "Two."),
		ruling(rulings.KindQuick, "getting-started:1", "First?", "One."),
	}
	title := func(id string) string {
		if id == "tolas" {
			return "Tolas"
		}

		return ""
	}

	es, err := FromRulings(list, Cards{
		Card: func(id string) (string, string, bool) {
			return title(id), "https://img/" + id + ".webp", title(id) != ""
		},
		ID: func(t string) string {
			if t == "Tolas" {
				return "tolas"
			}

			return ""
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	var got []string
	for _, e := range es {
		got = append(got, e.Kind+"|"+e.ID+"|"+e.Title+"|"+strings.Join(e.AltIDs, ","))
	}

	want := []string{
		"Getting started|first|First?|",
		"Getting started|second|Second?|",
		"MRB Glossary|alpha|Alpha|",
		"MRB Glossary|assault-x|Assault (X)|",
		"MRB Glossary|exhausted|Exhausted|exhaust-exhausted",
		"MRB General FAQ|can-i-play-mimicry|Can I play Mimicry?|alpha",
		"MRB General FAQ|does-tolas-trigger|Does Tolas trigger?|timing",
		"FFG Ruling|tolas|Tolas|",
		"Community Commentary|tolas-2|Tolas|",
		"Timing Chart|timing-chart|Timing Chart|",
	}
	if !slices.Equal(got, want) {
		t.Errorf("entries =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	byID := map[string]Entry{}
	for _, e := range es {
		byID[e.ID] = e
	}

	for id, part := range map[string]string{
		"alpha":              `<a href="#assault-x">Assault</a>`,
		"can-i-play-mimicry": `<a href="#alpha">Alpha</a>`,
		"exhausted":          `<a href="/?q=Ready+and+Exhausted">`,
		"does-tolas-trigger": `<a href="/?q=Tolas" data-mk-peek="https://gallery.keyforge.cards/peek/tolas" data-mk-peek-touch="tap">Tolas</a>`,
		"tolas":              "<p>The owner.</p>",
		"tolas-2": `<em>Source: <a href="#alpha">Alpha</a> • ` +
			`<a href="https://www.archonarcana.com/wiki/Crucible_Cast#Episode_4">Crucible Cast 4<span class="mk-ext" aria-hidden="true"></span></a></em>`,
	} {
		if !strings.Contains(string(byID[id].HTML), part) {
			t.Errorf("%s = %s, want %s", id, byID[id].HTML, part)
		}
	}

	if c := byID["tolas"].Cards; len(c) != 1 || c[0].Image != "https://img/tolas.webp" {
		t.Errorf("tolas cards = %+v", c)
	}

	if c := byID["alpha"].Cards; len(c) != 0 {
		t.Errorf("a rule without cards has the cards %+v", c)
	}

	if byID["does-tolas-trigger"].Aliases != "Timing" {
		t.Errorf("FAQ aliases = %q, want the rulebook heading", byID["does-tolas-trigger"].Aliases)
	}

	if !strings.Contains(byID["exhausted"].Aliases, "tap") {
		t.Errorf("exhausted aliases = %q", byID["exhausted"].Aliases)
	}
}

func TestRulebookEntriesErrata(t *testing.T) {
	mbr, _, err := RulebookEntries()
	if err != nil {
		t.Fatal(err)
	}

	n := 0
	titles := map[string]bool{}

	for _, e := range mbr {
		if e.Kind == rulings.KindErrata {
			n++
			titles[e.Title] = true
		}
	}

	// The rulebook has 2 general errata and 37 card errata on PDF pages 27 to 29.
	if n != 39 {
		t.Errorf("errata = %d, want 39", n)
	}

	for _, want := range []string{"Offering to Kiligog", "Library Access", "Reap Abilities"} {
		if !titles[want] {
			t.Errorf("no errata %q in %v", want, titles)
		}
	}
}

func TestFromRulingsRecordSource(t *testing.T) {
	const id = "8b7ec25c-cce8-4fa7-a2f3-42411dfa09dc"

	mp := ruling(
		rulings.KindRule,
		"mrb-glossary:Most Powerful",
		"Most Powerful",
		"The highest power.",
	)
	mp.ID = id
	com := ruling(
		rulings.KindCommentary,
		"community-commentary:16",
		"",
		"Ties are all most powerful.",
	)
	com.EntryTitle = "Most Powerful"
	com.Latest.AASource = rulings.RecordSource(id, "Most Powerful") + "•" +
		rulings.RecordSource("00000000-0000-0000-0000-000000000000", "Gone FAQ")

	es, err := FromRulings([]rulings.Ruling{mp, com}, Cards{})
	if err != nil {
		t.Fatal(err)
	}

	var html string

	for _, e := range es {
		if e.Kind == KindCommentary {
			if e.Title != "Most Powerful" || e.ID != "most-powerful-2" {
				t.Errorf("commentary entry = %s %s", e.ID, e.Title)
			}

			html = string(e.HTML)
		}
	}

	if !strings.Contains(html, `<a href="#most-powerful">Most Powerful</a>`) ||
		!strings.Contains(html, "Gone FAQ") || strings.Contains(html, "record:") {
		t.Errorf("commentary HTML = %s", html)
	}
}
