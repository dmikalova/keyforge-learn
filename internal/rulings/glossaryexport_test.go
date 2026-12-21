package rulings

import (
	"errors"
	"slices"
	"strings"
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

// TestGlossaryChangesSection checks a rule that is a labeled section of
// another page: the change is the section text, and the editor is the
// editor of that page.
func TestGlossaryChangesSection(t *testing.T) {
	page := GlossaryPage{
		Title:   "Forge",
		Text:    "{{#lst:Rules|forge}}\n\n[[Category:Glossary]]",
		Section: &PageSection{Page: "Rules", Name: "forge", Text: "\nForge a key.\n"},
	}
	if b := page.Body(); b != "Forge a key." {
		t.Fatalf("body = %q", b)
	}

	pages := map[string]string{
		PageGlossary + ":Forge":      page.Text,
		SectionKey("Rules", "forge"): page.Section.Text,
	}
	rule := func(answer string) Ruling {
		return Ruling{
			ID: "1", Kind: KindRule, Status: StatusPublished, ImportKey: PageGlossary + ":Forge",
			Latest: Revision{Content: Content{Question: "Forge", Answer: answer}},
		}
	}

	if got := GlossaryChanges([]Ruling{rule("Forge a key.")}, pages); len(got) != 0 {
		t.Errorf("an unchanged section = %+v", got)
	}

	got := GlossaryChanges([]Ruling{rule("Forge one key.")}, pages)
	if len(got) != 1 || got[0].Text != "Forge one key." || got[0].Live != "Forge a key." ||
		got[0].SectionName != "forge" ||
		got[0].EditURL() != (AAPage{Title: "Rules"}).EditURL() {
		t.Errorf("a changed section = %+v", got)
	}
}

func TestGlossaryChangeApply(t *testing.T) {
	page := GlossaryChange{Title: "Elusive", Live: "Old body.", Ours: "New body."}

	// The save writes over the live text, whatever the import had.
	got, err := page.Apply("Edited.\n\n[[Category:Glossary]]\n")
	if err != nil || !strings.Contains(got, "New body.") || strings.Contains(got, "Edited.") ||
		!strings.Contains(got, "[[Category:Glossary]]") {
		t.Errorf("page = %q, %v", got, err)
	}

	if lt := page.LiveText("Edited.\n\n[[Category:Glossary]]\n"); lt != "Edited." {
		t.Errorf("live text = %q", lt)
	}

	sec := GlossaryChange{
		Title: "Forge", Live: "Old forge.", Ours: "New forge.",
		SectionPage: "Rules", SectionName: "forge",
	}
	live := "Intro.\n<section begin=forge />\nOld forge.\n<section end=forge />\nRest."

	got, err = sec.Apply(live)
	if err != nil ||
		got != "Intro.\n<section begin=forge />\nNew forge.\n<section end=forge />\nRest." {
		t.Errorf("section = %q, %v", got, err)
	}

	if _, err := sec.Apply("No section."); !errors.Is(err, ErrLiveChanged) {
		t.Errorf("a gone section: %v", err)
	}

	if sec.SavedKey() != SectionKey("Rules", "forge") || sec.EditTitle() != "Rules" ||
		sec.LiveText(live) != "Old forge." {
		t.Errorf("keys = %s %s %q", sec.SavedKey(), sec.EditTitle(), sec.LiveText(live))
	}

	nw := GlossaryChange{Title: "Pip", New: true, Text: "Pip.\n"}
	if got, err := nw.Apply(""); err != nil || got != "Pip.\n" {
		t.Errorf("new = %q, %v", got, err)
	}

	if _, err := nw.Apply("Somebody made it."); !errors.Is(err, ErrLiveChanged) {
		t.Errorf("new page that exists: %v", err)
	}

	if !SameWords("Archon Power\nreference card.", "Archon Power reference  card.") ||
		SameWords("a b", "a c") {
		t.Error("SameWords")
	}
}
