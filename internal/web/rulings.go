package web

import (
	"cmp"
	"html/template"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	kfui "github.com/dmikalova/keyforge-ui"
	"github.com/dmikalova/mklv-ui/diffview"

	"github.com/dmikalova/keyforge-learn/internal/cards"
	"github.com/dmikalova/keyforge-learn/internal/content"
	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

// ReviewPath is the path of the rulings review. Only a user with a rulings
// role of the login service sees it.
const ReviewPath = ManagePath + "/review"

// ListPath is the address of the list of all rulings. ReviewPath serves the
// list too, but browsers cached an old permanent redirect of it to "/".
const ListPath = ManagePath + "/all"

// ExportPath is the path of the Archon Arcana export of a page.
const ExportPath = ManagePath + "/export"

// ExportView is the export of one Archon Arcana page.
type ExportView struct {
	Page rulings.AAPage
	// Take shows the buttons that take the Archon Arcana text, for a judge
	// or an editor.
	Take bool
	// Text is the page source with the newest rulings.
	Text string
	// Blocks are the ruling blocks that differ from Archon Arcana now.
	Blocks []ExportBlock
	// Spacing are the whitespace changes, such as a blank line between
	// rulings.
	Spacing []rulings.Hunk
	// Unimported counts the rulings on Archon Arcana after the import.
	Unimported int
	// Imported is the day of the import that saved the page source.
	Imported string
	// Missing is true when no import saved the page source.
	Missing bool
	// LiveError is true when the live page could not be read, so the
	// export starts from the import.
	LiveError bool
	// Taken is true after a reviewer took the text of a block from
	// Archon Arcana.
	Taken bool
	// Closed is true after a reviewer imported a block and closed a
	// proposal into it.
	Closed bool
	// Linked is true after a reviewer linked a block to its ruling.
	Linked bool
	// Kept is true after a reviewer kept the Codex text of a block that
	// Archon Arcana changed.
	Kept bool
	Tabs Tabs
	// Save is the direct save to Archon Arcana, for an admin.
	Save AASave
	// Saved is true after a save to Archon Arcana. SaveError is the message
	// of a failed one.
	Saved     bool
	SaveError string
}

// ExportBlock is one ruling block that differs between Archon Arcana and
// the review, with the word changes from Archon Arcana to the review.
type ExportBlock struct {
	rulings.BlockChange
	Diff []rulings.DiffPart
	// Similar are the open proposals that look like a block that is new on
	// Archon Arcana.
	Similar []RulingItem
	// Linkable are the published rulings without a block that look like a
	// block that is new on Archon Arcana, such as a ruling whose block left
	// the page and came back changed.
	Linkable []RulingItem
	// SpaceOnly is true when the two sides differ only in spaces or line
	// breaks.
	SpaceOnly bool
}

// NewExportBlocks adds the word changes to the changed blocks.
func NewExportBlocks(cs []rulings.BlockChange) []ExportBlock {
	out := make([]ExportBlock, 0, len(cs))
	for _, c := range cs {
		diff := exactChars(rulings.Diff(trimLines(c.Live), trimLines(c.Ours)))
		if c.State == rulings.BlockAANew {
			diff = []rulings.DiffPart{{Op: rulings.DiffSame, Text: trimLines(c.Live)}}
		}

		out = append(out, ExportBlock{
			BlockChange: c, Diff: diff,
			SpaceOnly: c.State != rulings.BlockAANew && !rulings.Changed(diff),
		})
	}

	return out
}

// exactChars narrows each deleted word run and the inserted run after it
// to the characters that differ, so "ready?//No." to "ready?//Yes." marks
// only "No" and "Yes".
func exactChars(parts []rulings.DiffPart) []rulings.DiffPart {
	out := make([]rulings.DiffPart, 0, len(parts))

	for i := 0; i < len(parts); i++ {
		p := parts[i]
		if p.Op != rulings.DiffDelete || i+1 == len(parts) || parts[i+1].Op != rulings.DiffInsert {
			out = append(out, p)

			continue
		}

		a, b := []rune(p.Text), []rune(parts[i+1].Text)
		pre := 0

		for pre < len(a) && pre < len(b) && a[pre] == b[pre] {
			pre++
		}

		suf := 0
		for suf < len(a)-pre && suf < len(b)-pre && a[len(a)-1-suf] == b[len(b)-1-suf] {
			suf++
		}

		out = appendPart(out, rulings.DiffSame, string(a[:pre]))
		out = appendPart(out, rulings.DiffDelete, string(a[pre:len(a)-suf]))
		out = appendPart(out, rulings.DiffInsert, string(b[pre:len(b)-suf]))
		out = appendPart(out, rulings.DiffSame, string(a[len(a)-suf:]))
		i++
	}

	return out
}

func appendPart(parts []rulings.DiffPart, op, text string) []rulings.DiffPart {
	if text == "" {
		return parts
	}

	return append(parts, rulings.DiffPart{Op: op, Text: text})
}

// trimLines drops the spaces at the end of each line and the empty fields,
// such as "|RulesDate=", so that the word changes show no noise. Archon
// Arcana treats an empty field as a missing one.
func trimLines(s string) string {
	lines := strings.Split(s, "\n")
	out := lines[:0]

	for _, l := range lines {
		l = strings.TrimRight(l, " \t")
		if strings.HasPrefix(l, "|") && strings.HasSuffix(l, "=") &&
			!strings.Contains(l[1:len(l)-1], "=") {
			continue
		}

		out = append(out, l)
	}

	return strings.Join(out, "\n")
}

// Count returns the number of blocks with the state.
func (e ExportView) Count(state string) int {
	n := 0

	for _, b := range e.Blocks {
		if b.State == state {
			n++
		}
	}

	return n
}

// blockNote says what the export does with a block of the state.
func blockNote(state string) string {
	switch state {
	case rulings.BlockOurs:
		return "The review changed this ruling. The export writes the review text."
	case rulings.BlockAA:
		return "Archon Arcana changed this ruling after the import. " +
			"The export keeps the Archon Arcana text. Take it to make it the published ruling here, with no review. " +
			"Keep the Codex text to write the Codex ruling over the Archon Arcana edit."
	case rulings.BlockBoth:
		return "Both the review and Archon Arcana changed this ruling. " +
			"The export writes the review text, which removes the Archon Arcana edit. " +
			"Take the Archon Arcana text to publish their edit here instead, with no review."
	case rulings.BlockAANew:
		return "Archon Arcana has this ruling, and the import does not. The export keeps it. " +
			"Import it to add it here as a published ruling, with no review."
	case rulings.BlockAALink:
		return "Archon Arcana has this ruling of the review, and the import does not, " +
			"for example after an export added it. Link them, so that the export compares " +
			"them and does not add the ruling again. The ruling keeps its text."
	case rulings.BlockRemoved:
		return "The review deleted this ruling or merged it into another. " +
			"The export removes its block from the page."
	case rulings.BlockNew:
		return "A new published ruling. The export adds it at the end of the page."
	}

	return ""
}

// blockStateTag is the short name of the state of a block.
func blockStateTag(state string) string {
	switch state {
	case rulings.BlockOurs:
		return "Review change"
	case rulings.BlockAA:
		return "Archon Arcana change"
	case rulings.BlockBoth:
		return "Conflict"
	case rulings.BlockAANew:
		return "New on Archon Arcana"
	case rulings.BlockAALink:
		return "Already a ruling"
	case rulings.BlockRemoved:
		return "Removed"
	case rulings.BlockNew:
		return "New"
	}

	return state
}

// canTake reports whether a reviewer can take the Archon Arcana text of a
// block of the state.
func canTake(state string) bool {
	return state == rulings.BlockAA || state == rulings.BlockBoth ||
		state == rulings.BlockAANew || state == rulings.BlockAALink
}

// takeFormID is the ID of the take form of an export block.
func takeFormID(b ExportBlock) string { return "take-" + itoa(b.Index) }

// blockSides are the panes of an export block, with a Use this button on
// each side that the reviewer can pick.
func blockSides(e ExportView, b ExportBlock) (diffview.Side, diffview.Side, []diffview.Part) {
	aa := diffview.Side{Title: "Archon Arcana now", Hide: b.State == rulings.BlockNew}
	cx := diffview.Side{
		Title: "Review",
		Hide:  b.State == rulings.BlockRemoved || b.State == rulings.BlockAANew,
	}

	if e.Take && canTake(b.State) {
		form := takeFormID(b)

		switch b.State {
		case rulings.BlockAA:
			aa.Action = useButton(form, "Make the Archon Arcana text the newest revision", false)
			cx.Action = useButton(form, "Write the Codex text over the Archon Arcana edit", true)
		case rulings.BlockBoth:
			aa.Action = useButton(form, "Make the Archon Arcana text the newest revision", false)
		default:
			aa.Action = takeButton(form, takeLabel(b.State))
		}
	}

	return aa, cx, viewParts(b.Diff)
}

// ExportState is one filter chip of the export blocks.
type ExportState struct {
	State, Label string
	N            int
}

// exportStates are the states of the blocks that the export has.
func exportStates(e ExportView) []ExportState {
	var out []ExportState

	for _, s := range []ExportState{
		{State: rulings.BlockOurs, Label: "Review changes"},
		{State: rulings.BlockNew, Label: "New records"},
		{State: rulings.BlockAA, Label: "Archon Arcana changes"},
		{State: rulings.BlockBoth, Label: "Conflicts"},
		{State: rulings.BlockAANew, Label: "New on Archon Arcana"},
	} {
		if s.N = e.Count(s.State); s.N > 0 {
			out = append(out, s)
		}
	}

	return out
}

// takeLabel is the text of the button that takes the Archon Arcana text of
// a block.
func takeLabel(state string) string {
	switch state {
	case rulings.BlockAANew:
		return "Import this record"
	case rulings.BlockAALink:
		return "Link to this record"
	}

	return "Take the Archon Arcana text"
}

// GlossaryExportView is the export of the glossary rules: one page source
// for each rule that differs from Archon Arcana.
type GlossaryExportView struct {
	Changes []GlossaryItem
	// Missing is true when no import saved the glossary pages.
	Missing bool
	Tabs    Tabs
	// Save is true when the reader may save the pages to Archon Arcana.
	Save bool
	// Saved is the number of pages that the last save wrote. Failed are the
	// titles of the pages that it did not, with Changed the ones that
	// Archon Arcana changed after the import.
	Saved           int
	Failed, Changed []string
}

// GlossaryItem is one glossary change with the word changes of the live
// text against the published text.
type GlossaryItem struct {
	rulings.GlossaryChange
	Diff []diffview.Part
	// LiveSum is the LiveSum of the live page that the diff shows, so the
	// save stops if the page changes before it.
	LiveSum string
	// Edited is true when Archon Arcana changed the text after the import:
	// the save replaces that edit.
	Edited bool
	// LiveError is true when the live page could not be read, so the diff
	// shows the import.
	LiveError bool
}

// NewGlossaryItem compares the published text of a change with live, the
// text of the live page that it replaces.
func NewGlossaryItem(c rulings.GlossaryChange, live string) GlossaryItem {
	return GlossaryItem{
		GlossaryChange: c,
		Diff:           viewParts(exactChars(rulings.Diff(trimLines(live), trimLines(c.Ours)))),
	}
}

// ExportPages are the pages of the export links.
var ExportPages = rulings.AAPages

// CardRef is a card of a ruling. A card without a dataset entry has no
// image and shows its ID.
type CardRef struct {
	ID    string
	Title string
	Image string
}

// View is the card as a peek trigger: its view shows on a hover and in a
// dialog on a click.
func (c CardRef) View() CardView {
	if c.Image == "" {
		return CardView{Title: c.Title}
	}

	return CardView{Title: c.Title, Image: c.Image, Gallery: galleryURL(c.ID)}
}

// RulingItem is one ruling as the review shows it.
type RulingItem struct {
	// Approvers are the judges who approved the newest revision.
	Approvers []string
	ID        string
	Kind      string
	Authority string
	Status    string
	ImportKey string
	Revisions int
	// Editors are the reviewers who wrote a revision.
	Editors []string
	Latest  RevisionItem
	Origin  OriginItem
	// Proposal is "new" or "edit": see rulings.Ruling.Proposal.
	Proposal string
	// Base is the revision that the diffs start from, or 0.
	Base int
	// QuestionDiff and AnswerDiff are the word changes from Base.
	QuestionDiff []rulings.DiffPart
	AnswerDiff   []rulings.DiffPart
	// Similar is the percent of the words that the ruling shares with the
	// ruling of the page, when it is at least rulings.SimilarAt, or 0.
	Similar int
}

// EditLabel names the edit button and form: "Edit draft" for a new ruling
// that is not published yet, and "Edit record" for any other.
func (r RulingItem) EditLabel() string {
	switch {
	case r.Proposal != "new":
		return "Edit record"
	case r.Status == rulings.StatusIdea, r.Status == rulings.StatusDraft,
		r.Status == rulings.StatusInReview:
		return "Edit draft"
	default:
		return "Edit record"
	}
}

// Label names the ruling by what it is in the review, such as "New
// Commentary" or "Edit FAQ". A ruling out of the review has its kind only.
func (r RulingItem) Label() string {
	kind := rulingKindLabel(r.Kind)
	if r.Status != rulings.StatusDraft && r.Status != rulings.StatusInReview {
		return kind
	}

	switch r.Latest.Change {
	case rulings.ChangeWithdraw:
		return "Withdraw " + kind
	case rulings.ChangeDelete:
		return "Delete " + kind
	case rulings.ChangeDuplicate:
		return "Duplicate " + kind
	}

	if r.Proposal == "new" {
		return "New " + kind
	}

	return "Edit " + kind
}

// EndNotice says what a proposal to end the ruling does, or what its end
// did. It is "" for any other ruling.
func (r RulingItem) EndNotice() string {
	waiting := r.Status == rulings.StatusDraft

	switch {
	case waiting && r.Latest.Change == rulings.ChangeWithdraw:
		return "This revision proposes to withdraw the ruling. When the judges approve it, " +
			"the export marks it as archived on Archon Arcana."
	case waiting && r.Latest.Change == rulings.ChangeDelete:
		return "This revision proposes to delete the ruling. When the judges approve it, " +
			"the lists hide it and the export removes it from Archon Arcana."
	case waiting && r.Latest.Change == rulings.ChangeDuplicate:
		return "This revision proposes to merge the ruling into the original ruling as a " +
			"duplicate. When the judges approve it, the ruling shows in the history of the " +
			"original, and the export removes it from Archon Arcana."
	case r.Status == rulings.StatusDeleted:
		return "The review deleted this ruling. The lists hide it, and the export removes it " +
			"from Archon Arcana."
	case r.Status == rulings.StatusDuplicate:
		return "The review merged this ruling into the original ruling as a duplicate."
	}

	return ""
}

// Changes reports whether the diffs from Base change the text.
func (r RulingItem) Changes() bool {
	return r.Base > 0 && (rulings.Changed(r.QuestionDiff) || rulings.Changed(r.AnswerDiff))
}

func rulingKindLabel(k string) string {
	switch k {
	case rulings.KindFAQ:
		return "MRB FAQ"
	case rulings.KindRuling:
		return "FFG Ruling"
	case rulings.KindCommentary:
		return "Community Commentary"
	case rulings.KindRule:
		return "MRB Glossary"
	case rulings.KindErrata:
		return "MRB Errata"
	case rulings.KindTiming:
		return "Timing Chart"
	case rulings.KindQuick:
		return "Getting started"
	case rulings.KindOpen:
		return "Open Question"
	}

	return k
}

// OriginItem is the source text that a proposal rewrites.
type OriginItem struct {
	Title, URL string
	Paragraphs []string
	// Diff is the word changes from the origin to the text of the ruling,
	// with the quote marks made the same. The text of an imported rule can
	// be the Archon Arcana text, so its history shows no change: this
	// shows what differs from the rulebook.
	Diff []rulings.DiffPart
}

// newOriginItem is the origin of a ruling, with the changes to answer.
func newOriginItem(o rulings.Origin, answer string) OriginItem {
	return OriginItem{
		Title:      o.Title,
		URL:        o.URL,
		Paragraphs: lines(o.Text),
		Diff:       rulings.Diff(plainQuotes(o.Text), plainQuotes(rulings.Plain(answer))),
	}
}

// quoteMarks turns the typographic quote marks into plain ones, so a diff
// shows only the changes of the words.
var quoteMarks = strings.NewReplacer("\u201c", `"`, "\u201d", `"`, "\u2018", "'", "\u2019", "'")

func plainQuotes(s string) string { return quoteMarks.Replace(s) }

// RulingView is the page of one ruling: the step it waits for from the
// signed-in reviewer, the forms and the history.
type RulingView struct {
	// Viewer is the signed-in reviewer: waitText says why a ruling does
	// not wait for them.
	Viewer rulings.Reviewer
	Item   RulingItem
	// History is each revision with its reviews, the newest first.
	History []HistoryEntry
	// Related are other rulings on the cards of the ruling.
	Related []RulingItem
	Step    rulings.Step
	// Progress names the reviewers of the newest revision.
	Progress rulings.Progress
	// Editable is true while the ruling is in the review.
	Editable bool
	// Endable is true while a reviewer can propose to withdraw or delete
	// the ruling, or to merge it into another one.
	Endable bool
	Error   string
	Done    string
	// EditOpen shows the edit form open, after an error of the form.
	EditOpen bool
	// Merges is true when an edit of the viewer replaces the newest
	// revision, their own edit that nobody reviewed yet (rulings.MergesInto).
	// The Why of the form starts with the Why of that edit.
	Merges bool
	// Discardable is true for an open edit of a ruling from Archon Arcana,
	// or a review request, that the reviewer wrote, or for an editor.
	Discardable bool
	// Deletable is true for a proposal or draft that only the reviewer
	// wrote and nobody else reviewed: they can delete it at once.
	Deletable bool
	// Flaggable is true for a published ruling, which a reviewer can bring
	// up for review with only a comment.
	Flaggable bool
	// Mergeable is true for an open proposal, which can become an edit of
	// another ruling.
	Mergeable bool
	Tabs      Tabs
}

// SimilarCount counts the related rulings that look like the ruling.
func (r RulingView) SimilarCount() int {
	n := 0

	for i := range r.Related {
		if r.Related[i].Similar > 0 {
			n++
		}
	}

	return n
}

// Heading names the ruling by its label and its cards, as the Discord post
// does: "New Commentary: Anger".
func (r RulingItem) Heading() string {
	titles := make([]string, 0, len(r.Latest.Cards))
	for _, c := range r.Latest.Cards {
		titles = append(titles, c.Title)
	}

	if len(titles) == 0 {
		return r.Label()
	}

	return r.Label() + ": " + strings.Join(titles, ", ")
}

// RecordName names the ruling in a button: its import key, such as
// community-commentary:16, or its heading for a ruling without one.
func (r RulingItem) RecordName() string {
	return cmp.Or(r.ImportKey, r.Heading())
}

// waitText says why the review form is not there for the signed-in user.
func waitText(r RulingView) string {
	switch r.Item.Status {
	case rulings.StatusIdea:
		return "A proposal: it needs its wording before the judges review it."
	case rulings.StatusDraft, rulings.StatusInReview:
		return "It waits for judge approvals."
	case rulings.StatusWithdrawn:
		return "Withdrawn."
	case rulings.StatusDeleted:
		return "Deleted."
	case rulings.StatusDuplicate:
		return "A duplicate of another record."
	}

	if r.Progress.Publisher != "" {
		return "Published by " + r.Progress.Publisher + "."
	}

	return "Published."
}

// editorsTitle is the hover text of the revision count: who edited.
func editorsTitle(r RulingItem) string {
	if len(r.Editors) == 0 {
		return "The history has each revision"
	}

	return "Edited by " + strings.Join(r.Editors, ", ")
}

// approvalTitle is the hover text of the approval meter: who approved.
func approvalTitle(approvers []string) string {
	if len(approvers) == 0 {
		return "No judge approved this revision yet. The " + ordinal(rulings.JudgeApprovals) +
			" approval publishes it."
	}

	return "Approved by " + strings.Join(approvers, ", ") + ". The " +
		ordinal(rulings.JudgeApprovals) + " approval publishes it."
}

// approvalCount is the text of the approval meter, such as "1 of 2
// approvals".
func approvalCount(n int) string {
	return itoa(n) + " of " + itoa(rulings.JudgeApprovals) + " approvals"
}

// ordinal is a small number as a word of order, such as "second".
func ordinal(n int) string {
	switch n {
	case 1:
		return "first"
	case 2:
		return "second"
	case 3:
		return "third"
	}

	return itoa(n) + "th"
}

// approveTitle is the hover text of the approve button.
func approveTitle(r RulingView) string {
	if r.Step.Approvals+1 >= rulings.JudgeApprovals {
		return "Yours is the last approval it needs: it publishes now"
	}

	return "Approve this revision. It needs " + itoa(
		rulings.JudgeApprovals,
	) + " approvals to publish."
}

// actState says where the record stands for the reader, when the review
// row has no verdict buttons for them.
func actState(r RulingView) string {
	if r.Step.Mine != "" {
		return mineText(r)
	}

	if r.Step.Role != "" {
		return ""
	}

	return waitText(r)
}

// discardLabel names the close of an open change: a review request, a
// proposal to end the record, or an edit from Archon Arcana.
func discardLabel(r RulingItem) string {
	switch {
	case r.Latest.Change == rulings.ChangeFlag:
		return "Close request"
	case rulings.Ends(r.Latest.Change):
		return "Withdraw proposal"
	}

	return "Discard change"
}

// discardTitle says what the close of an open change does.
func discardTitle(r RulingItem) string {
	switch {
	case r.Latest.Change == rulings.ChangeFlag:
		return "Close the review request and keep the published text"
	case rulings.Ends(r.Latest.Change):
		return "Close the proposal and keep the record as it was"
	}

	return "Discard this change and keep the Archon Arcana text"
}

// askNote is the note of an ask for changes after the name of who asked.
func askNote(note string) string {
	if note == "" {
		return "."
	}

	return ": " + note
}

// viewParts are the parts of a word diff for diffview.
func viewParts(ps []rulings.DiffPart) []diffview.Part {
	out := make([]diffview.Part, 0, len(ps))
	for _, p := range ps {
		out = append(out, diffview.Part{Op: diffview.Op(p.Op), Text: p.Text})
	}

	return out
}

// hunkParts is a line hunk as a word diff of its old and its new lines, so
// that a hunk shows like the other diffs.
func hunkParts(h rulings.Hunk) []diffview.Part {
	var old, cur []string

	for _, l := range h {
		if l.Op != rulings.DiffInsert {
			old = append(old, l.Text)
		}

		if l.Op != rulings.DiffDelete {
			cur = append(cur, l.Text)
		}
	}

	return viewParts(exactChars(rulings.Diff(strings.Join(old, "\n"), strings.Join(cur, "\n"))))
}

// countText is "1 revision" or "3 revisions".
// similarText says how many other rulings look like a ruling.
func similarText(n int) string {
	if n == 1 {
		return "Another ruling has nearly the same words. Merge them if they say the same thing."
	}

	return itoa(
		n,
	) + " other rulings have nearly the same words. Merge them if they say the same thing."
}

func countText(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}

	return itoa(n) + " " + noun + "s"
}

