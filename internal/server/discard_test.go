package server

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/dmikalova/login/client"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

func TestRulingDiscard(t *testing.T) {
	t.Parallel()

	var edits []string

	edit := rulings.Ruling{
		ID: rulingID, Kind: rulings.KindCommentary, Status: rulings.StatusDraft,
		ImportKey: "community-commentary:3", Revisions: 2, First: rulings.ChangeImport,
		Latest: rulings.Revision{
			Number: 2, Change: rulings.ChangeWording, AuthorID: "u1",
			Content: rulings.Content{Answer: "New text."},
		},
	}
	h, priv := reviewHandler(t, fakeRulings{edits: &edits, list: []rulings.Ruling{edit}})
	judge := token(t, priv, client.RoleCodexJudge)
	page := "/manage/review/" + rulingID

	if body := getAs(
		h,
		page,
		judge,
	).Body.String(); !strings.Contains(
		body,
		"Discard this change",
	) ||
		!strings.Contains(body, `action="/manage/review/`+rulingID+`/discard"`) {
		t.Error("the author of the edit has no discard button")
	}

	rec := postAs(h, page+"/discard", judge, url.Values{"revision": {"2"}}, "same-origin")
	if rec.Code != http.StatusSeeOther ||
		!strings.Contains(rec.Header().Get("Location"), "done=discarded") ||
		len(edits) != 1 ||
		edits[0] != "discard "+rulingID+" 2 u1" {
		t.Errorf("discard: %d %q %v", rec.Code, rec.Header().Get("Location"), edits)
	}

	// Another judge does not see the button on a published ruling.
	pub := edit
	pub.Status = rulings.StatusPublished
	h2, priv2 := reviewHandler(t, fakeRulings{list: []rulings.Ruling{pub}})

	if body := getAs(
		h2,
		page,
		token(t, priv2, client.RoleCodexJudge),
	).Body.String(); strings.Contains(
		body,
		"Discard this change",
	) {
		t.Error("a published ruling has a discard button")
	}
}
