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
    const chips = [...document.querySelectorAll(".kinds .chip")];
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

// A button with data-reveal="<id>" shows or hides the element with that id,
// such as the edit form of a ruling. The opener hides while the form shows,
// except in a [data-reveal-group] toolbar: there it stays, and opening one
// form closes the others of the group.
(() => {
  "use strict";

  const set = (id, open) => {
    const target = document.getElementById(id);
    if (!target) return null;
    target.hidden = !open;
    for (const x of document.querySelectorAll(`[data-reveal="${id}"]`)) {
      if (!x.hasAttribute("aria-expanded")) continue;
      x.setAttribute("aria-expanded", String(open));
      x.hidden = open && !x.closest("[data-reveal-group]");
    }
    return target;
  };

  for (const b of document.querySelectorAll("[data-reveal]")) {
    b.addEventListener("click", () => {
      const target = document.getElementById(b.dataset.reveal);
      if (!target) return;
      const open = target.hidden;
      const group = b.closest("[data-reveal-group]");
      if (open && group) {
        for (const o of group.querySelectorAll("[data-reveal][aria-expanded=true]")) {
          if (o.dataset.reveal !== b.dataset.reveal) set(o.dataset.reveal, false);
        }
      }
      set(b.dataset.reveal, open);
      if (open) target.querySelector("textarea, input:not([type=hidden])")?.focus();
    });
  }
})();

// A field with data-find="<url>" searches the rulings as the reviewer
// types, and a pick of a match puts its ID into the field.
(() => {
  "use strict";

  for (const input of document.querySelectorAll("input[data-find]")) {
    const list = document.getElementById(input.getAttribute("aria-controls"));
    if (!list) continue;
    let timer = 0;
    let seq = 0;

    const show = (matches) => {
      list.replaceChildren();
      for (const m of matches) {
        const b = document.createElement("button");
        b.type = "button";
        b.className = "find-match";
        const head = document.createElement("span");
        head.className = "small muted";
        head.textContent = [m.label, m.status, m.key, m.cards].filter(Boolean).join(" · ");
        const text = document.createElement("span");
        text.textContent = m.text;
        b.append(head, text);
        b.addEventListener("click", () => {
          input.value = m.id;
          list.hidden = true;
          list.replaceChildren();
          const picked = document.createElement("li");
          picked.className = "small";
          picked.textContent = "Picked: " + m.text;
          list.append(picked);
          list.hidden = false;
        });
        const li = document.createElement("li");
        li.append(b);
        list.append(li);
      }
      if (matches.length === 0 && input.value.trim() !== "") {
        const li = document.createElement("li");
        li.className = "small muted";
        li.textContent =
          "No ruling matches. A pasted link, ID or key such as aa-commentary:85 still works.";
        list.append(li);
      }
      list.hidden = list.childElementCount === 0;
    };

    input.addEventListener("input", () => {
      clearTimeout(timer);
      const q = input.value.trim();
      if (q.length < 2) {
        show([]);
        return;
      }
      timer = setTimeout(async () => {
        const mine = ++seq;
        const url = new URL(input.dataset.find, location.href);
        url.searchParams.set("q", q);
        url.searchParams.set("not", input.dataset.findNot || "");
        try {
          const res = await fetch(url, { credentials: "same-origin" });
          if (!res.ok || mine !== seq) return;
          show(await res.json());
        } catch {
          // A failed search leaves the field as typed: the server reads it.
        }
      }, 200);
    });
  }
})();

// The rulings filters apply on a change of a choice. The text fields apply
// on Enter or the Search button.
(() => {
  "use strict";

  for (const form of document.querySelectorAll("form[data-auto-filter]")) {
    for (const el of form.querySelectorAll(
      "select, input[type=checkbox], input[data-card-chips]",
    )) {
      el.addEventListener("change", () => form.requestSubmit());
    }
  }
})();

