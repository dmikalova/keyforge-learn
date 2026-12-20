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
// The Postgres store has it; a store without it turns the page off.
type Agentics interface {
	OpenAgentic(ctx context.Context) ([]rulings.Agentic, error)
	PromoteAgentic(ctx context.Context, id string, rv rulings.Reviewer) (string, error)
	DiscardAgentic(ctx context.Context, id string, rv rulings.Reviewer) error
}

// agenticRoutes adds the page of the agentic proposals for the agentic
// role.
func (s *Server) agenticRoutes(mux *http.ServeMux) {
	store, ok := s.rulings.(Agentics)
	if !ok {
		return
	}

	guard := func(h func(http.ResponseWriter, *http.Request, Agentics)) http.Handler {
		return s.auth.Middleware(s.backToForm(s.auth.RequireRole(
			http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { h(w, r, store) }),
			client.RoleRulingsAgentic)))
	}

	mux.Handle("GET "+web.AgenticPath, guard(s.agenticList))
	mux.Handle("POST "+web.AgenticPath+"/{id}/promote", sameSite(guard(s.agenticPromote)))
	mux.Handle("POST "+web.AgenticPath+"/{id}/discard", sameSite(guard(s.agenticDiscard)))
}

func (s *Server) agenticList(w http.ResponseWriter, r *http.Request, store Agentics) {
	list, err := store.OpenAgentic(r.Context())
	if err != nil {
		s.log.Error("read the agentic proposals", "error", err)
		http.Error(w, "the proposals could not be read", http.StatusInternalServerError)

		return
	}

	a := web.NewAgenticView(tabs(r, web.TabAgentic), list)
	a.Error = web.AgenticErrors[r.URL.Query().Get("error")]
	a.Done = web.AgenticDone[r.URL.Query().Get("done")]
	a.Promoter = canReview(r)

	v := s.view(r, "Agentic proposals", "The proposals that an agent wrote.", "")
	s.renderPrivate(w, r, web.AgenticPage(v, a))
}

func (s *Server) agenticPromote(w http.ResponseWriter, r *http.Request, store Agentics) {
	_, err := store.PromoteAgentic(r.Context(), r.PathValue("id"), reviewer(r))
	s.agenticBack(w, r, "promoted", err)
}

func (s *Server) agenticDiscard(w http.ResponseWriter, r *http.Request, store Agentics) {
	err := store.DiscardAgentic(r.Context(), r.PathValue("id"), reviewer(r))
	s.agenticBack(w, r, "discarded", err)
}

// agenticBack sends the reader back to the list with the result.
func (s *Server) agenticBack(w http.ResponseWriter, r *http.Request, done string, err error) {
	q := "?done=" + done

	switch {
	case err == nil:
	case errors.Is(err, rulings.ErrNotFound):
		http.Error(w, "no such proposal", http.StatusNotFound)

		return
	case errors.Is(err, rulings.ErrAgenticDecided):
		q = "?error=decided"
	case errors.Is(err, rulings.ErrStale):
		q = "?error=stale"
	case errors.Is(err, rulings.ErrNoChange):
		q = "?error=same"
	case errors.Is(err, rulings.ErrNotValid) && !canReview(r):
		q = "?error=role"
	case errors.Is(err, rulings.ErrNotYourStep):
		q = "?error=step"
		if !canReview(r) {
			q = "?error=role"
		}
	default:
		s.log.Error("decide an agentic proposal", "error", err)

		q = "?error=failed"
	}

	http.Redirect(w, r, web.AgenticPath+q, http.StatusSeeOther)
}
