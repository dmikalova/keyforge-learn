// Package server holds the HTTP routes of keyforge-learn.
package server

import (
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/a-h/templ"
	"github.com/dmikalova/mklv-ui/robots"
	"github.com/dmikalova/mklv-ui/sitemap"
	"github.com/dmikalova/project-standards/web/compress"
	"github.com/dmikalova/project-standards/web/ratelimit"

	"github.com/dmikalova/keyforge-learn/internal/cards"
	"github.com/dmikalova/keyforge-learn/internal/content"
	"github.com/dmikalova/keyforge-learn/internal/web"
)

// Options configure a Server.
type Options struct {
	Content *content.Content
	// Cards is the card dataset for the card images. Nil shows no cards.
	Cards Cards
	// Feedback is the POST handler of the feedback form. Nil turns the form
	// off.
	Feedback http.Handler
	Logger   *slog.Logger
}

// Server serves the guide and the glossary.
type Server struct {
	content  *content.Content
	feedback http.Handler
	log      *slog.Logger
	kinds    []web.KindCount
	cards    Cards
	pages    atomic.Pointer[pages]
}

// New returns a Server.
func New(o Options) *Server {
	s := &Server{
		content:  o.Content,
		feedback: o.Feedback,
		log:      o.Logger,
		kinds:    web.KindCounts(o.Content.Entries),
		cards:    o.Cards,
	}

	if s.log == nil {
		s.log = slog.Default()
	}

	return s
}

// Handler returns the routes.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /{$}", s.home)
	mux.HandleFunc("GET /learn", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/learn/"+s.content.Chapters[0].Slug, http.StatusFound)
	})
	mux.HandleFunc("GET /learn/{slug}", s.chapter)
	for from, to := range movedChapters {
		mux.HandleFunc("GET /learn/"+from, func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/learn/"+to, http.StatusMovedPermanently)
		})
	}
	mux.HandleFunc("GET /glossary", s.glossary)
	mux.HandleFunc("GET /favicon.svg", favicon)
	mux.Handle("GET /robots.txt", robots.Handler(robots.Sitemap(web.Origin+sitemap.Path)))

	sm := sitemap.Handler(sitemap.Static(s.sitemapURLs()...))
	mux.Handle("GET "+sitemap.Path, sm)
	mux.Handle("GET "+sitemap.PartPattern, sm)
	mux.Handle("GET /static/", web.StaticHandler())
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, "ok")
	})
	mux.HandleFunc("/", s.notFound)

	if s.feedback != nil {
		mux.Handle("POST /api/feedback", s.feedback)
	}

	return ratelimit.Wrap(compress.Wrap(securityHeaders(mux), compress.Default), ratelimit.Default)
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}

// movedChapters sends the old address of a renamed chapter to the new one.
var movedChapters = map[string]string{
	"creatures": "using-cards",
}

// pageCache lets browsers and the CDN keep a page for 5 minutes. The pages
// change only with a deploy.
const pageCache = "public, max-age=300"

func (s *Server) view(r *http.Request, title, description, section string) web.PageView {
	return web.PageView{
		Title:       title,
		Description: description,
		Base:        baseURL(r),
		Path:        r.URL.Path,
		Canonical:   web.Canonical(r.URL.Path),
		Section:     section,
		Feedback:    s.feedback != nil,
	}
}

// sitemapURLs lists the pages for search engines: the home page, each guide
// chapter and the glossary. A glossary entry is an anchor on the glossary
// page, not a page. The content has no dates, so no URL has a lastmod.
func (s *Server) sitemapURLs() []sitemap.URL {
	urls := make([]sitemap.URL, 0, len(s.content.Chapters)+2)
	urls = append(urls, sitemap.URL{Loc: web.Canonical("/")})

	for _, ch := range s.content.Chapters {
		urls = append(urls, sitemap.URL{Loc: web.Canonical("/learn/" + ch.Slug)})
	}

	return append(urls, sitemap.URL{Loc: web.Canonical("/glossary")})
}

