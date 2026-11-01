import type { Locator, Selection } from "./api";

// Finds in the page the element of a model locator: role and accessible name, label or CSS
// selector, by priority. Elements of the widget itself are never returned.

const IMPLICIT: Record<string, string> = {
  link: "a[href]",
  button: "button, input[type=submit], input[type=button], input[type=reset]",
  textbox:
    "input:not([type]), input[type=text], input[type=email], input[type=tel], input[type=url], " +
    "input[type=search], input[type=password], input[type=number], textarea",
  combobox: "select",
  checkbox: "input[type=checkbox]",
  radio: "input[type=radio]",
};

function clean(s: string | null | undefined): string {
  return (s ?? "").replace(/\s+/g, " ").trim();
}

function labelOf(el: Element): string {
  const doc = el.ownerDocument;
  const id = el.getAttribute("id");
  if (id) {
    const label = doc.querySelector(`label[for="${CSS.escape(id)}"]`);
    if (label) {
      return clean(label.textContent);
    }
  }
  const wrapping = el.closest("label");
  return wrapping ? clean(wrapping.textContent) : "";
}

// accessibleName approximates the accessible name the browser computes for common elements.
export function accessibleName(el: Element): string {
  const aria = clean(el.getAttribute("aria-label"));
  if (aria) {
    return aria;
  }
  const by = el.getAttribute("aria-labelledby");
  if (by) {
    const text = by
      .split(/\s+/)
      .map((id) => clean(el.ownerDocument.getElementById(id)?.textContent))
      .join(" ");
    if (clean(text)) {
      return clean(text);
    }
  }
  const tag = el.tagName.toLowerCase();
  if (tag === "input" || tag === "select" || tag === "textarea") {
    const type = (el.getAttribute("type") ?? "").toLowerCase();
    if (type === "submit" || type === "button" || type === "reset") {
      return clean((el as HTMLInputElement).value);
    }
    return labelOf(el) || clean(el.getAttribute("placeholder")) || clean(el.getAttribute("title"));
  }
  return clean(el.textContent) || clean(el.getAttribute("title"));
}

// roleOf returns the explicit role, or the implicit role of the element.
export function roleOf(el: Element): string {
  const explicit = clean(el.getAttribute("role"));
  if (explicit) {
    return explicit.split(" ")[0];
  }
  for (const [role, selector] of Object.entries(IMPLICIT)) {
    if (el.matches(selector)) {
      return role;
    }
  }
  return el.tagName.toLowerCase();
}

function visible(el: Element): boolean {
  return el.isConnected && el.getClientRects().length > 0;
}

function usable(el: Element, host: Element | null): boolean {
  return visible(el) && !(host && host.contains(el));
}

function byRole(doc: Document, value: string, host: Element | null): Element | null {
  const sp = value.indexOf(" ");
  if (sp < 0) {
    return null;
  }
  const role = value.slice(0, sp);
  let name = "";
  try {
    name = JSON.parse(value.slice(sp + 1)) as string;
  } catch {
    return null;
  }
  const selector = [`[role="${CSS.escape(role)}"]`, IMPLICIT[role]].filter(Boolean).join(", ");
  for (const el of Array.from(doc.querySelectorAll(selector))) {
    if (roleOf(el) === role && accessibleName(el) === name && usable(el, host)) {
      return el;
    }
  }
  return null;
}

function byLabel(doc: Document, value: string, host: Element | null): Element | null {
  for (const label of Array.from(doc.querySelectorAll("label"))) {
    if (clean(label.textContent) !== value) {
      continue;
    }
    const control = label.htmlFor ? doc.getElementById(label.htmlFor) : label.querySelector("input, select, textarea");
    if (control && usable(control, host)) {
      return control;
    }
  }
  return null;
}

function byCSS(doc: Document, value: string, host: Element | null): Element | null {
  try {
    const el = doc.querySelector(value);
    return el && usable(el, host) ? el : null;
  } catch {
    return null;
  }
}

// locate tries every locator by priority and returns the first visible match, or null.
export function locate(doc: Document, locators: Locator[], host: Element | null): Element | null {
  const sorted = [...locators].sort((a, b) => a.priority - b.priority);
  for (const loc of sorted) {
    let el: Element | null = null;
    if (loc.strategy === "role") {
      el = byRole(doc, loc.value, host);
    } else if (loc.strategy === "label") {
      el = byLabel(doc, loc.value, host);
    } else if (loc.strategy === "css") {
      el = byCSS(doc, loc.value, host);
    }
    if (el) {
      return el;
    }
  }
  return null;
}

// describe turns an element selected by the client into what the agent receives (CA-AGE-03.2).
export function describe(el: Element): Selection {
  const sel: Selection = { role: roleOf(el), name: accessibleName(el) };
  const field = el.getAttribute("name");
  if (field && /^(input|select|textarea)$/i.test(el.tagName)) {
    sel.field = field;
  }
  return sel;
}
