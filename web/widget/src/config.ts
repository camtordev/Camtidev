// Page configuration injected by the replica server as inert JSON (see internal/replica/inject.go).

export interface Notice {
  kind: string;
  label: string;
  message?: string;
}

export interface IntegrationNotice {
  host: string;
  message: string;
}

export interface PageConfig {
  lang: string;
  api: string;
  banner: string;
  notice?: Notice;
  integrations?: IntegrationNotice[];
  texts: Record<string, string>;
}

// readConfig returns the configuration of the page, or null when the page has none.
export function readConfig(doc: Document): PageConfig | null {
  const el = doc.getElementById("camtidev-config");
  if (!el || !el.textContent) {
    return null;
  }
  try {
    return JSON.parse(el.textContent) as PageConfig;
  } catch {
    return null;
  }
}

// fmt replaces the %s and %d verbs of a translated text in order, as Go's fmt does for them.
export function fmt(text: string, ...args: Array<string | number>): string {
  let i = 0;
  return text.replace(/%[sd]/g, (verb) => (i < args.length ? String(args[i++]) : verb));
}
