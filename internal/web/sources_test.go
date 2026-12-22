package web

import (
	"slices"
	"testing"

	"github.com/dmikalova/keyforge-learn/internal/content"
	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

func TestSourceItems(t *testing.T) {
	t.Parallel()

	names := Names{Record: func(title string) (content.Record, bool) {
		if title == "Upgrades" {
			return content.Record{ID: "u1", Key: "aa-glossary:Upgrades"}, true
		}

		return content.Record{}, false
	}}

	got := sourceItems("[[Upgrades]]•[[Elusive]]•[https://x.example/34 Issue #34]•Rulebook", names)
	want := []SourceItem{
		{Text: "aa-glossary:Upgrades", URL: RulingURL("u1")},
		{Text: "[[Elusive]]", URL: rulings.WikiURL("Elusive")},
		{Text: "https://x.example/34", URL: "https://x.example/34"},
		{Text: "Rulebook"},
	}

	if !slices.Equal(got, want) {
		t.Errorf("sourceItems = %+v", got)
	}
}
