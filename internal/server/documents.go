package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dmikalova/login/client"

	"github.com/dmikalova/keyforge-learn/internal/content"
	"github.com/dmikalova/keyforge-learn/internal/rulings"
	"github.com/dmikalova/keyforge-learn/internal/web"
)

// Documents is the part of rulings.Store for the documents that the review
// edits as one text, such as the Comprehensive Timing Chart.
type Documents interface {
	Document(ctx context.Context, id string) (rulings.Document, error)
	AddDocRevision(
		ctx context.Context,
		id string,
		c rulings.DocChange,
		author rulings.Reviewer,
	) (int, error)
	DecideDoc(
		ctx context.Context,
		id string,
		n int,
		verdict, note string,
		rv rulings.Reviewer,
	) error
}

// The login roles of the documents. A judge suggests an edit; only a
// timing chart editor publishes one.
var (
	docSuggestRoles = []string{
		client.RoleCodexJudge, client.RoleCodexEditorTiming, client.RoleCodexJudgeAgentic,
	}
	docViewRoles = append(slices.Clone(viewRoles),
		client.RoleCodexEditorTiming, client.RoleCodexJudgeAgentic)
	// docExportRoles open the export of a document: an editor, and a timing
	// chart editor, who saves it.
	docExportRoles = append(slices.Clone(exportRoles), client.RoleCodexEditorTiming)
)

// docState is the published text of a document, rendered for its page and
// the glossary.
type docState struct {
	info     rulings.DocumentInfo
	revision int
	rendered content.RenderedDoc
	entries  []content.Entry
}

// RefreshDocuments reads the published documents and renders a new one.
// The other instances see a publish at their next refresh.
func (s *Server) RefreshDocuments(ctx context.Context) {
	if s.docs == nil {
		return
	}

	info, _ := rulings.DocumentByID(rulings.DocTimingChart)

	d, err := s.docs.Document(ctx, info.ID)
	if err != nil {
		s.log.Error("read the document", "document", info.ID, "error", err)

		return
	}

	cur, ok := d.Current()
	if !ok {
		return
	}

	if old := s.timing.Load(); old != nil && old.revision == cur.Number {
		return
	}

	page := web.DocPagePath(info.ID)

	rendered, err := content.RenderDocument(cur.Body, page)
	if err != nil {
		s.log.Error("render the document", "document", info.ID, "error", err)

		return
	}

	entries, err := content.DocumentEntries(info, cur.Body, page)
	if err != nil {
		s.log.Error("render the document sections", "document", info.ID, "error", err)

		return
	}

	s.timing.Store(&docState{
		info: info, revision: cur.Number,
		rendered: rendered, entries: entries,
	})
	s.log.Info("rendered the document", "document", info.ID, "revision", cur.Number)
}

// withDocEntries puts the sections of the timing chart after the timing
// entries of the glossary.
func withDocEntries(entries []content.Entry, st *docState) []content.Entry {
	if st == nil {
		return entries
	}

	at := len(entries)

	for i, e := range entries {
		if e.Kind == content.KindTiming {
			at = i + 1
		}
	}

	return slices.Concat(entries[:at], st.entries, entries[at:])
}

// docPage is the public page of the timing chart. With a share key in the
// path, such as /comprehensive-timing-chart/P1a, the page is the same, but
// it scrolls to that part, and its link preview has the text of that part.
func (s *Server) docPage(w http.ResponseWriter, r *http.Request) {
	st := s.timing.Load()
	if st == nil {
		s.notFound().ServeHTTP(w, r)

		return
	}

	d := st.rendered
	d.HTML = web.Expand(d.HTML, s.snapshot())

	view := web.DocPageView{Info: st.info, Doc: d}

	v := s.view(
		r,
		st.info.Title,
		"The "+st.info.Title+" of the KeyForge Event Organizers Association: each game event as a sequence of timing points.",
		"glossary",
	)

	if key := r.PathValue("key"); key != "" {
		a, ok := d.Anchor(key)
		if !ok {
			s.notFound().ServeHTTP(w, r)

			return
		}

		view.Target = a.ID
		v.Title = a.Title + " · " + st.info.Title
		v.Description = previewText(a.Preview)
		if a.Text == "" || a.Section != a.Title {
			v.Description = previewText(strings.TrimSpace(a.Section + "\n" + a.Preview))
		}
		v.NoOGImage = true
	}

	s.render(w, r, web.DocPage(v, view))
}

