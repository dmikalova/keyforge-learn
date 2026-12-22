package rulings

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// KeyMove is one import key that cmd/record-keys moves to its record ID.
type KeyMove struct {
	ID, Kind, From, To string
}

// KeyMoves lists the import keys from before the record IDs, each with its
// record ID (RecordID).
func (s *Store) KeyMoves(ctx context.Context) ([]KeyMove, error) {
	rows, err := s.db.Query(ctx,
		`SELECT id, kind, import_key FROM keyforge_learn.rulings
		 WHERE import_key IS NOT NULL ORDER BY import_key`)
	if err != nil {
		return nil, fmt.Errorf("read the import keys: %w", err)
	}

	all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (KeyMove, error) {
		var m KeyMove

		err := row.Scan(&m.ID, &m.Kind, &m.From)

		return m, err
	})
	if err != nil {
		return nil, fmt.Errorf("read the import keys: %w", err)
	}

	var out []KeyMove

	for _, m := range all {
		if m.To = RecordID(m.From); m.To != m.From {
			out = append(out, m)
		}
	}

	return out, nil
}

// MoveKeys gives each ruling of moves its record ID, in one transaction.
func (s *Store) MoveKeys(ctx context.Context, moves []KeyMove) error {
	ids := make([]string, len(moves))
	from := make([]string, len(moves))
	to := make([]string, len(moves))

	for i, m := range moves {
		ids[i], from[i], to[i] = m.ID, m.From, m.To
	}

	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx,
			`UPDATE keyforge_learn.rulings r SET import_key = m.key_to
			 FROM unnest($1::uuid[], $2::text[], $3::text[]) AS m(id, key_from, key_to)
			 WHERE r.id = m.id AND r.import_key = m.key_from`, ids, from, to)
		if err != nil {
			return fmt.Errorf("move the import keys: %w", err)
		}

		if int(tag.RowsAffected()) != len(moves) {
			return fmt.Errorf("moved %d of %d import keys: a key changed since the plan",
				tag.RowsAffected(), len(moves))
		}

		return nil
	})
}