// mineText says what the reviewer did on the newest revision.
func mineText(r RulingView) string {
	if r.Step.Mine == rulings.VerdictChanges {
		return "You asked for changes to this revision."
	}

	return "You approved this revision."
}

// Retractable is true if the reviewer can take back their verdict.
func (r RulingView) Retractable() bool {
	return r.Step.Mine != "" &&
		(r.Item.Status == rulings.StatusDraft || r.Item.Status == rulings.StatusInReview)
}

// changeLabel is the name of a revision change for people.
func changeLabel(c string) string {
	switch c {
	case rulings.ChangeImport:
		return "imported"
	case rulings.ChangeNew:
		return "new proposal"
	case rulings.ChangeWording:
		return "wording change"
	case rulings.ChangeMetadata:
		return "cards, date or source change"
	case rulings.ChangeWithdraw:
		return "withdrawal proposal"
	case rulings.ChangeDelete:
		return "deletion proposal"
	case rulings.ChangeDuplicate:
		return "duplicate proposal"
	case rulings.ChangeFlag:
		return "review request"
	}

	return c
}

// Why says how the newest revision came to be.
func (r RulingItem) Why() string {
	n := r.Latest.Number
	from := "revision " + itoa(r.Base)

	if r.Proposal == "edit" {
		from = "the Archon Arcana text (revision " + itoa(r.Base) + ")"
	}

	switch {
	case n == 1 && r.Proposal == "new":
		return "New ruling proposal. Archon Arcana does not have it yet, so it is not an edit " +
			"of a ruling there."
	case n == 1:
		return "Imported from Archon Arcana without a change."
	case r.Latest.Change == rulings.ChangeImport:
		return "Archon Arcana changed this ruling. The import added revision " + itoa(n) + "."
	case r.Latest.Change == rulings.ChangeMetadata:
		return "Revision " + itoa(n) + " changes the cards, the date or the source. The wording " +
			"is the same."
	case r.Proposal == "new":
		return "New ruling proposal, revision " + itoa(n) + ". What changes shows the change " +
			"from " + from + "."
	}

	return "Edit of a ruling on Archon Arcana. What changes shows the change from " + from + "."
}

