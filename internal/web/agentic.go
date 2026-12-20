package web

import (
	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

// AgenticPath is the page of the agentic proposals, for the agentic role.
const AgenticPath = ManagePath + "/agentic"

// AgenticItem is one agentic proposal as its page shows it.
type AgenticItem struct {
	rulings.Agentic
	// Title names the ruling that the proposal changes.
	Title string
	// QuestionDiff and AnswerDiff compare a wording with the ruling.
	QuestionDiff, AnswerDiff []rulings.DiffPart
}

// AgenticBatch is the open proposals of one review.
type AgenticBatch struct {
	Name  string
	Items []AgenticItem
}

// AgenticView is the page of the agentic proposals.
type AgenticView struct {
	Tabs    Tabs
	Batches []AgenticBatch
	Error   string
	Done    string
	// Promoter says whether the reader may promote: a promotion writes a
	// proposal as the reader, which needs the judge or the editor role.
	Promoter bool
}

// AgenticErrors are the messages of the error codes of a failed decision.
var AgenticErrors = map[string]string{
	"decided": "Somebody decided this proposal first.",
	"stale":   "The ruling changed after the agent read it. Discard the proposal, or ask for a new one.",
	"same":    "The proposal does not change the ruling.",
	"step":    "The ruling does not take this change now, for example because it waits for review.",
	"role":    "A promotion needs the judge or the editor role.",
	"failed":  "The decision could not be saved. Try again.",
}

// AgenticDone are the messages of a decision.
var AgenticDone = map[string]string{
	"promoted":  "Promoted. The proposal now waits for the reviewers.",
	"discarded": "Discarded.",
}

// NewAgenticView groups the proposals by batch, in their order.
func NewAgenticView(t Tabs, list []rulings.Agentic) AgenticView {
	v := AgenticView{Tabs: t}

	for _, a := range list {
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

		if n := len(v.Batches); n == 0 || v.Batches[n-1].Name != a.Batch {
			v.Batches = append(v.Batches, AgenticBatch{Name: a.Batch})
		}

		last := &v.Batches[len(v.Batches)-1]
		last.Items = append(last.Items, it)
	}

	return v
}

func agenticChange(c string) string {
	switch c {
	case rulings.ChangeNew:
		return "New ruling"
	case rulings.ChangeWording:
		return "New wording"
	case rulings.ChangeFlag:
		return "Review request"
	}

	return c
}
