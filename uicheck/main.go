// Command uicheck drives learn.keyforge.cards in headless Chrome and checks
// the parts that the Go tests do not reach: the page frame, the layout at a
// desk width and a phone width, the glossary search, the guide progress and
// the tap targets. Run it with `mage ui:check`, which starts a local server.
//
// It is its own module, so the site's module does not depend on chromedp.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
)

func main() {
	base := flag.String("base", "http://localhost:8080", "the URL of the site")
	out := flag.String("out", "tmp/ui", "the directory for the screenshots")
	flag.Parse()

	if err := os.MkdirAll(*out, 0o750); err != nil {
		fmt.Println("ERROR", err)
		os.Exit(1)
	}

	failed := false
	for _, w := range []width{{"wide", 1280, 900, false}, {"narrow", 390, 844, true}} {
		if !run(*base, *out, w) {
			failed = true
		}
	}

	if failed {
		fmt.Println("FAILED")
		os.Exit(1)
	}

	fmt.Println("ALL UI CHECKS PASS")
}

// width is one screen size.
type width struct {
	name   string
	w, h   int64
	mobile bool
}

// checker runs the checks at one width.
type checker struct {
	ctx    context.Context
	base   string
	out    string
	w      width
	failed bool
}

// chapters are the slugs of the guide, in order.
var chapters = []string{
	"the-goal", "setup", "your-turn", "cards", "using-cards", "aember", "first-game",
}

func run(base, out string, w width) bool {
	actx, cancel := chromedp.NewExecAllocator(
		context.Background(),
		chromedp.DefaultExecAllocatorOptions[:]...)
	defer cancel()

	ctx, cancel := chromedp.NewContext(actx)
	defer cancel()

	ctx, cancel = context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()

	c := &checker{ctx: ctx, base: base, out: out, w: w}

	chromedp.ListenTarget(ctx, func(ev any) {
		switch e := ev.(type) {
		case *runtime.EventConsoleAPICalled:
			if e.Type == "error" {
				for _, a := range e.Args {
					c.fail("console error", string(a.Value)+" "+a.Description)
				}
			}
		case *page.EventJavascriptDialogOpening:
			c.fail("browser dialog", e.Message)
			go func() {
				_ = chromedp.Run(ctx, page.HandleJavaScriptDialog(false))
			}()
		case *runtime.EventExceptionThrown:
			c.fail(
				"exception",
				e.ExceptionDetails.Text+" "+e.ExceptionDetails.Exception.Description,
			)
		}
	})

	var guard *liveGuard
	if localSite(base) {
		guard = newLiveGuard([]string{base}, accountStubs)
		c.must(guard.start(ctx))
	}

	c.must(chromedp.Run(ctx, emulation.SetDeviceMetricsOverride(w.w, w.h, 2, w.mobile)))
	c.scheme("dark")

	c.pagesRender()
	c.localPage()
	c.referencePage()
	c.header()
	c.slashKey()
	c.headerSearch()
	c.glossarySearch()
	c.emptySearch()
	c.entryLinks()
	c.kindChips()
	c.progress()
	c.confirmAsk()
	c.themeDialog()
	c.aboutDialog()
	c.noHelp()
	c.noScriptMode()
	c.notFound()
	c.modes()

	if !w.mobile {
		c.headerOneLine()
	}

	if w.mobile {
		c.scrolledHeader()
	}

	c.noLiveRequests(guard)

	return !c.failed
}

func (c *checker) fail(label, got string) {
	c.failed = true
	fmt.Printf("FAIL %s %s: %s\n", c.w.name, label, got)
}

func (c *checker) expect(label string, ok bool, got string) {
	if !ok {
		c.fail(label, got)

		return
	}

	fmt.Printf("PASS %s %s: %s\n", c.w.name, label, got)
}

func (c *checker) must(err error) {
	if err != nil {
		fmt.Printf("ERROR %s: %v\n", c.w.name, err)
		os.Exit(1)
	}
}

func (c *checker) wait(d time.Duration) { c.must(chromedp.Run(c.ctx, chromedp.Sleep(d))) }

func (c *checker) eval(js string) string {
	var s string
	c.must(chromedp.Run(c.ctx, chromedp.Evaluate(js, &s)))

	return s
}