// previewMax is the most runes of a share preview. A chat cuts a longer
// description.
const previewMax = 1000

// previewText is the text of a share preview: whole lines, up to
// previewMax runes, with an ellipsis if lines were left out.
func previewText(text string) string {
	var b strings.Builder

	for line := range strings.SplitSeq(text, "\n") {
		if b.Len() > 0 && len([]rune(b.String()))+len([]rune(line))+1 > previewMax {
			b.WriteString("\n…")

			break
		}

		if b.Len() > 0 {
			b.WriteByte('\n')
		}

		b.WriteString(line)
	}

	out := []rune(b.String())
	if len(out) > previewMax {
		out = append(out[:previewMax-1], '…')
	}

	return string(out)
}

// documentRoutes adds the review of the documents. Without a store the
// review routes answer 503.
func (s *Server) documentRoutes(mux *http.ServeMux) {
	s.timingChartRoutes(mux)

	for _, info := range rulings.Documents {
		mux.HandleFunc("GET "+web.DocPagePath(info.ID), s.docPage)
		mux.HandleFunc("GET "+web.DocPagePath(info.ID)+"/{key}", s.docPage)

		base := web.DocReviewPath(info.ID)
		guard := func(h http.HandlerFunc, roles []string) http.Handler {
			if s.docs == nil {
				return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					http.Error(w, "the rulings are off", http.StatusServiceUnavailable)
				})
			}

			return s.auth.Middleware(s.backToForm(s.auth.RequireRole(h, roles...)))
		}
		view := func(h http.HandlerFunc) http.Handler { return guard(h, docViewRoles) }
		post := func(h http.HandlerFunc, roles []string) http.Handler { return sameSite(guard(h, roles)) }

		mux.Handle("GET "+base, view(s.docReview))
		mux.Handle("GET "+base+"/edit", guard(s.docEdit, docSuggestRoles))
		mux.Handle("POST "+base+"/edit", post(s.docSuggest, docSuggestRoles))
		mux.Handle("GET "+base+"/export", guard(s.docExport, docExportRoles))
		mux.Handle("POST "+base+"/export/save", post(s.docExportSave, docExportRoles))
		mux.Handle("GET "+base+"/{n}", view(s.docRevision))
		mux.Handle("POST "+base+"/{n}/decide", post(s.docDecide, docViewRoles))
	}
}

// docInfo is the document of a review path: the segment after /rulings/.
func docInfo(r *http.Request) rulings.DocumentInfo {
	id, _, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, web.DocumentsPath+"/"), "/")
	info, _ := rulings.DocumentByID(id)

	return info
}

func docRights(r *http.Request) web.DocRights {
	u := client.UserFrom(r.Context())
	if u == nil {
		return web.DocRights{}
	}

	return web.DocRights{
		Suggest: u.HasRole(docSuggestRoles...),
		Publish: u.HasRole(client.RoleCodexEditorTiming),
		Agentic: u.HasRole(client.RoleCodexJudgeAgentic),
		UserID:  u.ID,
	}
}

// docTabs are the rulings tabs with the document tab open.
func (s *Server) docTabs(r *http.Request) web.Tabs {
	return s.tabs(r, web.TabDocument)
}

func (s *Server) loadDoc(w http.ResponseWriter, r *http.Request) (rulings.Document, bool) {
	d, err := s.docs.Document(r.Context(), docInfo(r).ID)
	if err != nil {
		s.log.Error("read the document", "error", err)
		http.Error(w, "the document could not be read", http.StatusInternalServerError)

		return d, false
	}

	return d, true
}

