// Command ruling-overwrite saves a bulk edit of rulings as edits of one
// reviewer, such as the sheet drafts that get the words of their Bad Penny
// Press issue. Each edit is a draft revision that needs its review.
//
//	go run ./cmd/ruling-overwrite -file overwrite.json
//	LEARN_DATABASE_URL=postgres://... go run ./cmd/ruling-overwrite -file overwrite.json \
//	  -author-id <login user ID> -author-name <name> -write
//
// Without -write it only checks the file. The command skips a ruling that
// has a newer revision than its base, and a ruling that a person edited or
// reviewed unless its entry has "edited": true.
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

const timeout = 5 * time.Minute

// file is the overwrite file.
type file struct {
	Rulings []rulings.Overwrite `json:"rulings"`
}

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "ruling-overwrite:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("ruling-overwrite", flag.ContinueOnError)
	path := fs.String("file", "", "the JSON file of the overwrites")
	write := fs.Bool("write", false, "write to LEARN_DATABASE_URL")
	authorID := fs.String("author-id", "", "the login user ID of the author of the edits")
	authorName := fs.String("author-name", "", "the name of the author of the edits")

	if err := fs.Parse(args); err != nil {
		return err
	}

	if *path == "" {
		return errors.New("give the overwrites with -file")
	}

	f, err := readFile(*path)
	if err != nil {
		return err
	}

	var probs []string

	for i, o := range f.Rulings {
		for _, p := range o.Check() {
			probs = append(probs, fmt.Sprintf("%d %s: %s", i, o.Key, p))
		}
	}

	if len(probs) > 0 {
		return fmt.Errorf("the file has problems:\n  %s", strings.Join(probs, "\n  "))
	}

	_, _ = fmt.Fprintf(out, "%d overwrites\n", len(f.Rulings))

	if !*write {
		_, _ = fmt.Fprintln(out, "dry run: add -write to write them")

		return nil
	}

	if *authorID == "" || *authorName == "" {
		return errors.New("give the author with -author-id and -author-name")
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

	rv := rulings.Reviewer{ID: *authorID, Name: *authorName, Judge: true, Editor: true}

	return writeAll(ctx, s, f.Rulings, rv, out)
}

func writeAll(
	ctx context.Context,
	s *rulings.Store,
	all []rulings.Overwrite,
	rv rulings.Reviewer,
	out io.Writer,
) error {
	counts := map[string]int{}

	for _, o := range all {
		wrote, err := s.Overwrite(ctx, o, rv)

		switch {
		case errors.Is(err, rulings.ErrTouched), errors.Is(err, rulings.ErrStale),
			errors.Is(err, rulings.ErrNotFound), errors.Is(err, rulings.ErrNotYourStep):
			counts["skipped"]++

			_, _ = fmt.Fprintf(out, "skip %s %s: %v\n", o.Key, o.Ruling, err)
		case err != nil:
			return fmt.Errorf("overwrite %s %s: %w", o.Key, o.Ruling, err)
		case wrote:
			counts["written"]++
		default:
			counts["same"]++
		}
	}

	_, _ = fmt.Fprintf(out, "%d written, %d the same already, %d skipped\n",
		counts["written"], counts["same"], counts["skipped"])

	return nil
}

func readFile(path string) (file, error) {
	var f file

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
