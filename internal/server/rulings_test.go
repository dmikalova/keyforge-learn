package server

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/login/client"

	"github.com/dmikalova/keyforge-learn/internal/cards"
	"github.com/dmikalova/keyforge-learn/internal/content"
	"github.com/dmikalova/keyforge-learn/internal/rulings"
	"github.com/dmikalova/keyforge-learn/internal/web"
)

type fakeRulings struct {
	list []rulings.Ruling
	// follows are the user IDs with the Discord adds on.
	follows *[]string
	// unreviewed makes Reviews return no reviews.
	unreviewed bool
	// reviewerID is the user ID of the writer of the review of Reviews.
	reviewerID string
	// verdicts records each AddReview as "id rev verdict note reviewer".
	verdicts *[]string
	// reported records the servers of ReportServers. switched records each
	// SetAssessments as "id on by".
	reported *[]rulings.Server
	switched *[]string
	// edits records each Revise as "id base question|answer|note reviewer".
	edits *[]string
	// links records each LinkBlock as "id key".
	links *[]string
	// imports records each Import.
	imports *[]rulings.Imported
	// ends records each ProposeEnd as "id base change original note".
	ends *[]string
	// synced records each SyncPage as "page source".
	synced *[]string
	// discord records each SetReviewDiscord as "id rev reviewer verdict
	// discord". reactions are the answer of DiscordReactions.
	discord   *[]string
	reactions map[string][]rulings.DiscordReaction
}

func (f fakeRulings) SetReviewDiscord(
	_ context.Context, id string, revision int, reviewerID, verdict, discordID string,
) error {
	if f.discord != nil {
		*f.discord = append(*f.discord,
			fmt.Sprintf("%s %d %s %s %s", id, revision, reviewerID, verdict, discordID))
	}

	return nil
}

func (f fakeRulings) DiscordReactions(
	_ context.Context, revs map[string]int,
) (map[string][]rulings.DiscordReaction, error) {
	out := map[string][]rulings.DiscordReaction{}

	for id := range revs {
		if r, ok := f.reactions[id]; ok {
			out[id] = r
		}
	}

	return out, nil
}

func (f fakeRulings) Statuses(_ context.Context, ids []string) (map[string]string, error) {
	out := map[string]string{}

	for i := range f.list {
		if slices.Contains(ids, f.list[i].ID) {
			out[f.list[i].ID] = f.list[i].Status
		}
	}

	return out, nil
}

func (f fakeRulings) ProposeEnd(
	_ context.Context, id string, base int, _ rulings.Reviewer, e rulings.Ending,
) error {
	if id != rulingID {
		return rulings.ErrNotFound
	}

	if !slices.Contains(
		[]string{rulings.ChangeWithdraw, rulings.ChangeDelete, rulings.ChangeDuplicate},
		e.Change,
	) {
		return rulings.ErrNotValid
	}

	if e.Change == rulings.ChangeDuplicate && e.Original != "99999999-2222-3333-4444-555555555555" {
		return rulings.ErrBadOriginal
	}

	if f.ends != nil {
		*f.ends = append(
			*f.ends,
			fmt.Sprintf(
				"%s %d %s %s %s",
				id,
				base,
				e.Change,
				e.Original,
				e.Note,
			)+editMark(
				e,
			)+cardsMark(
				e.Cards,
			),
		)
	}

	return nil
}

func (f fakeRulings) ExportVersion(_ context.Context) (string, error) { return "v1", nil }

func (f fakeRulings) SavePage(_ context.Context, page, source string) error {
	if f.synced != nil {
		*f.synced = append(*f.synced, page+" "+source)
	}

	return nil
}

func (f fakeRulings) SyncPage(_ context.Context, page, source string) error {
	if f.synced != nil {
		*f.synced = append(*f.synced, page+" "+source)
	}

	return nil
}

func (f fakeRulings) Duplicates(_ context.Context, _ string) ([]rulings.Ruling, error) {
	return nil, nil
}

func (f fakeRulings) Import(
	_ context.Context,
	ims []rulings.Imported,
) (rulings.ImportStats, error) {
	if f.imports != nil {
		*f.imports = append(*f.imports, ims...)
	}

	return rulings.ImportStats{}, nil
}

func (f fakeRulings) DismissChanges(
	_ context.Context, id string, revision int, rv rulings.Reviewer,
) error {
	if id != rulingID {
		return rulings.ErrNotFound
	}

	if revision != 1 {
		return rulings.ErrStale
	}

	if f.edits != nil {
		*f.edits = append(*f.edits, fmt.Sprintf("dismiss %s %d %s", id, revision, rv.ID))
	}

	return nil
}

func (f fakeRulings) EditNote(
	_ context.Context, id string, revision int, rv rulings.Reviewer, note string,
) error {
	if id != rulingID || rv.ID == "" {
		return rulings.ErrNotFound
	}

	if f.edits != nil {
		*f.edits = append(*f.edits, fmt.Sprintf("note %s %d %s %s", id, revision, rv.ID, note))
	}

	return nil
}

func (f fakeRulings) Discard(
	_ context.Context, id string, revision int, rv rulings.Reviewer,
) error {
	if id != rulingID {
		return rulings.ErrNotFound
	}

	if f.edits != nil {
		*f.edits = append(*f.edits, fmt.Sprintf("discard %s %d %s", id, revision, rv.ID))
	}

	return nil
}

func (f fakeRulings) DeleteOwn(_ context.Context, id string, rv rulings.Reviewer) error {
	if id != rulingID {
		return rulings.ErrNotFound
	}

	if f.edits != nil {
		*f.edits = append(*f.edits, "delete "+id+" "+rv.ID)
	}

	return nil
}

func (f fakeRulings) Flag(
	_ context.Context, id string, base int, rv rulings.Reviewer, note string,
) error {
	if id != rulingID {
		return rulings.ErrNotFound
	}

	if note == "" {
		return rulings.ErrNotValid
	}

	if f.edits != nil {
		*f.edits = append(*f.edits, fmt.Sprintf("flag %s %d %s %s", id, base, rv.ID, note))
	}

	return nil
}

func (f fakeRulings) Retract(
	_ context.Context, id string, revision int, rv rulings.Reviewer, verdict, role string,
) (string, error) {
	if id != rulingID {
		return "", rulings.ErrNotFound
	}

	if revision != 1 {
		return "", rulings.ErrStale
	}

	if f.edits != nil {
		*f.edits = append(
			*f.edits,
			fmt.Sprintf("retract %s %d %s %s %s", id, revision, rv.ID, verdict, role),
		)
	}

	return rulings.StatusDraft, nil
}

func (f fakeRulings) Create(
	_ context.Context, p rulings.Proposed, rv rulings.Reviewer,
) (string, error) {
	if f.edits != nil {
		create := fmt.Sprintf("create %s %q %q %v %s", p.Kind, p.Question, p.Answer, p.Cards, rv.ID)
		if p.Source != "" || p.Date != "" {
			create += fmt.Sprintf(" source=%s date=%s", p.Source, p.Date)
		}

		*f.edits = append(*f.edits, create)
	}

	return rulingID, nil
}

func (f fakeRulings) DiscordFollow(_ context.Context, userID string) (bool, error) {
	return f.follows != nil && slices.Contains(*f.follows, userID), nil
}

func (f fakeRulings) SetDiscordFollow(_ context.Context, userID string, on bool) error {
	if f.follows == nil {
		return nil
	}

	*f.follows = slices.DeleteFunc(*f.follows, func(id string) bool { return id == userID })
	if on {
		*f.follows = append(*f.follows, userID)
	}

	return nil
}

func (f fakeRulings) ExportUser(_ context.Context, userID string) (rulings.UserData, error) {
	d := rulings.UserData{}
	if f.follows != nil {
		d.DiscordFollow = slices.Contains(*f.follows, userID)
	}

	return d, nil
}

func (f fakeRulings) DeleteUser(ctx context.Context, userID string) error {
	return f.SetDiscordFollow(ctx, userID, false)
}

func (f fakeRulings) DiscordFollowers(context.Context) ([]string, error) {
	if f.follows == nil {
		return nil, nil
	}

	return *f.follows, nil
}

func (f fakeRulings) Revise(
	_ context.Context, id string, base int, rv rulings.Reviewer, w rulings.Wording,
) error {
	question, answer, note := w.Question, w.Answer, w.Note

	if id != rulingID {
		return rulings.ErrNotFound
	}

	if base != 1 {
		return rulings.ErrStale
	}

	if answer == "Anger readies." {
		return rulings.ErrNoChange
	}

	if w.Date != nil && *w.Date == "bad" {
		return rulings.ErrNotValid
	}

	if f.edits != nil {
		edit := fmt.Sprintf("%s %d %s|%s|%s %s", id, base, question, answer, note, rv.ID)
		if w.Cards != nil {
			edit += fmt.Sprintf(" cards=%s %s", strings.Join(w.Cards.IDs, ","), w.Cards.Pages)
		}

		if w.Source != nil && w.Date != nil {
			edit += fmt.Sprintf(" source=%s date=%s", *w.Source, *w.Date)
		}

		*f.edits = append(*f.edits, edit)
	}

	return nil
}

