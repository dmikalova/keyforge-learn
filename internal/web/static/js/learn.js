// learn.keyforge.cards: the guide progress, the annotated cards and the
// group finder. The rules glossary and its search are on Codex
// (keyforge-codex).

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
