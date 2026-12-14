// Command rulings-import writes the Archon Arcana rulings to the rulings
// tables of keyforge-learn. It reads the FAQ and Card Commentary pages from
// keyforge-data sources/rulings and the card titles from the dataset. A
// second run adds a revision only for a ruling whose content changed.
//
//	LEARN_DATABASE_URL=postgres://... go run ./cmd/rulings-import
//
// Without -write it only prints what it found.
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"time"

	"github.com/dmikalova/keyforge-learn/internal/cards"
	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

const timeout = 5 * time.Minute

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

	if err := fs.Parse(args); err != nil {
		return err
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
		text, err := os.ReadFile(*sources + "/" + src.File)
		if err != nil {
			return fmt.Errorf("read %s: %w", src.File, err)
		}

		pages[src.Key] = string(text)
		ims := rulings.FromRuleData(src.Key, rulings.ParseRuleData(string(text)), m)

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

	sheet, err := os.ReadFile(*sources + "/unofficial-rulings.tsv")
	if err != nil {
		return fmt.Errorf("read the unofficial rulings sheet: %w", err)
	}

	bpp, err := os.ReadFile(*sources + "/" + rulings.BPPFile)
	if err != nil {
		return fmt.Errorf("read the Bad Penny Press issues: %w", err)
	}

	proposals, sst, err := rulings.FromSheet(
		bytes.NewReader(sheet),
		m,
		rulings.ParseBPP(string(bpp)),
	)
	if err != nil {
		return err
	}

	_, _ = fmt.Fprintf(out, "%s: %d rows, %d drafts, %d on AA already, %d without text\n",
		rulings.PageSheet, sst.Rows, len(proposals), sst.Uploaded, sst.Empty)

	all = append(all, proposals...)

	if !*write {
		_, _ = fmt.Fprintln(out, "dry run: add -write to write them")
		return nil
	}

	url := os.Getenv("LEARN_DATABASE_URL")
	if url == "" {
		return errors.New("LEARN_DATABASE_URL is empty")
	}

	s, err := rulings.Open(ctx, url)
	if err != nil {
		return err
	}
	defer s.Close()

	// Move the import keys to the new block places before the import
	// matches the rulings by key.
	for _, p := range rulings.AAPages {
		if err := s.SyncPage(ctx, p.Key, pages[p.Key]); err != nil {
			return err
		}
	}

	st, err := s.Import(ctx, all)
	if err != nil {
		return err
	}

	_, _ = fmt.Fprintf(out, "added %d, changed %d, unchanged %d\n", st.Added, st.Changed, st.Same)

	return nil
}
