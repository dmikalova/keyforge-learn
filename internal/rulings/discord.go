package rulings

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// DiscordReaction is a verdict on the newest revision of a ruling that a
// Discord reaction gave: the bot keeps the reaction while the verdict holds.
type DiscordReaction struct {
	DiscordID string
	Role      string
	Verdict   string
}

// SetReviewDiscord marks the verdict of the reviewer on the revision as the
// verdict of the reaction of the Discord user.
func (s *Store) SetReviewDiscord(
	ctx context.Context, id string, revision int, reviewerID, verdict, discordID string,
) error {
	if !IsUUID(id) {
		return ErrNotFound
	}

	_, err := s.db.Exec(ctx,
		`UPDATE keyforge_learn.ruling_reviews SET discord_id = $5
		 WHERE ruling_id = $1 AND revision = $2 AND reviewer_id = $3 AND verdict = $4`,
		id, revision, reviewerID, verdict, discordID)
	if err != nil {
		return fmt.Errorf("mark the verdict of the reaction: %w", err)
	}

	return nil
}

// DiscordReactions returns the verdicts from Discord reactions that hold on
// the given revision of each ruling (ruling ID to revision number): not
// dismissed, and not a skip.
func (s *Store) DiscordReactions(
	ctx context.Context, revs map[string]int,
) (map[string][]DiscordReaction, error) {
	out := map[string][]DiscordReaction{}
	if len(revs) == 0 {
		return out, nil
	}

	ids := make([]string, 0, len(revs))
	nums := make([]int, 0, len(revs))

	for id, n := range revs {
		if IsUUID(id) {
			ids = append(ids, id)
			nums = append(nums, n)
		}
	}

	rows, err := s.db.Query(ctx,
		`SELECT a.ruling_id::text, a.discord_id, a.role, a.verdict
		 FROM keyforge_learn.ruling_reviews a
		 JOIN unnest($1::uuid[], $2::int[]) AS w(id, num)
		   ON a.ruling_id = w.id AND a.revision = w.num
		 WHERE a.discord_id IS NOT NULL AND a.dismissed_at IS NULL AND a.verdict <> 'skip'
		 ORDER BY a.created_at`, ids, nums)
	if err != nil {
		return nil, fmt.Errorf("read the reactions: %w", err)
	}

	type row struct {
		id string
		DiscordReaction
	}

	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
		var v row

		err := r.Scan(&v.id, &v.DiscordID, &v.Role, &v.Verdict)

		return v, err
	})
	if err != nil {
		return nil, fmt.Errorf("read the reactions: %w", err)
	}

	for _, v := range list {
		out[v.id] = append(out[v.id], v.DiscordReaction)
	}

	return out, nil
}

// Statuses returns the status of each ruling of ids that exists.
func (s *Store) Statuses(ctx context.Context, ids []string) (map[string]string, error) {
	out := map[string]string{}

	var valid []string

	for _, id := range ids {
		if IsUUID(id) {
			valid = append(valid, id)
		}
	}

	if len(valid) == 0 {
		return out, nil
	}

	rows, err := s.db.Query(ctx,
		`SELECT id::text, status FROM keyforge_learn.rulings WHERE id = ANY($1::uuid[])`, valid)
	if err != nil {
		return nil, fmt.Errorf("read the statuses: %w", err)
	}

	type row struct{ id, status string }

	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
		var v row

		err := r.Scan(&v.id, &v.status)

		return v, err
	})
	if err != nil {
		return nil, fmt.Errorf("read the statuses: %w", err)
	}

	for _, v := range list {
		out[v.id] = v.status
	}

	return out, nil
}
