// Package feed publishes the published rulings as one JSON file in the
// public bucket, so that the other keyforge.cards sites can show them
// without a call to learn. docs/rulings-feed.md describes the format.
package feed

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

// Version is the version of the file format. A change that breaks a
// reader takes a new version.
const Version = 1

// Path is the object name of the file in the bucket.
const Path = "rulings/latest.json"

// File is the JSON file of the published rulings.
type File struct {
	Version   int       `json:"version"`
	Generated time.Time `json:"generated"`
	Rulings   []Ruling  `json:"rulings"`
}

// Ruling is one published ruling.
type Ruling struct {
	ID string `json:"id"`
	// Kind is faq, ruling (an official FFG ruling) or commentary.
	Kind string `json:"kind"`
	// Authority is mbr, gg, ffg or community.
	Authority string `json:"authority"`
	// Question is empty for commentary. Question and Answer are plain text;
	// QuestionWiki and AnswerWiki are the Archon Arcana wikitext.
	Question     string `json:"question,omitempty"`
	Answer       string `json:"answer"`
	QuestionWiki string `json:"questionWiki,omitempty"`
	AnswerWiki   string `json:"answerWiki"`
	// Cards are the card IDs of the keyforge-data dataset.
	Cards []string `json:"cards"`
	// Date is the day of the ruling as YYYY-MM-DD, or the date text of the
	// source when it is not a day.
	Date string `json:"date,omitempty"`
	// Source is the plain text of the sources; Sources are each source with
	// its link, if it has one.
	Source  string               `json:"source,omitempty"`
	Sources []rulings.SourceLink `json:"sources,omitempty"`
	// Mentions are the cards that the question or the answer names.
	Mentions []Mention `json:"mentions,omitempty"`
}

// Mention is a card that the text of a ruling names: its card ID and its
// title as the plain text has it.
type Mention struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// Build makes the file of the published rulings, with the card names in
// their text found by titles, the card titles by ID (nil finds none). The
// same rulings always give the same Rulings, so a reader can compare files.
func Build(list []rulings.Ruling, titles map[string]string, now time.Time) File {
	m := matcher(titles)

	// A source that cites a Codex record reads as its Archon Arcana citation.
	cites := make(map[string]string, len(list))
	for i := range list {
		cites[list[i].ID] = rulings.CiteRuling(
			list[i],
			func(id string) string { return titles[id] },
		)
	}

	cite := func(id string) (string, bool) {
		c, ok := cites[id]

		return c, ok
	}

	out := File{Version: Version, Generated: now.UTC(), Rulings: make([]Ruling, 0, len(list))}

	for i := range list {
		r := &list[i]
		if !rulings.FeedKind(r.Kind) {
			continue
		}

		v := r.Latest
		src := rulings.ResolveRecords(v.AASource, cite)
		f := Ruling{
			ID: r.ID, Kind: r.Kind, Authority: r.Authority,
			Question:     rulings.WithoutSetRefs(rulings.Plain(v.Question)),
			Answer:       rulings.WithoutSetRefs(rulings.Plain(v.Answer)),
			QuestionWiki: v.Question, AnswerWiki: v.Answer,
			Cards: v.Cards, Date: v.DateRaw, Source: rulings.Plain(src),
			Sources: rulings.SourceLinks(src),
		}

		if f.Cards == nil {
			f.Cards = []string{}
		}

		if v.RuledOn != nil {
			f.Date = v.RuledOn.Format(time.DateOnly)
		}

		f.Mentions = mentions(m, titles, v.Content, f.Question+"\n"+f.Answer)

		out.Rulings = append(out.Rulings, f)
	}

	return out
}

func matcher(titles map[string]string) *rulings.Matcher {
	cards := make(map[string]rulings.MatchCard, len(titles))
	for id, t := range titles {
		cards[id] = rulings.MatchCard{Title: t}
	}

	return rulings.NewMatcher(cards)
}

