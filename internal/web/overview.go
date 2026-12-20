package web

import (
	"net/url"

	"github.com/dmikalova/login/client"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

// OverviewPath is the path that serves the overview, the home page of
// Codex. The server serves it at "/" on the Codex host.
const OverviewPath = "/overview"

// HomePath is the address of the Codex home page.
const HomePath = "/"

// OverviewView is the Codex home page: what Codex is, the counts, the
// roles and the workflow.
type OverviewView struct {
	Tabs   Tabs
	Counts RulingCounts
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
		client.RoleCodexAgentic,
		"Agentic reviewer",
		"Sees the proposals that an agent wrote, and sends each one to the reviewers or discards it.",
	},
	{
		client.RoleCodexJudge, "Judge",
		"Writes the wording of proposals and approves or asks for changes on drafts.",
	},
	{
		client.RoleCodexEditorTimingChart, "Timing chart editor",
		"Publishes or rejects the suggested edits of the Comprehensive Timing Chart.",
	},
	{
		client.RoleCodexEditor, "Editor",
		"Does all that a judge does, and publishes a ruling after its judge approvals.",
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