func (f fakeRulings) ReportServers(_ context.Context, sv []rulings.Server) ([]string, error) {
	if f.reported != nil {
		*f.reported = append(*f.reported, sv...)
	}

	return []string{"on-1"}, nil
}

func (f fakeRulings) Servers(context.Context) ([]rulings.Server, error) {
	return []rulings.Server{
		{ID: "g1", Name: "MKLV", Assessments: true},
		{ID: "g2", Name: "KFJA"},
	}, nil
}

func (f fakeRulings) SetAssessments(_ context.Context, id string, on bool, by string) error {
	if id != "g1" && id != "g2" {
		return rulings.ErrNotFound
	}

	if f.switched != nil {
		*f.switched = append(*f.switched, fmt.Sprintf("%s %v %s", id, on, by))
	}

	return nil
}

func (f fakeRulings) Next(_ context.Context, rv rulings.Reviewer) (rulings.Queued, error) {
	for i := range f.list {
		r := &f.list[i]

		if r.Status == rulings.StatusDraft && rv.Judge {
			return rulings.Queued{
				Ruling:    *r,
				Role:      rulings.RoleJudge,
				Approvals: 1,
				Waiting:   1,
			}, nil
		}
	}

	return rulings.Queued{}, rulings.ErrNotFound
}

func (f fakeRulings) AddReview(
	_ context.Context, id string, revision int, rv rulings.Reviewer, verdict, note string,
) (string, error) {
	if id != rulingID {
		return "", rulings.ErrNotFound
	}

	if revision != 1 {
		return "", rulings.ErrStale
	}

	if f.verdicts != nil {
		*f.verdicts = append(*f.verdicts, strings.Join(
			[]string{id, strconv.Itoa(revision), verdict, note, rv.ID}, " "))
	}

	return rulings.StatusDraft, nil
}

func (f fakeRulings) Waiting(context.Context) ([]rulings.Queued, error) {
	var out []rulings.Queued

	for i := range f.list {
		r := &f.list[i]

		if r.Status == rulings.StatusDraft {
			out = append(out, rulings.Queued{Ruling: *r, Role: rulings.RoleJudge, Approvals: 1})
		}
	}

	return out, nil
}

func (f fakeRulings) Reviews(context.Context, string) ([]rulings.Review, error) {
	if f.unreviewed {
		return nil, nil
	}

	return []rulings.Review{{
		Revision: 1, ReviewerID: f.reviewerID, ReviewerName: "Judge One", Role: rulings.RoleJudge,
		Verdict: rulings.VerdictApprove, Note: "Clear.",
	}}, nil
}

func (f fakeRulings) ResolveSources(
	_ context.Context,
	list []rulings.Ruling,
) ([]rulings.Ruling, error) {
	return list, nil
}

func (f fakeRulings) List(_ context.Context, fl rulings.Filter) ([]rulings.Ruling, error) {
	var out []rulings.Ruling

	for i := range f.list {
		r := &f.list[i]

		hidden := rulings.Removed(r.Status) && !fl.Removed && fl.Status == ""
		ours := !fl.NotOnAA || strings.HasPrefix(r.ImportKey, rulings.KeyGlossary+":")

		if (fl.Kind == "" || r.Kind == fl.Kind) && !hidden && ours {
			out = append(out, *r)
		}
	}

	return out, nil
}

func (f fakeRulings) Unremoved(ctx context.Context) ([]rulings.Ruling, error) {
	return f.List(ctx, rulings.Filter{})
}

func cardsMark(c *rulings.Cards) string {
	if c == nil {
		return ""
	}

	return " cards=" + strings.Join(c.IDs, ",") + " " + c.Pages
}

func editMark(e rulings.Ending) string {
	if e.Edit {
		return " edit"
	}

	return ""
}

func (f fakeRulings) LinkBlock(_ context.Context, id, key string) error {
	if f.links != nil {
		*f.links = append(*f.links, id+" "+key)
	}

	return nil
}

func (f fakeRulings) IDByKey(_ context.Context, key string) (string, error) {
	for i := range f.list {
		r := &f.list[i]

		if r.ImportKey == key {
			return r.ID, nil
		}
	}

	// A ruling that a test imported gets the ID of the usual original.
	if f.imports != nil && slices.ContainsFunc(*f.imports, func(im rulings.Imported) bool {
		return im.ImportKey == key
	}) {
		return originalID, nil
	}

	return "", rulings.ErrNotFound
}

func (f fakeRulings) Get(_ context.Context, id string) (rulings.Ruling, []rulings.Revision, error) {
	for i := range f.list {
		r := &f.list[i]

		if r.ID == id {
			return *r, []rulings.Revision{r.Latest}, nil
		}
	}

	return rulings.Ruling{}, nil, rulings.ErrNotFound
}

func (f fakeRulings) Counts(context.Context) (map[string]map[string]int, error) {
	return map[string]map[string]int{"faq": {"published": len(f.list)}}, nil
}

func (f fakeRulings) Page(_ context.Context, page string) (string, time.Time, error) {
	if page != rulings.PageFAQ {
		return "", time.Time{}, rulings.ErrNoPage
	}

	return "==FAQ==\n{{RuleData\n|RulesText=Does [[Anger]] ready?//No.\n|RulesType=FAQ\n}}\n", t0, nil
}

func (f fakeRulings) Pages(_ context.Context, prefix string) (map[string]string, error) {
	if prefix != rulings.PageGlossary+":" {
		return nil, nil
	}

	return map[string]string{
		rulings.PageGlossary + ":Elusive": "{{SEO}}\nThe Archon Arcana text.\n[[Category:Glossary]]",
	}, nil
}

var t0 = time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)

const (
	rulingID   = "11111111-2222-3333-4444-555555555555"
	originalID = "99999999-2222-3333-4444-555555555555"
)

// reviewerAccounts are the Discord accounts of the test reviewers: u1, the
// user of token, signs in with Discord. The login service gives u1 every
// role, so the token picks the roles of a test.
var reviewerAccounts = fakeDiscordUsers{
	"d-u1": {ID: "u1", Roles: client.Roles, Admin: true},
}

func reviewHandler(t *testing.T, store Rulings) (http.Handler, ed25519.PrivateKey) {
	t.Helper()

	return reviewHandlerWith(t, store, nil)
}

func reviewHandlerWith(
	t *testing.T,
	store Rulings,
	agentics Agentics,
) (http.Handler, ed25519.PrivateKey) {
	t.Helper()

	c, err := content.Load()
	if err != nil {
		t.Fatal(err)
	}

	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}

	auth := client.New(client.Config{Keys: client.StaticKeys{"k1": pub}})

	return New(Options{
		Content: c, PreviewImages: blankImage, Rulings: store, Auth: auth,
		LoginSecret: "login-key", DiscordUsers: reviewerAccounts, Agentics: agentics,
		AASource: func(ctx context.Context, p rulings.AAPage) (string, error) {
			src, _, err := fakeRulings{}.Page(ctx, p.Key)

			return src, err
		},
	}).Handler(), priv
}

func token(t *testing.T, priv ed25519.PrivateKey, roles ...string) string {
	t.Helper()

	now := time.Now()

	tok, err := client.Sign(priv, "k1", &client.Claims{
		Issuer:   client.DefaultLoginURL,
		Audience: client.DefaultAudience,
		Subject:  "u1",
		Session:  "s1",
		IssuedAt: now.Unix(),
		Expires:  now.Add(time.Hour).Unix(),
		AuthTime: now.Unix(),
		Name:     "Judge",
		Roles:    roles,
	})
	if err != nil {
		t.Fatal(err)
	}

	return tok
}

func getAs(h http.Handler, path, tok string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, path, http.NoBody)
	r.Header.Set("Accept", "application/json")

	if tok != "" {
		r.AddCookie(&http.Cookie{Name: client.CookieName, Value: tok})
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)

	return rec
}