// OpenNote is the note of the newest revision while the ruling waits in the
// review: a proposal, a draft or a ruling ready to publish. A published
// ruling shows no note.
func (r RulingItem) OpenNote() string {
	switch r.Status {
	case rulings.StatusIdea, rulings.StatusDraft, rulings.StatusInReview:
		return r.Latest.Note
	}

	return ""
}

// noteBy is the label of a note: its author, or "Note" without one.
func noteBy(author string) string {
	if author == "" {
		return "Note:"
	}

	return author + ":"
}

// RevisionItem is one revision as the review shows it.
type RevisionItem struct {
	// Body is the question, the answer and the source as the Codex glossary
	// shows them.
	Body template.HTML
	// AuthorID is the login user ID of the author, or "" for an import.
	AuthorID string
	Number   int
	Change   string
	Author   string
	Note     string
	Created  string
	Question string
	Answer   string
	RuledOn  string
	DateRaw  string
	AAType   string
	AASource string
	AAPages  []WikiLink
	Cards    []CardRef
	// CodexURL is the address of the Codex gallery entry of the ruling,
	// or "" for a ruling that the glossary does not show.
	CodexURL string
	// CodexTitle is the title of that entry.
	CodexTitle string
	// RawQuestion, RawAnswer and RawSource are the wikitext, for the edit
	// form.
	RawQuestion string
	RawAnswer   string
	RawSource   string
	// DuplicateOf is the original ruling of a duplicate proposal.
	DuplicateOf string
	// Term is a glossary rule: the question is the name of the rule and
	// the answer is its definition, not a question and an answer.
	Term bool
	// EntryTitle and EntryKind are the title and the kind of the glossary
	// entry of the revision.
	EntryTitle, EntryKind string
	// Sources are the sources as they are saved.
	Sources []SourceItem
}

