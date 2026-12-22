package server

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

// exportCheckEvery is how often a request checks the export version.
const exportCheckEvery = 30 * time.Second

// exportCountTimeout bounds one count of the exports, which reads the live
// Archon Arcana pages.
const exportCountTimeout = time.Minute

// exportCounts keeps the number of changes that wait for each export. It
// counts again only when the export version changes, such as after a
// publish, so Archon Arcana is read only then.
type exportCounts struct {
	mu      sync.Mutex
	version string
	checked time.Time
	counts  map[string]int
	running bool
	// gen counts the calls of exportsChanged, so a count that started
	// before one does not keep its version.
	gen int
}

// exportCountsFor returns the export counts for a reader who sees the
// export pages, and nil for any other.
func (s *Server) exportCountsFor(r *http.Request) map[string]int {
	if !canExport(r) {
		return nil
	}

	return s.exportCounts(r.Context())
}

// exportCounts returns the kept counts by export key, and starts a new count
// in the background when the export version changed.
func (s *Server) exportCounts(ctx context.Context) map[string]int {
	if s.rulings == nil {
		return nil
	}

	c := &s.counts
	if s.aa == nil {
		return nil
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.running && time.Since(c.checked) >= exportCheckEvery {
		c.checked = time.Now()

		v, err := s.rulings.ExportVersion(ctx)
		if err != nil {
			s.log.Warn("read the export version", "error", err)
		} else if v != c.version {
			c.running = true

			go s.countExports(v, c.gen)
		}
	}

	return maps.Clone(c.counts)
}

// exportsChanged makes the next request count the exports again, such as
// after a save to Archon Arcana.
func (s *Server) exportsChanged() {
	s.counts.mu.Lock()
	s.counts.version, s.counts.checked = "", time.Time{}
	s.counts.gen++
	s.counts.mu.Unlock()
}

// countExports counts the changes of each export for the version v. gen is
// the generation when the count started.
func (s *Server) countExports(v string, gen int) {
	ctx, cancel := context.WithTimeout(context.Background(), exportCountTimeout)
	defer cancel()

	out := map[string]int{}

	if _, changes, err := s.glossaryChanges(ctx); err == nil {
		out[rulings.PageGlossary] = len(s.liveGlossary(ctx, changes))
	}

	for _, p := range rulings.AAPages {
		if n, err := s.countRulingsExport(ctx, p); err == nil {
			out[p.Key] = n
		} else {
			s.log.Warn("count the export", "page", p.Key, "error", err)
		}
	}

	if text, err := timingChartText(); err == nil {
		if n, err := s.countDrift(ctx, rulings.TimingChartPage, text); err == nil {
			out[rulings.TimingChartPage.Key] = n
		}
	}

	if s.docs != nil {
		for _, info := range rulings.Documents {
			d, err := s.docs.Document(ctx, info.ID)
			if err != nil {
				continue
			}

			if cur, ok := d.Current(); ok {
				n, err := s.countDrift(ctx, info.AAPage(), rulings.DocWikitext(cur.Body))
				if err == nil {
					out[info.ID] = n
				}
			}
		}
	}

	s.counts.mu.Lock()
	// A save during the count made it old: keep the old version.
	if s.counts.gen == gen {
		s.counts.version = v
	}
	s.counts.counts, s.counts.running = out, false
	s.counts.mu.Unlock()
}

// countRulingsExport is the number of blocks that the export of a rulings
// page writes: the review changes, the new and the removed rulings.
func (s *Server) countRulingsExport(ctx context.Context, p rulings.AAPage) (int, error) {
	source, _, err := s.rulings.Page(ctx, p.Key)
	if err != nil {
		return 0, err
	}

	list, err := s.exportList(ctx, rulings.Filter{Kind: p.Kind, Removed: true})
	if err != nil {
		return 0, err
	}

	live, err := s.aa(ctx, p)
	if err != nil {
		return 0, err
	}

	n := 0

	for _, c := range rulings.Build(live, source, p, list).Changes {
		switch c.State {
		case rulings.BlockOurs, rulings.BlockBoth, rulings.BlockNew, rulings.BlockRemoved:
			n++
		}
	}

	return n, nil
}

// countDrift is the number of changed places between the live page and the
// export text.
func (s *Server) countDrift(ctx context.Context, p rulings.AAPage, text string) (int, error) {
	live, err := s.aa(ctx, p)
	if errors.Is(err, errAAMissing) {
		return 1, nil
	}

	if err != nil {
		return 0, err
	}

	return len(rulings.LineDiff(strings.TrimSpace(live), strings.TrimSpace(text), 0)), nil
}
