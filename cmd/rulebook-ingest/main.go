// Command rulebook-ingest checks a rulebook Markdown for conversion errors
// and compares its glossary with the embedded rulebook.md. It writes the
// changes as an agentic review for cmd/agentic-import.
//
//	go run ./cmd/rulebook-ingest
//	go run ./cmd/rulebook-ingest -new v18.5.md -batch "rulebook v18.5" -out review.json
//
// Without -new it checks the embedded rulebook.md.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/dmikalova/keyforge-learn/internal/content"
	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "rulebook-ingest:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("rulebook-ingest", flag.ContinueOnError)
	next := fs.String("new", "", "the new rulebook Markdown, in the form of rulebook.md")
	glossary := fs.String("glossary",
		"../keyforge-data/sources/rulings/"+rulings.GlossaryFile,
		"the Archon Arcana glossary pages, for the missing headings")
	batch := fs.String("batch", "", "the name of the review, such as \"rulebook v18.5\"")
	dest := fs.String("out", "", "the agentic review file to write")

	if err := fs.Parse(args); err != nil {
		return err
	}

	old, err := content.RulebookText()
	if err != nil {
		return err
	}

	text, name := old, "rulebook.md"

	if *next != "" {
		b, err := os.ReadFile(*next)
		if err != nil {
			return err
		}

		text, name = string(b), *next
	}

	titles, err := aaTitles(*glossary)
	if err != nil {
		return err
	}

	entries := content.ParseRulebook(text)
	defects := rulings.RulebookDefects(text, entries, titles)

	_, _ = fmt.Fprintf(out, "%s: %d entries, %d likely conversion errors\n",
		name, len(entries), len(defects))

	for _, d := range defects {
		_, _ = fmt.Fprintln(out, "  "+d.String())
	}

	if *next == "" {
		return nil
	}

	if *batch == "" {
		return errors.New("give the review a name with -batch")
	}

	f := rulings.RulebookChanges(*batch, content.ParseRulebook(old), entries)
	_, _ = fmt.Fprintf(out, "%d glossary changes from rulebook.md\n", len(f.Proposals))

	if *dest == "" {
		return nil
	}

	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(*dest, append(b, '\n'), 0o600)
}

// aaTitles reads the page titles of the glossary file, or none if the file
// is missing.
func aaTitles(path string) ([]string, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	var pages []rulings.GlossaryPage
	if err := json.Unmarshal(b, &pages); err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}

	titles := make([]string, 0, len(pages))
	for _, p := range pages {
		titles = append(titles, p.Title)
	}

	return titles, nil
}
