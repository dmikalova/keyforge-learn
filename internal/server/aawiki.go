package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

// AAWiki saves pages on Archon Arcana.
type AAWiki interface {
	// Save reads the live page, checks that its LiveSum is expect, builds
	// the new text from it and saves that. A missing page reads as "". It
	// returns errAAChanged when the page changed after the reader saw it.
	Save(
		ctx context.Context,
		title, expect, summary string,
		build func(live string) (string, error),
	) error
}

// errAAChanged is a page that changed on Archon Arcana after the reader saw
// it, so a save would lose that change unseen.
var errAAChanged = errors.New("the page changed on Archon Arcana")

// errAANoEdit is a save that the wiki refused, such as for a missing right.
var errAANoEdit = errors.New("the wiki refused the edit")

// LiveSum is the check sum of the live text of a page, which the export
// page sends with a save. The wiki drops the line ends at the end.
func LiveSum(text string) string {
	sum := sha256.Sum256([]byte(strings.TrimRight(text, "\n")))

	return hex.EncodeToString(sum[:])
}

// MyWikis puts the MediaWiki version in the script path of Archon Arcana, so
// an upgrade moves the API: /w139 became /w143 with MediaWiki 1.43. The old
// path then answers a PHP error page. No address outside the bot challenge
// names the script path, so the writer looks for it from aaVersion up.
const (
	aaVersion = rulings.AAVersion
	aaProbes  = 20
)

// aaAPIAt is the API address of Archon Arcana for a MediaWiki version.
func aaAPIAt(version int) string {
	return fmt.Sprintf("https://www.archonarcana.com/w%d/api.php", version)
}

// errNotAPI is an answer that is not an API answer, such as the error page
// of an old script path.
var errNotAPI = errors.New("the answer is not from the wiki API")

// mediaWiki saves pages through the MediaWiki API with a bot password: a
// login name of the form User@BotName.
type mediaWiki struct {
	user     string
	password string
	// candidates are the API addresses to try when the API moved, newest
	// version last. None means a fixed API.
	candidates []string

	mu  sync.Mutex
	api string
}

// NewAAWiki returns the Archon Arcana writer for a bot password, or nil
// without one.
func NewAAWiki(user, password string) AAWiki {
	if user == "" || password == "" {
		return nil
	}

	w := &mediaWiki{api: aaAPIAt(aaVersion), user: user, password: password}
	for v := aaVersion + 1; v <= aaVersion+aaProbes; v++ {
		w.candidates = append(w.candidates, aaAPIAt(v))
	}

	return w
}

// wikiSession is one sign-in to the wiki.
type wikiSession struct {
	w   *mediaWiki
	c   *http.Client
	api string
}

// session starts a sign-in on the API that answers. When the known API
// answers no API answer, it tries the newer script paths and keeps the
// first that signs in.
func (w *mediaWiki) session(ctx context.Context) (wikiSession, error) {
	w.mu.Lock()
	api := w.api
	w.mu.Unlock()

	s, err := w.signIn(ctx, api)
	if !errors.Is(err, errNotAPI) {
		return s, err
	}

	for _, next := range w.candidates {
		if next == api {
			continue
		}

		s, nerr := w.signIn(ctx, next)
		if errors.Is(nerr, errNotAPI) {
			continue
		}

		if nerr == nil {
			w.mu.Lock()
			w.api = next
			w.mu.Unlock()
		}

		return s, nerr
	}

	return wikiSession{}, err
}

func (w *mediaWiki) signIn(ctx context.Context, api string) (wikiSession, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return wikiSession{}, fmt.Errorf("make the cookie jar: %w", err)
	}

	s := wikiSession{w: w, c: &http.Client{Jar: jar, Timeout: 30 * time.Second}, api: api}

	return s, s.login(ctx)
}

func (w *mediaWiki) Save(
	ctx context.Context,
	title, expect, summary string,
	build func(live string) (string, error),
) error {
	s, err := w.session(ctx)
	if err != nil {
		return err
	}

	live, base, err := s.read(ctx, title)
	if err != nil {
		return err
	}

	if LiveSum(live) != expect {
		return errAAChanged
	}

	text, err := build(live)
	if err != nil {
		return err
	}

	return s.edit(ctx, title, text, summary, base)
}

