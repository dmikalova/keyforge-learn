// learn.keyforge.cards: the glossary search.
//
// The glossary page has every entry in the HTML. This script builds a word
// index from it and ranks the entries as the player types. The match is
// fuzzy: a word matches its prefixes, its other endings ("fights",
// "fighting") and, when the index has no such word, one or two typos.
(() => {
  "use strict";

  const $ = (id) => document.getElementById(id);

  // Text

  const fold = (s) =>
    s
      .toLowerCase()
      .replace(/æ/g, "a")
      .replace(/aember/g, "amber")
      .normalize("NFD")
      .replace(/\p{M}/gu, "");

  const words = (s) =>
    fold(s)
      .split(/[^a-z0-9]+/)
      .filter(Boolean);

  const STOP = new Set(
    (
      "a an and are as at be by can could do does did for from get gets got how i if in " +
      "is it its me my of on or should so that the their them then there they this to " +
      "what when where which who why will with would you your happen happens work works"
    ).split(" "),
  );

  // Fuzzy word match

  // lcp is the length of the common prefix of a and b.
  const lcp = (a, b) => {
    const n = Math.min(a.length, b.length);
    let i = 0;
    while (i < n && a[i] === b[i]) i++;
    return i;
  };

  // within reports whether the edit distance of a and b is at most k.
  const within = (a, b, k) => {
    if (Math.abs(a.length - b.length) > k) return false;
    let prev = Array.from({ length: b.length + 1 }, (_, j) => j);
    for (let i = 1; i <= a.length; i++) {
      const cur = [i];
      let best = i;
      for (let j = 1; j <= b.length; j++) {
        const v = Math.min(
          prev[j] + 1,
          cur[j - 1] + 1,
          prev[j - 1] + (a[i - 1] === b[j - 1] ? 0 : 1),
        );
        cur.push(v);
        if (v < best) best = v;
      }
      if (best > k) return false;
      prev = cur;
    }
    return prev[b.length] <= k;
  };

  // TYPO is the match of a word with one or two typos.
  const TYPO = 0.6;

  // match is how well query token t matches index word w, from 0 to 1.
  // last marks the token being typed, which matches any word it starts.
  const match = (t, w, last) => {
    if (t === w) return 1;
    if (last && t.length >= 2 && w.startsWith(t)) return 0.9;
    if (t.length < 3) return 0;
    const p = lcp(t, w);
    const short = Math.min(t.length, w.length);
    // A shorter index word must keep most of the query word: "fights" finds
    // "fight", but "ward" does not find "war".
    if (p === short && short >= 3 && (w.length >= t.length || short >= 4)) return 0.8;
    if (p >= 4 && p >= short - 2) return 0.75; // another ending
    // A typo never changes the first letter, so "ward" does not find "card".
    if (t.length >= 5 && t[0] === w[0] && within(t, w, t.length >= 7 ? 2 : 1)) return TYPO;
    return 0;
  };

  // Index

  // Field weights: a word in the title counts most, then the aliases, then
  // the body.
  const W_TITLE = 10;
  const W_ALIAS = 6;

  const buildIndex = (els) => {
    const entries = els.map((el) => {
      const title = el.dataset.title || "";
      const body = el.querySelector(".body")?.textContent || "";
      const counts = new Map();
      for (const w of words(body)) counts.set(w, (counts.get(w) || 0) + 1);
      return {
        el,
        id: el.id,
        kind: el.dataset.kind,
        title,
        titleFold: fold(title),
        titleWords: new Set(words(title)),
        aliasWords: new Set(words(el.dataset.alias || "")),
        counts,
      };
    });
    const vocab = new Set();
    for (const e of entries) {
      for (const w of e.titleWords) vocab.add(w);
      for (const w of e.aliasWords) vocab.add(w);
      for (const w of e.counts.keys()) vocab.add(w);
    }
    return { entries, vocab: [...vocab] };
  };

  // fieldScore is the weight of word w in entry e.
  const fieldScore = (e, w) => {
    if (e.titleWords.has(w)) return W_TITLE;
    if (e.aliasWords.has(w)) return W_ALIAS;
    const c = e.counts.get(w);
    return c ? 1 + Math.min(Math.log2(c), 3) : 0;
  };

  // search ranks the entries for query q. It returns [entry, score] pairs,
  // best first.
  const search = (index, q) => {
    const all = words(q);
    let tokens = all.filter((t) => !STOP.has(t));
    if (tokens.length === 0) tokens = all;
    if (tokens.length === 0) return [];
    const typing = !/\s$/.test(q);

    // Expand each token to the index words it matches.
    const expanded = tokens.map((t, i) => {
      const last = typing && i === tokens.length - 1;
      const out = [];
      for (const w of index.vocab) {
        const m = match(t, w, last);
        if (m > 0) out.push([w, m]);
      }
      // A word that the index has needs no typo matches.
      return out.some(([, m]) => m > TYPO) ? out.filter(([, m]) => m > TYPO) : out;
    });

    const phrase = fold(q).trim();
    const results = [];
    for (const [pos, e] of index.entries.entries()) {
      let total = 0;
      let hit = 0;
      for (const ws of expanded) {
        let best = 0;
        for (const [w, m] of ws) {
          const s = m * fieldScore(e, w);
          if (s > best) best = s;
        }
        if (best > 0) hit++;
        total += best;
      }
      if (hit === 0) continue;
      // Most of the words have to match.
      if (tokens.length > 1 && hit / tokens.length < 0.5) continue;
      const cover = hit / tokens.length;
      let score = total * cover * cover;
      if (phrase.length >= 2) {
        if (e.titleFold === phrase) score += 60;
        else if (e.titleFold.startsWith(phrase)) score += 30;
        else if (e.titleFold.includes(phrase)) score += 15;
      }
      if (e.kind === "Getting started") score *= 1.15;
      results.push([e, score, pos]);
    }
    // The timing chart entries come last, in the order of the chart: a
    // section out of its place reads wrong.
    const timing = (r) => (r[0].kind === "Timing Chart" ? 1 : 0);
    results.sort((a, b) => timing(a) - timing(b) || (timing(a) ? a[2] - b[2] : b[1] - a[1]));
    return results;
  };

  // Title highlight

  const esc = (s) =>
    s.replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" })[c]);

  // markTitle wraps the title words that match a token in <mark>.
  const markTitle = (title, tokens) =>
    title
      .split(/(\s+|[^\p{L}\p{N}]+)/u)
      .map((part) => {
        const w = fold(part);
        if (w && tokens.some((t, i) => match(t, w, i === tokens.length - 1) >= 0.75)) {
          return `<mark>${esc(part)}</mark>`;
        }
        return esc(part);
      })
      .join("");

  // Glossary page

  const glossary = () => {
    const input = $("q");
    const list = $("entries");
    if (!input || !list) return;

    const els = [...list.querySelectorAll(".entry")];
    const index = buildIndex(els);
    const count = $("count");
    const empty = $("empty");
    const chips = [...document.querySelectorAll(".kinds [data-kind]")];
    let kind = "";

    // setCounts puts the number of entries of each kind in its chip: all
    // the entries when browsing, the matches of a search.
    const setCounts = (list, all) => {
      const n = new Map();
      for (const e of list) n.set(e.kind, (n.get(e.kind) || 0) + 1);
      for (const c of chips) {
        const span = c.querySelector("span");
        if (span) span.textContent = String(c.dataset.kind ? n.get(c.dataset.kind) || 0 : all);
      }
    };

    const setTitle = (e, html) => {
      const span = e.el.querySelector(".title");
      if (span) span.innerHTML = html;
    };

    const render = () => {
      const q = input.value;
      const tokens = words(q).filter((t) => !STOP.has(t));
      const ranked = q.trim() ? search(index, q) : null;

      if (!ranked) {
        // The card rulings are many and narrow: browse shows them only
        // under their own chip. A search finds them.
        for (const e of index.entries) {
          const show = kind ? e.kind === kind : e.kind !== "MRB Card FAQ";
          e.el.hidden = !show;
          e.el.style.order = "";
          setTitle(e, esc(e.title));
        }
        const n = index.entries.filter((e) => !e.el.hidden).length;
        count.textContent = n === 1 ? "1 record" : `${n} records`;
        setCounts(index.entries, index.entries.filter((e) => e.kind !== "MRB Card FAQ").length);
        empty.hidden = true;
        return;
      }

      const shown = ranked.filter(([e]) => !kind || e.kind === kind);
      setCounts(
        ranked.map(([e]) => e),
        ranked.length,
      );
      const rank = new Map(shown.map(([e], i) => [e, i]));
      const top = shown.length ? shown[0][1] : 0;
      for (const e of index.entries) {
        const r = rank.get(e);
        e.el.hidden = r === undefined;
        e.el.style.order = r === undefined ? "" : String(r);
        setTitle(e, r === undefined ? esc(e.title) : markTitle(e.title, tokens));
        // Open the best match, and the close runners-up.
        e.el.open = r !== undefined && (r === 0 || (r < 3 && shown[r][1] >= top * 0.7));
      }
      count.textContent = shown.length === 1 ? "1 match" : `${shown.length} matches`;
      empty.hidden = shown.length > 0;
    };

    let timer = 0;
    const update = () => {
      clearTimeout(timer);
      timer = setTimeout(() => {
        render();
        const url = new URL(location.href);
        if (input.value.trim()) url.searchParams.set("q", input.value.trim());
        else url.searchParams.delete("q");
        url.hash = "";
        history.replaceState(null, "", url);
      }, 60);
    };

    input.addEventListener("input", update);
    input.addEventListener("keydown", (ev) => {
      if (ev.key === "Escape" && input.value) {
        // Keep the focus: ui.js leaves the field on an Esc that it gets.
        ev.preventDefault();
        input.value = "";
        update();
      } else if (ev.key === "Enter") {
        ev.preventDefault();
        const first = index.entries
          .filter((e) => !e.el.hidden)
          .sort((a, b) => Number(a.el.style.order) - Number(b.el.style.order))[0];
        if (first) {
          first.el.open = true;
          first.el.querySelector("summary")?.focus();
          first.el.scrollIntoView({ block: "start" });
        }
      }
    });

    const setKind = (k) => {
      kind = k;
      for (const c of chips) c.setAttribute("aria-pressed", String((c.dataset.kind || "") === k));
      render();
    };
    for (const chip of chips) {
      chip.addEventListener("click", () => setKind(chip.dataset.kind || ""));
    }

    // The kind chip of an entry shows only that kind, and keeps the entry in
    // view.
    list.addEventListener("click", (e) => {
      const chip = e.target.closest("[data-kind-filter]");
      if (!chip) return;
      e.preventDefault();
      const entry = chip.closest(".entry");
      setKind(kind === chip.dataset.kindFilter ? "" : chip.dataset.kindFilter);
      entry?.scrollIntoView({ block: "nearest" });
    });

    // A link to an entry opens it, even when the search hides it.
    const openHash = () => {
      const id = decodeURIComponent(location.hash.slice(1));
      // An entry keeps the IDs of its old rulebook entries in data-ids.
      const el =
        id &&
        (document.getElementById(id) ||
          document.querySelector(`.entry[data-ids~="${CSS.escape(id)}"]`));
      if (!el || !el.classList.contains("entry")) return;
      if (el.hidden) {
        input.value = "";
        setKind("");
        el.hidden = false;
      }
      el.open = true;
      el.scrollIntoView({ block: "start" });
    };
    addEventListener("hashchange", openHash);

    render();
    list.classList.remove("pending");
    if (location.hash) openHash();
    else if (input.value) input.setSelectionRange(input.value.length, input.value.length);

    $("ask")?.addEventListener("click", () =>
      ask(`I searched for "${input.value.trim()}" and found nothing. I wanted to know: `),
    );
  };

  // ask opens the feedback form of the page frame (mklv-ui ui.js) with the
  // search that found nothing.
  const ask = (text) => {
    if (!globalThis.mklvUI?.open("mk-feedback")) return;
    const area = $("feedback-text");
    if (area && !area.value) area.value = text;
    area?.focus();
  };

  const start = () => glossary();

  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", start);
  else start();

  // For the tests in uicheck and the console.
  window.learnSearch = { words, match, search, buildIndex };
})();

