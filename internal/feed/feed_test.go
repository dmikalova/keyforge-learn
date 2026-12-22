package feed

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

type fakeSource struct{ list *[]rulings.Ruling }

func (f fakeSource) Published(context.Context) ([]rulings.Ruling, error) { return *f.list, nil }

type fakeSink struct{ puts *[][]byte }

func (f fakeSink) Put(_ context.Context, data []byte) error {
	*f.puts = append(*f.puts, data)

	return nil
}

func ruling(answer string) rulings.Ruling {
	day := time.Date(2024, 3, 5, 0, 0, 0, 0, time.UTC)

	return rulings.Ruling{
		ID: "r1", Kind: rulings.KindFAQ, Authority: rulings.AuthorityMBR,
		Latest: rulings.Revision{Content: rulings.Content{
			Question: "Does [[Anger]] ready?", Answer: answer, RuledOn: &day,
			Cards: []string{"anger"},
		}},
	}
}

func TestBuild(t *testing.T) {
	f := Build([]rulings.Ruling{ruling("Yes, see [[Rule of Six|the rule]].")}, nil, time.Now())

	r := f.Rulings[0]
	if f.Version != Version || r.Question != "Does Anger ready?" ||
		r.Answer != "Yes, see the rule." ||
		r.AnswerWiki != "Yes, see [[Rule of Six|the rule]]." ||
		r.Date != "2024-03-05" ||
		len(r.Cards) != 1 ||
		r.Kind != "faq" {
		t.Errorf("ruling = %+v", r)
	}
}

func TestBuildSourcesAndSetRefs(t *testing.T) {
	r := ruling("Yes, [[Anger]] (CotA 323) readies.")
	r.Latest.AASource = "Rulebook•[https://x.example/34 Issue #34]"

	got := Build([]rulings.Ruling{r}, nil, time.Now()).Rulings[0]
	want := []rulings.SourceLink{
		{Title: "Rulebook"},
		{Title: "Issue #34", URL: "https://x.example/34"},
	}

	if got.Answer != "Yes, Anger readies." || !slices.Equal(got.Sources, want) ||
		got.AnswerWiki != r.Latest.Answer {
		t.Errorf("ruling = %+v", got)
	}
}

func TestBuildRecordSource(t *testing.T) {
	faq := ruling("Yes.")
	faq.ID, faq.Kind, faq.Latest.Cards = "8b7ec25c-cce8-4fa7-a2f3-42411dfa09dc", rulings.KindFAQ,
		[]string{"rt"}
	r := ruling("See the FAQ.")
	r.ID = "11111111-1111-1111-1111-111111111111"
	r.Latest.AASource = rulings.RecordSource(faq.ID, "old text")

	got := Build([]rulings.Ruling{faq, r}, map[string]string{"rt": "Reverse Time"}, time.Now())
	if src := got.Rulings[1].Source; src != "Reverse Time FAQ" {
		t.Errorf("source = %q, sources %+v", src, got.Rulings[1].Sources)
	}
}

func TestBuildMentions(t *testing.T) {
	titles := map[string]string{
		"anger": "Anger", "drecker": "Drecker", "drecker-eviltwin": "Drecker",
		"sacro-fiend": "Sacro-Fiend", "punch": "Punch",
	}

	r := ruling(
		"Yes. [[Drecker]] takes the damage after the armor of [[Sacro-Fiend|it]]. Drecker can punch.",
	)

	got := Build([]rulings.Ruling{r}, titles, time.Now()).Rulings[0].Mentions

	// Sacro-Fiend shows as "it", and "punch" is a word, not the card.
	want := []Mention{{ID: "anger", Title: "Anger"}, {ID: "drecker", Title: "Drecker"}}
	if !slices.Equal(got, want) {
		t.Errorf("mentions = %+v, want %+v", got, want)
	}

	r.Latest.Cards = []string{"drecker-eviltwin"}
	if got := Build([]rulings.Ruling{r}, titles, time.Now()).Rulings[0].Mentions; got[1].ID != "drecker-eviltwin" {
		t.Errorf("the card of the ruling does not come first: %+v", got)
	}

	if got := Build([]rulings.Ruling{r}, nil, time.Now()).Rulings[0].Mentions; got != nil {
		t.Errorf("mentions without titles = %+v", got)
	}
}

func TestPublisher(t *testing.T) {
	list := []rulings.Ruling{ruling("Yes.")}

	var puts [][]byte

	p := NewPublisher(fakeSource{&list}, fakeSink{&puts}, time.Hour, slog.New(slog.DiscardHandler))
	ctx := context.Background()

	for range 2 {
		if err := p.Publish(ctx); err != nil {
			t.Fatal(err)
		}
	}

	if len(puts) != 1 {
		t.Fatalf("puts = %d, want 1 for the same rulings", len(puts))
	}

	list[0].Latest.Answer = "No."
	if err := p.Publish(ctx); err != nil {
		t.Fatal(err)
	}

	var f File
	if err := json.Unmarshal(
		puts[len(puts)-1],
		&f,
	); err != nil || len(puts) != 2 ||
		f.Rulings[0].Answer != "No." {
		t.Errorf("puts = %d, file = %+v, %v", len(puts), f, err)
	}
}

func TestGCSPut(t *testing.T) {
	var meta map[string]string

	var data, auth string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			if r.Header.Get("Metadata-Flavor") != "Google" {
				http.Error(w, "no flavor", http.StatusForbidden)

				return
			}

			_, _ = io.WriteString(w, `{"access_token":"tok"}`)

			return
		}

		auth = r.Header.Get("Authorization")

		_, params, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		mr := multipart.NewReader(r.Body, params["boundary"])

		part, _ := mr.NextPart()
		_ = json.NewDecoder(part).Decode(&meta)

		part, _ = mr.NextPart()
		b, _ := io.ReadAll(part)
		data = string(b)
	}))
	defer srv.Close()

	g := GCS{Bucket: "b", UploadURL: srv.URL + "/upload", TokenURL: srv.URL + "/token"}
	if err := g.Put(context.Background(), []byte(`{"version":1}`)); err != nil {
		t.Fatal(err)
	}

	if auth != "Bearer tok" || meta["name"] != Path || meta["cacheControl"] != cacheControl ||
		!strings.Contains(data, `"version":1`) {
		t.Errorf("auth %q, meta %v, data %q", auth, meta, data)
	}
}

func TestPublisherGlossary(t *testing.T) {
	rule := ruling("Play it first.")
	rule.Kind = rulings.KindRule
	list := []rulings.Ruling{ruling("Yes."), rule}

	var heard []rulings.Ruling

	p := NewPublisher(fakeSource{&list}, nil, time.Hour, slog.New(slog.DiscardHandler)).
		WithListener(func(l []rulings.Ruling) { heard = l })
	if err := p.Publish(t.Context()); err != nil {
		t.Fatal(err)
	}

	if len(heard) != 2 {
		t.Errorf("listener got %d rulings, want 2", len(heard))
	}

	if f := Build(
		list,
		nil,
		time.Now(),
	); len(f.Rulings) != 1 ||
		f.Rulings[0].Kind != rulings.KindFAQ {
		t.Errorf("feed = %+v, want only the FAQ", f.Rulings)
	}
}
