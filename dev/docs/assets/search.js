// The search of the documentation. Its words are in search-index.js, a script,
// because a page from disk cannot fetch a file. It loads with the first use.
"use strict";
{
  const root = document.body.dataset.root;
  const input = document.getElementById("search");
  const list = document.getElementById("results");
  input.closest(".search").hidden = false; // without scripts there is no search

  let loading;
  const load = () =>
    (loading ??= new Promise((done, failed) => {
      const script = document.createElement("script");
      script.src = `${root}search-index.js`;
      script.onload = () => {
        for (const s of window.tadaSearch) {
          s.words = { page: s.p.toLowerCase(), heading: (s.h ?? "").toLowerCase(), text: s.t.toLowerCase() };
        }
        done(window.tadaSearch);
      };
      script.onerror = failed;
      document.head.append(script);
    }));

  // Words that are in nearly every section say nothing about it.
  const common = new Set("a an and are as at be but by can do does for from how i in is it my of on or that the this to was what when where which who why will with now".split(" "));

  // A word at the start of another one counts more than inside it.
  const count = (text, word) => {
    const at = text.indexOf(word);
    if (at < 0) return 0;
    return at === 0 || !/[\p{L}\p{N}]/u.test(text[at - 1]) ? 2 : 1;
  };

  function find(sections, query) {
    let words = query.toLowerCase().match(/[\p{L}\p{N}_./-]+/gu) ?? [];
    const telling = words.filter((w) => !common.has(w));
    if (telling.length) words = telling;
    if (!words.length) return [];
    const found = [];
    for (const s of sections) {
      let points = 0;
      let hits = 0;
      for (const w of words) {
        const p = 6 * count(s.words.heading, w) + (s.h ? 2 : 8) * count(s.words.page, w) + count(s.words.text, w);
        if (p) hits++;
        points += p;
      }
      // What to do comes before why it is so.
      const weight = /^(guide|admin|runbooks)\//.test(s.a) ? 2 : /^(adr|research|repo)\//.test(s.a) ? 0.5 : 1;
      if (hits) found.push({ s, hits, points: points * weight });
    }
    found.sort((a, b) => b.hits - a.hits || b.points - a.points);
    const best = found[0]?.hits;
    return found.filter((f) => f.hits === best).slice(0, 20).map(({ s }) => ({ s, words }));
  }

  // A piece of the text around the first word that was found. No HTML: only text.
  function piece({ s, words }) {
    const places = words.map((w) => s.words.text.indexOf(w)).filter((i) => i >= 0);
    const from = Math.max(0, (places.length ? Math.min(...places) : 0) - 50);
    const text = s.t.slice(from, from + 170);
    return (from ? "… " : "") + text + (s.t.length > from + 170 ? " …" : "");
  }

  let chosen = -1;
  function choose(i) {
    const options = list.querySelectorAll('[role="option"]');
    if (!options.length) return;
    chosen = (i + options.length) % options.length;
    options.forEach((o, n) => o.setAttribute("aria-selected", String(n === chosen)));
    options[chosen].scrollIntoView({ block: "nearest" });
    input.setAttribute("aria-activedescendant", options[chosen].id);
  }

  function show(items) {
    chosen = -1;
    input.removeAttribute("aria-activedescendant");
    list.replaceChildren(
      ...items.map((found, i) => {
        const item = document.createElement("li");
        item.id = `result-${i}`;
        item.role = "option";
        const link = document.createElement("a");
        link.href = root + found.s.a;
        link.tabIndex = -1;
        const name = document.createElement("strong");
        name.textContent = found.s.h ? `${found.s.p}: ${found.s.h}` : found.s.p;
        const text = document.createElement("small");
        text.textContent = piece(found);
        link.append(name, text);
        item.append(link);
        return item;
      }),
    );
    if (!items.length) {
      const none = document.createElement("li");
      none.className = "none";
      none.textContent = "Nothing found.";
      list.append(none);
    }
    open(true);
  }

  function open(yes) {
    list.hidden = !yes;
    input.setAttribute("aria-expanded", String(yes));
  }

  input.addEventListener("focus", () => void load());
  input.addEventListener("input", async () => {
    const query = input.value;
    if (!query.trim()) return open(false);
    const sections = await load();
    if (query === input.value) show(find(sections, query));
  });
  input.addEventListener("keydown", (e) => {
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      choose(chosen < 0 && e.key === "ArrowUp" ? -1 : chosen + (e.key === "ArrowDown" ? 1 : -1));
    } else if (e.key === "Enter") {
      list.querySelectorAll('[role="option"] a')[Math.max(chosen, 0)]?.click();
    } else if (e.key === "Escape") {
      open(false);
    }
  });
  list.addEventListener("click", () => open(false));
  document.addEventListener("click", (e) => {
    if (!e.target.closest(".search")) open(false);
  });
  document.addEventListener("keydown", (e) => {
    if (e.key === "/" && !e.ctrlKey && !e.metaKey && !e.altKey && e.target !== input) {
      e.preventDefault();
      input.focus();
    }
  });
}
