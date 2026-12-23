package rulings

import "testing"

func TestSimilarity(t *testing.T) {
	cases := []struct {
		a, b string
		min  float64
		max  float64
	}{
		{"Does [[Troll]] heal?", "does troll heal", 1, 1},
		{
			"If Drecker's neighbor is dealt damage, Drecker takes the damage after armor.",
			"When the neighbor of [[Drecker]] is dealt damage, Drecker takes the damage after armor.",
			SimilarAt,
			1,
		},
		{"Yes.", "Each creature gains skirmish this turn.", 0, 0.2},
	}

	for _, tc := range cases {
		if got := Similarity(tc.a, tc.b); got < tc.min || got > tc.max {
			t.Errorf(
				"Similarity(%q, %q) = %.2f, want %.2f to %.2f",
				tc.a,
				tc.b,
				got,
				tc.min,
				tc.max,
			)
		}
	}
}

func TestFind(t *testing.T) {
	list := []Ruling{
		{
			ID:        "a",
			ImportKey: "community-commentary:85",
			Latest:    Revision{Content: Content{Answer: "Drecker takes the damage after armor."}},
		},
		{
			ID:        "b",
			ImportKey: "mrb-glossary:Lasting effects",
			Latest:    Revision{Content: Content{Question: "Does [[Troll]] heal?", Answer: "Yes."}},
		},
		{
			ID:        "d",
			ImportKey: "community-commentary:12",
			Latest: Revision{Content: Content{
				Answer: "Lasting effects end at the end of the turn, a short text.",
			}},
		},
		{
			ID: "c",
			Latest: Revision{
				Content: Content{
					Answer:  "Troll heals 3 damage, then more text here.",
					AAPages: "•Troll•",
				},
			},
		},
	}

	ids := func(rs []Ruling) string {
		s := ""
		for i := range rs {
			r := &rs[i]

			s += r.ID
		}

		return s
	}

	cases := map[string]string{
		"community-commentary:85":      "a",
		"AA-Commentary:85":             "a",
		"mrb-glossary:lasting-effects": "b",
		"mrb-glossary:Lasting_effects": "b",
		"mrb-glossary:lasting":         "b",
		"community-commentary:8":       "a",
		"troll heal":                   "bc",
		"drec armo":                    "a",
		"lasting-effects":              "bd",
		"Lasting Effects":              "bd",
		"lasting-eff":                  "bd",
		"effects troll":                "",
		"85":                           "a",
		"nothing here":                 "",
		"":                             "",
	}
	// The key match comes first even when the limit leaves no room for the
	// text matches.
	if got := ids(Find(list, "lasting effects", 1)); got != "b" {
		t.Errorf("Find(lasting effects, 1) = %q, want b", got)
	}

	for q, want := range cases {
		if got := ids(Find(list, q, 5)); got != want {
			t.Errorf("Find(%q) = %q, want %q", q, got, want)
		}
	}
}
