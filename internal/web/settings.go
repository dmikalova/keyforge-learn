package web

// SettingsPath is the Codex settings page.
const SettingsPath = ManagePath + "/settings"

// SettingsView is the settings page. Each reader sees the Discord posts and
// the own roles. An admin of keyforge.cards also sees the Discord servers
// of the bot and the members of each Codex role.
type SettingsView struct {
	Tabs Tabs
	Done string
	// Reviewer is true for a judge or an editor, who can get the Discord
	// posts. Discord is true when the reader signs in with Discord, and
	// Follow when the bot adds the reader to each assessments post.
	Reviewer, Discord, Follow bool
	Mine                      []RoleInfo
	Servers                   []ServerItem
	Roles                     []RoleMembers
	// RolesError is true when the login service did not give the members.
	RolesError bool
}

// RoleMembers is a Codex role with the names of its users.
type RoleMembers struct {
	RoleInfo
	Names []string
}

// adminRolesURL is the admin page that gives and takes the roles.
const adminRolesURL = "https://admin.keyforge.cards/roles"
