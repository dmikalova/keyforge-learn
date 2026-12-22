package server

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/dmikalova/login/client"

	"github.com/dmikalova/keyforge-learn/internal/content"
	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

type fakeDocs struct {
	doc     rulings.Document
	added   *[]rulings.DocChange
	decided *[]string
}

func (f fakeDocs) Document(context.Context, string) (rulings.Document, error) { return f.doc, nil }

func (f fakeDocs) AddDocRevision(
	_ context.Context, _ string, c rulings.DocChange, _ rulings.Reviewer,
) (int, error) {
	*f.added = append(*f.added, c)

	return len(f.doc.Revisions) + 1, nil
}

func (f fakeDocs) DecideDoc(
	_ context.Context,
	_ string,
	n int,
	verdict, _ string,
	rv rulings.Reviewer,
) error {
	*f.decided = append(*f.decided, fmt.Sprintf("%d %s %s", n, verdict, rv.ID))

	return f.doc.Allowed(n, verdict)
}

func testDoc() rulings.Document {
	info, _ := rulings.DocumentByID(rulings.DocTimingChart)
	now := time.Now()

	return rulings.Document{
		Info: info, Published: 1, PublishedAt: now,
		Revisions: []rulings.DocRevision{
			{
				Number:    1,
				Body:      rulings.TimingChartSeed,
				Kind:      rulings.DocSeed,
				State:     rulings.DocStatePublished,
				CreatedAt: now,
			},
			{
				Number:     2,
				Body:       strings.Replace(rulings.TimingChartSeed, "New Turn", "Next Turn", 1),
				Base:       1,
				Kind:       rulings.DocSuggestion,
				AuthorID:   "u9",
				AuthorName: "judge9",
				State:      rulings.DocStateOpen,
				CreatedAt:  now,
			},
			{
				Number:     3,
				Body:       rulings.TimingChartSeed + "\nAgent text.\n",
				Base:       1,
				Kind:       rulings.DocAgentic,
				AuthorID:   "u1",
				AuthorName: "me",
				State:      rulings.DocStateAgentic,
				CreatedAt:  now,
			},
		},
	}
}

func docHandler(t *testing.T, f fakeDocs) (*Server, http.Handler, ed25519.PrivateKey) {
	t.Helper()

	c, err := content.Load()
	if err != nil {
		t.Fatal(err)
	}

	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}

	s := New(Options{
		Content: c, PreviewImages: blankImage, Documents: f,
		Auth: client.New(client.Config{Keys: client.StaticKeys{"k1": pub}}),
		AASource: func(context.Context, rulings.AAPage) (string, error) {
			return "", errAAMissing
		},
	})

	return s, s.Handler(), priv
}