func (s *Server) docReview(w http.ResponseWriter, r *http.Request) {
	d, ok := s.loadDoc(w, r)
	if !ok {
		return
	}

	rights := docRights(r)
	view := web.DocReviewView{
		Tabs: s.docTabs(r), Info: d.Info, Rights: rights,
		Published:   d.Published,
		PublishedAt: d.PublishedAt.UTC().Format(time.DateOnly),
		Error:       web.DocErrors[r.URL.Query().Get("error")],
		Done:        web.DocDone[r.URL.Query().Get("done")],
	}

	for _, rev := range d.Waiting(rights.Agentic) {
		view.Waiting = append(view.Waiting, web.NewDocItem(d, rev))
	}

	for _, rev := range slices.Backward(d.Revisions) {
		if rev.Visible(rights.Agentic) && !rev.Waiting() {
			view.History = append(view.History, web.NewDocItem(d, rev))
		}
	}

	v := s.view(r, d.Info.Title, "The review of the "+d.Info.Title+".", "")
	s.renderPrivate(w, r, web.DocReviewPage(v, view))
}

// docNumber is the revision number of the path, or 0.
func docNumber(r *http.Request) int {
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil || n < 1 {
		return 0
	}

	return n
}

func (s *Server) docRevision(w http.ResponseWriter, r *http.Request) {
	d, ok := s.loadDoc(w, r)
	if !ok {
		return
	}

	rights := docRights(r)

	rev, ok := d.Revision(docNumber(r))
	if !ok || !rev.Visible(rights.Agentic) {
		s.notFound().ServeHTTP(w, r)

		return
	}

	view := web.DocRevisionView{
		Tabs: s.docTabs(r), Info: d.Info, Rights: rights,
		Item: web.NewDocItem(d, rev), Base: rev.Base, Published: d.Published,
		Decisions: rev.Decisions, ReplacedBy: rev.ReplacedBy, Replaces: rev.Replaces,
		Mine:  rev.AuthorID != "" && rev.AuthorID == rights.UserID,
		Error: web.DocErrors[r.URL.Query().Get("error")],
		Done:  web.DocDone[r.URL.Query().Get("done")],
	}

	if base, ok := d.Revision(rev.Base); ok {
		view.Hunks = rulings.LineDiff(base.Body, rev.Body, diffContext)

		if cur, ok := d.Current(); ok && rev.Waiting() && cur.Number != base.Number {
			view.Stale = rulings.LineDiff(base.Body, cur.Body, diffContext)
		}
	}

	v := s.view(r, d.Info.Title+": revision "+strconv.Itoa(rev.Number), "", "")
	s.renderPrivate(w, r, web.DocRevisionPage(v, view))
}

// diffContext is the number of same lines around each change.
const diffContext = 2

// docEdit is the edit form: from the published text, or from a waiting
// revision with ?from=N.
func (s *Server) docEdit(w http.ResponseWriter, r *http.Request) {
	d, ok := s.loadDoc(w, r)
	if !ok {
		return
	}

	rights := docRights(r)

	cur, ok := d.Current()
	if !ok {
		http.Error(w, "the document has no published text", http.StatusNotFound)

		return
	}

	view := web.DocEditView{
		Tabs: s.docTabs(r), Info: d.Info, Rights: rights, Body: cur.Body, Base: cur.Number,
		Error: web.DocErrors[r.URL.Query().Get("error")],
	}

	if n, err := strconv.Atoi(r.URL.Query().Get("from")); err == nil {
		if from, ok := d.Revision(n); ok && from.Waiting() && from.Visible(rights.Agentic) {
			view.From, view.Body = from.Number, from.Body

			if canReplace(from, rights) {
				view.Replaces = from.Number
			}

			if base, ok := d.Revision(from.Base); ok && base.Number != cur.Number {
				view.Stale = rulings.LineDiff(base.Body, cur.Body, diffContext)
			}
		}
	}

	v := s.view(r, "Suggest an edit", "", "")
	s.renderPrivate(w, r, web.DocEditPage(v, view))
}

// canReplace reports whether a new revision takes the place of a waiting
// one: for its author, a timing chart editor, or the agentic role on an
// agentic revision.
func canReplace(from rulings.DocRevision, rights web.DocRights) bool {
	return (from.AuthorID != "" && from.AuthorID == rights.UserID) || rights.Publish ||
		(rights.Agentic && from.State == rulings.DocStateAgentic)
}

