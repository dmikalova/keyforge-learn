package rulings

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// DocTimingChart is the Comprehensive Timing Chart of the KeyForge Event
// Organizers Association.
const DocTimingChart = "comprehensive-timing-chart"

// DocumentInfo is a document that the review edits as one text.
type DocumentInfo struct {
	ID    string
	Title string
	// AATitle is the title of the page on Archon Arcana.
	AATitle string
}

// Documents are the documents of the review.
var Documents = []DocumentInfo{
	{DocTimingChart, "Comprehensive Timing Chart", "Comprehensive Timing Chart"},
}

// DocumentByID returns the document with the ID.
func DocumentByID(id string) (DocumentInfo, bool) {
	for _, d := range Documents {
		if d.ID == id {
			return d, true
		}
	}

	return DocumentInfo{}, false
}

// AAPage is the Archon Arcana page of the document, for the live read.
func (d DocumentInfo) AAPage() AAPage {
	return AAPage{Key: "doc-" + d.ID, Title: d.AATitle, Name: d.Title}
}

// The kinds of document revision.
const (
	DocSeed       = "seed"
	DocSuggestion = "suggestion"
	DocAgentic    = "agentic"
)

// The verdicts of a document decision.
const (
	DocPublish  = "publish"
	DocReject   = "reject"
	DocWithdraw = "withdraw"
	DocPromote  = "promote"
)

// The states of a document revision. Open waits for a timing chart editor,
// and agentic waits for the agentic role.
const (
	DocStateOpen      = "open"
	DocStateAgentic   = "agentic"
	DocStatePublished = "published"
	DocStateRejected  = "rejected"
	DocStateWithdrawn = "withdrawn"
	DocStateReplaced  = "replaced"
)

// The errors of the document decisions.
var (
	// ErrDocStale is a publish of a revision whose base is no longer the
	// published text.
	ErrDocStale = errors.New("the published text changed since this revision started")
	// ErrDocState is a verdict that the state of the revision does not allow.
	ErrDocState = errors.New("the revision is not open for this verdict")
)

// DocDecision is one decision on a document revision.
type DocDecision struct {
	Verdict      string
	ReviewerID   string
	ReviewerName string
	Note         string
	CreatedAt    time.Time
}

// DocRevision is one version of a document.
type DocRevision struct {
	Number int
	Body   string
	// Base is the published revision that this one changes, or 0.
	Base int
	// Replaces is the open revision that this one takes the place of, or 0.
	Replaces   int
	Kind       string
	AuthorID   string
	AuthorName string
	Note       string
	CreatedAt  time.Time
	Decisions  []DocDecision
	State      string
	// ReplacedBy is the revision that took the place of this one, or 0.
	ReplacedBy int
}

// Waiting reports whether the revision waits for a decision.
func (r DocRevision) Waiting() bool {
	return r.State == DocStateOpen || r.State == DocStateAgentic
}

// Document is a document with all of its revisions, the oldest first.
type Document struct {
	Info      DocumentInfo
	Revisions []DocRevision
	// Published is the number of the published revision, or 0.
	Published int
	// PublishedAt is the time of its publication.
	PublishedAt time.Time
}

// Revision returns the revision with the number.
func (d Document) Revision(n int) (DocRevision, bool) {
	if n < 1 || n > len(d.Revisions) || d.Revisions[n-1].Number != n {
		return DocRevision{}, false
	}

	return d.Revisions[n-1], true
}

// Current returns the published revision.
func (d Document) Current() (DocRevision, bool) {
	return d.Revision(d.Published)
}

// Waiting returns the revisions that wait for a decision, the newest first.
// The agentic ones are only in it if agentic is true.
func (d Document) Waiting(agentic bool) []DocRevision {
	var out []DocRevision

	for _, r := range slices.Backward(d.Revisions) {
		if r.State == DocStateOpen || (agentic && r.State == DocStateAgentic) {
			out = append(out, r)
		}
	}

	return out
}

// Visible reports whether a reader sees the revision: an agentic revision
// that was never promoted is only for the agentic role.
func (r DocRevision) Visible(agentic bool) bool {
	if agentic || r.Kind != DocAgentic {
		return true
	}

	return slices.ContainsFunc(
		r.Decisions,
		func(d DocDecision) bool { return d.Verdict == DocPromote },
	)
}

