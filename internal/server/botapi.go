package server

import (
	"crypto/subtle"
	"encoding/json"
	"net/http"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
	"github.com/dmikalova/keyforge-learn/internal/web"
)

// AssessmentsPath is the list of the rulings that wait for a review, for
// the Discord bot. The bot posts them in the assessments forum.
const AssessmentsPath = "/api/bot/assessments"

// siteURL is the address that the bot links to.
const siteURL = "https://learn.keyforge.cards"

// Assessment is one ruling that waits for a review, as the bot reads it.
type Assessment struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Status string `json:"status"`
	// Step is "judge" or "editor".
	Step      string   `json:"step"`
	Approvals int      `json:"approvals"`
	Needed    int      `json:"needed"`
	Question  string   `json:"question,omitempty"`
	Answer    string   `json:"answer"`
	Cards     []string `json:"cards"`
	URL       string   `json:"url"`
}

// botRoutes adds the bot API. It needs the bot secret and a store.
func (s *Server) botRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET "+AssessmentsPath, s.botAuth(s.assessments))
}

// botAuth checks the bearer secret of the bot. Without a secret or a store
// the API is off.
func (s *Server) botAuth(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")

		if s.botSecret == "" || s.rulings == nil {
			http.Error(w, "the bot API is off", http.StatusServiceUnavailable)

			return
		}

		got := r.Header.Get("Authorization")
		if subtle.ConstantTimeCompare([]byte(got), []byte("Bearer "+s.botSecret)) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)

			return
		}

		h(w, r)
	}
}

func (s *Server) assessments(w http.ResponseWriter, r *http.Request) {
	list, err := s.rulings.Waiting(r.Context())
	if err != nil {
		s.log.Error("read the waiting rulings", "error", err)
		http.Error(w, "the rulings could not be read", http.StatusInternalServerError)

		return
	}

	snap := s.snapshot()
	out := struct {
		Items []Assessment `json:"items"`
	}{Items: make([]Assessment, 0, len(list))}

	for _, q := range list {
		item := web.NewRulingItem(q.Ruling, snap)
		a := Assessment{
			ID: q.Ruling.ID, Kind: q.Ruling.Kind, Status: q.Ruling.Status, Step: q.Role,
			Approvals: q.Approvals, Needed: rulings.JudgeApprovals,
			Question: item.Latest.Question, Answer: item.Latest.Answer,
			Cards: make([]string, 0, len(item.Latest.Cards)),
			URL:   siteURL + web.RulingURL(q.Ruling.ID),
		}

		for _, c := range item.Latest.Cards {
			a.Cards = append(a.Cards, c.Title)
		}

		out.Items = append(out.Items, a)
	}

	w.Header().Set("Content-Type", "application/json")

	if err := json.NewEncoder(w).Encode(out); err != nil {
		s.log.Warn("write the assessments", "error", err)
	}
}
