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