func TestReviewAccess(t *testing.T) {
	store := fakeRulings{list: []rulings.Ruling{{
		ID: rulingID, Kind: "faq", Authority: "mbr", Status: "published",
		ImportKey: "mrb-faq:0", Revisions: 1,
		Latest: rulings.Revision{Number: 1, Change: "import", Content: rulings.Content{
			Question: "Does [[Anger]] ready?", Answer: "'''Yes.'''",
		}},
	}}}

	h, priv := reviewHandler(t, store)

	cases := []struct {
		name, path, tok string
		want            int
		body            string
	}{
		{"signed out", "/manage/review", "", http.StatusUnauthorized, ""},
		{"no role", "/manage/review", token(t, priv), http.StatusForbidden, ""},
		{
			"judge",
			"/manage/review",
			token(t, priv, client.RoleCodexJudge),
			http.StatusOK,
			// The review shows the ruling as the Codex does: the page
			// is a search link.
			`Does <a href="/?q=Anger">Anger</a> ready?`,
		},
		{
			"editor",
			"/manage/review?kind=faq",
			token(t, priv, client.RoleCodexEditor),
			http.StatusOK,
			"mrb-faq:0",
		},
		{
			"other kind",
			"/manage/review?kind=commentary",
			token(t, priv, client.RoleCodexEditor),
			http.StatusOK,
			"0 records match",
		},
		{
			"rule not on archon arcana",
			"/manage/review?notaa=1",
			token(t, priv, client.RoleCodexEditor),
			http.StatusOK,
			"0 records match",
		},
		{
			"card missing",
			"/manage/review?card=Nope",
			token(t, priv, client.RoleCodexJudge),
			http.StatusOK,
			"No card has the title",
		},
		{
			"cards missing",
			"/manage/review?card=Nope,+Gone",
			token(t, priv, client.RoleCodexJudge),
			http.StatusOK,
			"No card has the title Nope, Gone.",
		},
		{
			"one ruling",
			"/manage/review/" + rulingID,
			token(t, priv, client.RoleCodexJudge),
			http.StatusOK,
			"Revision 1 · imported",
		},
		{
			"export",
			"/manage/export/aa-faq",
			token(t, priv, client.RoleCodexEditor),
			http.StatusOK,
			"|RulesText=Does [[Anger]] ready?//&#39;&#39;&#39;Yes.&#39;&#39;&#39;",
		},
		{
			"export without a source",
			"/manage/export/aa-ffg",
			token(t, priv, client.RoleCodexEditor),
			http.StatusOK,
			"No import saved this page yet",
		},
		{
			"export of no page",
			"/manage/export/nope",
			token(t, priv, client.RoleCodexEditor),
			http.StatusNotFound,
			"",
		},
		{
			"export for a judge",
			"/manage/export/aa-faq",
			token(t, priv, client.RoleCodexJudge),
			http.StatusForbidden,
			"",
		},
		{
			"glossary export",
			"/manage/export/aa-glossary",
			token(t, priv, client.RoleCodexEditor),
			http.StatusOK,
			"0 pages to update",
		},
		{"export signed out", "/manage/export/aa-faq", "", http.StatusUnauthorized, ""},
		{
			"no ruling",
			"/manage/review/nope",
			token(t, priv, client.RoleCodexJudge),
			http.StatusNotFound,
			"",
		},
	}

	for _, tc := range cases {
		rec := getAs(h, tc.path, tc.tok)
		if rec.Code != tc.want {
			t.Errorf("%s: status %d, want %d", tc.name, rec.Code, tc.want)
			continue
		}

		b, _ := io.ReadAll(rec.Body)
		if tc.body != "" && !bytes.Contains(b, []byte(tc.body)) {
			t.Errorf("%s: body has no %q", tc.name, tc.body)
		}

		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Errorf("%s: Cache-Control %q, want no-store", tc.name, got)
		}

		if got := rec.Header().Get("X-Robots-Tag"); !strings.Contains(got, "noindex") {
			t.Errorf("%s: X-Robots-Tag %q", tc.name, got)
		}
	}
}

func TestReviewOff(t *testing.T) {
	h, priv := reviewHandler(t, nil)

	if rec := getAs(
		h,
		"/manage/review",
		token(t, priv, client.RoleCodexJudge),
	); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status %d, want 503", rec.Code)
	}
}

func postAs(
	h http.Handler,
	path, tok string,
	form url.Values,
	site string,
) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Sec-Fetch-Site", site)
	r.AddCookie(&http.Cookie{Name: client.CookieName, Value: tok})

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)

	return rec
}

func TestReviewQueue(t *testing.T) {
	var verdicts []string

	store := fakeRulings{verdicts: &verdicts, list: []rulings.Ruling{
		{
			ID:        rulingID,
			Kind:      "commentary",
			Authority: "community",
			Status:    "draft",
			ImportKey: "sheet:2",
			Revisions: 1,
			First:     rulings.ChangeNew,
			Latest: rulings.Revision{
				Number: 1,
				Change: "new",
				Note:   "From the sheet.",
				Content: rulings.Content{
					Answer: "Anger readies.",
				},
			},
		},
	}}

	h, priv := reviewHandler(t, store)
	judge := token(t, priv, client.RoleCodexJudge)
	editor := token(t, priv, client.RoleCodexEditor)

	rec := getAs(h, "/manage/queue", judge)
	body := rec.Body.String()

	if rec.Code != http.StatusOK || !strings.Contains(body, "Anger readies.") ||
		!strings.Contains(body, "it publishes now") ||
		!strings.Contains(body, `action="/manage/queue/`+rulingID+`"`) ||
		!strings.Contains(body, "<strong>Judge One</strong> (judge) approved") {
		t.Fatalf("queue page %d:\n%s", rec.Code, body)
	}

	if rec := getAs(h, "/manage/queue", editor); rec.Code != http.StatusForbidden {
		t.Errorf("an editor opened the queue: %d", rec.Code)
	}

	path := "/manage/queue/" + rulingID
	cases := []struct {
		name     string
		form     url.Values
		site     string
		code     int
		location string
	}{
		{"approve", url.Values{"verdict": {"approve"}, "revision": {"1"}}, "same-origin",
			http.StatusSeeOther, "/manage/queue?done=draft&last=" + rulingID},
		{
			"changes without a note",
			url.Values{"verdict": {"changes"}, "revision": {"1"}},
			"same-origin",
			http.StatusSeeOther,
			"/manage/queue?done=draft&last=" + rulingID,
		},
		{"changes", url.Values{"verdict": {"changes"}, "revision": {"1"}, "note": {" Name it. "}},
			"same-origin", http.StatusSeeOther, "/manage/queue?done=draft&last=" + rulingID},
		{"stale", url.Values{"verdict": {"skip"}, "revision": {"2"}}, "same-origin",
			http.StatusSeeOther, "/manage/queue?error=stale"},
		{"bad verdict", url.Values{"verdict": {"publish"}, "revision": {"1"}}, "same-origin",
			http.StatusBadRequest, ""},
		{"cross site", url.Values{"verdict": {"approve"}, "revision": {"1"}}, "cross-site",
			http.StatusForbidden, ""},
	}

	for _, tc := range cases {
		rec := postAs(h, path, judge, tc.form, tc.site)
		if rec.Code != tc.code || rec.Header().Get("Location") != tc.location {
			t.Errorf("%s: %d %q", tc.name, rec.Code, rec.Header().Get("Location"))
		}
	}

	if len(verdicts) != 3 || verdicts[0] != rulingID+" 1 approve  u1" ||
		verdicts[1] != rulingID+" 1 changes  u1" || verdicts[2] != rulingID+" 1 changes Name it. u1" {
		t.Errorf("verdicts %q", verdicts)
	}

	if rec := getAs(
		h,
		"/manage/queue?done=published&last="+rulingID,
		judge,
	); !bytes.Contains(
		rec.Body.Bytes(),
		[]byte("The record is published."),
	) || !bytes.Contains(rec.Body.Bytes(), []byte(`href="/manage/review/`+rulingID+`"`)) {
		t.Error("the queue shows no result of the verdict")
	}
}

