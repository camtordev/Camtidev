/* Highlights, one step at a time, the elements a .bto guide says to click.
 * Usage: BtoGuide.run(await (await fetch('/guide.json')).json());  steps = output of `bto.py guide`.
 * The page text is data: locators only select elements, nothing from the guide is inserted as HTML. */
(function (global) {
  function find(locators) {
    for (const l of (locators || []).slice().sort((a, b) => a.priority - b.priority)) {
      try {
        if (l.strategy === 'css') { const e = document.querySelector(l.value); if (e) return e; }
        if (l.strategy === 'role') {
          const m = /^(\w+) "(.*)"$/.exec(l.value); if (!m) continue;
          const sel = { link: 'a', button: 'button, input[type=submit]' }[m[1]] || '*';
          const e = [...document.querySelectorAll(sel)].find(x => (x.innerText || x.value || '').trim() === m[2]); if (e) return e;
        }
      } catch (_) { /* invalid locator: try the next one */ }
    }
    return null;
  }
  function show(step, n, total) {
    clear();
    const el = find(step.locators); if (!el) return false;
    el.scrollIntoView({ block: 'center' });
    el.dataset.btoHl = '1'; el.style.outline = '3px solid #e8590c'; el.style.outlineOffset = '2px';
    const tip = document.createElement('div'); tip.dataset.btoTip = '1';
    tip.textContent = (n + 1) + '/' + total + ' · ' + step.text;
    Object.assign(tip.style, { position: 'absolute', zIndex: 99999, background: '#212529', color: '#fff', padding: '6px 10px',
      borderRadius: '6px', font: '14px sans-serif', maxWidth: '280px' });
    document.body.appendChild(tip);
    const r = el.getBoundingClientRect(); tip.style.left = (r.left + scrollX) + 'px'; tip.style.top = (r.bottom + scrollY + 8) + 'px';
    return true;
  }
  function clear() {
    document.querySelectorAll('[data-bto-tip]').forEach(e => e.remove());
    document.querySelectorAll('[data-bto-hl]').forEach(e => { e.style.outline = ''; e.style.outlineOffset = ''; delete e.dataset.btoHl; });
  }
  function at(route) {
    const re = new RegExp('^' + route.replace(/[.*+?^${}()|[\]\\]/g, '\\$&').replace(/:id/g, '[^/]+') + '/?$');
    return re.test(location.pathname);
  }
  /* Highlight the step that belongs to the screen the user is on. Returns the step index, -2 when the user has arrived,
   * -1 when this screen is not on the route (or its element is missing). Call it again on every page load. */
  function run(guide) {
    if (at(guide.to)) { clear(); return -2; }
    for (let i = 0; i < guide.steps.length; i++) if (at(guide.steps[i].on_screen) && show(guide.steps[i], i, guide.steps.length)) return i;
    clear(); return -1;
  }
  global.BtoGuide = { run, clear };
})(window);
