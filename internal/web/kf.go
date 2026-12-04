package web

import (
	"bytes"
	"context"
	"fmt"
	"html/template"
	"regexp"
	"strings"

	"github.com/a-h/templ"
	kfui "github.com/dmikalova/keyforge-ui"

	"github.com/dmikalova/keyforge-learn/internal/cards"
)

// AssetBase is where keyforge-data publishes the shared images: the icons at
// icons/<group>/<name>.webp and the art at art/<group>/<name>.webp
// (keyforge-data ADR 0010).
const AssetBase = "https://storage.googleapis.com/mklv-keyforge-cards-public/images/"

// IconURL is the URL of a shared icon, such as "token/aember". A house icon
// is a PNG converted to webp like the others.
func IconURL(name string) string { return AssetBase + "icons/" + name + ".webp" }

// ArtURL is the URL of a shared art file, such as "logo/keyforge".
func ArtURL(name string) string { return AssetBase + "art/" + name + ".webp" }

// The content writes the dynamic parts of a page as <kf-*> tags. Expand
// replaces them with HTML, using the current card dataset:
//
//	<kf-icon name="token/aember" alt="Æmber"></kf-icon>    an inline icon
//	<kf-art name="product/tokens" alt="…"></kf-art>         a block image
//	<kf-anatomy card="ID" parts="house,power"></kf-anatomy> an annotated card
//	<kf-cards ids="ID,ID" captions="A,B"></kf-cards>        a row of cards
//	<kf-ready card="ID"></kf-ready>                         ready and exhausted
//	<kf-playarea></kf-playarea>                             a mock table mid-game
//	<kf-scene name="play"></kf-scene>                       a moment of a turn
var (
	// blockTag is a block tag that Markdown wrapped in a paragraph.
	blockTag = regexp.MustCompile(
		`<p>\s*(<kf-(?:art|anatomy|cards|ready|playarea|scene)\b[^>]*>\s*</kf-[a-z]+>)\s*</p>`,
	)
	kfTag = regexp.MustCompile(`<kf-([a-z]+)\b([^>]*)>\s*</kf-[a-z]+>`)
	attr  = regexp.MustCompile(`([a-z]+)="([^"]*)"`)
)

// Expand replaces the <kf-*> tags in h.
func Expand(h template.HTML, snap *cards.Snapshot) template.HTML {
	s := string(h)
	if !strings.Contains(s, "<kf-") {
		return h
	}

	s = blockTag.ReplaceAllString(s, "$1")
	s = kfTag.ReplaceAllStringFunc(s, func(tag string) string {
		m := kfTag.FindStringSubmatch(tag)
		a := map[string]string{}

		for _, kv := range attr.FindAllStringSubmatch(m[2], -1) {
			a[kv[1]] = htmlUnescape(kv[2])
		}

		c := kfComponent(m[1], a, snap)
		if c == nil {
			return ""
		}

		var buf bytes.Buffer
		if err := c.Render(context.Background(), &buf); err != nil {
			return fmt.Sprintf("<!-- kf-%s: %v -->", m[1], err)
		}

		return buf.String()
	})

	return template.HTML(s)
}

// htmlUnescape undoes the escapes that goldmark's typographer and the
// Markdown writer put in attribute values. templ escapes the value again.
func htmlUnescape(s string) string {
	return strings.NewReplacer("&amp;", "&", "&quot;", `"`, "&#39;", "'", "&lt;", "<", "&gt;", ">").
		Replace(s)
}

func kfComponent(kind string, a map[string]string, snap *cards.Snapshot) templ.Component {
	switch kind {
	case "icon":
		return kfIcon(IconURL(a["name"]), a["alt"], a["size"])
	case "art":
		return kfArt(ArtURL(a["name"]), a["alt"], a["caption"])
	case "anatomy":
		c, ok := snap.Card(a["card"])
		if !ok {
			return nil
		}

		return kfAnatomy(newAnatomy(c, a["set"], split(a["parts"])))
	case "cards":
		return kfCards(cardRow(snap, split(a["ids"]), split(a["captions"])))
	case "scene":
		return sceneComponent(a["name"], snap)
	case "playarea":
		if snap == nil {
			return nil
		}

		return kfPlayArea(newPlayArea(snap))
	case "ready":
		c, ok := snap.Card(a["card"])
		if !ok {
			return nil
		}

		return kfReady(CardView{Title: c.Title, Image: c.Image(a["set"])})
	}

	return nil
}

func split(s string) []string {
	var out []string

	for p := range strings.SplitSeq(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}

	return out
}

// CardView is a card image with its title.
type CardView struct {
	Title   string
	Image   string
	Caption string
	Gallery string
}

// galleryCard is the start of a card page in the card gallery.
const galleryCard = "https://gallery.keyforge.cards/card/"

// galleryURL is the card's page in the card gallery.
func galleryURL(id string) string { return galleryCard + id }

// PeekSections are the sections of the card view of a card on the table:
// the image, the name, the line, the card text and the gallery link.
const PeekSections = kfui.Compact | kfui.SectionText