func TestDocumentPages(t *testing.T) {
	var (
		added   []rulings.DocChange
		decided []string
	)

	f := fakeDocs{doc: testDoc(), added: &added, decided: &decided}
	s, h, priv := docHandler(t, f)

	if rec := getAs(h, "/comprehensive-timing-chart", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("page before the refresh: %d", rec.Code)
	}

	s.RefreshDocuments(context.Background())

	rec := getAs(h, "/comprehensive-timing-chart", "")
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte(`id="P1a"`)) {
		t.Fatalf("public page: %d", rec.Code)
	}

	rec = getAs(h, "/comprehensive-timing-chart/t4a", "")
	share := rec.Body.String()

	for _, want := range []string{
		`data-doc-target="T4a"`,
		`<meta property="og:description" content="§ 1 — Turn Sequence (T)`,
		`T4a: Start of “choose a house” step · Comprehensive Timing Chart`,
		`<meta name="twitter:card" content="summary">`,
	} {
		if rec.Code != http.StatusOK || !strings.Contains(share, want) {
			t.Errorf("share page %d has no %q", rec.Code, want)
		}
	}

	if rec := getAs(h, "/comprehensive-timing-chart/Z99", ""); rec.Code != http.StatusNotFound {
		t.Errorf("unknown share key: %d", rec.Code)
	}

	rec = getAs(h, "/glossary", "")
	if !bytes.Contains(
		rec.Body.Bytes(),
		[]byte(`id="comprehensive-timing-chart-4--play-a-card-p"`),
	) {
		t.Error("the glossary has no timing chart section")
	}

	judge := token(t, priv, client.RoleCodexJudge)
	timing := token(t, priv, client.RoleCodexEditorTiming)
	agentic := token(t, priv, client.RoleCodexJudgeAgentic)

	cases := []struct {
		name, path, tok string
		want            int
		has, hasNot     string
	}{
		{
			"signed out",
			"/manage/documents/comprehensive-timing-chart",
			"",
			http.StatusUnauthorized,
			"",
			"",
		},
		{
			"no role",
			"/manage/documents/comprehensive-timing-chart",
			token(t, priv),
			http.StatusForbidden,
			"",
			"",
		},
		{
			"judge list",
			"/manage/documents/comprehensive-timing-chart",
			judge,
			http.StatusOK,
			"Revision 2",
			"Revision 3",
		},
		{
			"agentic list",
			"/manage/documents/comprehensive-timing-chart",
			agentic,
			http.StatusOK,
			"Revision 3",
			"",
		},
		{
			"judge agentic revision",
			"/manage/documents/comprehensive-timing-chart/3",
			judge,
			http.StatusNotFound,
			"",
			"",
		},
		{
			"judge revision",
			"/manage/documents/comprehensive-timing-chart/2",
			judge,
			http.StatusOK,
			"Ne<mark>xt</mark>",
			`value="publish"`,
		},
		{
			"timing revision",
			"/manage/documents/comprehensive-timing-chart/2",
			timing,
			http.StatusOK,
			`value="publish"`,
			"",
		},
		{
			"agentic revision",
			"/manage/documents/comprehensive-timing-chart/3",
			agentic,
			http.StatusOK,
			`value="promote"`,
			"",
		},
		{
			"judge edit",
			"/manage/documents/comprehensive-timing-chart/edit",
			judge,
			http.StatusOK,
			"Submit the suggestion",
			"Agentic proposal",
		},
		{
			"viewer edit",
			"/manage/documents/comprehensive-timing-chart/edit",
			token(t, priv, client.RoleCodexViewer),
			http.StatusForbidden,
			"",
			"",
		},
		{
			"export",
			"/manage/documents/comprehensive-timing-chart/export",
			token(t, priv, client.RoleCodexEditor),
			http.StatusOK,
			"does not exist on Archon Arcana yet",
			"",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := getAs(h, tc.path, tc.tok)
			if r.Code != tc.want {
				t.Fatalf("status %d, want %d", r.Code, tc.want)
			}

			body := r.Body.String()
			if tc.has != "" && !strings.Contains(body, tc.has) {
				t.Errorf("no %q", tc.has)
			}

			if tc.hasNot != "" && strings.Contains(body, tc.hasNot) {
				t.Errorf("has %q", tc.hasNot)
			}
		})
	}

	post := func(path, tok string, form url.Values) int {
		return postAs(h, path, tok, form, "same-origin").Code
	}

	if code := post(
		"/manage/documents/comprehensive-timing-chart/2/decide",
		judge,
		url.Values{"verdict": {"publish"}},
	); code != http.StatusSeeOther ||
		len(decided) != 0 {
		t.Fatalf("judge publish: %d %v", code, decided)
	}

	if code := post(
		"/manage/documents/comprehensive-timing-chart/2/decide",
		timing,
		url.Values{"verdict": {"publish"}},
	); code != http.StatusSeeOther ||
		len(decided) != 1 {
		t.Fatalf("timing editor publish: %d %v", code, decided)
	}

	body := strings.ReplaceAll(rulings.TimingChartSeed, "\n", "\r\n")
	if code := post(
		"/manage/documents/comprehensive-timing-chart/edit",
		judge,
		url.Values{"body": {body}, "base": {"1"}},
	); code != http.StatusSeeOther ||
		len(added) != 0 {
		t.Fatalf("same text: %d %v", code, len(added))
	}

	edit := url.Values{
		"body":    {body + "More.\r\n"},
		"base":    {"1"},
		"agentic": {"1"},
		"note":    {" why "},
	}
	if code := post(
		"/manage/documents/comprehensive-timing-chart/edit",
		judge,
		edit,
	); code != http.StatusSeeOther ||
		len(added) != 1 {
		t.Fatalf("suggest: %d %v", code, len(added))
	}

	if a := added[0]; a.Agentic || a.Note != "why" || strings.Contains(a.Body, "\r") {
		t.Errorf("a judge suggestion: %+v", a)
	}

	if code := post(
		"/manage/documents/comprehensive-timing-chart/edit",
		agentic,
		edit,
	); code != http.StatusSeeOther ||
		!added[1].Agentic {
		t.Fatalf("agentic suggest: %d", code)
	}

	preview := url.Values{
		"body":    {strings.Replace(body, "New Turn", "Fresh Turn", 1)},
		"base":    {"1"},
		"preview": {"1"},
	}

	rec = postAs(
		h,
		"/manage/documents/comprehensive-timing-chart/edit",
		judge,
		preview,
		"same-origin",
	)
	if rec.Code != http.StatusOK || len(added) != 2 {
		t.Fatalf("preview: %d, %d added", rec.Code, len(added))
	}

	page := rec.Body.String()
	for _, want := range []string{`id="preview"`, "doc-changed", "Fresh Turn", "mk-diff-del"} {
		if !strings.Contains(page, want) {
			t.Errorf("the preview has no %q", want)
		}
	}
}

func TestPreviewText(t *testing.T) {
	long := strings.Repeat("word ", 150)

	got := previewText(long + "\n" + long + "\n" + long)
	if !strings.HasSuffix(got, "\n…") || len([]rune(got)) > previewMax {
		t.Errorf("got %d runes, ending %q", len([]rune(got)), got[len(got)-10:])
	}

	if got := previewText("a\nb"); got != "a\nb" {
		t.Errorf("short text: %q", got)
	}
}
