package rulings

import (
	"slices"
	"testing"
)

func TestSourceWiki(t *testing.T) {
	t.Parallel()

	const bpp = "[https://badpennypress.substack.com/p/issue-34 " +
		"Bad Penny Press: Issue #34 (2023-09-11)]"

	for _, tc := range []struct{ typed, wiki string }{
		{
			"Upgrades,Bad Penny Press: Issue #34 (2023-09-11) " +
				"(https://badpennypress.substack.com/p/issue-34)",
			"Upgrades•" + bpp,
		},
		{"Upgrades • " + bpp, "Upgrades•" + bpp},
		{"[[Lasting effects]]•[[Magda the Rat]]", "[[Lasting effects]]•[[Magda the Rat]]"},
		{"https://x.example/1", "[https://x.example/1]"},
		{"[https://x.example/1 One, two]", "[https://x.example/1 One, two]"},
		{" ", ""},
	} {
		if got := SourceWiki(tc.typed); got != tc.wiki {
			t.Errorf("SourceWiki(%q) = %q, want %q", tc.typed, got, tc.wiki)
		}

		if got := SourceWiki(SourceText(tc.wiki)); got != tc.wiki {
			t.Errorf("round trip of %q = %q", tc.wiki, got)
		}
	}
}

func TestSourceLinks(t *testing.T) {
	t.Parallel()

	got := SourceLinks("[[Upgrades]]•[https://x.example/34 Issue #34]•Rulebook")
	want := []SourceLink{
		{Title: "Upgrades"}, {Title: "Issue #34", URL: "https://x.example/34"}, {Title: "Rulebook"},
	}

	if !slices.Equal(got, want) {
		t.Errorf("SourceLinks = %+v", got)
	}
}

func TestWithoutSetRefs(t *testing.T) {
	t.Parallel()

	for in, want := range map[string]string{
		"Can Rock-Hurling Giant’s (CotA 44) ability fire?": "Can Rock-Hurling Giant’s ability fire?",
		"Use Firespitter (COTA 032) and Tolas (WC 103).":   "Use Firespitter and Tolas.",
		"In the choose a house phase (Step 2), draw.":      "In the choose a house phase (Step 2), draw.",
		"Dreamcall (DM 258) and Unity Prism (PV 073)":      "Dreamcall and Unity Prism",
	} {
		if got := WithoutSetRefs(in); got != want {
			t.Errorf("WithoutSetRefs(%q) = %q", in, got)
		}
	}
}

func TestSourceRefs(t *testing.T) {
	t.Parallel()

	got := SourceRefs("[[Upgrades]]•[[Elusive|the rule]]•[https://x.example/34 Issue #34]•Rulebook")
	want := []SourceRef{
		{Page: "Upgrades", Text: "Upgrades", Raw: "[[Upgrades]]"},
		{Page: "Elusive", Text: "the rule", Raw: "[[Elusive|the rule]]"},
		{URL: "https://x.example/34", Text: "Issue #34", Raw: "[https://x.example/34 Issue #34]"},
		{Text: "Rulebook", Raw: "Rulebook"},
	}

	if !slices.Equal(got, want) {
		t.Errorf("SourceRefs = %+v", got)
	}
}