// Guide progress: a chapter is done when the reader sees its start, then its
// end (the next and previous buttons), and stays a short time. The done chapters stay in this
// browser only, in localStorage. The home page lights the gems of the done chapters.
(() => {
  "use strict";
  const KEY = "learn.done";

  const load = () => {
    try {
      const v = JSON.parse(localStorage.getItem(KEY) || "[]");
      return new Set(Array.isArray(v) ? v : []);
    } catch {
      return new Set();
    }
  };

  const save = (slug) => {
    const done = load();
    if (done.has(slug)) return;
    done.add(slug);
    try {
      localStorage.setItem(KEY, JSON.stringify([...done]));
    } catch {
      // No storage, for example a private window: do not keep progress.
    }
  };

  // A chapter is done only when the reader saw its start, then its end, and
  // stayed on the page for a short time. A link to a section near the end
  // (from the glossary, for example) or a quick visit does not count.
  const MIN_MS = 20000;

  const chapter = () => {
    const article = document.querySelector("article.chapter[data-chapter]");
    const end = article?.querySelector(".pager");
    const top = article?.firstElementChild;
    if (!end || !top || !("IntersectionObserver" in window)) return;
    const slug = article.dataset.chapter;
    const opened = Date.now();
    let sawTop = false;
    let timer = 0;
    const io = new IntersectionObserver((seen) => {
      for (const e of seen) {
        if (e.target === top && e.isIntersecting) sawTop = true;
        if (e.target !== end) continue;
        clearTimeout(timer);
        if (!e.isIntersecting || !sawTop) continue;
        timer = setTimeout(
          () => {
            save(slug);
            io.disconnect();
          },
          Math.max(0, MIN_MS - (Date.now() - opened)),
        );
      }
    });
    io.observe(top);
    io.observe(end);
  };

  const home = () => {
    const links = document.querySelectorAll(".chapters a[data-chapter]");
    if (!links.length) return;
    const done = load();
    for (const a of links) {
      if (!done.has(a.dataset.chapter)) continue;
      a.classList.add("done");
      a.querySelector(".num")?.setAttribute("title", "Done");
    }
  };

  const start = () => {
    chapter();
    home();
  };
  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", start);
  else start();
  // The back button can show the home page from the cache. Read the
  // progress again.
  addEventListener("pageshow", (ev) => {
    if (ev.persisted) home();
  });
})();

