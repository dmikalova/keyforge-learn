package web

import (
	"testing"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

func TestNewExportBlocks(t *testing.T) {
	bs := NewExportBlocks([]rulings.BlockChange{{
		State: rulings.BlockOurs,
		Live:  "{{RuleData\n|RulesText=Q?//No.  \n|RulesDate=\n}}",
		Ours:  "{{RuleData\n|RulesText=Q?//Yes.\n|RulesDate=\n|RulesPages=\n}}",
	}})

	var del, ins string

	for _, p := range bs[0].Diff {
		switch p.Op {
		case rulings.DiffDelete:
			del += p.Text
		case rulings.DiffInsert:
			ins += p.Text
		}
	}

	if del != "No" || ins != "Yes" {
		t.Errorf("del = %q, ins = %q: %+v", del, ins, bs[0].Diff)
	}
}
