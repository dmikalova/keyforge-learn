package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/dmikalova/login/idtoken/idtokentest"

	"github.com/dmikalova/keyforge-learn/internal/content"
	"github.com/dmikalova/keyforge-learn/internal/web"
)

const (
	loginRun = "login-run@example.iam.gserviceaccount.com"
	otherRun = "other-run@example.iam.gserviceaccount.com"
	adaID    = "0a0a0a0a-1111-2222-3333-444444444444"
)

// accountDataHandler returns a site with the account data endpoints, a
// store where Ada has the Discord adds on, and the token issuer.
func accountDataHandler(t *testing.T) (http.Handler, *[]string, *idtokentest.Issuer) {
	t.Helper()

	c, err := content.Load()
	if err != nil {
		t.Fatal(err)
	}

	iss, err := idtokentest.New()
	if err != nil {
		t.Fatal(err)
	}

	v := AccountDataVerifier([]string{loginRun})
	v.Keys = iss.Keys()
	follows := &[]string{adaID}

	h := New(Options{
		Content: c, PreviewImages: blankImage, Rulings: fakeRulings{follows: follows},
		AccountData: v,
	}).Handler()

	return h, follows, iss
}

func callAs(
	t *testing.T, h http.Handler, iss *idtokentest.Issuer, method, path, account, audience string,
) *httptest.ResponseRecorder {
	t.Helper()

	r := httptest.NewRequest(method, path, nil)

	if account != "" {
		tok, err := iss.Token(audience, account, time.Now())
		if err != nil {
			t.Fatal(err)
		}

		r.Header.Set("Authorization", "Bearer "+tok)
	}

	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	return w
}

// TestAccountDataAuth checks that only the login service gets through.
func TestAccountDataAuth(t *testing.T) {
	h, follows, iss := accountDataHandler(t)

	for _, tg := range []struct{ method, path string }{
		{http.MethodGet, "/internal/users/" + adaID + "/export"},
		{http.MethodDelete, "/internal/users/" + adaID},
	} {
		for _, c := range []struct {
			name, account, audience string
			want                    int
		}{
			{"no token", "", "", http.StatusUnauthorized},
			{"other audience", loginRun, "https://gallery.keyforge.cards", http.StatusUnauthorized},
			{"other account", otherRun, web.Origin, http.StatusForbidden},
		} {
			if w := callAs(t, h, iss, tg.method, tg.path, c.account, c.audience); w.Code != c.want {
				t.Errorf("%s %s, %s: %d, want %d", tg.method, tg.path, c.name, w.Code, c.want)
			}
		}
	}

	if !slices.Contains(*follows, adaID) {
		t.Fatal("a refused call changed the data")
	}

	if w := callAs(t, h, iss, http.MethodDelete, "/internal/users/not-an-id", loginRun,
		web.Origin); w.Code != http.StatusBadRequest {
		t.Errorf("a bad ID: %d", w.Code)
	}
}

// TestAccountDataExportAndDelete checks the export, then the delete.
func TestAccountDataExportAndDelete(t *testing.T) {
	h, follows, iss := accountDataHandler(t)

	w := callAs(t, h, iss, http.MethodGet, "/internal/users/"+adaID+"/export", loginRun, web.Origin)
	if w.Code != http.StatusOK {
		t.Fatalf("export: %d %s", w.Code, w.Body)
	}

	var got struct {
		Site          string `json:"site"`
		DiscordFollow bool   `json:"discord_follow"`
	}

	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}

	if got.Site != accountDataSite || !got.DiscordFollow {
		t.Errorf("export %s", w.Body)
	}

	w = callAs(t, h, iss, http.MethodDelete, "/internal/users/"+adaID, loginRun, web.Origin)
	if w.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", w.Code, w.Body)
	}

	if slices.Contains(*follows, adaID) {
		t.Error("the delete kept the Discord follow")
	}
}

// TestAccountDataOff checks that the endpoints answer 503 without a
// verifier, and do not claim a delete.
func TestAccountDataOff(t *testing.T) {
	c, err := content.Load()
	if err != nil {
		t.Fatal(err)
	}

	h := New(Options{Content: c, PreviewImages: blankImage, Rulings: fakeRulings{}}).Handler()
	r := httptest.NewRequest(http.MethodDelete, "/internal/users/"+adaID, nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	if w.Code != http.StatusServiceUnavailable {
		t.Errorf("delete without a verifier: %d", w.Code)
	}
}
