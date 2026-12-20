package rulings

import (
	"slices"
	"testing"
)

func TestAlignBlocks(t *testing.T) {
	b := func(text string) RuleData { return RuleData{Text: text} }
	old := []RuleData{b("A?//1."), b("B?//2."), b("C?//3."), b("D?//4.")}

	cases := []struct {
		name string
		new  []RuleData
		want []int
	}{
		{"same", old, []int{0, 1, 2, 3}},
		{"removed", []RuleData{b("A?//1."), b("C?//3."), b("D?//4.")}, []int{0, 2, 3}},
		{"inserted", []RuleData{b("A?//1."), b("X?//9."), b("B?//2."), b("C?//3."), b("D?//4.")},
			[]int{0, -1, 1, 2, 3}},
		{
			"edited",
			[]RuleData{b("A?//1."), b("B?//two."), b("C?//3."), b("D?//4.")},
			[]int{0, 1, 2, 3},
		},
		{
			"removed and edited",
			[]RuleData{b("A?//1."), b("C?//three."), b("D?//4.")},
			[]int{0, 2, 3},
		},
		{"appended", append(slices.Clone(old), b("E?//5.")), []int{0, 1, 2, 3, -1}},
		{
			"moved",
			[]RuleData{b("D?//4."), b("A?//1."), b("B?//2."), b("C?//3.")},
			[]int{3, 0, 1, 2},
		},
		{
			"moved and edited",
			[]RuleData{b("B?//2."), b("C?//3."), b("D?//4."), b("A?//one.")},
			[]int{1, 2, 3, 0},
		},
	}

	for _, tc := range cases {
		if got := AlignBlocks(old, tc.new); !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}
