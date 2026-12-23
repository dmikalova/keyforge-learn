package server

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/dmikalova/login/client"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

func TestRulingFlag(t *testing.T) {
	t.Parallel()

	var edits []string

	pub := rulings.Ruling{
		ID: rulingID, Kind: rulings.KindCommentary, Status: rulings.StatusPublished,
		ImportKey: "community-commentary:3", Revisions: 1, First: rulings.ChangeImport,
		Latest: rulings.Revision{
			Number: 1, Change: rulings.ChangeImport,
			Content: rulings.Content{Answer: "Old text."},
		},
	}
	h, priv := reviewHandler(t, fakeRulings{edits: &edits, list: []rulings.Ruling{pub}})
	judge := token(t, priv, client.RoleCodexJudge)
	page := "/manage/review/" + rulingID

	body := getAs(h, page, judge).Body.String()
	if !strings.Contains(body, "Bring up for review") ||
		!strings.Contains(body, `action="/manage/review/`+rulingID+`/flag"`) {
		t.Error("a published ruling has no flag form")
	}

	rec := postAs(h, page+"/flag", judge, url.Values{"revision": {"1"}, "note": {" Wrong. "}},
		"same-origin")
	if rec.Code != http.StatusSeeOther ||
		!strings.Contains(rec.Header().Get("Location"), "done=flagged") ||
		len(edits) != 1 || edits[0] != "flag "+rulingID+" 1 u1 Wrong." {
		t.Errorf("flag: %d %q %v", rec.Code, rec.Header().Get("Location"), edits)
	}

	rec = postAs(h, page+"/flag", judge, url.Values{"revision": {"1"}}, "same-origin")
	if !strings.Contains(rec.Header().Get("Location"), "error=comment") {
		t.Errorf("no comment: %q", rec.Header().Get("Location"))
	}

	// The author of a review request closes it with no change.
	flagged := pub
	flagged.Status = rulings.StatusIdea
	flagged.Latest = rulings.Revision{
		Number: 2, Change: rulings.ChangeFlag, AuthorID: "u1",
		Answer: "Old text.",
	}
	h2, priv2 := reviewHandler(t, fakeRulings{list: []rulings.Ruling{flagged}})

	body = getAs(h2, page, token(t, priv2, client.RoleCodexJudge)).Body.String()
	if !strings.Contains(body, ">Close request<") ||
		strings.Contains(body, "Bring up for review") ||
		!strings.Contains(body, ">Proposal<") {
		t.Error("a review request has no close button")
	}
}

func TestRulingDeleteOwn(t *testing.T) {
	t.Parallel()

	var edits []string

	own := rulings.Ruling{
		ID: rulingID, Kind: rulings.KindCommentary, Status: rulings.StatusDraft,
		Revisions: 1, First: rulings.ChangeNew,
		Latest: rulings.Revision{
			Number: 1, Change: rulings.ChangeNew, AuthorID: "u1",
			Content: rulings.Content{Answer: "Mine."},
		},
	}
	h, priv := reviewHandler(
		t,
		fakeRulings{edits: &edits, list: []rulings.Ruling{own}, unreviewed: true},
	)
	judge := token(t, priv, client.RoleCodexJudge)
	page := "/manage/review/" + rulingID

	if body := getAs(
		h,
		page,
		judge,
	).Body.String(); !strings.Contains(
		body,
		`aria-label="Delete your proposal"`,
	) {
		t.Error("the author has no delete button")
	}

	rec := postAs(h, page+"/delete", judge, url.Values{}, "same-origin")
	if rec.Code != http.StatusSeeOther ||
		!strings.Contains(rec.Header().Get("Location"), "done=deleted&name=%22Mine.%22") ||
		len(edits) != 1 || edits[0] != "delete "+rulingID+" u1" {
		t.Errorf("delete: %d %q %v", rec.Code, rec.Header().Get("Location"), edits)
	}
}