// A button with data-copy="<id>" copies the value of that field, such as
// the export wikitext, even while the field is in a closed fold.
(() => {
  "use strict";

  for (const b of document.querySelectorAll("[data-copy]")) {
    b.addEventListener("click", async () => {
      const field = document.getElementById(b.dataset.copy);
      const status = b.parentElement.querySelector("[data-copy-status]");
      if (!field) return;
      try {
        await navigator.clipboard.writeText(field.value);
        if (status) status.textContent = "Copied.";
      } catch {
        if (status)
          status.textContent = "The copy failed. Open the full wikitext and copy it by hand.";
      }
    });
  }
})();

// The review forms keep their text in local storage as the reviewer types,
// and a reload or a sign-in brings it back. The access token lasts 15
// minutes, so a post renews it first: a long edit then posts signed in.
(() => {
  "use strict";

  const forms = [...document.querySelectorAll("main form[method=post]")];
  if (forms.length === 0) return;

  const account = document.querySelector("[data-mk-account]")?.dataset ?? {};
  const PREFIX = "learn-draft:";
  const SENT = "learn-sent";
  const MAX_AGE = 30 * 24 * 3600 * 1000;

  const keyOf = (form) => PREFIX + location.pathname + "|" + (form.getAttribute("action") || "");
  const fields = (form) =>
    [...form.querySelectorAll("textarea[name], input[name]")].filter(
      (el) => !["hidden", "checkbox", "radio", "submit", "button"].includes(el.type),
    );

  const read = (key) => {
    try {
      const d = JSON.parse(localStorage.getItem(key) || "null");
      if (d && Date.now() - d.at < MAX_AGE) return d.values;
    } catch {
      // A bad entry is dropped below.
    }
    localStorage.removeItem(key);
    return null;
  };

  const save = (form) => {
    const values = {};
    let any = false;
    for (const el of fields(form)) {
      values[el.name] = el.value;
      if (el.value !== el.defaultValue) any = true;
    }
    const key = keyOf(form);
    if (any) localStorage.setItem(key, JSON.stringify({ at: Date.now(), values }));
    else localStorage.removeItem(key);
  };

  // A post that went through ends with a page without an error: its draft
  // is done.
  const sent = sessionStorage.getItem(SENT);
  sessionStorage.removeItem(SENT);
  if (sent && !new URLSearchParams(location.search).has("error")) localStorage.removeItem(sent);

  for (const k of Object.keys(localStorage)) if (k.startsWith(PREFIX)) read(k);

  const grow = (el) => {
    if (el.tagName !== "TEXTAREA" || CSS.supports("field-sizing", "content")) return;
    el.style.height = "auto";
    el.style.height = el.scrollHeight + 2 + "px";
  };

  for (const form of forms) {
    const values = read(keyOf(form));
    let restored = false;
    if (values) {
      for (const el of fields(form)) {
        if (el.name in values && values[el.name] !== el.value) {
          el.value = values[el.name];
          restored = true;
        }
      }
    }
    if (restored) {
      const note = document.createElement("p");
      note.className = "small draft-note";
      note.textContent = "Your unsaved text is back from this browser.";
      form.prepend(note);
      const box = form.closest("[id]");
      if (box?.hidden) document.querySelector(`[data-reveal="${box.id}"]`)?.click();
    }

    let timer = 0;
    form.addEventListener("input", (e) => {
      grow(e.target);
      clearTimeout(timer);
      timer = setTimeout(() => save(form), 300);
    });
    for (const el of fields(form)) grow(el);

    form.addEventListener("submit", async (e) => {
      if (form.dataset.renewed) return;
      e.preventDefault();
      clearTimeout(timer);
      save(form);
      const submitter = e.submitter;
      let signedIn = true;
      if (account.refresh) {
        try {
          const r = await fetch(account.refresh, { method: "POST", credentials: "include" });
          signedIn = r.ok;
        } catch {
          // Without an answer the post goes on: the server decides.
        }
      }
      if (!signedIn && account.signin) {
        location.href = account.signin + encodeURIComponent(location.href);
        return;
      }
      sessionStorage.setItem(SENT, keyOf(form));
      form.dataset.renewed = "1";
      form.requestSubmit(submitter);
    });
  }
})();

