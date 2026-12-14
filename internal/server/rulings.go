package server

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/dmikalova/login/client"

	"github.com/dmikalova/keyforge-learn/internal/cards"
	"github.com/dmikalova/keyforge-learn/internal/rulings"
	"github.com/dmikalova/keyforge-learn/internal/web"
)

// Rulings is the part of the rulings store that the review reads.
type Rulings interface {
	List(ctx context.Context, f rulings.Filter) ([]rulings.Ruling, error)
	Get(ctx context.Context, id string) (rulings.Ruling, []rulings.Revision, error)
	Counts(ctx context.Context) (map[string]map[string]int, error)
	Page(ctx context.Context, page string) (string, time.Time, error)
}

// reviewRoles are the login roles that open the review.
var reviewRoles = []string{client.RoleRulingsJudge, client.RoleRulingsEditor}

// reviewRoutes adds the rulings review. Without a store the routes answer
// 503, so a missing database does not look like a missing page.
func (s *Server) reviewRoutes(mux *http.ServeMux) {
	guard := func(h http.HandlerFunc) http.Handler {
		if s.rulings == nil {
			return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				http.Error(w, "the rulings are off", http.StatusServiceUnavailable)
			})
		}

		return s.auth.Middleware(s.auth.RequireRole(h, reviewRoles...))
	}

	mux.Handle("GET "+web.ReviewPath, guard(s.reviewList))
	mux.Handle("GET "+web.ReviewPath+"/{id}", guard(s.reviewRuling))
	mux.Handle("GET "+web.ExportPath+"/{page}", guard(s.reviewExport))
}

// reviewExport shows the wikitext of an Archon Arcana page with the newest
// rulings, to copy into the wiki editor.
func (s *Server) reviewExport(w http.ResponseWriter, r *http.Request) {
	p, ok := rulings.PageByKey(r.PathValue("page"))
	if !ok {
		http.Error(w, "no Archon Arcana page has this name", http.StatusNotFound)

		return
	}

	ctx := r.Context()
	e := web.ExportView{Page: p}

	source, at, err := s.rulings.Page(ctx, p.Key)
	if errors.Is(err, rulings.ErrNoPage) {
		e.Missing, err = true, nil
	}

	var list []rulings.Ruling
	if err == nil && !e.Missing {
		list, err = s.rulings.List(ctx, rulings.Filter{Kind: p.Kind})
	}

	if err != nil {
		s.log.Error("read the export", "page", p.Key, "error", err)
		http.Error(w, "the export could not be read", http.StatusInternalServerError)

		return
	}

	if !e.Missing {
		byIndex, added := rulings.ExportParts(p, list)
		e.Text, e.Changed = rulings.Export(source, p, byIndex, added)
		e.Added = len(added)
		e.Imported = at.UTC().Format(time.DateOnly)
	}

	v := s.view(r, "Export "+p.Name, "The Archon Arcana wikitext of the rulings.", "")
	s.renderPrivate(w, r, web.ExportPage(v, e))
}

func (s *Server) snapshot() *cards.Snapshot {
	if s.cards == nil {
		return nil
	}

	return s.cards.Current()
}

func (s *Server) reviewList(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	l := web.ReviewList{
		Kind:      q.Get("kind"),
		Status:    q.Get("status"),
		Card:      strings.TrimSpace(q.Get("card")),
		Text:      strings.TrimSpace(q.Get("q")),
		Unmatched: q.Get("unmatched") != "",
	}

	f := rulings.Filter{Kind: l.Kind, Status: l.Status, Text: l.Text, Unmatched: l.Unmatched}
	snap := s.snapshot()

	if l.Card != "" {
		f.Cards = snap.IDsByTitle(l.Card)
		l.CardMissing = len(f.Cards) == 0
	}

	ctx := r.Context()

	var err error

	if !l.CardMissing {
		var list []rulings.Ruling

		list, err = s.rulings.List(ctx, f)
		for _, x := range list {
			l.Items = append(l.Items, web.NewRulingItem(x, snap))
		}
	}

	if err == nil {
		l.Counts, err = s.rulings.Counts(ctx)
	}

	if err != nil {
		s.log.Error("read the rulings", "error", err)
		http.Error(w, "the rulings could not be read", http.StatusInternalServerError)

		return
	}

	v := s.view(r, "Rulings review", "The review of the KeyForge rulings.", "")
	s.renderPrivate(w, r, web.ReviewPage(v, l))
}

func (s *Server) reviewRuling(w http.ResponseWriter, r *http.Request) {
	ru, revs, err := s.rulings.Get(r.Context(), r.PathValue("id"))
	if errors.Is(err, rulings.ErrNotFound) {
		http.Error(w, "no ruling has this ID", http.StatusNotFound)

		return
	}

	if err != nil {
		s.log.Error("read a ruling", "error", err)
		http.Error(w, "the ruling could not be read", http.StatusInternalServerError)

		return
	}

	snap := s.snapshot()
	items := make([]web.RevisionItem, 0, len(revs))

	for _, v := range revs {
		items = append(items, web.NewRevisionItem(v, snap))
	}

	v := s.view(r, "Ruling "+ru.ImportKey, "A KeyForge ruling and its history.", "")
	s.renderPrivate(w, r, web.RulingPage(v, web.NewRulingItem(ru, snap), items))
}