// settle sets the state of each revision from its decisions, and the
// published revision of the document.
func (d *Document) settle() {
	var at time.Time

	for i := range d.Revisions {
		r := &d.Revisions[i]

		switch {
		case len(r.Decisions) > 0:
			last := r.Decisions[len(r.Decisions)-1]

			switch last.Verdict {
			case DocPublish:
				r.State = DocStatePublished

				if !last.CreatedAt.Before(at) {
					at = last.CreatedAt
					d.Published = r.Number
					d.PublishedAt = last.CreatedAt
				}
			case DocReject:
				r.State = DocStateRejected
			case DocWithdraw:
				r.State = DocStateWithdrawn
			case DocPromote:
				r.State = DocStateOpen
			}
		case r.Kind == DocAgentic:
			r.State = DocStateAgentic
		default:
			r.State = DocStateOpen
		}
	}

	for i := range d.Revisions {
		r := d.Revisions[i]
		if r.Replaces < 1 || r.Replaces > len(d.Revisions) {
			continue
		}

		old := &d.Revisions[r.Replaces-1]
		old.ReplacedBy = r.Number

		if old.Waiting() {
			old.State = DocStateReplaced
		}
	}
}

// Allowed reports whether the verdict may be given on the revision now.
// The roles of the reviewer are the caller's check.
func (d Document) Allowed(n int, verdict string) error {
	r, ok := d.Revision(n)
	if !ok {
		return ErrNotFound
	}

	switch verdict {
	case DocPublish:
		if r.State != DocStateOpen {
			return ErrDocState
		}

		if r.Base != d.Published {
			return ErrDocStale
		}
	case DocReject, DocWithdraw:
		if !r.Waiting() {
			return ErrDocState
		}
	case DocPromote:
		if r.State != DocStateAgentic {
			return ErrDocState
		}
	default:
		return ErrDocState
	}

	return nil
}

// queryer runs a query on the pool or in a transaction.
type queryer interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// Document reads a document with all of its revisions and decisions.
func (s *Store) Document(ctx context.Context, id string) (Document, error) {
	return loadDocument(ctx, s.db, id)
}

func loadDocument(ctx context.Context, q queryer, id string) (Document, error) {
	info, ok := DocumentByID(id)
	if !ok {
		return Document{}, ErrNotFound
	}

	d := Document{Info: info}

	rows, err := q.Query(ctx, `
		SELECT number, body, COALESCE(base, 0), COALESCE(replaces, 0), kind,
			COALESCE(author_id, ''), author_name, note, created_at
		FROM keyforge_learn.document_revisions WHERE document = $1 ORDER BY number`, id)
	if err != nil {
		return d, fmt.Errorf("read the document revisions: %w", err)
	}

	d.Revisions, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (DocRevision, error) {
		var r DocRevision
		err := row.Scan(&r.Number, &r.Body, &r.Base, &r.Replaces, &r.Kind,
			&r.AuthorID, &r.AuthorName, &r.Note, &r.CreatedAt)

		return r, err
	})
	if err != nil {
		return d, fmt.Errorf("read the document revisions: %w", err)
	}

	rows, err = q.Query(ctx, `
		SELECT revision, verdict, COALESCE(reviewer_id, ''), reviewer_name, note, created_at
		FROM keyforge_learn.document_decisions WHERE document = $1 ORDER BY created_at, id`, id)
	if err != nil {
		return d, fmt.Errorf("read the document decisions: %w", err)
	}

	type numbered struct {
		n int
		DocDecision
	}

	decisions, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (numbered, error) {
		var x numbered
		err := row.Scan(&x.n, &x.Verdict, &x.ReviewerID, &x.ReviewerName, &x.Note, &x.CreatedAt)

		return x, err
	})
	if err != nil {
		return d, fmt.Errorf("read the document decisions: %w", err)
	}

	for _, x := range decisions {
		if x.n >= 1 && x.n <= len(d.Revisions) {
			d.Revisions[x.n-1].Decisions = append(d.Revisions[x.n-1].Decisions, x.DocDecision)
		}
	}

	d.settle()

	return d, nil
}

