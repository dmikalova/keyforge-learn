// Package server holds the HTTP routes of keyforge-learn.
package server

import (
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/a-h/templ"
	"github.com/dmikalova/project-standards/web/compress"
	"github.com/dmikalova/project-standards/web/ratelimit"

	"github.com/dmikalova/keyforge-learn/internal/content"
	"github.com/dmikalova/keyforge-learn/internal/web"
)

// Options configure a Server.
type Options struct {
	Content *content.Content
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
}

// New returns a Server.
func New(o Options) *Server {
	s := &Server{
		content:  o.Content,
		feedback: o.Feedback,
		log:      o.Logger,
		kinds:    web.KindCounts(o.Content.Entries),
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
	mux.HandleFunc("GET /glossary", s.glossary)
	mux.HandleFunc("GET /favicon.svg", favicon)
	mux.HandleFunc("GET /robots.txt", handleRobots)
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

// pageCache lets browsers and the CDN keep a page for 5 minutes. The pages
// change only with a deploy.
const pageCache = "public, max-age=300"

func (s *Server) view(r *http.Request, title, description, section string) web.PageView {
	return web.PageView{
		Title:       title,
		Description: description,
		Base:        baseURL(r),
		Path:        r.URL.Path,
		Section:     section,
		Feedback:    s.feedback != nil,
	}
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
	s.render(w, r, http.StatusOK, web.ChapterPage(v, s.content.Chapters, i))
}

func (s *Server) glossary(w http.ResponseWriter, r *http.Request) {
	v := s.view(r,
		"Glossary · Learn KeyForge",
		"Search every KeyForge rule, keyword and FAQ from the Master Rulebook.",
		"glossary")
	v.Query = strings.TrimSpace(r.URL.Query().Get("q"))
	s.render(w, r, http.StatusOK, web.GlossaryPage(v, s.content.Entries, s.kinds))
}

func (s *Server) notFound(w http.ResponseWriter, r *http.Request) {
	v := s.view(r, "Not found · Learn KeyForge", "There is no page here.", "")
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
