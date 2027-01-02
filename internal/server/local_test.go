package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	kfgroups "github.com/dmikalova/keyforge-data/groups"
	"github.com/dmikalova/mklv-ui/feedback"

	"github.com/dmikalova/keyforge-learn/internal/content"
	"github.com/dmikalova/keyforge-learn/internal/groups"
)

// fixedGroups is a group list that does not change.
type fixedGroups struct{ d *groups.Directory }

func (f fixedGroups) Current() *groups.Directory { return f.d }

func localHandler(t *testing.T, g Groups, submit *feedback.Handler) http.Handler {
	t.Helper()

	c, err := content.Load()
	if err != nil {
		t.Fatal(err)
	}

	return New(Options{
		Content:       c,
		Groups:        g,
		Submissions:   submit,
		PreviewImages: blankImage,
	}).Handler()
}

func testDirectory(t *testing.T) *groups.Directory {
	t.Helper()

	f, err := kfgroups.Parse([]byte(`{"updated": "2026-12-04", "groups": [
		{"id": "seattle-club", "name": "Seattle Club", "kind": "club",
		 "country": "United States", "region": "Washington", "city": "Seattle",
		 "lat": 47.6, "lng": -122.3, "source": {"name": "Test"}, "checked": "2026-12-04"}
	]}`))
	if err != nil {
		t.Fatal(err)
	}

	return groups.NewDirectory(f)
}

// TestLocal checks the group finder with a list, without a list, and the
// card at the end of the guide.
func TestLocal(t *testing.T) {
	h := localHandler(t, fixedGroups{testDirectory(t)}, nil)

	code, body := get(t, h, "/local")
	if code != http.StatusOK {
		t.Fatalf("GET /local = %d", code)
	}

	for _, want := range []string{
		`<details class="country" id="united-states">`,
		`data-lat="47.6" data-lng="-122.3"`,
		`id="locate"`,
		"playstile.com",
		"#find-local-groups",
		"Sleeves are optional",
		"The form is off right now",
		`<link rel="canonical" href="https://learn.keyforge.cards/local">`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("GET /local has no %q", want)
		}
	}

	_, body = get(t, localHandler(t, nil, nil), "/local")
	if !strings.Contains(body, `id="empty-groups"`) || strings.Contains(body, `id="locate"`) {
		t.Error("GET /local without a list does not show the empty list")
	}

	_, body = get(t, h, "/learn/first-game")
	if !strings.Contains(body, `class="find-group"`) {
		t.Error("the last chapter has no group finder card")
	}

	_, body = get(t, h, "/learn/setup")
	if strings.Contains(body, `class="find-group"`) {
		t.Error("a chapter before the last has the group finder card")
	}
}

// TestGroupSubmissions checks that the form shows and posts only with a
// webhook, and that the post sends the fields.
func TestGroupSubmissions(t *testing.T) {
	rec := httptest.NewRecorder()
	localHandler(t, nil, nil).ServeHTTP(
		rec,
		httptest.NewRequest(http.MethodPost, "/api/groups", strings.NewReader(`{}`)),
	)

	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("POST /api/groups without a webhook = %d, want 503", rec.Code)
	}

	s := &sender{}
	if Submissions("", nil).Enabled() {
		t.Error("the form is on without a webhook")
	}

	submit := feedback.New(feedback.Config{
		Site:         "learn.keyforge.cards",
		Sender:       s,
		MessageField: "name",
		MaxMessage:   100,
		Describe:     describeSubmission,
	})
	h := localHandler(t, nil, submit)

	_, body := get(t, h, "/local")
	if !strings.Contains(body, `id="group-form"`) {
		t.Error("GET /local has no form with a webhook")
	}

	if !strings.Contains(body, `<select class="mk-select mk-block" name="kind">`) {
		t.Error("the kind select of the form has no mk-select class")
	}

	req := httptest.NewRequest(http.MethodPost, "/api/groups", strings.NewReader(
		`{"name":"Seattle Club","kind":"club","city":"Seattle","schedule":"Thursdays",`+
			`"page":"https://learn.keyforge.cards/local"}`))
	req.Header.Set("Content-Type", "application/json")

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent || len(s.sent) != 1 {
		t.Fatalf("POST /api/groups = %d, %d sent", rec.Code, len(s.sent))
	}

	var names []string
	for _, f := range s.sent[0].Fields {
		names = append(names, f.Name+"="+f.Value)
	}

	got := strings.Join(names, " ")
	if !strings.Contains(got, "Kind=club City=Seattle When=Thursdays") {
		t.Errorf("the fields of the post = %q", got)
	}
}
