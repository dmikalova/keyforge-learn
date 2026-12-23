package server

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dmikalova/login/client"

	"github.com/dmikalova/keyforge-learn/internal/cards"
	"github.com/dmikalova/keyforge-learn/internal/rulings"
	"github.com/dmikalova/keyforge-learn/internal/web"
)

// Rulings is the part of the rulings store that the review reads.
type Rulings interface {
	List(ctx context.Context, f rulings.Filter) ([]rulings.Ruling, error)
	Unremoved(ctx context.Context) ([]rulings.Ruling, error)
	ResolveSources(ctx context.Context, list []rulings.Ruling) ([]rulings.Ruling, error)
	Get(ctx context.Context, id string) (rulings.Ruling, []rulings.Revision, error)
	Counts(ctx context.Context) (map[string]map[string]int, error)
	Page(ctx context.Context, page string) (string, time.Time, error)
	Pages(ctx context.Context, prefix string) (map[string]string, error)
	Next(ctx context.Context, rv rulings.Reviewer) (rulings.Queued, error)
	AddReview(
		ctx context.Context, id string, revision int, rv rulings.Reviewer, verdict, note string,
	) (string, error)
	Revise(ctx context.Context, id string, base int, rv rulings.Reviewer, w rulings.Wording) error
	DismissChanges(ctx context.Context, id string, revision int, rv rulings.Reviewer) error
	EditNote(ctx context.Context, id string, revision int, rv rulings.Reviewer, note string) error
	Discard(ctx context.Context, id string, revision int, rv rulings.Reviewer) error
	Flag(ctx context.Context, id string, base int, rv rulings.Reviewer, note string) error
	DeleteOwn(ctx context.Context, id string, rv rulings.Reviewer) error
	Create(ctx context.Context, p rulings.Proposed, rv rulings.Reviewer) (string, error)
	Retract(
		ctx context.Context, id string, revision int, rv rulings.Reviewer, verdict, role string,
	) (string, error)
	Reviews(ctx context.Context, id string) ([]rulings.Review, error)
	Waiting(ctx context.Context) ([]rulings.Queued, error)
	ReportServers(ctx context.Context, servers []rulings.Server) ([]string, error)
	Servers(ctx context.Context) ([]rulings.Server, error)
	SetAssessments(ctx context.Context, guildID string, on bool, by string) error
	Import(ctx context.Context, ims []rulings.Imported) (rulings.ImportStats, error)
	ProposeEnd(
		ctx context.Context,
		id string,
		base int,
		rv rulings.Reviewer,
		e rulings.Ending,
	) error
	Duplicates(ctx context.Context, id string) ([]rulings.Ruling, error)
	SyncPage(ctx context.Context, page, source string) error
	SavePage(ctx context.Context, page, source string) error
	IDByKey(ctx context.Context, key string) (string, error)
	ExportVersion(ctx context.Context) (string, error)
	LinkBlock(ctx context.Context, id, key string) error
	SetReviewDiscord(
		ctx context.Context, id string, revision int, reviewerID, verdict, discordID string,
	) error
	DiscordReactions(
		ctx context.Context, revs map[string]int,
	) (map[string][]rulings.DiscordReaction, error)
	Statuses(ctx context.Context, ids []string) (map[string]string, error)
	DiscordFollow(ctx context.Context, userID string) (bool, error)
	SetDiscordFollow(ctx context.Context, userID string, on bool) error
	DiscordFollowers(ctx context.Context) ([]string, error)
	ExportUser(ctx context.Context, userID string) (rulings.UserData, error)
	DeleteUser(ctx context.Context, userID string) error
}

// The login roles of the rulings pages. A viewer reads the review, a
// proposer also proposes new rulings and changes, and a judge also gives
// verdicts. An editor reads the review and the export pages.
var (
	reviewRoles  = []string{client.RoleCodexJudge}
	proposeRoles = append(slices.Clone(reviewRoles), client.RoleCodexProposer)
	viewRoles    = append(
		slices.Clone(proposeRoles),
		client.RoleCodexViewer,
		client.RoleCodexEditor,
	)
	// exportRoles open the export pages: what waits to sync to Archon Arcana.
	exportRoles = []string{client.RoleCodexEditor}
	// queueRoles open the review queue: the reviewers get the next ruling,
	// and the agentic role the agentic proposals.
	queueRoles = append(slices.Clone(reviewRoles), client.RoleCodexJudgeAgentic)
)

// canReview reports whether the user gives verdicts, and canPropose
// whether the user proposes rulings and changes.
func canReview(r *http.Request) bool {
	return client.UserFrom(r.Context()).HasRole(reviewRoles...)
}

func canExport(r *http.Request) bool {
	return client.UserFrom(r.Context()).HasRole(exportRoles...)
}

func canPropose(r *http.Request) bool {
	return client.UserFrom(r.Context()).HasRole(proposeRoles...)
}

// reviewRoutes adds the rulings review. Without a store the routes answer
// 503, so a missing database does not look like a missing page.
func (s *Server) reviewRoutes(mux *http.ServeMux) {
	guard := func(h http.HandlerFunc, roles []string) http.Handler {
		if s.rulings == nil {
			return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				http.Error(w, "the rulings are off", http.StatusServiceUnavailable)
			})
		}

		return s.auth.Middleware(s.backToForm(s.auth.RequireRole(h, roles...)))
	}
	view := func(h http.HandlerFunc) http.Handler { return guard(h, viewRoles) }
	propose := func(h http.HandlerFunc) http.Handler { return sameSite(guard(h, proposeRoles)) }
	review := func(h http.HandlerFunc) http.Handler { return sameSite(guard(h, reviewRoles)) }
	export := func(h http.HandlerFunc) http.Handler { return guard(h, exportRoles) }

	mux.Handle("GET "+web.ReviewPath, view(s.reviewList))
	mux.Handle("GET "+web.ListPath, view(s.reviewList))
	mux.Handle("GET "+web.ReviewPath+"/{id}", view(s.reviewRuling))
	mux.Handle("GET "+web.FindPath, view(s.findRulings))
	mux.Handle("GET "+web.ExportPath+"/"+rulings.PageGlossary, export(s.reviewGlossaryExport))
	mux.Handle("GET "+web.ExportPath+"/{page}", export(s.reviewExport))
	mux.Handle("GET "+web.QueuePath, guard(s.reviewQueue, queueRoles))
	mux.Handle("GET "+web.NewRulingPath, guard(s.newRuling, proposeRoles))
	mux.Handle("POST "+web.NewRulingPath, propose(s.createRuling))
	mux.Handle("POST "+web.ReviewPath+"/{id}/edit", propose(s.reviewEdit))
	mux.Handle("POST "+web.ReviewPath+"/{id}/discard", propose(s.reviewDiscard))
	mux.Handle("POST "+web.ReviewPath+"/{id}/flag", propose(s.reviewFlag))
	mux.Handle("POST "+web.ReviewPath+"/{id}/delete", propose(s.reviewDeleteOwn))
	mux.Handle("POST "+web.ReviewPath+"/{id}/end", propose(s.reviewEnd))
	mux.Handle("POST "+web.ExportPath+"/{page}/take", sameSite(export(s.exportTake)))
	mux.Handle("POST "+web.ExportPath+"/"+rulings.PageGlossary+"/save",
		sameSite(export(s.glossarySave)))
	mux.Handle("POST "+web.ExportPath+"/{page}/save", sameSite(export(s.exportSave)))
	mux.Handle("POST "+web.SettingsPath+"/discord", review(s.discordFollow))
	mux.Handle("GET "+web.OverviewPath, s.auth.Middleware(http.HandlerFunc(s.codexHome)))
	mux.Handle("POST "+web.QueuePath+"/{id}", review(s.reviewVerdict))
	mux.Handle("POST "+web.ReviewPath+"/{id}/dismiss", review(s.reviewDismiss))
	mux.Handle("POST "+web.ReviewPath+"/{id}/retract", review(s.reviewRetract))
	mux.Handle("POST "+web.ReviewPath+"/{id}/note", review(s.reviewNote))

	admin := func(h http.HandlerFunc) http.Handler {
		if s.rulings == nil {
			return view(h)
		}

		return s.auth.Middleware(s.auth.RequireAdmin(h))
	}

	mux.Handle("GET "+web.ServersPath, http.RedirectHandler(
		web.SettingsPath+"#servers", http.StatusMovedPermanently))
	mux.Handle("POST "+web.ServersPath+"/{id}", sameSite(admin(s.switchServer)))
	mux.Handle("GET "+web.SettingsPath, s.settingsGuard(s.settings))
}

