package rulings

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// The statuses of an agentic proposal.
const (
	AgenticOpen      = "open"
	AgenticPromoted  = "promoted"
	AgenticDiscarded = "discarded"
)

// AgenticInput is one proposal in the JSON file of cmd/agentic-import.
type AgenticInput struct {
	// Change is ChangeNew, ChangeWording or ChangeFlag.
	Change string `json:"change"`
	// Ruling names the ruling of a wording or a flag: its ID, its import
	// key (such as "mrb-faq:12"), or "mbr:" and its rulebook heading.
	Ruling string `json:"ruling,omitempty"`
	// Base is the revision that the agent read. 0 means the newest.
	Base     int      `json:"base,omitempty"`
	Kind     string   `json:"kind,omitempty"`
	Question string   `json:"question,omitempty"`
	Answer   string   `json:"answer,omitempty"`
	Note     string   `json:"note"`
	Cards    []string `json:"cards,omitempty"`
}

// AgenticFile is the JSON file of cmd/agentic-import: one review.
type AgenticFile struct {
	// Batch names the review, such as "rulebook v18.5".
	Batch     string         `json:"batch"`
	Proposals []AgenticInput `json:"proposals"`
}

// Agentic is a stored agentic proposal.
type Agentic struct {
	ID, Batch, Change string
	RulingID          string
	Base              int
	Kind              string
	Question, Answer  string
	Note              string
	Cards             []string
	Status            string
	ResultID          string
	DeciderName       string
	CreatedAt         time.Time
	DecidedAt         *time.Time
	RulingKind        string
	RulingQuestion    string
	RulingAnswer      string
	RulingLatest      int
	RulingStatus      string
	RulingMBRHeading  string
}

// Stale reports whether the ruling has a newer revision than the one the
// agent read.
func (a Agentic) Stale() bool {
	return a.Change != ChangeNew && a.RulingLatest != a.Base
}

// ErrAgenticDecided is a promotion or a discard of a proposal that is not
// open.
var ErrAgenticDecided = errors.New("the proposal is not open")

// Check returns the problems of a proposal file, one line each, before the
// rulings are looked up.
func (f AgenticFile) Check() []string {
	var out []string

	if strings.TrimSpace(f.Batch) == "" {
		out = append(out, "the file has no batch")
	}

	for i, p := range f.Proposals {
		if err := p.check(); err != nil {
			out = append(out, fmt.Sprintf("proposal %d: %v", i+1, err))
		}
	}

	return out
}

func (p AgenticInput) check() error {
	switch p.Change {
	case ChangeNew:
		if _, ok := kindAuthority(p.Kind); !ok {
			return fmt.Errorf("unknown kind %q", p.Kind)
		}

		if p.Ruling != "" {
			return errors.New("a new ruling names no ruling")
		}

		if p.Question == "" && p.Answer == "" {
			return errors.New("a new ruling needs a question or an answer")
		}
	case ChangeWording:
		if p.Ruling == "" {
			return errors.New("a wording names its ruling")
		}

		if p.Question == "" && p.Answer == "" {
			return errors.New("a wording needs a question or an answer")
		}
	case ChangeFlag:
		if p.Ruling == "" {
			return errors.New("a flag names its ruling")
		}
	default:
		return fmt.Errorf("unknown change %q", p.Change)
	}

	if strings.TrimSpace(p.Note) == "" {
		return errors.New("the note is empty: give the reason for the reviewers")
	}

	return nil
}

// Resolve returns the ID of the ruling that ref names: an ID, an import
// key, or "mbr:" and a rulebook heading.
func (s *Store) Resolve(ctx context.Context, ref string) (string, error) {
	if IsUUID(ref) {
		return ref, nil
	}

	if h, ok := strings.CutPrefix(ref, "mbr:"); ok {
		var ids []string

		rows, err := s.db.Query(ctx,
			`SELECT id FROM keyforge_learn.rulings
			 WHERE lower(mbr_heading) = lower($1) AND status NOT IN ('deleted', 'duplicate')`, h)
		if err != nil {
			return "", fmt.Errorf("find the ruling: %w", err)
		}

		ids, err = pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return "", fmt.Errorf("find the ruling: %w", err)
		}

		if len(ids) != 1 {
			return "", fmt.Errorf("%w: %d rulings have the heading %q", ErrNotFound, len(ids), h)
		}

		return ids[0], nil
	}

	return s.IDByKey(ctx, ref)
}

