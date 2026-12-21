package server

import (
	"context"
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

// aaMaxBody bounds a page source.
const aaMaxBody = rulings.MaxPageBody

// errAAMissing is a page that does not exist on Archon Arcana.
var errAAMissing = rulings.ErrNoAAPage

type aaEntry struct {
	text string
	at   time.Time
}

// liveAA reads the raw page source from Archon Arcana and keeps it for
// aaCacheLife.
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

		text, err := rulings.FetchPage(ctx, c, p)
		if err != nil {
			return "", err
		}

		mu.Lock()
		cache[p.Key] = aaEntry{text, time.Now()}
		mu.Unlock()

		return text, nil
	}, forget
}
