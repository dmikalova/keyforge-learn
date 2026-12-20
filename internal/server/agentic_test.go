package server

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/dmikalova/login/client"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

// The Postgres store must keep the page on.
var _ Agentics = (*rulings.Store)(nil)

const agenticID = "6d1f8b8e-3c2a-4f6e-9a51-0c7d2b1e4f00"

type fakeAgentic struct {
	decided *[]string
}

func (f fakeAgentic) OpenAgentic(context.Context) ([]rulings.Agentic, error) {
	return []rulings.Agentic{{
		ID: agenticID, Batch: "rulebook v18.5", Change: rulings.ChangeWording,
		RulingID: rulingID, Base: 1, RulingLatest: 1, RulingKind: rulings.KindRule,
		RulingMBRHeading: "ARCHON POWER", RulingQuestion: "Archon Power",
		RulingAnswer: "Old definition.", Answer: "New definition.", Note: "The v18.5 text.",
	}}, nil
}

func (f fakeAgentic) PromoteAgentic(
	_ context.Context,
	id string,
	rv rulings.Reviewer,
) (string, error) {
	if !rv.Judge {
		return "", rulings.ErrNotValid
	}

	*f.decided = append(*f.decided, "promote "+id)

	return rulingID, nil
}

func (f fakeAgentic) DiscardAgentic(_ context.Context, id string, _ rulings.Reviewer) error {
	*f.decided = append(*f.decided, "discard "+id)

	return nil
}

func TestAgenticPage(t *testing.T) {
	var decided []string

	h, priv := reviewHandlerWith(t, fakeRulings{}, fakeAgentic{decided: &decided})
	agentic := token(t, priv, client.RoleRulingsAgentic)
	both := token(t, priv, client.RoleRulingsAgentic, client.RoleRulingsJudge)

	if rec := getAs(
		h,
		"/agentic",
		token(t, priv, client.RoleRulingsJudge),
	); rec.Code != http.StatusForbidden {
		t.Errorf("a judge without the agentic role: %d", rec.Code)
	}

	rec := getAs(h, "/agentic", both)
	body := rec.Body.String()

	for _, want := range []string{"rulebook v18.5", "ARCHON POWER", "Definition", "<ins>New", "Promote"} {
		if !strings.Contains(body, want) {
			t.Errorf("page %d lacks %q", rec.Code, want)
		}
	}

	// The tab shows only to the agentic role.
	if !strings.Contains(body, `href="/agentic"`) {
		t.Error("no agentic tab")
	}

	if b := getAs(
		h,
		"/review",
		token(t, priv, client.RoleRulingsJudge),
	).Body.String(); strings.Contains(
		b,
		`href="/agentic"`,
	) {
		t.Error("a judge sees the agentic tab")
	}

	if b := getAs(h, "/agentic", agentic).Body.String(); strings.Contains(b, ">Promote<") {
		t.Error("the agentic role alone sees Promote")
	}

	rec = postAs(h, "/agentic/"+agenticID+"/promote", agentic, url.Values{}, "same-origin")
	if loc := rec.Header().Get("Location"); loc != "/agentic?error=role" {
		t.Errorf("promote without the judge role: %d %q", rec.Code, loc)
	}

	rec = postAs(h, "/agentic/"+agenticID+"/promote", both, url.Values{}, "same-origin")
	if loc := rec.Header().Get("Location"); loc != "/agentic?done=promoted" {
		t.Errorf("promote: %d %q", rec.Code, loc)
	}

	rec = postAs(h, "/agentic/"+agenticID+"/discard", agentic, url.Values{}, "cross-site")
	if rec.Code != http.StatusForbidden {
		t.Errorf("a cross-site discard: %d", rec.Code)
	}

	postAs(h, "/agentic/"+agenticID+"/discard", agentic, url.Values{}, "same-origin")

	if strings.Join(decided, ",") != "promote "+agenticID+",discard "+agenticID {
		t.Errorf("decided %q", decided)
	}
}
