package rulings

import "testing"

func TestMarkdownQuote(t *testing.T) {
	in := "Should read:\n\n> Elusive.\n>\n> '''Play:''' Steal 2{{Aember}}. 3 > 2."
	want := "Should read:\n\n> Elusive.\n> \n> **Play:** Steal 2Æ. 3 &gt; 2.\n"

	if got := Markdown(in, func(string) string { return "" }); got != want {
		t.Errorf("Markdown =\n%q\nwant\n%q", got, want)
	}
}

func TestMarkdown(t *testing.T) {
	in := "Intro with [[Fight|fights]], [[Unknown Page]], [[Timing_Chart#Forge|Forge]] and " +
		"[https://example.com site].<br>Next <b>line</b> {{Aember}} {{SEO}}\n" +
		"==Steps==\n#One '''bold''' and ''it''\n##Nested\n*Bullet\n" +
		"[[File:x.png|thumb]]<div class=\"box-number\">2</div><script>x</script>\n[[Category:Glossary]]"
	link := func(page string) string {
		if page == "Fight" {
			return "#fight"
		}

		return ""
	}
	want := "Intro with [fights](#fight), Unknown Page, Forge and [site](https://example.com).\n" +
		"Next line Æ \n### Steps\n1. One **bold** and *it*\n   1. Nested\n- Bullet\nx\n"

	if got := Markdown(in, link); got != want {
		t.Errorf("Markdown =\n%q\nwant\n%q", got, want)
	}
}

func TestMarkdownTable(t *testing.T) {
	in := "Known:\n{| class=\"wikitable\"\n|+\n!Accolade\n!How\n!Example Deck\n|-\n" +
		"|Champion (Year)\n|Win the [[Fight|event]].\n|[https://example.com/d Deck A]\n|-\n" +
		"|style=\"x\" | Treasure || Prize\n|}\nAfter."
	link := func(string) string { return "#fight" }
	want := "Known:\n\n| Accolade | How | Example Deck |\n| --- | --- | --- |\n" +
		"| Champion (Year) | Win the [event](#fight). | [Deck A](https://example.com/d) |\n" +
		"| Treasure | Prize |  |\n\nAfter.\n"

	if got := Markdown(in, link); got != want {
		t.Errorf("Markdown =\n%q\nwant\n%q", got, want)
	}
}

func TestMarkdownFootnote(t *testing.T) {
	in := "A badge.<ref>https://keyforging.com/deck-accolades/</ref> More.<ref name=\"a\" />\n\n<references />"
	want := "A badge.[^nf5509cc30] More.\n\n[^nf5509cc30]: <https://keyforging.com/deck-accolades/>\n"

	if got := Markdown(in, func(string) string { return "" }); got != want {
		t.Errorf("Markdown =\n%q\nwant\n%q", got, want)
	}

	if got := Plain("A badge.<ref>Rulebook</ref>"); got != "A badge. (Rulebook)" {
		t.Errorf("Plain = %q", got)
	}
}