// A form with data-confirm asks in the page before it sends. The first
// submit shows the question next to the button. The confirm button sends the
// form. It listens in the capture phase, so it runs before the draft keeper,
// which sends the form again.
(() => {
  "use strict";

  const ask = (form, submitter) => {
    const button = submitter || form.querySelector('[type="submit"]');
    const box = document.createElement("span");
    box.className = "confirm-ask";
    box.setAttribute("role", "status");
    box.setAttribute("aria-live", "polite");

    const q = document.createElement("span");
    q.textContent = form.dataset.confirm;

    const yes = document.createElement("button");
    yes.type = "button";
    yes.className = "button primary";
    yes.textContent = "Confirm";

    const no = document.createElement("button");
    no.type = "button";
    no.className = "button";
    no.textContent = "Cancel";

    const close = () => {
      box.remove();
      if (button) {
        button.hidden = false;
        button.focus();
      }
    };
    yes.addEventListener("click", () => {
      form.dataset.confirmed = "1";
      box.remove();
      if (button) {
        button.hidden = false;
      }
      form.requestSubmit(button);
    });
    no.addEventListener("click", close);
    box.addEventListener("keydown", (e) => {
      if (e.key === "Escape") {
        close();
      }
    });

    box.append(q, yes, no);
    if (button) {
      button.hidden = true;
      button.after(box);
    } else {
      form.append(box);
    }
    yes.focus();
  };

  document.addEventListener(
    "submit",
    (e) => {
      const f = e.target;
      if (!(f instanceof HTMLFormElement) || !f.dataset.confirm || f.dataset.confirmed) {
        return;
      }

      e.preventDefault();
      e.stopImmediatePropagation();
      if (!f.querySelector(".confirm-ask")) {
        ask(f, e.submitter);
      }
    },
    true,
  );
})();

