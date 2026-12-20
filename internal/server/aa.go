package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

// AASource reads the live wikitext of an Archon Arcana page.
type AASource func(ctx context.Context, p rulings.AAPage) (string, error)

// aaCacheLife is how long the server keeps a live page, so that a reload of
// the export page does not call Archon Arcana again.
const aaCacheLife = 2 * time.Minute

// aaMaxBody bounds a page source: the largest page has about 120 kB.
const aaMaxBody = 4 << 20

// errAAMissing is a page that does not exist on Archon Arcana.
var errAAMissing = errors.New("the page does not exist on Archon Arcana")

type aaEntry struct {
	text string
	at   time.Time
}

// liveAA reads the raw page source from Archon Arcana and keeps it for
// aaCacheLife. The raw action is outside the bot challenge of the wiki host.
// forget drops the kept source of a page, after a save to it.
func liveAA() (source AASource, forget func(key string)) {
	c := &http.Client{Timeout: 15 * time.Second}

	var (
		mu    sync.Mutex
		cache = map[string]aaEntry{}
	)

	forget = func(key string) {
		mu.Lock()
		delete(cache, key)
		mu.Unlock()
	}

	return func(ctx context.Context, p rulings.AAPage) (string, error) {
		mu.Lock()
		e, ok := cache[p.Key]
		mu.Unlock()

		if ok && time.Since(e.at) < aaCacheLife {
			return e.text, nil
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.RawURL(), nil)
		if err != nil {
			return "", fmt.Errorf("make the request: %w", err)
		}

		req.Header.Set("User-Agent", "keyforge-learn (+https://learn.keyforge.cards)")

		resp, err := c.Do(req)
		if err != nil {
			return "", fmt.Errorf("read the page: %w", err)
		}

		b, err := io.ReadAll(io.LimitReader(resp.Body, aaMaxBody))
		if cerr := resp.Body.Close(); err == nil {
			err = cerr
		}

		if err != nil {
			return "", fmt.Errorf("read the page: %w", err)
		}

		if resp.StatusCode == http.StatusNotFound {
			return "", errAAMissing
		}

		if resp.StatusCode != http.StatusOK {
			return "", fmt.Errorf("read the page: status %d", resp.StatusCode)
		}

		mu.Lock()
		cache[p.Key] = aaEntry{string(b), time.Now()}
		mu.Unlock()

		return string(b), nil
	}, forget
}
