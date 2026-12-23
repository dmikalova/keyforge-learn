package server

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/dmikalova/login/client"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

// TestReviewNote checks that a reviewer changes the comment of their own
// verdict in place, and that nobody else gets the edit form.
func TestReviewNote(t *testing.T) {
	t.Parallel()

	var edits []string

	draft := rulings.Ruling{
		ID: rulingID, Kind: rulings.KindCommentary, Status: rulings.StatusDraft,
		ImportKey: "community-commentary:3", Revisions: 1, First: rulings.ChangeImport,
		Latest: rulings.Revision{Number: 1, Content: rulings.Content{Answer: "Text."}},
	}
	h, priv := reviewHandler(t, fakeRulings{
		edits: &edits, list: []rulings.Ruling{draft}, reviewerID: "u1",
	})
	judge := token(t, priv, client.RoleCodexJudge)
	page := "/manage/review/" + rulingID

	body := getAs(h, page, judge).Body.String()
	if !strings.Contains(body, `action="/manage/review/`+rulingID+`/note"`) ||
		!strings.Contains(
			body,
			"Edit your comment",
		) || !strings.Contains(body, ">Clear.</textarea>") {
		t.Error("the writer of the verdict has no comment edit form")
	}

	rec := postAs(
		h,
		page+"/note",
		judge,
		url.Values{
			"revision": {"1"},
			"note":     {" Clearer now. "},
			"from":     {"ruling"},
		},
		"same-origin",
	)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != page+"?done=noted" ||
		len(edits) != 1 || edits[0] != "note "+rulingID+" 1 u1 Clearer now." {
		t.Errorf("note: %d %q %v", rec.Code, rec.Header().Get("Location"), edits)
	}

	// Another reviewer reads the comment and cannot change it.
	h2, priv2 := reviewHandler(t, fakeRulings{list: []rulings.Ruling{draft}, reviewerID: "u9"})

	if body := getAs(
		h2,
		page,
		token(t, priv2, client.RoleCodexJudge),
	).Body.String(); strings.Contains(
		body,
		"/note\"",
	) {
		t.Error("a reviewer can change the comment of another reviewer")
	}
}
