package web

import "github.com/dmikalova/keyforge-learn/internal/rulings"

// NewRulingPath is the form of a new ruling proposal.
const NewRulingPath = ManagePath + "/new"

// NewRulingView is the form of a new ruling, with the values of a failed
// try.
type NewRulingView struct {
	Kind, Question, Answer, Cards, Note, Source, Date string
	// Error explains why the last try failed.
	Error string
	Tabs  Tabs
}

// NewRulingErrors are the messages of the error codes of the form.
var NewRulingErrors = map[string]string{
	"empty": "Write the ruling. For an idea, write a question or a note.",
	"kind":  "Pick the kind of the ruling.",
	"date":  "Pick the date with the date field.",
}

// kind is the kind of the form. The default of the form: most proposals are
// community commentary.
func (v NewRulingView) kind() string {
	if v.Kind == "" {
		return rulings.KindCommentary
	}

	return v.Kind
}
