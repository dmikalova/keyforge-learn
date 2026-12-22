package rulings

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// The roles and the verdicts of a review.
const (
	RoleJudge  = "judge"
	RoleEditor = "editor"

	VerdictApprove = "approve"
	VerdictChanges = "changes"
	VerdictSkip    = "skip"
)

// JudgeApprovals is the number of judge approvals that a draft needs.
const JudgeApprovals = 2

var (
	// ErrStale is a verdict on a revision that is not the newest.
	ErrStale = errors.New("the ruling has a newer revision")
	// ErrNotYourStep is a verdict that the reviewer cannot give now.
	ErrNotYourStep = errors.New("the ruling does not wait for this reviewer")
	// ErrNoChange is an edit that keeps the text of the newest revision.
	ErrNoChange = errors.New("the edit does not change the ruling")
)

// Reviewer is the person who gives a verdict, with their login roles.
type Reviewer struct {
	ID, Name      string
	Judge, Editor bool
}

// Review is one verdict on one revision.
type Review struct {
	Revision     int
	ReviewerID   string
	ReviewerName string
	Role         string
	Verdict      string
	Note         string
	CreatedAt    time.Time
	// DismissedName and DismissedAt are set for a "changes" verdict that a
	// judge or an editor dismissed.
	DismissedName string
	DismissedAt   *time.Time
}

// Queued is the next ruling for a reviewer and the step it waits for.
type Queued struct {
	Ruling Ruling
	// Role is the step: RoleJudge for a draft, RoleEditor for a ruling in
	// review.
	Role string
	// Approvals is the number of judge approvals of the newest revision.
	Approvals int
	// Waiting is the number of rulings that wait for this reviewer.
	Waiting int
}

// queueQuery picks the rulings that wait for a reviewer, the step furthest
// down the process first, then the oldest. $1 is the reviewer ID, $2 and $3
// are true for a judge and an editor. A ruling with a "changes" verdict on
// its newest revision waits for a new revision. An edit of a ruling on
// Archon Arcana comes before a new proposal: an edit is quicker to review.
// A ruling that the reviewer put off with a skip goes to the back of their
// queue, the oldest skip first.
const queueQuery = `WITH q AS (
	SELECT r.id,
		(SELECT count(*) FROM keyforge_learn.ruling_reviews a
		 WHERE a.ruling_id = r.id AND a.revision = v.number
		   AND a.role = 'judge' AND a.verdict = 'approve') AS approvals,
		CASE WHEN r.status = 'in_review' THEN 0 ELSE 1 END AS stage,
		(SELECT s.created_at FROM keyforge_learn.ruling_reviews s
		 WHERE s.ruling_id = r.id AND s.revision = v.number
		   AND s.reviewer_id = $1 AND s.verdict = 'skip') AS skipped,
		(SELECT f.change = 'new' FROM keyforge_learn.ruling_revisions f
		 WHERE f.ruling_id = r.id AND f.number = 1) AS proposal
	FROM keyforge_learn.rulings r
	JOIN LATERAL (SELECT number, author_id FROM keyforge_learn.ruling_revisions x
	              WHERE x.ruling_id = r.id ORDER BY x.number DESC LIMIT 1) v ON true
	WHERE ((r.status = 'in_review' AND $3) OR (r.status = 'draft' AND $2))
	  AND NOT EXISTS (SELECT 1 FROM keyforge_learn.ruling_reviews d
	                  WHERE d.ruling_id = r.id AND d.revision = v.number
	                    AND ((d.reviewer_id = $1 AND d.verdict <> 'skip'
	                          AND d.role = CASE WHEN r.status = 'in_review'
	                                            THEN 'editor' ELSE 'judge' END)
	                         OR (d.verdict = 'changes' AND d.dismissed_at IS NULL)))
)
SELECT q.id, q.approvals, count(*) OVER () FROM q
JOIN keyforge_learn.rulings r ON r.id = q.id
ORDER BY q.skipped NULLS FIRST, q.stage, q.proposal, q.approvals DESC, r.created_at,
	substring(r.import_key from ':([0-9]+)$')::int
LIMIT 1`

// Next returns the ruling that the reviewer should look at next, or
// ErrNotFound for an empty queue.
func (s *Store) Next(ctx context.Context, rv Reviewer) (Queued, error) {
	var (
		q  Queued
		id string
	)

	err := s.db.QueryRow(ctx, queueQuery, rv.ID, rv.Judge, rv.Editor).
		Scan(&id, &q.Approvals, &q.Waiting)
	if errors.Is(err, pgx.ErrNoRows) {
		return Queued{}, ErrNotFound
	}

	if err != nil {
		return Queued{}, fmt.Errorf("read the queue: %w", err)
	}

	r, err := scanRuling(s.db.QueryRow(ctx, rulingQuery+` WHERE r.id = $1`, id))
	if err != nil {
		return Queued{}, fmt.Errorf("read the queued ruling: %w", err)
	}

	q.Ruling, q.Role = r, RoleJudge
	if r.Status == StatusInReview {
		q.Role = RoleEditor
	}

	return q, nil
}

// AddReview records a verdict on the newest revision of a ruling. A skip
// can change to another verdict later; the other verdicts stay until the
// reviewer takes them back. The same verdict again changes nothing. Enough
// judge approvals move a draft to in_review, and an editor approval
// publishes it. It returns the new status.
func (s *Store) AddReview(
	ctx context.Context,
	id string,
	revision int,
	rv Reviewer,
	verdict, note string,
) (string, error) {
	if !IsUUID(id) {
		return "", ErrNotFound
	}

	var status string

	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var err error

		status, err = addReview(ctx, tx, id, revision, rv, verdict, note)

		return err
	})

	return status, err
}