// The cards field of the ruling forms: each card is a chip with a remove
// button, and the text box suggests card names with a fuzzy match. The
// original field stays as a hidden field with the names split by commas, so
// the form posts the same value as without the script.
(() => {
  "use strict";

  const fold = (s) =>
    s
      .toLowerCase()
      .replace(/æ/g, "a")
      .replace(/aember/g, "amber")
      .normalize("NFD")
      .replace(/\p{M}/gu, "")
      .replace(/[^a-z0-9 ]/g, "");

  // rank is the match of the typed text t in a name, lower is better, or -1:
  // the whole name, its start, the start of a word, a part, then the letters
  // in order.
  const rank = (name, t) => {
    const n = fold(name);
    if (n === t) return 0;
    if (n.startsWith(t)) return 1;
    if (n.includes(" " + t)) return 2;
    if (n.includes(t)) return 3;
    let i = 0;
    for (const ch of n) {
      if (ch === t[i]) i++;
      if (i === t.length) return 4;
    }
    return -1;
  };

  const maxShown = 8;
  let names = null;
  const load = (url) => {
    names ??= fetch(url)
      .then((r) => (r.ok ? r.json() : []))
      .catch(() => []);
    return names;
  };

  let seq = 0;

  const enhance = (field) => {
    const id = `card-chips-${++seq}`;
    const box = document.createElement("div");
    box.className = "card-chips";
    const text = document.createElement("input");
    text.type = "text";
    text.id = id;
    text.className = "card-chips-input";
    text.autocomplete = "off";
    text.placeholder = field.placeholder;
    text.setAttribute("role", "combobox");
    text.setAttribute("aria-autocomplete", "list");
    text.setAttribute("aria-expanded", "false");
    text.setAttribute("aria-controls", id + "-list");
    const list = document.createElement("ul");
    list.id = id + "-list";
    list.className = "card-chips-list";
    list.setAttribute("role", "listbox");
    list.hidden = true;

    const chosen = field.value
      .split(",")
      .map((s) => s.trim())
      .filter(Boolean);
    let shown = [];
    let at = -1;
    // picked is true from an Enter that picked a card to its keypress, so
    // the Enter does not also send the form.
    let picked = false;

    const sync = () => {
      const rest = text.value.trim();
      field.value = chosen.concat(rest ? [rest] : []).join(", ");
    };

    // changed tells the form that the chosen cards changed, so a filter
    // form applies them at once.
    const changed = () => field.dispatchEvent(new Event("change", { bubbles: true }));

    const close = () => {
      list.hidden = true;
      list.replaceChildren();
      text.setAttribute("aria-expanded", "false");
      text.removeAttribute("aria-activedescendant");
      shown = [];
      at = -1;
    };

    const renderChips = () => {
      box.querySelectorAll(".card-chip").forEach((c) => c.remove());
      for (const name of chosen) {
        const chip = document.createElement("span");
        chip.className = "card-chip";
        chip.append(name);
        const x = document.createElement("button");
        x.type = "button";
        x.className = "mk-icon-btn card-chip-x";
        x.setAttribute("aria-label", `Remove ${name}`);
        x.textContent = "×";
        x.addEventListener("click", () => {
          chosen.splice(chosen.indexOf(name), 1);
          renderChips();
          sync();
          changed();
          text.focus();
        });
        chip.append(x);
        box.insertBefore(chip, text);
      }
    };

    const add = (name) => {
      if (!chosen.includes(name)) chosen.push(name);
      text.value = "";
      renderChips();
      sync();
      close();
      changed();
    };

    const renderList = () => {
      list.replaceChildren(
        ...shown.map((name, i) => {
          const li = document.createElement("li");
          li.id = `${id}-${i}`;
          li.setAttribute("role", "option");
          li.setAttribute("aria-selected", String(i === at));
          li.textContent = name;
          li.addEventListener("mousedown", (e) => {
            e.preventDefault();
            add(name);
          });
          return li;
        }),
      );
      list.hidden = shown.length === 0;
      text.setAttribute("aria-expanded", String(!list.hidden));
      if (at >= 0) text.setAttribute("aria-activedescendant", `${id}-${at}`);
      else text.removeAttribute("aria-activedescendant");
    };

    const suggest = async () => {
      const t = fold(text.value.trim());
      sync();
      if (t.length < 2) return close();
      const all = await load(field.dataset.cardChips);
      shown = all
        .map((name) => [name, rank(name, t)])
        .filter(([name, r]) => r >= 0 && !chosen.includes(name))
        .sort((a, b) => a[1] - b[1] || a[0].length - b[0].length || a[0].localeCompare(b[0]))
        .slice(0, maxShown)
        .map(([name]) => name);
      at = -1;
      renderList();
    };

    text.addEventListener("input", () => {
      if (text.value.includes(",")) {
        const [first] = text.value.split(",");
        text.value = first;
        // A comma takes the best suggestion, or the text as typed.
        if (first.trim()) add(shown[0] ?? first.trim());
        return;
      }
      suggest();
    });

    text.addEventListener("keydown", (e) => {
      if (e.key === "ArrowDown" || e.key === "ArrowUp") {
        if (shown.length === 0) return;
        e.preventDefault();
        at = (at + (e.key === "ArrowDown" ? 1 : -1) + shown.length) % shown.length;
        renderList();
      } else if ((e.key === "Enter" || e.key === "Tab") && shown.length > 0 && !list.hidden) {
        if (e.key === "Tab" && at < 0 && text.value.trim() === "") return;
        e.preventDefault();
        picked = e.key === "Enter";
        add(shown[Math.max(at, 0)]);
      } else if (e.key === "Escape" && !list.hidden) {
        e.preventDefault();
        close();
      } else if (e.key === "Backspace" && text.value === "" && chosen.length > 0) {
        chosen.pop();
        renderChips();
        sync();
        changed();
      }
    });

    text.addEventListener("keypress", (e) => {
      if (e.key === "Enter" && picked) e.preventDefault();
      picked = false;
    });

    text.addEventListener("blur", () => {
      const t = fold(text.value.trim());
      const exact = shown.find((n) => fold(n) === t);
      if (exact) add(exact);
      close();
    });

    // A label with a remove button inside would press the button on a
    // click of its text, so the label names the text box.
    field.closest("label")?.setAttribute("for", id);
    field.type = "hidden";
    field.after(box);
    box.append(text, list);
    renderChips();
  };

  document.querySelectorAll("input[data-card-chips]").forEach(enhance);
})();

