package rulings

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// ErrTouched is an overwrite of a ruling that a person edited or reviewed.
var ErrTouched = errors.New("a person edited or reviewed the ruling")

// Overwrite is new text for a draft that no person edited or reviewed, such
// as a sheet draft that gets the words of its source.
type Overwrite struct {
	// Ruling is the ruling ID.
	Ruling string `json:"ruling"`
	// Key is the import key, for the report only.
	Key string `json:"key,omitempty"`
	// Base is the newest revision when the overwrite was made.
	Base     int    `json:"base"`
	Question string `json:"question"`
	Answer   string `json:"answer"`
	// Source is the new RulesSource wikitext.
	Source string `json:"source"`
	Note   string `json:"note"`
}

// Check returns the problems of the overwrite.
func (o Overwrite) Check() []string {
	var probs []string

	if !IsUUID(o.Ruling) {
		probs = append(probs, "the ruling is not an ID")
	}

	if o.Base < 1 {
		probs = append(probs, "the base revision is missing")
	}

	if o.Answer == "" {
		probs = append(probs, "the answer is empty")
	}

	if o.Note == "" {
		probs = append(probs, "the note is empty")
	}

	return probs
}

// Overwrite writes new text into a draft as a revision without an author,
// as an import does. It refuses a ruling that a person edited or reviewed
// (ErrTouched) or that changed after the base revision (ErrStale). It
// reports false when the draft has the text already.
func (s *Store) Overwrite(ctx context.Context, o Overwrite) (bool, error) {
	if !IsUUID(o.Ruling) {
		return false, ErrNotFound
	}

	var wrote bool

	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		status, err := lockStatus(ctx, tx, o.Ruling)
		if err != nil {
			return err
		}

		if status != StatusDraft && status != StatusIdea {
			return ErrTouched
		}

		if err := untouched(ctx, tx, o.Ruling); err != nil {
			return err
		}

		latest, err := latestRevision(ctx, tx, o.Ruling)
		if err != nil {
			return err
		}

		if latest.Number != o.Base {
			return ErrStale
		}

		c := latest.Content
		c.Question, c.Answer, c.AASource = o.Question, o.Answer, o.Source

		if c.Same(latest.Content) {
			return nil
		}

		wrote = true

		return addRevision(ctx, tx, o.Ruling, latest.Number+1, ChangeWording, o.Note, c)
	})

	return wrote, err
}

// untouched returns ErrTouched for a ruling with a revision by a person or
// a review.
func untouched(ctx context.Context, tx pgx.Tx, id string) error {
	var touched bool

	err := tx.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM keyforge_learn.ruling_revisions
		                WHERE ruling_id = $1 AND author_id IS NOT NULL)
		     OR EXISTS (SELECT 1 FROM keyforge_learn.ruling_reviews WHERE ruling_id = $1)`,
		id).Scan(&touched)
	if err != nil {
		return fmt.Errorf("find the edits and reviews: %w", err)
	}

	if touched {
		return ErrTouched
	}

	return nil
}
