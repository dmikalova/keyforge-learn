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
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrNotFound is a ruling that does not exist.
var ErrNotFound = errors.New("the ruling does not exist")

// Ruling is one ruling with its newest revision.
type Ruling struct {
	ID        string
	Kind      string
	Authority string
	Status    string
	ImportKey string
	UpdatedAt time.Time
	// Revisions is the number of revisions.
	Revisions int
	// Editors are the names of the reviewers who wrote a revision.
	Editors []string
	Latest  Revision
	Origin  Origin
	// MBRHeading and MBRSection place the ruling in the master rulebook.
	MBRHeading string
	MBRSection string
	// EntryTitle is the title of the glossary entry of a commentary, or
	// empty for the first card.
	EntryTitle string
	// First is the change of the first revision: ChangeNew for a proposal,
	// ChangeImport for a ruling from Archon Arcana.
	First string
	// Base is the revision that the newest revision changes, or 0. For an
	// imported ruling it is the newest import, the text on Archon Arcana.
	// For a proposal it is the revision before the newest.
	Base         int
	BaseQuestion string
	BaseAnswer   string
	// Approvers are the names of the judges who approved the newest
	// revision, the first first.
	Approvers []string
}

// Proposal is "new" for a ruling that Archon Arcana does not have, and
// "edit" for a change of a ruling that it has.
func (r Ruling) Proposal() string {
	if r.First == ChangeNew {
		return "new"
	}

	return "edit"
}

// Revision is one version of a ruling.
type Revision struct {
	Number   int
	Change   string
	AuthorID string
	// AuthorName is the name of the author, or "" for an import.
	AuthorName string
	Note       string
	CreatedAt  time.Time
	// DuplicateOf is the ruling that a ChangeDuplicate revision merges this
	// ruling into.
	DuplicateOf string
	Content
}

// Filter picks rulings for a list. An empty field matches every ruling.
type Filter struct {
	Kind   string
	Status string
	// Cards are dataset card IDs. A ruling matches if it has one of them.
	Cards []string
	// Text matches the title or the text of a ruling, case ignored: the
	// question, the answer, the AA pages, the rulebook heading and the key,
	// such as community-commentary:175. The whole ID of a record matches too.
	Text string
	// TextCards are the card IDs whose title has Text. A ruling with one of
	// them matches Text too.
	TextCards []string
	// Unmatched picks only the rulings without a card.
	Unmatched bool
	// NotOnAA picks only the rulebook rules that have no Archon Arcana page.
	NotOnAA bool
	// Reviews is ReviewsNoted for the rulings with a review note,
	// ReviewsChanges for the rulings with an open ask for changes,
	// ReviewsByMe for the rulings whose newest revision Me reviewed, or
	// ReviewsNotByMe for the open rulings whose newest revision Me did not.
	Reviews string
	// Me is the login user ID of the reviewer who lists the rulings.
	Me string
	// Removed adds the deleted and duplicate rulings, which a list without
	// a Status hides.
	Removed bool
}

// StatusMatches reports whether a ruling of the status passes the Status
// and Removed parts of the filter, as List applies them.
func (f Filter) StatusMatches(status string) bool {
	switch {
	case f.Status == StatusOpen:
		return status == StatusIdea || status == StatusDraft || status == StatusInReview
	case f.Status != "":
		return status == f.Status
	default:
		return f.Removed || !Removed(status)
	}
}

// The values of Filter.Reviews.
const (
	ReviewsNoted   = "noted"
	ReviewsChanges = "changes"
	ReviewsByMe    = "mine"
	ReviewsNotByMe = "notmine"
	// ReviewsNoApproval, ReviewsOneApproval and ReviewsTwoApprovals count
	// the judge approvals of the newest revision: 0, 1, or 2 and more.
	ReviewsNoApproval   = "approvals0"
	ReviewsOneApproval  = "approvals1"
	ReviewsTwoApprovals = "approvals2"
)

// approvalsOfNewest counts the judge approvals of the newest revision v.
const approvalsOfNewest = `(SELECT count(*) FROM keyforge_learn.ruling_reviews a
	WHERE a.ruling_id = r.id AND a.revision = v.number
	  AND a.role = 'judge' AND a.verdict = 'approve')`

// ImportStats counts the result of an import.
type ImportStats struct {
	Added, Changed, Same int
}

// Store keeps the rulings in Postgres.
type Store struct {
	db *pgxpool.Pool
	// cardTitle gives the title of a card ID, for the citation of a record.
	cardTitle func(id string) string
	// cache keeps the lists of the current data version.
	cache listCache
	// set keeps the rulings that are not removed, for Unremoved.
	set rulingSet
}

