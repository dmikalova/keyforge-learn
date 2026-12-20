package rulings

import (
	"slices"
	"testing"
)

func TestRulebookDefects(t *testing.T) {
	md := `<!--
a
-->
# GLOSSARY

a

## ARCHON POWER

Archon Power cards are never shuffled into a deck and cannot be added to the active

player's hand.

Some creatures have an armor value.

- a list item ends open

with a lower case paragraph after it.
`
	entries := []MBREntry{
		{Title: "Archon Power", Kind: KindRule},
		{Title: "Exhaust, Exhausted", Kind: KindRule},
	}

	got := RulebookDefects(md, entries, []string{"Archon Power", "Armor", "Exhausted"})

	want := []RulebookDefect{
		{Line: 6, Kind: DefectStray, Text: "a"},
		{Line: 10, Kind: DefectSplit, Text: "…cannot be added to the active ¶ player's hand."},
		{Kind: DefectNoHeading, Text: "Armor"},
	}

	if !slices.Equal(got, want) {
		t.Errorf("got %v", got)
	}
}

func TestRulebookChanges(t *testing.T) {
	old := []MBREntry{
		{Title: "Armor", Kind: KindRule, Body: "Armor  prevents damage."},
		{Title: "Ward", Kind: KindRule, Body: "Ward stops it."},
		{Title: "Gone", Kind: KindRule, Body: "Old."},
		{Title: "Can I?", Kind: KindFAQ, Body: "Yes."},
	}
	cur := []MBREntry{
		{Title: "ARMOR", Kind: KindRule, Body: "Armor prevents damage."},
		{Title: "Ward", Kind: KindRule, Body: "Ward stops **all** of it."},
		{Title: "Splash", Kind: KindRule, Body: "New rule."},
		{Title: "Can I?", Kind: KindFAQ, Body: "No."},
	}

	f := RulebookChanges("rulebook v18.5", old, cur)
	if probs := f.Check(); len(probs) > 0 {
		t.Fatalf("problems %q", probs)
	}

	var got []string
	for _, p := range f.Proposals {
		got = append(got, p.Change+" "+p.Ruling+p.Question+" "+p.Answer)
	}

	want := []string{
		"wording mbr:Ward Ward stops '''all''' of it.",
		"new Splash New rule.",
		"flag mbr:Gone ",
	}

	if !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
}
