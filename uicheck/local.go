package main

import (
	"github.com/chromedp/cdproto/browser"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"
)

// localPage checks the group finder: the list by country, the "Use my
// location" button with a place set in the browser (Seattle), the form, and
// the card at the end of the guide.
func (c *checker) localPage() {
	c.must(chromedp.Run(c.ctx,
		browser.GrantPermissions([]browser.PermissionType{browser.PermissionTypeGeolocation}).
			WithOrigin(c.base),
		emulation.SetGeolocationOverride().
			WithLatitude(47.6062).WithLongitude(-122.3321).WithAccuracy(100),
	))

	for _, mode := range []string{"dark", "light"} {
		c.scheme(mode)
		c.open("/local")

		got := c.eval(`(() => {
			const h1 = document.querySelectorAll('h1').length;
			const countries = document.querySelectorAll('details.country').length;
			const groups = document.querySelectorAll('.countries li.group').length;
			const form = !!document.querySelector('#add h2');
			const btn = document.getElementById('locate');
			return [h1, countries > 0, groups > 0, form, btn && !btn.hidden].join(' ');
		})()`)
		c.expect("local renders ("+mode+")", got == "1 true true true true", got)
		c.noSideScroll("local " + mode)

		got = c.eval(`(() => {
			const s = document.querySelector('.group-form select');
			if (!s) return 'none'; // the form is off without a webhook, as in local work
			const cs = getComputedStyle(s);
			const start = parseFloat(cs.paddingInlineStart), end = parseFloat(cs.paddingInlineEnd);
			return [s.classList.contains('mk-select'), cs.appearance, end >= 32, end > start].join(' ');
		})()`)
		c.expect(
			"the kind select has the mk-select look ("+mode+")",
			got == "none" || got == "true none true true",
			got,
		)

		c.jsClick("#locate")
		c.waitFor(
			"the nearest groups show",
			`document.querySelectorAll('#near li.group .distance').length > 0`,
		)

		got = c.eval(`(() => {
			const first = document.querySelector('#near li.group');
			const open = document.querySelector('details.country[open]')?.id;
			return [document.querySelectorAll('#near li.group').length, first?.querySelector('.distance')?.textContent.trim() !== '', open].join(' ');
		})()`)
		c.expect("the location sorts the groups ("+mode+")", got == "5 true united-states", got)
		c.fullShot("local-" + mode)
	}

	c.scheme("dark")
	c.open("/learn/" + chapters[len(chapters)-1])
	got := c.eval(
		`(() => { const a = document.querySelector('.find-group'); return a ? [...a.querySelectorAll('a')].map(e => e.getAttribute('href')).join(' ') : 'none' })()`,
	)
	c.expect("the guide ends with the group finder", got == "/local /local#start", got)
}
