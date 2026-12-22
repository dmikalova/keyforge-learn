package rulings

import (
	"strconv"
	"strings"
)

// The record prefixes: the import key of a record is its prefix and its
// place in the source, such as mrb-faq:12 or mrb-glossary:Ward. The Codex
// shows the import key as the record ID.
const (
	KeyGlossary   = "mrb-glossary"
	KeyErrata     = "mrb-errata"
	KeyFAQ        = "mrb-faq"
	KeyCommentary = "community-commentary"
	KeyRuling     = "ffg-ruling"
	KeyQuick      = "getting-started"
	KeyTiming     = "timing-chart"
)

// The import key prefixes before the record prefixes. Only RecordID reads
// them, for the migration of the keys.
const (
	legacyKfcRule  = "kfc-rule"
	legacyKfcQuick = "kfc-quick"
	legacyErrata   = "mbr-errata"
)

// legacyPrefixes maps each import key prefix before the record prefixes to
// its record prefix. A proposal sheet key, such as sheet:12, stays.
var legacyPrefixes = map[string]string{
	PageGlossary:   KeyGlossary,
	legacyKfcRule:  KeyGlossary,
	legacyKfcQuick: KeyQuick,
	legacyErrata:   KeyErrata,
	PageFAQ:        KeyFAQ,
	PageCommentary: KeyCommentary,
	PageFFG:        KeyRuling,
}

// RecordID maps an import key from before the record prefixes to its record
// ID, such as mrb-glossary:Ward for aa-glossary:Ward. It maps by the source
// page, not by the kind, so that a block of an Archon Arcana page keeps the
// prefix of its page. It returns any other key as it is.
func RecordID(importKey string) string {
	page, rest, ok := strings.Cut(importKey, ":")
	if !ok || legacyPrefixes[page] == "" {
		return importKey
	}

	if page == PageGlossary && rest == TimingChart {
		return KeyTiming + ":" + rest
	}

	return legacyPrefixes[page] + ":" + rest
}

// GlossaryRecord is the record key of an Archon Arcana glossary page.
func GlossaryRecord(title string) string {
	if title == TimingChart {
		return KeyTiming + ":" + title
	}

	return KeyGlossary + ":" + title
}

// AAKey is the Archon Arcana key of a record key: the key of its block on a
// ruling page, such as aa-faq:12, or of its glossary page, such as
// aa-glossary:Ward. It returns any other key as it is.
func AAKey(recordKey string) string {
	prefix, rest, ok := strings.Cut(recordKey, ":")
	if !ok {
		return recordKey
	}

	if prefix == KeyGlossary || prefix == KeyTiming {
		return PageGlossary + ":" + rest
	}

	if p, ok := PageByRecord(prefix); ok {
		return p.Key + ":" + rest
	}

	return recordKey
}

// FromAAKey is the record key of an Archon Arcana key: the inverse of AAKey.
func FromAAKey(aaKey string) string {
	page, rest, ok := strings.Cut(aaKey, ":")
	if !ok {
		return aaKey
	}

	if page == PageGlossary {
		return GlossaryRecord(rest)
	}

	if p, ok := PageByKey(page); ok {
		return p.Record + ":" + rest
	}

	return aaKey
}

// aaLinked is the SQL test that the import key of the rulings row r is a
// key of an Archon Arcana block: a numbered block of a ruling page, or a
// glossary page that the store saved. A rulebook rule without a page has a
// glossary key and no saved page.
const aaLinked = `(r.import_key ~ '^(` + KeyFAQ + `|` + KeyCommentary + `|` + KeyRuling +
	`):[0-9]+$'
	OR (r.import_key ~ '^(` + KeyGlossary + `|` + KeyTiming + `):'
	    AND EXISTS (SELECT 1 FROM keyforge_learn.aa_pages p
	                WHERE p.page = '` + PageGlossary + `:' || substr(r.import_key, strpos(r.import_key, ':') + 1))))`

// importedRevision is the SQL test that a revision with no author of the
// rulings row r is published: an import of a source wrote it. A proposal
// sheet row is a draft.
const importedRevision = `(r.import_key IS NOT NULL AND r.import_key NOT LIKE '` +
	PageSheet + `:%')`

// approvedRevision is the SQL test that the review published the revision
// rev (a ruling_revisions row): JudgeApprovals judge approvals, or an
// editor approval from before the judges published.
func approvedRevision(rev string) string {
	return `((SELECT count(*) FROM keyforge_learn.ruling_reviews w
	          WHERE w.ruling_id = ` + rev + `.ruling_id AND w.revision = ` + rev + `.number
	            AND w.role = 'judge' AND w.verdict = 'approve') >= ` + strconv.Itoa(JudgeApprovals) + `
	  OR EXISTS (SELECT 1 FROM keyforge_learn.ruling_reviews w
	             WHERE w.ruling_id = ` + rev + `.ruling_id AND w.revision = ` + rev + `.number
	               AND w.role = 'editor' AND w.verdict = 'approve'))`
}