// tabs are the tabs of a rulings page for the signed-in user.
func (s *Server) tabs(r *http.Request, current string) web.Tabs {
	u := client.UserFrom(r.Context())

	return web.Tabs{
		Current:    current,
		Admin:      u != nil && u.Admin,
		Review:     canReview(r),
		Propose:    canPropose(r),
		Export:     canExport(r),
		Agentic:    u.HasRole(client.RoleCodexJudgeAgentic),
		DocSuggest: docRights(r).Suggest,
		Exports:    s.exportCountsFor(r),
		Waiting:    s.waitingFor(r),
	}
}

// waitingFor counts the records that wait for the review of the reader,
// for the badge of the review queue. A failed count shows no badge.
func (s *Server) waitingFor(r *http.Request) int {
	if s.rulings == nil || !canReview(r) {
		return 0
	}

	next, err := s.rulings.Next(r.Context(), reviewer(r))
	if err != nil {
		return 0
	}

	return next.Waiting
}

// switchServer turns the assessments posts of a server on or off.
func (s *Server) switchServer(w http.ResponseWriter, r *http.Request) {
	on := r.PostFormValue("assessments") == "on"
	err := s.rulings.SetAssessments(
		r.Context(),
		r.PathValue("id"),
		on,
		client.UserFrom(r.Context()).ID,
	)

	switch {
	case errors.Is(err, rulings.ErrNotFound):
		http.Error(w, "the bot has not reported this server", http.StatusNotFound)
	case err != nil:
		s.log.Error("switch the assessments", "error", err)
		http.Error(w, "the change could not be saved", http.StatusInternalServerError)
	default:
		http.Redirect(w, r, web.SettingsPath+"#servers", http.StatusSeeOther)
	}
}

// backToForm sends a form post without a signed-in user back to the page of
// the form, through the token refresh or the sign-in. A bare 401 would
// lose the page, and codex.js keeps the text of the form for the return.
// A post of a signed-in user gets the roles at the time of the post.
func (s *Server) backToForm(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			next.ServeHTTP(w, r)

			return
		}

		if client.UserFrom(r.Context()) != nil {
			s.withLiveRoles(w, r, next)

			return
		}

		ret := formPage(r)
		if client.StateFrom(r.Context()) == client.Expired {
			http.Redirect(w, r, s.auth.RefreshURL(ret), http.StatusSeeOther)
		} else {
			http.Redirect(w, r, s.auth.SignInURL(ret), http.StatusSeeOther)
		}
	})
}

// withLiveRoles serves a post with only the token roles that the login
// service still gives. The roles in the token can be 15 minutes old, and a
// Discord role can end at any time (login ADR 0007). A new role waits for
// the next token. Without the login secret the token roles stay.
func (s *Server) withLiveRoles(w http.ResponseWriter, r *http.Request, next http.Handler) {
	if s.loginKey == "" {
		next.ServeHTTP(w, r)

		return
	}

	u := *client.UserFrom(r.Context())

	live, err := s.discord.UserByID(r.Context(), s.loginKey, u.ID)
	if err != nil {
		s.log.Warn("check the roles of a post", "error", err)

		// The error in the query keeps the draft of codex.js for a retry.
		back, perr := url.Parse(formPage(r))
		if perr != nil {
			http.Error(w, web.QueueErrors["roles"], http.StatusServiceUnavailable)

			return
		}

		q := back.Query()
		q.Set("error", "roles")
		back.RawQuery = q.Encode()
		http.Redirect(w, r, back.String(), http.StatusSeeOther)

		return
	}

	u.Roles = slices.DeleteFunc(
		slices.Clone(u.Roles),
		func(r string) bool { return !live.HasRole(r) },
	)
	u.Admin = u.Admin && live.Admin
	next.ServeHTTP(w, r.WithContext(client.WithUser(r.Context(), &u)))
}

// formPage is the absolute URL of the page that posted a form: the referrer
// when it is on this site, else the rulings list.
func formPage(r *http.Request) string {
	self, err := url.Parse(client.RequestURL(r))
	if err != nil {
		return web.ReviewPath
	}

	if ref, err := url.Parse(r.Referer()); err == nil && ref.Host == self.Host {
		return ref.String()
	}

	return self.Scheme + "://" + self.Host + web.ReviewPath
}

// sameSite refuses a form post from another site.
func sameSite(h http.Handler) http.Handler {
	return client.CrossOrigin(client.OriginPolicy{
		Origins: []string{web.Origin, web.CodexOrigin}, Dev: true,
	})(h)
}

// reviewer is the signed-in user as a reviewer.
func reviewer(r *http.Request) rulings.Reviewer {
	u := client.UserFrom(r.Context())

	return rulings.Reviewer{
		ID:    u.ID,
		Name:  cmp.Or(u.Username, u.Name),
		Judge: u.HasRole(client.RoleCodexJudge),
	}
}

// reviewQueue shows the next ruling for the signed-in reviewer.
func (s *Server) reviewQueue(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := web.QueueView{
		Error:    web.QueueError(r.URL.Query().Get("error")),
		Done:     web.DoneText(r.URL.Query().Get("done"), r.URL.Query().Get("name")),
		Last:     r.URL.Query().Get("last"),
		Tabs:     s.tabs(r, web.TabQueue),
		Reviewer: canReview(r),
	}

	var (
		next rulings.Queued
		err  error
	)

	if q.Reviewer {
		next, err = s.rulings.Next(ctx, reviewer(r))
	} else {
		err = rulings.ErrNotFound
	}

	if errors.Is(err, rulings.ErrNotFound) {
		q.Empty, err = true, nil
	}

	if err == nil {
		q.Agentic, err = s.agenticNext(r)
	}

	if err == nil && !q.Empty {
		q.Waiting = next.Waiting

		var revs []rulings.Revision

		_, revs, err = s.rulings.Get(ctx, next.Ruling.ID)
		if err == nil {
			q.Ruling, err = s.rulingView(r, next.Ruling, revs)
		}
	}

	if err != nil {
		s.log.Error("read the queue", "error", err)
		http.Error(w, "the queue could not be read", http.StatusInternalServerError)

		return
	}

	v := s.view(r, "Review queue", "The next KeyForge ruling to review.", "")
	s.renderPrivate(w, r, web.QueuePage(v, q))
}

// discordFollow turns the adds of the reviewer to the assessments posts on
// or off.
func (s *Server) discordFollow(w http.ResponseWriter, r *http.Request) {
	on := r.PostFormValue("follow") == "on"

	if err := s.rulings.SetDiscordFollow(
		r.Context(),
		client.UserFrom(r.Context()).ID,
		on,
	); err != nil {
		s.log.Error("save the Discord follow", "error", err)
		http.Error(w, "the change could not be saved", http.StatusInternalServerError)

		return
	}

	done := "follow_off"
	if on {
		done = "follow_on"
	}

	http.Redirect(w, r, web.SettingsPath+"?done="+done, http.StatusSeeOther)
}

