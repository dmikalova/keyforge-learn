package web

import (
	"strconv"

	"github.com/dmikalova/keyforge-learn/internal/cards"
)

// TableCard is a card in play on the mock table, with what sits on it.
type TableCard struct {
	CardView
	Exhausted bool
	Damage    int
	// Aember is the captured Æmber on the card.
	Aember  int
	Stunned bool
	// Upgrade is an upgrade attached to the creature, or nil.
	Upgrade *CardView
}

// DamageTokens is the damage as tokens, largest first: 5, 3 and 1.
func (c TableCard) DamageTokens() []string {
	var out []string

	for d := c.Damage; d > 0; {
		switch {
		case d >= 5:
			out, d = append(out, IconURL("token/damage-5")), d-5
		case d >= 3:
			out, d = append(out, IconURL("token/damage-3")), d-3
		default:
			out, d = append(out, IconURL("token/damage-1")), d-1
		}
	}

	return out
}

// Side is one player's half of the table.
type Side struct {
	Name      string
	Houses    []HouseView
	Creatures []TableCard
	Artifacts []TableCard
	// Keys are the three keys; true is forged.
	Keys     []KeyView
	Aember   int
	Hand     int
	Archives int
	Discard  *CardView
}

// AemberTokens is one token URL for each Æmber in the pool.
func (s Side) AemberTokens() []string {
	out := make([]string, s.Aember)
	for i := range out {
		out[i] = IconURL("token/aember")
	}

	return out
}

// Count is a number as text.
func Count(n int) string { return strconv.Itoa(n) }

// Backs is n card backs, for a range in templ.
func Backs(n int) []int { return make([]int, n) }

// HouseView is a house icon.
type HouseView struct {
	Name, Icon string
}

// KeyView is one key token.
type KeyView struct {
	Icon   string
	Forged bool
}

// PlayAreaView is the mock table: the opponent on top, you at the bottom.
type PlayAreaView struct {
	Opponent, You Side
	// Back is the card back: a set texture with the KF mark.
	Back, BackMark string
}

// The mock game. Each card is a real card; a missing card is left out.
type mockCard struct {
	id              string
	exhausted, stun bool
	damage, aember  int
	upgrade, set    string
}

var (
	yourCreatures = []mockCard{
		{id: "troll-brobnar", exhausted: true, damage: 3},
		{
			id:      "pandulftheprovoker-sanctum",
			set:     "windsofexchange",
			upgrade: "bloodoftitans-brobnar",
		},
		{id: "snufflegator-untamed", aember: 2},
	}
	yourArtifacts     = []mockCard{{id: "bannerofbattle-brobnar"}}
	opponentCreatures = []mockCard{
		{id: "emberimp-dis", stun: true},
		{id: "dustpixie-untamed", damage: 1},
	}
	opponentArtifacts = []mockCard{{id: "libraryofbabble-logos"}}
	yourDiscard       = "punch-brobnar"
	opponentDiscard   = "mindbarb-dis"
	yourHouses        = []string{"brobnar", "sanctum", "untamed"}
	opponentHouses    = []string{"dis", "logos", "untamed"}
	houseNames        = map[string]string{
		"brobnar": "Brobnar",
		"sanctum": "Sanctum",
		"untamed": "Untamed",
		"dis":     "Dis",
		"logos":   "Logos",
	}
	keyColors = []string{"red", "blue", "yellow"}
)

func tableCards(snap *cards.Snapshot, ms []mockCard) []TableCard {
	var out []TableCard

	for _, m := range ms {
		c, ok := snap.Card(m.id)
		if !ok {
			continue
		}

		t := TableCard{
			Title: c.Title, Image: c.Image(m.set), Gallery: galleryURL(c.ID),
			Exhausted: m.exhausted,
			Damage:    m.damage,
			Aember:    m.aember,
			Stunned:   m.stun,
		}

		if u, ok := snap.Card(m.upgrade); ok {
			t.Upgrade = &CardView{Title: u.Title, Image: u.Image(""), Gallery: galleryURL(u.ID)}
		}

		out = append(out, t)
	}

	return out
}

func cardView(snap *cards.Snapshot, id string) *CardView {
	c, ok := snap.Card(id)
	if !ok {
		return nil
	}

	return &CardView{Title: c.Title, Image: c.Image(""), Gallery: galleryURL(c.ID)}
}

func houses(slugs []string) []HouseView {
	out := make([]HouseView, len(slugs))
	for i, h := range slugs {
		out[i] = HouseView{Name: houseNames[h], Icon: IconURL("house/" + h)}
	}

	return out
}

func keys(forged int) []KeyView {
	out := make([]KeyView, len(keyColors))
	for i, c := range keyColors {
		state := "unforged"
		if i < forged {
			state = "forged"
		}

		out[i] = KeyView{Icon: IconURL("token/key-" + c + "-" + state), Forged: i < forged}
	}

	return out
}

// newPlayArea sets up the mock game: the middle of a game, your turn.
func newPlayArea(snap *cards.Snapshot) PlayAreaView {
	return PlayAreaView{
		Opponent: Side{
			Name:      "Your opponent",
			Houses:    houses(opponentHouses),
			Creatures: tableCards(snap, opponentCreatures),
			Artifacts: tableCards(snap, opponentArtifacts),
			Keys:      keys(1),
			Aember:    4,
			Hand:      6,
			Archives:  1,
			Discard:   cardView(snap, opponentDiscard),
		},
		You: Side{
			Name:      "You",
			Houses:    houses(yourHouses),
			Creatures: tableCards(snap, yourCreatures),
			Artifacts: tableCards(snap, yourArtifacts),
			Keys:      keys(0),
			Aember:    3,
			Hand:      5,
			Archives:  2,
			Discard:   cardView(snap, yourDiscard),
		},
		Back:     ArtURL("texture/worldscollide"),
		BackMark: ArtURL("logo/kf"),
	}
}
