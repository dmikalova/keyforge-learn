package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dmikalova/keyforge-learn/internal/content"
	"github.com/dmikalova/keyforge-learn/internal/web"
)

func newHandler(t *testing.T, fb http.Handler) http.Handler {
	t.Helper()

	c, err := content.Load()
	if err != nil {
		t.Fatal(err)
	}

	return New(Options{Content: c, Feedback: fb}).Handler()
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
		{"/", http.StatusOK, `/static/img/og.jpg"`},
		{"/learn/setup", http.StatusOK, `name="twitter:card" content="summary_large_image"`},
		{"/static/img/og.jpg", http.StatusOK, "\xff\xd8\xff"},
		{"/learn/the-goal", http.StatusOK, "first player to forge three keys"},
		{"/learn/your-turn", http.StatusOK, "Choose a house"},
		{"/learn/first-game", http.StatusOK, "Search the rules →"},
		{"/learn/nope", http.StatusNotFound, "Not found"},
		{"/glossary", http.StatusOK, `id="elusive"`},
		{"/glossary?q=taunt", http.StatusOK, `value="taunt"`},
		{"/robots.txt", http.StatusOK, "User-agent"},
		{"/health", http.StatusOK, "ok"},
		{"/favicon.svg", http.StatusOK, "<svg"},
		{"/", http.StatusOK, `style="fill: var(--primary-container)"`},
		{"/", http.StatusOK, `data-chapter="the-goal"`},
		{"/", http.StatusOK, `title="Not read yet"`},
		{"/learn/setup", http.StatusOK, `<article class="chapter prose" data-chapter="setup">`},
		{"/nope", http.StatusNotFound, "Not found"},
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

	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/learn/the-goal" {
		t.Errorf("GET /learn = %d to %q", rec.Code, rec.Header().Get("Location"))
	}
}

func TestFeedbackButton(t *testing.T) {
	_, off := get(t, newHandler(t, nil), "/")
	if strings.Contains(off, "feedback-open") {
		t.Error("the feedback button shows without a webhook")
	}

	fb := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	_, on := get(t, newHandler(t, fb), "/")
	if !strings.Contains(on, "feedback-open") {
		t.Error("no feedback button with a webhook")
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
