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
	Date   string `json:"date,omitempty"`
	Source string `json:"source,omitempty"`
}

// Build makes the file of the published rulings. The same rulings always
// give the same Rulings, so a reader can compare files.
func Build(list []rulings.Ruling, now time.Time) File {
	out := File{Version: Version, Generated: now.UTC(), Rulings: make([]Ruling, 0, len(list))}

	for _, r := range list {
		v := r.Latest
		f := Ruling{
			ID: r.ID, Kind: r.Kind, Authority: r.Authority,
			Question: rulings.Plain(v.Question), Answer: rulings.Plain(v.Answer),
			QuestionWiki: v.Question, AnswerWiki: v.Answer,
			Cards: v.Cards, Date: v.DateRaw, Source: rulings.Plain(v.AASource),
		}

		if f.Cards == nil {
			f.Cards = []string{}
		}

		if v.RuledOn != nil {
			f.Date = v.RuledOn.Format(time.DateOnly)
		}

		out.Rulings = append(out.Rulings, f)
	}

	return out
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
	// last is the hash of the rulings of the last file that it wrote.
	last [sha256.Size]byte
}

// NewPublisher makes a publisher that checks the rulings every period and
// after each Kick.
func NewPublisher(src Source, sink Sink, every time.Duration, log *slog.Logger) *Publisher {
	return &Publisher{src: src, sink: sink, log: log, every: every, kick: make(chan struct{}, 1)}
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

	f := Build(list, time.Now())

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
