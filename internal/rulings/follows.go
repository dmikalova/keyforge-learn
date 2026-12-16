package rulings

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// DiscordFollow reports whether the reviewer asked the bot to add them to
// each assessments post.
func (s *Store) DiscordFollow(ctx context.Context, userID string) (bool, error) {
	var on bool

	err := s.db.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM keyforge_learn.discord_follows WHERE user_id = $1)`,
		userID).Scan(&on)
	if err != nil {
		return false, fmt.Errorf("read the Discord follow: %w", err)
	}

	return on, nil
}

// SetDiscordFollow turns the adds of the reviewer to the assessments posts
// on or off.
func (s *Store) SetDiscordFollow(ctx context.Context, userID string, on bool) error {
	query := `DELETE FROM keyforge_learn.discord_follows WHERE user_id = $1`
	if on {
		query = `INSERT INTO keyforge_learn.discord_follows (user_id) VALUES ($1)
			ON CONFLICT (user_id) DO NOTHING`
	}

	if _, err := s.db.Exec(ctx, query, userID); err != nil {
		return fmt.Errorf("save the Discord follow: %w", err)
	}

	return nil
}

// DiscordFollowers returns the login user IDs of the reviewers who turned
// the adds on.
func (s *Store) DiscordFollowers(ctx context.Context) ([]string, error) {
	rows, err := s.db.Query(
		ctx,
		`SELECT user_id FROM keyforge_learn.discord_follows ORDER BY user_id`,
	)
	if err != nil {
		return nil, fmt.Errorf("list the Discord follows: %w", err)
	}

	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("read the Discord follows: %w", err)
	}

	return ids, nil
}