// rulingView is the review of one ruling for the signed-in reviewer: its
// reviews, the step that it waits for, the other rulings on its cards and
// its revisions.
func (s *Server) rulingView(
	r *http.Request,
	ru rulings.Ruling,
	revs []rulings.Revision,
) (web.RulingView, error) {
	ctx := r.Context()

	reviews, err := s.rulings.Reviews(ctx, ru.ID)
	if err != nil {
		return web.RulingView{}, err
	}

	related, err := s.related(ctx, ru)
	if err != nil {
		return web.RulingView{}, err
	}

	snap := s.snapshot()
	q := r.URL.Query()
	out := web.RulingView{
		Viewer:   reviewer(r),
		Item:     web.NewRulingItem(ru, s.names(snap)),
		Related:  related,
		Step:     rulings.StepFor(ru, reviews, reviewer(r)),
		Progress: rulings.ProgressOf(ru, reviews),
		Editable: ru.Status != rulings.StatusWithdrawn && !rulings.Removed(ru.Status),
		// A proposal to end the ruling waits: withdraw it before another.
		Endable: !rulings.Removed(ru.Status) &&
			(!rulings.Ends(ru.Latest.Change) || !rulings.Discardable(ru.Status, ru.Latest.Change)),
		EditOpen: web.EditErrors[q.Get("error")],
		// The edit goes to another ruling, so the proposal must be open.
		Mergeable: ru.Open(),
		Flaggable: ru.Status == rulings.StatusPublished,
		Deletable: rulings.Deletable(ru, revs, reviews, reviewer(r).ID),
		Merges:    rulings.MergesInto(ru.Latest, reviewer(r), reviews),
		Discardable: (ru.First == rulings.ChangeImport || ru.Latest.Change == rulings.ChangeFlag ||
			rulings.Ends(ru.Latest.Change)) &&
			rulings.Discardable(ru.Status, ru.Latest.Change) &&
			ru.Latest.AuthorID == reviewer(r).ID,
	}

	if !canPropose(r) {
		out.Editable, out.Endable, out.Mergeable = false, false, false
		out.Flaggable, out.Deletable, out.Discardable = false, false, false
	}

	dups, err := s.rulings.Duplicates(ctx, ru.ID)
	if err != nil {
		return web.RulingView{}, err
	}

	out.History = web.NewHistory(ru, revs, reviews, dups, s.names(snap))

	return out, nil
}

// reviewVerdict records a verdict from the queue form, then shows the next
// ruling.
func (s *Server) reviewVerdict(w http.ResponseWriter, r *http.Request) {
	back := func(key, code string) {
		backTo(w, r, key, code)
	}

	verdict := r.PostFormValue("verdict")
	note := strings.TrimSpace(r.PostFormValue("note"))

	revision, err := strconv.Atoi(r.PostFormValue("revision"))
	if err != nil || !slices.Contains(
		[]string{rulings.VerdictApprove, rulings.VerdictChanges, rulings.VerdictSkip}, verdict,
	) {
		http.Error(w, "the form is not valid", http.StatusBadRequest)

		return
	}

	status, err := s.rulings.AddReview(
		r.Context(),
		r.PathValue("id"),
		revision,
		reviewer(r),
		verdict,
		note,
	)

	switch {
	case errors.Is(err, rulings.ErrNotFound):
		http.Error(w, "no ruling has this ID", http.StatusNotFound)
	case errors.Is(err, rulings.ErrStale):
		back("error", "stale")
	case errors.Is(err, rulings.ErrNotYourStep):
		back("error", "step")
	case err != nil:
		s.log.Error("save a review", "error", err)
		http.Error(w, "the review could not be saved", http.StatusInternalServerError)
	case verdict == rulings.VerdictSkip:
		back("done", "later")
	default:
		back("done", status)
	}
}

// backTo goes back to the page of the form, the queue or the ruling, with a
// result code.
func backTo(w http.ResponseWriter, r *http.Request, key, code string) {
	q := url.Values{key: {code}}
	to := web.QueuePath

	if r.PostFormValue("from") == "ruling" {
		to = web.RulingURL(r.PathValue("id"))
	} else if key == "done" {
		// The ruling leaves the queue, so the notice links back to it.
		q.Set("last", r.PathValue("id"))
	}

	http.Redirect(w, r, to+"?"+q.Encode(), http.StatusSeeOther)
}

// reviewEdit saves new wording from a reviewer as a new revision.
func (s *Server) reviewEdit(w http.ResponseWriter, r *http.Request) {
	base, err := strconv.Atoi(r.PostFormValue("revision"))
	if err != nil {
		http.Error(w, "the form is not valid", http.StatusBadRequest)

		return
	}

	answer := strings.TrimSpace(r.PostFormValue("answer"))
	if answer == "" {
		backTo(w, r, "error", "empty")

		return
	}

	edit := rulings.Wording{
		Question: strings.TrimSpace(r.PostFormValue("question")),
		Answer:   answer,
		Note:     strings.TrimSpace(r.PostFormValue("note")),
		Kind:     r.PostFormValue("kind"),
	}

	if r.PostForm.Has("source") {
		edit.Source = new(rulings.SourceWiki(r.PostFormValue("source")))
	}

	if r.PostForm.Has("date") {
		edit.Date = new(strings.TrimSpace(r.PostFormValue("date")))
	}

	if r.PostForm.Has("cards") {
		edit.Cards, err = s.changedCards(r.Context(), r.PathValue("id"), r.PostFormValue("cards"))
		if errors.Is(err, errNoCard) {
			backTo(w, r, "error", "cards")

			return
		}
	}

	if err == nil {
		err = s.rulings.Revise(r.Context(), r.PathValue("id"), base, reviewer(r), edit)
	}

	switch {
	case errors.Is(err, rulings.ErrNotFound):
		http.Error(w, "no ruling has this ID", http.StatusNotFound)
	case errors.Is(err, rulings.ErrStale):
		backTo(w, r, "error", "stale")
	case errors.Is(err, rulings.ErrNotYourStep):
		backTo(w, r, "error", "step")
	case errors.Is(err, rulings.ErrNoChange):
		backTo(w, r, "error", "same")
	case errors.Is(err, rulings.ErrNotValid):
		backTo(w, r, "error", "date")
	case err != nil:
		s.log.Error("save an edit", "error", err)
		http.Error(w, "the edit could not be saved", http.StatusInternalServerError)
	default:
		// The edit is a new draft: the ruling page shows its new step.
		http.Redirect(w, r, web.RulingURL(r.PathValue("id"))+"?done=edited", http.StatusSeeOther)
	}
}

// reviewEnd saves a proposal to withdraw or delete a ruling, or to merge it
// into another ruling as a duplicate.
func (s *Server) reviewEnd(w http.ResponseWriter, r *http.Request) {
	base, err := strconv.Atoi(r.PostFormValue("revision"))
	if err != nil {
		http.Error(w, "the form is not valid", http.StatusBadRequest)

		return
	}

	e := rulings.Ending{
		Change:       r.PostFormValue("change"),
		Note:         strings.TrimSpace(r.PostFormValue("note")),
		Edit:         r.PostFormValue("edit") == "1",
		KeepQuestion: !mergeChecked(r, "merge-question"),
		KeepAnswer:   !mergeChecked(r, "merge-answer"),
		MergeSources: mergeChecked(r, "merge-sources"),
	}

	e.Original, err = s.originalIn(r.Context(), r.PostFormValue("original"))
	if err == nil && e.Edit && rulings.IsUUID(e.Original) && mergeChecked(r, "merge-cards") {
		e.Cards, err = s.mergedCards(r.Context(), r.PathValue("id"), e.Original)
		if errors.Is(err, rulings.ErrNotFound) {
			err = rulings.ErrBadOriginal
		}
	}

	if err == nil {
		err = s.rulings.ProposeEnd(r.Context(), r.PathValue("id"), base, reviewer(r), e)
	}

	switch {
	case errors.Is(err, rulings.ErrNotFound):
		http.Error(w, "no ruling has this ID", http.StatusNotFound)
	case errors.Is(err, rulings.ErrNotValid):
		http.Error(w, "the form is not valid", http.StatusBadRequest)
	case errors.Is(err, rulings.ErrBadOriginal):
		backTo(w, r, "error", "original")
	case errors.Is(err, rulings.ErrStale):
		backTo(w, r, "error", "stale")
	case errors.Is(err, rulings.ErrNotYourStep):
		backTo(w, r, "error", "step")
	case err != nil:
		s.log.Error("save a proposal to end a ruling", "error", err)
		http.Error(w, "the proposal could not be saved", http.StatusInternalServerError)
	default:
		http.Redirect(w, r, web.RulingURL(r.PathValue("id"))+"?done=ended", http.StatusSeeOther)
	}
}

// mergeChecked reads a merge checkbox. A form without the merge options
// merges everything, as the checkboxes start checked.
func mergeChecked(r *http.Request, name string) bool {
	return r.PostFormValue("merge-options") == "" || r.PostFormValue(name) != ""
}

// errNoCard is a cards field with a title that names no card.
var errNoCard = errors.New("no card has the title")

// cardsIn reads a cards field: card titles split with commas, in their
// Archon Arcana page form, such as "Old Egad (Evil Twin)". It finds the
// cards the way the import reads RulesPages, and returns the titles that
// name no card.
// minTextCard is the shortest text that textCards looks for in the card
// titles. A shorter text matches too many cards.
const minTextCard = 3

