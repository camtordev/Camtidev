import { driver, type Driver } from "driver.js";

import type { Step } from "./api";
import { locate } from "./locate";
import { load, save } from "./storage";

// A guide lives in sessionStorage so it continues on the next page after a navigation.
const KEY = "camtidev:guide";

export interface GuideState {
  steps: Step[];
  index: number;
}

export function loadGuide(): GuideState | null {
  const raw = load("session", KEY);
  if (!raw) {
    return null;
  }
  try {
    const g = JSON.parse(raw) as GuideState;
    return Array.isArray(g.steps) && g.index < g.steps.length ? g : null;
  } catch {
    return null;
  }
}

export function saveGuide(g: GuideState | null): void {
  save("session", KEY, g && g.index < g.steps.length ? JSON.stringify(g) : null);
}

export type StepResult = { found: true; element: Element } | { found: false };

// Highlighter shows one step at a time with Driver.js. When the element of the step is not on
// the page it highlights nothing (CA-AGE-01.3).
export class Highlighter {
  private d: Driver | null = null;
  private cleanup: (() => void) | null = null;

  constructor(
    private readonly doc: Document,
    private readonly host: Element,
    private readonly texts: { done: string },
  ) {}

  show(step: Step, label: string, onActed: () => void, onClose: () => void): StepResult {
    this.clear();
    const el = locate(this.doc, step.locators, this.host);
    if (!el) {
      return { found: false };
    }
    this.d = driver({
      allowClose: true,
      overlayOpacity: 0.35,
      showButtons: ["close"],
      doneBtnText: this.texts.done,
      onCloseClick: () => {
        this.clear();
        onClose();
      },
    });
    this.d.highlight({ element: el, popover: { title: step.name, description: step.text + " " + label } });
    // The step is done when the client acts on the element; a navigation then loads the next page.
    const acted = () => {
      this.clear();
      onActed();
    };
    el.addEventListener("click", acted, { capture: true, once: true });
    this.cleanup = () => el.removeEventListener("click", acted, { capture: true });
    return { found: true, element: el };
  }

  clear(): void {
    if (this.cleanup) {
      this.cleanup();
      this.cleanup = null;
    }
    if (this.d) {
      const d = this.d;
      this.d = null;
      d.destroy();
    }
  }
}