// open loads a page and waits for the body. It does not wait for the load
// event: the images and the fonts come from the public bucket, and a slow
// bucket would hold every step.
func (c *checker) open(path string) {
	c.must(chromedp.Run(
		c.ctx,
		chromedp.ActionFunc(func(ctx context.Context) error {
			_, _, errText, _, err := page.Navigate(c.base + path).Do(ctx)
			if err == nil && errText != "" {
				err = fmt.Errorf("navigate %s: %s", path, errText)
			}

			return err
		}),
		chromedp.WaitReady("body"),
	))
	c.wait(700 * time.Millisecond)
}

func (c *checker) shot(name string) {
	var b []byte
	c.must(
		chromedp.Run(c.ctx, chromedp.Sleep(400*time.Millisecond), chromedp.CaptureScreenshot(&b)),
	)
	c.must(os.WriteFile(filepath.Join(c.out, c.w.name+"-"+name+".png"), b, 0o600))
}

// fullShot takes a screenshot of the whole page, not only the screen.
func (c *checker) fullShot(name string) {
	var b []byte
	c.must(
		chromedp.Run(c.ctx, chromedp.Sleep(600*time.Millisecond), chromedp.FullScreenshot(&b, 80)),
	)
	c.must(os.WriteFile(filepath.Join(c.out, c.w.name+"-"+name+".jpg"), b, 0o600))
}

func (c *checker) click(sel string) {
	c.must(chromedp.Run(c.ctx, chromedp.Click(sel, chromedp.ByQuery)))
	c.wait(700 * time.Millisecond)
}

// jsClick clicks the first element that matches the selector with a script,
// so a missing element fails the check at once instead of waiting.
func (c *checker) jsClick(sel string) {
	ok := c.eval(
		`(() => { const e = document.querySelector('` + sel + `'); if (!e) return 'missing'; e.click(); return 'ok' })()`,
	)
	if ok != "ok" {
		c.fail("click "+sel, ok)

		return
	}

	c.wait(700 * time.Millisecond)
}

// waitFor runs a script every 100 ms until it returns true, for up to 5
// seconds. It fails the check named label if the script never returns true.
func (c *checker) waitFor(label, js string) {
	for range 50 {
		var ok bool
		c.must(chromedp.Run(c.ctx, chromedp.Evaluate(js, &ok)))
		if ok {
			return
		}

		c.wait(100 * time.Millisecond)
	}

	c.fail(label, "timed out: "+js)
}

// key sends a key press to the page body.
func (c *checker) key(k string) {
	c.eval(
		`(() => { document.body.dispatchEvent(new KeyboardEvent('keydown', {key: '` + k + `', bubbles: true, cancelable: true})); return '' })()`,
	)
	c.wait(300 * time.Millisecond)
}

// typeSearch types words into the focused search field, as a reader does.
func (c *checker) typeSearch(q string) {
	c.eval(fmt.Sprintf(
		`(() => { const i = document.getElementById('q'); i.value = %q; i.dispatchEvent(new Event('input', {bubbles: true})); return '' })()`,
		q,
	))
	c.wait(500 * time.Millisecond)
}

// noSideScroll checks that the page is not wider than the screen.
func (c *checker) noSideScroll(label string) {
	got := c.eval(
		`document.documentElement.scrollWidth + ' ' + document.documentElement.clientWidth`,
	)
	parts := strings.Fields(got)
	c.expect(label+" has no side scroll", len(parts) == 2 && parts[0] == parts[1], got)
}

// pagesRender checks that each page shows its real content: the chapter
// list, the text of each chapter with its images, and the glossary
// entries. It takes a screenshot of the whole page.
func (c *checker) pagesRender() {
	c.open("/")
	got := c.eval(
		`[...document.querySelectorAll('.chapters a[data-chapter] strong')].map(e => e.textContent.trim()).filter(Boolean).length + ' ' + (document.querySelector('.hero .logo-title img')?.naturalWidth > 0)`,
	)
	c.expect("home shows 7 chapters and the logo", got == "7 true", got)
	c.noSideScroll("home")
	c.fullShot("home")

	for i, slug := range chapters {
		c.open("/learn/" + slug)
		got := c.eval(
			`(() => { const a = document.querySelector('article.chapter'); if (!a) return 'no article'; const h = a.querySelector('h1')?.textContent.trim(); const words = a.innerText.split(/\s+/).length; const imgs = [...a.querySelectorAll('img')]; const broken = imgs.filter(i => i.complete && i.naturalWidth === 0).length; return (h ? 'title' : 'no title') + ' ' + (words > 150 ? 'text' : 'short ' + words) + ' ' + (broken === 0 ? 'images' : broken + ' broken') })()`,
		)
		c.expect("chapter "+slug+" renders", got == "title text images", got)
		c.noSideScroll("chapter " + slug)
		c.fullShot(fmt.Sprintf("chapter-%d-%s", i+1, slug))
	}

	c.open("/glossary")
	n := c.eval(`String(document.querySelectorAll('#entries .entry:not([hidden])').length)`)
	c.expect("glossary shows its entries", atoi(n) > 100, n)
	c.noSideScroll("glossary")
	c.shot("glossary")
}