// ReviewList is the list page of the review.
type ReviewList struct {
	Kind, Status, Card, Text string
	// Reviews is a rulings.Filter Reviews value.
	Reviews   string
	Unmatched bool
	// NotOnAA picks the rulebook rules that have no Archon Arcana page.
	NotOnAA bool
	// Sort is a SortOptions value: the order of the records.
	Sort string
	// Editor picks the records with a revision by the reviewer of this name.
	Editor string
	// MissingCards are the titles of Card that name no card of the dataset.
	MissingCards []string
	// Cards are the HTML of the record cards (RecordCard).
	Cards [][]byte
	// KindCounts count the records of each kind that pass the other
	// filters. StatusCounts count them by status, and StatusOpen counts
	// the drafts and proposals.
	KindCounts, StatusCounts map[string]int
	// EditorCounts count the records that each reviewer wrote a revision
	// of, among the records that pass the other filters.
	EditorCounts map[string]int
	// Query is the query of the page, for the links of the filter chips.
	Query url.Values
	// Done tells what the last change did.
	Done string
	Tabs Tabs
}

// FilterOption is one chip of a filter without counts.
type FilterOption struct {
	Value, Label, Title string
}

// ReviewFilters are the chips of the reviews filter. "All" turns it off.
var ReviewFilters = []FilterOption{
	{"", "All", "Show the records with any reviews"},
	{rulings.ReviewsNoted, "With a note", "Show the records with a review comment"},
	{rulings.ReviewsChanges, "Changes asked", "Show the records with an open request for changes"},
	{rulings.ReviewsNoApproval, "No approvals", "Show the drafts without a judge approval"},
	{rulings.ReviewsOneApproval, "1 approval", "Show the drafts with one judge approval"},
	{
		rulings.ReviewsTwoApprovals,
		"2+ approvals",
		"Show the records with two judge approvals or more",
	},
	{rulings.ReviewsNotByMe, "Not reviewed by me", "Show the records without your verdict"},
	{rulings.ReviewsByMe, "Reviewed by me", "Show the records with your verdict"},
}