func addReview(
	ctx context.Context,
	tx pgx.Tx,
	id string,
	revision int,
	rv Reviewer,
	verdict, note string,
) (string, error) {
	var status string

	err := tx.QueryRow(ctx,
		`SELECT status FROM keyforge_learn.rulings WHERE id = $1 FOR UPDATE`, id,
	).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}

	if err != nil {
		return "", fmt.Errorf("find the ruling: %w", err)
	}

	latest, err := latestRevision(ctx, tx, id)
	if err != nil {
		return "", err
	}

	if latest.Number != revision {
		return "", ErrStale
	}

	role := stepRole(status, rv)

	same, err := sameVerdict(ctx, tx, id, revision, rv, verdict, role)
	if err != nil {
		return "", err
	}

	if same {
		return status, nil
	}

	if role == "" {
		return "", ErrNotYourStep
	}

	tag, err := tx.Exec(ctx,
		`INSERT INTO keyforge_learn.ruling_reviews
		 (ruling_id, revision, reviewer_id, reviewer_name, role, verdict, note)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)
		 ON CONFLICT (ruling_id, revision, reviewer_id, role) DO UPDATE
		 SET role = $5, verdict = $6, note = $7, reviewer_name = $4, created_at = now()
		 WHERE keyforge_learn.ruling_reviews.verdict = 'skip'`,
		id, revision, rv.ID, rv.Name, role, verdict, note)
	if err != nil {
		return "", fmt.Errorf("insert the review: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return "", ErrNotYourStep
	}

	next := status

	if verdict == VerdictApprove {
		next, err = afterApproval(ctx, tx, id, revision, role)
		if err != nil {
			return "", err
		}
	}

	_, err = tx.Exec(ctx,
		`UPDATE keyforge_learn.rulings SET status = $2, updated_at = now() WHERE id = $1`,
		id, next)
	if err != nil {
		return "", fmt.Errorf("update the ruling: %w", err)
	}

	return next, nil
}

// sameVerdict reports whether the reviewer already gave this verdict on the
// revision in a role that they have. A repeated reaction then changes nothing
// and is not refused. step is the role of the current step of the reviewer:
// a judge approval does not count as the approval of the editor step.
func sameVerdict(
	ctx context.Context,
	tx pgx.Tx,
	id string,
	revision int,
	rv Reviewer,
	verdict, step string,
) (bool, error) {
	if verdict == VerdictSkip {
		return false, nil
	}

	rows, err := tx.Query(ctx,
		`SELECT role FROM keyforge_learn.ruling_reviews
		 WHERE ruling_id = $1 AND revision = $2 AND reviewer_id = $3 AND verdict = $4`,
		id, revision, rv.ID, verdict)
	if err != nil {
		return false, fmt.Errorf("find the review: %w", err)
	}

	roles, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return false, fmt.Errorf("find the review: %w", err)
	}

	for _, role := range roles {
		if step != "" && role != step {
			continue
		}

		if (role == RoleJudge && rv.Judge) || (role == RoleEditor && rv.Editor) {
			return true, nil
		}
	}

	return false, nil
}

// stepRole is the role in which a reviewer acts on a ruling, or "" if the
// ruling does not wait for them. Any editor publishes, also one who wrote
// the revision or approved it as a judge: two people can publish a ruling.
func stepRole(status string, rv Reviewer) string {
	switch {
	case status == StatusDraft && rv.Judge:
		return RoleJudge
	case status == StatusInReview && rv.Editor:
		return RoleEditor
	}

	return ""
}

func afterApproval(
	ctx context.Context,
	tx pgx.Tx,
	id string,
	revision int,
	role string,
) (string, error) {
	if role == RoleEditor {
		var change string

		err := tx.QueryRow(
			ctx,
			`SELECT change FROM keyforge_learn.ruling_revisions WHERE ruling_id = $1 AND number = $2`,
			id,
			revision,
		).Scan(&change)
		if err != nil {
			return "", fmt.Errorf("read the change: %w", err)
		}

		return endStatus(change), nil
	}

	var n int

	err := tx.QueryRow(ctx,
		`SELECT count(*) FROM keyforge_learn.ruling_reviews
		 WHERE ruling_id = $1 AND revision = $2 AND role = 'judge' AND verdict = 'approve'`,
		id, revision).Scan(&n)
	if err != nil {
		return "", fmt.Errorf("count the approvals: %w", err)
	}

	if n >= JudgeApprovals {
		return StatusInReview, nil
	}

	return StatusDraft, nil
}

// Reviews returns the verdicts on a ruling, the newest first.
func (s *Store) Reviews(ctx context.Context, id string) ([]Review, error) {
	if !IsUUID(id) {
		return nil, ErrNotFound
	}

	rows, err := s.db.Query(ctx,
		`SELECT revision, reviewer_id, reviewer_name, role, verdict, note, created_at,
		        coalesce(dismissed_name, ''), dismissed_at
		 FROM keyforge_learn.ruling_reviews WHERE ruling_id = $1
		 ORDER BY created_at DESC`, id)
	if err != nil {
		return nil, fmt.Errorf("read the reviews: %w", err)
	}

	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Review, error) {
		var v Review

		err := row.Scan(&v.Revision, &v.ReviewerID, &v.ReviewerName, &v.Role, &v.Verdict, &v.Note,
			&v.CreatedAt, &v.DismissedName, &v.DismissedAt)

		return v, err
	})
	if err != nil {
		return nil, fmt.Errorf("read the reviews: %w", err)
	}

	return out, nil
}

// waitingQuery lists every ruling that waits for a review step, in queue
// order. A ruling with a "changes" verdict on its newest revision waits for
// a new revision, not for a review.
const waitingQuery = `SELECT r.id,
	(SELECT count(*) FROM keyforge_learn.ruling_reviews a
	 WHERE a.ruling_id = r.id AND a.revision = v.number
	   AND a.role = 'judge' AND a.verdict = 'approve') AS approvals
FROM keyforge_learn.rulings r
JOIN LATERAL (SELECT number FROM keyforge_learn.ruling_revisions x
              WHERE x.ruling_id = r.id ORDER BY x.number DESC LIMIT 1) v ON true
WHERE r.status IN ('draft', 'in_review')
  AND NOT EXISTS (SELECT 1 FROM keyforge_learn.ruling_reviews d
                  WHERE d.ruling_id = r.id AND d.revision = v.number
                    AND d.verdict = 'changes' AND d.dismissed_at IS NULL)
ORDER BY CASE WHEN r.status = 'in_review' THEN 0 ELSE 1 END,
	(SELECT f.change = 'new' FROM keyforge_learn.ruling_revisions f
	 WHERE f.ruling_id = r.id AND f.number = 1),
	approvals DESC, r.created_at,
	substring(r.import_key from ':([0-9]+)$')::int`