// slashKey checks that / goes to the rules search on each page type.
func (c *checker) slashKey() {
	for _, p := range []string{"/", "/learn/setup", "/glossary"} {
		c.open(p)
		c.eval(`(() => { document.activeElement?.blur(); return '' })()`)
		c.key("/")
		got := c.eval(
			`document.activeElement?.hasAttribute('data-mk-search') ? 'search' : document.activeElement?.tagName`,
		)
		c.expect("/ goes to the search on "+p, got == "search", got)
	}
}

// headerSearch checks that the header search of a chapter sends the words
// to the glossary.
func (c *checker) headerSearch() {
	c.open("/learn/setup")
	c.eval(
		`(() => { const i = document.querySelector('[data-mk-search]'); i.value = 'elusive'; i.form.requestSubmit(); return '' })()`,
	)
	c.waitFor("the search loads the glossary", `location.pathname === '/glossary'`)
	c.wait(700 * time.Millisecond)
	got := c.eval(
		`location.search + ' ' + document.getElementById('q').value + ' ' + ([...document.querySelectorAll('#entries .entry:not([hidden])')].sort((a, b) => a.style.order - b.style.order)[0]?.dataset.title || '')`,
	)
	c.expect("the header search finds Elusive", got == "?q=elusive elusive Elusive", got)
}

// glossarySearch checks the live search: the best entry first and open,
// the query in the URL, and Esc to clear it.
func (c *checker) glossarySearch() {
	c.open("/glossary")
	c.typeSearch("taunt")
	got := c.eval(
		`(() => { const shown = [...document.querySelectorAll('#entries .entry:not([hidden])')].sort((a, b) => a.style.order - b.style.order); return (shown[0]?.dataset.title || 'none') + ' ' + shown[0]?.open + ' ' + location.search })()`,
	)
	c.expect("a search puts the best entry first, open, and in the URL",
		got == "Taunt true ?q=taunt", got)
	c.shot("glossary-taunt")

	c.typeSearch("destoryed")
	got = c.eval(
		`(() => { const top = [...document.querySelectorAll('#entries .entry:not([hidden])')].sort((a, b) => a.style.order - b.style.order).slice(0, 3).map(e => e.dataset.title); return top.some(t => /destroy/i.test(t)) ? 'found' : 'missing: ' + top.join(', ') })()`,
	)
	c.expect("a typo still finds the entry", strings.HasPrefix(got, "found"), got)

	c.typeSearch("ward")
	got = c.eval(
		`[...document.querySelectorAll('#entries .entry:not([hidden])')].map(e => e.dataset.title).filter(t => /^(Horseman of War|Into the Warp)$/.test(t)).join(', ') || 'none'`,
	)
	c.expect("a known word finds no near words", got == "none", got)

	c.eval(
		`(() => { const i = document.getElementById('q'); i.focus(); i.dispatchEvent(new KeyboardEvent('keydown', {key: 'Escape', bubbles: true, cancelable: true})); return '' })()`,
	)
	c.wait(400 * time.Millisecond)
	got = c.eval(
		`document.getElementById('q').value + '|' + (document.activeElement?.id || '') + '|' + location.search`,
	)
	c.expect("Esc clears the search and keeps the focus", got == "|q|", got)
}