// Open connects to Postgres. The transaction pooler does not keep prepared
// statements, so the pool uses the simple protocol.
func Open(ctx context.Context, url string) (*Store, error) {
	return open(ctx, url, false)
}

// OpenReadOnly connects like Open, but each transaction is read-only, so a
// dry run cannot write.
func OpenReadOnly(ctx context.Context, url string) (*Store, error) {
	return open(ctx, url, true)
}

func open(ctx context.Context, url string, readOnly bool) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, errors.New("parse the database URL")
	}

	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	cfg.MaxConns = 4

	// The Supabase pooler ignores the options of the URL, so set it per
	// connection.
	if readOnly {
		cfg.AfterConnect = func(ctx context.Context, c *pgx.Conn) error {
			_, err := c.Exec(ctx, "SET default_transaction_read_only = on")
			return err
		}
	}

	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect to the database: %w", err)
	}

	return &Store{db: db}, nil
}

// Close closes the pool.
func (s *Store) Close() { s.db.Close() }

// Import writes imported rulings. A new ruling gets revision 1. A ruling
// whose content changed gets a new revision. The import changes the status
// only between published and withdrawn, so it never undoes a review.
func (s *Store) Import(ctx context.Context, ims []Imported) (ImportStats, error) {
	var st ImportStats

	for _, im := range ims {
		err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
			r, err := s.importOne(ctx, tx, im)
			switch r {
			case importAdded:
				st.Added++
			case importChanged:
				st.Changed++
			case importSame:
				st.Same++
			}

			return err
		})
		if err != nil {
			return st, fmt.Errorf("import %s: %w", im.ImportKey, err)
		}
	}

	return st, nil
}

type importResult int

const (
	importAdded importResult = iota + 1
	importChanged
	importSame
)

// relinkGone gives the import key to a ruling that has the text of a block
// and no block: a ruling whose block was gone from the page and is back, or
// a published ruling with no Archon Arcana key, such as a sheet ruling, that
// an export added. So the import
// does not add the ruling twice. It returns pgx.ErrNoRows if no such ruling
// exists.
func relinkGone(ctx context.Context, tx pgx.Tx, im Imported) (id, status string, err error) {
	page, _, _ := strings.Cut(im.ImportKey, ":")

	// A gone ruling comes first, then the oldest.
	err = tx.QueryRow(ctx,
		`SELECT r.id, r.status FROM keyforge_learn.rulings r
		 JOIN keyforge_learn.ruling_revisions v ON v.ruling_id = r.id
		 WHERE (r.import_key LIKE $1 || ':gone:%'
		        OR ((r.import_key IS NULL OR NOT `+aaLinked+`)
		            AND r.kind = $4 AND r.status = $5))
		   AND v.number = (SELECT max(number) FROM keyforge_learn.ruling_revisions
		                   WHERE ruling_id = r.id)
		   AND v.question = $2 AND v.answer = $3
		 ORDER BY r.import_key IS NULL, r.created_at LIMIT 1
		 FOR UPDATE OF r`,
		page, im.Revision.Question, im.Revision.Answer, im.Kind, StatusPublished,
	).Scan(&id, &status)
	if err != nil {
		return "", "", err
	}

	_, err = tx.Exec(ctx,
		`UPDATE keyforge_learn.rulings SET import_key = $2, updated_at = now() WHERE id = $1`,
		id, im.ImportKey)
	if err != nil {
		return "", "", fmt.Errorf("link the ruling to %s: %w", im.ImportKey, err)
	}

	return id, status, nil
}

