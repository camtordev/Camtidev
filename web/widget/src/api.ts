// Questions go by POST; the answer comes back as Server-Sent Events in the same response (ADR-020).

export interface Locator {
  strategy: string;
  value: string;
  priority: number;
}

export interface Step {
  element: string;
  name: string;
  text: string;
  screen: string;
  route: string;
  locators: Locator[];
}

export interface Answer {
  kind: string;
  text: string;
  refs?: string[];
  steps?: Step[];
  // resume offers to continue a guide the client closed (CA-AGE-02.3).
  resume?: boolean;
}

// Position is where the client is while it follows a guide (HU-AGE-02).
export interface Position {
  path: string;
  index: number;
  abandoned?: boolean;
  resume?: boolean;
}

// Progress is the guide after a position: on track, a new route from the page, done or no route.
export interface Progress {
  status: "none" | "on_track" | "recomputed" | "done" | "no_route";
  steps?: Step[];
  index: number;
  text?: string;
}

export interface AgentEvent {
  type: "status" | "answer" | "error";
  message?: string;
  answer?: Answer;
}

export interface Selection {
  role: string;
  name: string;
  field?: string;
}

export interface Question {
  text: string;
  path: string;
  selection?: Selection;
}

// parseEvents splits an SSE buffer into complete events and the incomplete rest.
export function parseEvents(buffer: string): { events: AgentEvent[]; rest: string } {
  const events: AgentEvent[] = [];
  const blocks = buffer.split("\n\n");
  const rest = blocks.pop() ?? "";
  for (const block of blocks) {
    const data = block
      .split("\n")
      .filter((line) => line.startsWith("data: "))
      .map((line) => line.slice(6))
      .join("\n");
    if (!data) {
      continue;
    }
    try {
      events.push(JSON.parse(data) as AgentEvent);
    } catch {
      // A malformed event is skipped.
    }
  }
  return { events, rest };
}

// ask sends a question and calls onEvent for every event of the answer.
export async function ask(api: string, q: Question, onEvent: (e: AgentEvent) => void): Promise<void> {
  const resp = await fetch(api, {
    method: "POST",
    credentials: "same-origin",
    headers: { "Content-Type": "application/json", Accept: "text/event-stream" },
    body: JSON.stringify(q),
  });
  if (!resp.ok || !resp.body) {
    throw new Error("ask failed: " + resp.status);
  }
  const reader = resp.body.getReader();
  const decoder = new TextDecoder();
  let buffer = "";
  for (;;) {
    const { done, value } = await reader.read();
    if (done) {
      break;
    }
    buffer += decoder.decode(value, { stream: true });
    const parsed = parseEvents(buffer);
    buffer = parsed.rest;
    parsed.events.forEach(onEvent);
  }
  parseEvents(buffer + "\n\n").events.forEach(onEvent);
}

// track reports the page of a guide and returns the guide from there. keepalive lets the report of
// the last step finish when the click navigates away.
export async function track(path: string, p: Position): Promise<Progress> {
  const resp = await fetch(path, {
    method: "POST",
    credentials: "same-origin",
    keepalive: true,
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(p),
  });
  if (!resp.ok) {
    throw new Error("track failed: " + resp.status);
  }
  return (await resp.json()) as Progress;
}

// Roles lists the roles of the session and the current one.
export interface Roles {
  roles: string[];
  role: string;
}

async function post(path: string, body?: unknown): Promise<void> {
  const resp = await fetch(path, {
    method: "POST",
    credentials: "same-origin",
    headers: { "Content-Type": "application/json" },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  if (!resp.ok) {
    throw new Error("request failed: " + resp.status);
  }
}

// listRoles returns the roles a session can be viewed as.
export async function listRoles(path: string): Promise<Roles> {
  const resp = await fetch(path, { credentials: "same-origin" });
  if (!resp.ok) {
    throw new Error("roles failed: " + resp.status);
  }
  return (await resp.json()) as Roles;
}

// resetSession asks for a new session from the template.
export const resetSession = (path: string) => post(path);

// changeRole logs the session in again with another role.
export const changeRole = (path: string, role: string) => post(path, { role });
