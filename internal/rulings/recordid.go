package rulings

import "strings"

// recordPrefixes are the record ID prefixes that the Codex shows, by kind.
var recordPrefixes = map[string]string{
	KindRule:       "mrb-glossary",
	KindErrata:     "mrb-errata",
	KindFAQ:        "mrb-faq",
	KindCommentary: "community-commentary",
	KindRuling:     "ffg-ruling",
	KindQuick:      "getting-started",
	KindTiming:     "timing-chart",
}

// importPages are the import key prefixes that a record ID renames. A
// proposal sheet key, such as sheet:12, stays.
var importPages = map[string]bool{
	PageGlossary: true, KeyKfcRule: true, KeyKfcQuick: true, KeyMBRErrata: true,
	PageFAQ: true, PageCommentary: true, PageFFG: true,
}

// RecordID is the ID that the Codex shows for a record: the import key with
// the name of the kind in the place of its source page, such as
// mrb-glossary:Ward for aa-glossary:Ward. The import key stays the same in
// the database, because the import and the export match the Archon Arcana
// blocks by it.
func RecordID(kind, importKey string) string {
	page, rest, ok := strings.Cut(importKey, ":")
	if !ok || !importPages[page] || recordPrefixes[kind] == "" {
		return importKey
	}

	return recordPrefixes[kind] + ":" + rest
}
