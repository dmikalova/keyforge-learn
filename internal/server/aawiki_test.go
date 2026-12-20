package server

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/dmikalova/login/client"

	"github.com/dmikalova/keyforge-learn/internal/content"
	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

// fakeWiki is an Archon Arcana page in memory.
type fakeWiki struct {
	live  string
	saved []string
}

func (f *fakeWiki) Save(
	_ context.Context,
	_, expect, _ string,
	build func(string) (string, error),
) error {
	if LiveSum(f.live) != expect {
		return errAAChanged
	}

	text, err := build(f.live)
	if err != nil {
		return err
	}

	f.saved = append(f.saved, text)

	return nil
}

func TestDocExportSave(t *testing.T) {
	c, err := content.Load()
	if err != nil {
		t.Fatal(err)
	}

	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}

	var added []rulings.DocChange

	var decided []string

	wiki := &fakeWiki{live: "old text\n"}
	s := New(Options{
		Content: c, PreviewImages: blankImage,
		Documents: fakeDocs{doc: testDoc(), added: &added, decided: &decided},
		Auth:      client.New(client.Config{Keys: client.StaticKeys{"k1": pub}}),
		AASource: func(context.Context, rulings.AAPage) (string, error) {
			return wiki.live, nil
		},
		AAWiki: wiki,
	})
	h := s.Handler()

	judge := token(t, priv, client.RoleCodexJudge)
	timing := token(t, priv, client.RoleCodexEditorTimingChart)
	path := "/manage/documents/comprehensive-timing-chart/export"

	if rec := getAs(h, path, judge); bytes.Contains(rec.Body.Bytes(), []byte("aa-save")) {
		t.Error("a judge sees the save button")
	}

	rec := getAs(h, path, timing)
	if !bytes.Contains(rec.Body.Bytes(), []byte(`data-mk-open="aa-save"`)) ||
		!bytes.Contains(rec.Body.Bytes(), []byte("1 line on Archon Arcana is not imported")) {
		t.Fatalf("the timing editor has no save dialog: %d", rec.Code)
	}

	form := url.Values{"live": {LiveSum(wiki.live)}}
	if rec := postAs(
		h,
		path+"/save",
		judge,
		form,
		"same-origin",
	); rec.Code != http.StatusForbidden {
		t.Errorf("judge save: %d", rec.Code)
	}

	rec = postAs(h, path+"/save", timing, form, "same-origin")
	if loc := rec.Header().Get("Location"); !strings.HasSuffix(loc, "done=aasaved") ||
		len(wiki.saved) != 1 || !strings.Contains(wiki.saved[0], `<span id="P1a">`) {
		t.Fatalf("save: %d %s %d", rec.Code, loc, len(wiki.saved))
	}

	wiki.live = "changed\n"

	rec = postAs(h, path+"/save", timing, form, "same-origin")
	if loc := rec.Header().Get("Location"); !strings.HasSuffix(loc, "error=aachanged") ||
		len(wiki.saved) != 1 {
		t.Errorf("stale save: %s", loc)
	}
}