// The orders of the records list. The empty sort is the key order.
const (
	SortNewest = "newest"
	SortOldest = "oldest"
)

// SortOptions are the chips of the sort of the records list.
var SortOptions = []FilterOption{
	{"", "Key", "Show the records in the order of their keys"},
	{SortNewest, "Newest change", "Show the most recently changed records first"},
	{SortOldest, "Oldest change", "Show the records that changed longest ago first"},
}

// Editors returns the names of EditorCounts, the most records first, and
// Editor too when no record passes with it.
func (l ReviewList) Editors() []string {
	names := make([]string, 0, len(l.EditorCounts)+1)
	for n := range l.EditorCounts {
		names = append(names, n)
	}

	if l.Editor != "" && l.EditorCounts[l.Editor] == 0 {
		names = append(names, l.Editor)
	}

	slices.SortFunc(names, func(a, b string) int {
		return cmp.Or(cmp.Compare(l.EditorCounts[b], l.EditorCounts[a]), strings.Compare(a, b))
	})

	return names
}

// FilterURL returns the list URL with the filter key set to value, or
// without the filter when value is "" or already set.
func (l ReviewList) FilterURL(key, value string) string {
	q := url.Values{}
	for k, vs := range l.Query {
		if k != "done" {
			q[k] = vs
		}
	}

	if value == "" || q.Get(key) == value {
		q.Del(key)
	} else {
		q.Set(key, value)
	}

	if len(q) == 0 {
		return ListPath
	}

	return ListPath + "?" + q.Encode()
}

// StatusTotal returns the number of records of every status that the
// list shows without a status filter.
func (l ReviewList) StatusTotal() int {
	n := 0

	for s, c := range l.StatusCounts {
		if s != rulings.StatusOpen && !rulings.Removed(s) {
			n += c
		}
	}

	return n
}

// KindTotal returns the number of records of every kind.
func (l ReviewList) KindTotal() int {
	n := 0
	for _, c := range l.KindCounts {
		n += c
	}

	return n
}

// Kinds, Statuses are the choices of the review filters.
var (
	// ReviewKinds are in the order of the kind chips of the Codex glossary
	// (content kindOrder). The glossary puts an FFG ruling with the FAQs.
	ReviewKinds = []string{
		rulings.KindQuick, rulings.KindRule, rulings.KindErrata, rulings.KindFAQ,
		rulings.KindRuling, rulings.KindCommentary, rulings.KindOpen, rulings.KindTiming,
	}
	ReviewStatuses = []string{
		rulings.StatusIdea, rulings.StatusDraft, rulings.StatusPublished,
		rulings.StatusWithdrawn, rulings.StatusDeleted, rulings.StatusDuplicate,
	}
)

