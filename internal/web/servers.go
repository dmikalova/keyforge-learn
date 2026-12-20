package web

import (
	"time"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

// ServersPath is the form path of the Discord servers of the bot. Their
// list is on the settings page.
const ServersPath = "/servers"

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
	// Review shows the queue to a judge or an editor, and Propose the new
	// proposal form to them and to a proposer.
	Review, Propose bool
	// Agentic shows the agentic proposals to the agentic role.
	Agentic bool
}

// The tabs of the rulings pages.
const (
	TabOverview = "overview"
	TabRulings  = "rulings"
	TabQueue    = "queue"
	TabExport   = "export"
	TabNew      = "new"
	TabSettings = "settings"
	TabAgentic  = "agentic"
)