// textCards are the IDs of the cards whose title has the text t, case
// ignored, so that the text search finds a ruling by the title of its card.
func textCards(snap *cards.Snapshot, t string) []string {
	t = strings.ToLower(strings.TrimSpace(t))
	if snap == nil || len([]rune(t)) < minTextCard {
		return nil
	}

	var out []string

	for id, title := range snap.Titles() {
		if strings.Contains(strings.ToLower(title), t) {
			out = append(out, id)
		}
	}

	slices.Sort(out)

	return out
}

func (s *Server) cardsIn(field string) (rulings.Cards, []string) {
	m := s.matcher()

	var (
		c       rulings.Cards
		names   []string
		missing []string
	)

	for t := range strings.SplitSeq(field, ",") {
		if t = strings.TrimSpace(t); t == "" || slices.Contains(names, t) {
			continue
		}

		ids := m.Cards(rulings.RuleData{Pages: "•" + t + "•"})
		if len(ids) == 0 {
			missing = append(missing, t)

			continue
		}

		names = append(names, t)
		c.IDs = append(c.IDs, ids...)
	}

	slices.Sort(c.IDs)
	c.IDs = slices.Compact(c.IDs)

	if len(names) > 0 {
		c.Pages = "•" + strings.Join(names, "•") + "•"
	}

	return c, missing
}

// changedCards reads the cards field of an edit of a ruling. It returns nil
// when the cards stay the same, so that the edit keeps RulesPages.
func (s *Server) changedCards(ctx context.Context, id, field string) (*rulings.Cards, error) {
	c, missing := s.cardsIn(field)
	if len(missing) > 0 {
		return nil, errNoCard
	}

	ru, _, err := s.rulings.Get(ctx, id)
	if err != nil {
		return nil, err
	}

	if slices.Equal(c.IDs, ru.Latest.Cards) {
		return nil, nil
	}

	return &c, nil
}

// mergedCards are the cards of an original after a merge of a duplicate
// into it: the cards of both. It returns nil when the original has them
// all.
func (s *Server) mergedCards(ctx context.Context, dup, orig string) (*rulings.Cards, error) {
	d, _, err := s.rulings.Get(ctx, dup)
	if err != nil {
		return nil, err
	}

	o, _, err := s.rulings.Get(ctx, orig)
	if err != nil {
		return nil, err
	}

	ids := slices.Sorted(slices.Values(append(slices.Clone(o.Latest.Cards), d.Latest.Cards...)))
	ids = slices.Compact(ids)

	if slices.Equal(ids, o.Latest.Cards) {
		return nil, nil
	}

	snap := s.snapshot()

	var names []string

	for _, id := range ids {
		title := id
		if c, ok := snap.Card(id); ok {
			title = c.Title
		}

		if n := web.CardPageName(id, title); !slices.Contains(names, n) {
			names = append(names, n)
		}
	}

	return &rulings.Cards{IDs: ids, Pages: "•" + strings.Join(names, "•") + "•"}, nil
}

// originalIn is the ruling ID in a pasted ID, link or import key, such as
// community-commentary:85 or the old aa-commentary:85. It is "" for an
// empty field.
func (s *Server) originalIn(ctx context.Context, field string) (string, error) {
	id := uuidIn(field)
	if id == "" || rulings.IsUUID(id) {
		return id, nil
	}

	key, err := s.rulings.IDByKey(ctx, rulings.RecordID(id))
	if errors.Is(err, rulings.ErrNotFound) {
		return "", rulings.ErrBadOriginal
	}

	return key, err
}

// findLimit is the most rulings that a search for an original shows.
const findLimit = 8

// findRulings answers the search for an original ruling with the matches as
// JSON. The parameter not leaves out the ruling that the search is for.
func (s *Server) findRulings(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	list, err := s.rulings.List(r.Context(), rulings.Filter{})
	if err != nil {
		s.log.Error("search the rulings", "error", err)
		http.Error(w, "the rulings could not be read", http.StatusInternalServerError)

		return
	}

	list = slices.DeleteFunc(list, func(x rulings.Ruling) bool {
		return x.ID == q.Get("not") || (q.Get("kind") != "" && x.Kind != q.Get("kind"))
	})
	names := s.names(s.snapshot())
	out := []web.Found{}

	xs := rulings.Find(list, q.Get("q"), findLimit)
	for i := range xs {
		x := &xs[i]

		out = append(out, web.NewFound(web.NewRulingItem(*x, names)))
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "private, no-store")

	if err := json.NewEncoder(w).Encode(out); err != nil {
		s.log.Warn("write the search", "error", err)
	}
}

// uuidRe finds a ruling ID in a pasted link.
var uuidRe = regexp.MustCompile(
	`[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}`,
)

// uuidIn returns the last ruling ID in a pasted ID or link, or the text.
func uuidIn(s string) string {
	all := uuidRe.FindAllString(s, -1)
	if len(all) == 0 {
		return strings.TrimSpace(s)
	}

	return strings.ToLower(all[len(all)-1])
}

// reviewDismiss dismisses the requests for changes of the newest revision.
func (s *Server) reviewDismiss(w http.ResponseWriter, r *http.Request) {
	revision, err := strconv.Atoi(r.PostFormValue("revision"))
	if err != nil {
		http.Error(w, "the form is not valid", http.StatusBadRequest)

		return
	}

	err = s.rulings.DismissChanges(r.Context(), r.PathValue("id"), revision, reviewer(r))

	switch {
	case errors.Is(err, rulings.ErrNotFound):
		http.Error(w, "no ruling has this ID", http.StatusNotFound)
	case errors.Is(err, rulings.ErrStale):
		backTo(w, r, "error", "stale")
	case errors.Is(err, rulings.ErrNotYourStep):
		backTo(w, r, "error", "step")
	case err != nil:
		s.log.Error("dismiss the changes", "error", err)
		http.Error(w, "the dismissal could not be saved", http.StatusInternalServerError)
	default:
		backTo(w, r, "done", "dismissed")
	}
}

// reviewDiscard ends an open edit of a ruling from Archon Arcana.
func (s *Server) reviewDiscard(w http.ResponseWriter, r *http.Request) {
	revision, err := strconv.Atoi(r.PostFormValue("revision"))
	if err != nil {
		http.Error(w, "the form is not valid", http.StatusBadRequest)

		return
	}

	err = s.rulings.Discard(r.Context(), r.PathValue("id"), revision, reviewer(r))

	switch {
	case errors.Is(err, rulings.ErrNotFound):
		http.Error(w, "no ruling has this ID", http.StatusNotFound)
	case errors.Is(err, rulings.ErrStale):
		backTo(w, r, "error", "stale")
	case errors.Is(err, rulings.ErrNotYourStep), errors.Is(err, rulings.ErrNotValid):
		backTo(w, r, "error", "step")
	case err != nil:
		s.log.Error("discard the edit", "error", err)
		http.Error(w, "the discard could not be saved", http.StatusInternalServerError)
	case r.PostFormValue("change") == rulings.ChangeFlag:
		backTo(w, r, "done", "unflagged")
	default:
		backTo(w, r, "done", "discarded")
	}
}

// reviewDeleteOwn deletes a proposal or draft that only its author touched.
func (s *Server) reviewDeleteOwn(w http.ResponseWriter, r *http.Request) {
	// The ruling is gone after the delete, so read its name first.
	name := ""
	if ru, _, err := s.rulings.Get(r.Context(), r.PathValue("id")); err == nil {
		name = web.RulingName(ru)
	}

	err := s.rulings.DeleteOwn(r.Context(), r.PathValue("id"), reviewer(r))

	switch {
	case errors.Is(err, rulings.ErrNotFound):
		http.Error(w, "no ruling has this ID", http.StatusNotFound)
	case errors.Is(err, rulings.ErrNotYourStep):
		backTo(w, r, "error", "step")
	case err != nil:
		s.log.Error("delete a ruling", "error", err)
		http.Error(w, "the ruling could not be deleted", http.StatusInternalServerError)
	default:
		q := url.Values{"done": {"deleted"}, "name": {name}}
		http.Redirect(w, r, web.QueuePath+"?"+q.Encode(), http.StatusSeeOther)
	}
}

