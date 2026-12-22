// Command commentary-titles gives the glossary rule as the title to each
// commentary about the rule in general, in the place of its first card.
package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/dmikalova/keyforge-learn/internal/cards"
	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

const timeout = 5 * time.Minute

// codex is the address of the review page of a ruling, for the preview.
const codex = "https://codex.keyforge.cards/manage/review/"

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "commentary-titles:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("commentary-titles", flag.ContinueOnError)
	dataset := fs.String("dataset", cards.DefaultURL, "the pointer file of the card dataset")
	preview := fs.String("preview", "commentary-titles.md", "the Markdown file of the plan")
	write := fs.Bool("write", false, "set the titles in LEARN_DATABASE_URL")

	hand := titles{}
	fs.Var(hand, "title", "a title by hand, as KEY=TITLE, such as "+
		"'aa-commentary:106=Center of the Battleline'; repeat it for more")

	if err := fs.Parse(args); err != nil {
		return err
	}

	url := os.Getenv("LEARN_DATABASE_URL")
	if url == "" {
		return errors.New("LEARN_DATABASE_URL is empty")
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	loader := cards.NewLoader(*dataset, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := loader.Refresh(ctx); err != nil {
		return fmt.Errorf("load the card dataset: %w", err)
	}

	snap := loader.Current()
	cardTitle := func(id string) string {
		if c, ok := snap.Card(id); ok {
			return c.Title
		}

		return ""
	}

	open := rulings.OpenReadOnly
	if *write {
		open = rulings.Open
	}

	s, err := open(ctx, url)
	if err != nil {
		return err
	}
	defer s.Close()

	list, err := s.List(ctx, rulings.Filter{})
	if err != nil {
		return err
	}

	plan, err := byHand(rulings.CommentaryTitles(list, cardTitle), list, hand)
	if err != nil {
		return err
	}

	if err := os.WriteFile(*preview, []byte(markdown(plan)), 0o600); err != nil {
		return fmt.Errorf("write the preview: %w", err)
	}

	n := 0

	for i := range plan {
		if plan[i].Title != "" {
			n++
		}
	}

	_, _ = fmt.Fprintf(out, "%d commentaries cite a glossary rule: %d get a new title. See %s\n",
		len(plan), n, *preview)

	if !*write {
		_, _ = fmt.Fprintln(out, "dry run: add -write to set the titles")

		return nil
	}

	for i := range plan {
		p := &plan[i]
		if p.Title == "" {
			continue
		}

		if err := s.SetEntryTitle(ctx, p.Ruling.ID, p.Title); err != nil {
			return fmt.Errorf("set the title of %s: %w", p.Ruling.ID, err)
		}
	}

	_, _ = fmt.Fprintf(out, "set %d titles\n", n)

	return nil
}

// markdown is the preview of the plan: the changes first, then the
// commentaries that keep their card, each with the reason.
func markdown(plan []rulings.TitlePlan) string {
	var b strings.Builder

	b.WriteString("# Commentary titles\n\n")

	for _, change := range []bool{true, false} {
		if change {
			b.WriteString("## New titles\n\n")
		} else {
			b.WriteString("## No change\n\n")
		}

		b.WriteString("| Record | Status | Now | New | Why | Text |\n")
		b.WriteString("| --- | --- | --- | --- | --- | --- |\n")

		for i := range plan {
			p := &plan[i]
			if (p.Title != "") != change {
				continue
			}

			r := p.Ruling
			now := cmp.Or(p.Now, "(the start of the text)")

			_, _ = fmt.Fprintf(
				&b,
				"| [%s](%s%s) | %s | %s | %s | %s | %s |\n",
				cmp.Or(rulings.RecordID(r.Kind, r.ImportKey), r.ID[:8]),
				codex,
				r.ID,
				r.Status,
				cell(now),
				cell(
					cmp.Or(p.Title, "-"),
				),
				cell(p.Why),
				cell(short(rulings.Plain(r.Latest.Answer))),
			)
		}

		b.WriteString("\n")
	}

	return b.String()
}

func cell(s string) string {
	return strings.NewReplacer("|", "\\|", "\n", " ").Replace(s)
}

func short(s string) string {
	s = strings.Join(strings.Fields(s), " ")

	if r := []rune(s); len(r) > 120 {
		return string(r[:120]) + "…"
	}

	return s
}

// titles are the titles by hand, by import key.
type titles map[string]string

func (t titles) String() string { return fmt.Sprint(map[string]string(t)) }

func (t titles) Set(v string) error {
	key, title, ok := strings.Cut(v, "=")
	if !ok || strings.TrimSpace(key) == "" || strings.TrimSpace(title) == "" {
		return errors.New("give KEY=TITLE")
	}

	t[strings.TrimSpace(key)] = strings.TrimSpace(title)

	return nil
}

// byHand puts the titles by hand into the plan, also for a ruling that the
// plan does not have.
func byHand(
	plan []rulings.TitlePlan,
	list []rulings.Ruling,
	hand titles,
) ([]rulings.TitlePlan, error) {
	for key, title := range hand {
		// The key is the import key or the record ID that the Codex shows.
		is := func(r rulings.Ruling) bool {
			return r.ImportKey == key || rulings.RecordID(r.Kind, r.ImportKey) == key
		}

		i := slices.IndexFunc(plan, func(p rulings.TitlePlan) bool { return is(p.Ruling) })
		if i < 0 {
			j := slices.IndexFunc(list, is)
			if j < 0 {
				return nil, fmt.Errorf("no ruling has the key %s", key)
			}

			plan = append(plan, rulings.TitlePlan{Ruling: list[j], Now: list[j].EntryTitle})
			i = len(plan) - 1
		}

		plan[i].Title, plan[i].Why = title, "set by hand"
	}

	return plan, nil
}