func TestRulingPageReview(t *testing.T) {
	var verdicts, edits []string

	draft := rulings.Ruling{
		ID: rulingID, Kind: "commentary", Authority: "community", Status: "draft",
		ImportKey: "sheet:2", Revisions: 1, First: rulings.ChangeNew,
		Latest: rulings.Revision{Number: 1, Change: "new", Content: rulings.Content{
			Answer: "Anger readies.",
		}},
		Origin: rulings.Origin{
			Title: "Bad Penny Press: Issue #9", URL: "https://example.com/9",
			Text: "Q: Does Anger ready?\nA: Yes.",
		},
	}
	store := fakeRulings{verdicts: &verdicts, edits: &edits, list: []rulings.Ruling{draft}}
	h, priv := reviewHandler(t, store)
	judge := token(t, priv, client.RoleCodexJudge)
	editor := token(t, priv, client.RoleCodexEditor)
	page := "/manage/review/" + rulingID

	body := getAs(h, page, judge).Body.String()
	for _, want := range []string{
		"<h1>New Community Commentary</h1>",
		`href="https://example.com/9"`,
		"<p>A: Yes.</p>",
		"it publishes now",
		`title="Approved by Judge One. The second approval publishes it."`,
		`<h2 id="review-heading">Review</h2>`,
		`action="/manage/queue/` + rulingID + `"`,
		`name="from" value="ruling"`,
		"Later <kbd>n</kbd>",
		`aria-label="Edit draft"`,
		`action="/manage/review/` + rulingID + `/edit"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("judge page has no %q", want)
		}
	}

	if !strings.Contains(body, "1 revision, 1 review") ||
		strings.Contains(body, "Why this ruling") {
		t.Error("the history does not hold the revision and its review")
	}

	if !strings.Contains(
		body,
		`id="edit-form" class="queue-form" method="post" action="/manage/review/`+
			rulingID+`/edit" hidden`,
	) {
		t.Error("the edit form is open without a press of the button")
	}

	if b := getAs(h, page+"?error=same", judge).Body.String(); strings.Contains(b,
		`/edit" hidden`) || !strings.Contains(b, "The edit changes nothing.") {
		t.Error("the edit form is closed after an error")
	}

	// An editor reads the ruling, with no step and no change forms.
	body = getAs(h, page, editor).Body.String()
	if strings.Contains(body, `name="verdict"`) || strings.Contains(body, "Edit draft") {
		t.Error("the editor page shows the wrong forms")
	}

	cases := []struct {
		name, path string
		form       url.Values
		location   string
	}{
		{"verdict from the page", "/manage/queue/" + rulingID,
			url.Values{"verdict": {"approve"}, "revision": {"1"}, "from": {"ruling"}},
			page + "?done=draft"},
		{"later", "/manage/queue/" + rulingID,
			url.Values{"verdict": {"skip"}, "revision": {"1"}},
			"/manage/queue?done=later&last=" + rulingID},
		{"edit", page + "/edit",
			url.Values{"revision": {"1"}, "answer": {" Anger readies a creature. "},
				"note": {"Clearer."}, "from": {"ruling"}, "source": {" [https://x/34 Issue #34] "},
				"date": {"2023-09-11"}},
			page + "?done=edited"},
		{"edit with a bad date", page + "/edit",
			url.Values{"revision": {"1"}, "answer": {"New."}, "date": {"bad"}, "from": {"ruling"}},
			page + "?error=date"},
		{"edit without a change", page + "/edit",
			url.Values{"revision": {"1"}, "answer": {"Anger readies."}, "from": {"queue"}},
			"/manage/queue?error=same"},
		{"empty edit", page + "/edit",
			url.Values{"revision": {"1"}, "answer": {" "}, "from": {"ruling"}},
			page + "?error=empty"},
		{"stale edit", page + "/edit",
			url.Values{"revision": {"2"}, "answer": {"New."}, "from": {"ruling"}},
			page + "?error=stale"},
		{"dismiss", page + "/dismiss",
			url.Values{"revision": {"1"}, "from": {"ruling"}},
			page + "?done=dismissed"},
		{"stale dismiss", page + "/dismiss",
			url.Values{"revision": {"2"}, "from": {"queue"}},
			"/manage/queue?error=stale"},
		{"retract", page + "/retract",
			url.Values{"revision": {"1"}, "from": {"ruling"}},
			page + "?done=retracted"},
		{"stale retract", page + "/retract",
			url.Values{"revision": {"2"}, "from": {"ruling"}},
			page + "?error=stale"},
	}

	for _, tc := range cases {
		rec := postAs(h, tc.path, judge, tc.form, "same-origin")
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != tc.location {
			t.Errorf("%s: %d %q", tc.name, rec.Code, rec.Header().Get("Location"))
		}
	}

	if len(edits) != 3 || edits[0] != rulingID+" 1 |Anger readies a creature.|Clearer. u1"+
		" source=[https://x/34 Issue #34] date=2023-09-11" ||
		edits[1] != "dismiss "+rulingID+" 1 u1" || edits[2] != "retract "+rulingID+" 1 u1  " {
		t.Errorf("edits %q", edits)
	}

	if rec := postAs(h, page+"/edit", judge, url.Values{"revision": {"1"}, "answer": {"x"}},
		"cross-site"); rec.Code != http.StatusForbidden {
		t.Errorf("a cross-site edit: %d", rec.Code)
	}
}

func TestRulingEnd(t *testing.T) {
	var ends []string

	store := fakeRulings{ends: &ends, list: []rulings.Ruling{
		{
			ID:        rulingID,
			Kind:      rulings.KindRuling,
			Status:    "published",
			ImportKey: "ffg-ruling:0",
			Revisions: 1,
			First:     rulings.ChangeImport,
			Latest: rulings.Revision{
				Number: 1,
				Change: rulings.ChangeImport,
				Content: rulings.Content{
					Answer: "Anger readies.",
				},
			},
		},
	}}
	h, priv := reviewHandler(t, store)
	judge := token(t, priv, client.RoleCodexJudge)
	page := "/manage/review/" + rulingID
	original := "99999999-2222-3333-4444-555555555555"

	body := getAs(h, page, judge).Body.String()
	for _, want := range []string{
		"Withdraw or delete", "Merge into another record", `id="end-form"`, `id="merge-dialog"`,
		`value="withdraw" checked`, `action="/manage/review/` + rulingID + `/end"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the page has no %q", want)
		}
	}

	cases := []struct {
		name     string
		form     url.Values
		location string
	}{
		{"withdraw", url.Values{"revision": {"1"}, "change": {"withdraw"}, "note": {" Old. "},
			"from": {"ruling"}}, page + "?done=ended"},
		{"delete", url.Values{"revision": {"1"}, "change": {"delete"}, "note": {"Test."},
			"from": {"ruling"}}, page + "?done=ended"},
		{
			"duplicate by link",
			url.Values{
				"revision": {"1"},
				"change":   {"duplicate"},
				"original": {
					"https://codex.keyforge.cards/manage/review/" + original,
				},
				"from": {"ruling"},
			},
			page + "?done=ended",
		},
		{"bad original", url.Values{"revision": {"1"}, "change": {"duplicate"},
			"original": {"nope"}, "from": {"ruling"}}, page + "?error=original"},
	}

	for _, tc := range cases {
		rec := postAs(h, page+"/end", judge, tc.form, "same-origin")
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != tc.location {
			t.Errorf("%s: %d %q", tc.name, rec.Code, rec.Header().Get("Location"))
		}
	}

	want := []string{
		rulingID + " 1 withdraw  Old.",
		rulingID + " 1 delete  Test.",
		rulingID + " 1 duplicate " + original + " ",
	}
	if !slices.Equal(ends, want) {
		t.Errorf("ends = %q", ends)
	}

	// Archon Arcana archives no rulebook FAQ, so a FAQ offers only a delete.
	store.list[0].Kind = rulings.KindFAQ
	if body := getAs(h, page, judge).Body.String(); strings.Contains(body, `value="withdraw"`) ||
		!strings.Contains(body, `value="delete" checked`) {
		t.Error("a FAQ offers a withdraw")
	}

	if rec := postAs(h, page+"/end", judge, url.Values{"revision": {"1"}, "change": {"x"}},
		"same-origin"); rec.Code != http.StatusBadRequest {
		t.Errorf("an unknown change: %d", rec.Code)
	}
}

func TestBotAssessments(t *testing.T) {
	c, err := content.Load()
	if err != nil {
		t.Fatal(err)
	}

	const published = "00000000-0000-4000-8000-000000000009"

	store := fakeRulings{reported: &[]rulings.Server{}, list: []rulings.Ruling{{
		ID: rulingID, Kind: "commentary", Status: "draft", Revisions: 1, First: rulings.ChangeNew,
		Latest: rulings.Revision{Number: 1, Change: rulings.ChangeNew, Content: rulings.Content{
			Question: "Does [[Anger]] ready?", Answer: "Yes.", Cards: []string{"anger"},
		}},
		Origin: rulings.Origin{Title: "Bad Penny Press: Issue #9", URL: "https://example.com/9"},
	}, {ID: published, Kind: "commentary", Status: rulings.StatusPublished}},
		reactions: map[string][]rulings.DiscordReaction{
			rulingID: {{DiscordID: "d-judge", Role: "judge", Verdict: "approve"}},
		}, follows: &[]string{"user-1"}}

	get := func(o Options, auth string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/api/bot/assessments",
			strings.NewReader(`{"servers":[{"id":"g1","name":"MKLV"},{"id":""}],"open":["`+
				rulingID+`","`+published+`"]}`))
		if auth != "" {
			r.Header.Set("Authorization", auth)
		}

		rec := httptest.NewRecorder()
		New(o).Handler().ServeHTTP(rec, r)

		return rec
	}

	snap := cards.NewSnapshot(&card.Dataset{Cards: []card.Card{{
		ID: "anger", Title: "Anger",
		Printings: []card.Printing{{Set: "cota", Image: "cota/anger.webp"}},
	}}})
	on := Options{
		Content: c, PreviewImages: blankImage, Rulings: store, BotSecret: "s3cret",
		Cards: staticCards{snap}, LoginSecret: "login-key", DiscordUsers: fakeDiscordUsers{
			"d-2": {ID: "user-2", Roles: []string{client.RoleCodexJudge}},
			"d-1": {
				ID:    "user-1",
				Roles: []string{client.RoleCodexJudge, client.RoleCodexEditor},
			},
			"d-3": {ID: "user-3"},
		},
	}

	if rec := get(
		Options{Content: c, PreviewImages: blankImage, Rulings: store},
		"Bearer ",
	); rec.Code !=
		http.StatusServiceUnavailable {
		t.Errorf("no secret: %d", rec.Code)
	}

	for _, bad := range []string{"", "Bearer nope", "s3cret"} {
		if rec := get(on, bad); rec.Code != http.StatusUnauthorized {
			t.Errorf("auth %q: %d", bad, rec.Code)
		}
	}

	rec := get(on, "Bearer s3cret")
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("assessments: %d %v", rec.Code, rec.Header())
	}

	var out struct {
		Servers   []string
		Items     []Assessment
		Closed    map[string]string
		Followers []string
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}

	if len(out.Servers) != 1 || out.Servers[0] != "on-1" || len(*store.reported) != 1 ||
		(*store.reported)[0].Name != "MKLV" {
		t.Errorf("servers %v, reported %v", out.Servers, *store.reported)
	}

	if len(out.Items) != 1 || out.Items[0].Question != "Does Anger ready?" ||
		out.Items[0].Step != "judge" ||
		out.Items[0].Needed != 2 ||
		out.Items[0].URL != "https://codex.keyforge.cards/manage/review/"+rulingID ||
		!strings.HasPrefix(out.Items[0].Why, "New ruling proposal.") ||
		out.Items[0].OriginTitle != "Bad Penny Press: Issue #9" ||
		out.Items[0].OriginURL != "https://example.com/9" ||
		out.Items[0].Label != "New Community Commentary" || out.Items[0].Proposal != "new" ||
		out.Items[0].Revision != 1 || out.Items[0].AnswerDiff != nil ||
		len(out.Items[0].Reactions) != 1 || out.Items[0].Reactions[0].DiscordID != "d-judge" {
		t.Errorf("items %+v", out.Items)
	}

	if len(out.Closed) != 1 || out.Closed[published] != rulings.StatusPublished {
		t.Errorf("closed %v", out.Closed)
	}

	// An unchanged answer is a 304 with no body for the ETag of the last one.
	tag := rec.Header().Get("ETag")
	if tag == "" {
		t.Fatal("the answer has no ETag")
	}

	again := httptest.NewRequest(http.MethodPost, "/api/bot/assessments",
		strings.NewReader(`{"servers":[{"id":"g1","name":"MKLV"}],"open":["`+
			rulingID+`","`+published+`"]}`))
	again.Header.Set("Authorization", "Bearer s3cret")
	// The compression middleware sends the tag as weak, and the bot sends
	// back what it got.
	again.Header.Set("If-None-Match", "W/"+tag)

	same := httptest.NewRecorder()
	New(on).Handler().ServeHTTP(same, again)

	if same.Code != http.StatusNotModified || same.Body.Len() != 0 ||
		same.Header().Get("ETag") != tag {
		t.Errorf("unchanged: %d, %d bytes, ETag %q", same.Code, same.Body.Len(),
			same.Header().Get("ETag"))
	}

	// Only the reviewer who turned the adds on follows.
	if !slices.Equal(out.Followers, []string{"d-1"}) {
		t.Errorf("followers %v", out.Followers)
	}

	if len(out.Items) == 1 && (len(out.Items[0].Images) != 1 ||
		!strings.HasSuffix(out.Items[0].Images[0], "cota/anger.webp")) {
		t.Errorf("images %v", out.Items[0].Images)
	}
}