// reviewFlag brings a published ruling up for review with a comment.
func (s *Server) reviewFlag(w http.ResponseWriter, r *http.Request) {
	base, err := strconv.Atoi(r.PostFormValue("revision"))
	if err != nil {
		http.Error(w, "the form is not valid", http.StatusBadRequest)

		return
	}

	note := strings.TrimSpace(r.PostFormValue("note"))
	err = s.rulings.Flag(r.Context(), r.PathValue("id"), base, reviewer(r), note)

	switch {
	case errors.Is(err, rulings.ErrNotFound):
		http.Error(w, "no ruling has this ID", http.StatusNotFound)
	case errors.Is(err, rulings.ErrStale):
		backTo(w, r, "error", "stale")
	case errors.Is(err, rulings.ErrNotValid):
		backTo(w, r, "error", "comment")
	case errors.Is(err, rulings.ErrNotYourStep):
		backTo(w, r, "error", "step")
	case err != nil:
		s.log.Error("flag a ruling", "error", err)
		http.Error(w, "the request could not be saved", http.StatusInternalServerError)
	default:
		backTo(w, r, "done", "flagged")
	}
}

// reviewRetract takes back the verdict of the reviewer on the newest
// revision.
func (s *Server) reviewRetract(w http.ResponseWriter, r *http.Request) {
	revision, err := strconv.Atoi(r.PostFormValue("revision"))
	if err != nil {
		http.Error(w, "the form is not valid", http.StatusBadRequest)

		return
	}

	_, err = s.rulings.Retract(r.Context(), r.PathValue("id"), revision, reviewer(r), "", "")

	switch {
	case errors.Is(err, rulings.ErrNotFound):
		http.Error(w, "no ruling has this ID", http.StatusNotFound)
	case errors.Is(err, rulings.ErrStale):
		backTo(w, r, "error", "stale")
	case errors.Is(err, rulings.ErrNotYourStep):
		backTo(w, r, "error", "step")
	case err != nil:
		s.log.Error("retract a verdict", "error", err)
		http.Error(w, "the verdict could not be taken back", http.StatusInternalServerError)
	default:
		backTo(w, r, "done", "retracted")
	}
}

// reviewNote changes the comment of the reviewer on their verdict.
func (s *Server) reviewNote(w http.ResponseWriter, r *http.Request) {
	revision, err := strconv.Atoi(r.PostFormValue("revision"))
	if err != nil {
		http.Error(w, "the form is not valid", http.StatusBadRequest)

		return
	}

	note := strings.TrimSpace(r.PostFormValue("note"))
	err = s.rulings.EditNote(r.Context(), r.PathValue("id"), revision, reviewer(r), note)

	switch {
	case errors.Is(err, rulings.ErrNotFound):
		http.Error(w, "you have no verdict on this revision", http.StatusNotFound)
	case err != nil:
		s.log.Error("edit a comment", "error", err)
		http.Error(w, "the comment could not be saved", http.StatusInternalServerError)
	default:
		backTo(w, r, "done", "noted")
	}
}

func (s *Server) newRuling(w http.ResponseWriter, r *http.Request) {
	s.renderNewRuling(w, r, web.NewRulingView{})
}

func (s *Server) renderNewRuling(w http.ResponseWriter, r *http.Request, n web.NewRulingView) {
	n.Tabs = s.tabs(r, web.TabNew)
	v := s.view(r, "New record", "Add a new KeyForge record.", "")
	s.renderPrivate(w, r, web.NewRulingPage(v, n))
}

// createRuling saves a new ruling proposal as a draft. A card title that
// names no card shows the form again with the values.
func (s *Server) createRuling(w http.ResponseWriter, r *http.Request) {
	n := web.NewRulingView{
		Kind:     r.PostFormValue("kind"),
		Question: strings.TrimSpace(r.PostFormValue("question")),
		Answer:   strings.TrimSpace(r.PostFormValue("answer")),
		Cards:    strings.TrimSpace(r.PostFormValue("cards")),
		Note:     strings.TrimSpace(r.PostFormValue("note")),
		Source:   strings.TrimSpace(r.PostFormValue("source")),
		Date:     strings.TrimSpace(r.PostFormValue("date")),
	}

	p := rulings.Proposed{
		Kind: n.Kind, Question: n.Question, Answer: n.Answer, Note: n.Note,
		Source: rulings.SourceWiki(n.Source), Date: n.Date,
	}
	cards, missing := s.cardsIn(n.Cards)
	p.Cards, p.Pages = cards.IDs, cards.Pages

	switch {
	case len(missing) > 0:
		n.Error = "No card has the title " + strings.Join(missing, ", ") + "."
	case !slices.Contains(web.ReviewKinds, n.Kind):
		n.Error = web.NewRulingErrors["kind"]
	case (&rulings.Content{}).SetDate(n.Date) != nil:
		n.Error = web.NewRulingErrors["date"]
	case n.Answer == "" && n.Question == "" && n.Note == "":
		n.Error = web.NewRulingErrors["empty"]
	}

	if n.Error != "" {
		w.WriteHeader(http.StatusUnprocessableEntity)
		s.renderNewRuling(w, r, n)

		return
	}

	slices.Sort(p.Cards)
	p.Cards = slices.Compact(p.Cards)

	id, err := s.rulings.Create(r.Context(), p, reviewer(r))
	if err != nil {
		s.log.Error("create a ruling", "error", err)
		http.Error(w, "the ruling could not be saved", http.StatusInternalServerError)

		return
	}

	done := "created"
	if n.Answer == "" {
		done = "idea"
	}

	http.Redirect(w, r, web.RulingURL(id)+"?done="+done, http.StatusSeeOther)
}

// relatedLimit is the most other rulings that a ruling page shows.
const relatedLimit = 10

// related returns other rulings on the cards of a ruling.
func (s *Server) related(ctx context.Context, ru rulings.Ruling) ([]web.RulingItem, error) {
	// An open proposal looks for a ruling like it on every card, since its
	// cards may be missing or wrong. Another ruling looks only on its cards.
	if !ru.Open() && len(ru.Latest.Cards) == 0 {
		return nil, nil
	}

	// Each ruling page reads this, so it uses the set that reads only the
	// changed rulings again, not a whole list.
	list, err := s.rulings.Unremoved(ctx)
	if err != nil {
		return nil, err
	}

	text := rulings.TextOf(ru.Latest.Content)
	names := s.names(s.snapshot())

	var similar, others []web.RulingItem

	for i := range list {
		x := &list[i]

		if x.ID == ru.ID || (!ru.Open() && !sharesCard(ru, *x)) {
			continue
		}

		item := web.NewRulingItem(*x, names)
		if p := rulings.Similarity(text, rulings.TextOf(x.Latest.Content)); p >= rulings.SimilarAt {
			item.Similar = int(p * 100)
			similar = append(similar, item)
		} else if sharesCard(ru, *x) {
			others = append(others, item)
		}
	}

	slices.SortStableFunc(similar, func(a, b web.RulingItem) int { return b.Similar - a.Similar })

	similar = append(similar, others...)

	return similar[:min(len(similar), relatedLimit)], nil
}

func sharesCard(a, b rulings.Ruling) bool {
	return slices.ContainsFunc(a.Latest.Cards, func(c string) bool {
		return slices.Contains(b.Latest.Cards, c)
	})
}

// similarUnlinked are the published rulings of the kind without an Archon
// Arcana block that look like a block that is new on Archon Arcana, the
// closest first.
func similarUnlinked(
	list []rulings.Ruling,
	kind string,
	rd rulings.RuleData,
	names web.Names,
) []web.RulingItem {
	var out []web.RulingItem

	for i := range list {
		x := &list[i]
		if x.Kind != kind || x.Status != rulings.StatusPublished || rulings.HasBlock(*x) {
			continue
		}

		if p := rulings.Similarity(
			rd.Text,
			rulings.TextOf(x.Latest.Content),
		); p >= rulings.SimilarAt {
			item := web.NewRulingItem(*x, names)
			item.Similar = int(p * 100)
			out = append(out, item)
		}
	}

	slices.SortStableFunc(out, func(a, b web.RulingItem) int { return b.Similar - a.Similar })

	return out
}