// seededBefore reports whether a ruling started with the text of an import,
// whatever its key is now.
func seededBefore(ctx context.Context, tx pgx.Tx, im Imported) (bool, error) {
	var ok bool

	err := tx.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM keyforge_learn.ruling_revisions v
		  JOIN keyforge_learn.rulings r ON r.id = v.ruling_id
		  WHERE v.number = 1 AND r.kind = $1 AND v.question = $2 AND v.answer = $3)`,
		im.Kind, im.Revision.Question, im.Revision.Answer).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("find the seed of %s: %w", im.ImportKey, err)
	}

	return ok, nil
}

// findImported finds the ruling of an import: by its key, then a ruling
// that relinkGone gives the key. seeded is true for a sheet row or a rulebook
// rule whose ruling exists under another key. It returns pgx.ErrNoRows for
// a new ruling.
func findImported(
	ctx context.Context,
	tx pgx.Tx,
	im Imported,
) (id, status string, seeded bool, err error) {
	err = tx.QueryRow(ctx,
		`SELECT id, status FROM keyforge_learn.rulings WHERE import_key = $1 FOR UPDATE`,
		im.ImportKey,
	).Scan(&id, &status)

	if errors.Is(err, pgx.ErrNoRows) {
		id, status, err = relinkGone(ctx, tx, im)
	}

	// A sheet row or a rulebook rule seeds a ruling once. The ruling can take
	// an Archon Arcana key later, so look for the seed text, not the key.
	if errors.Is(err, pgx.ErrNoRows) && im.Seed {
		ok, serr := seededBefore(ctx, tx, im)
		if serr != nil {
			return "", "", false, serr
		}

		if ok {
			return "", "", true, nil
		}
	}

	return id, status, false, err
}

func (s *Store) importOne(ctx context.Context, tx pgx.Tx, im Imported) (importResult, error) {
	id, status, seeded, err := findImported(ctx, tx, im)
	if seeded {
		return importSame, nil
	}

	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx,
			`INSERT INTO keyforge_learn.rulings
			 (kind, authority, status, import_key, origin_title, origin_url, origin_text,
			  mbr_heading, mbr_section)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`,
			im.Kind, im.Authority, im.Status, im.ImportKey,
			im.Origin.Title, im.Origin.URL, im.Origin.Text, im.MBRHeading, im.MBRSection,
		).Scan(&id)
		if err != nil {
			return 0, fmt.Errorf("insert the ruling: %w", err)
		}

		return importAdded, addRevision(
			ctx,
			tx,
			id,
			1,
			cmp.Or(im.Change, ChangeImport),
			im.Note,
			im.Revision,
		)
	}

	if err != nil {
		return 0, fmt.Errorf("find the ruling: %w", err)
	}

	if status != im.Status && importOwned(status) && importOwned(im.Status) {
		_, err = tx.Exec(ctx,
			`UPDATE keyforge_learn.rulings SET status = $2, updated_at = now() WHERE id = $1`,
			id, im.Status)
		if err != nil {
			return 0, fmt.Errorf("update the status: %w", err)
		}
	}

	// The origin is context for the reviewers, not content: a change of it
	// adds no revision.
	_, err = tx.Exec(ctx,
		`UPDATE keyforge_learn.rulings SET origin_title = $2, origin_url = $3, origin_text = $4,
		   mbr_heading = $5, mbr_section = $6
		 WHERE id = $1 AND (origin_title, origin_url, origin_text, mbr_heading, mbr_section)
		   IS DISTINCT FROM ($2, $3, $4, $5, $6)`,
		id, im.Origin.Title, im.Origin.URL, im.Origin.Text, im.MBRHeading, im.MBRSection)
	if err != nil {
		return 0, fmt.Errorf("update the origin: %w", err)
	}

	// A seed only makes a missing ruling. The review owns the text after that.
	if im.Seed {
		return importSame, nil
	}

	latest, err := latestRevision(ctx, tx, id)
	if err != nil {
		return 0, err
	}

	if err := s.keepRecordLinks(ctx, tx, latest.AASource, &im); err != nil {
		return 0, err
	}

	if latest.Same(im.Revision) {
		return importSame, nil
	}

	// A reviewer edit wins over the source until the source changes.
	if latest.AuthorID != "" {
		imp, err := lastImported(ctx, tx, id)
		if err != nil {
			return 0, err
		}

		if imp.Same(im.Revision) {
			return importSame, nil
		}
	}

	change := ChangeMetadata
	if latest.Question != im.Revision.Question || latest.Answer != im.Revision.Answer {
		change = ChangeWording
	}

	err = addRevision(ctx, tx, id, latest.Number+1, change, im.Note, im.Revision)
	if err != nil {
		return 0, err
	}

	// Archon Arcana is the source of truth: its new text goes out without a
	// review, and it replaces a review edit that waits for approvals.
	if importOwned(im.Status) && !importOwned(status) && !Removed(status) {
		_, err = tx.Exec(ctx,
			`UPDATE keyforge_learn.rulings SET status = $2, updated_at = now() WHERE id = $1`,
			id, im.Status)
		if err != nil {
			return 0, fmt.Errorf("update the status: %w", err)
		}
	}

	return importChanged, nil
}

// importOwned reports whether the import may set a status. The review owns
// draft and in_review.
func importOwned(status string) bool {
	return status == StatusPublished || status == StatusWithdrawn
}

func addRevision(
	ctx context.Context,
	tx pgx.Tx,
	rulingID string,
	number int,
	change string,
	note string,
	c Content,
) error {
	var revID string

	err := tx.QueryRow(ctx,
		`INSERT INTO keyforge_learn.ruling_revisions
		 (ruling_id, number, question, answer, ruled_on, date_raw, aa_type, aa_source,
		  aa_pages, aa_option1, change, note)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12) RETURNING id`,
		rulingID, number, c.Question, c.Answer, c.RuledOn, c.DateRaw, c.AAType, c.AASource,
		c.AAPages, c.AAOption1, change, note,
	).Scan(&revID)
	if err != nil {
		return fmt.Errorf("insert the revision: %w", err)
	}

	if err := insertCards(ctx, tx, revID, c.Cards); err != nil {
		return err
	}

	if number > 1 {
		_, err = tx.Exec(ctx,
			`UPDATE keyforge_learn.rulings SET updated_at = now() WHERE id = $1`, rulingID)
		if err != nil {
			return fmt.Errorf("touch the ruling: %w", err)
		}
	}

	return nil
}

func insertCards(ctx context.Context, tx pgx.Tx, revID string, cards []string) error {
	for _, card := range cards {
		_, err := tx.Exec(ctx,
			`INSERT INTO keyforge_learn.revision_cards (revision_id, card_id) VALUES ($1, $2)`,
			revID, card)
		if err != nil {
			return fmt.Errorf("insert a card of the revision: %w", err)
		}
	}

	return nil
}

// replaceRevision writes new content and a new note into the revision
// number, in its place: an edit that MergesInto it.
func replaceRevision(
	ctx context.Context,
	tx pgx.Tx,
	rulingID string,
	number int,
	note string,
	c Content,
) error {
	var revID string

	err := tx.QueryRow(ctx,
		`UPDATE keyforge_learn.ruling_revisions
		 SET question = $3, answer = $4, ruled_on = $5, date_raw = $6, aa_type = $7,
		     aa_source = $8, aa_pages = $9, aa_option1 = $10, note = $11, created_at = now()
		 WHERE ruling_id = $1 AND number = $2 RETURNING id`,
		rulingID, number, c.Question, c.Answer, c.RuledOn, c.DateRaw, c.AAType, c.AASource,
		c.AAPages, c.AAOption1, note,
	).Scan(&revID)
	if err != nil {
		return fmt.Errorf("update the revision: %w", err)
	}

	_, err = tx.Exec(ctx,
		`DELETE FROM keyforge_learn.revision_cards WHERE revision_id = $1`, revID)
	if err != nil {
		return fmt.Errorf("clear the cards of the revision: %w", err)
	}

	if err := insertCards(ctx, tx, revID, c.Cards); err != nil {
		return err
	}

	_, err = tx.Exec(ctx,
		`UPDATE keyforge_learn.rulings SET updated_at = now() WHERE id = $1`, rulingID)
	if err != nil {
		return fmt.Errorf("touch the ruling: %w", err)
	}

	return nil
}

// revisionColumns are the columns that scanRevision reads, with the cards
// of the revision as an array.
const revisionColumns = `v.number, v.change, coalesce(v.author_id, ''), ` + authorName + `,
	v.note, v.created_at,
	v.question, v.answer, v.ruled_on, v.date_raw, v.aa_type, v.aa_source, v.aa_pages,
	v.aa_option1, coalesce(v.duplicate_of::text, ''),
	coalesce((SELECT array_agg(c.card_id ORDER BY c.card_id)
	          FROM keyforge_learn.revision_cards c WHERE c.revision_id = v.id), '{}')`

// authorName is the name of the author of the revision v. A revision from
// before the author_name column takes the name of a review of the author.
const authorName = `coalesce(nullif(v.author_name, ''),
	(SELECT w.reviewer_name FROM keyforge_learn.ruling_reviews w
	 WHERE w.reviewer_id = v.author_id ORDER BY w.created_at DESC LIMIT 1), '')`

// revisionFields is the number of columns in revisionColumns.
const revisionFields = 16

// scanRevision reads the revisionColumns of a row. before and after are the
// columns of the row around them.
func scanRevision(row pgx.Row, before []any, after ...any) (Revision, error) {
	var (
		v       Revision
		ruledOn *time.Time
	)

	dest := make([]any, 0, len(before)+revisionFields+len(after))
	dest = append(dest, before...)
	dest = append(dest,
		&v.Number, &v.Change, &v.AuthorID, &v.AuthorName, &v.Note, &v.CreatedAt,
		&v.Question, &v.Answer, &ruledOn, &v.DateRaw, &v.AAType, &v.AASource, &v.AAPages,
		&v.AAOption1, &v.DuplicateOf, &v.Cards)
	dest = append(dest, after...)

	if err := row.Scan(dest...); err != nil {
		return Revision{}, err
	}

	if ruledOn != nil {
		t := ruledOn.UTC()
		v.RuledOn = &t
	}

	return v, nil
}

func latestRevision(ctx context.Context, tx pgx.Tx, rulingID string) (Revision, error) {
	v, err := scanRevision(tx.QueryRow(ctx,
		`SELECT `+revisionColumns+` FROM keyforge_learn.ruling_revisions v
		 WHERE v.ruling_id = $1 ORDER BY v.number DESC LIMIT 1`, rulingID), nil)
	if err != nil {
		return Revision{}, fmt.Errorf("read the newest revision: %w", err)
	}

	return v, nil
}

// lastImported returns the newest revision that an import wrote, the one
// without an author.
func lastImported(ctx context.Context, tx pgx.Tx, rulingID string) (Revision, error) {
	v, err := scanRevision(tx.QueryRow(ctx,
		`SELECT `+revisionColumns+` FROM keyforge_learn.ruling_revisions v
		 WHERE v.ruling_id = $1 AND v.author_id IS NULL ORDER BY v.number DESC LIMIT 1`, rulingID),
		nil)
	if err != nil {
		return Revision{}, fmt.Errorf("read the newest imported revision: %w", err)
	}

	return v, nil
}

// rulingQuery reads each ruling with its newest revision.
const rulingQuery = `SELECT r.id, r.kind, r.authority, r.status, coalesce(r.import_key, ''),
	r.updated_at, r.origin_title, r.origin_url, r.origin_text, r.entry_title,
	(SELECT count(*) FROM keyforge_learn.ruling_revisions n WHERE n.ruling_id = r.id),
	ARRAY(SELECT DISTINCT ` + authorName + `
	      FROM keyforge_learn.ruling_revisions v
	      WHERE v.ruling_id = r.id AND v.author_id IS NOT NULL),
	` + revisionColumns + `
	, f.change, coalesce(b.number, 0), coalesce(b.question, ''), coalesce(b.answer, ''),
	ARRAY(SELECT w.reviewer_name FROM keyforge_learn.ruling_reviews w
	      WHERE w.ruling_id = r.id AND w.revision = v.number AND w.role = 'judge'
	        AND w.verdict = 'approve' ORDER BY w.created_at)
	FROM keyforge_learn.rulings r
	JOIN LATERAL (SELECT * FROM keyforge_learn.ruling_revisions x
	              WHERE x.ruling_id = r.id ORDER BY x.number DESC LIMIT 1) v ON true
	JOIN keyforge_learn.ruling_revisions f ON f.ruling_id = r.id AND f.number = 1
	LEFT JOIN LATERAL (SELECT number, question, answer FROM keyforge_learn.ruling_revisions y
	                   WHERE y.ruling_id = r.id AND y.number < v.number
	                     AND (f.change = 'new' OR y.author_id IS NULL)
	                   ORDER BY y.number DESC LIMIT 1) b ON true`

func scanRuling(row pgx.Row) (Ruling, error) {
	var r Ruling

	v, err := scanRevision(row,
		[]any{
			&r.ID, &r.Kind, &r.Authority, &r.Status, &r.ImportKey, &r.UpdatedAt,
			&r.Origin.Title, &r.Origin.URL, &r.Origin.Text, &r.EntryTitle, &r.Revisions,
			&r.Editors,
		},
		&r.First, &r.Base, &r.BaseQuestion, &r.BaseAnswer, &r.Approvers)
	if err != nil {
		return Ruling{}, err
	}

	r.Latest = v
	r.Latest.AAType = cmp.Or(v.AAType, KindAAType(r.Kind))
	r.Latest.AASource = cmp.Or(v.AASource, r.Origin.Source())

	return r, nil
}

// List returns the rulings that match f, in the order of their import key
// and then their creation.
func (s *Store) List(ctx context.Context, f Filter) ([]Ruling, error) {
	return cached(ctx, s, fmt.Sprintf("list %#v", f), func(ctx context.Context) ([]Ruling, error) {
		return s.list(ctx, f)
	})
}

func (s *Store) list(ctx context.Context, f Filter) ([]Ruling, error) {
	var (
		where []string
		args  []any
	)

	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}

	if f.Kind != "" {
		where = append(where, "r.kind = "+arg(f.Kind))
	}

	switch {
	case f.Status == StatusOpen:
		where = append(where, "r.status IN ('idea', 'draft', 'in_review')")
	case f.Status != "":
		where = append(where, "r.status = "+arg(f.Status))
	case !f.Removed:
		where = append(where, "r.status NOT IN ('deleted', 'duplicate')")
	}

	if len(f.Cards) > 0 {
		where = append(where, `EXISTS (SELECT 1 FROM keyforge_learn.revision_cards c
			WHERE c.revision_id = v.id AND c.card_id = ANY(`+arg(f.Cards)+`))`)
	}

	if f.Unmatched {
		where = append(where, `NOT EXISTS (SELECT 1 FROM keyforge_learn.revision_cards c
			WHERE c.revision_id = v.id)`)
	}

	if f.NotOnAA {
		where = append(where, "r.kind = "+arg(KindRule),
			"r.import_key LIKE "+arg(KeyGlossary+":%"), "NOT "+aaLinked,
			"v.answer !~ "+arg(CrossRefPattern))
	}

	switch f.Reviews {
	case ReviewsNoted:
		where = append(where, `EXISTS (SELECT 1 FROM keyforge_learn.ruling_reviews w
			WHERE w.ruling_id = r.id AND w.note <> '')`)
	case ReviewsChanges:
		where = append(where, `EXISTS (SELECT 1 FROM keyforge_learn.ruling_reviews w
			WHERE w.ruling_id = r.id AND w.revision = v.number AND w.verdict = 'changes'
			  AND w.dismissed_at IS NULL)`)
	case ReviewsByMe:
		where = append(where, `EXISTS (SELECT 1 FROM keyforge_learn.ruling_reviews w
			WHERE w.ruling_id = r.id AND w.revision = v.number AND w.verdict <> 'skip'
			  AND w.reviewer_id = `+arg(f.Me)+`)`)
	case ReviewsNoApproval:
		where = append(where, approvalsOfNewest+` = 0`)
	case ReviewsOneApproval:
		where = append(where, approvalsOfNewest+` = 1`)
	case ReviewsTwoApprovals:
		where = append(where, approvalsOfNewest+` >= 2`)
	case ReviewsNotByMe:
		where = append(where, `r.status IN ('draft', 'in_review') AND NOT EXISTS (
			SELECT 1 FROM keyforge_learn.ruling_reviews w
			WHERE w.ruling_id = r.id AND w.revision = v.number AND w.verdict <> 'skip'
			  AND w.reviewer_id = `+arg(f.Me)+`)`)
	}

	if t := strings.TrimSpace(f.Text); t != "" {
		p := arg("%" + likeEscape(t) + "%")
		match := "v.question ILIKE " + p + " OR v.answer ILIKE " + p +
			" OR v.aa_pages ILIKE " + p + " OR coalesce(r.mbr_heading, '') ILIKE " + p +
			" OR r.id::text = " + arg(t)

		// A text of marks only, such as "%", has no slug, and it matches no key.
		if slug := KeySlug(t); strings.Trim(slug, ":") != "" {
			match += " OR replace(replace(lower(coalesce(r.import_key, '')), ' ', '-'), '_', '-') LIKE " +
				arg(
					"%"+likeEscape(slug)+"%",
				)
		}

		if len(f.TextCards) > 0 {
			match += ` OR EXISTS (SELECT 1 FROM keyforge_learn.revision_cards c
				WHERE c.revision_id = v.id AND c.card_id = ANY(` + arg(f.TextCards) + `))`
		}

		where = append(where, "("+match+")")
	}

	q := rulingQuery
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}

	q += ` ORDER BY split_part(r.import_key, ':', 1),
		substring(r.import_key from ':([0-9]+)$')::int, r.created_at`

	rows, err := s.db.Query(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("list the rulings: %w", err)
	}
	defer rows.Close()

	var out []Ruling

	for rows.Next() {
		r, err := scanRuling(rows)
		if err != nil {
			return nil, fmt.Errorf("read a ruling: %w", err)
		}

		out = append(out, r)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list the rulings: %w", err)
	}

	return out, nil
}

// IDByKey returns the ID of the ruling with the import key, such as
// aa-commentary:85.
func (s *Store) IDByKey(ctx context.Context, key string) (string, error) {
	var id string

	err := s.db.QueryRow(ctx,
		`SELECT id FROM keyforge_learn.rulings WHERE import_key = $1`, key).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}

	if err != nil {
		return "", fmt.Errorf("find the ruling: %w", err)
	}

	return id, nil
}

// ImportKeys returns the import keys of all rulings, also of the deleted
// ones.
func (s *Store) ImportKeys(ctx context.Context) (map[string]bool, error) {
	rows, err := s.db.Query(ctx,
		`SELECT import_key FROM keyforge_learn.rulings WHERE import_key IS NOT NULL`)
	if err != nil {
		return nil, fmt.Errorf("read the import keys: %w", err)
	}

	keys, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("read the import keys: %w", err)
	}

	have := make(map[string]bool, len(keys))
	for _, k := range keys {
		have[k] = true
	}

	return have, nil
}

// LinkBlock gives a ruling the record key of an Archon Arcana block that
// holds it, such as a block that an export added. key is the Archon Arcana
// key of the block, such as aa-faq:12. The ruling keeps its revisions. A ruling that has a key of an Archon Arcana page already is
// not changed, unless its block is gone: it returns ErrNotFound.
func (s *Store) LinkBlock(ctx context.Context, id, key string) error {
	if !IsUUID(id) {
		return ErrNotFound
	}

	key = FromAAKey(key)

	ruling, err := s.db.Exec(ctx,
		`UPDATE keyforge_learn.rulings r SET import_key = $2, updated_at = now()
		 WHERE id = $1 AND (import_key IS NULL OR NOT `+aaLinked+`
		   OR import_key LIKE '%:gone:%')`, id, key)
	if err != nil {
		return fmt.Errorf("link the ruling to %s: %w", key, err)
	}

	if ruling.RowsAffected() == 0 {
		return ErrNotFound
	}

	return nil
}

// Get returns a ruling and every revision of it, the newest first.
func (s *Store) Get(ctx context.Context, id string) (Ruling, []Revision, error) {
	if !IsUUID(id) {
		return Ruling{}, nil, ErrNotFound
	}

	r, err := scanRuling(s.db.QueryRow(ctx, rulingQuery+" WHERE r.id = $1", id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Ruling{}, nil, ErrNotFound
	}

	if err != nil {
		return Ruling{}, nil, fmt.Errorf("read the ruling: %w", err)
	}

	rows, err := s.db.Query(ctx,
		`SELECT `+revisionColumns+` FROM keyforge_learn.ruling_revisions v
		 WHERE v.ruling_id = $1 ORDER BY v.number DESC`, id)
	if err != nil {
		return Ruling{}, nil, fmt.Errorf("list the revisions: %w", err)
	}
	defer rows.Close()

	var revs []Revision

	for rows.Next() {
		v, err := scanRevision(rows, nil)
		if err != nil {
			return Ruling{}, nil, fmt.Errorf("read a revision: %w", err)
		}

		revs = append(revs, v)
	}

	return r, revs, rows.Err()
}

// Counts returns the number of rulings by kind and status.
func (s *Store) Counts(ctx context.Context) (map[string]map[string]int, error) {
	rows, err := s.db.Query(ctx,
		`SELECT kind, status, count(*) FROM keyforge_learn.rulings GROUP BY kind, status`)
	if err != nil {
		return nil, fmt.Errorf("count the rulings: %w", err)
	}
	defer rows.Close()

	out := map[string]map[string]int{}

	for rows.Next() {
		var (
			kind, status string
			n            int
		)

		if err := rows.Scan(&kind, &status, &n); err != nil {
			return nil, fmt.Errorf("read a count: %w", err)
		}

		if out[kind] == nil {
			out[kind] = map[string]int{}
		}

		out[kind][status] = n
	}

	return out, rows.Err()
}

func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// IsUUID reports whether s has the form of a UUID, so a bad URL does not
// reach Postgres as a type error.
func IsUUID(s string) bool {
	if len(s) != 36 {
		return false
	}

	for i, c := range s {
		switch {
		case i == 8 || i == 13 || i == 18 || i == 23:
			if c != '-' {
				return false
			}
		case !slices.Contains([]rune("0123456789abcdefABCDEF"), c):
			return false
		}
	}

	return true
}

// ErrNoPage is an Archon Arcana page that no import saved.
var ErrNoPage = errors.New("no import saved the page")

// SavePage keeps the source of an Archon Arcana page for the export.
func (s *Store) SavePage(ctx context.Context, page, source string) error {
	_, err := s.db.Exec(ctx,
		`INSERT INTO keyforge_learn.aa_pages (page, source, record_key)
		 VALUES ($1, $2, nullif($3, ''))
		 ON CONFLICT (page) DO UPDATE SET source = $2, record_key = nullif($3, ''),
		   imported_at = now()`,
		page, source, PageRecordKey(page))
	if err != nil {
		return fmt.Errorf("save the page %s: %w", page, err)
	}

	return nil
}

// SyncPage saves the new source of an Archon Arcana page before an import of
// it. It aligns the blocks of the new source with the saved one and moves
// the import key of each ruling to the new place of its block, so that a
// block added or removed on Archon Arcana does not give a ruling the text of
// another. A ruling whose block is gone keeps a key that no block has.
func (s *Store) SyncPage(ctx context.Context, page, source string) error {
	old, _, err := s.Page(ctx, page)
	if errors.Is(err, ErrNoPage) {
		return s.SavePage(ctx, page, source)
	}

	if err != nil {
		return err
	}

	align := AlignBlocks(ParseRuleData(old), ParseRuleData(source))
	p, _ := PageByKey(page)
	prefix := p.Record

	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx,
			`UPDATE keyforge_learn.rulings SET import_key = 'move:' || import_key
			 WHERE import_key ~ ('^' || $1 || ':[0-9]+$')`, prefix)
		if err != nil {
			return fmt.Errorf("mark the keys of %s: %w", page, err)
		}

		for i, j := range align {
			if j < 0 {
				continue
			}

			_, err := tx.Exec(ctx,
				`UPDATE keyforge_learn.rulings SET import_key = $1 WHERE import_key = $2`,
				prefix+":"+itoa(i), "move:"+prefix+":"+itoa(j))
			if err != nil {
				return fmt.Errorf("move the key of %s:%d: %w", page, j, err)
			}
		}

		_, err = tx.Exec(ctx,
			`UPDATE keyforge_learn.rulings SET import_key = $1 || ':gone:' || id
			 WHERE import_key LIKE 'move:' || $1 || ':%'`, prefix)
		if err != nil {
			return fmt.Errorf("mark the gone keys of %s: %w", page, err)
		}

		_, err = tx.Exec(ctx,
			`UPDATE keyforge_learn.aa_pages SET source = $2, imported_at = now() WHERE page = $1`,
			page, source)
		if err != nil {
			return fmt.Errorf("save the page %s: %w", page, err)
		}

		return nil
	})
}

// Pages returns the saved sources of the pages whose key starts with
// prefix, such as the glossary pages, by key.
func (s *Store) Pages(ctx context.Context, prefix string) (map[string]string, error) {
	rows, err := s.db.Query(ctx,
		`SELECT page, source FROM keyforge_learn.aa_pages WHERE page LIKE $1`,
		likeEscape(prefix)+"%")
	if err != nil {
		return nil, fmt.Errorf("read the pages %s: %w", prefix, err)
	}
	defer rows.Close()

	out := map[string]string{}

	for rows.Next() {
		var page, source string
		if err := rows.Scan(&page, &source); err != nil {
			return nil, fmt.Errorf("read the pages %s: %w", prefix, err)
		}

		out[page] = source
	}

	return out, rows.Err()
}

// Page returns the saved source of an Archon Arcana page and its import time.
func (s *Store) Page(ctx context.Context, page string) (string, time.Time, error) {
	var (
		source string
		at     time.Time
	)

	err := s.db.QueryRow(ctx,
		`SELECT source, imported_at FROM keyforge_learn.aa_pages WHERE page = $1`, page,
	).Scan(&source, &at)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", time.Time{}, ErrNoPage
	}

	if err != nil {
		return "", time.Time{}, fmt.Errorf("read the page %s: %w", page, err)
	}

	return source, at, nil
}

// ExportVersion changes when an export can change: a ruling leaves the
// review, an import or a link saves a page, or a document is published.
func (s *Store) ExportVersion(ctx context.Context) (string, error) {
	var v string

	err := s.db.QueryRow(ctx,
		`SELECT concat_ws('|',
		   (SELECT max(updated_at)::text FROM keyforge_learn.rulings
		    WHERE status NOT IN ('idea', 'draft', 'in_review')),
		   (SELECT max(imported_at)::text FROM keyforge_learn.aa_pages),
		   (SELECT max(created_at)::text FROM keyforge_learn.document_decisions
		    WHERE verdict = 'publish'))`).Scan(&v)
	if err != nil {
		return "", fmt.Errorf("read the export version: %w", err)
	}

	return v, nil
}
