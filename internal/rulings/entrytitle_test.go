package rulings

import (
	"context"
	"testing"
)

func TestCommentaryTitles(t *testing.T) {
	titles := map[string]string{
		"a": "Alpha", "b": "Beta", "c": "Gamma", "b-et": "Beta (Evil Twin)",
	}
	cardTitle := func(id string) string { return titles[id] }

	rule := func(id, term string) Ruling {
		return Ruling{ID: id, Kind: KindRule, Status: StatusPublished,
			Latest: Revision{Content: Content{Question: term}}}
	}
	comm := func(key, source, answer string, cards ...string) Ruling {
		return Ruling{ID: key, ImportKey: key, Kind: KindCommentary, Status: StatusPublished,
			Latest: Revision{Content: Content{AASource: source, Answer: answer, Cards: cards}}}
	}

	list := []Ruling{
		rule("r1", "Most Powerful"), rule("r2", "Ward"),
		comm("general", "[[Most Powerful]]", "Ties are all most powerful.", "a", "b", "c"),
		comm("one", "[[Ward]]", "Alpha gets a ward.", "a"),
		comm("twin", "[[Ward]]", "Ties.", "b", "b-et"),
		comm("names", "[[Ward]]", "When [[Beta]] is warded.", "a", "b"),
		comm("this", "[[Ward]]", "This card wards.", "a", "b"),
		comm("two", "[[Most Powerful]], [[Ward]]", "Ties.", "a", "b"),
		comm("none", "[[most_powerful|the rule]]", "Ties."),
		comm("record", "[[record:r2]]", "Wards stack.", "a", "c"),
		comm("other", "[[Some Page]]", "Ties.", "a", "b"),
	}
	set := comm("set", "[[Ward]]", "Ties.", "a", "b")
	set.EntryTitle = "Ward"
	list = append(list, set)

	got := map[string]string{}
	plan := CommentaryTitles(list, cardTitle)
	for i := range plan {
		got[plan[i].Ruling.ImportKey] = plan[i].Title
	}

	want := map[string]string{
		"general": "Most Powerful", "one": "", "twin": "", "names": "", "this": "",
		"two": "", "none": "Most Powerful", "record": "Ward",
	}

	if len(got) != len(want) {
		t.Errorf("plan = %v, want %v", got, want)
	}

	for k, w := range want {
		if g, ok := got[k]; !ok || g != w {
			t.Errorf("%s: title %q (in plan %v), want %q", k, g, ok, w)
		}
	}
}

func TestSetEntryTitle(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	if _, err := s.Import(
		ctx,
		[]Imported{imported("community-commentary:1", "Ties.")},
	); err != nil {
		t.Fatal(err)
	}

	list, err := s.List(ctx, Filter{})
	if err != nil {
		t.Fatal(err)
	}

	id := list[0].ID
	if err := s.SetEntryTitle(ctx, id, " Most Powerful "); err != nil {
		t.Fatal(err)
	}

	// The import keeps the title.
	if _, err := s.Import(
		ctx,
		[]Imported{imported("community-commentary:1", "Ties!")},
	); err != nil {
		t.Fatal(err)
	}

	ru, _, err := s.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}

	pub, err := s.Published(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if ru.EntryTitle != "Most Powerful" || len(pub) != 1 || pub[0].EntryTitle != "Most Powerful" {
		t.Errorf("entry title = %q, published %+v", ru.EntryTitle, pub)
	}
}

func TestPublishedErrata(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	im := imported(KeyErrata+":magda-the-rat", "> Elusive.")
	im.Kind = KindErrata

	if _, err := s.Import(ctx, []Imported{im}); err != nil {
		t.Fatal(err)
	}

	pub, err := s.Published(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if len(pub) != 1 || pub[0].Kind != KindErrata {
		t.Errorf("published = %+v", pub)
	}
}
