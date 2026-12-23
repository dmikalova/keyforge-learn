package rulings

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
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
