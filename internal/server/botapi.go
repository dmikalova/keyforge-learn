package server

import (
	"crypto/subtle"
	"encoding/json"
	"net/http"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
	"github.com/dmikalova/keyforge-learn/internal/web"
)

// AssessmentsPath is the bot API of the assessments. The Discord bot posts
// the servers that it is in, and gets the servers with the assessments on
// and the rulings that wait for a review.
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
	// Why says how the newest revision came to be.
	Why string `json:"why,omitempty"`
	// OriginTitle and OriginURL name the source text that a proposal
	// rewrites.
	OriginTitle string `json:"origin_title,omitempty"`
	OriginURL   string `json:"origin_url,omitempty"`
	// Label names the ruling in the review, such as "New Commentary".
	Label string `json:"label"`
	// Proposal is "new" or "edit".
	Proposal string `json:"proposal"`
	// Revision is the number of the newest revision.
	Revision int `json:"revision"`
	// QuestionDiff and AnswerDiff are the word changes of the newest
	// revision, for a revision that changes the wording.
	QuestionDiff []rulings.DiffPart `json:"question_diff,omitempty"`
	AnswerDiff   []rulings.DiffPart `json:"answer_diff,omitempty"`
}

// botRoutes adds the bot API. It needs the bot secret and a store.
func (s *Server) botRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST "+AssessmentsPath, s.botAuth(s.assessments))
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

// BotServer is a Discord server that the bot is in.
type BotServer struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// maxBotBody bounds the report of the bot: about 100 bytes a server.
const maxBotBody = 1 << 20

// assessments saves the servers that the bot reports, then answers the
// servers with the assessments on and the waiting rulings.
func (s *Server) assessments(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Servers []BotServer `json:"servers"`
	}

	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBotBody)).Decode(&in); err != nil {
		http.Error(w, "the body is not valid JSON", http.StatusBadRequest)

		return
	}

	report := make([]rulings.Server, 0, len(in.Servers))
	for _, sv := range in.Servers {
		if sv.ID != "" {
			report = append(report, rulings.Server{ID: sv.ID, Name: sv.Name})
		}
	}

	on, err := s.rulings.ReportServers(r.Context(), report)
	if err != nil {
		s.log.Error("save the bot servers", "error", err)
		http.Error(w, "the servers could not be saved", http.StatusInternalServerError)

		return
	}

	list, err := s.rulings.Waiting(r.Context())
	if err != nil {
		s.log.Error("read the waiting rulings", "error", err)
		http.Error(w, "the rulings could not be read", http.StatusInternalServerError)

		return
	}

	snap := s.snapshot()
	out := struct {
		// Servers are the IDs of the servers with the assessments on.
		Servers []string     `json:"servers"`
		Items   []Assessment `json:"items"`
	}{Servers: on, Items: make([]Assessment, 0, len(list))}

	if out.Servers == nil {
		out.Servers = []string{}
	}

	for _, q := range list {
		item := web.NewRulingItem(q.Ruling, snap)
		a := Assessment{
			ID: q.Ruling.ID, Kind: q.Ruling.Kind, Status: q.Ruling.Status, Step: q.Role,
			Approvals: q.Approvals, Needed: rulings.JudgeApprovals,
			Question: item.Latest.Question, Answer: item.Latest.Answer,
			Cards: make([]string, 0, len(item.Latest.Cards)),
			URL:   siteURL + web.RulingURL(q.Ruling.ID),
			Why:   item.Why(), OriginTitle: item.Origin.Title, OriginURL: item.Origin.URL,
			Label: item.Label(), Proposal: item.Proposal, Revision: item.Latest.Number,
		}

		if item.Changes() {
			a.QuestionDiff, a.AnswerDiff = item.QuestionDiff, item.AnswerDiff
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
