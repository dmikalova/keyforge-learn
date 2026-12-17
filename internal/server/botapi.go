package server

import (
	"cmp"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/dmikalova/login/client"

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
	// Reactions are the verdicts on the newest revision that Discord
	// reactions gave. The bot removes each reaction without a verdict.
	Reactions []BotReaction `json:"reactions"`
	// Images are the image URLs of the cards, in the order of Cards.
	Images []string `json:"images"`
}

// BotReaction is a verdict that holds because of a Discord reaction.
type BotReaction struct {
	DiscordID string `json:"discord_id"`
	// Role is "judge" or "editor", and Verdict "approve" or "changes".
	Role    string `json:"role"`
	Verdict string `json:"verdict"`
}

// botRoutes adds the bot API. It needs the bot secret and a store.
func (s *Server) botRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST "+AssessmentsPath, s.botAuth(s.assessments))
	mux.HandleFunc("POST "+VerdictPath, s.botAuth(s.botVerdict))
}

// VerdictPath is the bot API path of a verdict from a Discord reaction.
const VerdictPath = "/api/bot/verdict"

// BotVerdict is a verdict that a Discord user gave with a reaction.
type BotVerdict struct {
	RulingID  string `json:"ruling_id"`
	Revision  int    `json:"revision"`
	DiscordID string `json:"discord_id"`
	// Verdict is "approve" or "changes".
	Verdict string `json:"verdict"`
	// Role is the role of the reaction: "judge" or "editor".
	Role string `json:"role"`
	// Retract takes back the verdict, as a removed reaction does.
	Retract bool `json:"retract,omitempty"`
}

// The error codes of a refused bot verdict.
const (
	VerdictNoAccount = "no_account"
	VerdictNoRole    = "no_role"
	VerdictStale     = "stale"
	VerdictStep      = "step"
)

// botVerdict records or takes back a verdict from a Discord reaction as the login user of
// the Discord account. The reaction names the role: a judge approval of an
// editor who is also a judge counts as a judge approval only.
func (s *Server) botVerdict(w http.ResponseWriter, r *http.Request) {
	var in BotVerdict
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBotBody)).Decode(&in); err != nil ||
		in.DiscordID == "" ||
		(in.Verdict != rulings.VerdictApprove && in.Verdict != rulings.VerdictChanges) ||
		(in.Role != rulings.RoleJudge && in.Role != rulings.RoleEditor) {
		http.Error(w, "the verdict is not valid", http.StatusBadRequest)

		return
	}

	if s.loginKey == "" {
		http.Error(w, "the login service secret is not set", http.StatusServiceUnavailable)

		return
	}

	refuse := func(code string) {
		s.writeJSONStatus(w, http.StatusConflict, map[string]string{"error": code})
	}

	ctx := r.Context()

	u, err := s.discord.DiscordUser(ctx, s.loginKey, in.DiscordID)
	if errors.Is(err, client.ErrNoUser) {
		refuse(VerdictNoAccount)

		return
	}

	if err != nil {
		s.log.Error("find the Discord user", "error", err)
		http.Error(w, "the user could not be read", http.StatusBadGateway)

		return
	}

	rv := rulings.Reviewer{
		ID:     u.ID,
		Name:   cmp.Or(u.Username, u.Name),
		Judge:  in.Role == rulings.RoleJudge && u.HasRole(client.RoleRulingsJudge),
		Editor: in.Role == rulings.RoleEditor && u.HasRole(client.RoleRulingsEditor),
	}
	if !rv.Judge && !rv.Editor {
		refuse(VerdictNoRole)

		return
	}

	var status string
	if in.Retract {
		status, err = s.rulings.Retract(ctx, in.RulingID, in.Revision, rv, in.Verdict, in.Role)
	} else {
		status, err = s.rulings.AddReview(ctx, in.RulingID, in.Revision, rv, in.Verdict, "")
		if err == nil {
			// The bot keeps the reaction while this verdict holds.
			if err := s.rulings.SetReviewDiscord(
				ctx, in.RulingID, in.Revision, rv.ID, in.Verdict, in.DiscordID,
			); err != nil {
				s.log.Warn("mark the verdict of a reaction", "error", err)
			}
		}
	}

	switch {
	case errors.Is(err, rulings.ErrNotFound):
		http.Error(w, "no ruling has this ID", http.StatusNotFound)
	case errors.Is(err, rulings.ErrStale):
		refuse(VerdictStale)
	case errors.Is(err, rulings.ErrNotYourStep):
		refuse(VerdictStep)
	case err != nil:
		s.log.Error("save a bot verdict", "error", err)
		http.Error(w, "the verdict could not be saved", http.StatusInternalServerError)
	default:
		s.writeJSONStatus(w, http.StatusOK, map[string]string{"status": status})
	}
}

