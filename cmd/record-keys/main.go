// Command record-keys moves each import key to its record form: the record
// ID, such as mrb-faq:12 for aa-faq:12, as a slug, such as
// mrb-glossary:lasting-effects for mrb-glossary:Lasting effects. It also
// sets the record key of each saved glossary page. Without -write it only
// prints the plan. With -write it saves the moves to -plan first, and
// -revert with that file moves the keys back.
package main

import (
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

const timeout = 2 * time.Minute

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "record-keys:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("record-keys", flag.ContinueOnError)
	write := fs.Bool("write", false, "move the keys in LEARN_DATABASE_URL")
	plan := fs.String("plan", "", "file to save the moves to before -write, for -revert")
	revert := fs.String("revert", "", "move the keys of this -plan file back")

	if err := fs.Parse(args); err != nil {
		return err
	}

	url := os.Getenv("LEARN_DATABASE_URL")
	if url == "" {
		return errors.New("LEARN_DATABASE_URL is empty")
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	if *write && *plan == "" {
		return errors.New("-write needs -plan, so that -revert can move the keys back")
	}

	open := rulings.OpenReadOnly
	if *write || *revert != "" {
		open = rulings.Open
	}

	s, err := open(ctx, url)
	if err != nil {
		return err
	}
	defer s.Close()

	if *revert != "" {
		return revertMoves(ctx, s, *revert, out)
	}

	moves, err := s.KeyMoves(ctx)
	printPlan(out, moves)

	if err != nil {
		return err
	}

	if !*write {
		return nil
	}

	if err := savePlan(*plan, moves); err != nil {
		return err
	}

	if err := s.MoveKeys(ctx, moves); err != nil {
		return err
	}

	_, _ = fmt.Fprintf(out, "moved %d import keys, saved the moves to %s\n", len(moves), *plan)

	return nil
}

// savePlan writes the moves to a new file. It does not overwrite a file: an
// earlier plan is the only way back from its run.
func savePlan(path string, moves []rulings.KeyMove) error {
	b, err := json.MarshalIndent(moves, "", "  ")
	if err != nil {
		return err
	}

	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("save the plan: %w", err)
	}

	if _, err := f.Write(b); err != nil {
		_ = f.Close()

		return fmt.Errorf("save the plan: %w", err)
	}

	return f.Close()
}

// revertMoves moves the keys of a saved plan back to their old form.
func revertMoves(ctx context.Context, s *rulings.Store, path string, out io.Writer) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	var moves []rulings.KeyMove
	if err := json.Unmarshal(b, &moves); err != nil {
		return fmt.Errorf("read the plan %s: %w", path, err)
	}

	back := make([]rulings.KeyMove, len(moves))
	for i, m := range moves {
		back[i] = rulings.KeyMove{ID: m.ID, Kind: m.Kind, From: m.To, To: m.From}
	}

	if err := s.MoveKeys(ctx, back); err != nil {
		return err
	}

	_, _ = fmt.Fprintf(out, "moved %d import keys back\n", len(back))

	return nil
}

// printPlan prints the count of each move from an old prefix to a record
// prefix, and the first key of each as an example.
func printPlan(out io.Writer, moves []rulings.KeyMove) {
	type group struct {
		n       int
		example string
	}

	var order []string

	groups := map[string]*group{}

	for _, m := range moves {
		from, _, _ := strings.Cut(m.From, ":")
		to, _, _ := strings.Cut(m.To, ":")
		k := from + " -> " + to + " (" + m.Kind + ")"

		g, ok := groups[k]
		if !ok {
			g = &group{example: m.From + " -> " + m.To}
			groups[k] = g
			order = append(order, k)
		}

		g.n++
	}

	for _, k := range order {
		_, _ = fmt.Fprintf(out, "%4d %s, such as %s\n", groups[k].n, k, groups[k].example)
	}

	for _, m := range moves {
		_, _ = fmt.Fprintf(out, "  %s -> %s\n", m.From, m.To)
	}

	_, _ = fmt.Fprintf(out, "%d import keys to move\n", len(moves))
}
