package server

import (
	"encoding/json"
	"net/http"
	"slices"

	"github.com/dmikalova/keyforge-learn/internal/web"
)

// cardNames writes the page names of the cards, A to Z, for the cards
// field of the ruling forms.
func (s *Server) cardNames(w http.ResponseWriter, _ *http.Request) {
	var names []string

	if s.cards != nil {
		for id, title := range s.cards.Current().Titles() {
			names = append(names, web.CardPageName(id, title))
		}
	}

	slices.Sort(names)
	names = slices.Compact(names)

	if names == nil {
		names = []string{}
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_ = json.NewEncoder(w).Encode(names)
}
