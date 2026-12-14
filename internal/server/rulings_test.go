package server

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dmikalova/login/client"

	"github.com/dmikalova/keyforge-learn/internal/content"
	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

type fakeRulings struct{ list []rulings.Ruling }

func (f fakeRulings) List(_ context.Context, fl rulings.Filter) ([]rulings.Ruling, error) {
	var out []rulings.Ruling

	for _, r := range f.list {
		if fl.Kind == "" || r.Kind == fl.Kind {
			out = append(out, r)
		}
	}

	return out, nil
}

func (f fakeRulings) Get(_ context.Context, id string) (rulings.Ruling, []rulings.Revision, error) {
	for _, r := range f.list {
		if r.ID == id {
			return r, []rulings.Revision{r.Latest}, nil
		}
	}

	return rulings.Ruling{}, nil, rulings.ErrNotFound
}

func (f fakeRulings) Counts(context.Context) (map[string]map[string]int, error) {
	return map[string]map[string]int{"faq": {"published": len(f.list)}}, nil
}

func (f fakeRulings) Page(_ context.Context, page string) (string, time.Time, error) {
	if page != rulings.PageFAQ {
		return "", time.Time{}, rulings.ErrNoPage
	}

	return "==FAQ==\n{{RuleData\n|RulesText=Does [[Anger]] ready?//No.\n|RulesType=FAQ\n}}\n", t0, nil
}

var t0 = time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)

const rulingID = "11111111-2222-3333-4444-555555555555"

func reviewHandler(t *testing.T, store Rulings) (http.Handler, ed25519.PrivateKey) {
	t.Helper()

	c, err := content.Load()
	if err != nil {
		t.Fatal(err)
	}

	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}

	auth := client.New(client.Config{Keys: client.StaticKeys{"k1": pub}})

	return New(Options{
		Content: c, PreviewImages: blankImage, Rulings: store, Auth: auth,
	}).Handler(), priv
}

func token(t *testing.T, priv ed25519.PrivateKey, roles ...string) string {
	t.Helper()

	now := time.Now()

	tok, err := client.Sign(priv, "k1", &client.Claims{
		Issuer:   client.DefaultLoginURL,
		Audience: client.DefaultAudience,
		Subject:  "u1",
		Session:  "s1",
		IssuedAt: now.Unix(),
		Expires:  now.Add(time.Hour).Unix(),
		AuthTime: now.Unix(),
		Name:     "Judge",
		Roles:    roles,
	})
	if err != nil {
		t.Fatal(err)
	}

	return tok
}

func getAs(h http.Handler, path, tok string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, path, http.NoBody)
	r.Header.Set("Accept", "application/json")

	if tok != "" {
		r.AddCookie(&http.Cookie{Name: client.CookieName, Value: tok})
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)

	return rec
}

func TestReviewAccess(t *testing.T) {
	store := fakeRulings{list: []rulings.Ruling{{
		ID: rulingID, Kind: "faq", Authority: "mbr", Status: "published",
		ImportKey: "aa-faq:0", Revisions: 1,
		Latest: rulings.Revision{Number: 1, Change: "import", Content: rulings.Content{
			Question: "Does [[Anger]] ready?", Answer: "'''Yes.'''",
		}},
	}}}

	h, priv := reviewHandler(t, store)

	cases := []struct {
		name, path, tok string
		want            int
		body            string
	}{
		{"signed out", "/rulings/review", "", http.StatusUnauthorized, ""},
		{"no role", "/rulings/review", token(t, priv), http.StatusForbidden, ""},
		{
			"judge",
			"/rulings/review",
			token(t, priv, client.RoleRulingsJudge),
			http.StatusOK,
			"Does Anger ready?",
		},
		{
			"editor",
			"/rulings/review?kind=faq",
			token(t, priv, client.RoleRulingsEditor),
			http.StatusOK,
			"aa-faq:0",
		},
		{
			"other kind",
			"/rulings/review?kind=commentary",
			token(t, priv, client.RoleRulingsEditor),
			http.StatusOK,
			"0 rulings match",
		},
		{
			"card missing",
			"/rulings/review?card=Nope",
			token(t, priv, client.RoleRulingsJudge),
			http.StatusOK,
			"No card has the title",
		},
		{
			"one ruling",
			"/rulings/review/" + rulingID,
			token(t, priv, client.RoleRulingsJudge),
			http.StatusOK,
			"Revision 1",
		},
		{
			"export",
			"/rulings/export/aa-faq",
			token(t, priv, client.RoleRulingsEditor),
			http.StatusOK,
			"|RulesText=Does [[Anger]] ready?//&#39;&#39;&#39;Yes.&#39;&#39;&#39;",
		},
		{
			"export without a source",
			"/rulings/export/aa-ffg",
			token(t, priv, client.RoleRulingsJudge),
			http.StatusOK,
			"No import saved this page yet",
		},
		{
			"export of no page",
			"/rulings/export/nope",
			token(t, priv, client.RoleRulingsJudge),
			http.StatusNotFound,
			"",
		},
		{"export signed out", "/rulings/export/aa-faq", "", http.StatusUnauthorized, ""},
		{
			"no ruling",
			"/rulings/review/nope",
			token(t, priv, client.RoleRulingsJudge),
			http.StatusNotFound,
			"",
		},
	}

	for _, tc := range cases {
		rec := getAs(h, tc.path, tc.tok)
		if rec.Code != tc.want {
			t.Errorf("%s: status %d, want %d", tc.name, rec.Code, tc.want)
			continue
		}

		b, _ := io.ReadAll(rec.Body)
		if tc.body != "" && !bytes.Contains(b, []byte(tc.body)) {
			t.Errorf("%s: body has no %q", tc.name, tc.body)
		}

		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Errorf("%s: Cache-Control %q, want no-store", tc.name, got)
		}

		if got := rec.Header().Get("X-Robots-Tag"); !strings.Contains(got, "noindex") {
			t.Errorf("%s: X-Robots-Tag %q", tc.name, got)
		}
	}
}

func TestReviewOff(t *testing.T) {
	h, priv := reviewHandler(t, nil)

	if rec := getAs(
		h,
		"/rulings/review",
		token(t, priv, client.RoleRulingsJudge),
	); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status %d, want 503", rec.Code)
	}
}
