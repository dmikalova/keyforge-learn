package server

import (
	"context"
	"errors"
	"net/http"

	"github.com/dmikalova/login/client"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
	"github.com/dmikalova/keyforge-learn/internal/web"
)

// Agentics is the part of the rulings store for the agentic proposals.
type Agentics interface {
	OpenAgentic(ctx context.Context) ([]rulings.Agentic, error)
	PromoteAgentic(ctx context.Context, id string, rv rulings.Reviewer) (string, error)
	DiscardAgentic(ctx context.Context, id string, rv rulings.Reviewer) error
}

// agenticRoutes adds the forms of the agentic proposals for the agentic
// role. The proposals show in the review queue.
func (s *Server) agenticRoutes(mux *http.ServeMux) {
	store := s.agentics
	if store == nil {
		return
	}

	guard := func(h func(http.ResponseWriter, *http.Request, Agentics)) http.Handler {
		return s.auth.Middleware(s.backToForm(s.auth.RequireRole(
			http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { h(w, r, store) }),
			client.RoleCodexJudgeAgentic)))
	}

	mux.Handle("GET "+web.AgenticPath, http.RedirectHandler(
		web.QueuePath, http.StatusMovedPermanently))
	mux.Handle("POST "+web.AgenticPath+"/{id}/promote", sameSite(guard(s.agenticPromote)))
	mux.Handle("POST "+web.AgenticPath+"/{id}/discard", sameSite(guard(s.agenticDiscard)))
}

// agenticNext is the agentic step of the review queue for the agentic
// role, or nil for another reader.
func (s *Server) agenticNext(r *http.Request) (*web.AgenticNext, error) {
	if s.agentics == nil || !client.UserFrom(r.Context()).HasRole(client.RoleCodexJudgeAgentic) {
		return nil, nil
	}

	list, err := s.agentics.OpenAgentic(r.Context())
	if err != nil {
		return nil, err
	}

	a := web.NewAgenticNext(list, client.UserFrom(r.Context()).HasRole(client.RoleCodexJudge))

	return &a, nil
}

func (s *Server) agenticPromote(w http.ResponseWriter, r *http.Request, store Agentics) {
	_, err := store.PromoteAgentic(r.Context(), r.PathValue("id"), reviewer(r))
	s.agenticBack(w, r, "promoted", err)
}

func (s *Server) agenticDiscard(w http.ResponseWriter, r *http.Request, store Agentics) {
	err := store.DiscardAgentic(r.Context(), r.PathValue("id"), reviewer(r))
	s.agenticBack(w, r, "rejected", err)
}

// agenticBack sends the reader back to the review queue with the result.
func (s *Server) agenticBack(w http.ResponseWriter, r *http.Request, done string, err error) {
	q := "?done=agentic_" + done

	switch {
	case err == nil:
	case errors.Is(err, rulings.ErrNotFound):
		http.Error(w, "no such proposal", http.StatusNotFound)

		return
	case errors.Is(err, rulings.ErrAgenticDecided):
		q = "?error=agentic_decided"
	case errors.Is(err, rulings.ErrStale):
		q = "?error=agentic_stale"
	case errors.Is(err, rulings.ErrNoChange):
		q = "?error=agentic_same"
	case errors.Is(err, rulings.ErrNotValid) && !canReview(r):
		q = "?error=agentic_role"
	case errors.Is(err, rulings.ErrNotYourStep):
		q = "?error=agentic_step"
		if !canReview(r) {
			q = "?error=agentic_role"
		}
	default:
		s.log.Error("decide an agentic proposal", "error", err)

		q = "?error=agentic_failed"
	}

	http.Redirect(w, r, web.QueuePath+q, http.StatusSeeOther)
}
