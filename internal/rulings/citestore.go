package rulings

import (
	"context"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
)

// querier is a pool or a transaction.
type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// WithCardTitles gives the store the titles of the cards, for the Archon
// Arcana citation of a Codex record. Call it before the store is in use.
func (s *Store) WithCardTitles(title func(id string) string) *Store {
	s.cardTitle = title

	return s
}

// citer reads the records that the sources cite. It returns their Archon
// Arcana citations. A removed record has none.
func (s *Store) citer(
	ctx context.Context,
	q querier,
	wikis ...string,
) (func(id string) (string, bool), error) {
	var ids []string

	for _, w := range wikis {
		for _, id := range RecordIDs(w) {
			if !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
	}

	cites := map[string]string{}
	cite := func(id string) (string, bool) {
		c, ok := cites[id]

		return c, ok
	}

	if len(ids) == 0 {
		return cite, nil
	}

	rows, err := q.Query(ctx, rulingQuery+` WHERE r.id = ANY($1::uuid[])`, ids)
	if err != nil {
		return nil, fmt.Errorf("read the cited records: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		r, err := scanRuling(rows)
		if err != nil {
			return nil, fmt.Errorf("read a cited record: %w", err)
		}

		if !Removed(r.Status) {
			cites[r.ID] = CiteRuling(r, s.cardTitle)
		}
	}

	return cite, rows.Err()
}

// ResolveSources returns the rulings with each Codex record link of their
// sources replaced by the Archon Arcana citation of the record, as the
// export writes them.
func (s *Store) ResolveSources(ctx context.Context, list []Ruling) ([]Ruling, error) {
	wikis := make([]string, 0, len(list))
	for i := range list {
		wikis = append(wikis, list[i].Latest.AASource)
	}

	cite, err := s.citer(ctx, s.db, wikis...)
	if err != nil {
		return nil, err
	}

	out := slices.Clone(list)
	for i := range out {
		out[i].Latest.AASource = ResolveRecords(out[i].Latest.AASource, cite)
	}

	return out, nil
}

// keepRecordLinks keeps the Codex record links of the source that the
// review has, when the source of an import is their Archon Arcana citation:
// the export wrote it, so the source did not change.
func (s *Store) keepRecordLinks(ctx context.Context, tx pgx.Tx, have string, im *Imported) error {
	if len(RecordIDs(have)) == 0 || im.Revision.AASource == have {
		return nil
	}

	cite, err := s.citer(ctx, tx, have)
	if err != nil {
		return err
	}

	if ResolveRecords(have, cite) == im.Revision.AASource {
		im.Revision.AASource = have
	}

	return nil
}