func adminToken(t *testing.T, priv ed25519.PrivateKey) string {
	t.Helper()

	now := time.Now()

	tok, err := client.Sign(priv, "k1", &client.Claims{
		Issuer: client.DefaultLoginURL, Audience: client.DefaultAudience,
		Subject: "admin1", Session: "s1", IssuedAt: now.Unix(), Expires: now.Add(time.Hour).Unix(),
		AuthTime: now.Unix(), Name: "Admin", Admin: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	return tok
}

func TestServersPage(t *testing.T) {
	var switched []string

	h, priv := reviewHandler(t, fakeRulings{switched: &switched})
	admin := adminToken(t, priv)
	judge := token(t, priv, client.RoleCodexJudge)

	if rec := getAs(h, "/manage/servers", admin); rec.Code != http.StatusMovedPermanently ||
		rec.Header().Get("Location") != "/manage/settings#servers" {
		t.Errorf("the old servers page: %d %q", rec.Code, rec.Header().Get("Location"))
	}

	if rec := getAs(h, "/manage/settings", judge); rec.Code != http.StatusOK ||
		bytes.Contains(rec.Body.Bytes(), []byte("Discord servers")) ||
		bytes.Contains(rec.Body.Bytes(), []byte(`id="roles"`)) {
		t.Errorf("a judge sees the admin settings: %d", rec.Code)
	}

	rec := getAs(h, "/manage/settings", admin)
	body := rec.Body.String()

	if rec.Code != http.StatusOK || !strings.Contains(body, "MKLV") ||
		!strings.Contains(
			body,
			`action="/manage/servers/g2"`,
		) || !strings.Contains(body, `name="assessments" value="on" checked`) ||
		!strings.Contains(body, "Give or take a role") ||
		!strings.Contains(body, `<span class="mk-sidenav-label">Records</span>`) {
		t.Fatalf("settings page %d:\n%s", rec.Code, body)
	}

	if rec := postAs(
		h,
		"/manage/servers/g2",
		admin,
		url.Values{"assessments": {"on"}},
		"same-origin",
	); rec.Code !=
		http.StatusSeeOther {
		t.Errorf("turn on: %d", rec.Code)
	}

	if rec := postAs(
		h,
		"/manage/servers/g9",
		admin,
		url.Values{"assessments": {"on"}},
		"same-origin",
	); rec.Code !=
		http.StatusNotFound {
		t.Errorf("unknown server: %d", rec.Code)
	}

	if rec := postAs(
		h,
		"/manage/servers/g2",
		judge,
		url.Values{"assessments": {"on"}},
		"same-origin",
	); rec.Code !=
		http.StatusForbidden {
		t.Errorf("a judge switched a server: %d", rec.Code)
	}

	if len(switched) != 1 || switched[0] != "g2 true admin1" {
		t.Errorf("switched %v", switched)
	}
}

func TestNewRuling(t *testing.T) {
	var edits []string

	store := fakeRulings{edits: &edits}
	h, priv := reviewHandler(t, store)
	judge := token(t, priv, client.RoleCodexJudge)

	if rec := getAs(h, "/manage/new", judge); rec.Code != http.StatusOK ||
		!bytes.Contains(rec.Body.Bytes(), []byte("New record")) ||
		!bytes.Contains(
			rec.Body.Bytes(),
			[]byte(`<a href="/manage/new" aria-current="page"><svg`),
		) {
		t.Fatalf("form %d", rec.Code)
	}

	if rec := getAs(h, "/manage/new", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("signed out: %d", rec.Code)
	}

	cases := []struct {
		name string
		form url.Values
		code int
		want string
	}{
		{
			"no answer",
			url.Values{"kind": {"commentary"}, "answer": {" "}},
			422,
			"Write the ruling.",
		},
		{"bad kind", url.Values{"kind": {"x"}, "answer": {"A"}}, 422, "Pick the kind"},
		{"unknown card", url.Values{"kind": {"faq"}, "answer": {"Kept."}, "cards": {"Nope Card"}},
			422, "No card has the title Nope Card."},
		{"saved", url.Values{"kind": {"faq"}, "question": {" Q? "}, "answer": {" A. "}}, 303, ""},
		{"idea", url.Values{"kind": {"faq"}, "question": {"Does it?"}}, 303, ""},
		{"bad date", url.Values{"kind": {"faq"}, "answer": {"A"}, "date": {"9/11/23"}}, 422,
			"Pick the date"},
		{"source", url.Values{
			"kind": {"commentary"}, "answer": {"C."}, "date": {"2023-09-11"},
			"source": {" [https://x/34 Issue #34] "},
		}, 303, ""},
	}

	for _, tc := range cases {
		rec := postAs(h, "/manage/new", judge, tc.form, "same-origin")
		if rec.Code != tc.code || !bytes.Contains(rec.Body.Bytes(), []byte(tc.want)) {
			t.Errorf("%s: %d %s", tc.name, rec.Code, rec.Header().Get("Location"))
		}
	}

	if len(edits) != 3 || edits[0] != `create faq "Q?" "A." [] u1` ||
		edits[1] != `create faq "Does it?" "" [] u1` ||
		edits[2] != `create commentary "" "C." [] u1 source=[https://x/34 Issue #34] date=2023-09-11` {
		t.Errorf("creates %q", edits)
	}

	if rec := postAs(h, "/manage/new", judge, url.Values{"kind": {"faq"}, "answer": {"A"}},
		"cross-site"); rec.Code != http.StatusForbidden {
		t.Errorf("cross-site: %d", rec.Code)
	}
}

func TestExportDiff(t *testing.T) {
	c, err := content.Load()
	if err != nil {
		t.Fatal(err)
	}

	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}

	store := fakeRulings{list: []rulings.Ruling{
		{
			ID:        rulingID,
			Kind:      rulings.KindFAQ,
			Status:    rulings.StatusPublished,
			ImportKey: "mrb-faq:0",
			Latest: rulings.Revision{Number: 2, Content: rulings.Content{
				Question: "Does [[Anger]] ready?", Answer: "Yes.", AAType: "FAQ",
			}},
		},
	}}

	handler := func(live string, err error) http.Handler {
		return New(Options{
			Content: c, PreviewImages: blankImage, Rulings: store,
			Auth: client.New(client.Config{Keys: client.StaticKeys{"k1": pub}}),
			AASource: func(context.Context, rulings.AAPage) (string, error) {
				return live, err
			},
		}).Handler()
	}

	editor := token(t, priv, client.RoleCodexEditor)
	src, _, _ := store.Page(context.Background(), rulings.PageFAQ)

	edited := strings.Replace(src, "//No.", "//Maybe.", 1)
	more := src + "\n==FAQ==\n{{RuleData\n|RulesText=New?//Yes.\n|RulesType=FAQ\n}}\n"
	tight := strings.TrimSuffix(src, "\n") + "\n==FAQ==\n{{RuleData\n|RulesText=New?//Yes.\n}}\n"

	cases := []struct {
		name, live string
		err        error
		want, not  []string
	}{
		{"same as the import", src, nil,
			[]string{"Review change", "<mark>No</mark>", "<mark>Yes</mark>",
				`data-mk-copy="export-text"`, `id="export-text"`},
			[]string{"Take the Archon Arcana text", "Whitespace changes", "after the import"}},
		{
			"edited on AA",
			edited,
			nil,
			[]string{
				"Conflict",
				"<mark>Maybe</mark>",
				`form="take-0" title="Make the Archon Arcana text the newest revision">Use this</button>`,
				`name="index" value="0"`,
			},
			nil,
		},
		{
			"new on AA",
			more,
			nil,
			[]string{
				"Archon Arcana has 1 record that the import",
				"New on Archon Arcana",
				"Import this record",
			},
			nil,
		},
		{"no blank line", tight, nil,
			[]string{"Whitespace changes (1)"}, nil},
		{"AA down", "", errors.New("down"),
			[]string{"Archon Arcana could not be read now", "Review change"}, nil},
	}

	deleted := store
	deleted.list = []rulings.Ruling{store.list[0]}
	deleted.list[0].Status = rulings.StatusDeleted

	body := getAs(New(Options{
		Content: c, PreviewImages: blankImage, Rulings: deleted,
		Auth: client.New(client.Config{Keys: client.StaticKeys{"k1": pub}}),
		AASource: func(context.Context, rulings.AAPage) (string, error) {
			return src, nil
		},
	}).Handler(), "/manage/export/aa-faq", editor).Body.String()
	if !strings.Contains(body, ">Removed</span>") {
		t.Error("the export does not remove the block of a deleted ruling")
	}

	for _, tc := range cases {
		body := getAs(handler(tc.live, tc.err), "/manage/export/aa-faq", editor).Body.String()

		for _, w := range tc.want {
			if !strings.Contains(body, w) {
				t.Errorf("%s: no %q", tc.name, w)
			}
		}

		for _, n := range tc.not {
			if strings.Contains(body, n) {
				t.Errorf("%s: has %q", tc.name, n)
			}
		}
	}
}

func TestExportTake(t *testing.T) {
	c, err := content.Load()
	if err != nil {
		t.Fatal(err)
	}

	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}

	var ims []rulings.Imported

	store := fakeRulings{imports: &ims}
	src, _, _ := store.Page(context.Background(), rulings.PageFAQ)
	// Archon Arcana added a block before the ruling, so it is block 1 now.
	live := "==FAQ==\n{{RuleData\n|RulesText=First?//Yes.\n}}\n" +
		strings.Replace(src, "//No.", "//Maybe.", 1)
	h := New(Options{
		Content: c, PreviewImages: blankImage, Rulings: store,
		Auth: client.New(client.Config{Keys: client.StaticKeys{"k1": pub}}),
		AASource: func(context.Context, rulings.AAPage) (string, error) {
			return live, nil
		},
	}).Handler()
	editor := token(t, priv, client.RoleCodexEditor)

	rec := postAs(
		h,
		"/manage/export/aa-faq/take",
		editor,
		url.Values{"index": {"1"}},
		"same-origin",
	)
	if rec.Code != http.StatusSeeOther ||
		rec.Header().Get("Location") != "/manage/export/aa-faq?done=taken" {
		t.Fatalf("take: %d %q", rec.Code, rec.Header().Get("Location"))
	}

	if len(ims) != 1 || ims[0].ImportKey != "mrb-faq:0" || ims[0].Revision.Answer != "Maybe." {
		t.Fatalf("imports: %+v", ims)
	}

	if rec := postAs(
		h,
		"/manage/export/aa-faq/take",
		editor,
		url.Values{"index": {"5"}},
		"same-origin",
	); rec.Code != http.StatusNotFound {
		t.Errorf("missing block: %d", rec.Code)
	}

	// Block 0 is new on Archon Arcana with no imported block before it.
	form := url.Values{"index": {"0"}}
	if rec := postAs(
		h,
		"/manage/export/aa-faq/take",
		editor,
		form,
		"same-origin",
	); rec.Code != http.StatusConflict {
		t.Errorf("block not in the import: %d", rec.Code)
	}
}

