package rulings

import (
	"path"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	kfui "github.com/dmikalova/keyforge-ui"
)

// sourceFile is the hashed bucket address of a copy of an Archon Arcana
// source file (keyforge-data assets/art/rulings, ADR 0016).
func sourceFile(name string) string { return kfui.ArtURL("rulings/" + name) }

// fileName is a source that is the name of a file, as Archon Arcana writes
// a screenshot or a PDF in RulesSource.
var fileName = regexp.MustCompile(`(?i)^[^\[\]|{}<>]+\.(png|jpe?g|gif|webp|pdf)$`)

// sourceFiles are the Archon Arcana files that the bucket has a copy of,
// by their Archon Arcana names. A new file needs a copy in keyforge-data
// first, and then a line here.
var sourceFiles = map[string]bool{
	"Active_Player_Makes_All_Decisions.png":         true,
	"Blaster_Clarification_23-November-2020png.png": true,
	"Destroyedforallcardtypes.png":                  true,
	"DustImpBiomatrixBackup.jpg":                    true,
	"EnocounterSuitFAQUpdate.png":                   true,
	"ExterminateExterminate2.png":                   true,
	"FFG_Rulings_16_December_2020.pdf":              true,
	"GrommidConstantAbility.jpg":                    true,
	"Image0.jpg":                                    true,
	"Image1.jpg":                                    true,
	"Image2.jpg":                                    true,
	"Magda_email_question.png":                      true,
	"Magda_email_response.png":                      true,
	"Palestarclarification.jpg":                     true,
	"Positron_Bolt_clarification.jpg":               true,
	"SSSDinteraction.png":                           true,
	"Screenshot_2019-10-15_at_07.44.46.png":         true,
	"Screenshot_2019-10-25_at_08.45.32.png":         true,
	"Shadowselfpoison.png":                          true,
	"Spartasaur_Ruling_19_April_2021.png":           true,
	"Tentacus.jpg":                                  true,
	"TideAbilityMultipleUses.png":                   true,
	"Ward-enrage_clarification.jpg":                 true,
}

// SourceFile is a source that is a file on Archon Arcana, such as the
// screenshot of an email.
type SourceFile struct {
	// Name is the file name as the source writes it.
	Name string
	// AA is the address of the file page on Archon Arcana.
	AA string
	// Thumb is the address of the image copy, and Full the address that a
	// click opens: the image, or the PDF. Both are empty for a file without
	// a copy.
	Thumb, Full string
	PDF         bool
}

// FileSource reads one source of RulesSource as a file: a bare file name
// such as "Tentacus.jpg", or a link such as [[:File:Tentacus.jpg]].
func FileSource(part string) (SourceFile, bool) {
	name := strings.TrimSpace(part)

	if m := wikiLink.FindStringSubmatch(name); m != nil && m[0] == name {
		page := strings.TrimPrefix(strings.TrimSpace(m[1]), ":")

		prefix, file, ok := strings.Cut(page, ":")
		if !ok || !strings.EqualFold(prefix, "File") {
			return SourceFile{}, false
		}

		name = strings.TrimSpace(file)
	}

	if !fileName.MatchString(name) {
		return SourceFile{}, false
	}

	aa := aaFileName(name)
	f := SourceFile{Name: name, AA: WikiURL("File:" + aa)}

	if sourceFiles[aa] {
		f.PDF = strings.EqualFold(path.Ext(aa), ".pdf")
		f.Thumb = sourceFile(strings.TrimSuffix(aa, path.Ext(aa)) + ".webp")
		f.Full = f.Thumb

		if f.PDF {
			f.Full = sourceFile(aa)
		}
	}

	return f, true
}

// aaFileName is the name of a file as MediaWiki keeps it: underscores for
// the spaces, and a capital first letter.
func aaFileName(name string) string {
	name = strings.ReplaceAll(name, " ", "_")
	r, n := utf8.DecodeRuneInString(name)

	return string(unicode.ToUpper(r)) + name[n:]
}

// FileLinks writes each bare file name of RulesSource as a link to its
// file page, such as [[:File:Tentacus.jpg]], so that the Archon Arcana
// page links the file.
func FileLinks(wiki string) string {
	for _, p := range splitSources(wiki) {
		if f, ok := FileSource(p); ok && !strings.HasPrefix(p, "[[") {
			wiki = strings.Replace(wiki, p, "[[:File:"+f.Name+"]]", 1)
		}
	}

	return wiki
}

// SourceMarkdown writes RulesSource as Markdown, as Markdown does, but a
// file with a copy becomes a thumbnail that links the full file, and a
// file without a copy links its Archon Arcana page. A link to a page that
// has no Codex record links the Archon Arcana page, such as an episode of
// Crucible Cast.
func SourceMarkdown(wiki string, link func(page string) string) string {
	parts := splitSources(wiki)
	out := make([]string, 0, len(parts))

	for _, p := range parts {
		f, ok := FileSource(p)

		switch {
		case ok && f.Thumb != "":
			out = append(out, "[!["+f.Name+"]("+f.Thumb+")]("+f.Full+")")
		case ok:
			out = append(out, "["+f.Name+"]("+f.AA+")")
		case pageLink(p):
			out = append(out, sourcePageLink(p, link))
		default:
			if s := strings.TrimSpace(Markdown(p, link)); s != "" {
				out = append(out, s)
			}
		}
	}

	return strings.Join(out, " • ")
}

// pageLink reports whether a source is one wiki link to a page.
func pageLink(p string) bool {
	m := wikiLink.FindStringSubmatch(p)

	return m != nil && m[0] == p && !strings.HasPrefix(m[1], RecordPrefix)
}

// sourcePageLink writes a wiki link source as a Markdown link: to the Codex
// target that link gives for the page, or else to Archon Arcana.
func sourcePageLink(p string, link func(page string) string) string {
	m := wikiLink.FindStringSubmatch(p)
	target := strings.TrimSpace(m[1])
	text := strings.TrimSpace(m[2])

	page, _, _ := strings.Cut(target, "#")
	if text == "" {
		text = strings.ReplaceAll(target, "_", " ")
	}

	if to := link(strings.ReplaceAll(page, "_", " ")); to != "" {
		return "[" + text + "](" + to + ")"
	}

	return "[" + text + " ↗\ufe0e](" + PageURL(target) + ")"
}
