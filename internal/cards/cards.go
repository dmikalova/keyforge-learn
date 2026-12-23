// Package cards reads the keyforge-data card dataset from the public bucket,
// so the guide can show real card images. It reads the dataset again when it
// changes, so a new image or a fixed card needs no deploy.
package cards

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/dmikalova/keyforge-data/card"
)

// DefaultURL is the pointer file of the current dataset.
const DefaultURL = "https://storage.googleapis.com/mklv-keyforge-cards-public/" + card.LatestPath

// DefaultInterval is the time between two checks of the dataset.
const DefaultInterval = 5 * time.Minute

// The largest files that the loader reads.
const (
	maxPointer = 64 << 10
	maxDataset = 256 << 20
)

// Card is one card of the dataset, with the names the guide shows.
type Card struct {
	card.Card
	// HouseName is the display name of the house, for example "Star
	// Alliance".
	HouseName string
}

// Image returns the image URL of the card's printing in set, or of its
// newest printing when set is "" or the card has no printing in set.
func (c *Card) Image(set string) string {
	var path string

	for _, p := range c.Printings {
		if p.Image == "" {
			continue
		}

		path = p.Image
		if p.Set == set {
			break
		}
	}

	if path == "" {
		return ""
	}

	return card.ImageBase + path
}

// Snapshot is one loaded dataset.
type Snapshot struct {
	Version string
	byID    map[string]*Card
	// byTitle holds the sorted IDs of each title, in lower case. Each card
	// link of each record reads it, so it must not scan the cards.
	byTitle map[string][]string
}

// Card returns the card with id.
func (s *Snapshot) Card(id string) (*Card, bool) {
	if s == nil {
		return nil, false
	}

	c, ok := s.byID[id]

	return c, ok
}

// NewSnapshot indexes a dataset.
func NewSnapshot(ds *card.Dataset) *Snapshot {
	houses := ds.Labels["houses"]
	s := &Snapshot{Version: ds.Version, byID: make(map[string]*Card, len(ds.Cards))}

	for i := range ds.Cards {
		c := &Card{Card: ds.Cards[i]}

		c.HouseName = houses[c.House]
		if c.HouseName == "" {
			c.HouseName = titleCase(c.House)
		}

		s.byID[c.ID] = c
	}

	s.byTitle = make(map[string][]string, len(s.byID))
	for id, c := range s.byID {
		k := strings.ToLower(c.Title)
		s.byTitle[k] = append(s.byTitle[k], id)
	}

	for _, ids := range s.byTitle {
		slices.Sort(ids)
	}

	return s
}

// titleCase capitalizes each word of a slug.
func titleCase(s string) string {
	words := strings.Fields(strings.ReplaceAll(s, "-", " "))
	for i, w := range words {
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}

	return strings.Join(words, " ")
}

// Loader reads the dataset from a URL and reads it again when it changes. On
// an error it keeps the last good dataset.
type Loader struct {
	URL      string
	HTTP     *http.Client
	Log      *slog.Logger
	Interval time.Duration

	current atomic.Pointer[Snapshot]
	mu      sync.Mutex
}

// NewLoader returns a Loader of url with no dataset. Call Refresh or Run to
// read the dataset.
func NewLoader(url string, log *slog.Logger) *Loader {
	if log == nil {
		log = slog.Default()
	}

	return &Loader{
		URL:      url,
		HTTP:     &http.Client{Timeout: time.Minute},
		Log:      log,
		Interval: DefaultInterval,
	}
}

// Current returns the last good dataset, or nil before the first one.
func (l *Loader) Current() *Snapshot {
	return l.current.Load()
}

// Refresh reads the pointer file, and then the version file that it names
// when the version changed.
func (l *Loader) Refresh(ctx context.Context) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	var latest card.Latest
	if err := l.getJSON(ctx, l.URL, maxPointer, &latest); err != nil {
		return fmt.Errorf("the dataset pointer: %w", err)
	}

	if latest.Version == "" || latest.URL == "" {
		return errors.New("cards: the dataset pointer has no version")
	}

	if cur := l.current.Load(); cur != nil && cur.Version == latest.Version {
		return nil
	}

	var ds card.Dataset
	if err := l.getJSON(ctx, latest.URL, maxDataset, &ds); err != nil {
		return fmt.Errorf("the dataset %s: %w", latest.Version, err)
	}

	l.current.Store(NewSnapshot(&ds))
	l.Log.Info("dataset loaded", "version", ds.Version, "cards", len(ds.Cards))

	return nil
}

func (l *Loader) getJSON(ctx context.Context, url string, limit int64, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return err
	}

	resp, err := l.HTTP.Do(req)
	if err != nil {
		return err
	}

	defer func() {
		if err := resp.Body.Close(); err != nil {
			l.Log.Warn("close the dataset response", "error", err)
		}
	}()

	if resp.StatusCode != http.StatusOK {
		return errors.New(resp.Status)
	}

	return json.NewDecoder(io.LimitReader(resp.Body, limit)).Decode(v)
}

// Run reads the dataset at each interval until the context ends. It logs
// the errors.
func (l *Loader) Run(ctx context.Context) {
	t := time.NewTicker(l.Interval)
	defer t.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}

		if err := l.Refresh(ctx); err != nil && ctx.Err() == nil {
			l.Log.Warn("refresh the dataset", "error", err)
		}
	}
}

// Titles maps each card ID to its English title.
func (s *Snapshot) Titles() map[string]string {
	if s == nil {
		return nil
	}

	out := make(map[string]string, len(s.byID))
	for id, c := range s.byID {
		out[id] = c.Title
	}

	return out
}

// IDsByTitle returns the sorted IDs of the cards with a title, case
// ignored. A title can name a card in more than one house.
func (s *Snapshot) IDsByTitle(title string) []string {
	if s == nil {
		return nil
	}

	return slices.Clone(s.byTitle[strings.ToLower(strings.TrimSpace(title))])
}
