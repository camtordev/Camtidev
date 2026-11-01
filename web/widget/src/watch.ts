import type { IntegrationNotice } from "./config";

// Tells when the client uses a simulated or unavailable integration: a link, a form or an
// embedded resource towards its host (CA-REP-07.2).

function hostOf(raw: string | null, base: string): string {
  if (!raw) {
    return "";
  }
  try {
    return new URL(raw, base).host.toLowerCase();
  } catch {
    return "";
  }
}

function matchHost(host: string, list: IntegrationNotice[]): IntegrationNotice | null {
  return list.find((n) => host === n.host.toLowerCase() || host.endsWith("." + n.host.toLowerCase())) ?? null;
}

// embedded returns the notices of integrations the page already loads (scripts, iframes, images).
export function embedded(doc: Document, list: IntegrationNotice[]): IntegrationNotice[] {
  const found = new Set<IntegrationNotice>();
  for (const el of Array.from(doc.querySelectorAll("script[src], iframe[src], img[src]"))) {
    const n = matchHost(hostOf(el.getAttribute("src"), doc.baseURI), list);
    if (n) {
      found.add(n);
    }
  }
  return Array.from(found);
}

// watchUse calls onUse when the client follows a link or submits a form towards an integration.
export function watchUse(doc: Document, list: IntegrationNotice[], onUse: (n: IntegrationNotice) => void): void {
  if (list.length === 0) {
    return;
  }
  doc.addEventListener(
    "click",
    (ev) => {
      const a = (ev.target as Element | null)?.closest?.("a[href]");
      const n = a ? matchHost(hostOf(a.getAttribute("href"), doc.baseURI), list) : null;
      if (n) {
        onUse(n);
      }
    },
    true,
  );
  doc.addEventListener(
    "submit",
    (ev) => {
      const form = ev.target as HTMLFormElement | null;
      const n = form ? matchHost(hostOf(form.getAttribute("action"), doc.baseURI), list) : null;
      if (n) {
        onUse(n);
      }
    },
    true,
  );
}
