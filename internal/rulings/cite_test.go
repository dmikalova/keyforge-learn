package rulings

import (
	"context"
	"testing"
)

func TestRecordSource(t *testing.T) {
	const id = "8b7ec25c-cce8-4fa7-a2f3-42411dfa09dc"

	w := RecordSource(id, "[[Reverse Time]] FAQ | x")
	if w != "[[record:"+id+"|Reverse Time FAQ / x]]" {
		t.Errorf("RecordSource = %q", w)
	}

	src := w + "•[[Most Powerful]]"
	if got := RecordIDs(src); len(got) != 1 || got[0] != id {
		t.Errorf("RecordIDs = %v", got)
	}

	cite := func(string) (string, bool) { return "[[Reverse Time]] FAQ", true }
	if got := ResolveRecords(src, cite); got != "[[Reverse Time]] FAQ•[[Most Powerful]]" {
		t.Errorf("ResolveRecords = %q", got)
	}

	if got := ResolveRecords(src, nil); got != "Reverse Time FAQ / x•[[Most Powerful]]" {
		t.Errorf("ResolveRecords without the record = %q", got)
	}

	refs := SourceRefs(src)
	if len(refs) != 2 || refs[0].Page != RecordPrefix+id || refs[0].Text != "Reverse Time FAQ / x" {
		t.Errorf("SourceRefs = %+v", refs)
	}
}

func TestRecordSourceRoundTrip(t *testing.T) {
	s := testStore(t)
	s.WithCardTitles(func(id string) string {
		if id == "reversetime" {
			return "Reverse Time"
		}

		return ""
	})

	ctx := context.Background()

	if _, err := s.Import(
		ctx,
		[]Imported{imported("mrb-faq:1", "Yes.", "reversetime")},
	); err != nil {
		t.Fatal(err)
	}

	list, err := s.List(ctx, Filter{})
	if err != nil {
		t.Fatal(err)
	}

	faq := list[0].ID
	token := RecordSource(faq, "Reverse Time FAQ")

	com := imported("community-commentary:2", "See the FAQ.")
	com.Kind, com.Revision.AASource = KindCommentary, token

	if _, err := s.Import(ctx, []Imported{com}); err != nil {
		t.Fatal(err)
	}

	list, err = s.List(ctx, Filter{Kind: KindCommentary})
	if err != nil {
		t.Fatal(err)
	}

	resolved, err := s.ResolveSources(ctx, list)
	if err != nil {
		t.Fatal(err)
	}

	if got := resolved[0].Latest.AASource; got != "[[Reverse Time]] FAQ" {
		t.Errorf("export source = %q", got)
	}

	if list[0].Latest.AASource != token {
		t.Errorf("ResolveSources changed the list: %q", list[0].Latest.AASource)
	}

	// Archon Arcana has the citation that the export wrote: no change.
	back := com
	back.Revision.AASource = "[[Reverse Time]] FAQ"

	st, err := s.Import(ctx, []Imported{back})
	if err != nil {
		t.Fatal(err)
	}

	ru, revs, err := s.Get(ctx, list[0].ID)
	if err != nil {
		t.Fatal(err)
	}

	if st.Changed != 0 || len(revs) != 1 || ru.Latest.AASource != token {
		t.Errorf("import of the citation: %+v, %d revisions, source %q", st, len(revs),
			ru.Latest.AASource)
	}

	// A new source on Archon Arcana wins.
	back.Revision.AASource = "[[Reverse Time]] FAQ•Reddit"
	if _, err := s.Import(ctx, []Imported{back}); err != nil {
		t.Fatal(err)
	}

	if ru, _, _ := s.Get(ctx, list[0].ID); ru.Latest.AASource != back.Revision.AASource {
		t.Errorf("import of a new source: %q", ru.Latest.AASource)
	}
}
