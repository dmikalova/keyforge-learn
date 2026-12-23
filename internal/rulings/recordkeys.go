package rulings

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

// KeyMove is one import key that cmd/record-keys moves to its record ID.
type KeyMove struct {
	ID, Kind, From, To string
	// heading is the rulebook heading of the record, or "".
	heading string
}

// ErrKeyClash is a move to a key that another record has or gets.
var ErrKeyClash = errors.New("two records get the same key")

// KeyMoves lists the import keys that are not in their record form, each
// with its record form: the record ID (RecordID) as a slug (KeySlug). It
// returns ErrKeyClash, with the moves, if two records would get one key.
func (s *Store) KeyMoves(ctx context.Context) ([]KeyMove, error) {
	rows, err := s.db.Query(ctx,
		`SELECT id, kind, import_key, coalesce(mbr_heading, '') FROM keyforge_learn.rulings
		 WHERE import_key IS NOT NULL ORDER BY import_key`)
	if err != nil {
		return nil, fmt.Errorf("read the import keys: %w", err)
	}

	all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (KeyMove, error) {
		var m KeyMove

		err := row.Scan(&m.ID, &m.Kind, &m.From, &m.heading)

		return m, err
	})
	if err != nil {
		return nil, fmt.Errorf("read the import keys: %w", err)
	}

	var out []KeyMove

	owner := map[string]KeyMove{}

	for _, m := range all {
		owner[m.From] = m
	}

	moving := map[string]bool{}

	for _, m := range all {
		if m.To = KeySlug(RecordID(m.From)); m.To != m.From {
			moving[m.ID] = true
			out = append(out, m)
		}
	}

	// A glossary page that gets the key of a rulebook entry, such as
	// mrb-glossary:Turn and the entry turn (Turn Order), takes the key. The
	// entry gets the slug of its heading, as GlossaryImports gives it.
	for _, m := range out {
		o, ok := owner[m.To]
		if !ok || moving[o.ID] || o.heading == "" || !strings.HasPrefix(o.From, KeyGlossary+":") {
			continue
		}

		o.To = GlossaryRecord(o.heading)
		moving[o.ID] = true
		out = append(out, o)
	}

	var clashes []string

	taken := map[string]string{}

	for _, m := range all {
		if !moving[m.ID] {
			taken[m.From] = m.ID
		}
	}

	for _, m := range out {
		if id, ok := taken[m.To]; ok && id != m.ID {
			clashes = append(clashes, m.From+" -> "+m.To)
		}

		taken[m.To] = m.ID
	}

	if len(clashes) > 0 {
		return out, fmt.Errorf("%w: %s", ErrKeyClash, strings.Join(clashes, ", "))
	}

	return out, nil
}

// MoveKeys gives each ruling of moves its new key, and each saved glossary
// page its record key (PageRecordKey), in one transaction.
func (s *Store) MoveKeys(ctx context.Context, moves []KeyMove) error {
	ids := make([]string, len(moves))
	from := make([]string, len(moves))
	to := make([]string, len(moves))

	for i, m := range moves {
		ids[i], from[i], to[i] = m.ID, m.From, m.To
	}

	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		// Two records can trade keys, so each key moves out of the way first.
		_, err := tx.Exec(ctx,
			`UPDATE keyforge_learn.rulings r SET import_key = 'move:' || m.key_from
			 FROM unnest($1::uuid[], $2::text[]) AS m(id, key_from)
			 WHERE r.id = m.id AND r.import_key = m.key_from`, ids, from)
		if err != nil {
			return fmt.Errorf("free the import keys: %w", err)
		}

		tag, err := tx.Exec(ctx,
			`UPDATE keyforge_learn.rulings r SET import_key = m.key_to
			 FROM unnest($1::uuid[], $2::text[], $3::text[]) AS m(id, key_from, key_to)
			 WHERE r.id = m.id AND r.import_key = 'move:' || m.key_from`, ids, from, to)
		if err != nil {
			return fmt.Errorf("move the import keys: %w", err)
		}

		if int(tag.RowsAffected()) != len(moves) {
			return fmt.Errorf("moved %d of %d import keys: a key changed since the plan",
				tag.RowsAffected(), len(moves))
		}

		return fillPageKeys(ctx, tx)
	})
}

// fillPageKeys sets the record key of each saved glossary page.
func fillPageKeys(ctx context.Context, tx pgx.Tx) error {
	rows, err := tx.Query(ctx,
		`SELECT page FROM keyforge_learn.aa_pages WHERE page LIKE $1`,
		likeEscape(PageGlossary+":")+"%")
	if err != nil {
		return fmt.Errorf("read the glossary pages: %w", err)
	}

	pages, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return fmt.Errorf("read the glossary pages: %w", err)
	}

	keys := make([]string, len(pages))
	for i, p := range pages {
		keys[i] = PageRecordKey(p)
	}

	_, err = tx.Exec(ctx,
		`UPDATE keyforge_learn.aa_pages p SET record_key = nullif(m.key, '')
		 FROM unnest($1::text[], $2::text[]) AS m(page, key)
		 WHERE p.page = m.page`, pages, keys)
	if err != nil {
		return fmt.Errorf("set the record keys of the pages: %w", err)
	}

	return nil
}