// RulingCounts are the numbers of rulings by kind and status.
type RulingCounts map[string]map[string]int

// StatusTotal returns the number of rulings with a status, of every kind.
func (c RulingCounts) StatusTotal(status string) int {
	n := 0

	for _, byStatus := range c {
		n += byStatus[status]
	}

	return n
}

// Total returns the number of rulings of a kind, or of every kind for "".
func (c RulingCounts) Total(kind string) int {
	n := 0

	for k, byStatus := range c {
		if kind != "" && k != kind {
			continue
		}

		for _, n2 := range byStatus {
			n += n2
		}
	}

	return n
}

// Names finds what a ruling names: the cards in the card dataset, and the
// records of the glossary titles that its sources link.
type Names struct {
	// Cards is the card dataset. A nil Cards shows the card IDs.
	Cards *cards.Snapshot
	// Record gives the record of a glossary title. A nil Record finds none.
	Record func(title string) (content.Record, bool)
	// Entry gives the Codex gallery entry of a ruling ID, or a zero
	// EntryRef.
	Entry func(id string) EntryRef
}

// EntryRef is a Codex gallery entry: its anchor ID and its title.
type EntryRef struct {
	ID, Title string
}

// cardID is the ID of a card title, or "". A link with a section, such as
// a page of a rule, is not a card.
func (n Names) cardID(title string) string {
	if n.Cards == nil || strings.Contains(title, "#") {
		return ""
	}

	if ids := n.Cards.IDsByTitle(strings.ReplaceAll(title, "_", " ")); len(ids) > 0 {
		return ids[0]
	}

	return ""
}

func (n Names) record(title string) (content.Record, bool) {
	if n.Record == nil {
		return content.Record{}, false
	}

	return n.Record(title)
}

// NewRulingItem makes the view of a ruling.
func NewRulingItem(r rulings.Ruling, names Names) RulingItem {
	it := RulingItem{
		Approvers: r.Approvers,
		ID:        r.ID,
		Kind:      r.Kind,
		Authority: r.Authority,
		Status:    r.Status,
		ImportKey: r.ImportKey,
		Revisions: r.Revisions,
		Editors:   r.Editors,
		Latest:    revItem(r.Latest, r.Kind, r.EntryTitle, names),
		Origin:    newOriginItem(r.Origin, r.Latest.Answer),
		Proposal:  r.Proposal(),
		Base:      r.Base,
		QuestionDiff: rulings.Diff(
			rulings.Plain(r.BaseQuestion), rulings.Plain(r.Latest.Question),
		),
		AnswerDiff: rulings.Diff(rulings.Plain(r.BaseAnswer), rulings.Plain(r.Latest.Answer)),
	}

	if names.Entry != nil {
		if e := names.Entry(r.ID); e.ID != "" {
			it.Latest.CodexURL = "/#" + e.ID
			it.Latest.CodexTitle = e.Title
		}
	}

	return it
}

// ApprovalText is the judge approvals of an open ruling, such as
// "Approvals 1 of 2: Ann", or "" for a ruling out of the review.
func (r RulingItem) ApprovalText() string {
	if r.Status != rulings.StatusDraft && r.Status != rulings.StatusInReview {
		return ""
	}

	out := "Approvals " + itoa(len(r.Approvers)) + " of " + itoa(rulings.JudgeApprovals)
	if len(r.Approvers) > 0 {
		out += ": " + strings.Join(r.Approvers, ", ")
	}

	return out
}

// CardNamesPath is the path of the card page names (CardPageName), for the
// cards field of the ruling forms.
const CardNamesPath = "/api/card-names"

// CardPageName is the Archon Arcana page name of a card, as RulesPages
// names it: the title, with "(Evil Twin)" for an evil twin.
func CardPageName(id, title string) string {
	return rulings.CardPageName(id, title)
}

// cardField is the text of the cards field of the edit form: the page
// names of the cards, split with commas.
func cardField(cs []CardRef) string {
	var names []string

	for _, c := range cs {
		if n := CardPageName(c.ID, c.Title); !slices.Contains(names, n) {
			names = append(names, n)
		}
	}

	return strings.Join(names, ", ")
}

// HistoryEntry is one revision in the history of a ruling: its change from
// the revision before, its note, its source and its reviews.
type HistoryEntry struct {
	Rev RevisionItem
	// QuestionDiff and AnswerDiff are the word changes from the revision
	// before. Diffed is true if the text changed.
	QuestionDiff []rulings.DiffPart
	AnswerDiff   []rulings.DiffPart
	Diffed       bool
	// Origin is the source text of the first revision of a proposal.
	Origin  OriginItem
	Reviews []ReviewItem
	// Duplicate is the ID of a ruling that the review merged into this one.
	// Rev is then its newest revision.
	Duplicate string
	at        time.Time
}

// NewHistory makes the history of a ruling from its revisions and reviews,
// the newest first, as Get and Reviews give them.
func NewHistory(
	ru rulings.Ruling,
	revs []rulings.Revision,
	reviews []rulings.Review,
	dups []rulings.Ruling,
	names Names,
) []HistoryEntry {
	out := make([]HistoryEntry, 0, len(revs)+len(dups))

	for i, v := range revs {
		e := HistoryEntry{Rev: revItem(v, ru.Kind, ru.EntryTitle, names), at: v.CreatedAt}

		if i+1 < len(revs) {
			prev := revs[i+1]
			e.QuestionDiff = rulings.Diff(rulings.Plain(prev.Question), rulings.Plain(v.Question))
			e.AnswerDiff = rulings.Diff(rulings.Plain(prev.Answer), rulings.Plain(v.Answer))
			e.Diffed = rulings.Changed(e.QuestionDiff) || rulings.Changed(e.AnswerDiff)
		}

		if v.Number == 1 {
			e.Origin = newOriginItem(ru.Origin, v.Answer)
		}

		for _, rv := range reviews {
			if rv.Revision == v.Number {
				e.Reviews = append(e.Reviews, NewReviewItem(rv))
			}
		}

		out = append(out, e)
	}

	for i := range dups {
		d := &dups[i]

		out = append(out, HistoryEntry{
			Rev:       revItem(d.Latest, d.Kind, d.EntryTitle, names),
			Duplicate: d.ID,
			at:        d.UpdatedAt,
		})
	}

	slices.SortStableFunc(out, func(a, b HistoryEntry) int { return b.at.Compare(a.at) })

	return out
}

