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
		{"mrb-glossary:ward", "aa-glossary:ward"},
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

// TestGlossaryRecordKeys checks that a glossary page title becomes a slug
// record key, the same from the title, the page and an Archon Arcana key.
func TestGlossaryRecordKeys(t *testing.T) {
	for _, tc := range []struct{ title, key string }{
		{"Ward", "mrb-glossary:ward"},
		{"Lasting Effects", "mrb-glossary:lasting-effects"},
		{`"Lose" vs. "Gain"`, "mrb-glossary:lose-vs-gain"},
		{"Æmber", "mrb-glossary:æmber"},
		{"Before/After Fight", "mrb-glossary:before-after-fight"},
		{TimingChart, "timing-chart:timing-chart"},
	} {
		if got := GlossaryRecord(tc.title); got != tc.key {
			t.Errorf("GlossaryRecord(%s) = %q, want %q", tc.title, got, tc.key)
		}

		if got := PageRecordKey(PageGlossary + ":" + tc.title); got != tc.key {
			t.Errorf("PageRecordKey(%s) = %q, want %q", tc.title, got, tc.key)
		}

		if got := FromAAKey(PageGlossary + ":" + tc.title); got != tc.key {
			t.Errorf("FromAAKey(%s) = %q, want %q", tc.title, got, tc.key)
		}
	}

	if got := PageRecordKey(PageFAQ); got != "" {
		t.Errorf("PageRecordKey(%s) = %q, want none", PageFAQ, got)
	}
}

func TestKeySlug(t *testing.T) {
	for _, tc := range []struct{ key, want string }{
		{"mrb-glossary:Lasting effects", "mrb-glossary:lasting-effects"},
		{" MRB-FAQ:12 ", "mrb-faq:12"},
		{"mrb-faq:12:gone:3f2a-9c", "mrb-faq:12:gone:3f2a-9c"},
		{"community-commentary:", "community-commentary:"},
		{"lasting  _effects!", "lasting-effects"},
		{"%", ""},
	} {
		if got := KeySlug(tc.key); got != tc.want {
			t.Errorf("KeySlug(%q) = %q, want %q", tc.key, got, tc.want)
		}
	}
}