// Annotated cards: a legend line and its zone light up together.
(() => {
  "use strict";
  const link = (fig) => {
    const set = (part, on) => {
      for (const el of fig.querySelectorAll(`[data-z="${part}"]`)) el.classList.toggle("on", on);
    };
    for (const el of fig.querySelectorAll("[data-z]")) {
      const part = el.dataset.z;
      el.addEventListener("mouseenter", () => set(part, true));
      el.addEventListener("mouseleave", () => set(part, false));
      el.addEventListener("focus", () => set(part, true));
      el.addEventListener("blur", () => set(part, false));
    }
  };
  const start = () => document.querySelectorAll(".anatomy").forEach(link);
  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", start);
  else start();
})();

// The group finder (/local). "Use my location" asks the browser for the
// location and sorts the groups by distance here, on the device. The page
// sends the location nowhere and keeps it nowhere.
(() => {
  "use strict";
  const $ = (id) => document.getElementById(id);
  const btn = $("locate");
  const near = $("near");
  const status = $("locate-status");
  if (!btn || !near || !status || !("geolocation" in navigator)) return;
  btn.hidden = false;
  $("locate-note").hidden = false;

  const rad = (d) => (d * Math.PI) / 180;
  // km is the great-circle distance between two places.
  const km = (lat1, lng1, lat2, lng2) => {
    const h =
      Math.sin(rad(lat2 - lat1) / 2) ** 2 +
      Math.cos(rad(lat1)) * Math.cos(rad(lat2)) * Math.sin(rad(lng2 - lng1) / 2) ** 2;
    return 2 * 6371 * Math.asin(Math.sqrt(h));
  };
  const miles = /^en-(US|GB)$/i.test(navigator.language);
  const show = (d) => {
    const v = miles ? d * 0.621371 : d;
    // The places are city centers, so a short distance is not exact.
    if (v < 1) return `under 1 ${miles ? "mi" : "km"}`;
    const n = v < 10 ? v.toFixed(1) : Math.round(v).toLocaleString();
    return `${n} ${miles ? "mi" : "km"}`;
  };

  const found = (pos) => {
    const { latitude, longitude } = pos.coords;
    const ranked = [...document.querySelectorAll(".countries li.group")]
      .filter((li) => li.dataset.lat && li.dataset.lng)
      .map((li) => ({ li, d: km(latitude, longitude, +li.dataset.lat, +li.dataset.lng) }))
      .sort((a, b) => a.d - b.d)
      .slice(0, 5);
    near.replaceChildren(
      ...ranked.map(({ li, d }) => {
        const item = li.cloneNode(true);
        const tag = document.createElement("span");
        tag.className = "distance";
        tag.textContent = show(d);
        item.querySelector(".group-head")?.append(tag);
        return item;
      }),
    );
    near.hidden = ranked.length === 0;
    const country = ranked[0]?.li.closest("details.country");
    if (country) country.open = true;
    status.textContent =
      ranked.length && ranked[0].d < 150
        ? "The groups nearest to you. Groups for a whole state or country are in the list below."
        : "The nearest groups are far away. Look at the online groups and the other ways below, or start a group.";
    btn.disabled = false;
  };
  const failed = (err) => {
    status.textContent =
      err.code === 1
        ? "The browser did not share the location. Pick your country below."
        : "The location is not available. Pick your country below.";
    btn.disabled = false;
  };

  btn.addEventListener("click", () => {
    btn.disabled = true;
    status.textContent = "Finding your location…";
    navigator.geolocation.getCurrentPosition(found, failed, {
      enableHighAccuracy: false,
      maximumAge: 10 * 60 * 1000,
      timeout: 15000,
    });
  });
})();

