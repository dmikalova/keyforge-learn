// Command rulings-import writes the Archon Arcana rulings to the rulings
// tables of keyforge-learn. It reads the FAQ, FFG, Card Commentary and
// glossary pages of Archon Arcana and the card titles from the dataset. A
// second run adds a revision only for a ruling whose content changed.
//
//	LEARN_DATABASE_URL=postgres://... go run ./cmd/rulings-import -write
//
// Without -write it only prints what it found. -seed also makes the missing
// seeds: the drafts of the unofficial rulings sheet, the rulebook rules
// without a page, the rulebook errata, the quick answers and the
// Comprehensive Timing Chart. A
// seed never changes a ruling or a document that exists. Run it by hand on
// an empty database only. -errata makes only the missing rulebook errata,
// for a database that has the other seeds.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/dmikalova/keyforge-learn/internal/cards"
	"github.com/dmikalova/keyforge-learn/internal/content"
	"github.com/dmikalova/keyforge-learn/internal/rulings"
	"github.com/dmikalova/keyforge-learn/internal/web"
)

const timeout = 5 * time.Minute

// pageTimeout bounds the read of one live Archon Arcana page.
const pageTimeout = 30 * time.Second

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "rulings-import:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("rulings-import", flag.ContinueOnError)
	sources := fs.String("sources", "../keyforge-data/sources/rulings",
		"the sources/rulings folder of keyforge-data")
	dataset := fs.String("dataset", cards.DefaultURL, "the pointer file of the card dataset")
	write := fs.Bool("write", false, "write to LEARN_DATABASE_URL")
	seed := fs.Bool("seed", false, "also make the missing seeds: sheet, rulebook rules, "+
		"rulebook errata, quick answers and the timing chart")
	errata := fs.Bool(
		"errata",
		false,
		"also make the missing rulebook errata, without the other seeds",
	)
	files := fs.Bool("files", false,
		"read the Archon Arcana pages from -sources, not from the live wiki; never with -write")

	if err := fs.Parse(args); err != nil {
		return err
	}

	// An old copy of a page moves the import keys back and undoes the newer
	// Archon Arcana edits, so a write reads the live pages.
	if *files && *write {
		return errors.New("-files is for a dry run: -write reads the live pages")
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	loader := cards.NewLoader(*dataset, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := loader.Refresh(ctx); err != nil {
		return fmt.Errorf("load the card dataset: %w", err)
	}

	snap := loader.Current()
	match := map[string]rulings.MatchCard{}

	for id := range snap.Titles() {
		if c, ok := snap.Card(id); ok {
			match[id] = rulings.MatchCard{Title: c.Title, Text: c.Text, Type: c.Type}
		}
	}

	m := rulings.NewMatcher(match)

	var all []rulings.Imported

	pages := map[string]string{}

	for _, src := range rulings.AAPages {
		text, err := readPage(ctx, src, *sources, *files)
		if err != nil {
			return err
		}

		pages[src.Key] = text
		ims := rulings.FromRuleData(src.Key, rulings.ParseRuleData(text), m)

		unmatched := 0

		for _, im := range ims {
			if len(im.Revision.Cards) == 0 {
				unmatched++
			}
		}

		_, _ = fmt.Fprintf(
			out,
			"%s: %d rulings, %d without a card\n",
			src.Key,
			len(ims),
			unmatched,
		)

		all = append(all, ims...)
	}

	if *seed {
		proposals, err := sheetSeeds(*sources, m, out)
		if err != nil {
			return err
		}

		all = append(all, proposals...)
	}

	gl, glPages, err := glossaryImports(*sources, all, out)
	if err != nil {
		return err
	}

	if !*seed {
		gl = slices.DeleteFunc(
			gl,
			func(im rulings.Imported) bool {
				return rulings.Seeded(im.ImportKey) &&
					(!*errata || !strings.HasPrefix(im.ImportKey, rulings.KeyMBRErrata+":"))
			},
		)
	}

	cardErrata(gl, m)

	all = append(all, gl...)

	if *seed || *errata {
		countErrata(gl, out)
	}

	if !*write {
		_, _ = fmt.Fprintln(out, "dry run: add -write to write them")
		return nil
	}

	return writeAll(
		ctx,
		pages,
		glPages,
		all,
		*seed,
		func(id string) string { return match[id].Title },
		out,
	)
}

// sheetSeeds reads the unofficial rulings sheet into draft seeds.
func sheetSeeds(sources string, m *rulings.Matcher, out io.Writer) ([]rulings.Imported, error) {
	sheet, err := os.ReadFile(sources + "/unofficial-rulings.tsv")
	if err != nil {
		return nil, fmt.Errorf("read the unofficial rulings sheet: %w", err)
	}

	bpp, err := os.ReadFile(sources + "/" + rulings.BPPFile)
	if err != nil {
		return nil, fmt.Errorf("read the Bad Penny Press issues: %w", err)
	}

	proposals, sst, err := rulings.FromSheet(
		bytes.NewReader(sheet),
		m,
		rulings.ParseBPP(string(bpp)),
	)
	if err != nil {
		return nil, err
	}

	_, _ = fmt.Fprintf(out, "%s: %d rows, %d drafts, %d on AA already, %d without text\n",
		rulings.PageSheet, sst.Rows, len(proposals), sst.Uploaded, sst.Empty)

	return proposals, nil
}

// readPage reads the source of an Archon Arcana page: the live page, or
// with files the copy in the sources folder.
func readPage(ctx context.Context, p rulings.AAPage, sources string, files bool) (string, error) {
	if files {
		text, err := os.ReadFile(sources + "/" + p.File)
		if err != nil {
			return "", fmt.Errorf("read %s: %w", p.File, err)
		}

		return string(text), nil
	}

	text, err := rulings.FetchPage(ctx, &http.Client{Timeout: pageTimeout}, p)
	if err != nil {
		return "", fmt.Errorf("read the live page %s: %w", p.Title, err)
	}

	return text, nil
}

// writeAll moves the import keys, saves the pages that the exports compare
// with, and writes the rulings to LEARN_DATABASE_URL.
func writeAll(
	ctx context.Context,
	pages map[string]string,
	glPages []rulings.GlossaryPage,
	all []rulings.Imported,
	seed bool,
	cardTitle func(id string) string,
	out io.Writer,
) error {
	url := os.Getenv("LEARN_DATABASE_URL")
	if url == "" {
		return errors.New("LEARN_DATABASE_URL is empty")
	}

	s, err := rulings.Open(ctx, url)
	if err != nil {
		return err
	}
	defer s.Close()

	// A source that cites a Codex record goes to Archon Arcana as its
	// citation, so the import compares the citation.
	s.WithCardTitles(cardTitle)

	// Move the import keys to the new block places before the import
	// matches the rulings by key.
	for _, p := range rulings.AAPages {
		if err := s.SyncPage(ctx, p.Key, pages[p.Key]); err != nil {
			return err
		}
	}

	// The glossary export compares each rule with the page that the import
	// read.
	for _, p := range glPages {
		if err := s.SavePage(ctx, rulings.PageGlossary+":"+p.Title, p.Text); err != nil {
			return err
		}

		if sec := p.Section; sec != nil {
			if err := s.SavePage(
				ctx,
				rulings.SectionKey(sec.Page, sec.Name),
				sec.Text,
			); err != nil {
				return err
			}
		}
	}

	keep, held, err := holdLikeProposals(ctx, s, all)
	if err != nil {
		return err
	}

	st, err := s.Import(ctx, keep)
	if err != nil {
		return err
	}

	_, _ = fmt.Fprintf(out, "added %d, changed %d, unchanged %d\n", st.Added, st.Changed, st.Same)
	printHeld(out, held)

	if !seed {
		return nil
	}

	seeded, err := s.SeedDocument(ctx, rulings.DocTimingChart, rulings.TimingChartSeed)
	if err != nil {
		return err
	}

	if seeded {
		_, _ = fmt.Fprintln(out, "seeded the Comprehensive Timing Chart")
	}

	return nil
}

// holdLikeProposals keeps back each new Archon Arcana block that looks like
// an open proposal, so that a reviewer decides on the export page if the
// proposal closes into it.
func holdLikeProposals(
	ctx context.Context,
	s *rulings.Store,
	all []rulings.Imported,
) ([]rulings.Imported, []rulings.Held, error) {
	have, err := s.ImportKeys(ctx)
	if err != nil {
		return nil, nil, err
	}

	list, err := s.List(ctx, rulings.Filter{})
	if err != nil {
		return nil, nil, err
	}

	keep, held := rulings.HoldLikeProposals(all, have, list)

	return keep, held, nil
}

func printHeld(out io.Writer, held []rulings.Held) {
	if len(held) == 0 {
		return
	}

	_, _ = fmt.Fprintf(out, "held %d new blocks that look like open proposals:\n", len(held))

	for i := range held {
		h := &held[i]
		page, _, _ := strings.Cut(h.Import.ImportKey, ":")
		_, _ = fmt.Fprintf(out, "  %s is %d%% like %s\n    decide on %s\n",
			h.Import.ImportKey, int(h.Share*100),
			web.CodexOrigin+web.RulingURL(h.Proposal.ID),
			web.CodexOrigin+web.ExportPath+"/"+page)
	}
}

// glossaryImports reads the Archon Arcana glossary pages and the embedded
// rulebook into the glossary rulings, and sets the rulebook heading of each
// FAQ in ims. It returns the pages too.
func glossaryImports(
	sources string,
	ims []rulings.Imported,
	out io.Writer,
) ([]rulings.Imported, []rulings.GlossaryPage, error) {
	b, err := os.ReadFile(sources + "/" + rulings.GlossaryFile)
	if err != nil {
		return nil, nil, fmt.Errorf("read the glossary pages: %w", err)
	}

	var pages []rulings.GlossaryPage
	if err := json.Unmarshal(b, &pages); err != nil {
		return nil, nil, fmt.Errorf("read the glossary pages: %w", err)
	}

	mbr, quick, err := content.RulebookEntries()
	if err != nil {
		return nil, nil, err
	}

	rulings.SetFAQHeadings(ims, rulings.MBRQuestions(mbr))

	faqs, placed := 0, 0

	for _, im := range ims {
		if im.Kind == rulings.KindFAQ {
			faqs++

			if im.MBRHeading != "" {
				placed++
			}
		}
	}

	rules := slices.DeleteFunc(slices.Clone(mbr), func(e rulings.MBREntry) bool {
		return e.Kind != rulings.KindRule && e.Kind != rulings.KindTiming &&
			e.Kind != rulings.KindErrata
	})
	gl := rulings.GlossaryImports(pages, rules, quick)

	kfc, refs, drafts := 0, 0, 0

	for _, im := range gl {
		if strings.HasPrefix(im.ImportKey, rulings.KeyKfcRule+":") {
			kfc++

			if rulings.IsCrossRef(im.Revision.Answer) {
				refs++
			}
		}

		if im.Status == rulings.StatusDraft {
			drafts++
		}
	}

	_, _ = fmt.Fprintf(out, "%s: %d pages, %d drafts with the rulebook text, %d rulebook rules "+
		"without a page (%d only point to one), %d quick answers; %d of %d FAQs have a rulebook heading\n",
		rulings.PageGlossary, len(pages), drafts, kfc, refs, len(quick), placed, faqs)

	return gl, pages, nil
}

// cardErrata gives each card errata its card: the matcher finds it by the title.
func cardErrata(gl []rulings.Imported, m *rulings.Matcher) {
	for i := range gl {
		if gl[i].Kind == rulings.KindErrata && len(gl[i].Revision.Cards) == 0 {
			gl[i].Revision.Cards = m.Cards(
				rulings.RuleData{Pages: "•" + gl[i].Revision.Question + "•"},
			)
		}
	}
}

func countErrata(gl []rulings.Imported, out io.Writer) {
	n, carded := 0, 0

	for _, im := range gl {
		if strings.HasPrefix(im.ImportKey, rulings.KeyMBRErrata+":") {
			n++

			if len(im.Revision.Cards) > 0 {
				carded++
			}
		}
	}

	_, _ = fmt.Fprintf(
		out,
		"%s: %d rulebook errata, %d with a card\n",
		rulings.KeyMBRErrata,
		n,
		carded,
	)
}
