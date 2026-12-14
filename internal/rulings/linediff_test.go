package rulings

import (
	"strings"
	"testing"
)

func TestLineDiff(t *testing.T) {
	a := "a\nb\nc\nd\ne\nf\ng\nh"
	b := "a\nb\nC\nd\ne\nf\ng\nh\ni"

	if got := LineDiff(a, a, 1); len(got) != 0 {
		t.Fatalf("equal texts: %+v", got)
	}

	got := LineDiff(a, b, 1)
	if len(got) != 2 {
		t.Fatalf("hunks %+v", got)
	}

	var ops []string
	for _, l := range got[0] {
		ops = append(ops, l.Op+l.Text)
	}

	if strings.Join(ops, " ") != "=b -c +C =d" || got[0][1].Old != 3 || got[0][2].New != 3 {
		t.Errorf("first hunk %+v", got[0])
	}

	if last := got[1][len(got[1])-1]; last.Op != DiffInsert || last.Text != "i" || last.New != 9 {
		t.Errorf("second hunk %+v", got[1])
	}
}
