package rulings

import "testing"

func TestPlain(t *testing.T) {
	cases := map[string]string{
		"Play [[Anger]] on [[Bad Penny|Penny]].":                     "Play Anger on Penny.",
		"Gain 2{{Aember}}.":                                          "Gain 2Æ.",
		"Bonus: 1{{Damage}} and 1{{Draw}}.":                          "Bonus: 1 damage and 1 draw.",
		"A [[Destroyed|“'''Destroyed:'''”]] ability.":                "A “Destroyed:” ability.",
		"See [https://x.y/z Reddit Thread] or [https://a.b].":        "See Reddit Thread (https://x.y/z) or https://a.b.",
		"One<br>two<p>three</p>":                                     "One\ntwo\nthree",
		"<small>note</small> on {{House No Bg|House=Anomaly}} cards": "note on Anomaly cards",
	}

	for in, want := range cases {
		if got := Plain(in); got != want {
			t.Errorf("Plain(%q) = %q, want %q", in, got, want)
		}
	}
}
