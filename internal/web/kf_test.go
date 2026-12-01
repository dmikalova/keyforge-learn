package web

import (
	"html/template"
	"strings"
	"testing"

	"github.com/dmikalova/keyforge-data/card"

	"github.com/dmikalova/keyforge-learn/internal/cards"
)

func testSnapshot() *cards.Snapshot {
	return cards.NewSnapshot(&card.Dataset{
		Version: "v1",
		Labels:  map[string]map[string]string{"houses": {"staralliance": "Star Alliance"}},
		Cards: []card.Card{
			{
				ID: "pandulf", Title: "Pandulf the Provoker", House: "sanctum", Type: "creature",
				Traits: []string{"human", "knight"}, Power: &card.Power{N: 4}, Armor: 2,
				Printings: []card.Printing{
					{Set: "windsofexchange", Image: "windsofexchange/221.webp"},
					{Set: "vaultmasters2024", Image: "vaultmasters2024/162.webp"},
				},
			},
			{
				ID:     "punch",
				Title:  "Punch",
				House:  "staralliance",
				Type:   "action",
				Aember: 1,
				Printings: []card.Printing{
					{Set: "callofthearchons", Image: "callofthearchons/012.webp"},
				},
			},
		},
	})
}

func TestExpandAnatomy(t *testing.T) {
	h := string(Expand(
		`<p><kf-anatomy card="pandulf" set="windsofexchange" parts="house,bonus,power,armor,traits"></kf-anatomy></p>`,
		testSnapshot(),
	))

	for _, want := range []string{
		card.ImageBase + "windsofexchange/221.webp",
		"House: Sanctum",
		"Power: 4",
		"Armor: 2",
		"Traits: Human, Knight",
		`data-z="armor"`,
	} {
		if !strings.Contains(h, want) {
			t.Errorf("no %q in %s", want, h)
		}
	}

	// Pandulf has no bonus icon, so the part is left out, and the block is
	// not inside a paragraph.
	if strings.Contains(h, "Bonus icon") || strings.HasPrefix(h, "<p>") {
		t.Errorf("anatomy = %s", h)
	}
}

func TestExpandBonusAndHouseName(t *testing.T) {
	h := string(
		Expand(`<kf-anatomy card="punch" parts="house,bonus,power"></kf-anatomy>`, testSnapshot()),
	)

	if !strings.Contains(h, "House: Star Alliance") || !strings.Contains(h, "gain 1 Æmber") {
		t.Errorf("anatomy = %s", h)
	}

	if strings.Contains(h, "Power:") {
		t.Errorf("an action has no power: %s", h)
	}
}

func TestExpandOthers(t *testing.T) {
	snap := testSnapshot()

	cases := map[string]string{
		`<kf-icon name="token/aember" alt="Æmber"></kf-icon>`:                AssetBase + "icons/token/aember.webp",
		`<kf-art name="logo/keyforge" alt="KeyForge" caption="Hi"></kf-art>`: "<figcaption>Hi</figcaption>",
		`<kf-cards ids="pandulf,nope,punch" captions="A,B"></kf-cards>`:      "callofthearchons/012.webp",
		`<kf-ready card="pandulf"></kf-ready>`:                               "Pandulf the Provoker, exhausted",
	}

	for in, want := range cases {
		if h := string(
			Expand(template.HTML(in), snap),
		); !strings.Contains(h, want) ||
			strings.Contains(h, "<kf-") {
			t.Errorf("Expand(%s) = %s, want %q", in, h, want)
		}
	}
}

func TestExpandWithoutData(t *testing.T) {
	h := Expand(
		`<p>Before</p><kf-anatomy card="pandulf"></kf-anatomy><kf-ready card="x"></kf-ready>`,
		nil,
	)
	if h != "<p>Before</p>" {
		t.Errorf("Expand with no dataset = %s", h)
	}
}

func TestExpandPlayArea(t *testing.T) {
	snap := cards.NewSnapshot(&card.Dataset{Cards: []card.Card{{
		ID: "pandulftheprovoker-sanctum", Title: "Pandulf the Provoker", House: "sanctum",
		Type: "creature", Printings: []card.Printing{{Set: "windsofexchange", Image: "x.webp"}},
	}}})
	h := string(Expand(`<p><kf-playarea></kf-playarea></p>`, snap))

	for _, want := range []string{
		`class="table"`,
		"Pandulf the Provoker",
		AssetBase + "icons/token/key-red-forged.webp",
		AssetBase + "icons/house/dis.webp",
		"Æmber pool: 3",
	} {
		if !strings.Contains(h, want) {
			t.Errorf("no %q in the play area", want)
		}
	}

	if Expand(`<kf-playarea></kf-playarea>`, nil) != "" {
		t.Error("a play area with no dataset is not empty")
	}
}

func TestDamageTokens(t *testing.T) {
	got := TableCard{Damage: 9}.DamageTokens()
	if len(got) != 3 || !strings.HasSuffix(got[0], "damage-5.webp") ||
		!strings.HasSuffix(got[1], "damage-3.webp") || !strings.HasSuffix(got[2], "damage-1.webp") {
		t.Errorf("9 damage = %v", got)
	}
}