func (s *Server) docSuggest(w http.ResponseWriter, r *http.Request) {
	info := docInfo(r)
	base := web.DocReviewPath(info.ID)
	back := func(code string) {
		q := url.Values{"error": {code}}
		if from := r.PostFormValue("from"); from != "0" && from != "" {
			q.Set("from", from)
		}

		http.Redirect(w, r, base+"/edit?"+q.Encode(), http.StatusSeeOther)
	}

	d, ok := s.loadDoc(w, r)
	if !ok {
		return
	}

	rights := docRights(r)
	body := normalizeBody(r.PostFormValue("body"))
	baseN, _ := strconv.Atoi(r.PostFormValue("base"))
	replaces, _ := strconv.Atoi(r.PostFormValue("replaces"))

	cur, _ := d.Current()

	if strings.TrimSpace(body) == "" {
		back("empty")

		return
	}

	if r.PostFormValue("preview") != "" {
		s.docPreview(w, r, d, body)

		return
	}

	if body == normalizeBody(cur.Body) {
		back("same")

		return
	}

	if replaces != 0 {
		from, ok := d.Revision(replaces)
		if !ok || !canReplace(from, rights) {
			back("forbidden")

			return
		}
	}

	// An edit always starts from the published text: the form of a stale
	// revision showed the published changes to bring in.
	if baseN != cur.Number {
		baseN = cur.Number
	}

	n, err := s.docs.AddDocRevision(r.Context(), info.ID, rulings.DocChange{
		Body: body, Base: baseN, Replaces: replaces,
		Agentic: rights.Agentic && r.PostFormValue("agentic") == "1",
		Note:    strings.TrimSpace(r.PostFormValue("note")),
	}, reviewer(r))

	switch {
	case errors.Is(err, rulings.ErrDocState), errors.Is(err, rulings.ErrNotFound):
		back("state")
	case err != nil:
		s.log.Error("save the document revision", "error", err)
		back("save")
	default:
		http.Redirect(w, r, base+"/"+strconv.Itoa(n)+"?done=suggested", http.StatusSeeOther)
	}
}

// docPreview shows the edit form again with the rendered text, its changed
// items marked, and the changed lines against the published text.
func (s *Server) docPreview(
	w http.ResponseWriter,
	r *http.Request,
	d rulings.Document,
	body string,
) {
	cur, _ := d.Current()
	from, _ := strconv.Atoi(r.PostFormValue("from"))
	replaces, _ := strconv.Atoi(r.PostFormValue("replaces"))

	view := web.DocEditView{
		Tabs: s.docTabs(r), Info: d.Info, Rights: docRights(r), Body: body, Base: cur.Number,
		From: from, Replaces: replaces, Note: r.PostFormValue("note"), Previewed: true,
		Changes: rulings.LineDiff(normalizeBody(cur.Body), body, diffContext),
	}

	changed := map[int]bool{}
	for _, h := range view.Changes {
		for _, l := range h {
			if l.Op == rulings.DiffInsert {
				changed[l.New] = true
			}
		}
	}

	rendered, err := content.RenderDocumentChanges(body, web.DocPagePath(d.Info.ID), changed)
	if err != nil {
		s.log.Error("render the preview", "error", err)
		http.Error(w, "the preview could not be rendered", http.StatusInternalServerError)

		return
	}

	view.Preview = web.Expand(rendered.Intro+rendered.HTML, s.snapshot())

	v := s.view(r, "Suggest an edit", "", "")
	s.renderPrivate(w, r, web.DocEditPage(v, view))
}

// normalizeBody keeps the line ends of a form post as \n, with one at the
// end, so that a diff shows only real changes.
func normalizeBody(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")

	return strings.TrimRight(s, "\n ") + "\n"
}

