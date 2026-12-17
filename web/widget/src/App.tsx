import { useEffect, useMemo, useRef, useState } from "preact/hooks";

import {
  ask,
  changeRole,
  listRoles,
  resetSession,
  track,
  type AgentEvent,
  type Answer,
  type Position,
  type Progress,
  type Roles,
  type Selection,
} from "./api";
import { fmt, type PageConfig } from "./config";
import { Highlighter, loadGuide, saveGuide, type GuideState } from "./guide";
import { describe } from "./locate";
import { renderMarkdown } from "./markdown";
import { load, save } from "./storage";
import { embedded, watchUse } from "./watch";

const MINIMIZED = "bunji:minimized";

interface Message {
  from: "user" | "agent";
  text: string;
  kind?: string;
  resume?: boolean;
}

interface Props {
  cfg: PageConfig;
  host: Element;
}

export function App({ cfg, host }: Props) {
  const t = (key: string) => cfg.texts[key] ?? key;
  const [minimized, setMinimized] = useState(load("local", MINIMIZED) === "1");
  const [messages, setMessages] = useState<Message[]>([]);
  const [text, setText] = useState("");
  const [busy, setBusy] = useState(false);
  const [status, setStatus] = useState("");
  const [selection, setSelection] = useState<Selection | null>(null);
  const [selecting, setSelecting] = useState(false);
  const [guide, setGuide] = useState<GuideState | null>(null);
  const [current, setCurrent] = useState("");
  const [missing, setMissing] = useState("");
  const [integration, setIntegration] = useState("");
  const [roles, setRoles] = useState<Roles | null>(null);
  const hl = useMemo(() => new Highlighter(document, host, { done: t("widget.done") }), []);
  const timer = useRef<number | undefined>(undefined);
  const input = useRef<HTMLInputElement>(null);

  const toggle = (value: boolean) => {
    setMinimized(value);
    save("local", MINIMIZED, value ? "1" : null);
  };

  const run = (g: GuideState | null) => {
    window.clearTimeout(timer.current);
    setGuide(g);
    saveGuide(g);
    if (!g || g.index >= g.steps.length) {
      hl.clear();
      setCurrent("");
      setMissing("");
      return;
    }
    const step = g.steps[g.index];
    const label = fmt(t("widget.step"), g.index + 1, g.steps.length);
    const res = hl.show(
      step,
      label,
      () => {
        const next = { steps: g.steps, index: g.index + 1 };
        saveGuide(next);
        if (next.index >= g.steps.length) {
          report({ path: window.location.pathname, index: next.index });
        }
        timer.current = window.setTimeout(() => run(next), 800);
      },
      () => {
        // Closing the guide abandons it; the agent offers to resume it on the next question.
        report({ path: window.location.pathname, index: g.index, abandoned: true });
        run(null);
      },
    );
    setCurrent(step.element);
    setMissing(res.found ? "" : fmt(t("widget.not_found"), step.name, step.route));
  };

  const say = (text: string, kind: string) => setMessages((m) => [...m, { from: "agent", text, kind }]);

  // report tells the replica where the client is; the guide on screen does not wait for it.
  const report = (p: Position) => {
    if (cfg.track) {
      track(cfg.track, p)
        .then((r) => r.text && say(r.text, "guide-" + r.status))
        .catch(() => undefined);
    }
  };

  // apply shows the guide the replica computed from the page (HU-AGE-02); without a guide on the
  // replica the widget keeps its own.
  const apply = (p: Progress, fallback: GuideState | null) => {
    if (p.text) {
      say(p.text, "guide-" + p.status);
    }
    if (p.status === "on_track" || p.status === "recomputed") {
      run(p.steps && p.steps.length > 0 ? { steps: p.steps, index: p.index } : null);
    } else {
      run(p.status === "none" ? fallback : null);
    }
  };

  const resume = () => {
    if (!cfg.track) {
      return;
    }
    track(cfg.track, { path: window.location.pathname, index: 0, resume: true })
      .then((p) => apply(p, null))
      .catch(() => say(t("widget.error"), "error"));
  };

  useEffect(() => {
    const g = loadGuide();
    if (g && cfg.track) {
      track(cfg.track, { path: window.location.pathname, index: g.index })
        .then((p) => apply(p, g))
        .catch(() => run(g));
    } else {
      run(g);
    }
    const list = cfg.integrations ?? [];
    const found = embedded(document, list);
    if (found.length > 0) {
      setIntegration(found[0].message);
    }
    watchUse(document, list, (n) => setIntegration(n.message));
    host.setAttribute("data-ready", "");
  }, []);

  const onEvent = (e: AgentEvent) => {
    if (e.type === "status") {
      setStatus(e.message ?? "");
    } else if (e.type === "answer" && e.answer) {
      const a: Answer = e.answer;
      setMessages((m) => [...m, { from: "agent", text: a.text, kind: a.kind, resume: a.resume }]);
      // A new guide replaces the current one; any other answer leaves the current guide on screen.
      if (a.steps && a.steps.length > 0) {
        run({ steps: a.steps, index: 0 });
      }
    } else if (e.type === "error") {
      setMessages((m) => [...m, { from: "agent", text: e.message ?? t("widget.error"), kind: "error" }]);
    }
  };

  const submit = async (ev: Event) => {
    ev.preventDefault();
    const q = (input.current?.value ?? text).trim();
    if (!q || busy) {
      return;
    }
    setMessages((m) => [...m, { from: "user", text: q }]);
    setText("");
    setBusy(true);
    try {
      await ask(cfg.api, { text: q, path: window.location.pathname, selection: selection ?? undefined }, onEvent);
    } catch {
      setMessages((m) => [...m, { from: "agent", text: t("widget.error"), kind: "error" }]);
    } finally {
      setBusy(false);
      setStatus("");
      setSelection(null);
    }
  };

  const startSelect = () => {
    setSelecting(true);
    const pick = (ev: MouseEvent) => {
      const target = ev.target as Element | null;
      setSelecting(false);
      if (!target || host.contains(target)) {
        return;
      }
      ev.preventDefault();
      ev.stopPropagation();
      setSelection(describe(target));
    };
    document.addEventListener("click", pick, { capture: true, once: true });
  };

  useEffect(() => {
    if (cfg.session) {
      listRoles(cfg.session.roles).then(setRoles).catch(() => setRoles(null));
    }
  }, []);

  const home = () => window.location.assign(cfg.api.slice(0, cfg.api.indexOf("/__bunji/")) + "/");

  const reset = async () => {
    if (!cfg.session) {
      return;
    }
    try {
      await resetSession(cfg.session.reset);
      home();
    } catch {
      setMessages((m) => [...m, { from: "agent", text: t("widget.error"), kind: "error" }]);
    }
  };

  const pickRole = async (role: string) => {
    if (!cfg.session) {
      return;
    }
    try {
      await changeRole(cfg.session.role, role);
      home();
    } catch {
      setMessages((m) => [...m, { from: "agent", text: t("widget.error"), kind: "error" }]);
    }
  };

  return (
    <div class="ctd-root" lang={cfg.lang}>
      <div class="ctd-banner" role="status" data-ctd="banner">
        {cfg.banner}
      </div>
      {cfg.notice && (
        <div class={"ctd-notice ctd-notice-" + cfg.notice.kind} role="note" data-ctd="notice">
          <strong>{cfg.notice.label}</strong>
          {cfg.notice.message ? " " + cfg.notice.message : ""}
        </div>
      )}
      {integration && (
        <div class="ctd-integration" role="alert" data-ctd="integration">
          {integration}
          <button type="button" class="ctd-x" aria-label={t("widget.close")} onClick={() => setIntegration("")}>
            ×
          </button>
        </div>
      )}
      {minimized ? (
        <button type="button" class="ctd-open" data-ctd="open" aria-label={t("widget.open")} onClick={() => toggle(false)}>
          {t("widget.title")}
        </button>
      ) : (
        <section class="ctd-panel" aria-label={t("widget.title")} data-ctd="panel">
          <header class="ctd-head">
            <h2>{t("widget.title")}</h2>
            {roles && roles.roles.length > 1 && (
              <label class="ctd-role">
                {t("widget.role")}{" "}
                <select data-ctd="role" value={roles.role} onChange={(e) => pickRole((e.target as HTMLSelectElement).value)}>
                  {roles.roles.map((r) => (
                    <option key={r} value={r}>
                      {r}
                    </option>
                  ))}
                </select>
              </label>
            )}
            {cfg.session && (
              <button type="button" class="ctd-reset" data-ctd="reset" onClick={reset}>
                {t("widget.reset")}
              </button>
            )}
            <button type="button" class="ctd-x" data-ctd="minimize" aria-label={t("widget.minimize")} onClick={() => toggle(true)}>
              –
            </button>
          </header>
          <div class="ctd-log" aria-live="polite">
            {messages.map((m, i) =>
              m.from === "user" ? (
                <p key={i} class="ctd-user">
                  {m.text}
                </p>
              ) : (
                <div key={i}>
                  <div class={"ctd-agent ctd-" + m.kind} data-ctd="answer" data-kind={m.kind}
                    dangerouslySetInnerHTML={{ __html: renderMarkdown(m.text) }} />
                  {m.resume && cfg.track && (
                    <button type="button" class="ctd-resume" data-ctd="resume" onClick={resume}>
                      {t("widget.resume")}
                    </button>
                  )}
                </div>
              ),
            )}
            {busy && status && <p class="ctd-status">{status}</p>}
          </div>
          {guide && (
            <ol class="ctd-steps" data-ctd="steps">
              {guide.steps.map((s, i) => (
                <li key={i} class={i === guide.index ? "ctd-current" : i < guide.index ? "ctd-done" : ""}
                  data-step-element={i === guide.index ? current : undefined}>
                  {s.text}
                </li>
              ))}
            </ol>
          )}
          {missing && (
            <p class="ctd-missing" role="alert" data-ctd="step-missing">
              {missing}
            </p>
          )}
          {selection && <p class="ctd-selected">{fmt(t("widget.selected"), selection.name || selection.role)}</p>}
          <form class="ctd-form" onSubmit={submit}>
            <input ref={input} type="text" data-ctd="input" aria-label={t("widget.placeholder")} placeholder={t("widget.placeholder")}
              value={text} maxLength={500} onInput={(e) => setText((e.target as HTMLInputElement).value)} />
            <button type="button" data-ctd="select" aria-pressed={selecting} onClick={startSelect}>
              {t("widget.select")}
            </button>
            <button type="submit" data-ctd="send" disabled={busy}>
              {t("widget.send")}
            </button>
          </form>
        </section>
      )}
    </div>
  );
}
