package server

import (
	"fmt"
	"strings"
	"testing"

	"github.com/dmikalova/login/client"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
	"github.com/dmikalova/keyforge-learn/internal/web"
)

// TestRecordsPage checks that the records list shows the first page of the
// matches, counts them all, and links to the next page.
func TestRecordsPage(t *testing.T) {
	t.Parallel()

	list := make([]rulings.Ruling, 0, web.ListPage+20)
	for i := range web.ListPage + 20 {
		list = append(list, rulings.Ruling{
			ID:     fmt.Sprintf("00000000-0000-4000-8000-%012d", i),
			Kind:   rulings.KindCommentary,
			Status: rulings.StatusPublished,
			Latest: rulings.Revision{Number: 1, Content: rulings.Content{Answer: "Text."}},
		})
	}

	h, priv := reviewHandler(t, fakeRulings{list: list})
	judge := token(t, priv, client.RoleCodexJudge)

	body := getAs(h, web.ListPath, judge).Body.String()
	if n := strings.Count(body, `<li id="record-`); n != web.ListPage {
		t.Errorf("first page shows %d records, want %d", n, web.ListPage)
	}

	if !strings.Contains(body, "120 records match.") ||
		!strings.Contains(body, `href="/manage/all?show=200#record-101"`) ||
		!strings.Contains(body, "Show 20 more") {
		t.Error("the first page has no count of all the matches or no Show more link")
	}

	body = getAs(h, web.ListPath+"?show=200", judge).Body.String()
	if n := strings.Count(body, `<li id="record-`); n != 120 || strings.Contains(body, "more</a>") {
		t.Errorf("show=200 shows %d records, want all 120 and no Show more", n)
	}
}