// The source field of the ruling forms: each source is a chip with a remove
// button, and "Add a source" builds one from a Codex record, an Archon
// Arcana page, a link or a text. A Codex record is a [[record:<id>|<text>]]
// link, which each reader turns into its own link. The field stays
// in the form, hidden, with the sources as RulesSource wikitext split by •,
// which the server reads as typed.
(() => {
  "use strict";

  // split splits sources at • and at commas outside brackets, as the server
  // does, so that a comma in a link title stays.
  const split = (s) => {
    const out = [];
    let depth = 0;
    let cur = "";
    for (const ch of s) {
      if (ch === "[" || ch === "(") depth++;
      else if ((ch === "]" || ch === ")") && depth > 0) depth--;
      else if (ch === "•" || (ch === "," && depth === 0)) {
        if (cur.trim()) out.push(cur.trim());
        cur = "";
        continue;
      }
      cur += ch;
    }
    if (cur.trim()) out.push(cur.trim());
    return out;
  };

  // wiki turns a source as people type it into wikitext.
  const wiki = (p) => {
    const m = p.match(/^(.*?)\s*\((https?:\/\/[^\s)]+)\)$/);
    if (m) return `[${m[2]} ${m[1]}]`;
    if (/^https?:\/\/\S+$/.test(p)) return `[${p}]`;
    return p;
  };

  // plain is the text of a source for its chip.
  const plain = (w) =>
    w
      .replace(/\[\[(?:[^\]|]*\|)?([^\]]*)\]\]/g, "$1")
      .replace(/\[(https?:\/\/\S+?)(?:\s+([^\]]*))?\]/g, (_, u, t) => t || u)
      .replace(/'{2,}/g, "");

  const kinds = [
    { id: "record", label: "Codex record", field: "Search the records" },
    { id: "page", label: "Archon Arcana page", field: "Page title" },
    { id: "link", label: "Link", field: "Address (https://…)" },
    { id: "text", label: "Text", field: "Text" },
  ];

  // record is the source that cites a Codex record, as rulings.RecordSource
  // writes it.
  const record = (id, text) =>
    `[[record:${id}|${text.replace(/\[/g, "(").replace(/\]/g, ")").replace(/\|/g, "/").replace(/•/g, " ").trim()}]]`;
  const recordLink = /^\[\[record:[0-9a-f-]{36}\|([^\]]*)\]\]$/i;

  let seq = 0;

  const floatField = (id, label) => {
    const box = document.createElement("div");
    box.className = "mk-float";
    const input = document.createElement("input");
    input.type = "text";
    input.id = id;
    input.placeholder = " ";
    input.autocomplete = "off";
    const l = document.createElement("label");
    l.htmlFor = id;
    l.textContent = label;
    box.append(input, l);
    return { box, input };
  };

  const enhance = (field) => {
    const id = `source-builder-${++seq}`;
    const sources = split(field.value).map(wiki);

    const root = document.createElement("div");
    root.className = "source-builder";
    const chips = document.createElement("ul");
    chips.className = "source-chips";
    chips.setAttribute("aria-label", "Sources");

    const sync = () => {
      field.value = sources.join("•");
      field.dispatchEvent(new Event("input", { bubbles: true }));
    };

    const render = () => {
      chips.replaceChildren(
        ...sources.map((w, i) => {
          const li = document.createElement("li");
          li.className = "source-chip";
          li.title = w;
          // The text of a chip is a button that opens the source to edit.
          const text = document.createElement("button");
          text.type = "button";
          text.className = "source-chip-edit";
          text.textContent = plain(w);
          text.setAttribute("aria-label", `Edit the source ${plain(w)}`);
          text.addEventListener("click", () => edit(i));
          const x = document.createElement("button");
          x.type = "button";
          x.className = "mk-icon-btn source-chip-x";
          x.setAttribute("aria-label", `Remove the source ${plain(w)}`);
          x.textContent = "×";
          x.addEventListener("click", () => {
            sources.splice(i, 1);
            render();
            sync();
            add.focus();
          });
          li.append(text, x);
          return li;
        }),
      );
      chips.hidden = sources.length === 0;
    };

    const add = document.createElement("button");
    add.type = "button";
    add.className = "button source-add";
    add.textContent = "+ Add a source";
    add.setAttribute("aria-expanded", "false");
    add.setAttribute("aria-controls", id);

    const panel = document.createElement("div");
    panel.className = "source-new";
    panel.id = id;
    panel.hidden = true;

    const kindBar = document.createElement("div");
    kindBar.className = "source-kinds";
    kindBar.setAttribute("role", "group");
    kindBar.setAttribute("aria-label", "Kind of source");

    const main = floatField(id + "-main", "");
    const title = floatField(id + "-title", "Title");
    const list = document.createElement("ul");
    list.className = "find-results";
    list.hidden = true;

    const actions = document.createElement("div");
    actions.className = "queue-actions";
    const ok = document.createElement("button");
    ok.type = "button";
    ok.className = "button primary";
    ok.textContent = "Add";
    const cancel = document.createElement("button");
    cancel.type = "button";
    cancel.className = "button";
    cancel.textContent = "Cancel";
    actions.append(ok, cancel);

    let kind = kinds[0];
    // editing is the index of the source that the panel edits, or -1 for a
    // new source.
    let editing = -1;
    let timer = 0;
    let searchSeq = 0;

    const pick = (k) => {
      kind = k;
      for (const b of kindBar.children)
        b.setAttribute("aria-pressed", String(b.dataset.kind === k.id));
      main.box.querySelector("label").textContent = k.field;
      main.input.value = "";
      title.input.value = "";
      title.box.hidden = k.id !== "link";
      ok.hidden = k.id === "record";
      list.hidden = true;
      list.replaceChildren();
      main.input.focus();
    };

    for (const k of kinds) {
      const b = document.createElement("button");
      b.type = "button";
      b.className = "chip";
      b.dataset.kind = k.id;
      b.textContent = k.label;
      b.addEventListener("click", () => pick(k));
      kindBar.append(b);
    }

    const open = (on) => {
      panel.hidden = !on;
      add.hidden = on;
      add.setAttribute("aria-expanded", String(on));
      if (on) {
        pick(kind);
      } else {
        editing = -1;
        ok.textContent = "Add";
        add.focus();
      }
    };

    const push = (w) => {
      w = w.trim();
      if (!w) return;
      if (editing >= 0) sources[editing] = w;
      else if (!sources.includes(w)) sources.push(w);
      render();
      sync();
      open(false);
    };

    // edit opens the panel with a source in the fields of its kind: a page
    // link, an external link or text.
    const edit = (i) => {
      const w = sources[i];
      const rec = w.match(recordLink);
      const pageLink = !rec && w.match(/^\[\[([^\]|]*)(?:\|[^\]]*)?\]\]$/);
      const extLink = w.match(/^\[(https?:\/\/\S+?)(?:\s+([^\]]*))?\]$/);
      const k = kinds.find(
        (x) => x.id === (rec ? "record" : pageLink ? "page" : extLink ? "link" : "text"),
      );
      kind = k;
      panel.hidden = false;
      add.hidden = true;
      add.setAttribute("aria-expanded", "true");
      pick(k);
      editing = i;
      ok.textContent = "Save";
      if (rec) main.input.value = rec[1];
      else if (pageLink) main.input.value = pageLink[1];
      else if (extLink) {
        main.input.value = extLink[1];
        title.input.value = extLink[2] || "";
      } else main.input.value = w;
    };

    const build = () => {
      const v = main.input.value.trim();
      if (!v) return main.input.focus();
      switch (kind.id) {
        case "page":
          return push(`[[${v}]]`);
        case "link": {
          if (!/^https?:\/\/\S+$/.test(v)) {
            main.input.setCustomValidity("Give an address that starts with https://");
            main.input.reportValidity();
            return;
          }
          const t = title.input.value.trim();
          return push(t ? `[${v} ${t}]` : `[${v}]`);
        }
        default:
          return push(v);
      }
    };

    const show = (matches) => {
      list.replaceChildren(
        ...matches.map((m) => {
          const b = document.createElement("button");
          b.type = "button";
          b.className = "find-match";
          const head = document.createElement("span");
          head.className = "small muted";
          head.textContent = [m.label, m.status, m.cards].filter(Boolean).join(" · ");
          const text = document.createElement("span");
          text.textContent = m.text;
          const cite = document.createElement("span");
          cite.className = "small";
          cite.textContent = "Source: " + plain(m.source);
          b.append(head, text, cite);
          b.addEventListener("click", () => push(record(m.id, plain(m.source))));
          const li = document.createElement("li");
          li.append(b);
          return li;
        }),
      );
      if (matches.length === 0) {
        const li = document.createElement("li");
        li.className = "small muted";
        li.textContent = "No ruling matches.";
        list.append(li);
      }
      list.hidden = false;
    };

    main.input.addEventListener("input", () => {
      main.input.setCustomValidity("");
      if (kind.id !== "record") return;
      clearTimeout(timer);
      const q = main.input.value.trim();
      if (q.length < 2) {
        list.hidden = true;
        return;
      }
      timer = setTimeout(async () => {
        const mine = ++searchSeq;
        const url = new URL(field.dataset.find, location.href);
        url.searchParams.set("q", q);
        if (field.dataset.findNot) url.searchParams.set("not", field.dataset.findNot);
        try {
          const res = await fetch(url, { credentials: "same-origin" });
          if (!res.ok || mine !== searchSeq) return;
          show(await res.json());
        } catch {
          // A failed search shows nothing: the reviewer can type a text.
        }
      }, 200);
    });

    // Enter in the panel adds the source, and never sends the form.
    panel.addEventListener("keydown", (e) => {
      if (e.key === "Enter" && e.target.tagName === "INPUT") {
        e.preventDefault();
        if (kind.id !== "record") build();
      } else if (e.key === "Escape") {
        e.preventDefault();
        open(false);
      }
    });

    add.addEventListener("click", () => open(true));
    ok.addEventListener("click", build);
    cancel.addEventListener("click", () => open(false));

    panel.append(kindBar, main.box, title.box, list, actions);
    root.append(chips, add, panel);

    // The label of the field names the add button, since the field hides.
    const label = field.closest("label");
    if (label) {
      label.replaceWith(root);
      const legend = document.createElement("span");
      legend.className = "source-legend";
      legend.textContent = "Sources";
      root.prepend(legend);
      add.setAttribute("aria-describedby", id + "-legend");
      legend.id = id + "-legend";
    }
    field.hidden = true;
    root.append(field);
    render();
  };

  document.querySelectorAll("input[data-source-builder]").forEach(enhance);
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

