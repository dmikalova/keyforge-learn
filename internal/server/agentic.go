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
// role. The proposals show in the proposal queue.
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
		web.QueuePath+"#agentic", http.StatusMovedPermanently))
	mux.Handle("POST "+web.AgenticPath+"/{id}/promote", sameSite(guard(s.agenticPromote)))
	mux.Handle("POST "+web.AgenticPath+"/{id}/discard", sameSite(guard(s.agenticDiscard)))
}

// agenticView is the agentic part of the proposal queue for the agentic
// role, or nil for another reader.
func (s *Server) agenticView(r *http.Request) (*web.AgenticView, error) {
	if s.agentics == nil || !client.UserFrom(r.Context()).HasRole(client.RoleCodexJudgeAgentic) {
		return nil, nil
	}

	list, err := s.agentics.OpenAgentic(r.Context())
	if err != nil {
		return nil, err
	}

	a := web.NewAgenticView(s.tabs(r, web.TabQueue), list)
	a.Error = web.AgenticErrors[r.URL.Query().Get("agentic_error")]
	a.Done = web.AgenticDone[r.URL.Query().Get("agentic_done")]
	a.Promoter = canReview(r)

	return &a, nil
}

func (s *Server) agenticPromote(w http.ResponseWriter, r *http.Request, store Agentics) {
	_, err := store.PromoteAgentic(r.Context(), r.PathValue("id"), reviewer(r))
	s.agenticBack(w, r, "promoted", err)
}

func (s *Server) agenticDiscard(w http.ResponseWriter, r *http.Request, store Agentics) {
	err := store.DiscardAgentic(r.Context(), r.PathValue("id"), reviewer(r))
	s.agenticBack(w, r, "discarded", err)
}

// agenticBack sends the reader back to the proposal queue with the result.
func (s *Server) agenticBack(w http.ResponseWriter, r *http.Request, done string, err error) {
	q := "?agentic_done=" + done

	switch {
	case err == nil:
	case errors.Is(err, rulings.ErrNotFound):
		http.Error(w, "no such proposal", http.StatusNotFound)

		return
	case errors.Is(err, rulings.ErrAgenticDecided):
		q = "?agentic_error=decided"
	case errors.Is(err, rulings.ErrStale):
		q = "?agentic_error=stale"
	case errors.Is(err, rulings.ErrNoChange):
		q = "?agentic_error=same"
	case errors.Is(err, rulings.ErrNotValid) && !canReview(r):
		q = "?agentic_error=role"
	case errors.Is(err, rulings.ErrNotYourStep):
		q = "?agentic_error=step"
		if !canReview(r) {
			q = "?agentic_error=role"
		}
	default:
		s.log.Error("decide an agentic proposal", "error", err)

		q = "?agentic_error=failed"
	}

	http.Redirect(w, r, web.QueuePath+q+"#agentic", http.StatusSeeOther)
}
