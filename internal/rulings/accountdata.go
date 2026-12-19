package rulings

import (
	"context"
	"crypto/rand"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// DeletedName is the name that the rulings show for a person who deleted
// their account.
const DeletedName = "Deleted account"

// UserData is the rulings data of one person: what the login service puts
// in the account export (login ADR 0004).
type UserData struct {
	Revisions     []UserRevision `json:"revisions"`
	Reviews       []UserReview   `json:"reviews"`
	DiscordFollow bool           `json:"discord_follow"`
	// Servers are the Discord servers where the person changed the
	// assessments switch last.
	Servers []string `json:"servers"`
	// DocRevisions are the document revisions that the person wrote, and
	// DocDecisions the decisions that the person gave on them.
	DocRevisions []UserDocRevision `json:"document_revisions"`
	DocDecisions []UserDocDecision `json:"document_decisions"`
}

// UserDocRevision is a document revision that the person wrote.
type UserDocRevision struct {
	Document string    `json:"document"`
	Revision int       `json:"revision"`
	Body     string    `json:"body"`
	Note     string    `json:"note"`
	Created  time.Time `json:"created_at"`
}

// UserDocDecision is a decision that the person gave on a document revision.
type UserDocDecision struct {
	Document string    `json:"document"`
	Revision int       `json:"revision"`
	Verdict  string    `json:"verdict"`
	Note     string    `json:"note"`
	Created  time.Time `json:"created_at"`
}

// UserRevision is a ruling revision that the person wrote.
type UserRevision struct {
	RulingID string    `json:"ruling_id"`
	Revision int       `json:"revision"`
	Question string    `json:"question"`
	Answer   string    `json:"answer"`
	Note     string    `json:"note"`
	Created  time.Time `json:"created_at"`
}

// UserReview is a verdict that the person gave or dismissed.
type UserReview struct {
	RulingID  string    `json:"ruling_id"`
	Revision  int       `json:"revision"`
	Role      string    `json:"role"`
	Verdict   string    `json:"verdict"`
	Note      string    `json:"note"`
	DiscordID string    `json:"discord_id,omitempty"`
	Dismissed bool      `json:"dismissed_by_you,omitempty"`
	Created   time.Time `json:"created_at"`
}

// ExportUser returns the rulings data of the login user.
func (s *Store) ExportUser(ctx context.Context, userID string) (UserData, error) {
	d := UserData{
		Revisions: []UserRevision{}, Reviews: []UserReview{}, Servers: []string{},
		DocRevisions: []UserDocRevision{}, DocDecisions: []UserDocDecision{},
	}

	rows, err := s.db.Query(ctx, `
		SELECT ruling_id::text, number, question, answer, note, created_at
		FROM keyforge_learn.ruling_revisions WHERE author_id = $1
		ORDER BY created_at, number`, userID)
	if err != nil {
		return UserData{}, fmt.Errorf("export the revisions: %w", err)
	}

	d.Revisions, err = pgx.CollectRows(rows, pgx.RowToStructByPos[UserRevision])
	if err != nil {
		return UserData{}, fmt.Errorf("read the revisions: %w", err)
	}

	rows, err = s.db.Query(ctx, `
		SELECT ruling_id::text, revision, role, verdict, note,
			CASE WHEN reviewer_id = $1 THEN coalesce(discord_id, '') ELSE '' END,
			reviewer_id <> $1, created_at
		FROM keyforge_learn.ruling_reviews WHERE reviewer_id = $1 OR dismissed_by = $1
		ORDER BY created_at`, userID)
	if err != nil {
		return UserData{}, fmt.Errorf("export the reviews: %w", err)
	}

	d.Reviews, err = pgx.CollectRows(rows, pgx.RowToStructByPos[UserReview])
	if err != nil {
		return UserData{}, fmt.Errorf("read the reviews: %w", err)
	}

	rows, err = s.db.Query(ctx, `
		SELECT name FROM keyforge_learn.discord_servers WHERE changed_by = $1 ORDER BY name`,
		userID)
	if err != nil {
		return UserData{}, fmt.Errorf("export the servers: %w", err)
	}

	d.Servers, err = pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return UserData{}, fmt.Errorf("read the servers: %w", err)
	}

	if d.DiscordFollow, err = s.DiscordFollow(ctx, userID); err != nil {
		return UserData{}, err
	}

	rows, err = s.db.Query(ctx, `
		SELECT document, number, body, note, created_at
		FROM keyforge_learn.document_revisions WHERE author_id = $1
		ORDER BY created_at, number`, userID)
	if err != nil {
		return UserData{}, fmt.Errorf("export the document revisions: %w", err)
	}

	d.DocRevisions, err = pgx.CollectRows(rows, pgx.RowToStructByPos[UserDocRevision])
	if err != nil {
		return UserData{}, fmt.Errorf("read the document revisions: %w", err)
	}

	rows, err = s.db.Query(ctx, `
		SELECT document, revision, verdict, note, created_at
		FROM keyforge_learn.document_decisions WHERE reviewer_id = $1
		ORDER BY created_at`, userID)
	if err != nil {
		return UserData{}, fmt.Errorf("export the document decisions: %w", err)
	}

	d.DocDecisions, err = pgx.CollectRows(rows, pgx.RowToStructByPos[UserDocDecision])
	if err != nil {
		return UserData{}, fmt.Errorf("read the document decisions: %w", err)
	}

	return d, nil
}

// DeleteUser removes the login user from the rulings data. The revisions
// and the verdicts stay, because the rulings and their approvals depend on
// them: they lose the user ID, the name and the Discord ID. The verdicts of
// the person get one new random ID, so the approvals still count distinct
// people.
func (s *Store) DeleteUser(ctx context.Context, userID string) error {
	gone := "deleted-" + rand.Text()

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("start the delete: %w", err)
	}

	defer func() { _ = tx.Rollback(ctx) }()

	steps := []struct {
		query string
		args  []any
	}{
		{
			`UPDATE keyforge_learn.ruling_revisions SET author_id = $2, author_name = $3
				WHERE author_id = $1`,
			[]any{userID, gone, DeletedName},
		},
		{
			`UPDATE keyforge_learn.ruling_reviews
				SET reviewer_id = $2, reviewer_name = $3, discord_id = NULL
				WHERE reviewer_id = $1`,
			[]any{userID, gone, DeletedName},
		},
		{
			`UPDATE keyforge_learn.ruling_reviews SET dismissed_by = $2, dismissed_name = $3
				WHERE dismissed_by = $1`,
			[]any{userID, gone, DeletedName},
		},
		{
			`UPDATE keyforge_learn.discord_servers SET changed_by = $2 WHERE changed_by = $1`,
			[]any{userID, gone},
		},
		{`DELETE FROM keyforge_learn.discord_follows WHERE user_id = $1`, []any{userID}},
		{
			`UPDATE keyforge_learn.document_revisions SET author_id = $2, author_name = $3
				WHERE author_id = $1`,
			[]any{userID, gone, DeletedName},
		},
		{
			`UPDATE keyforge_learn.document_decisions SET reviewer_id = $2, reviewer_name = $3
				WHERE reviewer_id = $1`,
			[]any{userID, gone, DeletedName},
		},
	}

	for _, st := range steps {
		if _, err := tx.Exec(ctx, st.query, st.args...); err != nil {
			return fmt.Errorf("delete the user data: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit the delete: %w", err)
	}

	return nil
}