// revisionCount returns the number of revisions in the history, without
// the merged duplicates.
func revisionCount(h []HistoryEntry) int {
	n := 0

	for i := range h {
		if h[i].Duplicate == "" {
			n++
		}
	}

	return n
}

// reviewCount returns the number of reviews in the history.
func reviewCount(h []HistoryEntry) int {
	n := 0
	for i := range h {
		n += len(h[i].Reviews)
	}

	return n
}

func lines(s string) []string {
	var out []string

	for l := range strings.Lines(s) {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}

	return out
}

// IsTerm reports whether a kind of ruling is a glossary rule: a name and
// its definition.
func IsTerm(kind string) bool {
	return kind == rulings.KindRule || kind == rulings.KindTiming || kind == rulings.KindErrata
}

func termItem(it RevisionItem, kind string) RevisionItem {
	it.Term = IsTerm(kind)

	return it
}

// revItem is the view of a revision of a ruling of the kind, with its text
// rendered as the Codex glossary shows it. title is the entry title of the
// ruling, or empty.
func revItem(v rulings.Revision, kind, title string, names Names) RevisionItem {
	it := termItem(NewRevisionItem(v, names.Cards), kind)

	card := ""
	if len(it.Cards) > 0 {
		card = it.Cards[0].Title
	}

	it.EntryTitle = content.EntryTitle(kind, v.Content, cmp.Or(title, card))
	it.EntryKind = content.EntryKind(kind, card != "")
	it.Sources = sourceItems(v.AASource, names)

	// The term of a rule is the title of its entry, not a part of the body.
	c := v.Content
	if it.Term {
		c.Question = ""
	}

	if h, err := content.RulingHTML(kind, c, glossaryCards(names)); err == nil {
		it.Body = h
	}

	return it
}

// SourceItem is one source of a revision as it is saved: the import key of
// a record, a page of Archon Arcana, a URL or text.
type SourceItem struct {
	Text, URL string
	// Thumb is the image of a file source, and PDF marks a URL that opens a
	// PDF.
	Thumb string
	PDF   bool
	// Peek is the card view of a card source, for a hover.
	Peek string
	// Ext marks a link to another site.
	Ext bool
}

// sourceItems are the sources of RulesSource wikitext. A page link to a
// glossary title opens its record; another page opens Archon Arcana.
func sourceItems(wiki string, names Names) []SourceItem {
	refs := rulings.SourceRefs(wiki)
	out := make([]SourceItem, 0, len(refs))

	for _, r := range refs {
		if f, ok := rulings.FileSource(r.Raw); ok {
			out = append(
				out,
				SourceItem{Text: f.Name, URL: cmp.Or(f.Full, f.AA), Thumb: f.Thumb, PDF: f.PDF},
			)

			continue
		}

		switch {
		case strings.HasPrefix(r.Page, rulings.RecordPrefix):
			id := strings.TrimPrefix(r.Page, rulings.RecordPrefix)
			out = append(out, SourceItem{Text: r.Text, URL: RulingURL(id)})
		case r.Page != "" && names.cardID(r.Page) != "":
			id := names.cardID(r.Page)
			out = append(
				out,
				SourceItem{Text: r.Text, URL: content.SearchHref(r.Page), Peek: kfui.PeekURL(id)},
			)
		case r.Page != "":
			if rec, ok := names.record(r.Page); ok {
				out = append(
					out,
					SourceItem{Text: cmp.Or(rec.Key, "[["+r.Page+"]]"), URL: RulingURL(rec.ID)},
				)
			} else {
				out = append(
					out,
					SourceItem{Text: r.Text, URL: rulings.PageURL(r.Page), Ext: true},
				)
			}
		case r.URL != "":
			out = append(out, SourceItem{Text: r.URL, URL: r.URL})
		default:
			out = append(out, SourceItem{Text: r.Text})
		}
	}

	return out
}

// glossaryCards finds the cards and the records that a ruling names.
func glossaryCards(names Names) content.Cards {
	var out content.Cards

	if names.Record != nil {
		out.Record = func(title string) string {
			if rec, ok := names.Record(title); ok {
				return RulingURL(rec.ID)
			}

			return ""
		}
	}

	snap := names.Cards
	if snap == nil {
		return out
	}

	out.Card = func(id string) (string, string, bool) {
		c, ok := snap.Card(id)
		if !ok {
			return "", "", false
		}

		return c.Title, c.Image(""), true
	}
	out.ID = func(title string) string {
		if ids := snap.IDsByTitle(title); len(ids) > 0 {
			return ids[0]
		}

		return ""
	}
	out.House = func(id string) string {
		if c, ok := snap.Card(id); ok {
			return c.House
		}

		return ""
	}

	return out
}

func questionLabel(kind string) string {
	if IsTerm(kind) {
		return "Term"
	}

	return "Question"
}

func answerLabel(kind string) string {
	if IsTerm(kind) {
		return "Definition"
	}

	return "Answer"
}

// NewRevisionItem makes the view of a revision, with the wikitext as plain
// text.
func NewRevisionItem(v rulings.Revision, snap *cards.Snapshot) RevisionItem {
	out := RevisionItem{
		Number:   v.Number,
		Change:   v.Change,
		Author:   v.AuthorName,
		AuthorID: v.AuthorID,
		Note:     v.Note,
		Created:  v.CreatedAt.UTC().Format(time.DateOnly),
		Question: rulings.Plain(v.Question),
		Answer:   rulings.Plain(v.Answer),
		DateRaw:  v.DateRaw,
		AAType:   v.AAType,
		AASource: rulings.Plain(v.AASource),
		AAPages:  pageList(v.AAPages),

		RawQuestion: v.Question,
		RawAnswer:   v.Answer,
		RawSource:   v.AASource,
		DuplicateOf: v.DuplicateOf,
	}

	if v.RuledOn != nil {
		out.RuledOn = v.RuledOn.Format(time.DateOnly)
	}

	house := map[string]string{}

	for _, id := range v.Cards {
		ref := CardRef{ID: id, Title: id}
		if c, ok := snap.Card(id); ok {
			ref.Title, ref.Image = c.Title, c.Image("")
			house[id] = c.House
		}

		out.Cards = append(out.Cards, ref)
	}

	slices.SortStableFunc(out.Cards, func(a, b CardRef) int {
		return content.GalleryOrder(house[a.ID], a.Title, house[b.ID], b.Title)
	})

	return out
}

