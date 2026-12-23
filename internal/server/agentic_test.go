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
	agentic := token(t, priv, client.RoleCodexJudgeAgentic)
	both := token(t, priv, client.RoleCodexJudgeAgentic, client.RoleCodexJudge)
	judge := token(t, priv, client.RoleCodexJudge)

	if rec := getAs(h, "/manage/agentic", both); rec.Code != http.StatusMovedPermanently ||
		rec.Header().Get("Location") != "/manage/queue" {
		t.Errorf("the old agentic page: %d %q", rec.Code, rec.Header().Get("Location"))
	}

	if b := getAs(h, "/manage/queue", judge).Body.String(); strings.Contains(b, "rulebook v18.5") {
		t.Error("a judge without the agentic role sees the agentic proposals")
	}

	rec := getAs(h, "/manage/queue", both)
	body := rec.Body.String()

	for _, want := range []string{
		">Agentic</span>", "rulebook v18.5", "ARCHON POWER", "Definition", "<ins>New", ">Approve<",
		">Review queue<",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("queue %d lacks %q", rec.Code, want)
		}
	}

	rec = getAs(h, "/manage/queue", agentic)
	if b := rec.Body.String(); rec.Code != http.StatusOK || strings.Contains(b, ">Approve<") ||
		!strings.Contains(b, "rulebook v18.5") || strings.Contains(b, "No ruling waits for you") {
		t.Errorf("the agentic role alone: %d", rec.Code)
	}

	rec = postAs(h, "/manage/agentic/"+agenticID+"/promote", agentic, url.Values{}, "same-origin")
	if loc := rec.Header().Get("Location"); loc != "/manage/queue?error=agentic_role" {
		t.Errorf("promote without the judge role: %d %q", rec.Code, loc)
	}

	rec = postAs(h, "/manage/agentic/"+agenticID+"/promote", both, url.Values{}, "same-origin")
	if loc := rec.Header().Get("Location"); loc != "/manage/queue?done=agentic_promoted" {
		t.Errorf("promote: %d %q", rec.Code, loc)
	}

	rec = postAs(h, "/manage/agentic/"+agenticID+"/discard", agentic, url.Values{}, "cross-site")
	if rec.Code != http.StatusForbidden {
		t.Errorf("a cross-site discard: %d", rec.Code)
	}

	postAs(h, "/manage/agentic/"+agenticID+"/discard", agentic, url.Values{}, "same-origin")

	if strings.Join(decided, ",") != "promote "+agenticID+",discard "+agenticID {
		t.Errorf("decided %q", decided)
	}
}

func TestAgenticAfterDrafts(t *testing.T) {
	store := fakeRulings{list: []rulings.Ruling{{
		ID: rulingID, Kind: "faq", Authority: "mbr", Status: rulings.StatusDraft,
		ImportKey: "mrb-faq:0", Revisions: 1,
		Latest: rulings.Revision{Number: 1, Change: "wording", Content: rulings.Content{
			Question: "Does Anger ready?", Answer: "Yes.",
		}},
	}}}

	h, priv := reviewHandlerWith(t, store, fakeAgentic{decided: &[]string{}})
	both := token(t, priv, client.RoleCodexJudgeAgentic, client.RoleCodexJudge)
	b := getAs(h, "/manage/queue", both).Body.String()

	if strings.Contains(b, "rulebook v18.5") || !strings.Contains(b, "Does Anger ready?") {
		t.Error("the queue shows an agentic proposal before a draft")
	}

	if !strings.Contains(b, "2 rulings wait for you.") ||
		!strings.Contains(b, "Agentic proposals come last.") {
		t.Error("the queue count leaves out the agentic proposals")
	}
}
