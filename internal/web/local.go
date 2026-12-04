package web

import (
	"strconv"
	"strings"

	"github.com/dmikalova/keyforge-learn/internal/groups"
)

// LocalDescription is the description of the group finder.
const LocalDescription = "Find a KeyForge group near you: stores, clubs and online " +
	"groups by country and region, or sorted by distance on your device. Or start a group."

// LocalOGPath is the path of the link preview of the group finder.
const LocalOGPath = "/og/local.jpg"

// DiscordURL is the invite of the KeyForge Discord. Empty shows the channel
// name without a link. Set it when the server has a permanent invite.
const DiscordURL = ""

// kindLabel is the tag text of a kind.
func kindLabel(k groups.Kind) string {
	switch k {
	case "store":
		return "Store"
	case "online":
		return "Online"
	default:
		return "Group"
	}
}

// placeLine is "City, Region": the parts of the place under the country.
func placeLine(g groups.Group) string {
	parts := make([]string, 0, 2)

	for _, p := range []string{g.City, g.Region} {
		if p != "" && !strings.EqualFold(p, g.Country) {
			parts = append(parts, p)
		}
	}

	return strings.Join(parts, ", ")
}

// coord is a coordinate for a data attribute, or "".
func coord(f *float64) string {
	if f == nil {
		return ""
	}

	return strconv.FormatFloat(*f, 'f', -1, 64)
}
