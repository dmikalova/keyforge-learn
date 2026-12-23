package content

import (
	"strings"
	"testing"
)

func TestLoad(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}

	if len(c.Chapters) < 5 {
		t.Errorf("chapters = %d", len(c.Chapters))
	}

	// The summary is the search engine description too: one full sentence of
	// a length that search results show.
	for _, ch := range c.Chapters {
		if n := len([]rune(ch.Summary)); n < 80 || n > 170 || ch.Description != ch.Summary ||
			strings.Contains(ch.Summary, "> ") {
			t.Errorf("chapter %s summary (%d characters) = %q", ch.Slug, n, ch.Summary)
		}
	}

	if c.Reference == "" {
		t.Error("the quick reference is empty")
	}
}

// TestGlossaryLinks checks that the guide links the glossary on Codex, not
// a learn path.
func TestGlossaryLinks(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}

	all := string(c.Reference)
	for _, ch := range c.Chapters {
		all += string(ch.HTML)
	}

	if strings.Contains(all, `href="/glossary`) {
		t.Error("the guide links /glossary on learn")
	}

	if !strings.Contains(all, `href="https://codex.keyforge.cards/"`) {
		t.Error("the guide does not link the glossary on Codex")
	}
}