// The list of all rulings keeps its order for the session. A ruling page
// that the list opened shows the previous and the next ruling of the list,
// also after an edit or a verdict brings the reader back to the ruling.
(() => {
  "use strict";

  const key = "codex-records";
  const list = document.querySelector("[data-record-list]");
  if (list) {
    const urls = [...list.querySelectorAll("a.ruling-open")].map((a) => a.getAttribute("href"));
    sessionStorage.setItem(
      key,
      JSON.stringify({ list: location.pathname + location.search, urls }),
    );
    return;
  }

  const nav = document.querySelector("[data-record-nav]");
  if (!nav) return;

  let saved = null;
  try {
    saved = JSON.parse(sessionStorage.getItem(key) || "null");
  } catch {
    return;
  }
  if (!saved || !Array.isArray(saved.urls)) return;

  const i = saved.urls.findIndex((u) => new URL(u, location.href).pathname === location.pathname);
  if (i < 0) return;

  const button = (href, text, rel) => {
    if (!href) {
      const b = document.createElement("button");
      b.type = "button";
      b.className = "button";
      b.disabled = true;
      b.textContent = text;
      return b;
    }
    const a = document.createElement("a");
    a.className = "button";
    a.href = href;
    a.textContent = text;
    if (rel) a.rel = rel;
    return a;
  };
  const pos = document.createElement("span");
  pos.className = "record-pos small muted";
  pos.textContent = `${i + 1} of ${saved.urls.length}`;

  nav.append(
    button(saved.urls[i - 1], "‹ Previous", "prev"),
    pos,
    button(saved.urls[i + 1], "Next ›", "next"),
    button(saved.list, "Back to the list"),
  );
  nav.hidden = false;
})();