// The add-your-group form (/local#add). It posts the fields as JSON to
// /api/groups, which sends them to the maintainers to read.
(() => {
  "use strict";
  const form = document.getElementById("group-form");
  const status = document.getElementById("group-status");
  if (!form || !status) return;
  const send = form.querySelector("button[type=submit]");
  const name = form.querySelector("input[name=name]");

  form.addEventListener("submit", async (ev) => {
    ev.preventDefault();
    if (!name.value.trim()) {
      status.textContent = "Write the name of the group or the store.";
      name.focus();
      return;
    }
    if (!form.checkValidity()) {
      status.textContent = "Check the links: each one starts with https://.";
      form.reportValidity();
      return;
    }
    const body = Object.fromEntries(new FormData(form));
    body.page = location.href;
    send.disabled = true;
    status.textContent = "Sending…";
    try {
      const res = await fetch("/api/groups", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(body),
      });
      if (res.ok) {
        form.reset();
        status.textContent = "Thank you. We read each group before it goes on the list.";
      } else {
        const j = await res.json().catch(() => ({}));
        status.textContent = j.error ? `Not sent: ${j.error}.` : "Not sent. Try again later.";
      }
    } catch {
      status.textContent = "Not sent. Check the connection and try again.";
    }
    send.disabled = false;
  });
})();