func (s *Server) docDecide(w http.ResponseWriter, r *http.Request) {
	info := docInfo(r)
	n := docNumber(r)
	page := web.DocReviewPath(info.ID) + "/" + strconv.Itoa(n)
	back := func(key, code string) {
		http.Redirect(w, r, page+"?"+key+"="+code, http.StatusSeeOther)
	}

	d, ok := s.loadDoc(w, r)
	if !ok {
		return
	}

	rights := docRights(r)

	rev, ok := d.Revision(n)
	if !ok || !rev.Visible(rights.Agentic) {
		s.notFound().ServeHTTP(w, r)

		return
	}

	verdict := r.PostFormValue("verdict")

	allowed := false

	switch verdict {
	case rulings.DocPublish:
		allowed = rights.Publish
	case rulings.DocReject:
		allowed = rights.Publish || (rights.Agentic && rev.State == rulings.DocStateAgentic)
	case rulings.DocPromote:
		allowed = rights.Agentic
	case rulings.DocWithdraw:
		allowed = rev.AuthorID != "" && rev.AuthorID == rights.UserID
	}

	if !allowed {
		back("error", "forbidden")

		return
	}

	err := s.docs.DecideDoc(r.Context(), info.ID, n, verdict,
		strings.TrimSpace(r.PostFormValue("note")), reviewer(r))

	switch {
	case errors.Is(err, rulings.ErrDocStale):
		back("error", "stale")
	case errors.Is(err, rulings.ErrDocState), errors.Is(err, rulings.ErrNotFound):
		back("error", "state")
	case err != nil:
		s.log.Error("save the document decision", "error", err)
		back("error", "save")
	default:
		if verdict == rulings.DocPublish {
			s.RefreshDocuments(r.Context())
		}

		back("done", verdict)
	}
}

func (s *Server) docExport(w http.ResponseWriter, r *http.Request) {
	d, ok := s.loadDoc(w, r)
	if !ok {
		return
	}

	cur, ok := d.Current()
	if !ok {
		http.Error(w, "the document has no published text", http.StatusNotFound)

		return
	}

	page := d.Info.AAPage()
	view := web.DocExportView{
		Tabs: s.docTabs(r), Info: d.Info, Published: cur.Number,
		Text:    rulings.DocWikitext(cur.Body),
		EditURL: page.EditURL(), PageURL: page.URL(),
	}

	live, err := s.aa(r.Context(), page)

	switch {
	case errors.Is(err, errAAMissing):
		view.Live, view.Missing = true, true
	case err != nil:
		s.log.Warn("read the live Archon Arcana page", "page", page.Title, "error", err)
	default:
		view.Live = true
		view.Drift = rulings.LineDiff(
			strings.TrimSpace(live),
			strings.TrimSpace(view.Text),
			diffContext,
		)
	}

	view.Error = web.DocErrors[r.URL.Query().Get("error")]
	view.Done = web.DocDone[r.URL.Query().Get("done")]

	if view.Live && s.canSaveDoc(r) {
		lost, adds := web.DriftCounts(view.Drift)
		view.Save = web.AASave{
			Allowed: true, Action: web.DocReviewPath(d.Info.ID) + "/export/save",
			LiveSum: LiveSum(live), Title: page.Title,
			Lost: lost, Changes: adds, LostWhat: "line",
		}
	}

	v := s.view(r, "Export the "+d.Info.Title, "", "")
	s.renderPrivate(w, r, web.DocExportPage(v, view))
}

// canSaveDoc reports whether the reader may save a document export to
// Archon Arcana: an admin or a timing chart editor, with the bot password
// set.
func (s *Server) canSaveDoc(r *http.Request) bool {
	u := client.UserFrom(r.Context())

	return s.aaWiki != nil && u != nil &&
		(u.Admin || u.HasRole(client.RoleCodexEditorTiming))
}

// docExportSave saves the export of the published text to Archon Arcana,
// if the live page is still the one that the reader saw.
func (s *Server) docExportSave(w http.ResponseWriter, r *http.Request) {
	info := docInfo(r)
	back := web.DocReviewPath(info.ID) + "/export"

	if !s.canSaveDoc(r) {
		http.Error(w, "you may not save to Archon Arcana", http.StatusForbidden)

		return
	}

	d, ok := s.loadDoc(w, r)
	if !ok {
		return
	}

	cur, ok := d.Current()
	if !ok {
		http.Error(w, "the document has no published text", http.StatusNotFound)

		return
	}

	page := d.Info.AAPage()
	summary := fmt.Sprintf("Export of revision %d from codex.keyforge.cards", cur.Number)
	text := rulings.DocWikitext(cur.Body)

	err := s.aaWiki.Save(r.Context(), page.Title, r.PostFormValue("live"), summary,
		func(string) (string, error) { return text, nil })

	s.aaForget(page.Key)
	s.exportsChanged()
	http.Redirect(w, r, back+"?"+s.aaSaveResult(err, page.Title), http.StatusSeeOther)
}

