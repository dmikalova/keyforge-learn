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

// recordForm is the content of the fields of a record form.
type recordForm struct {
	// ID is the prefix of the field IDs, unique on the page.
	ID           string
	Kind         string
	KindEditable bool
	Cards        string
	// Question is questionNone, questionOptional or questionRequired.
	Question                                   int
	QuestionLabel, QuestionText, QuestionTitle string
	AnswerLabel, AnswerText, AnswerTitle       string
	AnswerRequired                             bool
	Source, Date, Note, NoteTitle              string
}

// The question field of a record form.
const (
	questionNone = iota
	questionOptional
	questionRequired
)

// optional is the mark of an optional field label.
func optional(on bool) string {
	if on {
		return " (optional)"
	}

	return ""
}

// fields are the fields of the new record form. Every field is optional,
// so that a record can start as an idea.
func (v NewRulingView) fields() recordForm {
	return recordForm{
		ID: "new", Kind: v.kind(), KindEditable: true, Cards: v.Cards,
		Question: questionOptional, QuestionLabel: "Question", QuestionText: v.Question,
		QuestionTitle: "Write the question of an FAQ, an FFG ruling or a commentary that " +
			"answers a question. The gallery shows it above the answer.",
		AnswerLabel: "Answer", AnswerText: v.Answer,
		AnswerTitle: "Wikitext: [[Card title]] links a card. Leave it empty to save an idea " +
			"with a question or a note. Anyone can write the answer later.",
		Source: v.Source, Date: v.Date, Note: v.Note,
		NoteTitle: "Say why the record is needed.",
	}
}
