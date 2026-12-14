package rulings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseBPP(t *testing.T) {
	md := strings.Join([]string{
		"# Bad Penny Press",
		"## Bad Penny Press Issue #1",
		"Test issue.",
		"## Issue #2 (2023-01-30)",
		"Source: <https://example.com/2>",
		"",
		"**Q:** Can [Troll](https://x/troll) fight?",
		"",
		"*A:* Yes.",
		"## Issue 168: Shattered Reality Card (2025-01-01)",
		"Source: <https://example.com/168>",
		"Text.",
		"## Issue Number Sixty One (2024-04-01)",
		"Sixty one.",
	}, "\n")

	got := ParseBPP(md)

	want := map[int]Origin{
		1: {Title: "Bad Penny Press: Bad Penny Press Issue #1", Text: "Test issue."},
		2: {
			Title: "Bad Penny Press: Issue #2 (2023-01-30)",
			URL:   "https://example.com/2",
			Text:  "Q: Can Troll fight?\nA: Yes.",
		},
		168: {
			Title: "Bad Penny Press: Issue 168: Shattered Reality Card (2025-01-01)",
			URL:   "https://example.com/168",
			Text:  "Text.",
		},
		61: {Title: "Bad Penny Press: Issue Number Sixty One (2024-04-01)", Text: "Sixty one."},
	}

	if len(got) != len(want) {
		t.Fatalf("got %d issues, want %d: %+v", len(got), len(want), got)
	}

	for n, w := range want {
		if got[n] != w {
			t.Errorf("issue %d = %+v, want %+v", n, got[n], w)
		}
	}
}

func TestSheetIssue(t *testing.T) {
	cases := map[string]int{
		"BPP Issue 148  ":            148,
		"BPP Issue 85  and 116":      85,
		"bpp #12":                    12,
		"Consider adding the window": 0,
	}

	for in, want := range cases {
		n, ok := SheetIssue(in)
		if ok != (want != 0) || n != want {
			t.Errorf("SheetIssue(%q) = %d, %v, want %d", in, n, ok, want)
		}
	}
}

func TestParseBPPSource(t *testing.T) {
	path := filepath.Join("..", "..", "..", "keyforge-data", "sources", "rulings", BPPFile)

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("no keyforge-data checkout: %v", err)
	}

	got := ParseBPP(string(raw))
	if len(got) < 140 {
		t.Fatalf("got %d issues, want at least 140", len(got))
	}

	for n, o := range got {
		if o.Text == "" {
			t.Errorf("issue %d has no text", n)
		}
	}
}
