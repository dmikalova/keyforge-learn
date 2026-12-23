package rulings

import (
	"testing"
)

func TestGlossaryImports(t *testing.T) {
	pages := []GlossaryPage{
		{
			Title: "Exhausted",
			Text:  "An exhausted card cannot be used.\n\n{{RulesVersion}}\n{{RulesQuery}}\n[[Category:Glossary]]\n{{SEO}}",
		},
		{
			Title: "Fight",
			Text:  "Choose a creature and fight a completely different thing on the wiki.",
		},
		{Title: TimingChart, Text: "__NOTOC__\n==Forge a Key==\n# Forge."},
		{Title: "Accolade", Text: "An accolade."},
		{Title: "Turn", Text: "A turn has five steps."},
	}
	mbr := []MBREntry{
		{
			ID:    "exhaust-exhausted",
			Title: "Exhaust, Exhausted",
			Kind:  KindRule,
			Body:  "An exhausted card cannot be used.\n",
		},
		{
			ID:    "fight",
			Title: "Fight",
			Kind:  KindRule,
			Body:  "When you **fight**, the creatures deal damage to each other.\n",
		},
		{ID: "turn-sequence", Title: "Turn Sequence", Kind: KindRule, Body: "- Forge\n- Choose\n"},
		{
			ID:    "attack",
			Title: "Attack, Attacker, Attacking",
			Kind:  KindRule,
			Body:  "See [Fight](/glossary#fight).\n",
		},
		{
			ID:    "turn",
			Title: "Turn Order",
			Kind:  KindRule,
			Body:  "See [Turn Sequence](/learn/your-turn).\n",
		},
		{
			ID:    "nowhere",
			Title: "Nowhere",
			Kind:  KindRule,
			Body:  "See [Somewhere](/glossary#somewhere).\n",
		},
		{
			ID:    "timing-chart",
			Title: "Timing Chart",
			Kind:  KindTiming,
			Body:  "## Forge a Key\n\n1. Forge.\n",
		},
	}
	quick := []MBREntry{
		{
			Title: "Can I?",
			Kind:  KindQuick,
			Body:  "No. See [Exhaust](/glossary#exhaust-exhausted).\n",
		},
	}

	got := map[string]Imported{}
	for _, im := range GlossaryImports(pages, mbr, quick) {
		got[im.ImportKey] = im
	}

	if len(got) != 10 {
		t.Fatalf("imports = %d: %v", len(got), got)
	}

	ex := got["mrb-glossary:exhausted"]
	if ex.Kind != KindRule || ex.Status != StatusPublished ||
		ex.MBRHeading != "Exhaust, Exhausted" ||
		ex.Revision.Question != "Exhausted" ||
		ex.Revision.Answer != "An exhausted card cannot be used." {
		t.Errorf("Exhausted = %+v", ex)
	}

	fight := got["mrb-glossary:fight"]
	if fight.Status != StatusDraft || fight.Origin.Title != MBRVersion+": Fight" ||
		fight.Origin.Text != "When you fight, the creatures deal damage to each other." {
		t.Errorf("Fight = %+v", fight)
	}

	if tc := got["timing-chart:timing-chart"]; tc.Kind != KindTiming ||
		tc.Status != StatusPublished ||
		tc.Revision.Answer != "==Forge a Key==\n# Forge." {
		t.Errorf("timing chart = %+v", tc)
	}

	if ac := got["mrb-glossary:accolade"]; ac.MBRHeading != "" || ac.Status != StatusPublished {
		t.Errorf("Accolade = %+v", ac)
	}

	if ts := got["mrb-glossary:turn-sequence"]; ts.Kind != KindRule ||
		ts.Revision.Answer != "* Forge\n* Choose" {
		t.Errorf("turn sequence = %+v", ts)
	}

	for key, want := range map[string]string{
		"mrb-glossary:attack":     "See [[Fight]].",
		"mrb-glossary:turn-order": "See [[Turn|Turn Sequence]].",
		"mrb-glossary:turn":       "A turn has five steps.",
		"mrb-glossary:nowhere":    "See [[Somewhere]].",
	} {
		if a := got[key].Revision.Answer; a != want {
			t.Errorf("%s = %q, want %q", key, a, want)
		}
	}

	if q := got["getting-started:1"]; q.Kind != KindQuick || q.Authority != AuthorityCommunity ||
		q.Revision.Answer != "No. See [[Exhaust]]." {
		t.Errorf("quick = %+v", q)
	}
}

