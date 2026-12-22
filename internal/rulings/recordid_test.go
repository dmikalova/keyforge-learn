package rulings

import "testing"

func TestRecordID(t *testing.T) {
	for _, tc := range []struct{ kind, key, want string }{
		{KindRule, "aa-glossary:Ward", "mrb-glossary:Ward"},
		{KindRule, "kfc-rule:alpha", "mrb-glossary:alpha"},
		{KindErrata, "mbr-errata:library-access", "mrb-errata:library-access"},
		{KindFAQ, "aa-faq:12", "mrb-faq:12"},
		{KindCommentary, "aa-commentary:16", "community-commentary:16"},
		{KindRuling, "aa-ffg:3", "ffg-ruling:3"},
		{KindQuick, "kfc-quick:2", "getting-started:2"},
		{KindTiming, "aa-glossary:Timing Chart", "timing-chart:Timing Chart"},
		{KindCommentary, "sheet:55", "sheet:55"},
		{KindFAQ, "", ""},
	} {
		if got := RecordID(tc.kind, tc.key); got != tc.want {
			t.Errorf("RecordID(%s, %s) = %q, want %q", tc.kind, tc.key, got, tc.want)
		}
	}
}
