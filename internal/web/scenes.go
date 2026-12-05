package web

import (
	"fmt"
	"strings"

	"github.com/a-h/templ"

	"github.com/dmikalova/keyforge-learn/internal/cards"
)

// The scenes are small pictures of one moment of a turn, made of real cards
// and the shared tokens: <kf-scene name="…">. They follow one game: your
// houses are Sanctum, Brobnar and Untamed, and this turn you choose Brobnar,
// as on the mock table of the setup chapter.
const chosenHouse = "brobnar"

var sceneHouses = []string{"sanctum", "brobnar", "untamed"}

// SceneCard is a card in a scene with an optional action tag.
type SceneCard struct {
	TableCard
	// Tag is the action on the card, such as "Play", with an arrow.
	Tag, Arrow string
	// Off marks a card that is not of the chosen house: it waits.
	Off bool
	// New marks a card that just arrived, such as a drawn card.
	New bool
}

// sceneCard looks up a card of the scene. ok is false when the dataset has
// no such card.
func sceneCard(snap *cards.Snapshot, id string) (SceneCard, bool) {
	c, ok := snap.Card(id)
	if !ok {
		return SceneCard{}, false
	}

	return SceneCard{

		Title: c.Title, Image: c.Image(""), Gallery: galleryURL(c.ID),
		Off: c.House != chosenHouse,
	}, true
}

// sceneCards looks up cards and leaves out the missing ones.
func sceneCards(snap *cards.Snapshot, ids ...string) []SceneCard {
	var out []SceneCard

	for _, id := range ids {
		if c, ok := sceneCard(snap, id); ok {
			out = append(out, c)
		}
	}

	return out
}

// tag sets the action tag of card i of cs.
func tag(cs []SceneCard, i int, label, arrow string) {
	if i < len(cs) {
		cs[i].Tag, cs[i].Arrow = label, arrow
	}
}

// PlayScene is half a board in step 3: the battleline, the discard pile and
// the hand.
type PlayScene struct {
	House      HouseView
	Battleline []SceneCard
	Hand       []SceneCard
	Discard    *SceneCard
}

// FightScene is one fight: the attacker on the left.
type FightScene struct {
	Attacker, Defender SceneCard
	// Deals is the damage of each side: the attacker's power, the
	// defender's power.
	Deals, Takes int
	// DestroyedText is the defender's Destroyed: ability, such as "Gain 2
	// Æmber.", or "".
	DestroyedText string
	Ok            bool
}

// HouseScene is the house choice: the chosen house in the middle.
type HouseScene struct {
	Houses []HouseView
	Chosen string
}

func sceneComponent(name string, snap *cards.Snapshot) templ.Component {
	switch name {
	case "forge":
		return sceneForge()
	case "house":
		return sceneHouse(HouseScene{Houses: houses(sceneHouses), Chosen: houseNames[chosenHouse]})
	case "play":
		if snap == nil {
			return nil
		}

		return scenePlay(newPlayScene(snap))
	case "ready":
		c, ok := sceneCard(snap, "troll-brobnar")
		if !ok {
			return nil
		}

		return sceneReady(c)
	case "draw":
		return sceneDraw()
	case "fight":
		f := newFightScene(snap)
		if !f.Ok {
			return nil
		}

		return sceneFight(f)
	case "battleline":
		b, ok := newBattlelineScene(snap)
		if !ok {
			return nil
		}

		return sceneBattleline(b)
	}

	return nil
}

func newPlayScene(snap *cards.Snapshot) PlayScene {
	line := sceneCards(snap, "commanderremiel-sanctum", "troll-brobnar", "dustpixie-untamed")
	for i := range line {
		if !line[i].Off {
			line[i].Tag, line[i].Arrow = "Use: reap, fight or Action:", "↻"
		}
	}

	hand := sceneCards(
		snap,
		"smite-sanctum",
		"punch-brobnar",
		"anger-brobnar",
		"snufflegator-untamed",
	)
	tag(hand, 1, "Play", "▲")
	tag(hand, 2, "Discard", "▶")

	v := PlayScene{
		House:      HouseView{Name: houseNames[chosenHouse], Icon: IconURL("house/" + chosenHouse)},
		Battleline: line,
		Hand:       hand,
	}

	if d, ok := sceneCard(snap, "lavaball-brobnar"); ok {
		v.Discard = &d
	}

	return v
}

func newFightScene(snap *cards.Snapshot) FightScene {
	a, ok1 := sceneCard(snap, "headhunter-brobnar")
	d, ok2 := sceneCard(snap, "dustimp-dis")
	if !ok1 || !ok2 {
		return FightScene{}
	}

	ac, _ := snap.Card("headhunter-brobnar")
	dc, _ := snap.Card("dustimp-dis")

	f := FightScene{Attacker: a, Defender: d, Ok: ac.Power != nil && dc.Power != nil}
	if f.Ok {
		f.Deals, f.Takes = ac.Power.N, dc.Power.N
		f.Attacker.Damage = f.Takes
		f.Defender.Damage = f.Deals
	}

	if t, ok := strings.CutPrefix(dc.Text, "Destroyed:"); ok {
		f.DestroyedText = strings.TrimSpace(t)
	}

	f.Defender.Off = false

	return f
}

// aemberIn is the Æmber that an ability text gains, such as 2 in "Gain 2
// Æmber.", or 0.
func aemberIn(text string) int {
	var n int
	if _, err := fmt.Sscanf(text, "Gain %d Æmber", &n); err != nil {
		return 0
	}

	return n
}

// BattlelineScene is the battleline twice: a new creature on a flank, then
// the line after the creature in the middle leaves.
type BattlelineScene struct {
	Before, After []SceneCard
	// Gone is the title of the creature that leaves.
	Gone string
}

// newBattlelineScene returns the battleline scene. ok is false when the
// dataset lacks a card.
func newBattlelineScene(snap *cards.Snapshot) (BattlelineScene, bool) {
	line := sceneCards(snap, "troll-brobnar", "pandulftheprovoker-sanctum", "headhunter-brobnar")
	if len(line) != 3 {
		return BattlelineScene{}, false
	}

	for i := range line {
		line[i].Off = false
	}

	after := []SceneCard{line[0], line[2]}
	tag(line, 2, "New, on a flank", "+")

	return BattlelineScene{Before: line, After: after, Gone: line[1].Title}, true
}