// aaSaveResult is the query of the export page after a save.
func (s *Server) aaSaveResult(err error, title string) string {
	switch {
	case err == nil:
		s.log.Info("saved to Archon Arcana", "page", title)

		return "done=aasaved"
	case errors.Is(err, errAAChanged):
		return "error=aachanged"
	case errors.Is(err, errAANoEdit):
		s.log.Warn("Archon Arcana refused the save", "page", title, "error", err)

		return "error=aarefused"
	default:
		s.log.Error("save to Archon Arcana", "page", title, "error", err)

		return "error=aafailed"
	}
}

// timingChartRoutes serve the export of the abridged timing chart, which
// learn builds from the rulebook.
func (s *Server) timingChartRoutes(mux *http.ServeMux) {
	if s.docs == nil {
		return
	}

	path := web.ExportPath + "/" + rulings.TimingChartPage.Key
	guard := func(h http.HandlerFunc) http.Handler {
		return s.auth.Middleware(s.backToForm(s.auth.RequireRole(h, docExportRoles...)))
	}

	mux.Handle("GET "+path, guard(s.timingChartExport))
	mux.Handle("POST "+path+"/save", sameSite(guard(s.timingChartSave)))
}

// timingChartText is the Archon Arcana page of the abridged timing chart.
func timingChartText() (string, error) {
	rb, err := content.RulebookText()
	if err != nil {
		return "", err
	}

	return rulings.TimingChartWikitext(rb)
}

func (s *Server) timingChartExport(w http.ResponseWriter, r *http.Request) {
	text, err := timingChartText()
	if err != nil {
		s.log.Error("build the timing chart", "error", err)
		http.Error(
			w,
			"the timing chart could not be built: "+err.Error(),
			http.StatusInternalServerError,
		)

		return
	}

	page := rulings.TimingChartPage
	view := web.DocExportView{
		Tabs: s.tabs(r, web.TabExport), Text: text, EditURL: page.EditURL(), PageURL: page.URL(),
		Info:  rulings.DocumentInfo{ID: page.Key, Title: page.Name, AATitle: page.Title},
		Error: web.DocErrors[r.URL.Query().Get("error")],
		Done:  web.DocDone[r.URL.Query().Get("done")],
	}

	live, err := s.aa(r.Context(), page)

	switch {
	case errors.Is(err, errAAMissing):
		view.Live, view.Missing = true, true
	case err != nil:
		s.log.Warn("read the live Archon Arcana page", "page", page.Title, "error", err)
	default:
		view.Live = true
		view.Drift = rulings.LineDiff(strings.TrimSpace(live), strings.TrimSpace(text), diffContext)
	}

	if view.Live && s.canSaveDoc(r) {
		lost, adds := web.DriftCounts(view.Drift)
		view.Save = web.AASave{
			Allowed: true, Action: web.ExportPath + "/" + page.Key + "/save",
			LiveSum: LiveSum(live), Title: page.Title, Lost: lost, Changes: adds, LostWhat: "line",
		}
	}

	v := s.view(r, "Export the Timing Chart", "", "")
	s.renderPrivate(w, r, web.TimingChartExportPage(v, view))
}

func (s *Server) timingChartSave(w http.ResponseWriter, r *http.Request) {
	if !s.canSaveDoc(r) {
		http.Error(w, "you may not save to Archon Arcana", http.StatusForbidden)

		return
	}

	text, err := timingChartText()
	if err != nil {
		http.Error(w, "the timing chart could not be built", http.StatusInternalServerError)

		return
	}

	page := rulings.TimingChartPage
	err = s.aaWiki.Save(r.Context(), page.Title, r.PostFormValue("live"),
		"Export of the rulebook timing chart from codex.keyforge.cards",
		func(string) (string, error) { return text, nil })

	s.aaForget(page.Key)
	s.exportsChanged()
	http.Redirect(
		w,
		r,
		web.ExportPath+"/"+page.Key+"?"+s.aaSaveResult(err, page.Title),
		http.StatusSeeOther,
	)
}
