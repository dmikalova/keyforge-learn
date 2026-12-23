// codex.keyforge.cards: the Codex manager. learn.js, which the Codex pages
// load too, has the glossary search and the parts that both sites use.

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
        head.textContent = [m.label, m.status, m.key || m.id, m.cards].filter(Boolean).join(" · ");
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

  for (const form of document.querySelectorAll("form[data-auto-filter], form[data-auto-submit]")) {
    for (const el of form.querySelectorAll(
      "select, input[type=checkbox], input[data-card-chips]",
    )) {
      el.addEventListener("change", () => form.requestSubmit());
    }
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
      if (box?.hidden) document.querySelector(`[data-mk-reveal="${box.id}"]`)?.click();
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
    add.className = "mk-button source-add";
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
    ok.className = "mk-button mk-primary";
    ok.textContent = "Add";
    const cancel = document.createElement("button");
    cancel.type = "button";
    cancel.className = "mk-button";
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
      b.className = "mk-chip";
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
          head.textContent = [m.label, m.status, m.key || m.id, m.cards]
            .filter(Boolean)
            .join(" · ");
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
      legend.textContent = "Sources (optional)";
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
      b.className = "mk-button";
      b.disabled = true;
      b.textContent = text;
      return b;
    }
    const a = document.createElement("a");
    a.className = "mk-button";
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

// The manager keys: n shows the next ruling of the review queue. In the
// queue it puts the shown ruling off, as the Later button does. e opens
// the edit form. mklv-ui skips the keys while the reader types or a dialog
// is open.
document.addEventListener("DOMContentLoaded", () => {
  "use strict";

  const keys = globalThis.mklvUI?.keys;
  if (!keys || !location.pathname.startsWith("/manage")) return;

  keys.n = () => {
    const later = document.querySelector('button[value="skip"]');
    if (location.pathname === "/manage/queue" && later) later.click();
    else location.href = "/manage/queue";
  };
  keys.e = () => {
    const edit = document.querySelector('button[data-mk-reveal="edit-form"]');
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

// A merge button of a related record opens the merge dialog with that
// record as the original.
(() => {
  "use strict";

  document.addEventListener("click", (e) => {
    const b = e.target.closest("[data-merge-into]");
    const input = document.getElementById("merge-original");
    if (!b || !input) return;
    input.value = b.dataset.mergeInto;
    const title = document.getElementById("merge-title");
    if (title) title.textContent = "Merge into " + b.dataset.mergeName;
  });

  for (const b of document.querySelectorAll(
    '[data-mk-open="merge-dialog"]:not([data-merge-into])',
  )) {
    b.addEventListener("click", () => {
      const title = document.getElementById("merge-title");
      if (title) title.textContent = "Merge into another record";
    });
  }
})();

// The state chips of an export page show only the blocks of the chosen
// states. With no chip on, every block shows.
(() => {
  "use strict";

  const bar = document.querySelector("[data-export-filter]");
  if (!bar) return;

  bar.addEventListener("click", (e) => {
    const chip = e.target.closest("button[data-state]");
    if (!chip) return;
    chip.setAttribute("aria-pressed", String(chip.getAttribute("aria-pressed") !== "true"));
    const on = new Set(
      [...bar.querySelectorAll('[aria-pressed="true"]')].map((c) => c.dataset.state),
    );
    for (const b of document.querySelectorAll("article.export-block[data-state]")) {
      b.hidden = on.size > 0 && !on.has(b.dataset.state);
    }
  });
})();
