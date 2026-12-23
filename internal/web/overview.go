package web

import (
	"net/url"

	"github.com/dmikalova/login/client"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

// ManagePath starts every path of the rulings manager. The root of the
// Codex host is the public glossary.
const ManagePath = "/manage"

// OverviewPath is the overview, the home page of the rulings manager.
const OverviewPath = ManagePath

// GlossaryURL is the address of the glossary: the root of Codex. A learn
// page links to /glossary, which the learn host sends to it, so that a test
// or local host keeps the glossary on its own host.
const GlossaryURL = CodexOrigin + "/"

// OverviewView is the Codex home page: what Codex is, the counts, the
// roles and the workflow.
type OverviewView struct {
	Tabs   Tabs
	Counts RulingCounts
	// Asks counts the drafts with an open ask for changes.
	Asks int
	// Mine are the Codex roles of the reader.
	Mine []RoleInfo
}

// RoleInfo is one Codex role as the pages explain it.
type RoleInfo struct {
	Role    string
	Label   string
	Meaning string
}

// CodexRoles are the roles of Codex, from the fewest rights to the most.
var CodexRoles = []RoleInfo{
	{client.RoleCodexViewer, "Viewer", "Reads all of Codex and changes nothing."},
	{
		client.RoleCodexProposer,
		"Proposer",
		"Proposes new rulings, brings up published rulings, and writes wording. Gives no approvals.",
	},
	{
		client.RoleCodexJudgeAgentic,
		"Agentic reviewer",
		"Sees the proposals that an agent wrote, and sends each one to the reviewers or discards it.",
	},
	{
		client.RoleCodexJudge, "Judge",
		"Writes the wording of proposals and approves or asks for changes on drafts.",
	},
	{
		client.RoleCodexEditorTiming, "Timing chart editor",
		"Publishes or rejects the suggested edits of the Comprehensive Timing Chart.",
	},
	{
		client.RoleCodexEditor, "Editor",
		"Sees the export pages: what waits to sync to Archon Arcana.",
	},
}

// RolesOf are the Codex roles of a user.
func RolesOf(u *client.User) []RoleInfo {
	var out []RoleInfo

	for _, r := range CodexRoles {
		if u.HasRole(r.Role) {
			out = append(out, r)
		}
	}

	return out
}

// kindListURL is the list of all rulings of one kind.
func kindListURL(kind string) string {
	return ListPath + "?" + url.Values{"kind": {kind}}.Encode()
}

// statusListURL is the list of all rulings with one status.
func statusListURL(status string) string {
	return ListPath + "?" + url.Values{"status": {status}}.Encode()
}

// judgeApprovals is the number of judge approvals that a draft needs.
var judgeApprovals = itoa(rulings.JudgeApprovals)
