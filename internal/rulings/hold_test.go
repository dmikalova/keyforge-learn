package rulings

import "testing"

func TestHoldLikeProposals(t *testing.T) {
	t.Parallel()

	text := "Does Anger ready the creature before the fight? Yes, Anger readies it first."
	proposal := Ruling{
		ID: "p1", Status: StatusIdea, First: ChangeNew,
		Latest: Revision{Content: Content{Answer: text}},
	}
	published := Ruling{
		ID: "r1", Status: StatusPublished, First: ChangeImport,
		Latest: Revision{Content: Content{Answer: "Other words entirely about keys and aember."}},
	}

	ims := []Imported{
		{ImportKey: PageFAQ + ":1", Revision: Content{Answer: text}},
		{ImportKey: PageFAQ + ":2", Revision: Content{Answer: text}},
		{ImportKey: PageFAQ + ":3", Revision: Content{Answer: "A new ruling about Archon power."}},
		{ImportKey: PageGlossary + ":Anger", Revision: Content{Answer: text}},
	}
	have := map[string]bool{PageFAQ + ":2": true}

	keep, held := HoldLikeProposals(ims, have, []Ruling{proposal, published})

	if len(held) != 1 || held[0].Import.ImportKey != PageFAQ+":1" || held[0].Proposal.ID != "p1" {
		t.Fatalf("held = %+v, want only %s:1 like p1", held, PageFAQ)
	}

	if len(keep) != 3 {
		t.Fatalf(
			"kept %d imports, want 3: a known key, a new unlike block, a glossary rule",
			len(keep),
		)
	}
}
