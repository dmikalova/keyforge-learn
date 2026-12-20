package server

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/login/client"

	"github.com/dmikalova/keyforge-learn/internal/cards"
	"github.com/dmikalova/keyforge-learn/internal/content"
	"github.com/dmikalova/keyforge-learn/internal/rulings"
	"github.com/dmikalova/keyforge-learn/internal/web"
)

type staticCards struct{ snap *cards.Snapshot }

func (s staticCards) Current() *cards.Snapshot { return s.snap }

func cardsHandler(t *testing.T, store Rulings) (http.Handler, ed25519.PrivateKey) {
	t.Helper()

	c, err := content.Load()
	if err != nil {
		t.Fatal(err)
	}

	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}

	snap := cards.NewSnapshot(&card.Dataset{Version: "v1", Cards: []card.Card{
		{ID: "anger", Title: "Anger", House: "brobnar", Type: "action"},
		{ID: "drecker", Title: "Drecker", House: "logos", Type: "creature"},
		{ID: "drecker-eviltwin", Title: "Drecker", House: "logos", Type: "creature"},
	}})

	return New(Options{
		Content: c, PreviewImages: blankImage, Rulings: store, Cards: staticCards{snap},
		Auth:        client.New(client.Config{Keys: client.StaticKeys{"k1": pub}}),
		LoginSecret: "login-key", DiscordUsers: fakeDiscordUsers{
			noDiscord + "u1": {ID: "u1", Roles: client.Roles},
		},
		AASource: func(ctx context.Context, p rulings.AAPage) (string, error) {
			src, _, err := fakeRulings{}.Page(ctx, p.Key)

			return src, err
		},
	}).Handler(), priv
}

func TestEditCards(t *testing.T) {
	var edits []string

	store := fakeRulings{edits: &edits, list: []rulings.Ruling{{
		ID: rulingID, Kind: rulings.KindFAQ, Status: "published", First: rulings.ChangeImport,
		Latest: rulings.Revision{Number: 1, Content: rulings.Content{
			Question: "Q?", Answer: "A.", Cards: []string{"drecker-eviltwin"},
		}},
	}}}
	h, priv := cardsHandler(t, store)
	judge := token(t, priv, client.RoleCodexJudge)
	page := "/manage/review/" + rulingID

	if body := getAs(
		h,
		page,
		judge,
	).Body.String(); !strings.Contains(
		body,
		`name="cards" type="text" value="Drecker (Evil Twin)"`,
	) {
		t.Error("the edit form has no cards field with the evil twin")
	}

	post := func(cardField string) *httptest.ResponseRecorder {
		form := url.Values{
			"revision": {"1"},
			"question": {"Q?"},
			"answer":   {"New."},
			"from":     {"ruling"},
		}
		if cardField != "-" {
			form.Set("cards", cardField)
		}

		return postAs(h, page+"/edit", judge, form, "same-origin")
	}

	if rec := post("Drecker (Evil Twin)"); rec.Code != http.StatusSeeOther {
		t.Fatalf("same cards: %d", rec.Code)
	}

	if rec := post("Anger, Drecker"); rec.Code != http.StatusSeeOther {
		t.Fatalf("new cards: %d", rec.Code)
	}

	if rec := post("Nope"); rec.Header().Get("Location") != page+"?error=cards" {
		t.Errorf("unknown card: %q", rec.Header().Get("Location"))
	}

	want := []string{
		rulingID + " 1 Q?|New.| u1",
		rulingID + " 1 Q?|New.| u1 cards=anger,drecker,drecker-eviltwin •Anger•Drecker•",
	}
	if !slices.Equal(edits, want) {
		t.Errorf("edits = %q", edits)
	}
}

func TestMergeKeepsCards(t *testing.T) {
	var ends []string

	store := fakeRulings{ends: &ends, list: []rulings.Ruling{
		{
			ID: rulingID, Kind: rulings.KindCommentary, Status: "draft", First: rulings.ChangeNew,
			Latest: rulings.Revision{Number: 1, Content: rulings.Content{
				Answer: "Drecker takes it.", Cards: []string{"anger", "drecker"},
			}},
		},
		{
			ID:     originalID,
			Kind:   rulings.KindCommentary,
			Status: "published",
			First:  rulings.ChangeImport,
			Latest: rulings.Revision{Number: 1, Content: rulings.Content{
				Answer: "Drecker takes it all.", Cards: []string{"drecker"},
			}},
		},
	}}
	h, priv := cardsHandler(t, store)
	judge := token(t, priv, client.RoleCodexJudge)

	for _, edit := range []string{"1", ""} {
		form := url.Values{
			"revision": {"1"},
			"change":   {"duplicate"},
			"original": {originalID},
			"edit":     {edit},
		}
		if rec := postAs(
			h,
			"/manage/review/"+rulingID+"/end",
			judge,
			form,
			"same-origin",
		); rec.Code != http.StatusSeeOther {
			t.Fatalf("merge: %d", rec.Code)
		}
	}

	want := []string{
		rulingID + " 1 duplicate " + originalID + "  edit cards=anger,drecker •Anger•Drecker•",
		rulingID + " 1 duplicate " + originalID + " ",
	}
	if !slices.Equal(ends, want) {
		t.Errorf("ends = %q", ends)
	}
}

// TestCardNames checks the names of the cards field: each page name once,
// A to Z, with the evil twin named apart.
func TestCardNames(t *testing.T) {
	h, _ := cardsHandler(t, fakeRulings{})

	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, web.CardNamesPath, nil))

	var names []string
	if err := json.Unmarshal(w.Body.Bytes(), &names); err != nil {
		t.Fatal(err)
	}

	if want := []string{"Anger", "Drecker", "Drecker (Evil Twin)"}; !slices.Equal(names, want) {
		t.Errorf("names = %q, want %q", names, want)
	}
}
