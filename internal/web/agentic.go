package web

import (
	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

// AgenticPath is the root of the agentic decision forms, for the agentic
// role.
const AgenticPath = ManagePath + "/agentic"

// AgenticItem is one agentic proposal as the review queue shows it.
type AgenticItem struct {
	rulings.Agentic
	// Title names the ruling that the proposal changes.
	Title string
	// QuestionDiff and AnswerDiff compare a wording with the ruling.
	QuestionDiff, AnswerDiff []rulings.DiffPart
}

// AgenticNext is the agentic step of the review queue: the next agentic
// proposal and the number that wait. Agentic proposals come after every
// draft, so the queue shows one only when no draft waits.
type AgenticNext struct {
	// Item is the next proposal. It is set only when Count > 0.
	Item  AgenticItem
	Count int
	// Promoter says whether the reader may approve: an approval writes a
	// proposal as the reader, which needs the judge role.
	Promoter bool
}

// agenticError and agenticDone are the queue messages of a decision on an
// agentic proposal.
var (
	agenticError = map[string]string{
		"agentic_decided": "Somebody decided this proposal first.",
		"agentic_stale": "The record changed after the agent read it. " +
			"Reject the proposal, or ask for a new one.",
		"agentic_same": "The proposal does not change the record.",
		"agentic_step": "The record does not take this change now, " +
			"for example because it waits for review.",
		"agentic_role":   "An approval needs the judge role.",
		"agentic_failed": "The decision could not be saved. Try again.",
	}
	agenticDone = map[string]string{
		"agentic_promoted": "Approved. The proposal is a draft now, and it waits for the judges.",
		"agentic_rejected": "Rejected. The agentic proposal is discarded.",
	}
)

// NewAgenticNext makes the agentic step from the open proposals, in queue
// order.
func NewAgenticNext(list []rulings.Agentic, promoter bool) AgenticNext {
	v := AgenticNext{Count: len(list), Promoter: promoter}
	if len(list) > 0 {
		v.Item = newAgenticItem(list[0])
	}

	return v
}

func newAgenticItem(a rulings.Agentic) AgenticItem {
	it := AgenticItem{Agentic: a, Title: a.RulingMBRHeading}
	if it.Title == "" {
		it.Title = a.RulingQuestion
	}

	if a.Change == rulings.ChangeWording {
		q := a.Question
		if q == "" {
			q = a.RulingQuestion
		}

		ans := a.Answer
		if ans == "" {
			ans = a.RulingAnswer
		}

		it.QuestionDiff = rulings.Diff(a.RulingQuestion, q)
		it.AnswerDiff = rulings.Diff(a.RulingAnswer, ans)
	}

	return it
}

func agenticChange(c string) string {
	switch c {
	case rulings.ChangeNew:
		return "New record"
	case rulings.ChangeWording:
		return "New wording"
	case rulings.ChangeFlag:
		return "Review request"
	}

	return c
}