// The document page scrolls to the part of a share path and marks it. A link
// button copies the share link of its heading or timing point, and puts the
// share path in the address bar without a reload.
(() => {
  "use strict";

  const doc = document.querySelector("[data-doc-target]");
  if (!doc) return;

  const status = doc.querySelector("[data-doc-status]");

  const mark = (id) => {
    for (const el of doc.querySelectorAll(".is-target")) el.classList.remove("is-target");
    const el = id && document.getElementById(id);
    if (!el) return null;
    el.classList.add("is-target");
    return el;
  };

  // A heading link of the contents changes the hash, and a link button the
  // path, so the mark follows both and only one part is marked.
  const fromHash = () => mark(decodeURIComponent(location.hash.slice(1)));
  addEventListener("hashchange", fromHash);
  if (location.hash) fromHash();

  const target = doc.dataset.docTarget;
  const el = target && !location.hash ? mark(target) : null;
  if (el) {
    // Fonts and images move the text as they load, so scroll again after.
    el.scrollIntoView({ block: "start" });
    if (document.readyState !== "complete") {
      addEventListener("load", () => el.scrollIntoView({ block: "start" }), { once: true });
    }
  }

  doc.addEventListener("click", async (e) => {
    const a = e.target.closest("[data-doc-link]");
    if (!a) return;
    e.preventDefault();
    const url = new URL(a.getAttribute("href"), location.href);
    history.replaceState(null, "", url.pathname);
    mark(a.parentElement.id);
    let text = "Link copied";
    try {
      await navigator.clipboard.writeText(url.href);
    } catch {
      text = "The link is in the address bar";
    }
    if (status) status.textContent = text;
    a.dataset.copied = text;
    setTimeout(() => delete a.dataset.copied, 1500);
  });
})();

