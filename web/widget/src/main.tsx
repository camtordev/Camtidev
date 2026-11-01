import { render } from "preact";

import { App } from "./App";
import { readConfig } from "./config";
import "./widget.css";

// The widget is injected by the replica server into every HTML page (CA-REP-08.1). It renders in
// an open shadow root, so the styles of the page and of the widget never mix (CA-REP-08.2).
function mount(): void {
  const cfg = readConfig(document);
  if (!cfg || document.getElementById("camtidev-root")) {
    return;
  }
  const host = document.createElement("div");
  host.id = "camtidev-root";
  const shadow = host.attachShadow({ mode: "open" });
  const css = document.querySelector('link[data-camtidev][rel="stylesheet"]');
  const link = document.createElement("link");
  link.rel = "stylesheet";
  link.href = css?.getAttribute("href") ?? "/__camtidev/widget.css";
  shadow.appendChild(link);
  const root = document.createElement("div");
  shadow.appendChild(root);
  document.body.appendChild(host);
  render(<App cfg={cfg} host={host} />, root);
}

try {
  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", mount, { once: true });
  } else {
    mount();
  }
} catch {
  // The widget never breaks the page.
}