// peekAttrs are the attributes of a card that shows its card view (peek.js
// of mklv-ui) on a hover, and in a dialog on a tap. The view comes from the
// gallery.
func (c CardView) peekAttrs() templ.Attributes {
	id, ok := strings.CutPrefix(c.Gallery, galleryCard)
	if !ok {
		return nil
	}

	return templ.Attributes{
		"data-mk-peek":       kfui.PeekURL(id, PeekSections),
		"data-mk-peek-img":   c.Image,
		"data-mk-peek-touch": "tap",
	}
}

func cardRow(snap *cards.Snapshot, ids, captions []string) []CardView {
	var out []CardView

	for i, id := range ids {
		c, ok := snap.Card(id)
		if !ok {
			continue
		}

		v := CardView{Title: c.Title, Image: c.Image(""), Gallery: galleryURL(id)}
		if i < len(captions) {
			v.Caption = captions[i]
		}

		out = append(out, v)
	}

	return out
}

// Zone is one annotated part of a card: its box in percent of the card, its
// number and its explanation.
type Zone struct {
	Part       string
	N          int
	X, Y, W, H float64
	// PX and PY place the number pin, in percent of the card.
	PX, PY float64
	Label  string
	Text   string
}

// Style is the CSS position of the zone.
func (z Zone) Style() string {
	return fmt.Sprintf("--x:%.1f%%;--y:%.1f%%;--w:%.1f%%;--h:%.1f%%", z.X, z.Y, z.W, z.H)
}

// PinStyle is the CSS position of the zone's number pin.
func (z Zone) PinStyle() string {
	return fmt.Sprintf("--px:%.1f%%;--py:%.1f%%", z.PX, z.PY)
}

// AnatomyView is an annotated card.
type AnatomyView struct {
	Card    CardView
	Zones   []Zone
	Gallery string
}

// The boxes of the card parts, in percent of the card image, measured on
// the current card frame (Winds of Exchange and later; the older frames put
// the parts in the same places).
// Each part is its box (x, y, width, height) and its pin (x, y), which sits
// beside the part and off its text.
var partBoxes = map[string][6]float64{
	"house":  {4, 2, 11, 10, 19, 7},
	"bonus":  {8, 12.5, 8, 10, 20, 17.5},
	"power":  {4, 53, 17, 10, 3, 52},
	"name":   {22, 53, 57, 8, 50, 49},
	"armor":  {79, 52.5, 14, 11, 97, 52},
	"type":   {38, 61, 24, 3.5, 66, 62.5},
	"traits": {25, 64.5, 50, 4, 80, 66.5},
	"text":   {7, 68.5, 86, 18, 96, 72},
	"artist": {6, 91, 30, 4.5, 40, 93},
}

// newAnatomy explains the parts of card c.
func newAnatomy(c *cards.Card, set string, parts []string) AnatomyView {
	v := AnatomyView{
		Card:    CardView{Title: c.Title, Image: c.Image(set)},
		Gallery: galleryURL(c.ID),
	}

	for _, p := range parts {
		box, ok := partBoxes[p]
		if !ok {
			continue
		}

		label, text := explain(c, p)
		if label == "" {
			continue
		}

		z := Zone{
			Part: p, N: len(v.Zones) + 1,
			X: box[0], Y: box[1], W: box[2], H: box[3], PX: box[4], PY: box[5],
		}
		z.Label, z.Text = label, text

		if p == "bonus" && c.Aember > 1 {
			z.H *= float64(c.Aember)
		}

		v.Zones = append(v.Zones, z)
	}

	return v
}

// explain is the label and the explanation of part p of card c.
func explain(c *cards.Card, p string) (label, text string) {
	switch p {
	case "house":
		return "House: " + c.HouseName,
			"You can play, discard and use this card only on a turn when you choose " + c.HouseName + "."
	case "bonus":
		if c.Aember == 0 {
			return "", ""
		}

		return "Bonus icon", fmt.Sprintf(
			"When you play this card, you gain %d Æmber first.",
			c.Aember,
		)
	case "power":
		if c.Power == nil {
			return "", ""
		}

		return "Power: " + c.Power.String(),
			"It deals this much damage in a fight. It is destroyed when it has this much damage on it."
	case "name":
		return "Name", "Other cards and the rules call the card by its name."
	case "armor":
		if c.Type != "creature" {
			return "", ""
		}

		return fmt.Sprintf("Armor: %d", c.Armor), "Armor stops this much damage each turn."
	case "type":
		return "Type: " + c.Type, typeText[c.Type]
	case "traits":
		if len(c.Traits) == 0 {
			return "", ""
		}

		names := make([]string, len(c.Traits))
		for i, t := range c.Traits {
			names[i] = strings.ToUpper(t[:1]) + t[1:]
		}

		return "Traits: " + strings.Join(
			names,
			", ",
		), "Traits do nothing alone. Other cards can refer to them."
	case "text":
		return "Abilities", "Bold words are keywords. A word with a colon, such as Play:, says when the ability happens. The text in italics does nothing."
	case "artist":
		return "Artist, set and number", "These tell you which printing this is. They do nothing in the game."
	}

	return "", ""
}

var typeText = map[string]string{
	"creature": "It goes into your battleline and stays.",
	"action":   "You do what it says, then it goes to your discard pile.",
	"artifact": "It goes into play behind your battleline and stays.",
	"upgrade":  "You attach it to a creature, and it changes that creature.",
}
