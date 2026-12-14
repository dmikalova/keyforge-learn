package web

import "strings"

// FindPath answers the search for an original ruling with JSON.
const FindPath = ReviewPath + "/find"

// Found is one match of the search for an original ruling.
type Found struct {
	ID     string `json:"id"`
	URL    string `json:"url"`
	Label  string `json:"label"`
	Key    string `json:"key,omitempty"`
	Status string `json:"status"`
	Cards  string `json:"cards,omitempty"`
	Text   string `json:"text"`
}

// foundTextLen is the most characters of the text that a match shows.
const foundTextLen = 200

// NewFound makes a match from a ruling.
func NewFound(r RulingItem) Found {
	titles := make([]string, 0, len(r.Latest.Cards))
	for _, c := range r.Latest.Cards {
		titles = append(titles, c.Title)
	}

	text := r.Latest.Answer
	if r.Latest.Question != "" {
		text = "Q: " + r.Latest.Question + " A: " + text
	}

	if t := []rune(text); len(t) > foundTextLen {
		text = string(t[:foundTextLen]) + "…"
	}

	return Found{
		ID: r.ID, URL: RulingURL(r.ID), Label: r.Label(), Key: r.ImportKey,
		Status: statusLabel(r.Status), Cards: strings.Join(titles, ", "), Text: text,
	}
}
