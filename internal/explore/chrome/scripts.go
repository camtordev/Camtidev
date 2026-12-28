package chrome

import "github.com/chromedp/cdproto/cdp"

// An id that looks generated (a UUID, a long hexadecimal or decimal run, as Vue and React components give their
// inputs on every render) is never part of a selector: the selector must find the same element on the next visit.
// A control without a name attribute (a v-model input) gets its field name from its label, aria-label or
// placeholder: "First name:" is first_name. The property that a framework binds to it, when the page says it, is surer.

// selectorScript defines path, the CSS selector of an element: the id when it is unique and not a generated one, else a
// path of nth-of-type steps from the closest ancestor with an id.
const selectorScript = `  const esc = (s) => (window.CSS && CSS.escape) ? CSS.escape(s) : s;
  const unique = (s) => { try { return document.querySelectorAll(s).length === 1; } catch (e) { return false; } };
  const generated = /[0-9a-f]{8}-[0-9a-f]{4}-|[0-9a-f]{12,}|[0-9]{4,}/i;
  const stableId = (n) => n.id && !generated.test(n.id) && unique('#' + esc(n.id));
  const path = (n) => {
    if (stableId(n)) return '#' + esc(n.id);
    const parts = [];
    for (let cur = n; cur && cur.nodeType === 1 && cur !== document.documentElement; cur = cur.parentElement) {
      if (stableId(cur)) { parts.unshift('#' + esc(cur.id)); break; }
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
`