// emptySearch checks the message of a search that finds nothing.
func (c *checker) emptySearch() {
	c.open("/glossary?q=zzqqxxwv")
	got := c.eval(
		`(() => { const e = document.getElementById('empty'); return (e.hidden ? 'hidden' : 'shown') + ' ' + document.querySelectorAll('#entries .entry:not([hidden])').length })()`,
	)
	c.expect("a search with no match shows the empty message", got == "shown 0", got)

	// The ask button opens the feedback form with the search. It is there
	// only when the site has the feedback form.
	if c.eval(`String(document.getElementById('ask') !== null)`) == "true" {
		c.jsClick("#ask")
		got = c.eval(
			`document.getElementById('mk-feedback').open + ' ' + document.getElementById('feedback-text').value.includes('zzqqxxwv')`,
		)
		c.expect("ask opens the feedback form with the search", got == "true true", got)
		c.eval(`(() => { document.getElementById('mk-feedback').close(); return '' })()`)
	}

	c.shot("glossary-empty")
}

// entryLinks checks that the links in the glossary entries are tap targets
// of 24px or more, as WCAG 2.5.8 asks.
func (c *checker) entryLinks() {
	c.open("/glossary")
	got := c.eval(
		`(() => { for (const d of document.querySelectorAll('#entries .entry')) d.open = true; const small = [...document.querySelectorAll('#entries .entry .body a')].map(a => [a, Math.min(...[...a.getClientRects()].map(r => r.height))]).filter(([a, h]) => h > 0 && h < 24); return small.length ? small.length + ' small, such as ' + small[0][0].textContent.trim() + ' ' + small[0][1].toFixed(1) + 'px' : 'all 24px or more' })()`,
	)
	c.expect("glossary links are 24px tall or more", got == "all 24px or more", got)
}

// kindChips checks that a kind chip above the list and the kind chip of an
// entry both show only the entries of that kind.
func (c *checker) kindChips() {
	c.open("/glossary")
	only := `(() => { const k = document.querySelector('.kinds [data-kind]:not([data-kind=""])').dataset.kind; ` +
		`%s; const shown = [...document.querySelectorAll('#entries .entry')].filter(e => !e.hidden); ` +
		`return shown.length > 0 && shown.every(e => e.dataset.kind === k) ? 'only ' + k : shown.length + ' shown, kinds ' + [...new Set(shown.map(e => e.dataset.kind))].join(', ') })()`
	got := c.eval(
		fmt.Sprintf(only, `document.querySelector('.kinds [data-kind="' + k + '"]').click()`),
	)
	c.expect("a kind chip shows only its kind", strings.HasPrefix(got, "only "), got)
	c.open("/glossary")
	got = c.eval(
		fmt.Sprintf(
			only,
			`document.querySelector('#entries [data-kind-filter="' + k + '"]').click()`,
		),
	)
	c.expect("the kind chip of an entry shows only its kind", strings.HasPrefix(got, "only "), got)
}

// progress checks the chapter gems: a chapter is done when the reader sees
// its start and its end and stays a short time, and the home page lights its
// gem.
func (c *checker) progress() {
	c.open("/")
	c.eval(`(() => { localStorage.removeItem('learn.done'); return '' })()`)
	c.open("/")
	got := c.eval(`String(document.querySelectorAll('.chapters a.done').length)`)
	c.expect("no gem is lit at the start", got == "0", got)

	got = c.eval(
		`(() => { const a = document.querySelector('.find-local a'); const r = a?.getBoundingClientRect(); return a ? a.getAttribute('href') + ' ' + (r.height >= 24) : 'none' })()`,
	)
	c.expect("the home page links to the group finder", got == "/local true", got)

	// Chapters 1 to 6 each have their own gem, grey until read.
	got = c.eval(`[...document.querySelectorAll('.chapters .num')].map(n => {
		const s = getComputedStyle(n, '::before');
		const m = s.backgroundImage.match(/token\/([a-z0-9-]+)(?:\.[0-9a-f]{10})?\.webp/);
		return (m ? m[1] : 'none') + (s.filter.includes('grayscale') ? ':grey' : ':lit');
	}).join(' ')`)
	c.expect("chapters 1 to 6 have gems 1 to 6, all grey",
		got == "aember-gem-1:grey aember-gem-2:grey aember-gem-3:grey aember-gem-4:grey "+
			"aember-gem-5:grey aember-gem-6:grey key-yellow-unforged:grey", got)

	// A quick visit to the end does not count: the reader must stay about
	// 20 seconds on the chapter.
	c.open("/learn/setup")
	c.eval(`(() => { document.querySelector('.pager').scrollIntoView(); return '' })()`)
	c.wait(2 * time.Second)
	got = c.eval(`String((localStorage.getItem('learn.done') || '').includes('setup'))`)
	c.expect("a quick visit to the end does not mark the chapter done", got == "false", got)
	c.wait(18 * time.Second)
	c.waitFor("the end of a chapter marks it done after a short stay",
		`(localStorage.getItem('learn.done') || '').includes('setup')`)

	c.open("/")
	got = c.eval(
		`[...document.querySelectorAll('.chapters a.done')].map(a => a.dataset.chapter).join(',') + ' ' + document.querySelector('.chapters a.done .num')?.title`,
	)
	c.expect("home lights the gem of the done chapter", got == "setup Done", got)

	got = c.eval(`(() => {
		const s = getComputedStyle(document.querySelector('.chapters a.done .num'), '::before');
		return s.backgroundImage.includes('aember-gem-2') + ' ' + s.filter;
	})()`)
	c.expect("the lit gem of chapter 2 is gem 2 in color", got == "true none", got)
	c.shot("home-progress")
	c.eval(`(() => { localStorage.removeItem('learn.done'); return '' })()`)
}

