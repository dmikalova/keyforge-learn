package rulings

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// testStore returns a store on LEARN_TEST_DATABASE_URL: the throwaway
// Postgres that TestMain starts in Docker (testdb), with db/schema.hcl
// applied. It empties the rulings before and after the test. Without Docker
// the test skips.
func testStore(t *testing.T) *Store {
	t.Helper()

	url := os.Getenv("LEARN_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("LEARN_TEST_DATABASE_URL is not set")
	}

	s, err := Open(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}

	empty := func() error {
		_, err := s.db.Exec(context.Background(),
			"DELETE FROM keyforge_learn.rulings; DELETE FROM keyforge_learn.discord_follows")
		return err
	}

	t.Cleanup(func() {
		if err := empty(); err != nil {
			t.Error(err)
		}

		s.Close()
	})

	if err := empty(); err != nil {
		t.Fatal(err)
	}

	return s
}

func imported(key, answer string, cards ...string) Imported {
	day := time.Date(2024, 3, 5, 0, 0, 0, 0, time.UTC)

	return Imported{
		ImportKey: key,
		Kind:      KindFAQ,
		Authority: AuthorityMBR,
		Status:    StatusPublished,
		Revision: Content{
			Question: "Q " + key,
			Answer:   answer,
			RuledOn:  &day,
			DateRaw:  "2024-03-05",
			Cards:    cards,
		},
	}
}

func TestStoreImport(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	first := []Imported{
		imported(KeyFAQ+":0", "Yes.", "anger-brobnar"),
		imported(KeyFAQ+":1", "No."),
		imported(KeyFAQ+":10", "Maybe.", "anger-brobnar", "bad-penny-shadows"),
	}

	st, err := s.Import(ctx, first)
	if err != nil {
		t.Fatal(err)
	}

	if st != (ImportStats{Added: 3}) {
		t.Fatalf("first import = %+v", st)
	}

	second := slices.Clone(first)
	second[1] = imported(KeyFAQ+":1", "No, never.")
	second[2] = imported(KeyFAQ+":10", "Maybe.", "anger-brobnar")
	second[2].Status = StatusWithdrawn

	if st, err = s.Import(ctx, second); err != nil || st != (ImportStats{Changed: 2, Same: 1}) {
		t.Fatalf("second import = %+v, %v", st, err)
	}

	all, err := s.List(ctx, Filter{})
	if err != nil {
		t.Fatal(err)
	}

	var keys []string
	for i := range all {
		r := &all[i]

		keys = append(keys, r.ImportKey)
	}

	if !slices.Equal(keys, []string{"mrb-faq:0", "mrb-faq:1", "mrb-faq:10"}) {
		t.Fatalf("order = %q", keys)
	}

	if r := all[1]; r.Revisions != 2 || r.Latest.Change != ChangeWording ||
		r.Latest.Answer != "No, never." {
		t.Fatalf("wording change = %+v", r)
	}

	if r := all[2]; r.Status != StatusWithdrawn || r.Latest.Change != ChangeMetadata ||
		!slices.Equal(r.Latest.Cards, []string{"anger-brobnar"}) {
		t.Fatalf("metadata change = %+v", r)
	}

	if d := all[0].Latest.RuledOn; d == nil || d.Format(time.DateOnly) != "2024-03-05" {
		t.Fatalf("ruled on = %v", d)
	}

	r, revs, err := s.Get(ctx, all[1].ID)
	if err != nil || r.ID != all[1].ID || len(revs) != 2 || revs[0].Number != 2 ||
		revs[1].Answer != "No." {
		t.Fatalf("get = %+v %+v %v", r, revs, err)
	}

	if _, _, err := s.Get(ctx, "nope"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("bad id err = %v", err)
	}

	if _, _, err := s.Get(
		ctx,
		"00000000-0000-0000-0000-000000000000",
	); !errors.Is(
		err,
		ErrNotFound,
	) {
		t.Fatalf("missing id err = %v", err)
	}
}

func TestStoreReviewStatusWins(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	if _, err := s.Import(ctx, []Imported{imported(KeyFAQ+":0", "Yes.")}); err != nil {
		t.Fatal(err)
	}

	if _, err := s.db.Exec(
		ctx,
		`UPDATE keyforge_learn.rulings SET status = 'in_review'`,
	); err != nil {
		t.Fatal(err)
	}

	im := imported(KeyFAQ+":0", "Yes.")
	im.Status = StatusWithdrawn

	if _, err := s.Import(ctx, []Imported{im}); err != nil {
		t.Fatal(err)
	}

	all, err := s.List(ctx, Filter{})
	if err != nil || all[0].Status != StatusInReview {
		t.Fatalf("status = %+v, %v", all, err)
	}
}

func TestStoreAAChangeWinsOverReview(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	if _, err := s.Import(ctx, []Imported{imported(KeyFAQ+":0", "Yes.")}); err != nil {
		t.Fatal(err)
	}

	all, err := s.List(ctx, Filter{})
	if err != nil {
		t.Fatal(err)
	}

	rv := Reviewer{ID: "u1", Name: "Judge", Judge: true}
	if err := s.Revise(
		ctx,
		all[0].ID,
		1,
		rv,
		Wording{Question: all[0].Latest.Question, Answer: "Yes, always.", Note: ""},
	); err != nil {
		t.Fatal(err)
	}

	if _, err := s.Import(ctx, []Imported{imported(KeyFAQ+":0", "No.")}); err != nil {
		t.Fatal(err)
	}

	all, err = s.List(ctx, Filter{})
	if err != nil || all[0].Status != StatusPublished || all[0].Latest.Answer != "No." {
		t.Fatalf("ruling = %+v, %v", all, err)
	}
}