// AddAgentic saves the proposals of a file as open agentic proposals. It
// saves none if one has a problem. A wording or a flag without a base gets
// the newest revision of its ruling.
func (s *Store) AddAgentic(ctx context.Context, f AgenticFile) (int, error) {
	if probs := f.Check(); len(probs) > 0 {
		return 0, fmt.Errorf("%w: %s", ErrNotValid, strings.Join(probs, "; "))
	}

	type row struct {
		in   AgenticInput
		id   string
		base int
	}

	rows := make([]row, 0, len(f.Proposals))

	for i, p := range f.Proposals {
		r := row{in: p, base: p.Base}

		if p.Ruling != "" {
			id, err := s.Resolve(ctx, p.Ruling)
			if err != nil {
				return 0, fmt.Errorf("proposal %d (%s): %w", i+1, p.Ruling, err)
			}

			r.id = id

			if r.base == 0 {
				ru, _, err := s.Get(ctx, id)
				if err != nil {
					return 0, fmt.Errorf("proposal %d (%s): %w", i+1, p.Ruling, err)
				}

				r.base = ru.Latest.Number
			}
		}

		rows = append(rows, r)
	}

	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		for _, r := range rows {
			var rulingID *string
			var base *int

			if r.id != "" {
				rulingID, base = &r.id, &r.base
			}

			_, err := tx.Exec(ctx,
				`INSERT INTO keyforge_learn.agentic_proposals
				 (batch, change, ruling_id, base, kind, question, answer, note, cards)
				 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
				f.Batch, r.in.Change, rulingID, base, r.in.Kind,
				r.in.Question, r.in.Answer, r.in.Note, cardsOrEmpty(r.in.Cards))
			if err != nil {
				return fmt.Errorf("save the proposal: %w", err)
			}
		}

		return nil
	})
	if err != nil {
		return 0, err
	}

	return len(rows), nil
}

func cardsOrEmpty(c []string) []string {
	if c == nil {
		return []string{}
	}

	return slices.Sorted(slices.Values(c))
}

const agenticSelect = `SELECT p.id, p.batch, p.change, coalesce(p.ruling_id::text, ''),
	coalesce(p.base, 0), p.kind, p.question, p.answer, p.note, p.cards, p.status,
	coalesce(p.result_id::text, ''), p.decider_name, p.created_at, p.decided_at,
	coalesce(r.kind, ''), coalesce(v.question, ''), coalesce(v.answer, ''),
	coalesce(v.number, 0), coalesce(r.status, ''), coalesce(r.mbr_heading, '')
	FROM keyforge_learn.agentic_proposals p
	LEFT JOIN keyforge_learn.rulings r ON r.id = p.ruling_id
	LEFT JOIN LATERAL (
		SELECT question, answer, number FROM keyforge_learn.ruling_revisions
		WHERE ruling_id = r.id ORDER BY number DESC LIMIT 1
	) v ON true`

func scanAgentic(row pgx.CollectableRow) (Agentic, error) {
	var a Agentic

	err := row.Scan(&a.ID, &a.Batch, &a.Change, &a.RulingID, &a.Base, &a.Kind,
		&a.Question, &a.Answer, &a.Note, &a.Cards, &a.Status, &a.ResultID,
		&a.DeciderName, &a.CreatedAt, &a.DecidedAt, &a.RulingKind,
		&a.RulingQuestion, &a.RulingAnswer, &a.RulingLatest, &a.RulingStatus,
		&a.RulingMBRHeading)

	return a, err
}

// OpenAgentic returns the open agentic proposals, by batch and then in the
// order of the file.
func (s *Store) OpenAgentic(ctx context.Context) ([]Agentic, error) {
	rows, err := s.db.Query(ctx, agenticSelect+
		` WHERE p.status = 'open' ORDER BY p.batch, p.created_at, p.id`)
	if err != nil {
		return nil, fmt.Errorf("read the agentic proposals: %w", err)
	}

	out, err := pgx.CollectRows(rows, scanAgentic)
	if err != nil {
		return nil, fmt.Errorf("read the agentic proposals: %w", err)
	}

	return out, nil
}

// AgenticByID returns one agentic proposal.
func (s *Store) AgenticByID(ctx context.Context, id string) (Agentic, error) {
	if !IsUUID(id) {
		return Agentic{}, ErrNotFound
	}

	rows, err := s.db.Query(ctx, agenticSelect+` WHERE p.id = $1`, id)
	if err != nil {
		return Agentic{}, fmt.Errorf("read the agentic proposal: %w", err)
	}

	a, err := pgx.CollectExactlyOneRow(rows, scanAgentic)
	if errors.Is(err, pgx.ErrNoRows) {
		return Agentic{}, ErrNotFound
	}

	if err != nil {
		return Agentic{}, fmt.Errorf("read the agentic proposal: %w", err)
	}

	return a, nil
}

// decideAgentic moves an open proposal to a status. Only one decision
// wins: a second one gets ErrAgenticDecided.
func (s *Store) decideAgentic(ctx context.Context, id, status, name string) error {
	tag, err := s.db.Exec(ctx,
		`UPDATE keyforge_learn.agentic_proposals
		 SET status = $2, decider_name = $3, decided_at = now()
		 WHERE id = $1 AND status = 'open'`, id, status, name)
	if err != nil {
		return fmt.Errorf("decide the proposal: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrAgenticDecided
	}

	return nil
}

// DiscardAgentic discards an open proposal.
func (s *Store) DiscardAgentic(ctx context.Context, id string, rv Reviewer) error {
	if !IsUUID(id) {
		return ErrNotFound
	}

	return s.decideAgentic(ctx, id, AgenticDiscarded, rv.Name)
}

// PromoteAgentic sends an open proposal to the reviewers as a normal
// proposal of rv: a new ruling, an edit or a flag. It returns the ruling
// ID. A ruling with a newer revision than the proposal's base is ErrStale.
func (s *Store) PromoteAgentic(ctx context.Context, id string, rv Reviewer) (string, error) {
	// A promotion needs a judge (docs/agentic-reviews.md).
	if !rv.Judge {
		return "", ErrNotValid
	}

	a, err := s.AgenticByID(ctx, id)
	if err != nil {
		return "", err
	}

	// Claim the proposal first, so that two promotions make one ruling.
	if err := s.decideAgentic(ctx, id, AgenticPromoted, rv.Name); err != nil {
		return "", err
	}

	note := "Agentic proposal (" + a.Batch + "): " + a.Note
	result := a.RulingID

	switch a.Change {
	case ChangeNew:
		result, err = s.Create(ctx, Proposed{
			Kind: a.Kind, Question: a.Question, Answer: a.Answer, Note: note, Cards: a.Cards,
		}, rv)
	case ChangeWording:
		w := Wording{Question: a.Question, Answer: a.Answer, Note: note}
		if w.Question == "" {
			w.Question = a.RulingQuestion
		}

		if w.Answer == "" {
			w.Answer = a.RulingAnswer
		}

		err = s.Revise(ctx, a.RulingID, a.Base, rv, w)
	case ChangeFlag:
		err = s.Flag(ctx, a.RulingID, a.Base, rv, note)
	}

	if err != nil {
		if _, rerr := s.db.Exec(ctx,
			`UPDATE keyforge_learn.agentic_proposals
			 SET status = 'open', decider_name = '', decided_at = NULL WHERE id = $1`, id,
		); rerr != nil {
			return "", errors.Join(err, fmt.Errorf("reopen the proposal: %w", rerr))
		}

		return "", err
	}

	_, err = s.db.Exec(ctx,
		`UPDATE keyforge_learn.agentic_proposals SET result_id = $2 WHERE id = $1`, id, result)
	if err != nil {
		return "", fmt.Errorf("save the result: %w", err)
	}

	return result, nil
}
