package rulings

import (
	"slices"
	"testing"
)

func TestWithPageBody(t *testing.T) {
	source := "{{SEO}}\n__NOTOC__\nA creature with '''Elusive''' is hard to hit.\n\n" +
		"[[Category:Glossary]]\n[[Category:Keyword]]\n"
	want := "{{SEO}}\n__NOTOC__\nThe first fight against it each turn deals no damage.\n\n" +
		"[[Category:Glossary]]\n[[Category:Keyword]]\n"

	if got := WithPageBody(
		source,
		" The first fight against it each turn deals no damage. ",
	); got != want {
		t.Errorf("WithPageBody =\n%q\nwant\n%q", got, want)
	}

	if got := WithPageBody("Plain text.", "New text."); got != "New text.\n" {
		t.Errorf("WithPageBody of a page without parts = %q", got)
	}
}

func TestGlossaryChanges(t *testing.T) {
	rule := func(id, key, title, answer string) Ruling {
		return Ruling{
			ID: id, Kind: KindRule, Status: StatusPublished, ImportKey: key,
			Latest: Revision{Content: Content{Question: title, Answer: answer}},
		}
	}
	draft := rule("4", PageGlossary+":Stun", "Stun", "Changed but not published.")
	draft.Status = StatusDraft

	list := []Ruling{
		rule("1", PageGlossary+":Elusive", "Elusive", "The rulebook text."),
		rule("2", PageGlossary+":Alpha", "Alpha", "Play it first."),
		rule("3", KeyKfcRule+":leaves-play", "Leaves Play", "It leaves play."),
		draft,
		rule("5", PageGlossary+":Taunt", "Taunt", "No saved page."),
		rule("6", KeyKfcRule+":attack", "Attack", "See [[Fight]]."),
	}
	pages := map[string]string{
		PageGlossary + ":Elusive": "{{SEO}}\nThe Archon Arcana text.\n[[Category:Glossary]]",
		PageGlossary + ":Alpha":   "{{SEO}}\nPlay it first.\n[[Category:Glossary]]",
		PageGlossary + ":Stun":    "{{SEO}}\nStun text.\n[[Category:Glossary]]",
	}

	got := GlossaryChanges(list, pages)

	var titles []string
	for _, c := range got {
		titles = append(titles, c.Title)
	}

	if !slices.Equal(titles, []string{"Elusive", "Leaves Play"}) {
		t.Fatalf("titles = %v, want the changed page, then the new one", titles)
	}

	if e := got[0]; e.New || e.Live != "The Archon Arcana text." ||
		e.Text != "{{SEO}}\nThe rulebook text.\n\n[[Category:Glossary]]\n" {
		t.Errorf("changed page = %+v", e)
	}

	if n := got[1]; !n.New || n.Text != "It leaves play.\n\n[[Category:Glossary]]\n" ||
		n.URL() != "https://www.archonarcana.com/wiki/Leaves_Play" {
		t.Errorf("new page = %+v", n)
	}
}