// call sends one API request and decodes its JSON answer. A form makes it
// a POST.
func (s wikiSession) call(ctx context.Context, q, form url.Values, out any) error {
	q.Set("format", "json")
	q.Set("formatversion", "2")

	method, body := http.MethodGet, io.Reader(nil)
	if form != nil {
		method, body = http.MethodPost, strings.NewReader(form.Encode())
	}

	req, err := http.NewRequestWithContext(ctx, method, s.api+"?"+q.Encode(), body)
	if err != nil {
		return fmt.Errorf("make the request: %w", err)
	}

	req.Header.Set("User-Agent", "keyforge-learn (+https://learn.keyforge.cards)")

	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}

	resp, err := s.c.Do(req)
	if err != nil {
		return fmt.Errorf("call the wiki: %w", err)
	}

	defer func() { _ = resp.Body.Close() }()

	// An old script path answers a PHP error page, with status 200 or 500,
	// and a missing one answers 404.
	ct := resp.Header.Get("Content-Type")
	if !strings.Contains(ct, "json") {
		return fmt.Errorf("%w: %s: status %d, %q", errNotAPI, s.api, resp.StatusCode, ct)
	}

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("call the wiki: status %d", resp.StatusCode)
	}

	if err := json.NewDecoder(io.LimitReader(resp.Body, aaMaxBody)).Decode(out); err != nil {
		return fmt.Errorf("read the wiki answer: %w", err)
	}

	return nil
}

// apiError is the error part of an API answer.
type apiError struct {
	Error *struct {
		Code string `json:"code"`
		Info string `json:"info"`
	} `json:"error"`
}

func (e apiError) err() error {
	if e.Error == nil {
		return nil
	}

	return fmt.Errorf("%w: %s: %s", errAANoEdit, e.Error.Code, e.Error.Info)
}

// token gets a token of a type: login or csrf.
func (s wikiSession) token(ctx context.Context, kind string) (string, error) {
	var out struct {
		apiError
		Query struct {
			Tokens map[string]string `json:"tokens"`
		} `json:"query"`
	}

	q := url.Values{"action": {"query"}, "meta": {"tokens"}, "type": {kind}}
	if err := s.call(ctx, q, nil, &out); err != nil {
		return "", err
	}

	if err := out.err(); err != nil {
		return "", err
	}

	t := out.Query.Tokens[kind+"token"]
	if t == "" {
		return "", fmt.Errorf("the wiki gave no %s token", kind)
	}

	return t, nil
}

func (s wikiSession) login(ctx context.Context) error {
	t, err := s.token(ctx, "login")
	if err != nil {
		return err
	}

	var out struct {
		apiError
		Login struct {
			Result string `json:"result"`
			Reason string `json:"reason"`
		} `json:"login"`
	}

	form := url.Values{"lgname": {s.w.user}, "lgpassword": {s.w.password}, "lgtoken": {t}}
	if err := s.call(ctx, url.Values{"action": {"login"}}, form, &out); err != nil {
		return err
	}

	if err := out.err(); err != nil {
		return err
	}

	if out.Login.Result != "Success" {
		return fmt.Errorf("%w: sign-in %s: %s", errAANoEdit, out.Login.Result, out.Login.Reason)
	}

	return nil
}

// read returns the text of a page and the time of its last revision, or ""
// and "" for a missing page.
func (s wikiSession) read(ctx context.Context, title string) (string, string, error) {
	var out struct {
		apiError
		Query struct {
			Pages []struct {
				Missing   bool `json:"missing"`
				Revisions []struct {
					Timestamp string `json:"timestamp"`
					Slots     struct {
						Main struct {
							Content string `json:"content"`
						} `json:"main"`
					} `json:"slots"`
				} `json:"revisions"`
			} `json:"pages"`
		} `json:"query"`
	}

	q := url.Values{
		"action": {"query"}, "prop": {"revisions"}, "titles": {title},
		"rvprop": {"content|timestamp"}, "rvslots": {"main"},
	}
	if err := s.call(ctx, q, nil, &out); err != nil {
		return "", "", err
	}

	if err := out.err(); err != nil {
		return "", "", err
	}

	if len(out.Query.Pages) != 1 {
		return "", "", fmt.Errorf("the wiki gave %d pages for %q", len(out.Query.Pages), title)
	}

	p := out.Query.Pages[0]
	if p.Missing || len(p.Revisions) == 0 {
		return "", "", nil
	}

	r := p.Revisions[0]

	return r.Slots.Main.Content, r.Timestamp, nil
}

// edit saves the text. base is the time of the revision that the text was
// built from, so an edit in between is a conflict, not a silent overwrite.
func (s wikiSession) edit(ctx context.Context, title, text, summary, base string) error {
	t, err := s.token(ctx, "csrf")
	if err != nil {
		return err
	}

	form := url.Values{
		"title": {title}, "text": {text}, "summary": {summary}, "token": {t},
		"assert": {"user"},
	}

	if base == "" {
		form.Set("createonly", "1")
	} else {
		form.Set("basetimestamp", base)
		form.Set("nocreate", "1")
	}

	var out struct {
		apiError
		Edit struct {
			Result string `json:"result"`
		} `json:"edit"`
	}

	if err := s.call(ctx, url.Values{"action": {"edit"}}, form, &out); err != nil {
		return err
	}

	if out.Error != nil && out.Error.Code == "editconflict" {
		return errAAChanged
	}

	if err := out.err(); err != nil {
		return err
	}

	if out.Edit.Result != "Success" {
		return fmt.Errorf("%w: the edit result is %q", errAANoEdit, out.Edit.Result)
	}

	return nil
}
