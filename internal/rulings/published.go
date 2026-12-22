package rulings

import (
	"cmp"
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// Published returns each ruling that is published now, with its published
// revision as Latest. A ruling with an edit or a proposal to end it in the
// review keeps its last published revision: the newest revision that an
// import from Archon Arcana wrote or that an editor approved. A ruling whose
// published revision ends it or marks it as archived is not published.
func (s *Store) Published(ctx context.Context) ([]Ruling, error) {
	rows, err := s.db.Query(ctx, `SELECT r.id, r.kind, r.authority, r.status,
		coalesce(r.import_key, ''), r.updated_at, coalesce(r.origin_title, ''),
		coalesce(r.origin_url, ''), r.mbr_heading, r.mbr_section, r.entry_title,
		`+revisionColumns+`
		FROM keyforge_learn.rulings r
		JOIN LATERAL (
			SELECT * FROM keyforge_learn.ruling_revisions x
			WHERE x.ruling_id = r.id
			  AND ((x.author_id IS NULL
			        AND (r.import_key LIKE 'aa-%' OR r.import_key LIKE 'kfc-%' OR r.import_key LIKE 'mbr-errata:%'))
			    OR EXISTS (SELECT 1 FROM keyforge_learn.ruling_reviews w
			               WHERE w.ruling_id = r.id AND w.revision = x.number
			                 AND w.role = 'editor' AND w.verdict = 'approve'))
			ORDER BY x.number DESC LIMIT 1) v ON true
		WHERE r.status IN ('published', 'idea', 'draft', 'in_review')
		  AND v.change NOT IN ('withdraw', 'delete', 'duplicate')
		  AND v.aa_type NOT LIKE 'Archived%'
		ORDER BY r.kind, split_part(r.import_key, ':', 1),
		  substring(r.import_key from ':([0-9]+)$')::int, r.created_at`)
	if err != nil {
		return nil, fmt.Errorf("read the published rulings: %w", err)
	}

	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Ruling, error) {
		var r Ruling

		v, err := scanRevision(row, []any{
			&r.ID, &r.Kind, &r.Authority, &r.Status, &r.ImportKey, &r.UpdatedAt,
			&r.Origin.Title, &r.Origin.URL, &r.MBRHeading, &r.MBRSection, &r.EntryTitle,
		})
		r.Latest = v
		r.Latest.AAType = cmp.Or(v.AAType, KindAAType(r.Kind))
		r.Latest.AASource = cmp.Or(v.AASource, r.Origin.Source())

		return r, err
	})
	if err != nil {
		return nil, fmt.Errorf("read the published rulings: %w", err)
	}

	return out, nil
}
