package rulings

import (
	"regexp"
	"slices"
	"strings"
)

// recordLink is a source that cites a Codex record by its ID, with the text
// to show when the record is gone: [[record:<id>|<text>]].
var recordLink = regexp.MustCompile(
	`\[\[record:([0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})` +
		`(?:\|([^\]]*))?\]\]`)

// RecordPrefix starts the page of a source link that cites a Codex record.
const RecordPrefix = "record:"

// RecordSource is the source that cites the Codex record id. Each reader
// turns it into a link of its own: the review page, the glossary entry, or
// the source on Archon Arcana.
func RecordSource(id, text string) string {
	text = strings.NewReplacer("[", "(", "]", ")", "|", "/", "•", " ").Replace(Plain(text))

	return "[[" + RecordPrefix + id + "|" + strings.TrimSpace(text) + "]]"
}

// RecordIDs are the IDs of the Codex records that a RulesSource cites.
func RecordIDs(wiki string) []string {
	var out []string

	for _, m := range recordLink.FindAllStringSubmatch(wiki, -1) {
		if id := strings.ToLower(m[1]); !slices.Contains(out, id) {
			out = append(out, id)
		}
	}

	return out
}

// ResolveRecords replaces each Codex record link of a RulesSource with the
// wikitext of cite, or with its own text when cite does not know the
// record.
func ResolveRecords(wiki string, cite func(id string) (string, bool)) string {
	if !strings.Contains(wiki, "[["+RecordPrefix) {
		return wiki
	}

	return recordLink.ReplaceAllStringFunc(wiki, func(s string) string {
		m := recordLink.FindStringSubmatch(s)
		if cite != nil {
			if w, ok := cite(strings.ToLower(m[1])); ok {
				return w
			}
		}

		return m[2]
	})
}

// CardPageName is the Archon Arcana page of a card: an evil twin has its
// own page.
func CardPageName(id, title string) string {
	if strings.HasSuffix(id, "-eviltwin") {
		return title + " (Evil Twin)"
	}

	return title
}

// citeLen is the most characters of a question in a cited source.
const citeLen = 80

// Cite is the RulesSource wikitext that cites a ruling as Archon Arcana
// shows it: the page of a rule, or the card pages and the kind of a FAQ, a
// ruling or a commentary, such as "[[Nexus]] / [[Badger]] FAQ". pages are
// the Archon Arcana pages of its cards.
func Cite(kind, question string, pages []string) string {
	q := strings.Join(strings.Fields(question), " ")

	switch kind {
	case KindRule, KindTiming:
		if q != "" {
			return "[[" + q + "]]"
		}
	case KindFAQ, KindRuling, KindCommentary:
		var links []string

		for _, p := range pages {
			if l := "[[" + p + "]]"; !slices.Contains(links, l) {
				links = append(links, l)
			}
		}

		if len(links) > 0 {
			return strings.Join(links, " / ") + " " + AAKindLabel(kind)
		}
	}

	if t := []rune(q); len(t) > citeLen {
		q = string(t[:citeLen]) + "…"
	}

	if q == "" {
		return AAKindLabel(kind)
	}

	return AAKindLabel(kind) + ": " + q
}

// CiteRuling is Cite for a ruling. cardTitle gives the title of a card ID.
func CiteRuling(r Ruling, cardTitle func(id string) string) string {
	var pages []string

	for _, id := range r.Latest.Cards {
		if cardTitle == nil {
			break
		}

		if t := cardTitle(id); t != "" {
			pages = append(pages, CardPageName(id, t))
		}
	}

	return Cite(r.Kind, r.Latest.Question, pages)
}

// AAKindLabel is the name of a kind in a source as Archon Arcana writes it,
// such as "FAQ". The Codex names of the kinds can differ.
func AAKindLabel(k string) string {
	switch k {
	case KindFAQ:
		return "FAQ"
	case KindRule:
		return "Rule"
	case KindQuick:
		return "Quick answer"
	case KindCommentary:
		return "Commentary"
	case KindTiming:
		return "Timing chart"
	case KindRuling:
		return "FFG Ruling"
	case KindErrata:
		return "Errata"
	case KindOpen:
		return "Open question"
	}

	return k
}
