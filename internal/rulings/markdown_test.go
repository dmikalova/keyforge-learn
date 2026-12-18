package rulings

import "testing"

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