// Waiting returns every ruling that waits for a review step, in the order
// of the queue.
func (s *Store) Waiting(ctx context.Context) ([]Queued, error) {
	rows, err := s.db.Query(ctx, waitingQuery)
	if err != nil {
		return nil, fmt.Errorf("list the waiting rulings: %w", err)
	}

	type idApprovals struct {
		id string
		n  int
	}

	ids, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (idApprovals, error) {
		var x idApprovals
		err := row.Scan(&x.id, &x.n)

		return x, err
	})
	if err != nil {
		return nil, fmt.Errorf("list the waiting rulings: %w", err)
	}

	list, err := byIDs(ctx, s, ids, func(x idApprovals) string { return x.id })
	if err != nil {
		return nil, err
	}

	out := make([]Queued, 0, len(ids))

	for _, x := range ids {
		r, ok := list[x.id]
		if !ok {
			continue
		}

		q := Queued{Ruling: r, Role: RoleJudge, Approvals: x.n, Waiting: len(ids)}
		if r.Status == StatusInReview {
			q.Role = RoleEditor
		}

		out = append(out, q)
	}

	return out, nil
}

// byIDs reads the rulings of a list of IDs.
func byIDs[T any](
	ctx context.Context,
	s *Store,
	items []T,
	id func(T) string,
) (map[string]Ruling, error) {
	ids := make([]string, 0, len(items))
	for _, it := range items {
		ids = append(ids, id(it))
	}

	rows, err := s.db.Query(ctx, rulingQuery+` WHERE r.id = ANY($1::uuid[])`, ids)
	if err != nil {
		return nil, fmt.Errorf("read the rulings: %w", err)
	}
	defer rows.Close()

	out := make(map[string]Ruling, len(ids))

	for rows.Next() {
		r, err := scanRuling(rows)
		if err != nil {
			return nil, fmt.Errorf("read a ruling: %w", err)
		}

		out[r.ID] = r
	}

	return out, rows.Err()
}

// Step is what a ruling waits for from one reviewer.
type Step struct {
	// Role is RoleJudge or RoleEditor, or "" if the ruling does not wait
	// for the reviewer.
	Role string
	// Approvals is the number of judge approvals of the newest revision.
	Approvals int
	// Changes is true if somebody asked for changes to the newest revision.
	Changes bool
	// Done is true if the reviewer gave a verdict other than a skip on the
	// newest revision.
	Done bool
	// Mine is the verdict of the reviewer on the newest revision, or "".
	Mine string
}

// Progress names the people who reviewed the newest revision.
type Progress struct {
	// Approvers are the judges who approved.
	Approvers []string
	// Asks are the open asks for changes, without dismissed asks.
	Asks []Ask
	// Publisher is the editor who published the revision, or "".
	Publisher string
}

// Ask is an open ask for changes: who asked and their note.
type Ask struct {
	Name, Note string
}

// ProgressOf collects the verdicts on the newest revision of a ruling.
func ProgressOf(r Ruling, reviews []Review) Progress {
	var p Progress

	for _, v := range reviews {
		if v.Revision != r.Latest.Number {
			continue
		}

		switch {
		case v.Verdict == VerdictChanges && v.DismissedAt == nil:
			p.Asks = append(p.Asks, Ask{Name: v.ReviewerName, Note: v.Note})
		case v.Verdict == VerdictApprove && v.Role == RoleJudge:
			p.Approvers = append(p.Approvers, v.ReviewerName)
		case v.Verdict == VerdictApprove && v.Role == RoleEditor:
			p.Publisher = v.ReviewerName
		}
	}

	return p
}

// StepFor returns the step that a ruling waits for from a reviewer. reviews
// are the verdicts on the ruling, in any order.
func StepFor(r Ruling, reviews []Review, rv Reviewer) Step {
	var st Step

	done := false
	role := stepRole(r.Status, rv)

	for _, v := range reviews {
		if v.Revision != r.Latest.Number {
			continue
		}

		switch {
		case v.Verdict == VerdictChanges && v.DismissedAt == nil:
			st.Changes = true
		case v.Role == RoleJudge && v.Verdict == VerdictApprove:
			st.Approvals++
		}

		// A judge approval does not do the editor step of the same person.
		if v.ReviewerID == rv.ID && v.Verdict != VerdictSkip && (role == "" || v.Role == role) {
			done = true
			st.Mine = v.Verdict
		}
	}

	st.Done = done
	if !done && !st.Changes {
		st.Role = role
	}

	return st
}

// Wording is the new text of a ruling in an edit, and its new cards.
type Wording struct {
	Question, Answer, Note string
	// Source, if not nil, is the new RulesSource wikitext.
	Source *string
	// Date, if not nil, is the new ruling date as YYYY-MM-DD, or "" for none.
	Date *string
	// Cards, if not nil, are the new dataset card IDs.
	Cards *Cards
	// Kind, if not "", is the new kind of a proposal that Archon Arcana does
	// not have yet.
	Kind string
	// NewRevision keeps the reviewer's own unreviewed edit and adds a new
	// revision after it, so a bulk edit keeps the note of that edit.
	NewRevision bool
}

// apply returns the content with the edit.
func (w Wording) apply(c Content) (Content, error) {
	c.Question, c.Answer = w.Question, w.Answer
	w.Cards.apply(&c)

	// A source that only reads back in another form keeps its old text.
	if w.Source != nil && *w.Source != SourceWiki(SourceText(c.AASource)) {
		c.AASource = *w.Source
	}

	if w.Date != nil {
		if err := c.SetDate(*w.Date); err != nil {
			return c, err
		}
	}

	return c, nil
}

// Cards are the cards of a ruling: the dataset card IDs, and the Archon
// Arcana RulesPages that attach the ruling to their pages, such as
// "•Anger•Bumpsy•".
type Cards struct {
	IDs   []string
	Pages string
}

// apply puts the cards into a content. The IDs are sorted.
func (c *Cards) apply(to *Content) {
	if c == nil {
		return
	}

	to.Cards = slices.Sorted(slices.Values(c.IDs))
	to.AAPages = c.Pages
}

