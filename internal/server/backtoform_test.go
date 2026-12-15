package server

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/dmikalova/login/client"
)

func TestSignedOutPostGoesBackToTheForm(t *testing.T) {
	t.Parallel()

	h, priv := reviewHandler(t, fakeRulings{})

	past := time.Now().Add(-time.Hour)

	expired, err := client.Sign(priv, "k1", &client.Claims{
		Issuer:   client.DefaultLoginURL,
		Audience: client.DefaultAudience,
		Subject:  "u1",
		Session:  "s1",
		IssuedAt: past.Add(-time.Hour).Unix(),
		Expires:  past.Unix(),
		AuthTime: past.Unix(),
		Roles:    []string{client.RoleRulingsJudge},
	})
	if err != nil {
		t.Fatal(err)
	}

	form := "https://example.com/rulings/review/" + rulingID

	for _, tc := range []struct {
		name, tok, ref, want string
	}{
		{"expired", expired, form, "/refresh?return=" + url.QueryEscape(form)},
		{"signed out", "", form, "/?return=" + url.QueryEscape(form)},
		{
			"another site", "", "https://other.example/x",
			"/?return=" + url.QueryEscape("https://example.com/rulings/review"),
		},
	} {
		r := httptest.NewRequest(
			http.MethodPost,
			"/rulings/review/"+rulingID+"/edit",
			strings.NewReader("answer=Yes."),
		)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Sec-Fetch-Site", "same-origin")
		r.Header.Set("Referer", tc.ref)

		if tc.tok != "" {
			r.AddCookie(&http.Cookie{Name: client.CookieName, Value: tc.tok})
		}

		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)

		if rec.Code != http.StatusSeeOther ||
			!strings.HasSuffix(rec.Header().Get("Location"), tc.want) {
			t.Errorf("%s: %d %q, want a redirect ending %q",
				tc.name, rec.Code, rec.Header().Get("Location"), tc.want)
		}
	}
}
