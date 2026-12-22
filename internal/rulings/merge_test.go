package rulings

import "testing"

func TestMergeSources(t *testing.T) {
	cases := []struct{ a, b, want string }{
		{"", "[[Scrap]]", "[[Scrap]]"},
		{"[[Scrap]]", "", "[[Scrap]]"},
		{
			"[[Scrap]]",
			"[[scrap]]•[https://x.test/59 Issue 59]",
			"[[Scrap]]•[https://x.test/59 Issue 59]",
		},
		{
			"[https://x.test/59 Issue #59]",
			"[https://x.test/59/ Bad Penny Press 59]",
			"[https://x.test/59 Issue #59]",
		},
		{"Rulebook", "Rulebook, [[Ward]]", "Rulebook•[[Ward]]"},
	}

	for _, tc := range cases {
		if got := MergeSources(tc.a, tc.b); got != tc.want {
			t.Errorf("MergeSources(%q, %q) = %q, want %q", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestMergedContent(t *testing.T) {
	orig := Content{
		Answer:   "Old.",
		AAType:   "Commentary",
		AASource: "[[Scrap]]",
		DateRaw:  "2024-01-01",
	}
	dup := Content{
		Question: "Does it?",
		Answer:   "Yes.",
		AASource: "[https://x.test/1 Issue 1]",
		DateRaw:  "2025-01-01",
	}

	// A commentary original without a question takes the question of the duplicate.
	both := Ending{MergeSources: true}
	textOnly := Ending{}

	got := mergedContent(orig, dup, both)
	if got.Question != "Does it?" || got.Answer != "Yes." ||
		got.AASource != "[[Scrap]]•[https://x.test/1 Issue 1]" || got.DateRaw != "2024-01-01" {
		t.Errorf("merged = %+v", got)
	}

	// A duplicate without a question keeps the question of the original.
	orig.Question = "Can I?"
	dup.Question = ""

	if got = mergedContent(
		orig,
		dup,
		textOnly,
	); got.Question != "Can I?" ||
		got.AASource != "[[Scrap]]" {
		t.Errorf("merged without sources = %+v", got)
	}

	// An idea without an answer keeps the answer of the original.
	if got = mergedContent(
		orig,
		Content{Question: "New?"},
		textOnly,
	); got.Answer != "Old." ||
		got.Question != "New?" {
		t.Errorf("merged idea = %+v", got)
	}

	// A merge of the sources only keeps the text of the original.
	if got = mergedContent(
		orig,
		dup,
		Ending{KeepQuestion: true, KeepAnswer: true, MergeSources: true},
	); got.Question != "Can I?" || got.Answer != "Old." ||
		got.AASource != "[[Scrap]]•[https://x.test/1 Issue 1]" {
		t.Errorf("merged sources only = %+v", got)
	}

	// The answer of the duplicate with the question of the original.
	if got = mergedContent(orig, dup, Ending{KeepQuestion: true}); got.Question != "Can I?" ||
		got.Answer != dup.Answer {
		t.Errorf("merged answer only = %+v", got)
	}
}