// Revise saves new wording for a ruling as a new revision by the reviewer.
// The new revision needs its own approvals, so the ruling goes back to
// draft. An edit right after an edit of the same reviewer that nobody
// reviewed replaces that edit (MergesInto), so the history keeps one step. The Archon Arcana export keeps the old block of a published ruling
// until the edit is published. base is the revision that the reviewer
// edited. A withdrawn ruling cannot change.
func (s *Store) Revise(
	ctx context.Context,
	id string,
	base int,
	rv Reviewer,
	w Wording,
) error {
	if !IsUUID(id) {
		return ErrNotFound
	}

	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var status, kind string

		var key *string

		err := tx.QueryRow(
			ctx,
			`SELECT status, kind, import_key FROM keyforge_learn.rulings WHERE id = $1 FOR UPDATE`,
			id,
		).Scan(&status, &kind, &key)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}

		if err != nil {
			return fmt.Errorf("find the ruling: %w", err)
		}

		if status == StatusWithdrawn || Removed(status) {
			return ErrNotYourStep
		}

		latest, err := latestRevision(ctx, tx, id)
		if err != nil {
			return err
		}

		if latest.Number != base {
			return ErrStale
		}

		c, err := revisedContent(ctx, tx, id, kind, key, latest.Content, w)
		if err != nil {
			return err
		}

		merge := false
		if !w.NewRevision {
			merge, err = mergesInto(ctx, tx, id, latest, rv)
			if err != nil {
				return err
			}
		}

		if merge {
			err = replaceRevision(ctx, tx, id, base, cmp.Or(w.Note, latest.Note), c)
		} else {
			err = addRevision(ctx, tx, id, base+1, ChangeWording, w.Note, c)
			if err == nil {
				err = setAuthor(ctx, tx, id, base+1, rv)
			}
		}

		if err != nil {
			return err
		}

		_, err = tx.Exec(ctx,
			`UPDATE keyforge_learn.rulings SET status = 'draft', updated_at = now() WHERE id = $1`,
			id)
		if err != nil {
			return fmt.Errorf("update the ruling: %w", err)
		}

		return nil
	})
}

// revisedContent is the content after the edit w, with the kind of the
// ruling changed if the edit asks. It returns ErrNoChange for an edit that
// changes nothing.
func revisedContent(
	ctx context.Context,
	tx pgx.Tx,
	id, kind string,
	key *string,
	old Content,
	w Wording,
) (Content, error) {
	c, err := w.apply(old)
	if err != nil {
		return c, err
	}

	newKind := w.Kind != "" && w.Kind != kind
	if newKind {
		if err := setKind(ctx, tx, id, w.Kind, key); err != nil {
			return c, err
		}

		c.AAType = KindAAType(w.Kind)
	}

	if c.Same(old) && !newKind {
		return c, ErrNoChange
	}

	return c, nil
}

// setKind changes the kind of a proposal. Only a ruling that started as a
// new proposal and has no Archon Arcana block can change its kind: the kind
// of an imported ruling picks its Archon Arcana page.
func setKind(ctx context.Context, tx pgx.Tx, id, kind string, key *string) error {
	authority, ok := kindAuthority(kind)
	if !ok {
		return ErrNotValid
	}

	var first string

	err := tx.QueryRow(ctx,
		`SELECT change FROM keyforge_learn.ruling_revisions WHERE ruling_id = $1 AND number = 1`,
		id,
	).Scan(&first)
	if err != nil {
		return fmt.Errorf("find the first revision: %w", err)
	}

	if first != ChangeNew || key != nil && *key != "" {
		return ErrNotYourStep
	}

	_, err = tx.Exec(ctx,
		`UPDATE keyforge_learn.rulings SET kind = $2, authority = $3 WHERE id = $1`,
		id, kind, authority)
	if err != nil {
		return fmt.Errorf("change the kind: %w", err)
	}

	return nil
}

// MergesInto reports whether a new edit of the reviewer replaces the
// newest revision: an edit (not the first revision) by the same reviewer
// that nobody reviewed yet. A skip is no review: only the skipper sees it.
func MergesInto(latest Revision, rv Reviewer, reviews []Review) bool {
	if latest.Number < 2 || latest.Change != ChangeWording || rv.ID == "" ||
		latest.AuthorID != rv.ID {
		return false
	}

	for _, r := range reviews {
		if r.Revision == latest.Number && r.Verdict != VerdictSkip {
			return false
		}
	}

	return true
}

