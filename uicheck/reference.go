package main

// referencePage checks the quick reference: its sections, its icons and
// the link from the home page. It also checks the battleline scene and the
// fight example of the using-cards chapter.
func (c *checker) referencePage() {
	for _, mode := range []string{"dark", "light"} {
		c.scheme(mode)
		c.open("/reference")

		got := c.eval(`(() => {
			const a = document.querySelector('article.reference');
			if (!a) return 'no article';
			const sections = a.querySelectorAll('.reference-grid section').length;
			const imgs = [...a.querySelectorAll('img')];
			const broken = imgs.filter(i => i.complete && i.naturalWidth === 0).length;
			const houses = a.querySelectorAll('.house-list img').length;
			return [a.querySelectorAll('h1').length, sections, imgs.length > 20, broken, houses].join(' ');
		})()`)
		c.expect("reference renders ("+mode+")", got == "1 8 true 0 13", got)
		c.noSideScroll("reference " + mode)
		c.fullShot("reference-" + mode)
	}

	c.scheme("dark")
	c.open("/")
	got := c.eval(`String(!!document.querySelector('.find-local a[href="/reference"]'))`)
	c.expect("the home page links to the quick reference", got == "true", got)

	c.open("/learn/using-cards")
	got = c.eval(`(() => {
		const rows = document.querySelectorAll('.scene .zone-row.battleline').length;
		const example = document.querySelectorAll('article.chapter h3 + .card-row img').length;
		return rows + ' ' + (example >= 4);
	})()`)
	c.expect("the battleline scene and the fight example show", got == "2 true", got)

	c.open("/learn/the-goal")
	got = c.eval(`(() => {
		const d = document.querySelector('details.houses');
		if (!d) return 'none';
		d.open = true;
		return String(d.querySelectorAll('tbody tr img').length);
	})()`)
	c.expect("chapter 1 lists the 13 houses", got == "13", got)
	c.noSideScroll("chapter the-goal with the houses open")
}
