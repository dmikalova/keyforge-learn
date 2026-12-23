package web

import (
	"time"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

// ServersPath is the form path of the Discord servers of the bot. Their
// list is on the settings page.
const ServersPath = ManagePath + "/servers"

// ServerItem is one Discord server as the servers page shows it.
type ServerItem struct {
	ID          string
	Name        string
	Assessments bool
	Seen        string
}

// NewServerItem makes the view of a server.
func NewServerItem(s rulings.Server) ServerItem {
	return ServerItem{
		ID: s.ID, Name: s.Name, Assessments: s.Assessments,
		Seen: s.SeenAt.UTC().Format(time.DateOnly),
	}
}

// Tabs say which link of the Codex navigation is open, and which links the
// reader sees. An admin also sees the admin parts of the settings.
type Tabs struct {
	Current string
	Admin   bool
	// Review shows the queue to a judge, and Propose the new proposal form
	// to a judge and a proposer. Export shows the export pages to an editor.
	Review, Propose, Export bool
	// Agentic shows the agentic proposals to the agentic role.
	Agentic bool
	// DocSuggest shows the edit of the Comprehensive Timing Chart to a role
	// that may suggest an edit.
	DocSuggest bool
	// Exports are the changes that wait for each export, by the key of its
	// page, such as aa-faq.
	Exports map[string]int
	// Waiting is the number of records that wait for the review of the
	// reader, for the badge of the review queue.
	Waiting int
}

// The tabs of the rulings pages.
const (
	TabOverview = "overview"
	TabRulings  = "rulings"
	TabQueue    = "queue"
	TabExport   = "export"
	TabNew      = "new"
	TabSettings = "settings"
)

// ExportTotal returns the number of changes that wait for all the exports.
func (t Tabs) ExportTotal() int {
	n := 0
	for _, c := range t.Exports {
		n += c
	}

	return n
}

// serverName is the name of a server, or its ID before the bot reports it.
func serverName(s ServerItem) string {
	if s.Name != "" {
		return s.Name
	}

	return s.ID
}
