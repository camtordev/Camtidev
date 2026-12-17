package chrome

import "github.com/chromedp/cdproto/cdp"

// describeScript runs on an element and returns its tag, type, link, field, form, label, rules and
// a CSS selector: the id when unique, the name of a form control when unique, else a path of
// nth-of-type steps from the closest ancestor with an id.
const describeScript = `function () {
  const el = this;
  const esc = (s) => (window.CSS && CSS.escape) ? CSS.escape(s) : s;
  const unique = (s) => { try { return document.querySelectorAll(s).length === 1; } catch (e) { return false; } };
  const path = (n) => {
    if (n.id && unique('#' + esc(n.id))) return '#' + esc(n.id);
    const parts = [];
    for (let cur = n; cur && cur.nodeType === 1 && cur !== document.documentElement; cur = cur.parentElement) {
      if (cur.id && unique('#' + esc(cur.id))) { parts.unshift('#' + esc(cur.id)); break; }
      let step = cur.tagName.toLowerCase();
      const parent = cur.parentElement;
      if (parent) {
        const same = Array.from(parent.children).filter((c) => c.tagName === cur.tagName);
        if (same.length > 1) step += ':nth-of-type(' + (same.indexOf(cur) + 1) + ')';
      }
      parts.unshift(step);
    }
    return parts.join(' > ');
  };
  const tag = el.tagName.toLowerCase();
  let selector = path(el);
  const name = el.getAttribute('name') || '';
  if (!(el.id && unique('#' + esc(el.id))) && name) {
    const byName = tag + '[name="' + esc(name) + '"]';
    if (unique(byName)) selector = byName;
  }
  const form = el.form || el.closest('form');
  const labels = el.labels ? Array.from(el.labels).map((l) => l.textContent.trim()).join(' ') : '';
  const typed = tag === 'input' || tag === 'button';
  const toggle = (el.getAttribute('data-bs-toggle') || el.getAttribute('data-toggle') || '').toLowerCase();
  let popup = (el.getAttribute('aria-haspopup') || '').toLowerCase();
  if (popup === 'false') popup = '';
  if (!popup && toggle === 'modal') popup = 'dialog';
  if (!popup && toggle === 'dropdown') popup = 'menu';
  if (!popup && el.hasAttribute('aria-controls') && el.hasAttribute('aria-expanded')) popup = 'true';
  return {
    tag: tag, type: typed ? String(el.type || '').toLowerCase() : '',
    href: (tag === 'a' && typeof el.href === 'string') ? el.href : '',
    field: name, form: form ? path(form) : '', label: labels.replace(/\s+/g, ' '),
    required: !!el.required, maxLength: el.maxLength > 0 ? el.maxLength : 0, selector: selector, popup: popup,
  };
}`

// textScript returns the text blocks of the document, hidden ones included, without scripts and
// styles. The text is data: the explorer records it and never acts on it.
const textScript = `(() => {
  const out = [];
  if (!document.body) return out;
  const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT, {
    acceptNode: (n) => {
      const p = n.parentElement;
      if (!p || ['SCRIPT', 'STYLE', 'NOSCRIPT', 'TEMPLATE'].includes(p.tagName)) return NodeFilter.FILTER_REJECT;
      return n.textContent.trim() ? NodeFilter.FILTER_ACCEPT : NodeFilter.FILTER_REJECT;
    },
  });
  for (let n = walker.nextNode(); n && out.length < 2000; n = walker.nextNode()) out.push(n.textContent.trim());
  return out;
})()`

func cdpBackend(id int64) cdp.BackendNodeID { return cdp.BackendNodeID(id) }