// similarOpen are the open proposals that look like a block that is new on
// Archon Arcana, the closest first.
func similarOpen(
	list []rulings.Ruling,
	rd rulings.RuleData,
	names web.Names,
) []web.RulingItem {
	text := rd.Text

	var out []web.RulingItem

	for i := range list {
		x := &list[i]

		if !x.Open() {
			continue
		}

		if p := rulings.Similarity(text, rulings.TextOf(x.Latest.Content)); p >= rulings.SimilarAt {
			item := web.NewRulingItem(*x, names)
			item.Similar = int(p * 100)
			out = append(out, item)
		}
	}

	slices.SortStableFunc(out, func(a, b web.RulingItem) int { return b.Similar - a.Similar })

	return out
}

// reviewExport shows the wikitext of an Archon Arcana page with the newest
// rulings, to copy into the wiki editor.
func (s *Server) reviewExport(w http.ResponseWriter, r *http.Request) {
	p, ok := rulings.PageByKey(r.PathValue("page"))
	if !ok {
		http.Error(w, "no Archon Arcana page has this name", http.StatusNotFound)

		return
	}

	ctx := r.Context()
	e := web.ExportView{Page: p, Tabs: s.tabs(r, web.TabExport), Take: canExport(r)}

	source, at, err := s.rulings.Page(ctx, p.Key)
	if errors.Is(err, rulings.ErrNoPage) {
		e.Missing, err = true, nil
	}

	var list []rulings.Ruling
	if err == nil && !e.Missing {
		list, err = s.exportList(ctx, rulings.Filter{Kind: p.Kind, Removed: true})
	}

	if err != nil {
		s.log.Error("read the export", "page", p.Key, "error", err)
		http.Error(w, "the export could not be read", http.StatusInternalServerError)

		return
	}

	if !e.Missing {
		e.Imported = at.UTC().Format(time.DateOnly)
		e.Taken = r.URL.Query().Get("done") == "taken"
		e.Closed = r.URL.Query().Get("done") == "closed"
		e.Linked = r.URL.Query().Get("done") == "linked"
		e.Kept = r.URL.Query().Get("done") == "kept"

		live, err := s.aa(ctx, p)
		if err != nil {
			s.log.Warn("read the live Archon Arcana page", "page", p.Key, "error", err)
			e.LiveError, live = true, source
		}

		built := rulings.Build(live, source, p, list)
		e.Text, e.Spacing, e.Unimported = built.Text, built.Spacing, built.Unimported
		e.Blocks = web.NewExportBlocks(built.Changes)

		e.Saved = r.URL.Query().Get("done") == "aasaved"
		e.SaveError = web.DocErrors[r.URL.Query().Get("error")]

		if !e.LiveError && s.canSaveRulings(r) {
			e.Save = web.AASave{
				Allowed:  true,
				Action:   web.ExportPath + "/" + p.Key + "/save",
				LiveSum:  LiveSum(live),
				Title:    p.Title,
				LostWhat: "ruling",
				Kept:     built.Unimported,
				Changes: e.Count(
					rulings.BlockOurs,
				) + e.Count(
					rulings.BlockNew,
				) + e.Count(
					rulings.BlockBoth,
				),
			}
		}

		if err := s.addSimilar(ctx, p.Kind, e.Blocks); err != nil {
			s.log.Error("find the proposals like the new blocks", "page", p.Key, "error", err)
		}
	}

	v := s.view(r, "Export "+p.Name, "The Archon Arcana wikitext of the rulings.", "")
	s.renderPrivate(w, r, web.ExportPage(v, e))
}

// reviewGlossaryExport lists the glossary rules whose published text differs
// from their Archon Arcana page. Each rule is its own page, so each change
// has its own text to paste.
func (s *Server) reviewGlossaryExport(w http.ResponseWriter, r *http.Request) {
	pages, changes, err := s.glossaryChanges(r.Context())
	if err != nil {
		s.log.Error("read the glossary export", "error", err)
		http.Error(w, "the export could not be read", http.StatusInternalServerError)

		return
	}

	q := r.URL.Query()
	saved, _ := strconv.Atoi(q.Get("saved"))
	e := web.GlossaryExportView{
		Tabs:    s.tabs(r, web.TabExport),
		Missing: len(pages) == 0,
		Changes: s.liveGlossary(r.Context(), changes),
		Save:    s.canSaveRulings(r),
		Saved:   saved,
		Failed:  splitList(q.Get("failed")),
		Changed: splitList(q.Get("changed")),
	}
	v := s.view(r, "Export the glossary", "The Archon Arcana wikitext of the glossary rules.", "")
	s.renderPrivate(w, r, web.GlossaryExportPage(v, e))
}

// splitList splits a list of a query value. An empty value is no list.
func splitList(v string) []string {
	if v == "" {
		return nil
	}

	return strings.Split(v, "|")
}

// exportList lists the rulings as the export writes them: a source that
// cites a Codex record reads as its Archon Arcana citation.
func (s *Server) exportList(ctx context.Context, f rulings.Filter) ([]rulings.Ruling, error) {
	list, err := s.rulings.List(ctx, f)
	if err != nil {
		return nil, err
	}

	return s.rulings.ResolveSources(ctx, list)
}

// glossaryChanges reads the saved glossary pages and the published rules
// that differ from them.
func (s *Server) glossaryChanges(
	ctx context.Context,
) (map[string]string, []rulings.GlossaryChange, error) {
	pages, err := s.rulings.Pages(ctx, rulings.PageGlossary+":")

	if err == nil {
		var sections map[string]string

		sections, err = s.rulings.Pages(ctx, rulings.SectionPrefix)
		maps.Copy(pages, sections)
	}

	var list []rulings.Ruling
	if err == nil {
		list, err = s.exportList(ctx, rulings.Filter{Status: rulings.StatusPublished})
	}

	if err != nil {
		return nil, nil, err
	}

	return pages, rulings.GlossaryChanges(list, pages), nil
}

// liveGlossary compares each glossary change with its live page. A page
// whose live text has the words of the published rule is left out: it needs
// no save.
func (s *Server) liveGlossary(
	ctx context.Context,
	changes []rulings.GlossaryChange,
) []web.GlossaryItem {
	var out []web.GlossaryItem

	for _, c := range changes {
		live, err := s.glossaryLive(ctx, c)
		if err != nil {
			s.log.Warn("read the live glossary page", "page", c.EditTitle(), "error", err)

			item := web.NewGlossaryItem(c, c.Live)
			item.LiveError = true
			out = append(out, item)

			continue
		}

		text := c.LiveText(live)
		if !c.New && rulings.SameWords(text, c.Ours) {
			continue
		}

		item := web.NewGlossaryItem(c, text)
		item.LiveSum = LiveSum(live)
		item.Edited = !c.New && !rulings.SameWords(text, c.Live)
		out = append(out, item)
	}

	return out
}

// glossaryLive reads the live page that a glossary change edits. A missing
// page reads as "".
func (s *Server) glossaryLive(ctx context.Context, c rulings.GlossaryChange) (string, error) {
	if s.aa == nil {
		return "", errAAMissing
	}

	live, err := s.aa(ctx, glossaryPage(c))
	if errors.Is(err, errAAMissing) {
		return "", nil
	}

	return live, err
}

// glossaryPage is the Archon Arcana page that a glossary change edits.
func glossaryPage(c rulings.GlossaryChange) rulings.AAPage {
	return rulings.AAPage{Key: rulings.PageGlossary + ":" + c.EditTitle(), Title: c.EditTitle()}
}

// glossarySave saves glossary changes to Archon Arcana: the one of the
// form value title, or all of them. Each page must still be the live page
// that the reader saw, by its sum in the form value "sum:" and the title.
func (s *Server) glossarySave(w http.ResponseWriter, r *http.Request) {
	if !s.canSaveRulings(r) {
		http.Error(w, "you may not save to Archon Arcana", http.StatusForbidden)

		return
	}

	ctx := r.Context()

	_, changes, err := s.glossaryChanges(ctx)
	if err != nil {
		s.log.Error("read the glossary export", "error", err)
		http.Error(w, "the export could not be read", http.StatusInternalServerError)

		return
	}

	only := r.PostFormValue("title")

	defer s.exportsChanged()

	var (
		saved           int
		failed, changed []string
	)

	for _, c := range changes {
		sum := r.PostFormValue("sum:" + c.Title)
		if (only != "" && c.Title != only) || sum == "" {
			continue
		}

		switch err := s.saveGlossaryChange(ctx, c, sum); {
		case err == nil:
			saved++
		case errors.Is(err, rulings.ErrLiveChanged), errors.Is(err, errAAChanged):
			changed = append(changed, c.Title)
		default:
			s.log.Error("save the glossary page", "title", c.Title, "error", err)
			failed = append(failed, c.Title)
		}
	}

	q := url.Values{"saved": {strconv.Itoa(saved)}}
	if len(failed) > 0 {
		q.Set("failed", strings.Join(failed, "|"))
	}

	if len(changed) > 0 {
		q.Set("changed", strings.Join(changed, "|"))
	}

	http.Redirect(w, r, web.ExportPath+"/"+rulings.PageGlossary+"?"+q.Encode(), http.StatusSeeOther)
}

