package server

import (
	"bytes"
	"context"
	"encoding/json"
	"hash/fnv"
	"sync"

	"github.com/dmikalova/keyforge-learn/internal/cards"
	"github.com/dmikalova/keyforge-learn/internal/rulings"
	"github.com/dmikalova/keyforge-learn/internal/web"
)

// cardCache keeps the HTML of each record card of the records list. A card
// shows only its record, the cards and the glossary, so a card renders
// again only when its record changes or when new card or glossary data
// comes. The list then shows every record at once without the render cost
// of each one.
type cardCache struct {
	mu sync.Mutex
	// snap and built are the data that the cards were rendered with.
	snap  *cards.Snapshot
	built *builtGlossary
	cards map[string]cachedCard
}

type cachedCard struct {
	sum  uint64
	html []byte
}

// html returns the card of each ruling, from the cache or a new render.
func (c *cardCache) html(
	ctx context.Context,
	list []rulings.Ruling,
	snap *cards.Snapshot,
	built *builtGlossary,
	names web.Names,
) ([][]byte, error) {
	c.mu.Lock()
	if c.cards == nil || c.snap != snap || c.built != built {
		c.cards, c.snap, c.built = map[string]cachedCard{}, snap, built
	}
	c.mu.Unlock()

	out := make([][]byte, len(list))

	for i := range list {
		r := &list[i]

		sum, err := rulingSum(r)
		if err != nil {
			return nil, err
		}

		c.mu.Lock()
		hit, ok := c.cards[r.ID]
		c.mu.Unlock()

		if ok && hit.sum == sum {
			out[i] = hit.html

			continue
		}

		var b bytes.Buffer
		if err := web.RecordCard(web.NewRulingItem(*r, names)).Render(ctx, &b); err != nil {
			return nil, err
		}

		out[i] = b.Bytes()

		c.mu.Lock()
		if c.snap == snap && c.built == built {
			c.cards[r.ID] = cachedCard{sum: sum, html: out[i]}
		}
		c.mu.Unlock()
	}

	return out, nil
}

// rulingSum is a hash of every field of a ruling: a change of any of them
// renders its card again.
func rulingSum(r *rulings.Ruling) (uint64, error) {
	h := fnv.New64a()
	if err := json.NewEncoder(h).Encode(r); err != nil {
		return 0, err
	}

	return h.Sum64(), nil
}