// lockDocument holds the document for the rest of the transaction, so that
// two writers do not take the same revision number.
func lockDocument(ctx context.Context, tx pgx.Tx, id string) error {
	if _, err := tx.Exec(
		ctx,
		`SELECT pg_advisory_xact_lock(hashtext('document:' || $1))`,
		id,
	); err != nil {
		return fmt.Errorf("lock the document: %w", err)
	}

	return nil
}

// SeedDocument writes the seed text of a document and publishes it, while
// nobody has edited the document: into an empty document, or as a new seed
// revision when the seed text changed and every revision is a seed. It
// reports whether it wrote a revision.
func (s *Store) SeedDocument(ctx context.Context, id, body string) (bool, error) {
	if _, ok := DocumentByID(id); !ok {
		return false, ErrNotFound
	}

	seeded := false

	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if err := lockDocument(ctx, tx, id); err != nil {
			return err
		}

		d, err := loadDocument(ctx, tx, id)
		if err != nil {
			return err
		}

		for _, r := range d.Revisions {
			if r.Kind != DocSeed {
				return nil
			}
		}

		if cur, ok := d.Current(); ok && cur.Body == body {
			return nil
		}

		n := len(d.Revisions) + 1

		var base *int
		if d.Published > 0 {
			base = &d.Published
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO keyforge_learn.document_revisions (document, number, body, base, kind, note)
			VALUES ($1, $2, $3, $4, $5, 'The seed text, from keyforge-data.')`,
			id, n, body, base, DocSeed); err != nil {
			return fmt.Errorf("write the seed: %w", err)
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO keyforge_learn.document_decisions (document, revision, verdict, reviewer_name)
			VALUES ($1, $2, $3, 'import')`, id, n, DocPublish); err != nil {
			return fmt.Errorf("publish the seed: %w", err)
		}

		seeded = true

		return nil
	})

	return seeded, err
}

// DocChange is a new revision of a document.
type DocChange struct {
	Body string
	// Base is the published revision that the change starts from.
	Base int
	// Replaces is the open revision that the change takes the place of, or 0.
	Replaces int
	// Agentic makes the change an agentic revision.
	Agentic bool
	Note    string
}

// AddDocRevision writes a change of a document as a new revision and
// returns its number.
func (s *Store) AddDocRevision(
	ctx context.Context,
	id string,
	c DocChange,
	author Reviewer,
) (int, error) {
	if _, ok := DocumentByID(id); !ok {
		return 0, ErrNotFound
	}

	kind := DocSuggestion
	if c.Agentic {
		kind = DocAgentic
	}

	var n int

	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if err := lockDocument(ctx, tx, id); err != nil {
			return err
		}

		d, err := loadDocument(ctx, tx, id)
		if err != nil {
			return err
		}

		if _, ok := d.Revision(c.Base); !ok {
			return ErrNotFound
		}

		if c.Replaces != 0 {
			if r, ok := d.Revision(c.Replaces); !ok || !r.Waiting() {
				return ErrDocState
			}
		}

		n = len(d.Revisions) + 1

		var replaces *int
		if c.Replaces != 0 {
			replaces = &c.Replaces
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO keyforge_learn.document_revisions
				(document, number, body, base, replaces, kind, author_id, author_name, note)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
			id, n, c.Body, c.Base, replaces, kind, author.ID, author.Name, c.Note); err != nil {
			return fmt.Errorf("write the revision: %w", err)
		}

		return nil
	})

	return n, err
}

// DecideDoc writes a verdict on a document revision. It checks the state
// of the revision with Allowed, in the same transaction.
func (s *Store) DecideDoc(
	ctx context.Context,
	id string,
	n int,
	verdict, note string,
	rv Reviewer,
) error {
	if _, ok := DocumentByID(id); !ok {
		return ErrNotFound
	}

	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if err := lockDocument(ctx, tx, id); err != nil {
			return err
		}

		d, err := loadDocument(ctx, tx, id)
		if err != nil {
			return err
		}

		if err := d.Allowed(n, verdict); err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO keyforge_learn.document_decisions
				(document, revision, verdict, reviewer_id, reviewer_name, note)
			VALUES ($1, $2, $3, $4, $5, $6)`, id, n, verdict, rv.ID, rv.Name, note); err != nil {
			return fmt.Errorf("write the decision: %w", err)
		}

		return nil
	})
}
