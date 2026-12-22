package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/dmikalova/login/client"

	"github.com/dmikalova/keyforge-learn/internal/content"
	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

// fakeDiscordUsers are the users of the login service by Discord account.
// A key with noDiscord in front is a user without a Discord account.
type fakeDiscordUsers map[string]client.ServiceUser

const noDiscord = "no-discord:"

func (f fakeDiscordUsers) DiscordUser(
	_ context.Context, secret, id string,
) (client.ServiceUser, error) {
	if secret != "login-key" {
		return client.ServiceUser{}, http.ErrNoCookie
	}

	u, ok := f[id]
	if !ok {
		return client.ServiceUser{}, client.ErrNoUser
	}

	return u, nil
}

func (f fakeDiscordUsers) RoleUsers(
	_ context.Context, secret, role string,
) ([]client.ServiceUser, error) {
	if secret != "login-key" {
		return nil, http.ErrNoCookie
	}

	var users []client.ServiceUser

	for _, u := range f {
		if u.HasRole(role) {
			users = append(users, client.ServiceUser{ID: u.ID, Name: u.Name})
		}
	}

	slices.SortFunc(
		users,
		func(a, b client.ServiceUser) int { return strings.Compare(a.Name, b.Name) },
	)

	return users, nil
}

func (f fakeDiscordUsers) UserByID(
	_ context.Context, secret, userID string,
) (client.ServiceUser, error) {
	if secret != "login-key" {
		return client.ServiceUser{}, http.ErrNoCookie
	}

	for discordID, u := range f {
		if u.ID == userID {
			if !strings.HasPrefix(discordID, noDiscord) {
				u.DiscordID = discordID
			}

			return u, nil
		}
	}

	return client.ServiceUser{}, client.ErrNoUser
}

func TestBotVerdict(t *testing.T) {
	c, err := content.Load()
	if err != nil {
		t.Fatal(err)
	}

	var verdicts, edits, marks []string

	store := fakeRulings{verdicts: &verdicts, edits: &edits, discord: &marks}
	users := fakeDiscordUsers{
		"d-judge": {ID: "u-j", Username: "judge", Roles: []string{client.RoleCodexJudge}},
		"d-both": {ID: "u-b", Name: "Both", Roles: []string{
			client.RoleCodexJudge, client.RoleCodexEditor,
		}},
		"d-editor": {ID: "u-e", Name: "Editor", Roles: []string{client.RoleCodexEditor}},
		"d-none":   {ID: "u-n", Name: "Player"},
	}
	h := New(Options{
		Content: c, PreviewImages: blankImage, Rulings: store, BotSecret: "s3cret",
		LoginSecret: "login-key", DiscordUsers: users,
	}).Handler()

	post := func(body string) (int, string) {
		r := httptest.NewRequest(http.MethodPost, VerdictPath, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer s3cret")

		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)

		var out map[string]string
		_ = json.Unmarshal(w.Body.Bytes(), &out)

		return w.Code, out["error"] + out["status"]
	}

	verdict := func(discord, v, role string, rev int) string {
		b, _ := json.Marshal(BotVerdict{
			RulingID: rulingID, Revision: rev, DiscordID: discord, Verdict: v, Role: role,
		})

		return string(b)
	}

	cases := []struct {
		name, body string
		code       int
		out        string
	}{
		{"judge approval", verdict("d-judge", "approve", "judge", 1), 200, rulings.StatusDraft},
		{"changes without a note", verdict("d-both", "changes", "judge", 1), 200,
			rulings.StatusDraft},
		{"no account", verdict("d-x", "approve", "judge", 1), 409, VerdictNoAccount},
		{"no role", verdict("d-none", "approve", "judge", 1), 409, VerdictNoRole},
		{"an editor reaction", verdict("d-both", "approve", "editor", 1), 400, ""},
		{"an editor who is not a judge", verdict("d-editor", "approve", "judge", 1), 409,
			VerdictNoRole},
		{"stale", verdict("d-judge", "approve", "judge", 2), 409, VerdictStale},
		{"bad verdict", verdict("d-judge", "skip", "judge", 1), 400, ""},
		{"bad role", verdict("d-judge", "approve", "admin", 1), 400, ""},
		{"not JSON", "{", 400, ""},
		{"removed reaction", `{"ruling_id":"` + rulingID +
			`","revision":1,"discord_id":"d-judge","verdict":"approve","role":"judge","retract":true}`,
			200, rulings.StatusDraft},
	}

	for _, tc := range cases {
		if code, out := post(tc.body); code != tc.code || out != tc.out {
			t.Errorf("%s: %d %q, want %d %q", tc.name, code, out, tc.code, tc.out)
		}
	}

	// Only the judge reactions are verdicts.
	if len(verdicts) != 2 || verdicts[0] != rulingID+" 1 approve  u-j" ||
		verdicts[1] != rulingID+" 1 changes  u-b" {
		t.Errorf("verdicts %q", verdicts)
	}

	// Each saved verdict keeps the Discord user of its reaction.
	if len(marks) != 2 || marks[0] != rulingID+" 1 u-j approve d-judge" ||
		marks[1] != rulingID+" 1 u-b changes d-both" {
		t.Errorf("marks %q", marks)
	}

	if len(edits) != 1 || edits[0] != "retract "+rulingID+" 1 u-j approve judge" {
		t.Errorf("retracts %q", edits)
	}

	off := New(Options{Content: c, PreviewImages: blankImage, Rulings: store, BotSecret: "s3cret",
		DiscordUsers: users}).Handler()

	r := httptest.NewRequest(http.MethodPost, VerdictPath,
		strings.NewReader(verdict("d-judge", "approve", "judge", 1)))
	r.Header.Set("Authorization", "Bearer s3cret")

	w := httptest.NewRecorder()
	if off.ServeHTTP(w, r); w.Code != http.StatusServiceUnavailable {
		t.Errorf("without a login secret: %d", w.Code)
	}
}
