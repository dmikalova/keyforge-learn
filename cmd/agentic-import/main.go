// Command agentic-import saves the proposals of an agentic review as open
// agentic proposals. Only the codex-judge-agentic role sees them on Codex,
// where it promotes each one to the reviewers or discards it.
//
//	go run ./cmd/agentic-import -file review.json
//	LEARN_DATABASE_URL=postgres://... go run ./cmd/agentic-import -file review.json -write
//
// Without -write it only checks the file. docs/agentic-reviews.md has the
// file format.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

const timeout = time.Minute

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "agentic-import:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("agentic-import", flag.ContinueOnError)
	file := fs.String("file", "", "the JSON file of the review")
	write := fs.Bool("write", false, "write to LEARN_DATABASE_URL")

	if err := fs.Parse(args); err != nil {
		return err
	}

	if *file == "" {
		return errors.New("give the review with -file")
	}

	f, err := readFile(*file)
	if err != nil {
		return err
	}

	if probs := f.Check(); len(probs) > 0 {
		return fmt.Errorf("the file has problems:\n  %s", strings.Join(probs, "\n  "))
	}

	counts := map[string]int{}
	for _, p := range f.Proposals {
		counts[p.Change]++
	}

	_, _ = fmt.Fprintf(out, "%s: %d proposals (%d new, %d wording, %d flag)\n", f.Batch,
		len(f.Proposals), counts[rulings.ChangeNew], counts[rulings.ChangeWording],
		counts[rulings.ChangeFlag])

	if !*write {
		_, _ = fmt.Fprintln(out, "dry run: add -write to write them")

		return nil
	}

	url := os.Getenv("LEARN_DATABASE_URL")
	if url == "" {
		return errors.New("LEARN_DATABASE_URL is empty")
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	s, err := rulings.Open(ctx, url)
	if err != nil {
		return err
	}
	defer s.Close()

	n, err := s.AddAgentic(ctx, f)
	if err != nil {
		return err
	}

	_, _ = fmt.Fprintf(out, "saved %d proposals: open %s/agentic to decide them\n", n,
		"https://codex.keyforge.cards")

	return nil
}

func readFile(path string) (rulings.AgenticFile, error) {
	var f rulings.AgenticFile

	b, err := os.ReadFile(path)
	if err != nil {
		return f, err
	}

	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()

	if err := dec.Decode(&f); err != nil {
		return f, fmt.Errorf("read %s: %w", path, err)
	}

	return f, nil
}
