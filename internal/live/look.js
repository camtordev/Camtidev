(() => {
  const vis = e => { const r = e.getBoundingClientRect(), s = getComputedStyle(e); return r.width > 0 && r.height > 0 && s.visibility !== "hidden" };
  const dialogs = [...document.querySelectorAll('dialog[open],[role=dialog],[role=alertdialog],.modal.show')].filter(vis);
  const D = dialogs.at(-1) || document;
  const clean = s => (s || "").trim().replace(/\s+/g, " ").slice(0, 80);
  const name = e => clean(e.getAttribute("aria-label") || e.innerText || e.value || e.title || e.dataset.originalTitle || e.dataset.bsOriginalTitle ||
    (e.querySelector("img") || {}).alt || (e.querySelector("[aria-label]") || { getAttribute: () => "" }).getAttribute("aria-label") || (e.querySelector("svg title") || {}).textContent);
  const box = e => { const r = e.getBoundingClientRect(); return [r.x, r.y, r.width, r.height].map(Math.round) };
  const send = e => {
    const f = e.form; if (!f) return "";
    const over = f.querySelector("input[name=_method]"), raw = f.getAttribute("action"), m = (f.getAttribute("method") || "").toUpperCase();
    if (raw === null && !m) return ""; // A script sends it, and only the script knows where.
    const u = new URL(f.action, location.href), q = u.searchParams.get("_method");
    return ((over && over.value) || q || m || "GET").toUpperCase() + " " + u.pathname;
  };
  // A form without a button to send is sent by a script from another one: the last that does not leave it.
  const sends = e => { const f = e.form; if (!f) return false; if (e.type === "submit") return true;
    const own = [...f.elements].filter(x => x.tagName === "BUTTON" && vis(x));
    return own.length > 0 && !own.some(x => x.type === "submit") && own.filter(x => !/cancel|reset|close|back|volver|cerrar|atr[aá]s/i.test(x.innerText)).at(-1) === e };
  const called = e => e.name || e.id || label(e);
  const asks = e => ["INPUT", "SELECT", "TEXTAREA"].includes(e.tagName) && !["hidden", "submit", "button", "image", "reset"].includes(e.type) && (vis(e) || ["file", "checkbox", "radio"].includes(e.type)) && (e.name || e.id || label(e));
  window.__bunji = [...D.querySelectorAll("a[href],button,[role=tab],[role=button],summary,input[type=submit],input[type=button]")].filter(vis);
  const label = e => clean((e.labels && e.labels[0] && [...e.labels[0].childNodes].filter(n => n.nodeType === 3 || !n.querySelector || !n.querySelector("input,select,textarea")).map(n => n.textContent).join(" ")) ||
    e.getAttribute("aria-label") || e.placeholder || (e.previousElementSibling && e.previousElementSibling.tagName === "LABEL" && e.previousElementSibling.innerText));
  const head = D.querySelector("h1,h2,h3,[role=heading]");
  return {
    html: document.contentType.includes("html"), asks: !![...document.querySelectorAll("input[type=password]")].find(e => e.offsetParent), path: location.pathname, origin: location.origin, lang: document.documentElement.lang, dialog: D !== document,
    title: clean(head && vis(head) ? head.innerText : document.title), text: document.body.innerText,
    elements: window.__bunji.map((e, i) => ({
      index: i, name: name(e), row: !!e.closest("tbody tr"), box: box(e), href: e.tagName === "A" && !/^#(?!\/|!)/.test(e.getAttribute("href")) ? e.href : "",
      role: e.getAttribute("role") === "tab" ? "tab" : e.tagName === "A" ? "link" : "button",
      submit: sends(e), send: e.type === "submit" ? send(e) : "", fills: sends(e) ? [...new Set([...e.form.elements].filter(asks).map(called))] : [], confirms: !!(e.closest("[data-confirm]") || (e.getAttribute("onclick") || (e.form && e.form.getAttribute("onsubmit")) || "").includes("confirm("))
    })),
    shows: [...new Set([...D.querySelectorAll("h1,h2,h3,h4,h5,legend,caption,th,dt")].filter(e => vis(e) && !e.closest("tbody td")).map(e => clean(e.innerText)).filter(t => t.length > 1 && t.length < 61))].slice(0, 60),
    fields: [...D.querySelectorAll("input,select,textarea")].filter(asks).map(e => ({
      name: called(e), named: !!e.name, label: label(e), type: e.tagName === "SELECT" ? "select" : e.type, required: e.required, minLength: Math.max(0, e.minLength || 0),
      maxLength: Math.max(0, e.maxLength || 0), pattern: e.pattern || "", options: e.options ? [...e.options].slice(0, 60).map(o => clean(o.text)) : [], box: box(e)
    }))
  };
})()