func TestExportKeep(t *testing.T) {
	c, err := content.Load()
	if err != nil {
		t.Fatal(err)
	}

	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}

	var (
		ims    []rulings.Imported
		synced []string
	)

	store := fakeRulings{imports: &ims, synced: &synced}
	src, _, _ := store.Page(context.Background(), rulings.PageFAQ)
	live := strings.Replace(src, "//No.", "//Maybe.", 1)
	h := New(Options{
		Content: c, PreviewImages: blankImage, Rulings: store,
		Auth: client.New(client.Config{Keys: client.StaticKeys{"k1": pub}}),
		AASource: func(context.Context, rulings.AAPage) (string, error) {
			return live, nil
		},
	}).Handler()
	editor := token(t, priv, client.RoleCodexEditor)

	rec := postAs(h, "/manage/export/aa-faq/take", editor,
		url.Values{"index": {"0"}, "keep": {"1"}}, "same-origin")
	if rec.Code != http.StatusSeeOther ||
		rec.Header().Get("Location") != "/manage/export/aa-faq?done=kept" {
		t.Fatalf("keep: %d %q", rec.Code, rec.Header().Get("Location"))
	}

	if len(synced) != 1 || synced[0] != "aa-faq "+live {
		t.Errorf("synced = %q", synced)
	}

	if len(ims) != 0 {
		t.Errorf("keep imported the Archon Arcana text: %+v", ims)
	}
}

func TestExportImportNew(t *testing.T) {
	c, err := content.Load()
	if err != nil {
		t.Fatal(err)
	}

	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}

	var (
		ims    []rulings.Imported
		synced []string
	)

	store := fakeRulings{imports: &ims, synced: &synced}
	src, _, _ := store.Page(context.Background(), rulings.PageFAQ)
	live := src + "==FAQ==\n{{RuleData\n|RulesText=Later?//Yes.\n|RulesType=FAQ\n}}\n"
	h := New(Options{
		Content: c, PreviewImages: blankImage, Rulings: store,
		Auth: client.New(client.Config{Keys: client.StaticKeys{"k1": pub}}),
		AASource: func(context.Context, rulings.AAPage) (string, error) {
			return live, nil
		},
	}).Handler()
	editor := token(t, priv, client.RoleCodexEditor)

	form := url.Values{"index": {"1"}}
	if rec := postAs(
		h,
		"/manage/export/aa-faq/take",
		editor,
		form,
		"same-origin",
	); rec.Code != http.StatusSeeOther {
		t.Fatalf("import: %d", rec.Code)
	}

	if len(synced) != 1 || synced[0] != "aa-faq "+live {
		t.Errorf("synced = %q", synced)
	}

	if len(ims) != 1 || ims[0].ImportKey != "mrb-faq:1" || ims[0].Revision.Answer != "Yes." ||
		ims[0].Status != rulings.StatusPublished {
		t.Errorf("imports = %+v", ims)
	}
}

