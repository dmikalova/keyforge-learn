// Package groups reads the list of local KeyForge groups that keyforge-data
// publishes, and sorts it into countries and regions for the /local page.
// It reads the list again at each interval, so a new group needs no deploy.
package groups

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	kfgroups "github.com/dmikalova/keyforge-data/groups"
)

// DefaultURL is the published groups file.
const DefaultURL = kfgroups.URL

// DefaultInterval is the time between two reads of the file.
const DefaultInterval = 10 * time.Minute

// maxFile is the largest groups file that the loader reads.
const maxFile = 4 << 20

// Group is one group of the list.
type Group = kfgroups.Group

// Kind is the kind of a group: store, club or online.
type Kind = kfgroups.Kind

// Region is the groups of one region of a country. Name is "" for the
// groups without a region.
type Region struct {
	Name   string
	Groups []Group
}

// Country is the groups of one country, by region.
type Country struct {
	Name string
	// ID is the anchor of the country on the page: "united-states".
	ID      string
	Count   int
	Regions []Region
}

// Directory is the list of groups for the page.
type Directory struct {
	Updated   string
	Count     int
	Countries []Country
	// Online are the groups without a country.
	Online []Group
}

// NewDirectory sorts the groups of f into countries and regions. The
// countries go by the number of groups, the most first; the regions and
// the groups go by name.
func NewDirectory(f *kfgroups.File) *Directory {
	d := &Directory{Updated: f.Updated, Count: len(f.Groups)}
	byCountry := map[string]map[string][]Group{}

	for _, g := range f.Groups {
		if g.Country == "" {
			d.Online = append(d.Online, g)

			continue
		}

		if byCountry[g.Country] == nil {
			byCountry[g.Country] = map[string][]Group{}
		}

		byCountry[g.Country][g.Region] = append(byCountry[g.Country][g.Region], g)
	}

	for name, regions := range byCountry {
		c := Country{Name: name, ID: kfgroups.Slug(name)}

		for rname, gs := range regions {
			slices.SortFunc(gs, byName)
			c.Regions = append(c.Regions, Region{Name: rname, Groups: gs})
			c.Count += len(gs)
		}

		// The groups without a region come first: they are often the
		// groups of the whole country.
		slices.SortFunc(c.Regions, func(a, b Region) int {
			if (a.Name == "") != (b.Name == "") {
				if a.Name == "" {
					return -1
				}

				return 1
			}

			return strings.Compare(kfgroups.Fold(a.Name), kfgroups.Fold(b.Name))
		})

		d.Countries = append(d.Countries, c)
	}

	slices.SortFunc(d.Countries, func(a, b Country) int {
		if c := cmp.Compare(b.Count, a.Count); c != 0 {
			return c
		}

		return strings.Compare(a.Name, b.Name)
	})
	slices.SortFunc(d.Online, byName)

	return d
}

func byName(a, b Group) int {
	return strings.Compare(kfgroups.Fold(a.Name), kfgroups.Fold(b.Name))
}

// Loader reads the groups file from a URL, or from a local file for local
// work and the browser checks. On an error it keeps the last good list.
type Loader struct {
	URL      string
	HTTP     *http.Client
	Log      *slog.Logger
	Interval time.Duration

	current atomic.Pointer[Directory]
	mu      sync.Mutex
}

// NewLoader returns a Loader of url with no list. Call Refresh or Run to
// read the list. A url without "https://" or "http://" is a local file.
func NewLoader(url string, log *slog.Logger) *Loader {
	if log == nil {
		log = slog.Default()
	}

	return &Loader{
		URL:      url,
		HTTP:     &http.Client{Timeout: 30 * time.Second},
		Log:      log,
		Interval: DefaultInterval,
	}
}

// Current returns the last good list, or nil before the first one.
func (l *Loader) Current() *Directory {
	if l == nil {
		return nil
	}

	return l.current.Load()
}

// Refresh reads the file and checks it. A file that fails the checks of
// keyforge-data does not replace the current list.
func (l *Loader) Refresh(ctx context.Context) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	b, err := l.read(ctx)
	if err != nil {
		return fmt.Errorf("groups: read %s: %w", l.URL, err)
	}

	f, err := kfgroups.Parse(b)
	if err != nil {
		return err
	}

	if err := f.Validate(); err != nil {
		return fmt.Errorf("groups: check %s: %w", l.URL, err)
	}

	l.current.Store(NewDirectory(f))
	l.Log.Info("groups loaded", "groups", len(f.Groups), "updated", f.Updated)

	return nil
}

func (l *Loader) read(ctx context.Context) ([]byte, error) {
	if !strings.HasPrefix(l.URL, "https://") && !strings.HasPrefix(l.URL, "http://") {
		return os.ReadFile(l.URL)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, l.URL, http.NoBody)
	if err != nil {
		return nil, err
	}

	resp, err := l.HTTP.Do(req)
	if err != nil {
		return nil, err
	}

	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, errors.New(resp.Status)
	}

	return io.ReadAll(io.LimitReader(resp.Body, maxFile))
}

// Run reads the file at each interval until the context ends. It logs the
// errors.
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
			l.Log.Warn("refresh the groups", "error", err)
		}
	}
}
