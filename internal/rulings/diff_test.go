package rulings

import (
	"slices"
	"testing"
)

func TestDiff(t *testing.T) {
	got := Diff("Anger readies a creature.", "Anger readies and fights with a creature.")
	want := []DiffPart{
		{DiffSame, "Anger readies "},
		{DiffInsert, "and fights with "},
		{DiffSame, "a creature."},
	}

	if !slices.Equal(got, want) {
		t.Errorf("insert: %+v", got)
	}

	got = Diff("It steals 1 Æmber.", "It steals 2 Æmber.")
	want = []DiffPart{
		{DiffSame, "It steals "},
		{DiffDelete, "1 "},
		{DiffInsert, "2 "},
		{DiffSame, "Æmber."},
	}

	if !slices.Equal(got, want) {
		t.Errorf("replace: %+v", got)
	}

	if d := Diff("Same text.", "Same text."); Changed(d) || len(d) != 1 {
		t.Errorf("same: %+v", d)
	}

	if d := Diff("", "New."); !slices.Equal(d, []DiffPart{{DiffInsert, "New."}}) {
		t.Errorf("from empty: %+v", d)
	}
}
