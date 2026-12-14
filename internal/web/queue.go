package web

import (
	"cmp"
	"time"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

// QueuePath is the page of the next ruling for the signed-in reviewer.
const QueuePath = "/rulings/queue"

// ReviewItem is one verdict as the review shows it.
type ReviewItem struct {
	Revision int
	Reviewer string
	Role     string
	Verdict  string
	Note     string
	Created  string
	// Dismissed names who dismissed a "changes" verdict, or is empty.
	Dismissed string
}

// NewReviewItem makes the view of a verdict.
func NewReviewItem(v rulings.Review) ReviewItem {
	out := ReviewItem{
		Revision: v.Revision,
		Reviewer: v.ReviewerName,
		Role:     v.Role,
		Verdict:  verdictLabel(v.Verdict),
		Note:     v.Note,
		Created:  v.CreatedAt.UTC().Format(time.DateOnly),
	}

	if v.DismissedAt != nil {
		out.Dismissed = cmp.Or(v.DismissedName, "a reviewer")
	}

	return out
}

// QueueView is the queue page: the next ruling and the step it waits for.
type QueueView struct {
	// Empty is true when no ruling waits for the reviewer.
	Empty bool
	Item  RulingItem
	// Role is the step: rulings.RoleJudge or rulings.RoleEditor.
	Role      string
	Approvals int
	Waiting   int
	Reviews   []ReviewItem
	// Error explains why the last verdict failed.
	Error string
	// Done tells what the last verdict did.
	Done string
	Tabs Tabs
	// Related are other rulings on the cards of the ruling.
	Related []RulingItem
	// EditOpen shows the edit form open, after an error of the form.
	EditOpen bool
}

// EditErrors are the error codes of the edit form.
var EditErrors = map[string]bool{"same": true, "empty": true}

func boolText(b bool) string {
	if b {
		return "true"
	}

	return "false"
}

// Needed is the number of judge approvals that a draft needs.
func (QueueView) Needed() int { return rulings.JudgeApprovals }

// QueueErrors are the messages of the error codes of a failed verdict.
var QueueErrors = map[string]string{
	"note":  "Write a note that says what to change.",
	"stale": "The ruling changed after you opened it. Read the new revision.",
	"step":  "The ruling does not wait for you now. Somebody may have reviewed it first.",
	"same":  "The edit does not change the text.",
	"empty": "Write the text of the ruling.",
}

// QueueDone are the messages of a verdict that worked.
var QueueDone = map[string]string{
	rulings.StatusDraft:     "Saved.",
	rulings.StatusInReview:  "Saved. The ruling has its judge approvals and waits for an editor.",
	rulings.StatusPublished: "Saved. The ruling is published.",
	"later":                 "Saved. The ruling moved to the back of your queue.",
	"edited":                "Saved. Your edit is a new revision, and it needs new judge approvals.",
	"dismissed":             "Saved. The request for changes is dismissed, and the ruling waits for the review again.",
}

func verdictLabel(v string) string {
	switch v {
	case rulings.VerdictApprove:
		return "approved"
	case rulings.VerdictChanges:
		return "asked for changes"
	case rulings.VerdictSkip:
		return "put off"
	}

	return v
}
