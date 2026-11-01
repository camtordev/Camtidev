// Small wrappers over the browser storage that never throw: private modes may forbid it.

export function load(store: "local" | "session", key: string): string | null {
  try {
    return (store === "local" ? window.localStorage : window.sessionStorage).getItem(key);
  } catch {
    return null;
  }
}

export function save(store: "local" | "session", key: string, value: string | null): void {
  try {
    const s = store === "local" ? window.localStorage : window.sessionStorage;
    if (value === null) {
      s.removeItem(key);
    } else {
      s.setItem(key, value);
    }
  } catch {
    // Storage unavailable: the state only lives on this page.
  }
}
