package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"time"

	"github.com/dmikalova/login/idtoken"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
	"github.com/dmikalova/keyforge-learn/internal/web"
)

// accountDataTimeout bounds one export or delete of the rulings data of a
// person.
const accountDataTimeout = 20 * time.Second

// accountDataSite names this site in the data export of the login service.
const accountDataSite = "learn.keyforge.cards"

// userIDRe matches a login user ID: a UUID.
var userIDRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// AccountDataVerifier returns the check of the calls of the login service
// to the account data endpoints. The token must be for this site and name
// a service account of callers. No callers turns every call away.
func AccountDataVerifier(callers []string) *idtoken.Verifier {
	return &idtoken.Verifier{Audience: web.Origin, Allowed: callers}
}

// accountDataRoutes adds the endpoints that the login service calls when a
// person exports or deletes their account (login ADR 0004).
func (s *Server) accountDataRoutes(mux *http.ServeMux) {
	mux.Handle("GET /internal/users/{id}/export", s.loginOnly(s.exportUser))
	mux.Handle("DELETE /internal/users/{id}", s.loginOnly(s.deleteUser))
}

// loginOnly lets a request through only with a good ID token of an allowed
// service account and a rulings store.
func (s *Server) loginOnly(h http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")

		if s.accountData == nil {
			http.Error(w, "the account data endpoints are off", http.StatusServiceUnavailable)

			return
		}

		caller, err := s.accountData.Check(r.Context(), r)

		switch {
		case errors.Is(err, idtoken.ErrNotAllowed):
			s.log.Warn("account data: the caller is not allowed", "caller", caller)
			http.Error(w, "the caller is not allowed", http.StatusForbidden)

			return
		case err != nil:
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "a Google ID token is needed", http.StatusUnauthorized)

			return
		}

		if !userIDRe.MatchString(r.PathValue("id")) {
			http.Error(w, "not a valid user ID", http.StatusBadRequest)

			return
		}

		if s.rulings == nil {
			http.Error(w, "the rulings store is off", http.StatusServiceUnavailable)

			return
		}

		h(w, r)
	})
}

// accountExport is the answer of the export endpoint.
type accountExport struct {
	Site string `json:"site"`
	rulings.UserData
}

func (s *Server) exportUser(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), accountDataTimeout)
	defer cancel()

	d, err := s.rulings.ExportUser(ctx, r.PathValue("id"))
	if err != nil {
		s.log.Error("account data: export", "error", err)
		http.Error(w, "the export failed", http.StatusInternalServerError)

		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(accountExport{Site: accountDataSite, UserData: d})
}

func (s *Server) deleteUser(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), accountDataTimeout)
	defer cancel()

	if err := s.rulings.DeleteUser(ctx, r.PathValue("id")); err != nil {
		s.log.Error("account data: delete", "error", err)
		http.Error(w, "the delete failed", http.StatusInternalServerError)

		return
	}

	s.log.Info("account data: deleted the rulings data of a person")
	w.WriteHeader(http.StatusNoContent)
}