func (s *Server) writeJSONStatus(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)

	if err := json.NewEncoder(w).Encode(v); err != nil {
		s.log.Warn("write the bot answer", "error", err)
	}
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
		// Open are the rulings of the open posts of the bot. The answer
		// gives the status of each one that no longer waits.
		Open []string `json:"open"`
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

	out, err := s.assessmentList(r, list, in.Open)
	if err != nil {
		s.log.Error("read the assessments", "error", err)
		http.Error(w, "the rulings could not be read", http.StatusInternalServerError)

		return
	}

	out.Servers = on
	out.Followers = s.followers(r.Context())

	if out.Servers == nil {
		out.Servers = []string{}
	}

	body, err := json.Marshal(out)
	if err != nil {
		s.log.Error("encode the assessments", "error", err)
		http.Error(w, "the rulings could not be read", http.StatusInternalServerError)

		return
	}

	// The bot polls each minute and the answer seldom changes, so an
	// unchanged answer is a 304 with no body.
	sum := sha256.Sum256(body)
	tag := `"` + hex.EncodeToString(sum[:8]) + `"`

	w.Header().Set("ETag", tag)

	if etagMatch(r.Header.Get("If-None-Match"), tag) {
		w.WriteHeader(http.StatusNotModified)

		return
	}

	w.Header().Set("Content-Type", "application/json")

	if _, err := w.Write(append(body, '\n')); err != nil {
		s.log.Warn("write the assessments", "error", err)
	}
}

// etagMatch reports whether an If-None-Match header names tag. It uses the
// weak comparison of RFC 9110: the compression middleware sends the tag as
// W/"...", and the client sends that form back.
func etagMatch(header, tag string) bool {
	for t := range strings.SplitSeq(header, ",") {
		if strings.TrimPrefix(strings.TrimSpace(t), "W/") == tag {
			return true
		}
	}

	return false
}

// assessmentAnswer is the answer of the assessments bot API.
type assessmentAnswer struct {
	// Servers are the IDs of the servers with the assessments on.
	Servers []string     `json:"servers"`
	Items   []Assessment `json:"items"`
	// Closed is the status of each open ruling of the bot that no longer
	// waits, such as "published".
	Closed map[string]string `json:"closed"`
	// Followers are the Discord accounts of the judges and the editors. The
	// bot adds them to each post, so that the posts show in their lists.
	Followers []string `json:"followers"`
}

