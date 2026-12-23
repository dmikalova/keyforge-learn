package web

import (
	"cmp"
	"strconv"
	"strings"
	"time"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

// QueuePath is the page of the next ruling for the signed-in reviewer.
const QueuePath = ManagePath + "/queue"

// ReviewItem is one verdict as the review shows it.
type ReviewItem struct {
	Revision int
	// ReviewerID is the user ID of the reviewer: the writer of the note can
	// change it.
	ReviewerID string
	Reviewer   string
	Role       string
	Verdict    string
	Note       string
	Created    string
	// Dismissed names who dismissed a "changes" verdict, or is empty.
	Dismissed string
	// Skip is true for a "later" verdict, which has no comment.
	Skip bool
}

// NoteEditable reports whether the viewer wrote this verdict, and so can
// change its comment.
func (r ReviewItem) NoteEditable(viewerID string) bool {
	return viewerID != "" && r.ReviewerID == viewerID && !r.Skip
}

// noteEditLabel is the hover text of the button that changes a comment.
func noteEditLabel(note string) string {
	if note == "" {
		return "Add a comment to your verdict"
	}

	return "Edit your comment"
}

// noteFormID is the ID of the form that changes the comment of a verdict.
func noteFormID(revision int, role string) string {
	return "note-form-" + strconv.Itoa(revision) + "-" + role
}

// NewReviewItem makes the view of a verdict.
func NewReviewItem(v rulings.Review) ReviewItem {
	out := ReviewItem{
		Revision:   v.Revision,
		ReviewerID: v.ReviewerID,
		Reviewer:   v.ReviewerName,
		Role:       v.Role,
		Verdict:    verdictLabel(v.Verdict),
		Skip:       v.Verdict == rulings.VerdictSkip,
		Note:       v.Note,
		Created:    v.CreatedAt.UTC().Format(time.DateOnly),
	}

	if v.DismissedAt != nil {
		out.Dismissed = cmp.Or(v.DismissedName, "a reviewer")
	}

	return out
}

// QueueView is the queue page: the next ruling and the number that wait.
type QueueView struct {
	// Empty is true when no ruling waits for the reviewer.
	Empty bool
	// Ruling is the next ruling, with the step that it waits for.
	Ruling  RulingView
	Waiting int
	// Error explains why the last verdict failed.
	Error string
	// Done tells what the last verdict did.
	Done string
	// Last is the ID of the ruling of the last verdict, or "".
	Last string
	Tabs Tabs
	// Reviewer is true for a judge, who gets the next ruling.
	Reviewer bool
	// Agentic is the agentic step for the agentic role, or nil.
	Agentic *AgenticNext
}

// agenticCount is the number of agentic proposals that wait for the reader.
func (q QueueView) agenticCount() int {
	if q.Agentic == nil {
		return 0
	}

	return q.Agentic.Count
}

// QueueErrors are the messages of the error codes of a failed verdict.
var QueueErrors = map[string]string{
	"stale":    "The record changed after you opened it. Read the new revision.",
	"step":     "The record does not wait for you now. Somebody may have reviewed it first.",
	"same":     "The edit changes nothing.",
	"date":     "Pick the date with the date field.",
	"cards":    "No card has one of the titles in the cards field. Check the spelling.",
	"empty":    "Write the text of the record.",
	"comment":  "Write why the record needs a review.",
	"roles":    "Your roles could not be checked, so nothing changed. Send it again.",
	"original": "The original record was not found. Paste its link or its ID, and not a deleted record or this record.",
}

// QueueError is the message of an error code of the queue page.
func QueueError(code string) string {
	if m, ok := QueueErrors[code]; ok {
		return m
	}

	return agenticError[code]
}

// QueueDone are the messages of a verdict that worked.
var QueueDone = map[string]string{
	rulings.StatusDraft:     "Saved.",
	rulings.StatusPublished: "Saved. The record is published.",
	"later":                 "Saved. The record moved to the back of your queue.",
	"edited":                "Saved. Your edit is a new revision, and it needs new judge approvals.",
	"created":               "Saved. The record is a draft and waits for the judges.",
	"deleted":               "Deleted the record.",
	"noted":                 "Saved. Your comment is changed.",
	"retracted":             "Saved. Your verdict is taken back, and you can review the record again.",
	"ended":                 "Saved. The proposal is a new revision, and it needs judge approvals.",
	"dismissed":             "Saved. The request for changes is dismissed, and the record waits for the review again.",
	"discarded":             "Saved. The proposed change is discarded, and the record has the Archon Arcana text again.",
	"flagged":               "Saved. The record is a proposal now. Its published text stays until an edit is published.",
	"unflagged":             "Saved. The review request is closed, and the record is published again with no change.",
	"idea":                  "Saved. The proposal waits for a draft: any reviewer can propose its wording.",
	"follow_on":             "Saved. The bot adds you to each new assessments post on Discord.",
	"follow_off":            "Saved. The bot no longer adds you to the assessments posts.",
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

// EditErrors are the error codes of the edit form.
var EditErrors = map[string]bool{"same": true, "empty": true, "cards": true, "date": true}

// kindEditable reports whether the edit form may change the kind: a new
// proposal that has no Archon Arcana block.
func kindEditable(r RulingItem) bool {
	return r.Proposal == "new" && r.ImportKey == ""
}

// hasQuestion reports whether the edit form asks for a question: the ruling
// has one, or it is an idea for a kind that has questions.
func hasQuestion(r RulingItem) bool {
	return r.Latest.RawQuestion != "" ||
		(r.Status == rulings.StatusIdea && r.Kind != rulings.KindCommentary)
}

// approveLabel is the text of the approve button: the last judge approval
// publishes the revision, or the end that it proposes. approvals is the
// number of judge approvals before this one.
func approveLabel(r RulingItem, approvals int) string {
	verb := "Approve"
	if approvals+1 >= rulings.JudgeApprovals {
		verb = "Publish"
	}

	switch r.Latest.Change {
	case rulings.ChangeWithdraw:
		return verb + " withdrawal"
	case rulings.ChangeDelete:
		return verb + " deletion"
	case rulings.ChangeDuplicate:
		return verb + " as duplicate"
	}

	if r.Proposal == "new" {
		return verb + " draft"
	}

	return verb + " edit"
}

// DoneText is the message of a done code. A delete names the ruling, such as
// "Deleted community-commentary:150."
func DoneText(done, name string) string {
	if done == "deleted" && name != "" {
		return "Deleted " + name + "."
	}

	if m, ok := QueueDone[done]; ok {
		return m
	}

	return agenticDone[done]
}

// nameWords is the most words of the text that RulingName shows.
const nameWords = 8

// RulingName names a ruling in a message: its Archon Arcana key, or the
// start of its text in quotes.
func RulingName(ru rulings.Ruling) string {
	if ru.ImportKey != "" {
		return ru.ImportKey
	}

	text := cmp.Or(ru.Latest.Question, ru.Latest.Answer, ru.Latest.Note)
	words := strings.Fields(text)

	if len(words) > nameWords {
		return `"` + strings.Join(words[:nameWords], " ") + `…"`
	}

	return `"` + strings.Join(words, " ") + `"`
}

func boolText(b bool) string {
	if b {
		return "true"
	}

	return "false"
}

func waitingText(n int) string {
	if n == 1 {
		return "1 record waits for you."
	}

	return itoa(n) + " records wait for you."
}

// canWithdraw reports whether a reviewer can propose to withdraw the ruling.
func canWithdraw(r RulingItem) bool {
	return r.Status != rulings.StatusWithdrawn && rulings.Withdrawable(r.Kind)
}

// editFields are the fields of the edit form of r. merges keeps the note of
// the last edit, which the new edit replaces.
func editFields(r RulingItem, merges bool) recordForm {
	f := recordForm{
		ID: "edit", Kind: r.Kind, KindEditable: kindEditable(r), Cards: cardField(r.Latest.Cards),
		AnswerLabel: "Text", AnswerText: r.Latest.RawAnswer, AnswerRequired: true,
		AnswerTitle: "Wikitext: [[Card title]] links a card.",
		Source:      rulings.SourceText(r.Latest.RawSource), Date: r.Latest.RuledOn,
		NoteTitle: "What the change fixes.",
	}

	switch {
	case hasQuestion(r):
		f.Question, f.QuestionText = questionRequired, r.Latest.RawQuestion
		f.QuestionLabel, f.AnswerLabel = questionLabel(r.Kind), answerLabel(r.Kind)
	case r.Kind == rulings.KindCommentary:
		f.Question, f.QuestionLabel = questionOptional, "Question"
		f.QuestionTitle = "Give a commentary that answers a question its question, so that " +
			"the gallery shows a question and an answer."
	}

	if merges {
		f.Note = r.Latest.Note
	}

	return f
}
