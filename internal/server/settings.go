package server

import (
	"net/http"

	"github.com/dmikalova/login/client"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
	"github.com/dmikalova/keyforge-learn/internal/web"
)

// codexHome is the Codex home page: the overview for a reader with a Codex role
// or an admin, and a short welcome with the way to get access for the
// others.
func (s *Server) codexHome(w http.ResponseWriter, r *http.Request) {
	u := client.UserFrom(r.Context())

	switch {
	case u == nil:
		v := s.view(r, "Codex", "Codex, the rulings manager of the KeyForge judges.", "")
		s.renderPrivate(
			w,
			r,
			web.WelcomePage(v, s.auth.SignInURL(web.CodexOrigin+web.OverviewPath)),
		)
	case !u.Admin && !u.HasRole(viewRoles...):
		v := s.view(r, "Codex", "Codex, the rulings manager of the KeyForge judges.", "")
		s.renderPrivate(w, r, web.WelcomePage(v, ""))
	case s.rulings == nil:
		http.Error(w, "the rulings are off", http.StatusServiceUnavailable)
	default:
		s.overview(w, r)
	}
}

// overview is the Codex home page: the counts, the roles and the workflow.
func (s *Server) overview(w http.ResponseWriter, r *http.Request) {
	counts, err := s.rulings.Counts(r.Context())
	if err != nil {
		s.log.Error("count the rulings", "error", err)
		http.Error(w, "the rulings could not be read", http.StatusInternalServerError)

		return
	}

	o := web.OverviewView{
		Tabs:   s.tabs(r, web.TabOverview),
		Counts: counts,
		Mine:   web.RolesOf(client.UserFrom(r.Context())),
	}

	if o.Tabs.Propose {
		asks, err := s.rulings.List(r.Context(), rulings.Filter{Reviews: rulings.ReviewsChanges})
		if err != nil {
			s.log.Error("list the drafts with asks", "error", err)
		}

		o.Asks = len(asks)
	}

	v := s.view(r, "Codex", "Codex, the manager of the KeyForge rulings.", "")
	s.renderPrivate(w, r, web.OverviewPage(v, o))
}

// settingsGuard lets a user with a Codex role or an admin of keyforge.cards
// see the settings. An admin without a role sees only the admin parts that
// apply.
func (s *Server) settingsGuard(h http.HandlerFunc) http.Handler {
	if s.rulings == nil {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "the rulings are off", http.StatusServiceUnavailable)
		})
	}

	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := client.UserFrom(r.Context())
		if !u.Admin && !u.HasRole(viewRoles...) {
			http.Error(w, "you do not have the role for this page", http.StatusForbidden)

			return
		}

		h(w, r)
	})

	return s.auth.Middleware(s.auth.RequireUser(inner))
}

// settings is the settings page: the Discord posts and the own roles, and
// for an admin the Discord servers and the members of each role.
func (s *Server) settings(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	u := client.UserFrom(ctx)
	sv := web.SettingsView{
		Tabs:     s.tabs(r, web.TabSettings),
		Done:     web.DoneText(r.URL.Query().Get("done"), ""),
		Reviewer: canReview(r),
		Mine:     web.RolesOf(u),
	}

	var err error

	if live, lerr := s.users.get(ctx, s, u.ID); lerr != nil {
		s.log.Warn("read the Discord account", "error", lerr)
	} else if live.DiscordID != "" && sv.Reviewer {
		sv.Discord = true
		sv.Follow, err = s.rulings.DiscordFollow(ctx, u.ID)
	}

	if err == nil && u.Admin {
		sv.Servers, err = s.serverItems(r)
		sv.Roles, sv.RolesError = s.roleMembers(r)
	}

	if err != nil {
		s.log.Error("read the settings", "error", err)
		http.Error(w, "the settings could not be read", http.StatusInternalServerError)

		return
	}

	v := s.view(r, "Settings", "The Codex settings.", "")
	s.renderPrivate(w, r, web.SettingsPage(v, sv))
}

// serverItems are the Discord servers that the bot reported.
func (s *Server) serverItems(r *http.Request) ([]web.ServerItem, error) {
	list, err := s.rulings.Servers(r.Context())
	if err != nil {
		return nil, err
	}

	items := make([]web.ServerItem, 0, len(list))
	for _, sv := range list {
		items = append(items, web.NewServerItem(sv))
	}

	return items, nil
}

// roleMembers are the Codex roles with the names of their users, from the
// login service. failed is true when a role could not be read.
func (s *Server) roleMembers(r *http.Request) (roles []web.RoleMembers, failed bool) {
	for _, info := range web.CodexRoles {
		m := web.RoleMembers{RoleInfo: info}

		if s.discord != nil && s.loginKey != "" {
			users, err := s.discord.RoleUsers(r.Context(), s.loginKey, info.Role)
			if err != nil {
				s.log.Warn("read the users of a role", "role", info.Role, "error", err)

				failed = true
			}

			for _, u := range users {
				m.Names = append(m.Names, u.Name)
			}
		} else {
			failed = true
		}

		roles = append(roles, m)
	}

	return roles, failed
}