// The copy link button of a glossary entry copies the link of the entry,
// without the search words, and puts it in the address bar.
(() => {
  "use strict";

  document.addEventListener("click", async (e) => {
    const a = e.target.closest("[data-entry-link]");
    if (!a) return;
    e.preventDefault();
    const url = new URL(a.getAttribute("href"), location.href);
    url.search = "";
    history.replaceState(null, "", url.pathname + url.hash);
    let text = "Link copied.";
    try {
      await navigator.clipboard.writeText(url.href);
    } catch {
      text = "The link is in the address bar.";
    }
    globalThis.mklvUI?.toast(text);
  });
})();

// A source file thumbnail opens large in the source dialog. A PDF opens in
// a new tab. The glossary writes the thumbnails as Markdown, so the script
// knows them by the image address, not by an attribute. The capture runs
// before the mklv-ui click handler, which then opens the dialog.
(() => {
  "use strict";

  const base = "https://storage.googleapis.com/mklv-keyforge-cards-public/images/art/rulings/";

  // current is the thumbnail that the dialog shows.
  let current = null;

  const isImage = (a) => !a.pathname.endsWith(".pdf");

  const show = (a) => {
    const d = document.getElementById("source-view");
    if (!d) return false;
    const img = d.querySelector("img");
    const name = a.querySelector("img").alt;
    img.src = a.href;
    img.alt = name;
    d.querySelector("h2").textContent = name || "Source";
    d.querySelector(".mk-dialog-body a").href = a.href;
    current = a;
    return true;
  };

  // siblings are the image thumbnails of the same record, in page order.
  const siblings = (a) => {
    const box = a.closest("details, .ruling-sources, article") || document;
    return [...box.querySelectorAll(`a img[src^="${base}"]`)]
      .map((i) => i.closest("a"))
      .filter(isImage);
  };

  document.addEventListener(
    "click",
    (e) => {
      const a = e.target instanceof Element ? e.target.closest("a") : null;
      if (!a || !a.querySelector(`img[src^="${base}"]`)) return;
      if (!isImage(a)) {
        a.target = "_blank";
        a.rel = "noopener";
        return;
      }
      if (show(a)) a.dataset.mkOpen = "source-view";
    },
    true,
  );

  // ← and → step through the images of the record while the dialog is
  // open. mklv-ui leaves the keys alone while a dialog is open.
  document.addEventListener("keydown", (e) => {
    const d = document.getElementById("source-view");
    if (!d?.open || !current || (e.key !== "ArrowLeft" && e.key !== "ArrowRight")) return;
    const list = siblings(current);
    const i = list.indexOf(current);
    if (list.length < 2 || i < 0) return;
    e.preventDefault();
    show(list[(i + (e.key === "ArrowRight" ? 1 : list.length - 1)) % list.length]);
  });
})();
