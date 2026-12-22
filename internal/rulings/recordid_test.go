package rulings

import "testing"

func TestRecordID(t *testing.T) {
	for _, tc := range []struct{ key, want string }{
		{"aa-glossary:Ward", "mrb-glossary:Ward"},
		{"kfc-rule:alpha", "mrb-glossary:alpha"},
		{"mbr-errata:library-access", "mrb-errata:library-access"},
		{"aa-faq:12", "mrb-faq:12"},
		{"aa-faq:gone:abc", "mrb-faq:gone:abc"},
		{"aa-commentary:16", "community-commentary:16"},
		{"aa-ffg:3", "ffg-ruling:3"},
		{"kfc-quick:2", "getting-started:2"},
		{"aa-glossary:Timing Chart", "timing-chart:Timing Chart"},
		{"mrb-faq:12", "mrb-faq:12"},
		{"sheet:55", "sheet:55"},
		{"", ""},
	} {
		if got := RecordID(tc.key); got != tc.want {
			t.Errorf("RecordID(%s) = %q, want %q", tc.key, got, tc.want)
		}
	}
}

func TestAAKey(t *testing.T) {
	for _, tc := range []struct{ record, aa string }{
		{"mrb-faq:12", "aa-faq:12"},
		{"community-commentary:16", "aa-commentary:16"},
		{"ffg-ruling:3", "aa-ffg:3"},
		{"mrb-glossary:Ward", "aa-glossary:Ward"},
		{"timing-chart:Timing Chart", "aa-glossary:Timing Chart"},
		{"sheet:55", "sheet:55"},
	} {
		if got := AAKey(tc.record); got != tc.aa {
			t.Errorf("AAKey(%s) = %q, want %q", tc.record, got, tc.aa)
		}

		if got := FromAAKey(tc.aa); got != tc.record {
			t.Errorf("FromAAKey(%s) = %q, want %q", tc.aa, got, tc.record)
		}
	}
}