// mergesInto is MergesInto with the reviews of the newest revision.
func mergesInto(
	ctx context.Context,
	tx pgx.Tx,
	id string,
	latest Revision,
	rv Reviewer,
) (bool, error) {
	if !MergesInto(latest, rv, nil) {
		return false, nil
	}

	var reviewed bool

	err := tx.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM keyforge_learn.ruling_reviews
		 WHERE ruling_id = $1 AND revision = $2 AND verdict <> 'skip')`, id, latest.Number,
	).Scan(&reviewed)
	if err != nil {
		return false, fmt.Errorf("read the reviews of the revision: %w", err)
	}

	return !reviewed, nil
}

// Discard ends an open edit of a ruling from Archon Arcana: a new revision
// brings back the text of the newest import, and the ruling is published
// again. The author of the edit or an editor can discard it.
func (s *Store) Discard(ctx context.Context, id string, revision int, rv Reviewer) error {
	if !IsUUID(id) {
		return ErrNotFound
	}

	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var status string

		err := tx.QueryRow(ctx,
			`SELECT status FROM keyforge_learn.rulings WHERE id = $1 FOR UPDATE`, id,
		).Scan(&status)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}

		if err != nil {
			return fmt.Errorf("find the ruling: %w", err)
		}

		latest, err := latestRevision(ctx, tx, id)
		if err != nil {
			return err
		}

		if latest.Number != revision {
			return ErrStale
		}

		if !Discardable(status, latest.Change) {
			return ErrNotValid
		}

		if latest.AuthorID != rv.ID && !rv.Editor {
			return ErrNotYourStep
		}

		if Ends(latest.Change) {
			return reopen(ctx, tx, id, latest, rv)
		}

		// A review request keeps the published text, so its close keeps it too.
		back, note := latest, "Closed the review request with no change."
		if latest.Change != ChangeFlag {
			back, note, err = newestImport(ctx, tx, id)
			if err != nil {
				return err
			}
		}

		change := ChangeWording
		if sameText(back.Question, latest.Question) && sameText(back.Answer, latest.Answer) {
			change = ChangeMetadata
		}

		err = addRevision(ctx, tx, id, revision+1, change, note, back.Content)
		if err != nil {
			return err
		}

		if err := setAuthor(ctx, tx, id, revision+1, rv); err != nil {
			return err
		}

		_, err = tx.Exec(
			ctx,
			`UPDATE keyforge_learn.rulings SET status = 'published', updated_at = now() WHERE id = $1`,
			id,
		)
		if err != nil {
			return fmt.Errorf("update the ruling: %w", err)
		}

		return nil
	})
}

// Discardable reports whether a ruling has an open edit that Discard can
// end: a draft or a ruling in review whose newest revision changes it, or
// a review request of a published ruling.
func Discardable(status, change string) bool {
	if status == StatusIdea {
		return change == ChangeFlag
	}

	return (status == StatusDraft || status == StatusInReview) &&
		(change == ChangeWording || change == ChangeMetadata || Ends(change))
}

// Ends reports whether a change proposes to end a ruling.
func Ends(change string) bool {
	return change == ChangeWithdraw || change == ChangeDelete || change == ChangeDuplicate
}

// reopen ends a proposal to end a ruling. A new revision takes the content
// of the revision before the proposal, and the ruling gets back its status.
func reopen(ctx context.Context, tx pgx.Tx, id string, latest Revision, rv Reviewer) error {
	var published bool

	prev, err := scanRevision(tx.QueryRow(ctx,
		`SELECT `+revisionColumns+`,
		   (v.author_id IS NULL AND (r.import_key LIKE 'aa-%' OR r.import_key LIKE 'kfc-%' OR r.import_key LIKE 'mbr-errata:%'))
		   OR EXISTS (SELECT 1 FROM keyforge_learn.ruling_reviews w
		              WHERE w.ruling_id = v.ruling_id AND w.revision = v.number
		                AND w.role = 'editor' AND w.verdict = 'approve')
		 FROM keyforge_learn.ruling_revisions v
		 JOIN keyforge_learn.rulings r ON r.id = v.ruling_id
		 WHERE v.ruling_id = $1 AND v.number < $2 ORDER BY v.number DESC LIMIT 1`,
		id, latest.Number), nil, &published)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotValid
	}

	if err != nil {
		return fmt.Errorf("read the revision before the proposal: %w", err)
	}

	// The published revision was live before the proposal, so the ruling
	// is published again. An open edit or proposal goes back to the review.
	status := StatusDraft

	switch {
	case published:
		status = StatusPublished
	case prev.Change == ChangeFlag || strings.TrimSpace(prev.Answer) == "":
		status = StatusIdea
	}

	n := latest.Number + 1

	err = addRevision(
		ctx,
		tx,
		id,
		n,
		ChangeMetadata,
		"Withdrew the proposal to close it.",
		prev.Content,
	)
	if err != nil {
		return err
	}

	if err := setAuthor(ctx, tx, id, n, rv); err != nil {
		return err
	}

	_, err = tx.Exec(
		ctx,
		`UPDATE keyforge_learn.rulings SET status = $2, updated_at = now() WHERE id = $1`,
		id,
		status,
	)
	if err != nil {
		return fmt.Errorf("update the ruling: %w", err)
	}

	return nil
}

// newestImport returns the newest revision from Archon Arcana, and the note
// of a discard back to it.
func newestImport(ctx context.Context, tx pgx.Tx, id string) (Revision, string, error) {
	v, err := scanRevision(tx.QueryRow(ctx,
		`SELECT `+revisionColumns+` FROM keyforge_learn.ruling_revisions v
		 WHERE v.ruling_id = $1 AND v.change = 'import' ORDER BY v.number DESC LIMIT 1`, id), nil)
	if errors.Is(err, pgx.ErrNoRows) {
		return Revision{}, "", ErrNotValid
	}

	if err != nil {
		return Revision{}, "", fmt.Errorf("read the newest import: %w", err)
	}

	return v, "Discarded the proposed change.", nil
}

// Flag brings a published ruling up for review with a note, before anyone
// writes new wording. The ruling needs a write-up, and its published text
// stays live until an edit is published. base is the revision that the
// reviewer saw.
func (s *Store) Flag(ctx context.Context, id string, base int, rv Reviewer, note string) error {
	if !IsUUID(id) {
		return ErrNotFound
	}

	if note == "" {
		return ErrNotValid
	}

	if !rv.Judge && !rv.Editor {
		return ErrNotYourStep
	}

	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var status string

		err := tx.QueryRow(ctx,
			`SELECT status FROM keyforge_learn.rulings WHERE id = $1 FOR UPDATE`, id,
		).Scan(&status)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}

		if err != nil {
			return fmt.Errorf("find the ruling: %w", err)
		}

		if status != StatusPublished {
			return ErrNotYourStep
		}

		latest, err := latestRevision(ctx, tx, id)
		if err != nil {
			return err
		}

		if latest.Number != base {
			return ErrStale
		}

		if err := addRevision(ctx, tx, id, base+1, ChangeFlag, note, latest.Content); err != nil {
			return err
		}

		if err := setAuthor(ctx, tx, id, base+1, rv); err != nil {
			return err
		}

		_, err = tx.Exec(
			ctx,
			`UPDATE keyforge_learn.rulings SET status = 'idea', updated_at = now() WHERE id = $1`,
			id,
		)
		if err != nil {
			return fmt.Errorf("update the ruling: %w", err)
		}

		return nil
	})
}

func setAuthor(ctx context.Context, tx pgx.Tx, id string, number int, rv Reviewer) error {
	_, err := tx.Exec(ctx,
		`UPDATE keyforge_learn.ruling_revisions SET author_id = $3, author_name = $4
		 WHERE ruling_id = $1 AND number = $2`, id, number, rv.ID, rv.Name)
	if err != nil {
		return fmt.Errorf("set the author: %w", err)
	}

	return nil
}

// Proposed is a new ruling that a reviewer proposes.
type Proposed struct {
	Kind     string
	Question string
	Answer   string
	Note     string
	// Cards are dataset card IDs.
	Cards []string
	// Pages is the Archon Arcana RulesPages of the cards.
	Pages string
	// Source is the RulesSource wikitext.
	Source string
	// Date is the ruling date as YYYY-MM-DD, or "" for none.
	Date string
}

// KindAAType is the Archon Arcana RulesType of a new ruling of a kind. A
// draft from before the type was saved reads as this type too.
func KindAAType(kind string) string {
	switch kind {
	case KindFAQ:
		return "FAQ"
	case KindRuling:
		return "FFGRuling"
	case KindCommentary:
		return "Commentary"
	}

	return ""
}

// kindAuthority is the authority of a new ruling of a kind, as the Archon
// Arcana page of the kind has it.
func kindAuthority(kind string) (string, bool) {
	switch kind {
	case KindFAQ, KindRule, KindTiming, KindErrata:
		return AuthorityMBR, true
	case KindRuling:
		return AuthorityFFG, true
	case KindCommentary, KindQuick:
		return AuthorityCommunity, true
	}

	return "", false
}

// ErrNotValid is a proposal without a known kind or any text.
var ErrNotValid = errors.New("the proposal is not valid")

// Create saves a new ruling from a reviewer as a draft. A proposal without
// an answer is an idea that needs a write-up. It returns the ID.
func (s *Store) Create(ctx context.Context, p Proposed, rv Reviewer) (string, error) {
	authority, ok := kindAuthority(p.Kind)
	if !ok || (p.Answer == "" && p.Question == "" && p.Note == "") || (!rv.Judge && !rv.Editor) {
		return "", ErrNotValid
	}

	status := StatusDraft
	if p.Answer == "" {
		status = StatusIdea
	}

	c := Content{
		Question: p.Question,
		Answer:   p.Answer,
		Cards:    slices.Sorted(slices.Values(p.Cards)),
		AAPages:  p.Pages,
		AAType:   KindAAType(p.Kind),
		AASource: p.Source,
	}
	if err := c.SetDate(p.Date); err != nil {
		return "", err
	}

	var id string

	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx,
			`INSERT INTO keyforge_learn.rulings (kind, authority, status)
			 VALUES ($1, $2, $3) RETURNING id`,
			p.Kind, authority, status).Scan(&id)
		if err != nil {
			return fmt.Errorf("insert the ruling: %w", err)
		}

		if err := addRevision(ctx, tx, id, 1, ChangeNew, p.Note, c); err != nil {
			return err
		}

		return setAuthor(ctx, tx, id, 1, rv)
	})

	return id, err
}

// DismissChanges dismisses the "changes" verdicts on the newest revision of
// a ruling, so that it waits for the review again. Each judge and editor can
// dismiss them.
func (s *Store) DismissChanges(ctx context.Context, id string, revision int, rv Reviewer) error {
	if !IsUUID(id) {
		return ErrNotFound
	}

	if !rv.Judge && !rv.Editor {
		return ErrNotYourStep
	}

	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var status string

		err := tx.QueryRow(ctx,
			`SELECT status FROM keyforge_learn.rulings WHERE id = $1 FOR UPDATE`, id,
		).Scan(&status)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}

		if err != nil {
			return fmt.Errorf("find the ruling: %w", err)
		}

		latest, err := latestRevision(ctx, tx, id)
		if err != nil {
			return err
		}

		if latest.Number != revision {
			return ErrStale
		}

		tag, err := tx.Exec(ctx,
			`UPDATE keyforge_learn.ruling_reviews
			 SET dismissed_by = $3, dismissed_name = $4, dismissed_at = now()
			 WHERE ruling_id = $1 AND revision = $2 AND verdict = 'changes'
			   AND dismissed_at IS NULL`,
			id, revision, rv.ID, rv.Name)
		if err != nil {
			return fmt.Errorf("dismiss the changes: %w", err)
		}

		if tag.RowsAffected() == 0 {
			return ErrNotYourStep
		}

		return nil
	})
}

// Retract takes back the verdict of a reviewer on the newest revision of a
// ruling, so that they can review it again. verdict and role limit the
// verdict that it takes back; "" matches each one. A judge approval that
// drops a ruling under JudgeApprovals moves it back to draft. A published
// ruling keeps its verdicts. It returns the new status.
func (s *Store) Retract(
	ctx context.Context,
	id string,
	revision int,
	rv Reviewer,
	verdict, role string,
) (string, error) {
	if !IsUUID(id) {
		return "", ErrNotFound
	}

	var next string

	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var status string

		err := tx.QueryRow(ctx,
			`SELECT status FROM keyforge_learn.rulings WHERE id = $1 FOR UPDATE`, id,
		).Scan(&status)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}

		if err != nil {
			return fmt.Errorf("find the ruling: %w", err)
		}

		latest, err := latestRevision(ctx, tx, id)
		if err != nil {
			return err
		}

		if latest.Number != revision {
			return ErrStale
		}

		if status != StatusDraft && status != StatusInReview {
			return ErrNotYourStep
		}

		tag, err := tx.Exec(ctx,
			`DELETE FROM keyforge_learn.ruling_reviews
			 WHERE ruling_id = $1 AND revision = $2 AND reviewer_id = $3
			   AND verdict <> 'skip'
			   AND ($4 = '' OR verdict = $4) AND ($5 = '' OR role = $5)`,
			id, revision, rv.ID, verdict, role)
		if err != nil {
			return fmt.Errorf("delete the review: %w", err)
		}

		if tag.RowsAffected() == 0 {
			return ErrNotYourStep
		}

		next, err = afterApproval(ctx, tx, id, revision, RoleJudge)
		if err != nil {
			return err
		}

		_, err = tx.Exec(ctx,
			`UPDATE keyforge_learn.rulings SET status = $2, updated_at = now() WHERE id = $1`,
			id, next)
		if err != nil {
			return fmt.Errorf("update the ruling: %w", err)
		}

		return nil
	})

	return next, err
}

// endStatus is the status of a ruling after an editor publishes a revision
// with the change.
func endStatus(change string) string {
	switch change {
	case ChangeWithdraw:
		return StatusWithdrawn
	case ChangeDelete:
		return StatusDeleted
	case ChangeDuplicate:
		return StatusDuplicate
	}

	return StatusPublished
}

// Ending is a proposal to end a ruling: withdraw it, delete it, or merge it
// into another ruling as a duplicate.
type Ending struct {
	// Change is ChangeWithdraw, ChangeDelete or ChangeDuplicate.
	Change string
	// Original is the ruling that a duplicate merges into.
	Original string
	Note     string
	// Edit also proposes the text of the duplicate as an edit of the
	// original.
	Edit bool
	// Cards, if not nil, are the cards of the original after the edit.
	Cards *Cards
	// KeepQuestion and KeepAnswer keep the question or the answer of the
	// original in the edit. Without them the edit takes the text of the
	// duplicate.
	KeepQuestion, KeepAnswer bool
	// MergeSources adds the sources of the duplicate to the original in the
	// edit.
	MergeSources bool
}

// ErrBadOriginal is a duplicate proposal whose original is missing, removed
// or the ruling itself.
var ErrBadOriginal = errors.New("the original ruling is not valid")

// ProposeEnd saves a proposal to end a ruling as a new revision by the
// reviewer. The revision keeps the content and needs its own approvals, so
// the ruling goes back to draft. When an editor publishes it, the ruling
// becomes withdrawn, deleted or duplicate. A duplicate of an open proposal
// closes at once: nothing of it is published. base is the revision that
// the reviewer saw.
func (s *Store) ProposeEnd(ctx context.Context, id string, base int, rv Reviewer, e Ending) error {
	if !IsUUID(id) {
		return ErrNotFound
	}

	if !rv.Judge && !rv.Editor {
		return ErrNotYourStep
	}

	e, err := checkEnding(id, e)
	if err != nil {
		return err
	}

	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		status, err := canEnd(ctx, tx, id, e)
		if err != nil {
			return err
		}

		latest, err := latestRevision(ctx, tx, id)
		if err != nil {
			return err
		}

		if latest.Number != base {
			return ErrStale
		}

		if e.Edit {
			if err := addMergeEdit(ctx, tx, e, latest.Content, rv); err != nil {
				return err
			}
		}

		next := StatusDraft

		if e.Change == ChangeDuplicate {
			open, err := openProposal(ctx, tx, id, status)
			if err != nil {
				return err
			}

			if open {
				next = StatusDuplicate
			}
		}

		return addEnding(ctx, tx, id, latest, rv, e, next)
	})
}

// checkEnding checks the form of a proposal to end the ruling id.
func checkEnding(id string, e Ending) (Ending, error) {
	switch e.Change {
	case ChangeWithdraw, ChangeDelete:
		e.Original, e.Edit = "", false
	case ChangeDuplicate:
		if !IsUUID(e.Original) || e.Original == id {
			return e, ErrBadOriginal
		}
	default:
		return e, ErrNotValid
	}

	return e, nil
}

// canEnd locks the ruling and checks that it and the original allow the
// proposal. It returns the status of the ruling.
func canEnd(ctx context.Context, tx pgx.Tx, id string, e Ending) (string, error) {
	status, err := lockStatus(ctx, tx, id)
	if err != nil {
		return "", err
	}

	if Removed(status) || (status == StatusWithdrawn && e.Change == ChangeWithdraw) {
		return "", ErrNotYourStep
	}

	if e.Change == ChangeWithdraw {
		if ok, err := withdrawable(ctx, tx, id); err != nil || !ok {
			return "", cmp.Or(err, ErrNotValid)
		}
	}

	if e.Original == "" {
		return status, nil
	}

	var orig string

	err = tx.QueryRow(ctx,
		`SELECT status FROM keyforge_learn.rulings WHERE id = $1`, e.Original,
	).Scan(&orig)

	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return "", ErrBadOriginal
	case err != nil:
		return "", fmt.Errorf("find the original: %w", err)
	case Removed(orig):
		return "", ErrBadOriginal
	}

	return status, nil
}

// withdrawable reports whether a ruling can be withdrawn.
func withdrawable(ctx context.Context, tx pgx.Tx, id string) (bool, error) {
	var kind string

	err := tx.QueryRow(ctx, `SELECT kind FROM keyforge_learn.rulings WHERE id = $1`, id).Scan(&kind)
	if err != nil {
		return false, fmt.Errorf("read the kind: %w", err)
	}

	return Withdrawable(kind), nil
}

// Withdrawable reports whether a ruling of the kind can be withdrawn.
// Archon Arcana archives no FAQ of the rulebook: it edits or removes them.
func Withdrawable(kind string) bool {
	return kind != KindFAQ
}

// openProposal reports whether the ruling is a proposal in the review that
// was never published.
func openProposal(ctx context.Context, tx pgx.Tx, id, status string) (bool, error) {
	if status != StatusDraft && status != StatusInReview {
		return false, nil
	}

	var first string

	err := tx.QueryRow(
		ctx,
		`SELECT change FROM keyforge_learn.ruling_revisions WHERE ruling_id = $1 AND number = 1`,
		id,
	).Scan(&first)
	if err != nil {
		return false, fmt.Errorf("read the first revision: %w", err)
	}

	return first == ChangeNew, nil
}

// addMergeEdit adds a duplicate to the original as an edit by the reviewer:
// its question and its answer unless KeepQuestion or KeepAnswer, and with MergeSources its
// sources. A part that the duplicate does not have keeps the text of the
// original. The edit needs its own approvals, so the original goes back to
// draft.
func addMergeEdit(
	ctx context.Context,
	tx pgx.Tx,
	e Ending,
	from Content,
	rv Reviewer,
) error {
	orig := e.Original

	status, err := lockStatus(ctx, tx, orig)
	if err != nil {
		return err
	}

	if status == StatusWithdrawn {
		return ErrBadOriginal
	}

	latest, err := latestRevision(ctx, tx, orig)
	if err != nil {
		return err
	}

	c := mergedContent(latest.Content, from, e)
	e.Cards.apply(&c)

	if c.Same(latest.Content) {
		return nil
	}

	n := latest.Number + 1
	if err := addRevision(
		ctx,
		tx,
		orig,
		n,
		ChangeWording,
		cmp.Or(e.Note, "Merged from a duplicate"),
		c,
	); err != nil {
		return err
	}

	if err := setAuthor(ctx, tx, orig, n, rv); err != nil {
		return err
	}

	_, err = tx.Exec(
		ctx,
		`UPDATE keyforge_learn.rulings SET status = 'draft', updated_at = now() WHERE id = $1`,
		orig,
	)
	if err != nil {
		return fmt.Errorf("update the original: %w", err)
	}

	return nil
}

// mergedContent is the original with the text of a duplicate. An empty
// question or answer of the duplicate keeps the one of the original, and a
// date of the original stays.
func mergedContent(orig, from Content, e Ending) Content {
	c := orig

	if !e.KeepQuestion {
		c.Question = cmp.Or(strings.TrimSpace(from.Question), orig.Question)
	}

	if !e.KeepAnswer {
		c.Answer = cmp.Or(strings.TrimSpace(from.Answer), orig.Answer)
	}

	if e.MergeSources {
		c.AASource = MergeSources(orig.AASource, from.AASource)
	}

	if c.RuledOn == nil && c.DateRaw == "" {
		c.RuledOn, c.DateRaw = from.RuledOn, from.DateRaw
	}

	return c
}

// lockStatus locks a ruling for the transaction and returns its status.
func lockStatus(ctx context.Context, tx pgx.Tx, id string) (string, error) {
	var status string

	err := tx.QueryRow(ctx,
		`SELECT status FROM keyforge_learn.rulings WHERE id = $1 FOR UPDATE`, id,
	).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}

	if err != nil {
		return "", fmt.Errorf("find the ruling: %w", err)
	}

	return status, nil
}

// addEnding adds the revision of a proposal to end a ruling after latest,
// and sets the status of the ruling: draft for its review, or the end
// status at once.
func addEnding(
	ctx context.Context,
	tx pgx.Tx,
	id string,
	latest Revision,
	rv Reviewer,
	e Ending,
	status string,
) error {
	n := latest.Number + 1

	c := latest.Content
	if e.Change == ChangeWithdraw {
		c.AAType = archivedType(c.AAType)
	}

	if err := addRevision(ctx, tx, id, n, e.Change, e.Note, c); err != nil {
		return err
	}

	if err := setAuthor(ctx, tx, id, n, rv); err != nil {
		return err
	}

	if e.Original != "" {
		_, err := tx.Exec(ctx,
			`UPDATE keyforge_learn.ruling_revisions SET duplicate_of = $3
			 WHERE ruling_id = $1 AND number = $2`, id, n, e.Original)
		if err != nil {
			return fmt.Errorf("set the original: %w", err)
		}
	}

	_, err := tx.Exec(
		ctx,
		`UPDATE keyforge_learn.rulings SET status = $2, updated_at = now() WHERE id = $1`,
		id,
		status,
	)
	if err != nil {
		return fmt.Errorf("update the ruling: %w", err)
	}

	return nil
}

// archivedType is the Archon Arcana RulesType of a withdrawn ruling, such as
// ArchivedCommentary for Commentary. Archived FFG rulings use
// ArchivedRuling. The card pages show no archived type.
func archivedType(t string) string {
	switch {
	case strings.HasPrefix(t, "Archived"):
		return t
	case t == "FFGRuling":
		return "ArchivedRuling"
	case t == "":
		return ""
	}

	return "Archived" + t
}

// Duplicates returns the rulings that the review merged into the ruling.
func (s *Store) Duplicates(ctx context.Context, id string) ([]Ruling, error) {
	if !IsUUID(id) {
		return nil, ErrNotFound
	}

	rows, err := s.db.Query(
		ctx,
		rulingQuery+` WHERE r.status = 'duplicate' AND v.duplicate_of = $1 ORDER BY r.updated_at`,
		id,
	)
	if err != nil {
		return nil, fmt.Errorf("read the duplicates: %w", err)
	}

	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Ruling, error) {
		return scanRuling(row)
	})
	if err != nil {
		return nil, fmt.Errorf("read the duplicates: %w", err)
	}

	return out, nil
}

// Deletable reports whether the reviewer may delete a ruling at once: a
// proposal or draft that was never published, that only they wrote, and
// that nobody else reviewed.
func Deletable(ru Ruling, revs []Revision, reviews []Review, reviewerID string) bool {
	if ru.First != ChangeNew || reviewerID == "" ||
		(ru.Status != StatusIdea && ru.Status != StatusDraft && ru.Status != StatusInReview) {
		return false
	}

	for i := range revs {
		if revs[i].AuthorID != reviewerID {
			return false
		}
	}

	for i := range reviews {
		if reviews[i].ReviewerID != reviewerID {
			return false
		}
	}

	return true
}

// DeleteOwn deletes a ruling that Deletable allows, with its revisions and
// reviews. Any other ruling is ErrNotYourStep.
func (s *Store) DeleteOwn(ctx context.Context, id string, rv Reviewer) error {
	if !IsUUID(id) {
		return ErrNotFound
	}

	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var (
			status, first string
			others        bool
		)

		err := tx.QueryRow(ctx,
			`SELECT r.status,
			   (SELECT f.change FROM keyforge_learn.ruling_revisions f
			    WHERE f.ruling_id = r.id AND f.number = 1),
			   EXISTS (SELECT 1 FROM keyforge_learn.ruling_revisions v
			           WHERE v.ruling_id = r.id AND coalesce(v.author_id, '') <> $2)
			   OR EXISTS (SELECT 1 FROM keyforge_learn.ruling_reviews w
			              WHERE w.ruling_id = r.id AND w.reviewer_id <> $2)
			 FROM keyforge_learn.rulings r WHERE r.id = $1 FOR UPDATE`,
			id, rv.ID).Scan(&status, &first, &others)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}

		if err != nil {
			return fmt.Errorf("find the ruling: %w", err)
		}

		ru := Ruling{Status: status, First: first}
		if others || !Deletable(ru, nil, nil, rv.ID) {
			return ErrNotYourStep
		}

		if _, err := tx.Exec(
			ctx,
			`DELETE FROM keyforge_learn.rulings WHERE id = $1`,
			id,
		); err != nil {
			return fmt.Errorf("delete the ruling: %w", err)
		}

		return nil
	})
}
