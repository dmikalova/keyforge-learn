package web

import (
	"time"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

// ServersPath is the admin page of the Discord servers of the bot.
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

// Tabs say which tab of the rulings pages is open, and whether the reader
// is an admin, who also sees the servers tab.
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
	TabRulings = "rulings"
	TabQueue   = "queue"
	TabExport  = "export"
	TabNew     = "new"
	TabServers = "servers"
	TabAgentic = "agentic"
)