func TestMediaWikiSave(t *testing.T) {
	var edit url.Values

	page := "Old text"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()

		w.Header().Set("Content-Type", "application/json; charset=utf-8")

		switch {
		case r.Form.Get("meta") == "tokens":
			kind := r.Form.Get("type")
			_, _ = io.WriteString(w, `{"query":{"tokens":{"`+kind+`token":"t-`+kind+`"}}}`)
		case r.Form.Get("action") == "login":
			if r.PostForm.Get("lgtoken") != "t-login" {
				t.Errorf("login token: %q", r.PostForm.Get("lgtoken"))
			}

			http.SetCookie(w, &http.Cookie{Name: "s", Value: "1"})
			_, _ = io.WriteString(w, `{"login":{"result":"Success"}}`)
		case r.Form.Get("prop") == "revisions":
			_, _ = io.WriteString(w, `{"query":{"pages":[{"revisions":[{"timestamp":"T1",`+
				`"slots":{"main":{"content":"`+page+`"}}}]}]}}`)
		case r.Form.Get("action") == "edit":
			if _, err := r.Cookie("s"); err != nil {
				t.Error("the edit has no session cookie")
			}

			edit = r.PostForm
			_, _ = io.WriteString(w, `{"edit":{"result":"Success"}}`)
		default:
			t.Errorf("unexpected call %v", r.Form)
		}
	}))
	defer srv.Close()

	w := &mediaWiki{api: srv.URL, user: "U@B", password: "p"}
	build := func(live string) (string, error) { return live + " and new", nil }

	if err := w.Save(
		context.Background(),
		"Page",
		LiveSum("other"),
		"s",
		build,
	); !errors.Is(
		err,
		errAAChanged,
	) {
		t.Errorf("stale save: %v", err)
	}

	if err := w.Save(context.Background(), "Page", LiveSum(page+"\n"), "sum", build); err != nil {
		t.Fatal(err)
	}

	if edit.Get("text") != "Old text and new" || edit.Get("basetimestamp") != "T1" ||
		edit.Get("token") != "t-csrf" || edit.Get("nocreate") != "1" {
		t.Errorf("edit: %v", edit)
	}
}

func TestMediaWikiErrorPage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=UTF-8")
		_, _ = io.WriteString(w, "<br />\n<b>Fatal error</b>: Uncaught Exception")
	}))
	defer srv.Close()

	w := &mediaWiki{api: srv.URL, user: "U@B", password: "p"}

	err := w.Save(
		context.Background(),
		"Page",
		"",
		"s",
		func(string) (string, error) { return "", nil },
	)
	if !errors.Is(err, errNotAPI) || !strings.Contains(err.Error(), `"text/html; charset=UTF-8"`) {
		t.Errorf("error page: %v", err)
	}
}

func TestMediaWikiMovedAPI(t *testing.T) {
	var calls []string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.URL.Path)
		_ = r.ParseForm()

		switch r.URL.Path {
		case "/w139/api.php":
			w.Header().Set("Content-Type", "text/html; charset=UTF-8")
			_, _ = io.WriteString(w, "<b>Fatal error</b>")
		case "/w143/api.php":
			w.Header().Set("Content-Type", "application/json")

			if r.Form.Get("meta") == "tokens" {
				_, _ = io.WriteString(w, `{"query":{"tokens":{"logintoken":"t"}}}`)

				return
			}

			_, _ = io.WriteString(w, `{"login":{"result":"Success"}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	w := &mediaWiki{
		api:      srv.URL + "/w139/api.php",
		user:     "U@B",
		password: "p",
		candidates: []string{
			srv.URL + "/w140/api.php",
			srv.URL + "/w143/api.php",
			srv.URL + "/w144/api.php",
		},
	}

	if _, err := w.session(context.Background()); err != nil {
		t.Fatal(err)
	}

	if w.api != srv.URL+"/w143/api.php" {
		t.Errorf("api = %s", w.api)
	}

	calls = nil

	if _, err := w.session(
		context.Background(),
	); err != nil || len(calls) != 2 ||
		calls[0] != "/w143/api.php" {
		t.Errorf("second session: %v %v", err, calls)
	}
}

func TestTimingChartExport(t *testing.T) {
	var (
		added   []rulings.DocChange
		decided []string
	)

	_, h, priv := docHandler(t, fakeDocs{doc: testDoc(), added: &added, decided: &decided})

	rec := getAs(h, "/manage/export/timing-chart", token(t, priv, client.RoleCodexJudge))
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte("box-number")) ||
		!bytes.Contains(rec.Body.Bytes(), []byte("does not exist on Archon Arcana")) {
		t.Fatalf("timing chart export: %d", rec.Code)
	}
}

func TestWithRulebookTiming(t *testing.T) {
	c, err := content.Load()
	if err != nil {
		t.Fatal(err)
	}

	in := []content.Entry{{ID: "a"}, {ID: "aa", Kind: content.KindTiming}, {ID: "b"}}

	got := withRulebookTiming(in, c)
	if len(got) != 3 || got[1].ID != "timing-chart" {
		t.Errorf("got %+v", got)
	}
}