// saveGlossaryChange saves one glossary change over the live page with the
// sum expect, then saves the new text as the import, so the change leaves
// the export.
func (s *Server) saveGlossaryChange(
	ctx context.Context,
	c rulings.GlossaryChange,
	expect string,
) error {
	page := glossaryPage(c)

	err := s.aaWiki.Save(ctx, page.Title, expect,
		"Export of the published glossary rule from codex.keyforge.cards",
		func(live string) (string, error) {
			text, err := c.Apply(live)
			if err != nil {
				return "", err
			}

			if c.SectionName != "" {
				return text, s.rulings.SavePage(ctx, c.SavedKey(), c.Ours)
			}

			return text, nil
		})

	s.aaForget(page.Key)

	if err != nil {
		return err
	}

	if c.SectionName != "" {
		return nil
	}

	live, err := s.glossaryLive(ctx, c)
	if err != nil {
		return err
	}

	if err := s.rulings.SavePage(ctx, c.SavedKey(), live); err != nil {
		return err
	}

	if c.New {
		return s.rulings.LinkBlock(ctx, c.RulingID, c.SavedKey())
	}

	return nil
}

// addSimilar adds the open proposals and the published rulings without a
// block that look like each block that is new on Archon Arcana. kind is the
// kind of the page.
func (s *Server) addSimilar(ctx context.Context, kind string, blocks []web.ExportBlock) error {
	if !slices.ContainsFunc(blocks, func(b web.ExportBlock) bool {
		return b.State == rulings.BlockAANew
	}) {
		return nil
	}

	open, err := s.rulings.List(ctx, rulings.Filter{})
	if err != nil {
		return err
	}

	snap := s.snapshot()

	for i := range blocks {
		if blocks[i].State == rulings.BlockAANew {
			rd, _ := rulings.LiveBlock(blocks[i].Live, 0)
			blocks[i].Similar = similarOpen(open, rd, s.names(snap))
			blocks[i].Linkable = similarUnlinked(open, kind, rd, s.names(snap))
		}
	}

	return nil
}

// exportTake makes the text of one block of the live Archon Arcana page the
// newest revision of its ruling, the same way as the import.
func (s *Server) exportTake(w http.ResponseWriter, r *http.Request) {
	defer s.exportsChanged()

	p, ok := rulings.PageByKey(r.PathValue("page"))
	if !ok {
		http.Error(w, "no Archon Arcana page has this name", http.StatusNotFound)

		return
	}

	i, err := strconv.Atoi(r.PostFormValue("index"))
	if err != nil || i < 0 {
		http.Error(w, "the block is not valid", http.StatusBadRequest)

		return
	}

	ctx := r.Context()

	live, err := s.aa(ctx, p)
	if err != nil {
		s.log.Warn("read the live Archon Arcana page", "page", p.Key, "error", err)
		http.Error(w, "Archon Arcana could not be read now", http.StatusBadGateway)

		return
	}

	rd, ok := rulings.LiveBlock(live, i)
	if !ok {
		http.Error(w, "the live page has no such block", http.StatusNotFound)

		return
	}

	// The import keys count the blocks of the saved import, so find the
	// place of the live block there.
	source, _, err := s.rulings.Page(ctx, p.Key)
	if err != nil {
		s.log.Error("read the saved page", "page", p.Key, "error", err)
		http.Error(w, "the saved page could not be read", http.StatusInternalServerError)

		return
	}

	align := rulings.AlignBlocks(rulings.ParseRuleData(source), rulings.ParseRuleData(live))

	if r.PostFormValue("keep") != "" {
		s.keepBlock(w, r, p.Key, source, live, i)

		return
	}

	link := r.PostFormValue("link")
	if link != "" && align[i] >= 0 {
		http.Error(w, "the block has a ruling already: reload the export", http.StatusConflict)

		return
	}

	j := align[i]
	if j < 0 {
		// A ruling that is new on Archon Arcana goes into the saved import
		// first, so that it has an import key.
		saved, n, err := rulings.InsertBlock(source, live, i)
		if err != nil {
			http.Error(
				w,
				"the import has no place for this block: run the import",
				http.StatusConflict,
			)

			return
		}

		if err := s.rulings.SyncPage(ctx, p.Key, saved); err != nil {
			s.log.Error("save the page with a new block", "page", p.Key, "error", err)
			http.Error(w, "the change could not be saved", http.StatusInternalServerError)

			return
		}

		j = n
	}

	if link != "" {
		s.linkBlock(w, r, p.Key, link, j)

		return
	}

	rd.Index = j

	ims := rulings.FromRuleData(p.Key, []rulings.RuleData{rd}, s.matcher())
	if _, err := s.rulings.Import(ctx, ims); err != nil {
		s.log.Error("take the Archon Arcana text", "page", p.Key, "index", i, "error", err)
		http.Error(w, "the change could not be saved", http.StatusInternalServerError)

		return
	}

	done := "taken"

	if c := r.PostFormValue("close"); c != "" && len(ims) == 1 {
		if err := s.closeInto(ctx, c, ims[0].ImportKey, reviewer(r)); err != nil {
			s.log.Error("close the proposal", "page", p.Key, "error", err)
			http.Error(w, "the ruling is imported, but the proposal could not be closed",
				http.StatusInternalServerError)

			return
		}

		done = "closed"
	}

	http.Redirect(w, r, web.ExportPath+"/"+p.Key+"?done="+done, http.StatusSeeOther)
}

// keepBlock saves the live block i in the saved import, so that the export
// writes the newest revision over the Archon Arcana edit of the block.
func (s *Server) keepBlock(
	w http.ResponseWriter,
	r *http.Request,
	page, source, live string,
	i int,
) {
	saved, err := rulings.ReplaceBlock(source, live, i)
	if err != nil {
		http.Error(w, "the block has no imported block: reload the export", http.StatusConflict)

		return
	}

	if err := s.rulings.SyncPage(r.Context(), page, saved); err != nil {
		s.log.Error("keep the Codex text", "page", page, "index", i, "error", err)
		http.Error(w, "the change could not be saved", http.StatusInternalServerError)

		return
	}

	http.Redirect(w, r, web.ExportPath+"/"+page+"?done=kept", http.StatusSeeOther)
}

// linkSame links each block of the live page that holds the newest revision
// of a ruling with no block, such as a ruling that an export just added.
func (s *Server) linkSame(ctx context.Context, p rulings.AAPage, list []rulings.Ruling) error {
	live, err := s.aa(ctx, p)
	if err != nil {
		return err
	}

	source, _, err := s.rulings.Page(ctx, p.Key)
	if err != nil {
		return err
	}

	for _, c := range rulings.Build(live, source, p, list).Changes {
		if c.State != rulings.BlockAALink || !c.Same {
			continue
		}

		saved, j, err := rulings.InsertBlock(source, live, c.Index)
		if err != nil {
			continue
		}

		if err := s.rulings.SyncPage(ctx, p.Key, saved); err != nil {
			return err
		}

		source = saved

		if err := s.rulings.LinkBlock(ctx, c.RulingID, p.Key+":"+strconv.Itoa(j)); err != nil {
			return err
		}
	}

	return nil
}

// linkBlock gives a published ruling of the review the import key of the
// live block that holds it, so that the export compares them and does not
// add the ruling again.
func (s *Server) linkBlock(w http.ResponseWriter, r *http.Request, page, id string, j int) {
	key := page + ":" + strconv.Itoa(j)

	err := s.rulings.LinkBlock(r.Context(), id, key)
	if errors.Is(err, rulings.ErrNotFound) {
		http.Error(w, "the ruling has an Archon Arcana block already", http.StatusConflict)

		return
	}

	if err != nil {
		s.log.Error("link the ruling to its block", "key", key, "error", err)
		http.Error(w, "the link could not be saved", http.StatusInternalServerError)

		return
	}

	http.Redirect(w, r, web.ExportPath+"/"+page+"?done=linked", http.StatusSeeOther)
}

