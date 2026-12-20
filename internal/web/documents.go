package web

import (
	"html/template"
	"time"

	"github.com/dmikalova/keyforge-learn/internal/content"
	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

// DocPagePath is the public page of a document.
func DocPagePath(id string) string { return "/" + id }

// DocReviewPath is the review of a document.
func DocReviewPath(id string) string { return DocumentsPath + "/" + id }

// DocumentsPath is the start of the review paths of the documents.
const DocumentsPath = ManagePath + "/documents"

// TimingChartReviewPath is the review of the Comprehensive Timing Chart.
var TimingChartReviewPath = DocReviewPath(rulings.DocTimingChart)

// TabDocument is the tab of the document review.
const TabDocument = "document"

// DocRights are the rights of the reader on a document.
type DocRights struct {
	// Suggest writes a suggestion: a judge, an editor, a timing chart editor
	// or the agentic role.
	Suggest bool
	// Publish publishes or rejects a suggestion: a timing chart editor.
	Publish bool
	// Agentic sees the agentic suggestions and promotes or discards them.
	Agentic bool
	// UserID is the reader, who withdraws their own suggestions.
	UserID string
}

// DocPageView is the public page of a document.
type DocPageView struct {
	Info rulings.DocumentInfo
	Doc  content.RenderedDoc
	// Target is the id of the element of a share link, which the page
	// scrolls to and marks.
	Target string
}

// DocReviewView is the review page of a document.
type DocReviewView struct {
	Tabs        Tabs
	Info        rulings.DocumentInfo
	Rights      DocRights
	Published   int
	PublishedAt string
	Waiting     []DocItem
	History     []DocItem
	Error, Done string
}

// DocItem is one revision in a list.
type DocItem struct {
	Number  int
	State   string
	Kind    string
	Author  string
	Note    string
	Created string
	// Changed is the number of changed lines against its base.
	Changed int
}

// NewDocItem makes the list view of a revision.
func NewDocItem(d rulings.Document, r rulings.DocRevision) DocItem {
	it := DocItem{
		Number: r.Number, State: r.State, Kind: r.Kind, Note: r.Note,
		Author:  docAuthor(r),
		Created: r.CreatedAt.UTC().Format(time.DateOnly),
	}

	if base, ok := d.Revision(r.Base); ok {
		for _, h := range rulings.LineDiff(base.Body, r.Body, 0) {
			for _, l := range h {
				if l.Op != rulings.DiffSame {
					it.Changed++
				}
			}
		}
	}

	return it
}

func docAuthor(r rulings.DocRevision) string {
	if r.AuthorName == "" {
		return "the import"
	}

	return r.AuthorName
}

// DocRevisionView is the page of one revision.
type DocRevisionView struct {
	Tabs   Tabs
	Info   rulings.DocumentInfo
	Rights DocRights
	Item   DocItem
	// Base is the published revision that the revision changes.
	Base int
	// Published is the revision that is published now.
	Published int
	Hunks     []rulings.Hunk
	// Stale has the changes that were published after Base, when the
	// revision is open and its base is no longer the published text.
	Stale      []rulings.Hunk
	Decisions  []rulings.DocDecision
	ReplacedBy int
	Replaces   int
	// Mine is true for the author of the revision.
	Mine        bool
	Error, Done string
}

// CanPublish reports whether the reader publishes or rejects the revision.
func (v DocRevisionView) CanPublish() bool {
	return v.Rights.Publish && v.Item.State == rulings.DocStateOpen
}

// CanPromote reports whether the reader promotes or discards the agentic
// revision.
func (v DocRevisionView) CanPromote() bool {
	return v.Rights.Agentic && v.Item.State == rulings.DocStateAgentic
}

// CanWithdraw reports whether the reader withdraws the revision.
func (v DocRevisionView) CanWithdraw() bool {
	return v.Mine &&
		(v.Item.State == rulings.DocStateOpen || v.Item.State == rulings.DocStateAgentic)
}

// CanContinue reports whether the reader starts an edit from the revision.
func (v DocRevisionView) CanContinue() bool {
	return v.Rights.Suggest &&
		(v.Item.State == rulings.DocStateOpen || v.Item.State == rulings.DocStateAgentic)
}

// DocEditView is the edit form of a document.
type DocEditView struct {
	Tabs   Tabs
	Info   rulings.DocumentInfo
	Rights DocRights
	Body   string
	Base   int
	// From is the open revision that the edit starts from, or 0.
	From int
	// Replaces is From when the edit takes its place: for its author, a
	// timing chart editor, or the agentic role on an agentic revision.
	Replaces int
	// Stale has the changes that were published after the base of From.
	Stale []rulings.Hunk
	Note  string
	Error string
	// Preview is the rendered text of a preview, with the changed items
	// marked. Changes are its lines against the published text.
	Preview template.HTML
	Changes []rulings.Hunk
	// Previewed is true on the page of a preview, even with no change.
	Previewed bool
}

// DocExportView is the Archon Arcana export of a document.
type DocExportView struct {
	Tabs      Tabs
	Info      rulings.DocumentInfo
	Published int
	Text      string
	EditURL   string
	PageURL   string
	// Live is false when Archon Arcana could not be read.
	Live bool
	// Missing is true when the page does not exist on Archon Arcana.
	Missing bool
	// Drift has the changes from the live page to the export.
	Drift []rulings.Hunk
	// Save is the direct save to Archon Arcana, for an admin or a timing
	// chart editor.
	Save        AASave
	Error, Done string
}

// AASave is the save button of an export and the numbers that its
// confirmation shows.
type AASave struct {
	// Allowed is true when the reader may save and the server has the bot
	// password.
	Allowed bool
	// Action is the address that the form posts to.
	Action string
	// LiveSum is the check sum of the live text that the reader sees.
	LiveSum string
	// Title is the title of the Archon Arcana page.
	Title string
	// Lost are the lines or rulings on Archon Arcana that are not in the
	// export, which the save overwrites. Kept are the ones that the save
	// keeps. Changes are the lines or blocks that the save changes.
	Lost, Kept, Changes int
	// LostWhat names what Lost and Kept count, such as "line".
	LostWhat string
}

// verbAre is "is" for one and "are" for more.
func verbAre(n int) string {
	if n == 1 {
		return "is"
	}

	return "are"
}

// DriftCounts are the lines that only the live page has and the lines
// that only the export has.
func DriftCounts(hunks []rulings.Hunk) (live, export int) {
	for _, h := range hunks {
		for _, l := range h {
			switch l.Op {
			case rulings.DiffDelete:
				live++
			case rulings.DiffInsert:
				export++
			}
		}
	}

	return live, export
}

// DocStateLabel is the label of a revision state.
func DocStateLabel(state string) string {
	switch state {
	case rulings.DocStateOpen:
		return "Waiting for a timing chart editor"
	case rulings.DocStateAgentic:
		return "Agentic proposal"
	case rulings.DocStatePublished:
		return "Published"
	case rulings.DocStateRejected:
		return "Rejected"
	case rulings.DocStateWithdrawn:
		return "Withdrawn"
	case rulings.DocStateReplaced:
		return "Replaced"
	default:
		return state
	}
}

// docStateClass maps a revision state to the ruling status colors.
func docStateClass(state string) string {
	switch state {
	case rulings.DocStateOpen:
		return "status-tag status-in_review"
	case rulings.DocStateAgentic:
		return "status-tag status-idea"
	case rulings.DocStatePublished:
		return "status-tag status-published"
	default:
		return "status-tag status-withdrawn"
	}
}

// DocErrors are the error messages of the document forms, by code.
var DocErrors = map[string]string{
	"empty":     "The text is empty.",
	"same":      "The text is the same as the published text.",
	"stale":     "The published text changed after this suggestion started. Continue the edit from it, then submit again.",
	"state":     "This suggestion is no longer open for that.",
	"forbidden": "You do not have the role for that.",
	"save":      "The change could not be saved. Try again.",
	"aachanged": AAErrors["changed"],
	"aarefused": AAErrors["refused"],
	"aafailed":  AAErrors["failed"],
}

// AAErrors are the messages of a failed save to Archon Arcana, by code.
var AAErrors = map[string]string{
	"changed": "The page changed on Archon Arcana after you loaded this export. " +
		"Look at the new changes below, then save again. The page keeps a read for 2 minutes.",
	"refused": "Archon Arcana refused the save. Check that the bot password has the edit grants.",
	"failed":  "Archon Arcana could not be reached. Try again later.",
}

// DocDone are the messages after a form, by code.
var DocDone = map[string]string{
	"suggested": "Your suggestion is saved.",
	"publish":   "The suggestion is published.",
	"reject":    "The suggestion is rejected.",
	"withdraw":  "The suggestion is withdrawn.",
	"promote":   "The suggestion is now open for the timing chart editors.",
	"aasaved":   "The export is saved to Archon Arcana.",
}

func decisionLabel(d rulings.DocDecision) string {
	verb := map[string]string{
		rulings.DocPublish: "Published", rulings.DocReject: "Rejected",
		rulings.DocWithdraw: "Withdrawn", rulings.DocPromote: "Sent to the reviewers",
	}[d.Verdict]

	name := d.ReviewerName
	if name == "" {
		name = "unknown"
	}

	return verb + " by " + name + " on " + d.CreatedAt.UTC().Format(time.DateOnly)
}

func pluralLines(n int) string {
	if n == 1 {
		return "1 changed line"
	}

	return itoa(n) + " changed lines"
}