// mentions are the cards that a ruling names, by title. A title that the
// plain text has with other capitals, such as "anger" for Anger, is a word
// and not a name. Of the cards with one title, the card of the ruling
// comes first, then a card that is not an evil twin.
func mentions(
	m *rulings.Matcher,
	titles map[string]string,
	c rulings.Content,
	plain string,
) []Mention {
	byTitle := map[string]string{}

	for _, id := range m.Cards(rulings.RuleData{Text: c.Question + "\n" + c.Answer}) {
		t := titles[id]
		if t == "" || !strings.Contains(plain, t) {
			continue
		}

		if cur, ok := byTitle[t]; !ok || better(id, cur, c.Cards) {
			byTitle[t] = id
		}
	}

	out := make([]Mention, 0, len(byTitle))
	for t, id := range byTitle {
		out = append(out, Mention{ID: id, Title: t})
	}

	slices.SortFunc(out, func(a, b Mention) int { return strings.Compare(a.Title, b.Title) })

	if len(out) == 0 {
		return nil
	}

	return out
}

// better reports whether card a names a title better than card b.
func better(a, b string, own []string) bool {
	if ao, bo := slices.Contains(own, a), slices.Contains(own, b); ao != bo {
		return ao
	}

	if at, bt := strings.HasSuffix(a, "-eviltwin"), strings.HasSuffix(b, "-eviltwin"); at != bt {
		return bt
	}

	return a < b
}

// Source gives the published rulings.
type Source interface {
	Published(ctx context.Context) ([]rulings.Ruling, error)
}

// Sink stores the file.
type Sink interface {
	Put(ctx context.Context, data []byte) error
}

// Publisher writes the file when the published rulings change.
type Publisher struct {
	src   Source
	sink  Sink
	log   *slog.Logger
	every time.Duration
	kick  chan struct{}
	// titles gives the card titles by ID, or nil.
	titles func() map[string]string
	// listen gets each list of published rulings, or is nil.
	listen func([]rulings.Ruling)
	// last is the hash of the rulings of the last file that it wrote.
	last [sha256.Size]byte
}

// NewPublisher makes a publisher that checks the rulings every period and
// after each Kick. A nil sink writes no file.
func NewPublisher(src Source, sink Sink, every time.Duration, log *slog.Logger) *Publisher {
	return &Publisher{src: src, sink: sink, log: log, every: every, kick: make(chan struct{}, 1)}
}

// WithTitles sets the card titles by ID, to find the card names in the
// rulings.
func (p *Publisher) WithTitles(titles func() map[string]string) *Publisher {
	p.titles = titles

	return p
}

// WithListener sets a function that gets each list of the published
// rulings that a check reads, such as the glossary build.
func (p *Publisher) WithListener(f func([]rulings.Ruling)) *Publisher {
	p.listen = f

	return p
}

// Kick asks for a check soon. It does not block.
func (p *Publisher) Kick() {
	select {
	case p.kick <- struct{}{}:
	default:
	}
}

// Run checks the rulings at the start, every period and after each Kick,
// until ctx ends.
func (p *Publisher) Run(ctx context.Context) {
	t := time.NewTicker(p.every)
	defer t.Stop()

	for {
		if err := p.Publish(ctx); err != nil {
			p.log.Error("publish the rulings feed", "error", err)
		}

		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-p.kick:
		}
	}
}

// Publish writes the file if the published rulings changed since the last
// write.
func (p *Publisher) Publish(ctx context.Context) error {
	list, err := p.src.Published(ctx)
	if err != nil {
		return err
	}

	if p.listen != nil {
		p.listen(list)
	}

	// Without a sink, as in local work, the publisher only reads.
	if p.sink == nil {
		return nil
	}

	var titles map[string]string
	if p.titles != nil {
		titles = p.titles()
	}

	f := Build(list, titles, time.Now())

	body, err := json.Marshal(f.Rulings)
	if err != nil {
		return fmt.Errorf("encode the rulings: %w", err)
	}

	sum := sha256.Sum256(body)
	if sum == p.last {
		return nil
	}

	var buf bytes.Buffer

	enc := json.NewEncoder(&buf)
	if err := enc.Encode(f); err != nil {
		return fmt.Errorf("encode the feed: %w", err)
	}

	if err := p.sink.Put(ctx, buf.Bytes()); err != nil {
		return err
	}

	p.last = sum
	p.log.Info("published the rulings feed", "rulings", len(f.Rulings), "bytes", buf.Len())

	return nil
}
