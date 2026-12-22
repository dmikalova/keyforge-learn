package rulings

import "testing"

func TestFileSource(t *testing.T) {
	t.Parallel()

	f, ok := FileSource("Positron Bolt clarification.jpg")
	if !ok || f.Name != "Positron Bolt clarification.jpg" || f.PDF ||
		f.Thumb != sourceFileBase+"Positron_Bolt_clarification.webp" || f.Full != f.Thumb ||
		f.AA != aaBase+"wiki/File:Positron_Bolt_clarification.jpg" {
		t.Errorf("image: %+v %v", f, ok)
	}

	f, ok = FileSource("[[:File:FFG_Rulings_16_December_2020.pdf]]")
	if !ok || !f.PDF || f.Full != sourceFileBase+"FFG_Rulings_16_December_2020.pdf" ||
		f.Thumb != sourceFileBase+"FFG_Rulings_16_December_2020.webp" {
		t.Errorf("PDF: %+v %v", f, ok)
	}

	if f, ok = FileSource("unknown shot.png"); !ok || f.Thumb != "" || f.Full != "" {
		t.Errorf("a file without a copy: %+v %v", f, ok)
	}

	for _, s := range []string{"[[Upgrades]]", "Reddit", "[[Self-referential text]]", "[https://x.example/a.png A]"} {
		if _, ok := FileSource(s); ok {
			t.Errorf("FileSource(%q) is a file", s)
		}
	}
}

func TestFileLinks(t *testing.T) {
	t.Parallel()

	in := "[[Self-referential text]]•Tentacus.jpg•[[:File:Image0.jpg]]"
	want := "[[Self-referential text]]•[[:File:Tentacus.jpg]]•[[:File:Image0.jpg]]"

	if got := FileLinks(in); got != want {
		t.Errorf("FileLinks = %q, want %q", got, want)
	}
}

func TestSourceMarkdown(t *testing.T) {
	t.Parallel()

	got := SourceMarkdown(
		"[[Upgrades]]•Tentacus.jpg•other shot.png",
		func(string) string { return "#up" },
	)
	want := "[Upgrades](#up) • [![Tentacus.jpg](" + sourceFileBase + "Tentacus.webp)](" +
		sourceFileBase + "Tentacus.webp) • [other shot.png](" + aaBase + "wiki/File:Other_shot.png)"

	if got != want {
		t.Errorf("SourceMarkdown =\n%q\nwant\n%q", got, want)
	}
}

func TestSameIgnoresFileLinks(t *testing.T) {
	t.Parallel()

	a := Content{AASource: "Tentacus.jpg"}
	b := Content{AASource: "[[:File:Tentacus.jpg]]"}

	if !a.Same(b) {
		t.Error("an import of the linked file name is a change")
	}

	if got := a.Wikitext(); got != b.Wikitext() {
		t.Errorf("the export does not link the file: %q", got)
	}
}

func TestSourceMarkdownPageLinks(t *testing.T) {
	t.Parallel()

	link := func(page string) string {
		if page == "Timing Chart" {
			return "#timing-chart"
		}

		return ""
	}
	got := SourceMarkdown(
		"[[Crucible_Cast#Episode_4|Crucible Cast 4]]•[[Timing_Chart#Forge|Forge]]",
		link,
	)
	want := "[Crucible Cast 4 ↗](" + aaBase + "wiki/Crucible_Cast#Episode_4) • [Forge](#timing-chart)"

	if got != want {
		t.Errorf("SourceMarkdown =\n%q\nwant\n%q", got, want)
	}
}