func atoi(s string) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return n
		}

		n = n*10 + int(r-'0')
	}

	return n
}

// noLiveRequests fails the run for each live request that the guard
// blocked, and for each request to /api/me (noMeRequests).
func (c *checker) noLiveRequests(g *liveGuard) {
	if g == nil {
		return
	}

	if hits := g.blocked(); len(hits) > 0 {
		c.fail("no request to a live "+liveDomain+" host", strings.Join(hits, " "))
	}

	c.noMeRequests(g)
}

// noMeRequests checks that a signed-out page sends no request to /api/me
// of login: only a page with the sign-in hint cookie asks it.
func (c *checker) noMeRequests(g *liveGuard) {
	if g == nil {
		return
	}

	asks := g.meAsks()
	c.expect("no request to /api/me while signed out", len(asks) == 0, strings.Join(asks, " "))
}

// confirmAsk checks that a form with data-mk-confirm asks in the page, not in a
// browser dialog. The review page is behind a login, so the check adds a form
// to the home page.
func (c *checker) confirmAsk() {
	c.open("/")
	c.eval(`(() => {
		const f = document.createElement('form');
		f.id = 'confirm-probe';
		f.method = 'post';
		f.action = '/confirm-probe';
		f.dataset.mkConfirm = 'Delete this ruling? It cannot come back.';
		f.innerHTML = '<button type="submit" class="mk-button">Delete my proposal</button>';
		document.querySelector('main').append(f);
		f.addEventListener('submit', (e) => { e.preventDefault(); f.dataset.sent = '1' });
		f.requestSubmit();
		return '';
	})()`)

	got := c.eval(`(() => {
		const f = document.getElementById('confirm-probe');
		const ask = f.querySelector('.mk-confirm');
		return [
			!!ask,
			ask?.getAttribute('role'),
			ask?.textContent.includes(f.dataset.mkConfirm),
			f.querySelector('[type=submit]').hidden,
			document.activeElement === ask?.querySelector('button.mk-primary'),
			f.dataset.sent ?? 'none',
		].join(' ')
	})()`)
	c.expect(
		"the first submit asks in the page and focuses the confirm button",
		got == "true group true true true none",
		got,
	)
	c.shot("confirm-ask")

	c.jsClick(`#confirm-probe .mk-confirm button:not(.mk-primary)`)
	got = c.eval(`(() => {
		const f = document.getElementById('confirm-probe');
		return [!!f.querySelector('.mk-confirm'), f.querySelector('[type=submit]').hidden, f.dataset.sent ?? 'none'].join(' ')
	})()`)
	c.expect("Cancel closes the question and sends nothing", got == "false false none", got)

	c.eval(`document.getElementById('confirm-probe').requestSubmit() || ''`)
	c.jsClick(`#confirm-probe .mk-confirm button.mk-primary`)
	got = c.eval(
		`(() => { const f = document.getElementById('confirm-probe'); return [!!f.querySelector('.mk-confirm'), f.dataset.sent ?? 'none'].join(' ') })()`,
	)
	c.expect("Confirm sends the form", got == "false 1", got)
	c.eval(`document.getElementById('confirm-probe').remove() || ''`)
}