// closeInto closes an open proposal as a duplicate of the imported ruling
// with the key, so that the proposal goes into the history of the ruling.
func (s *Server) closeInto(ctx context.Context, proposal, key string, rv rulings.Reviewer) error {
	orig, err := s.rulings.IDByKey(ctx, key)
	if err != nil {
		return err
	}

	ru, _, err := s.rulings.Get(ctx, proposal)
	if err != nil {
		return err
	}

	if !ru.Open() {
		return rulings.ErrNotYourStep
	}

	return s.rulings.ProposeEnd(ctx, proposal, ru.Latest.Number, rv, rulings.Ending{
		Change: rulings.ChangeDuplicate, Original: orig, Note: "Archon Arcana has it as " + key,
	})
}

// matcher finds the cards of a ruling in the current card dataset.
func (s *Server) matcher() *rulings.Matcher {
	match := map[string]rulings.MatchCard{}

	if s.cards != nil {
		if snap := s.cards.Current(); snap != nil {
			for id := range snap.Titles() {
				if c, ok := snap.Card(id); ok {
					match[id] = rulings.MatchCard{Title: c.Title, Text: c.Text, Type: c.Type}
				}
			}
		}
	}

	return rulings.NewMatcher(match)
}

func (s *Server) snapshot() *cards.Snapshot {
	if s.cards == nil {
		return nil
	}

	return s.cards.Current()
}

func (s *Server) reviewList(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	l := web.ReviewList{
		Kind:      q.Get("kind"),
		Status:    q.Get("status"),
		Card:      strings.TrimSpace(q.Get("card")),
		Text:      strings.TrimSpace(q.Get("q")),
		Reviews:   q.Get("reviews"),
		Unmatched: q.Get("unmatched") != "",
		NotOnAA:   q.Get("notaa") != "",
		Sort:      q.Get("sort"),
		Editor:    q.Get("editor"),
		Done:      web.DoneText(q.Get("done"), ""),
		Tabs:      s.tabs(r, web.TabRulings),
		Query:     q,
	}

	snap := s.snapshot()
	f := rulings.Filter{
		Kind: l.Kind, Status: l.Status, Text: l.Text, TextCards: textCards(snap, l.Text),
		Unmatched: l.Unmatched, Reviews: l.Reviews, NotOnAA: l.NotOnAA, Me: reviewer(r).ID,
	}

	// The card field holds card titles split by commas: a ruling on one of
	// them matches.
	if l.Card != "" {
		var cs rulings.Cards

		cs, l.MissingCards = s.cardsIn(l.Card)
		f.Cards = cs.IDs
	}

	ctx := r.Context()

	var err error

	if len(l.MissingCards) == 0 {
		var list []rulings.Ruling

		// List once without the kind and the status, so that each chip can
		// count the records that the other filters pass.
		all := f
		all.Kind, all.Status, all.Removed = "", "", true
		list, err = s.rulings.List(ctx, all)
		names := s.names(snap)
		shown := facetRecords(&l, f, list)

		sortRecords(shown, l.Sort)

		if err == nil {
			l.Cards, err = s.recordCards.html(ctx, shown, snap, s.built.Load(), names)
		}
	}

	if err != nil {
		s.log.Error("read the rulings", "error", err)
		http.Error(w, "the rulings could not be read", http.StatusInternalServerError)

		return
	}

	v := s.view(r, "Records", "All the KeyForge records of Codex.", "")
	s.renderPrivate(w, r, web.ReviewPage(v, l))
}

func (s *Server) reviewRuling(w http.ResponseWriter, r *http.Request) {
	ru, revs, err := s.rulings.Get(r.Context(), r.PathValue("id"))
	if errors.Is(err, rulings.ErrNotFound) {
		http.Error(w, "no ruling has this ID", http.StatusNotFound)

		return
	}

	if err != nil {
		s.log.Error("read a ruling", "error", err)
		http.Error(w, "the ruling could not be read", http.StatusInternalServerError)

		return
	}

	page, err := s.rulingView(r, ru, revs)
	if err != nil {
		s.log.Error("read the reviews", "error", err)
		http.Error(w, "the ruling could not be read", http.StatusInternalServerError)

		return
	}

	q := r.URL.Query()
	page.Error = web.QueueErrors[q.Get("error")]
	page.Done = web.QueueDone[q.Get("done")]
	page.Tabs = s.tabs(r, "")

	v := s.view(r, page.Item.Heading(), "A KeyForge ruling in the review.", "")
	s.renderPrivate(w, r, web.RulingPage(v, page))
}

// canSaveRulings reports whether the reader may save a rulings export to
// Archon Arcana: an admin, with the bot password set.
func (s *Server) canSaveRulings(r *http.Request) bool {
	u := client.UserFrom(r.Context())

	return s.aaWiki != nil && u != nil && u.Admin
}

// exportSave saves the export of a rulings page to Archon Arcana. It builds
// the text again from the live page, which must still be the one that the
// reader saw.
func (s *Server) exportSave(w http.ResponseWriter, r *http.Request) {
	if !s.canSaveRulings(r) {
		http.Error(w, "you may not save to Archon Arcana", http.StatusForbidden)

		return
	}

	p, ok := rulings.PageByKey(r.PathValue("page"))
	if !ok {
		http.Error(w, "no Archon Arcana page has this name", http.StatusNotFound)

		return
	}

	ctx := r.Context()

	source, _, err := s.rulings.Page(ctx, p.Key)

	var list []rulings.Ruling
	if err == nil {
		list, err = s.exportList(ctx, rulings.Filter{Kind: p.Kind, Removed: true})
	}

	if err != nil {
		s.log.Error("read the export", "page", p.Key, "error", err)
		http.Error(w, "the export could not be read", http.StatusInternalServerError)

		return
	}

	err = s.aaWiki.Save(ctx, p.Title, r.PostFormValue("live"),
		"Export of the published rulings from codex.keyforge.cards",
		func(live string) (string, error) { return rulings.Build(live, source, p, list).Text, nil })

	s.aaForget(p.Key)
	s.exportsChanged()

	if err == nil {
		if lerr := s.linkSame(ctx, p, list); lerr != nil {
			s.log.Error("link the added rulings", "page", p.Key, "error", lerr)
		}
	}

	http.Redirect(
		w,
		r,
		web.ExportPath+"/"+p.Key+"?"+s.aaSaveResult(err, p.Title),
		http.StatusSeeOther,
	)
}

// sortRecords puts the records in the order of a web.SortOptions value. The
// store lists them in key order, which the empty sort keeps.
func sortRecords(list []rulings.Ruling, order string) {
	switch order {
	case web.SortNewest:
		slices.SortStableFunc(
			list,
			func(a, b rulings.Ruling) int { return b.UpdatedAt.Compare(a.UpdatedAt) },
		)
	case web.SortOldest:
		slices.SortStableFunc(
			list,
			func(a, b rulings.Ruling) int { return a.UpdatedAt.Compare(b.UpdatedAt) },
		)
	}
}

// facetRecords returns the records that pass the kind, the status and the
// editor filters, and sets the counts of the chips in l. Each chip counts
// the records that pass the other two filters.
func facetRecords(l *web.ReviewList, f rulings.Filter, list []rulings.Ruling) []rulings.Ruling {
	l.KindCounts, l.StatusCounts, l.EditorCounts = map[string]int{}, map[string]int{}, map[string]int{}

	var shown []rulings.Ruling

	for i := range list {
		x := &list[i]
		kindOK := f.Kind == "" || x.Kind == f.Kind
		statusOK := f.StatusMatches(x.Status)
		editorOK := l.Editor == "" || slices.Contains(x.Editors, l.Editor)

		if statusOK && editorOK {
			l.KindCounts[x.Kind]++
		}

		if kindOK && editorOK {
			l.StatusCounts[x.Status]++
			if (rulings.Filter{Status: rulings.StatusOpen}).StatusMatches(x.Status) {
				l.StatusCounts[rulings.StatusOpen]++
			}
		}

		if kindOK && statusOK {
			for _, e := range x.Editors {
				l.EditorCounts[e]++
			}
		}

		if kindOK && statusOK && editorOK {
			shown = append(shown, *x)
		}
	}

	return shown
}