// assessmentList makes the items of the waiting rulings, and the statuses
// of the rulings of open posts that no longer wait.
func (s *Server) assessmentList(
	r *http.Request, list []rulings.Queued, open []string,
) (assessmentAnswer, error) {
	ctx := r.Context()
	snap := s.snapshot()
	out := assessmentAnswer{Items: make([]Assessment, 0, len(list)), Closed: map[string]string{}}

	revs := make(map[string]int, len(list))
	for i := range list {
		revs[list[i].Ruling.ID] = list[i].Ruling.Latest.Number
	}

	reactions, err := s.rulings.DiscordReactions(ctx, revs)
	if err != nil {
		return out, err
	}

	for i := range list {
		q := &list[i]
		item := web.NewRulingItem(q.Ruling, snap)
		a := Assessment{
			ID: q.Ruling.ID, Kind: q.Ruling.Kind, Status: q.Ruling.Status, Step: q.Role,
			Approvals: q.Approvals, Needed: rulings.JudgeApprovals,
			Question: item.Latest.Question, Answer: item.Latest.Answer,
			Cards:  make([]string, 0, len(item.Latest.Cards)),
			Images: []string{},
			URL:    siteURL + web.RulingURL(q.Ruling.ID),
			Why:    item.Why(), OriginTitle: item.Origin.Title, OriginURL: item.Origin.URL,
			Label: item.Label(), Proposal: item.Proposal, Revision: item.Latest.Number,
		}

		if item.Changes() {
			a.QuestionDiff, a.AnswerDiff = item.QuestionDiff, item.AnswerDiff
		}

		for _, c := range item.Latest.Cards {
			a.Cards = append(a.Cards, c.Title)
			if c.Image != "" {
				a.Images = append(a.Images, c.Image)
			}
		}

		a.Reactions = []BotReaction{}
		for _, x := range reactions[q.Ruling.ID] {
			a.Reactions = append(a.Reactions,
				BotReaction{DiscordID: x.DiscordID, Role: x.Role, Verdict: x.Verdict})
		}

		out.Items = append(out.Items, a)
	}

	var gone []string

	for _, id := range open {
		if _, ok := revs[id]; !ok {
			gone = append(gone, id)
		}
	}

	if len(gone) > 0 {
		closed, err := s.rulings.Statuses(ctx, gone)
		if err != nil {
			return out, err
		}

		out.Closed = closed
	}

	return out, nil
}

// accountsFor is how long the bot API keeps the Discord accounts.
const accountsFor = 10 * time.Minute

// discordAccounts keeps the Discord account of each judge and editor, by
// login user ID.
type discordAccounts struct {
	mu     sync.Mutex
	byUser map[string]string
	at     time.Time
}

// get returns the Discord account of each judge and editor by user ID.
// After a failed read it keeps the last map.
func (d *discordAccounts) get(ctx context.Context, s *Server) map[string]string {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.byUser != nil && time.Since(d.at) < accountsFor {
		return d.byUser
	}

	m, err := s.readAccounts(ctx)
	if err != nil {
		s.log.Warn("list the Discord accounts of the reviewers", "error", err)

		if d.byUser == nil {
			return map[string]string{}
		}

		return d.byUser
	}

	d.byUser, d.at = m, time.Now()

	return m
}

// readAccounts finds the user of the Discord account of each judge and
// editor.
func (s *Server) readAccounts(ctx context.Context) (map[string]string, error) {
	out := map[string]string{}

	// Without the login secret the service API refuses: ask nothing.
	if s.loginKey == "" {
		return out, nil
	}
	seen := map[string]bool{}

	for _, role := range client.Roles {
		accounts, err := s.discord.DiscordAccounts(ctx, s.loginKey, role)
		if err != nil {
			return nil, fmt.Errorf("list the Discord accounts of %s: %w", role, err)
		}

		for _, a := range accounts {
			if seen[a] {
				continue
			}

			seen[a] = true

			u, err := s.discord.DiscordUser(ctx, s.loginKey, a)
			if err != nil {
				return nil, fmt.Errorf("find the user of a Discord account: %w", err)
			}

			out[u.ID] = a
		}
	}

	return out, nil
}

// followers returns the Discord accounts of the reviewers who turned the
// adds to the assessments posts on.
func (s *Server) followers(ctx context.Context) []string {
	users, err := s.rulings.DiscordFollowers(ctx)
	if err != nil {
		s.log.Warn("list the Discord follows", "error", err)

		return []string{}
	}

	accounts := s.accounts.get(ctx, s)
	ids := []string{}

	for _, u := range users {
		if a, ok := accounts[u]; ok {
			ids = append(ids, a)
		}
	}

	slices.Sort(ids)

	return ids
}