// TestExportLink checks the link of a live block to the published ruling
// that it holds: the block goes into the saved import, and the ruling gets
// its key, with no import.
func TestExportLink(t *testing.T) {
	c, err := content.Load()
	if err != nil {
		t.Fatal(err)
	}

	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}

	var (
		ims          []rulings.Imported
		synced, link []string
	)

	store := fakeRulings{imports: &ims, synced: &synced, links: &link}
	src, _, _ := store.Page(context.Background(), rulings.PageFAQ)
	live := src + "==FAQ==\n{{RuleData\n|RulesText=Later?//Yes.\n|RulesType=FAQ\n}}\n"
	h := New(Options{
		Content: c, PreviewImages: blankImage, Rulings: store,
		Auth: client.New(client.Config{Keys: client.StaticKeys{"k1": pub}}),
		AASource: func(context.Context, rulings.AAPage) (string, error) {
			return live, nil
		},
	}).Handler()
	editor := token(t, priv, client.RoleCodexEditor)

	rec := postAs(h, "/manage/export/aa-faq/take", editor,
		url.Values{"index": {"1"}, "link": {rulingID}}, "same-origin")
	if rec.Code != http.StatusSeeOther ||
		rec.Header().Get("Location") != "/manage/export/aa-faq?done=linked" {
		t.Fatalf("link: %d %q", rec.Code, rec.Header().Get("Location"))
	}

	if len(link) != 1 || link[0] != rulingID+" aa-faq:1" || len(synced) != 1 || len(ims) != 0 {
		t.Errorf("links = %q, synced = %d, imports = %d", link, len(synced), len(ims))
	}

	// Block 0 has its ruling already.
	if rec := postAs(
		h,
		"/manage/export/aa-faq/take",
		editor,
		url.Values{
			"index": {"0"},
			"link":  {rulingID},
		},
		"same-origin",
	); rec.Code != http.StatusConflict {
		t.Errorf("a linked block: %d", rec.Code)
	}
}

