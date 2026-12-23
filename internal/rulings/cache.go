package rulings

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5"
)

// versionTables are the tables that the cached lists read.
var versionTables = []string{"rulings", "ruling_revisions", "ruling_reviews", "revision_cards"}

// versionQuery changes on each write to versionTables. An insert or an
// update writes a row with a new xmin, and a delete lowers the count. Sum
// the xmins, not their max: after a wraparound a new xmin can be smaller.
// The answer is one short row, so a check costs almost no database egress.
var versionQuery = func() string {
	parts := make([]string, 0, len(versionTables))
	for _, t := range versionTables {
		parts = append(parts, `(SELECT count(*) || ':' || coalesce(sum(xmin::text::bigint), 0)
			FROM keyforge_learn.`+t+`)`)
	}

	return `SELECT concat_ws('|', ` + strings.Join(parts, ", ") + `)`
}()

// maxCached caps the lists of one version, because each search text is a
// list of its own.
const maxCached = 64

// listCache keeps the lists of one data version in memory. Each instance
// checks the version before it serves a list, so a write on another
// instance shows at once.
type listCache struct {
	mu      sync.Mutex
	version string
	lists   map[string]any
}

// Version returns the data version of the rulings. It changes on each write
// to a ruling, a revision, a review or the cards of a revision.
func (s *Store) Version(ctx context.Context) (string, error) {
	var v string
	if err := s.db.QueryRow(ctx, versionQuery).Scan(&v); err != nil {
		return "", fmt.Errorf("read the rulings version: %w", err)
	}

	return v, nil
}

// cached returns the list of key from the cache while the data version
// stays the same, and reads it with load after a change. The caller gets
// its own copy of the slice.
func cached[T any](
	ctx context.Context,
	s *Store,
	key string,
	load func(context.Context) ([]T, error),
) ([]T, error) {
	// Read the version before the list, so that a list never is older than
	// the version that it is kept under.
	v, err := s.Version(ctx)
	if err != nil {
		return nil, err
	}

	c := &s.cache

	c.mu.Lock()
	if c.version == v {
		if got, ok := c.lists[key].([]T); ok {
			c.mu.Unlock()

			return slices.Clone(got), nil
		}
	}
	c.mu.Unlock()

	list, err := load(ctx)
	if err != nil {
		return nil, err
	}

	c.mu.Lock()
	if c.version != v {
		c.version, c.lists = v, map[string]any{}
	}

	if len(c.lists) < maxCached {
		c.lists[key] = list
	}
	c.mu.Unlock()

	return slices.Clone(list), nil
}

// stampQuery lists the rulings that a list without a filter shows, in its
// order, each with a stamp that changes on a write to the ruling, its
// revisions, their cards or its reviews. A stamp is 12 hex digits, so the
// list of about 800 rulings is about 50 KB.
const stampQuery = `SELECT r.id::text, left(md5(concat_ws(':', r.xmin::text,
	(SELECT count(*) || '.' || coalesce(sum(x.xmin::text::bigint), 0)
	 FROM keyforge_learn.ruling_revisions x WHERE x.ruling_id = r.id),
	(SELECT count(*) || '.' || coalesce(sum(w.xmin::text::bigint), 0)
	 FROM keyforge_learn.ruling_reviews w WHERE w.ruling_id = r.id),
	(SELECT count(*) || '.' || coalesce(sum(c.xmin::text::bigint), 0)
	 FROM keyforge_learn.revision_cards c
	 JOIN keyforge_learn.ruling_revisions x ON x.id = c.revision_id
	 WHERE x.ruling_id = r.id))), 12)
FROM keyforge_learn.rulings r
WHERE r.status NOT IN ('deleted', 'duplicate')
ORDER BY split_part(r.import_key, ':', 1),
	substring(r.import_key from ':([0-9]+)$')::int, r.created_at`

// rulingSet keeps every ruling that is not removed. After a write it reads
// again only the rulings whose stamp changed.
type rulingSet struct {
	mu      sync.Mutex
	version string
	stamps  map[string]string
	byID    map[string]Ruling
	order   []string
}

// Unremoved returns the rulings that List(ctx, Filter{}) returns, in the
// same order. A write reads again only the rulings that it changed, not the
// whole list.
//
// The author name of an old revision can come from a review of another
// ruling, so a new name can show late until that ruling changes.
func (s *Store) Unremoved(ctx context.Context) ([]Ruling, error) {
	a := &s.set

	// One refresh at a time, so that an older read never replaces a newer.
	a.mu.Lock()
	defer a.mu.Unlock()

	v, err := s.Version(ctx)
	if err != nil {
		return nil, err
	}

	if a.version != v {
		if err := s.refreshSet(ctx, a); err != nil {
			return nil, err
		}

		a.version = v
	}

	out := make([]Ruling, 0, len(a.order))
	for _, id := range a.order {
		out = append(out, a.byID[id])
	}

	return out, nil
}

func (s *Store) refreshSet(ctx context.Context, a *rulingSet) error {
	rows, err := s.db.Query(ctx, stampQuery)
	if err != nil {
		return fmt.Errorf("read the ruling stamps: %w", err)
	}

	type stamp struct{ id, stamp string }

	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (stamp, error) {
		var x stamp
		err := row.Scan(&x.id, &x.stamp)

		return x, err
	})
	if err != nil {
		return fmt.Errorf("read the ruling stamps: %w", err)
	}

	var changed []string

	for _, x := range list {
		if a.stamps[x.id] != x.stamp {
			changed = append(changed, x.id)
		}
	}

	got, err := byIDs(ctx, s, changed, func(id string) string { return id })
	if err != nil {
		return err
	}

	stamps := make(map[string]string, len(list))
	byID := make(map[string]Ruling, len(list))
	order := make([]string, 0, len(list))

	for _, x := range list {
		r, ok := got[x.id]
		if !ok {
			r, ok = a.byID[x.id]
		}

		// A ruling that was deleted between the two reads is gone.
		if !ok {
			continue
		}

		stamps[x.id], byID[x.id] = x.stamp, r
		order = append(order, x.id)
	}

	a.stamps, a.byID, a.order = stamps, byID, order

	return nil
}