// A form with data-busy shows that it sends: the submit button mutes, shows
// a spinner and the data-busy text, and a second submit does nothing. A save
// to Archon Arcana takes some seconds.
(() => {
  "use strict";

  document.addEventListener("submit", (e) => {
    const f = e.target;
    if (!(f instanceof HTMLFormElement) || !f.dataset.busy || e.defaultPrevented) {
      return;
    }
    if (f.getAttribute("aria-busy") === "true") {
      e.preventDefault();
      return;
    }

    f.setAttribute("aria-busy", "true");
    const button = e.submitter || f.querySelector('[type="submit"]');
    if (!button) return;

    button.dataset.label = button.textContent;
    button.classList.add("is-busy");
    button.setAttribute("aria-disabled", "true");
    const spin = document.createElement("span");
    spin.className = "spinner";
    spin.setAttribute("aria-hidden", "true");
    button.replaceChildren(spin, document.createTextNode(f.dataset.busy));
  });

  // The back button can show the page from the cache with the busy form.
  window.addEventListener("pageshow", (e) => {
    if (!e.persisted) return;
    for (const f of document.querySelectorAll('form[data-busy][aria-busy="true"]')) {
      f.removeAttribute("aria-busy");
      for (const b of f.querySelectorAll(".is-busy")) {
        b.classList.remove("is-busy");
        b.removeAttribute("aria-disabled");
        b.textContent = b.dataset.label || b.textContent;
      }
    }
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

// The manager keys: n shows the next ruling of the review queue. In the
// queue it puts the shown ruling off, as the Later button does. e opens
// the edit form. mklv-ui skips the keys while the reader types or a dialog
// is open.
document.addEventListener("DOMContentLoaded", () => {
  "use strict";

  const keys = globalThis.mklvUI?.keys;
  if (!keys || !location.pathname.startsWith("/manage")) return;

  keys.n = () => {
    const later = document.querySelector('.queue-form button[value="skip"]');
    if (location.pathname === "/manage/queue" && later) later.click();
    else location.href = "/manage/queue";
  };
  keys.e = () => {
    const edit = document.querySelector('button[data-reveal="edit-form"]');
    if (!edit) return;
    if (edit.getAttribute("aria-expanded") !== "true") edit.click();
    document.querySelector("#edit-form textarea, #edit-form input:not([type=hidden])")?.focus();
  };
});

// A form submit or a link to the same page keeps the scroll position, so a
// verdict, an edit or a filter does not jump to the top. A link to another
// page, a link to a part of a page, and a page with an error start as usual.
(() => {
  "use strict";

  const key = "codex-scroll";
  // maxAge drops a position that no page load used, such as a form that a
  // script sent.
  const maxAge = 30000;

  const save = () =>
    sessionStorage.setItem(
      key,
      JSON.stringify({ path: location.pathname, y: scrollY, at: Date.now() }),
    );

  document.addEventListener("submit", (e) => {
    const f = e.target;
    if (!(f instanceof HTMLFormElement) || f.target === "_blank") return;
    save();
  });

  document.addEventListener("click", (e) => {
    if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey) return;
    const a = e.target.closest?.("a[href]");
    if (!a || a.target === "_blank") return;
    const u = new URL(a.href, location.href);
    if (u.origin === location.origin && u.pathname === location.pathname && !u.hash) save();
  });

  let saved = null;
  try {
    saved = JSON.parse(sessionStorage.getItem(key) || "null");
  } catch {
    saved = null;
  }
  sessionStorage.removeItem(key);

  if (
    !saved ||
    saved.path !== location.pathname ||
    Date.now() - saved.at > maxAge ||
    location.hash ||
    document.querySelector('[role="alert"]')
  ) {
    return;
  }

  const restore = () => scrollTo(0, saved.y);
  restore();
  // Fonts and images move the text as they load, so restore again after.
  if (document.readyState !== "complete") {
    addEventListener("load", restore, { once: true });
  }
})();
