// Command record-keys moves the import keys from before the record IDs, such
// as aa-faq:12, to their record IDs, such as mrb-faq:12. Run it once.
package main

import (
	"context"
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

	if err := fs.Parse(args); err != nil {
		return err
	}

	url := os.Getenv("LEARN_DATABASE_URL")
	if url == "" {
		return errors.New("LEARN_DATABASE_URL is empty")
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	open := rulings.OpenReadOnly
	if *write {
		open = rulings.Open
	}

	s, err := open(ctx, url)
	if err != nil {
		return err
	}
	defer s.Close()

	moves, err := s.KeyMoves(ctx)
	if err != nil {
		return err
	}

	printPlan(out, moves)

	if !*write || len(moves) == 0 {
		return nil
	}

	if err := s.MoveKeys(ctx, moves); err != nil {
		return err
	}

	_, _ = fmt.Fprintf(out, "moved %d import keys\n", len(moves))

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

	_, _ = fmt.Fprintf(out, "%d import keys to move\n", len(moves))
}