func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	v := s.view(r,
		"Learn KeyForge",
		"Learn to play KeyForge in ten minutes, then search the whole rulebook as you play.",
		"")
	s.render(w, r, http.StatusOK, web.HomePage(v, s.content.Chapters))
}

func (s *Server) chapter(w http.ResponseWriter, r *http.Request) {
	i, ok := s.content.Chapter(r.PathValue("slug"))
	if !ok {
		s.notFound(w, r)

		return
	}

	ch := s.content.Chapters[i]
	v := s.view(r, ch.Title+" · Learn KeyForge", ch.Summary, "learn")
	s.render(w, r, http.StatusOK, web.ChapterPage(v, s.current().chapters, i))
}

func (s *Server) glossary(w http.ResponseWriter, r *http.Request) {
	v := s.view(r,
		"Glossary · Learn KeyForge",
		"Search every KeyForge rule, keyword and FAQ from the Master Rulebook.",
		"glossary")
	v.Query = strings.TrimSpace(r.URL.Query().Get("q"))
	s.render(w, r, http.StatusOK, web.GlossaryPage(v, s.current().entries, s.kinds))
}

func (s *Server) notFound(w http.ResponseWriter, r *http.Request) {
	v := s.view(r, "Not found · Learn KeyForge", "There is no page here.", "")
	v.Canonical = "" // An error page has no canonical URL.
	s.render(w, r, http.StatusNotFound, web.NotFoundPage(v))
}

func (s *Server) render(w http.ResponseWriter, r *http.Request, status int, c templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")

	if status == http.StatusOK {
		w.Header().Set("Cache-Control", pageCache)
	}

	w.WriteHeader(status)

	if err := c.Render(r.Context(), w); err != nil {
		s.log.Error("render a page", "error", err, "path", r.URL.Path)
	}
}

// baseURL is the scheme and host the client used. Cloud Run ends TLS in
// front of the service and says so in X-Forwarded-Proto.
func baseURL(r *http.Request) string {
	scheme := "https"
	if p := r.Header.Get("X-Forwarded-Proto"); p != "" {
		scheme = p
	} else if r.TLS == nil && isLocal(r.Host) {
		scheme = "http"
	}

	return scheme + "://" + r.Host
}

func isLocal(host string) bool {
	return strings.HasPrefix(host, "localhost") || strings.HasPrefix(host, "127.0.0.1") ||
		strings.HasPrefix(host, "[::1]")
}

// favicon serves the key logo that every keyforge.cards site shares.
func favicon(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "public, max-age=86400")
	http.ServeFileFS(w, r, web.Static, "img/favicon.svg")
}

// Cards is the part of cards.Loader the server uses.
type Cards interface {
	Current() *cards.Snapshot
}

// pages is the content with its <kf-*> tags expanded for one dataset
// version.
type pages struct {
	version  string
	chapters []content.Chapter
	entries  []content.Entry
}

// current returns the expanded content of the current dataset. It expands
// again when the dataset changes. Two requests can expand at the same time;
// both results are the same.
func (s *Server) current() *pages {
	var snap *cards.Snapshot
	if s.cards != nil {
		snap = s.cards.Current()
	}

	version := ""
	if snap != nil {
		version = snap.Version
	}

	if p := s.pages.Load(); p != nil && p.version == version {
		return p
	}

	p := &pages{
		version:  version,
		chapters: slices.Clone(s.content.Chapters),
		entries:  slices.Clone(s.content.Entries),
	}

	for i := range p.chapters {
		p.chapters[i].HTML = web.Expand(p.chapters[i].HTML, snap)
	}

	for i := range p.entries {
		p.entries[i].HTML = web.Expand(p.entries[i].HTML, snap)
	}

	s.pages.Store(p)

	return p
}