func TestRulingMerge(t *testing.T) {
	var ends []string

	store := fakeRulings{ends: &ends, list: []rulings.Ruling{
		{
			ID:        rulingID,
			Kind:      "commentary",
			Status:    "draft",
			Revisions: 1,
			First:     rulings.ChangeNew,
			Latest: rulings.Revision{Number: 1, Change: rulings.ChangeNew, Content: rulings.Content{
				Answer: "If the neighbor of [[Drecker]] is dealt damage, Drecker takes it after armor.",
			}},
		},
		{
			ID:        originalID,
			Kind:      "commentary",
			Status:    "published",
			ImportKey: "community-commentary:85",
			Revisions: 1,
			First:     rulings.ChangeImport,
			Latest: rulings.Revision{
				Number: 1,
				Change: rulings.ChangeImport,
				Content: rulings.Content{
					Answer: "When a neighbor of [[Drecker]] is dealt damage, Drecker takes it after armor.",
				},
			},
		},
		{
			ID:     "77777777-2222-3333-4444-555555555555",
			Kind:   "faq",
			Status: "published",
			First:  rulings.ChangeImport,
			Latest: rulings.Revision{
				Number:  1,
				Content: rulings.Content{Answer: "Something else."},
			},
		},
	}}
	h, priv := reviewHandler(t, store)
	judge := token(t, priv, client.RoleCodexJudge)
	page := "/manage/review/" + rulingID

	body := getAs(h, page, judge).Body.String()
	for _, want := range []string{
		"Another ruling has nearly the same words", `id="related"`, "% the same<",
		`data-merge-into="`, `data-merge-name="community-commentary:85"`, "Merge into this</button>",
		"it closes at once", "Close as a duplicate.", "Merge as an edit.",
		`data-find="/manage/review/find"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the page has no %q", want)
		}
	}

	if strings.Contains(body, "Something else.") {
		t.Error("the page shows an unrelated ruling")
	}

	form := url.Values{
		"revision": {"1"}, "change": {"duplicate"}, "original": {" aa-commentary:85 "},
		"edit": {"1"}, "from": {"ruling"},
	}
	if rec := postAs(h, page+"/end", judge, form, "same-origin"); rec.Code != http.StatusSeeOther {
		t.Fatalf("merge: %d", rec.Code)
	}

	if want := []string{
		rulingID + " 1 duplicate " + originalID + "  edit",
	}; !slices.Equal(
		ends,
		want,
	) {
		t.Errorf("ends = %q", ends)
	}

	form.Set("original", "community-commentary:999")
	if rec := postAs(
		h,
		page+"/end",
		judge,
		form,
		"same-origin",
	); rec.Header().
		Get("Location") !=
		page+"?error=original" {
		t.Errorf("a missing key: %d %q", rec.Code, rec.Header().Get("Location"))
	}

	rec := getAs(h, "/manage/review/find?q=drecker+armor&not="+rulingID, judge)

	var found []web.Found
	if err := json.Unmarshal(rec.Body.Bytes(), &found); err != nil {
		t.Fatal(err)
	}

	if len(found) != 1 || found[0].ID != originalID || found[0].Key != "community-commentary:85" {
		t.Errorf("found = %+v", found)
	}
}

func TestExportImportAndClose(t *testing.T) {
	c, err := content.Load()
	if err != nil {
		t.Fatal(err)
	}

	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}

	var (
		ims    []rulings.Imported
		synced []string
		ends   []string
	)

	store := fakeRulings{imports: &ims, synced: &synced, ends: &ends, list: []rulings.Ruling{{
		ID: rulingID, Kind: "faq", Status: "draft", Revisions: 1, First: rulings.ChangeNew,
		Latest: rulings.Revision{Number: 1, Change: rulings.ChangeNew, Content: rulings.Content{
			Question: "Does it happen later?", Answer: "Yes, it does.",
		}},
	}}}
	src, _, _ := store.Page(context.Background(), rulings.PageFAQ)
	live := src + "==FAQ==\n{{RuleData\n|RulesText=Does it happen later?//Yes, it does.\n|RulesType=FAQ\n}}\n"
	h := New(Options{
		Content: c, PreviewImages: blankImage, Rulings: store,
		Auth: client.New(client.Config{Keys: client.StaticKeys{"k1": pub}}),
		AASource: func(context.Context, rulings.AAPage) (string, error) {
			return live, nil
		},
	}).Handler()
	editor := token(t, priv, client.RoleCodexEditor)

	body := getAs(h, "/manage/export/aa-faq", editor).Body.String()
	for _, want := range []string{"Proposals like this record", ">Import and close<", `name="close" value="` + rulingID + `"`} {
		if !strings.Contains(body, want) {
			t.Errorf("the export has no %q", want)
		}
	}

	form := url.Values{"index": {"1"}, "close": {rulingID}}

	rec := postAs(h, "/manage/export/aa-faq/take", editor, form, "same-origin")
	if rec.Code != http.StatusSeeOther ||
		rec.Header().Get("Location") != "/manage/export/aa-faq?done=closed" {
		t.Fatalf("import and close: %d %q", rec.Code, rec.Header().Get("Location"))
	}

	if len(ims) != 1 || ims[0].ImportKey != "mrb-faq:1" {
		t.Errorf("imports = %+v", ims)
	}

	if len(ends) != 1 || !strings.HasPrefix(ends[0], rulingID+" 1 duplicate "+originalID+" ") {
		t.Errorf("ends = %q", ends)
	}
}

func TestDiscordFollowHidden(t *testing.T) {
	h, priv := cardsHandler(t, fakeRulings{follows: &[]string{}})
	judge := token(t, priv, client.RoleCodexJudge)

	// The judge has no Discord sign-in in this handler.
	body := getAs(h, "/manage/settings", judge).Body.String()
	if strings.Contains(body, `name="follow"`) ||
		!strings.Contains(body, "Add Discord as a sign-in") {
		t.Error("a reviewer without Discord sees the Discord switch, or no hint")
	}
}

func TestDiscordFollowToggle(t *testing.T) {
	follows := []string{}
	h, priv := reviewHandler(t, fakeRulings{follows: &follows})
	judge := token(t, priv, client.RoleCodexJudge)

	body := getAs(h, "/manage/settings", judge).Body.String()
	if !strings.Contains(body, `role="switch" name="follow" value="on">`) {
		t.Fatalf("the settings have no opt-in:\n%s", body)
	}

	rec := postAs(h, "/manage/settings/discord", judge, url.Values{"follow": {"on"}}, "same-origin")
	if rec.Code != http.StatusSeeOther ||
		rec.Header().Get("Location") != "/manage/settings?done=follow_on" ||
		len(follows) != 1 {
		t.Fatalf("turn on: %d %q %v", rec.Code, rec.Header().Get("Location"), follows)
	}

	body = getAs(h, "/manage/settings?done=follow_on", judge).Body.String()
	if !strings.Contains(body, `name="follow" value="on" checked`) ||
		!strings.Contains(body, "The bot adds you to each new assessments post") {
		t.Error("the settings have no opt-out")
	}

	// A switch that is off sends no follow value.
	postAs(h, "/manage/settings/discord", judge, url.Values{}, "same-origin")

	if len(follows) != 0 {
		t.Errorf("turn off: %v", follows)
	}
}

// TestRulingsRoles checks that a viewer only reads the review, and that a
// proposer also proposes but gives no verdict.
func TestRulingsRoles(t *testing.T) {
	h, priv := reviewHandler(t, fakeRulings{})
	viewer := token(t, priv, client.RoleCodexViewer)
	proposer := token(t, priv, client.RoleCodexProposer)
	form := url.Values{"verdict": {"approve"}, "revision": {"1"}}

	for _, c := range []struct {
		name, tok, method, path string
		want                    int
	}{
		{"viewer list", viewer, http.MethodGet, "/manage/review", http.StatusOK},
		{"viewer new form", viewer, http.MethodGet, "/manage/new", http.StatusForbidden},
		{"viewer queue", viewer, http.MethodGet, "/manage/queue", http.StatusForbidden},
		{"viewer flag", viewer, http.MethodPost, "/manage/review/r1/flag", http.StatusForbidden},
		{"proposer new form", proposer, http.MethodGet, "/manage/new", http.StatusOK},
		{"proposer queue", proposer, http.MethodGet, "/manage/queue", http.StatusForbidden},
		{"proposer verdict", proposer, http.MethodPost, "/manage/queue/r1", http.StatusForbidden},
		{"proposer dismiss", proposer, http.MethodPost, "/manage/review/r1/dismiss", http.StatusForbidden},
	} {
		var code int
		if c.method == http.MethodGet {
			code = getAs(h, c.path, c.tok).Code
		} else {
			code = postAs(h, c.path, c.tok, form, "same-origin").Code
		}

		if code != c.want {
			t.Errorf("%s: %d, want %d", c.name, code, c.want)
		}
	}

	body := getAs(h, "/manage/review", viewer).Body.String()
	if strings.Contains(body, "New record") || strings.Contains(body, "Review queue") {
		t.Error("a viewer sees the tabs of a proposer or a reviewer")
	}

	body = getAs(h, "/manage/review", proposer).Body.String()
	if !strings.Contains(body, "New record") || strings.Contains(body, "Review queue") {
		t.Error("a proposer does not see only the proposal tab")
	}
}

func TestGlossaryExport(t *testing.T) {
	store := fakeRulings{list: []rulings.Ruling{{
		ID: rulingID, Kind: rulings.KindRule, Status: rulings.StatusPublished,
		ImportKey: rulings.KeyGlossary + ":elusive", Revisions: 2,
		Latest: rulings.Revision{Number: 2, Content: rulings.Content{
			Question: "Elusive", Answer: "The rulebook text.",
		}},
	}}}

	h, priv := reviewHandler(t, store)

	rec := getAs(h, "/manage/export/aa-glossary", token(t, priv, client.RoleCodexEditor))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}

	for _, part := range []string{
		"1 page to update",
		"Archon Arcana now",
		"<mark>Archon Arcana</mark>",
		"<mark>rulebook</mark>",
		"{{SEO}}\nThe rulebook text.\n\n[[Category:Glossary]]",
		`href="https://www.archonarcana.com/w143/index.php?action=edit&amp;title=Elusive"`,
		`data-mk-copy="glossary-text-0"`,
	} {
		if !bytes.Contains(rec.Body.Bytes(), []byte(part)) {
			t.Errorf("body has no %q", part)
		}
	}
}

// TestSettingsAccess checks that a Codex role or the admin flag opens the
// settings, and that the overview has the counts and the workflow.
func TestSettingsAccess(t *testing.T) {
	h, priv := reviewHandler(t, fakeRulings{})
	viewer := token(t, priv, client.RoleCodexViewer)
	nobody := token(t, priv)
	admin := adminToken(t, priv)

	if rec := getAs(h, "/manage/settings", viewer); rec.Code != http.StatusOK ||
		!bytes.Contains(rec.Body.Bytes(), []byte("You get no posts with your roles")) {
		t.Errorf("viewer: %d", rec.Code)
	}

	if rec := getAs(h, "/manage/settings", nobody); rec.Code != http.StatusForbidden {
		t.Errorf("a user without a role: %d", rec.Code)
	}

	if rec := getAs(h, "/manage/settings", admin); rec.Code != http.StatusOK ||
		!bytes.Contains(rec.Body.Bytes(), []byte("You have no Codex role")) {
		t.Errorf("an admin without a role: %d", rec.Code)
	}

	if rec := getAs(h, "/manage", viewer); rec.Code != http.StatusOK ||
		!bytes.Contains(rec.Body.Bytes(), []byte("The workflow of a record")) ||
		!bytes.Contains(rec.Body.Bytes(), []byte("Your roles:")) {
		t.Errorf("overview: %d", rec.Code)
	}

	// A reader without a role gets the welcome page with the way to access.
	if rec := getAs(h, "/manage", nobody); rec.Code != http.StatusOK ||
		!bytes.Contains(rec.Body.Bytes(), []byte("Connect Discord on your account page")) ||
		bytes.Contains(rec.Body.Bytes(), []byte("The workflow of a record")) {
		t.Errorf("overview without a role: %d", rec.Code)
	}

	if rec := getAs(h, "/manage", ""); rec.Code != http.StatusOK ||
		!bytes.Contains(rec.Body.Bytes(), []byte(">Sign in<")) {
		t.Errorf("overview signed out: %d", rec.Code)
	}
}

func TestLiveRoles(t *testing.T) {
	c, err := content.Load()
	if err != nil {
		t.Fatal(err)
	}

	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}

	login := fakeDiscordUsers{"d-u1": {ID: "u1", Roles: []string{client.RoleCodexViewer}}}
	h := New(Options{
		Content: c, PreviewImages: blankImage, Rulings: fakeRulings{follows: &[]string{}},
		Auth:        client.New(client.Config{Keys: client.StaticKeys{"k1": pub}}),
		LoginSecret: "login-key", DiscordUsers: login,
	}).Handler()
	judge := token(t, priv, client.RoleCodexJudge)
	follow := url.Values{"follow": {"on"}}

	// The token is a judge, but the login service took the role away.
	if rec := postAs(
		h,
		"/manage/settings/discord",
		judge,
		follow,
		"same-origin",
	); rec.Code != http.StatusForbidden {
		t.Errorf("a role that login took away: %d", rec.Code)
	}

	delete(login, "d-u1")

	rec := postAs(h, "/manage/settings/discord", judge, follow, "same-origin")
	if rec.Code != http.StatusSeeOther ||
		!strings.Contains(rec.Header().Get("Location"), "error=roles") {
		t.Errorf("a failed check: %d %q", rec.Code, rec.Header().Get("Location"))
	}
}

func TestRulingPendingEnd(t *testing.T) {
	store := fakeRulings{list: []rulings.Ruling{{
		ID:        rulingID,
		Kind:      "commentary",
		Status:    "draft",
		ImportKey: "community-commentary:1",
		Revisions: 2,
		First:     rulings.ChangeImport,
		Latest: rulings.Revision{
			Number: 2, Change: rulings.ChangeDelete, AuthorID: "someone-else",
			Content: rulings.Content{Answer: "Old test."},
		},
	}}}
	h, priv := reviewHandler(t, store)
	body := getAs(
		h,
		"/manage/review/"+rulingID,
		token(t, priv, client.RoleCodexJudge),
	).Body.String()

	for _, gone := range []string{"Withdraw or delete", "Merge into another record"} {
		if strings.Contains(body, gone) {
			t.Errorf("the page offers %q while a deletion waits", gone)
		}
	}

	if !strings.Contains(body, "Approve deletion") {
		t.Error("the approve button does not name the deletion")
	}
}
