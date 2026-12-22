package rulings

import (
	"context"
	"errors"
	"fmt"
)

// ErrTouched is an overwrite of a ruling that a person edited or reviewed,
// without Edited.
var ErrTouched = errors.New("a person edited or reviewed the ruling")

// Overwrite is new text for a ruling from a bulk edit, such as the sheet
// drafts that get the words of their Bad Penny Press issue.
type Overwrite struct {
	// Ruling is the ruling ID.
	Ruling string `json:"ruling"`
	// Key is the import key, for the report only.
	Key string `json:"key,omitempty"`
	// Base is the newest revision when the overwrite was made.
	Base     int    `json:"base"`
	Question string `json:"question"`
	Answer   string `json:"answer"`
	// Source, if not nil, is the new RulesSource wikitext.
	Source *string `json:"source,omitempty"`
	Note   string  `json:"note"`
	// Edited allows a ruling that a person edited or reviewed. Without it,
	// the overwrite is only for a draft that no person touched.
	Edited bool `json:"edited,omitempty"`
	// Replace lets the overwrite take the place of the reviewer's own
	// unreviewed edit. Without it, the overwrite is a new revision.
	Replace bool `json:"replace,omitempty"`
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

// Overwrite saves the text as an edit of the reviewer, as Revise does: a
// new draft revision that needs its review, or the reviewer's own
// unreviewed edit replaced. Without Edited it refuses a ruling that a
// person edited or reviewed (ErrTouched). A newer revision than the base is
// ErrStale. It reports false when the ruling has the text already.
func (s *Store) Overwrite(ctx context.Context, o Overwrite, rv Reviewer) (bool, error) {
	if !IsUUID(o.Ruling) {
		return false, ErrNotFound
	}

	if !o.Edited {
		if err := s.untouched(ctx, o.Ruling); err != nil {
			return false, err
		}
	}

	err := s.Revise(ctx, o.Ruling, o.Base, rv, Wording{
		Question: o.Question, Answer: o.Answer, Note: o.Note, Source: o.Source,
		NewRevision: !o.Replace,
	})
	if errors.Is(err, ErrNoChange) {
		return false, nil
	}

	return err == nil, err
}

// untouched returns ErrTouched for a ruling that is not a draft, or has a
// revision by a person or a review.
func (s *Store) untouched(ctx context.Context, id string) error {
	var draft, touched bool

	err := s.db.QueryRow(ctx,
		`SELECT r.status IN ('draft', 'idea'),
		        EXISTS (SELECT 1 FROM keyforge_learn.ruling_revisions
		                WHERE ruling_id = r.id AND author_id IS NOT NULL)
		     OR EXISTS (SELECT 1 FROM keyforge_learn.ruling_reviews WHERE ruling_id = r.id)
		 FROM keyforge_learn.rulings r WHERE r.id = $1`,
		id).Scan(&draft, &touched)
	if err != nil {
		return fmt.Errorf("find the edits and reviews: %w", err)
	}

	if !draft || touched {
		return ErrTouched
	}

	return nil
}