func TestStoreList(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	commentary := imported(KeyCommentary+":0", "A 100% note_x.")
	commentary.Kind, commentary.Authority = KindCommentary, AuthorityCommunity

	ours := imported(KeyGlossary+":leaves-play", "It leaves play.")
	ours.Kind, ours.Authority = KindRule, AuthorityMBR

	see := imported(KeyGlossary+":attack", "See [[Fight|Fight]].")
	see.Kind, see.Authority = KindRule, AuthorityMBR

	_, err := s.Import(ctx, []Imported{
		imported(KeyFAQ+":0", "Yes.", "anger-brobnar"),
		imported(KeyFAQ+":1", "No."),
		commentary,
		ours,
		see,
	})
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		f    Filter
		want []string
	}{
		{Filter{Kind: KindCommentary}, []string{"community-commentary:0"}},
		{Filter{Cards: []string{"x", "anger-brobnar"}}, []string{"mrb-faq:0"}},
		{Filter{Unmatched: true, Kind: KindFAQ}, []string{"mrb-faq:1"}},
		{Filter{NotOnAA: true}, []string{"mrb-glossary:leaves-play"}},
		{Filter{Text: "100%"}, []string{"community-commentary:0"}},
		{Filter{Text: "e_x"}, []string{"community-commentary:0"}},
		{Filter{Text: "%"}, []string{"community-commentary:0"}},
		{Filter{Text: "MRB-FAQ:1"}, []string{"mrb-faq:1"}},
		{Filter{Text: "mrb-glossary:leaves play"}, []string{"mrb-glossary:leaves-play"}},
		{Filter{Status: StatusWithdrawn}, nil},
	}

	for _, tc := range cases {
		got, err := s.List(ctx, tc.f)
		if err != nil {
			t.Fatal(err)
		}

		var keys []string
		for i := range got {
			r := &got[i]

			keys = append(keys, r.ImportKey)
		}

		if !slices.Equal(keys, tc.want) {
			t.Errorf("%+v = %q, want %q", tc.f, keys, tc.want)
		}
	}

	counts, err := s.Counts(ctx)
	if err != nil || counts[KindFAQ][StatusPublished] != 2 ||
		counts[KindCommentary][StatusPublished] != 1 {
		t.Fatalf("counts = %v, %v", counts, err)
	}
}

func TestSavePage(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	t.Cleanup(func() {
		_, _ = s.db.Exec(
			context.Background(),
			"DELETE FROM keyforge_learn.aa_pages WHERE page LIKE 'aa-test%'",
		)
	})

	if err := s.SavePage(ctx, "aa-test", "one"); err != nil {
		t.Fatal(err)
	}

	if err := s.SavePage(ctx, "aa-test", "two"); err != nil {
		t.Fatal(err)
	}

	if src, at, err := s.Page(ctx, "aa-test"); err != nil || src != "two" || at.IsZero() {
		t.Fatalf("page = %q, %v, %v", src, at, err)
	}

	if _, _, err := s.Page(ctx, "aa-none"); !errors.Is(err, ErrNoPage) {
		t.Fatalf("missing page: %v", err)
	}

	if err := s.SavePage(ctx, "aa-test:Elusive", "three"); err != nil {
		t.Fatal(err)
	}

	pages, err := s.Pages(ctx, "aa-test:")
	if err != nil || len(pages) != 1 || pages["aa-test:Elusive"] != "three" {
		t.Fatalf("pages = %v, %v", pages, err)
	}
}

func TestSyncPage(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	t.Cleanup(func() {
		_, _ = s.db.Exec(
			context.Background(),
			"DELETE FROM keyforge_learn.aa_pages WHERE page = 'aa-faq'",
		)
	})

	block := func(text string) string { return "==FAQ==\n{{RuleData\n|RulesText=" + text + "\n}}\n" }
	old := block("A?//1.") + block("B?//2.") + block("C?//3.")

	if err := s.SyncPage(ctx, PageFAQ, old); err != nil {
		t.Fatal(err)
	}

	if _, err := s.Import(ctx, []Imported{
		imported("mrb-faq:0", "1."), imported("mrb-faq:1", "2."), imported("mrb-faq:2", "3."),
	}); err != nil {
		t.Fatal(err)
	}

	// Archon Arcana removed B and added X before A.
	if err := s.SyncPage(
		ctx,
		PageFAQ,
		block("X?//9.")+block("A?//1.")+block("C?//3."),
	); err != nil {
		t.Fatal(err)
	}

	list, err := s.List(ctx, Filter{})
	if err != nil {
		t.Fatal(err)
	}

	keys := map[string]string{}
	for i := range list {
		r := &list[i]

		keys[r.Latest.Answer] = r.ImportKey
	}

	if keys["1."] != "mrb-faq:1" || keys["3."] != "mrb-faq:2" ||
		!strings.HasPrefix(keys["2."], "mrb-faq:gone:") {
		t.Errorf("keys = %v", keys)
	}

	if src, _, _ := s.Page(ctx, PageFAQ); !strings.HasPrefix(src, block("X?//9.")) {
		t.Errorf("source = %q", src)
	}
}