// describeScript runs on an element and returns its tag, type, link, field, form, label, rules and
// a CSS selector: the id when unique, the name of a form control when unique, else a path of
// nth-of-type steps from the closest ancestor with an id.
const describeScript = `function () {
  const el = this;
` + selectorScript + `  const tag = el.tagName.toLowerCase();
  let selector = path(el);
  const name = el.getAttribute('name') || '';
  if (!stableId(el) && name) {
    const byName = tag + '[name="' + esc(name) + '"]';
    if (unique(byName)) selector = byName;
  }
  const form = el.form || el.closest('form');
  // A label next to a control that nothing joins to it, such as one for an id that is not there, is of the only control
  // around it: that is how a person reads it, and its "for" is how the author calls the field.
  const strayLabel = () => {
    const holds = 'input:not([type=hidden]):not([type=submit]):not([type=button]), select, textarea';
    for (let box = el.parentElement, up = 0; box && up < 3 && box.tagName !== 'FORM'; box = box.parentElement, up++) {
      if (box.querySelectorAll(holds).length !== 1) return null;
      const near = box.querySelectorAll('label');
      if (near.length) return near.length === 1 && !near[0].control ? near[0] : null;
    }
    return null;
  };
  const stray = el.labels && !el.labels.length && el.matches('input, select, textarea') ? strayLabel() : null;
  const called = stray && /^[A-Za-z][\w-]*$/.test(stray.htmlFor) &&
    unique('label[for="' + stray.htmlFor + '"]') ? stray.htmlFor : ''; // the same one twice names no field
  const labels = Array.from(stray ? [stray] : el.labels || []).map((l) => l.textContent.trim()).join(' ');
  const typed = tag === 'input' || tag === 'button';
  const toggle = (el.getAttribute('data-bs-toggle') || el.getAttribute('data-toggle') || '').toLowerCase();
  let popup = (el.getAttribute('aria-haspopup') || '').toLowerCase();
  if (popup === 'false') popup = '';
  if (!popup && toggle === 'modal') popup = 'dialog';
  if (!popup && toggle === 'dropdown') popup = 'menu';
  if (!popup && ['collapse', 'tab', 'pill', 'offcanvas'].includes(toggle)) popup = 'true';
  // An <a> that goes nowhere is a button: it opens the list next to it, as the menus of most templates do.
  const inert = tag === 'a' && /^\s*(#?|javascript:.*)$/i.test(el.getAttribute('href') || '');
  const list = inert && el.nextElementSibling;
  if (!popup && list && list.querySelector('a[href]') && !list.getClientRects().length) popup = 'menu';
  if (!popup && el.hasAttribute('aria-controls') && el.hasAttribute('aria-expanded')) popup = 'true';
  const shown = (n) => n && n.getClientRects().length > 0;
  const textOf = (ids) => (ids || '').split(/\s+/).filter(Boolean).map((id) => document.getElementById(id))
    .filter(shown).map((n) => n.textContent.trim().replace(/\s+/g, ' ')).filter(Boolean).join(' ');
  // A button with the role of a switch or a checkbox holds a yes or no, as the ones of Filament and Radix.
  const switches = tag === 'button' && ['switch', 'checkbox'].includes(el.getAttribute('role'));
  const control = ['input', 'select', 'textarea'].includes(tag);
  const slug = (s) => (s || '').normalize('NFD').replace(/[\u0300-\u036f]/g, '').toLowerCase()
    .replace(/[^a-z0-9]+/g, '_').replace(/^_+|_+$/g, '').slice(0, 60);
  // The property that a framework binds to a control is its name in the code: wire:model.live="form.email" is email.
  const binding = control && Array.from(el.attributes)
    .find((a) => /^(wire:model|x-model|v-model|ng-model|formcontrolname)(\.|$)/i.test(a.name));
  const property = binding ? binding.value.trim() : '';
  const bound = /^[\w$]+(\.[\w$]+)*$/.test(property) ? property.split('.').pop() : '';
  // The component of the server that has the control, as Livewire writes it in the page.
  let component = '';
  const owner = control && el.closest('[wire\\:snapshot], [wire\\:initial-data]');
  if (owner) try {
    const data = JSON.parse(owner.getAttribute('wire:snapshot') || owner.getAttribute('wire:initial-data'));
    component = String((data.memo || data.fingerprint).name || '');
  } catch (e) { component = ''; }
  // The libraries of components that keep the form in the server write the path of a field as its id: data.supplier_id.
  const dotted = (control || switches) && /^[\w$-]+(\.[\w$-]+)+$/.test(el.id) ? el.id.split('.').pop() : '';
  // The id that says the same as the label is how the author writes the field: firstName for "First name".
  const same = (a, b) => a.length > 1 && b.length > 1 && (a.startsWith(b) || b.startsWith(a));
  const plain = (s) => slug(s).replace(/_/g, '');
  const own = control && /^[A-Za-z][\w-]*$/.test(el.id) && !generated.test(el.id) && same(plain(el.id), plain(labels))
    ? el.id : '';
  const field = name || dotted || bound || own || called || (control ? slug(labels) ||
    slug(el.getAttribute('aria-label')) ||
    slug(el.getAttribute('placeholder')) : '');
  let message = '';
  if (control) {
    message = textOf(el.getAttribute('aria-errormessage')) || textOf(el.getAttribute('aria-describedby'));
    if (!message) {
      // The message next to the field: an alert, or an element whose class names an error (.form-error of Inertia,
      // .invalid-feedback of Bootstrap, .help-block of Bootstrap 3, .errorlist of Django), never a control or a label,
      // nor the wrapper of one, which may carry an error class too (.field_with_errors of Rails).
      const box = el.parentElement;
      const near = box && Array.from(box.querySelectorAll('[role=alert], [class*=error], [class*=invalid], .errors, ' +
        '.has-error .help-block'))
        .find((n) => n !== el && !['INPUT', 'SELECT', 'TEXTAREA', 'LABEL', 'BUTTON'].includes(n.tagName) &&
          !n.querySelector('input, select, textarea, label') && shown(n) && n.textContent.trim());
      if (near) message = near.textContent.trim().replace(/\s+/g, ' ');
    }
  }
  // The controls of a group: the radio buttons, or the checkboxes, that share a name in the same form. One alone is no
  // group. The text of each is the one the user reads: its label or, without one, the text that follows it.
  const labelOf = (n) => Array.from(n.labels || []).map((l) => l.textContent).join(' ') ||
    (n.getAttribute('aria-labelledby') || '').split(/\s+/).filter(Boolean).map((id) => document.getElementById(id))
      .filter(Boolean).map((l) => l.textContent).join(' ') || n.getAttribute('aria-label') ||
    (n.nextSibling && n.nextSibling.nodeType === Node.TEXT_NODE ? n.nextSibling.textContent : '');
  const group = tag === 'input' && ['radio', 'checkbox'].includes(el.type) && name
    ? Array.from(document.querySelectorAll('input[type=' + el.type + ']'))
      .filter((n) => n.getAttribute('name') === name && n.form === el.form) : [];
  const choices = tag === 'select' ? Array.from(el.options) : group.length > 1 ? group : [];
  const choiceText = tag === 'select' ? (o) => o.textContent : labelOf;
  // The address and the hidden values of a GET form, to know the same form on another page. The value of a token
  // changes on every page and is left out.
  let query = '';
  if (form && typed && ['submit', 'image'].includes(el.type)) try {
    const action = el.getAttribute('formaction') || form.getAttribute('action');
    const method = el.getAttribute('formmethod') || form.getAttribute('method') || 'get';
    if (action && method.toLowerCase() === 'get') {
      const sent = Array.from(form.elements).filter((n) => n.type === 'hidden' && n.name)
        .map((n) => [n.name, /token|csrf|nonce/i.test(n.name) ? '' : n.value]);
      query = JSON.stringify([new URL(action, document.baseURI).href, sent]);
    }
  } catch (e) { query = ''; } // an address that is not one
  // Where a field goes when its form is sent, with the method that Laravel, Rails and Express read from a hidden field.
  let sends = '';
  if (form && (typed || control) && el.name) try {
    const spoofed = form.querySelector('input[type=hidden][name=_method]');
    const method = (spoofed && spoofed.value) || form.getAttribute('method') || '';
    if (method) sends = method.toUpperCase() + ' ' + new URL(form.getAttribute('action') || '', document.baseURI).href;
  } catch (e) { sends = ''; }
  return {
    component: component, sends: sends, query: query, message: message,
    validation: (control && el.validity && !el.validity.valid) ? el.validationMessage : '',
    min: control ? (el.getAttribute('min') || '') : '', max: control ? (el.getAttribute('max') || '') : '',
    minLength: (control && el.minLength > 0) ? el.minLength : 0,
    pattern: control ? (el.getAttribute('pattern') || '') : '',
    tag: switches && field ? 'input' : tag,
    type: switches && field ? 'checkbox' : typed ? String(el.type || '').toLowerCase() : '',
    href: (tag === 'a' && !inert && typeof el.href === 'string') ? el.href : '',
    guessed: !!field && !name && !dotted && !bound,
    field: field, form: form ? path(form) : '', label: labels.replace(/\s+/g, ' '),
    required: !!el.required, maxLength: el.maxLength > 0 ? el.maxLength : 0, selector: selector, popup: popup,
    // A long list is data of the system (every customer), not something to say about the field.
    options: choices.length <= 30 ? choices.filter((o) => o.value && !o.disabled)
      .map((o) => choiceText(o).trim().replace(/\s+/g, ' ').slice(0, 80)).filter(Boolean) : [],
    values: choices.length <= 30 ? choices.filter((o) => o.value && !o.disabled).map((o) => o.value) : [],
    accept: control ? (el.getAttribute('accept') || '') : '',
    confirms: tag === 'a' && (['data-confirm', 'data-turbo-confirm', 'wire:confirm', 'hx-confirm']
      .some((n) => el.hasAttribute(n)) || /\bconfirm\s*\(/.test(el.getAttribute('onclick') || '')),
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

// langScript returns the language of the document.
const langScript = `document.documentElement.lang || ''`

// hiddenLinksScript lists, at most 200, the links of the document that are not rendered: the items of a dropdown
// whose script did not load stay display:none and out of the accessibility tree. Each one says the element that opens
// its list, when the page declares it: the toggle of Bootstrap, the one that names the list or the one before it.
const hiddenLinksScript = `(() => {
` + selectorScript + `
  const shown = (n) => n.checkVisibility ? n.checkVisibility({visibilityProperty: true}) : n.offsetParent !== null;
  const opener = (a) => {
    for (let box = a.parentElement; box && box !== document.body; box = box.parentElement) {
      if (shown(box)) return '';
      const id = box.id ? esc(box.id) : '';
      const by = box.getAttribute('aria-labelledby');
      const found = [by && document.getElementById(by), id && document.querySelector('[data-bs-target="#' + id +
        '"], [data-target="#' + id + '"], [aria-controls="' + id + '"], a[href="#' + id + '"]'),
        box.previousElementSibling].find((n) => n && shown(n) && (n.matches('a, button, [role=button]') ||
        n.hasAttribute('data-toggle') || n.hasAttribute('data-bs-toggle')));
      if (found) return path(found);
    }
    return '';
  };
  const out = [], seen = new Set();
  for (const a of document.querySelectorAll('a[href]')) {
    if (shown(a) || seen.has(a.href) || out.length >= 200) continue;
    seen.add(a.href);
    out.push({href: a.href, text: (a.textContent || '').trim().replace(/\s+/g, ' ').slice(0, 120), selector: path(a),
      opener: opener(a)});
  }
  return out;
})()`

// setValueScript sets the value of a field through the native setter of its prototype and announces it with input
// and change events, so a framework that controls the field (Vue, React) takes the new value. It returns whether
// the field ends with exactly that value. %s is the JSON selector and %s the JSON value.
const setValueScript = `((sel, value) => {
  const el = document.querySelector(sel);
  if (!el) return false;
  const proto = el instanceof HTMLTextAreaElement ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype;
  Object.getOwnPropertyDescriptor(proto, 'value').set.call(el, value);
  el.dispatchEvent(new Event('input', { bubbles: true }));
  el.dispatchEvent(new Event('change', { bubbles: true }));
  return el.value === value;
})(%s, %s)`

// chooseScript chooses the option of a select with a value or a text or, when it has none like that, keeps the one that
// is chosen or takes the first that says something, as a person who only wants to go on. It returns whether the field
// is a select. %s is the JSON selector and %s the JSON value.
const chooseScript = `((sel, value) => {
  const el = document.querySelector(sel);
  if (!(el instanceof HTMLSelectElement)) return false;
  const usable = [...el.options].filter(o => !o.disabled && o.value !== '');
  const option = usable.find(o => value !== '' && (o.value === value || o.text.trim() === value)) ||
    usable.find(o => o.selected) || usable[0];
  if (!option) return true;
  Object.getOwnPropertyDescriptor(HTMLSelectElement.prototype, 'value').set.call(el, option.value);
  el.dispatchEvent(new Event('input', { bubbles: true }));
  el.dispatchEvent(new Event('change', { bubbles: true }));
  return true;
})(%s, %s)`

// valueIsScript reports whether the field holds exactly the value. %s is the JSON selector and %s the JSON value.
const valueIsScript = `((sel, value) => {
  const el = document.querySelector(sel);
  return !!el && el.value === value;
})(%s, %s)`

// probeScript writes each value into its field, bypassing maxlength and the keyboard, and turns off
// the browser validation of the form of the submit element, so the server validation is what is
// probed (HU-EXP-03). %s is the JSON list of {selector, value} and %s the submit selector.
const probeScript = `((fills, submit) => {
  for (const f of fills) {
    const el = document.querySelector(f.selector);
    if (!el) continue;
    el.value = f.value;
    el.dispatchEvent(new Event('input', { bubbles: true }));
    el.dispatchEvent(new Event('change', { bubbles: true }));
  }
  const btn = document.querySelector(submit);
  const form = btn && (btn.form || btn.closest('form'));
  if (form) form.noValidate = true;
  return !!btn;
})(%s, %s)`

func cdpBackend(id int64) cdp.BackendNodeID { return cdp.BackendNodeID(id) }

// hiddenControlsScript describes the named controls of a visible form that are not rendered, or that are hidden from
// who cannot see the page, as the one behind the lists of Material UI and Radix. The hidden inputs of the application
// (type=hidden, such as a token) are not controls of the user, except the one where the editor of Rails (Trix) writes
// its text.
const hiddenControlsScript = `(() => {
  const describe = ` + describeScript + `;
  const shown = (n) => n.getClientRects().length > 0;
  return Array.from(document.querySelectorAll('form input, form select, form textarea'))
    .filter((el) => (el.name || /^[\w$-]+(\.[\w$-]+)+$/.test(el.id)) && !el.disabled &&
      (!shown(el) || el.closest('[aria-hidden=true]')) && el.form && shown(el.form) &&
      !['hidden', 'submit', 'button', 'reset', 'image'].includes(el.type))
    .slice(0, 100).map((el) => describe.call(el))
    .concat(Array.from(document.querySelectorAll('trix-editor[input]')).filter(shown)
      .map((el) => document.getElementById(el.getAttribute('input'))).filter((el) => el && el.name)
      .map((el) => Object.assign(describe.call(el), {tag: 'textarea', type: ''})));
})()`

// isHTMLScript tells a page of the system from the viewer that Chrome puts around JSON or plain text, whose controls
// ("Pretty-print") are not of the system.
const isHTMLScript = `/html/.test(document.contentType)`
