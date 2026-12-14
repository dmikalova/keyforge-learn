package rulings

import (
	"regexp"
	"strings"
)

// cargoWhere finds the where clause of a {{#cargo_query:}} in RulesPages.
var cargoWhere = regexp.MustCompile(`(?s)\{\{#cargo_query:.*?\|\s*where\s*=([^|]*)\|`)

// CargoWhere returns the where clause of a card query in RulesPages, or ""
// if RulesPages has no query.
func CargoWhere(pages string) string {
	m := cargoWhere.FindStringSubmatch(pages)
	if m == nil {
		return ""
	}

	return strings.TrimSpace(m[1])
}

// cardFilter is a parsed where clause of a CardData query.
type cardFilter func(c MatchCard) bool

// parseWhere parses the subset of SQL that the Archon Arcana card queries
// use: CardData.Name, Text and Type with LIKE, NOT LIKE and =, joined by
// AND, OR and parentheses. AND binds tighter than OR. It returns false for
// any other clause, so an unknown query matches no card.
func parseWhere(src string) (cardFilter, bool) {
	p := &whereParser{toks: whereTokens(src)}

	f, ok := p.or()
	if !ok || p.i != len(p.toks) {
		return nil, false
	}

	return f, true
}

type whereParser struct {
	toks []string
	i    int
}

func (p *whereParser) peek() string {
	if p.i < len(p.toks) {
		return p.toks[p.i]
	}

	return ""
}

func (p *whereParser) next() string {
	t := p.peek()
	p.i++

	return t
}

func (p *whereParser) or() (cardFilter, bool) {
	left, ok := p.and()
	for ok && strings.EqualFold(p.peek(), "OR") {
		p.next()

		var right cardFilter

		right, ok = p.and()
		l := left
		left = func(c MatchCard) bool { return l(c) || right(c) }
	}

	return left, ok
}

func (p *whereParser) and() (cardFilter, bool) {
	left, ok := p.term()
	for ok && strings.EqualFold(p.peek(), "AND") {
		p.next()

		var right cardFilter

		right, ok = p.term()
		l := left
		left = func(c MatchCard) bool { return l(c) && right(c) }
	}

	return left, ok
}

func (p *whereParser) term() (cardFilter, bool) {
	if p.peek() == "(" {
		p.next()

		f, ok := p.or()
		if !ok || p.next() != ")" {
			return nil, false
		}

		return f, true
	}

	field := p.next()

	var get func(MatchCard) string

	switch strings.ToLower(field) {
	case "carddata.name":
		get = func(c MatchCard) string { return c.Title }
	case "carddata.text":
		get = func(c MatchCard) string { return c.Text }
	case "carddata.type":
		get = func(c MatchCard) string { return c.Type }
	default:
		return nil, false
	}

	not := false
	if strings.EqualFold(p.peek(), "NOT") {
		p.next()

		not = true
	}

	op := strings.ToUpper(p.next())
	lit := p.next()

	if (op != "LIKE" && op != "=") || len(lit) < 2 || lit[0] != '\'' {
		return nil, false
	}

	pattern := fold(lit[1 : len(lit)-1])

	return func(c MatchCard) bool {
		v := fold(get(c))

		ok := v == pattern
		if op == "LIKE" {
			ok = like(v, pattern)
		}

		return ok != not
	}, true
}

// whereTokens splits a where clause into parentheses, quoted strings and
// words.
func whereTokens(src string) []string {
	var out []string

	for i := 0; i < len(src); {
		switch c := src[i]; c {
		case ' ', '\t', '\n', '\r':
			i++
		case '(', ')':
			out = append(out, string(c))
			i++
		case '\'':
			j := strings.IndexByte(src[i+1:], '\'')
			if j < 0 {
				return append(out, src[i:])
			}

			out = append(out, src[i:i+j+2])
			i += j + 2
		default:
			j := i
			for j < len(src) && !strings.ContainsRune(" \t\n\r()'", rune(src[j])) {
				j++
			}

			out = append(out, src[i:j])
			i = j
		}
	}

	return out
}

// like matches a SQL LIKE pattern with % wildcards, as Cargo does with a
// case-insensitive collation. The values are already folded.
func like(v, pattern string) bool {
	parts := strings.Split(pattern, "%")
	if len(parts) == 1 {
		return v == pattern
	}

	if !strings.HasPrefix(v, parts[0]) {
		return false
	}

	v = v[len(parts[0]):]

	last := len(parts) - 1
	for _, part := range parts[1:last] {
		i := strings.Index(v, part)
		if i < 0 {
			return false
		}

		v = v[i+len(part):]
	}

	return strings.HasSuffix(v, parts[last])
}