func TestSetFAQHeadings(t *testing.T) {
	qs := MBRQuestions([]MBREntry{
		{
			Title:   "Timing",
			Kind:    KindFAQ,
			Section: SectionGeneral,
			Body:    "> If I play Masterplan, when does it resolve?\n\nLater.\n",
		},
		{
			Title:   "Tolas",
			Kind:    KindFAQ,
			Section: SectionCard,
			Body:    "> Who gains the Æmber from Tolas?\n\nThe owner.\n",
		},
	})
	ims := []Imported{
		{Kind: KindFAQ, Revision: Content{Question: "Who gains the Æmber from [[Tolas]]?"}},
		{
			Kind:     KindFAQ,
			Revision: Content{Question: "Something the rulebook never asked about cards"},
		},
		{
			Kind:     KindCommentary,
			Revision: Content{Question: "If I play Masterplan, when does it resolve?"},
		},
	}
	SetFAQHeadings(ims, qs)

	if ims[0].MBRHeading != "Tolas" || ims[0].MBRSection != SectionCard {
		t.Errorf("Tolas = %q %q", ims[0].MBRHeading, ims[0].MBRSection)
	}

	if ims[1].MBRHeading != "" || ims[2].MBRHeading != "" {
		t.Errorf("unmatched = %+v %+v", ims[1], ims[2])
	}
}

func TestWikiFromMarkdown(t *testing.T) {
	in := "### Steps\n\n- *one* step\n1. **two**\n\nSee [Fight](/glossary#fight), [AA](https://example.com/x) " +
		"and [guide](/learn/setup).\n<kf-icon name=\"x\"></kf-icon>\n"
	want := "=== Steps ===\n\n* ''one'' step\n# '''two'''\n\nSee [[Fight]], [https://example.com/x AA] and guide."

	if got := WikiFromMarkdown(in); got != want {
		t.Errorf("WikiFromMarkdown =\n%q\nwant\n%q", got, want)
	}
}

func TestIsCrossRef(t *testing.T) {
	for answer, want := range map[string]bool{
		"See [[Fight]].":                      true,
		"See [[Turn|Turn Sequence]].\n":       true,
		"See [[Fight]]. It deals damage.":     false,
		"See [[Fight]] and [[Turn]].":         false,
		"A creature fights. See [[Fight]].":   false,
		"See [https://example.com/ Example].": false,
	} {
		if got := IsCrossRef(answer); got != want {
			t.Errorf("IsCrossRef(%q) = %v, want %v", answer, got, want)
		}
	}
}

func TestGlossaryImportsErrata(t *testing.T) {
	t.Parallel()

	mbr := []MBREntry{{
		ID: "fight-abilities", Title: "Fight Abilities", Kind: KindErrata,
		Body: "All abilities that begin with \"Fight:\" should read \"After Fight:\".\n",
	}}

	got := GlossaryImports(nil, mbr, nil)
	if len(got) != 1 {
		t.Fatalf("imports = %+v", got)
	}

	im := got[0]
	if im.ImportKey != KeyErrata+":fight-abilities" || im.Kind != KindErrata ||
		im.Authority != AuthorityMBR || im.Status != StatusPublished ||
		im.Revision.Question != "Fight Abilities" || !im.Seed {
		t.Errorf("errata import = %+v", im)
	}
}