// WikiLink is a page of Archon Arcana. A template, such as a Cargo query,
// has no URL.
type WikiLink struct {
	Name, URL string
}

// pageList splits the AA pages field into links to the pages. A template,
// such as a Cargo query, stays one item without a link.
func pageList(raw string) []WikiLink {
	s := rulings.Plain(raw)
	if strings.Contains(raw, "{{") {
		return []WikiLink{{Name: s}}
	}

	var out []WikiLink

	for p := range strings.SplitSeq(s, "•") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, WikiLink{Name: p, URL: rulings.WikiURL(p)})
		}
	}

	return out
}

// RulingURL is the review page of a ruling.
func RulingURL(id string) string { return ReviewPath + "/" + id }

// CardFilterURL is the review list of the rulings of a card.
func CardFilterURL(title string) string {
	return ReviewPath + "?card=" + url.QueryEscape(title)
}

func itoa(n int) string { return strconv.Itoa(n) }

// statusLabel is the name of a status for people.
func statusLabel(s string) string {
	switch s {
	case rulings.StatusIdea:
		return "Proposal"
	case rulings.StatusDraft:
		return "Draft"
	case rulings.StatusInReview:
		return "Ready to publish"
	case rulings.StatusPublished:
		return "Published"
	case rulings.StatusWithdrawn:
		return "Withdrawn"
	case rulings.StatusDeleted:
		return "Deleted"
	case rulings.StatusDuplicate:
		return "Duplicate"
	}

	return s
}

// kindMeaning says what a kind of ruling is.
func kindMeaning(k string) string {
	switch k {
	case rulings.KindFAQ:
		return "A question and answer of the master rulebook FAQ. Its wording stays as the rulebook has it."
	case rulings.KindRuling:
		return "An official ruling of FFG outside the FAQ, such as an email answer."
	case rulings.KindCommentary:
		return "A comment that is not an official ruling, such as a community answer."
	case rulings.KindRule:
		return "One rule of the glossary. The question is the name of the rule."
	case rulings.KindErrata:
		return "An official errata of the master rulebook. The question is the name of the errata."
	case rulings.KindTiming:
		return "The timing chart of the master rulebook."
	case rulings.KindQuick:
		return "A quick answer for new players on learn.keyforge.cards. Archon Arcana does not have it."
	case rulings.KindOpen:
		return "A game state that the rulebook does not resolve. The answer gives each reasonable " +
			"interpretation. Archon Arcana does not have it."
	}

	return ""
}

// statusMeaning says what a status of a ruling means.
func statusMeaning(s string) string {
	switch s {
	case rulings.StatusIdea:
		return "A new proposal, or a published ruling that a reviewer brought up with a comment. " +
			"It is not in the queue. Any reviewer writes its wording, which makes it a draft."
	case rulings.StatusDraft:
		return "It waits for " + itoa(
			rulings.JudgeApprovals,
		) + " judge approvals of its newest revision."
	case rulings.StatusPublished:
		return "The ruling is live. Edit the draft to start a new revision."
	case rulings.StatusWithdrawn:
		return "The review ended it. Archon Arcana keeps it, marked as archived, and the card pages hide it."
	case rulings.StatusDeleted:
		return "The review removed it. The lists hide it, and the export removes it from Archon Arcana."
	case rulings.StatusDuplicate:
		return "The review merged it into another ruling. The original stays, and this ruling goes into its history."
	}

	return ""
}

// authorityLabel is the name of an authority for people.
func authorityLabel(a string) string {
	switch a {
	case rulings.AuthorityMBR:
		return "Master rulebook FAQ"
	case rulings.AuthorityGG:
		return "Ghost Galaxy"
	case rulings.AuthorityFFG:
		return "FFG"
	case rulings.AuthorityCommunity:
		return "Community"
	}

	return a
}

// ExportHead is the head of one change block of an export.
type ExportHead struct {
	// State is the block state, which gives the block its border color.
	State string
	Tag   string
	// Label places the block, such as "Block 4" or "Line 12".
	Label string
	// LabelURL makes the label a link to its Archon Arcana page.
	LabelURL       string
	Link, LinkText string
}

// hunkLabel is the line of the export where the first change of h is.
func hunkLabel(h rulings.Hunk) string {
	for _, l := range h {
		if l.Op == rulings.DiffSame {
			continue
		}

		if l.Op == rulings.DiffDelete {
			return "Line " + itoa(l.Old) + " on Archon Arcana"
		}

		return "Line " + itoa(l.New)
	}

	return ""
}

// blockHead is the head of the change block of a ruling block.
func blockHead(b ExportBlock) ExportHead {
	h := ExportHead{State: b.State, Tag: blockStateTag(b.State)}
	if b.Index >= 0 {
		h.Label = "Block " + itoa(b.Index+1)
	}

	if b.RulingID != "" {
		h.Link, h.LinkText = ReviewPath+"/"+b.RulingID, "Open the ruling"
	}

	return h
}

// glossaryHead is the head of the change block of a glossary page.
func glossaryHead(c rulings.GlossaryChange) ExportHead {
	h := ExportHead{State: "glossary", Tag: "Review change", Label: c.Title,
		LabelURL: c.URL(), Link: RulingURL(c.RulingID), LinkText: "Open the ruling"}
	if c.New {
		h.Tag = "New page"
	}

	return h
}

// blocksEmpty is the text of a rulings export with no change.
func blocksEmpty(e ExportView) string {
	if len(e.Blocks) > 0 {
		return ""
	}

	return "The rulings are the same as on the live page."
}

// glossaryEmpty is the text of a glossary export with no change.
func glossaryEmpty(e GlossaryExportView) string {
	if len(e.Changes) > 0 {
		return ""
	}

	return "Every published rule is the same as its Archon Arcana page."
}

// driftEmpty is the text of a document export with no change.
func driftEmpty(d DocExportView) string {
	if !d.Live || d.Missing || len(d.Drift) > 0 {
		return ""
	}

	return "The live page is the same as the export."
}

// matchCount tells how many records match the filters.
func matchCount(n int) string {
	if n == 1 {
		return "1 record matches."
	}

	return itoa(n) + " records match."
}
