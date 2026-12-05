package server

import (
	"context"
	"image"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dmikalova/mklv-ui/feedback"

	"github.com/dmikalova/keyforge-learn/internal/content"
	"github.com/dmikalova/keyforge-learn/internal/web"
)

func newHandler(t *testing.T, fb *feedback.Handler) http.Handler {
	t.Helper()

	c, err := content.Load()
	if err != nil {
		t.Fatal(err)
	}

	return New(Options{Content: c, Feedback: fb, PreviewImages: blankImage}).Handler()
}

// blankImage stands in for the bucket images of the chapter previews.
func blankImage(context.Context, string) (image.Image, error) {
	return image.NewRGBA(image.Rect(0, 0, 30, 42)), nil
}

func get(t *testing.T, h http.Handler, path string) (int, string) {
	t.Helper()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, http.NoBody))

	b, _ := io.ReadAll(rec.Body)

	return rec.Code, string(b)
}

func TestRoutes(t *testing.T) {
	h := newHandler(t, nil)

	cases := []struct {
		path string
		code int
		want string
	}{
		{"/", http.StatusOK, "Start the guide"},
		{
			"/",
			http.StatusOK,
			`content="https://learn.keyforge.cards/static/kfui/previews/learn.jpg?v=`,
		},
		{"/learn/setup", http.StatusOK, `name="twitter:card" content="summary_large_image"`},
		{"/static/img/og.jpg", http.StatusOK, "\xff\xd8\xff"},
		{"/learn/setup", http.StatusOK, `content="https://learn.keyforge.cards/og/c/setup.jpg"`},
		{"/og/c/setup.jpg", http.StatusOK, "\xff\xd8\xff"},
		{"/og/c/cards.jpg", http.StatusOK, "\xff\xd8\xff"},
		{"/og/c/nope.jpg", http.StatusNotFound, ""},
		{"/learn/the-goal", http.StatusOK, "first player to forge three keys"},
		{"/learn/your-turn", http.StatusOK, "Choose a house"},
		{"/learn/first-game", http.StatusOK, "Search the rules →"},
		{"/learn/nope", http.StatusNotFound, "Page not found"},
		{"/glossary", http.StatusOK, `id="elusive"`},
		{"/reference", http.StatusOK, "<h2>Fighting</h2>"},
		{
			"/reference",
			http.StatusOK,
			`<link rel="canonical" href="https://learn.keyforge.cards/reference">`,
		},
		{"/glossary?q=taunt", http.StatusOK, `value="taunt"`},
		{"/robots.txt", http.StatusOK, "User-agent"},
		{"/health", http.StatusOK, "ok"},
		{"/favicon.svg", http.StatusOK, "<svg"},
		{"/", http.StatusOK, `fill="var(--primary-container)"`},
		{"/", http.StatusOK, `data-chapter="the-goal"`},
		{"/", http.StatusOK, `title="Not read yet"`},
		{"/learn/setup", http.StatusOK, `<article class="chapter prose" data-chapter="setup">`},
		{"/nope", http.StatusNotFound, "Page not found"},
	}

	for _, c := range cases {
		code, body := get(t, h, c.path)
		if code != c.code {
			t.Errorf("GET %s = %d, want %d", c.path, code, c.code)
		}

		if !strings.Contains(body, c.want) {
			t.Errorf("GET %s has no %q", c.path, c.want)
		}
	}
}

// TestHomeStartsDim checks that the server sends every chapter gem dim and
// the header key inline. learn.js lights the done chapters.
func TestHomeStartsDim(t *testing.T) {
	_, body := get(t, newHandler(t, nil), "/")

	if strings.Contains(body, `<img src="/favicon.svg"`) {
		t.Error("the header key is an image of the default theme")
	}

	if strings.Contains(body, `class="done"`) {
		t.Error("the server marks a chapter as done")
	}

	if n := strings.Count(body, `title="Not read yet"`); n < 2 {
		t.Errorf("%d chapter gems say Not read yet", n)
	}
}

func TestLearnRedirects(t *testing.T) {
	rec := httptest.NewRecorder()
	newHandler(t, nil).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/learn", http.NoBody))

	if rec.Code != http.StatusMovedPermanently ||
		rec.Header().Get("Location") != "/learn/the-goal" {
		t.Errorf("GET /learn = %d to %q", rec.Code, rec.Header().Get("Location"))
	}
}

// sender is a feedback sender that keeps the messages.
type sender struct{ sent []feedback.Message }

func (s *sender) Enabled() bool { return true }

func (s *sender) Send(_ context.Context, m feedback.Message) error {
	s.sent = append(s.sent, m)

	return nil
}

// TestFeedback checks that the feedback form, the ask button of the
// glossary and the privacy line show only with a webhook, and that the post
// is 503 without one.
func TestFeedback(t *testing.T) {
	off := newHandler(t, nil)

	for _, p := range []string{"/", "/glossary"} {
		_, body := get(t, off, p)
		for _, s := range []string{`id="mk-feedback"`, `id="ask"`, "Discord"} {
			if strings.Contains(body, s) {
				t.Errorf("GET %s has %q without a webhook", p, s)
			}
		}
	}

	rec := httptest.NewRecorder()
	off.ServeHTTP(
		rec,
		httptest.NewRequest(http.MethodPost, "/api/feedback", strings.NewReader(`{}`)),
	)

	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("POST /api/feedback without a webhook = %d, want 503", rec.Code)
	}

	s := &sender{}
	on := newHandler(t, feedback.New(feedback.Config{Site: "learn.keyforge.cards", Sender: s}))

	_, body := get(t, on, "/glossary")
	for _, want := range []string{`id="mk-feedback"`, `id="ask"`, "Discord"} {
		if !strings.Contains(body, want) {
			t.Errorf("GET /glossary has no %q with a webhook", want)
		}
	}

	req := httptest.NewRequest(http.MethodPost, "/api/feedback",
		strings.NewReader(`{"message":"hi","page":"https://learn.keyforge.cards/glossary"}`))
	req.Header.Set("Content-Type", "application/json")

	rec = httptest.NewRecorder()
	on.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent || len(s.sent) != 1 {
		t.Errorf("POST /api/feedback = %d, %d sent", rec.Code, len(s.sent))
	}
}

// TestImagesExist checks that every rules image the content links to is a
// static file.
func TestImagesExist(t *testing.T) {
	c, err := content.Load()
	if err != nil {
		t.Fatal(err)
	}

	var all strings.Builder
	for _, e := range c.Entries {
		all.WriteString(string(e.HTML))
	}

	for _, ch := range c.Chapters {
		all.WriteString(string(ch.HTML))
	}

	for _, part := range strings.Split(all.String(), `src="/static/`)[1:] {
		name, _, _ := strings.Cut(part, `"`)
		if !web.HasAsset(name) {
			t.Errorf("no static file %s", name)
		}
	}
}

func TestMovedChapterRedirects(t *testing.T) {
	rec := httptest.NewRecorder()
	newHandler(
		t,
		nil,
	).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/learn/creatures", http.NoBody))

	if rec.Code != http.StatusMovedPermanently ||
		rec.Header().Get("Location") != "/learn/using-cards" {
		t.Errorf("GET /learn/creatures = %d to %q", rec.Code, rec.Header().Get("Location"))
	}
}
