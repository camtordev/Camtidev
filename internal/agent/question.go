package agent

import "github.com/camtordev/bunji/internal/model"

// Question is what the client asks, with where the client is.
type Question struct {
	// Text is the question as written.
	Text string `json:"text"`
	// Path is the path of the page the client is on, for example /clientes/7.
	Path string `json:"path"`
	// Selection is the element the client selected on the page, if any (CA-AGE-03.2).
	Selection *Selection `json:"selection,omitempty"`
	// Session is the client session, set by the replica and never read from the client; it keys the
	// conversation memory (HU-AGE-09) and the usage records (CA-OBS-01.2).
	Session string `json:"-"`
	// Role is the role of the session when the replica knows it; empty uses the role of the agent.
	Role string `json:"-"`
}

// Selection describes an element selected in the page by its accessible role and name, plus the
// name attribute when it is a form control.
type Selection struct {
	Role  string `json:"role"`
	Name  string `json:"name"`
	Field string `json:"field,omitempty"`
}

// EventType is the type of an event of an answer.
type EventType string

// Event types.
const (
	// EventStatus tells the client that the answer is in progress.
	EventStatus EventType = "status"
	// EventAnswer carries the final answer.
	EventAnswer EventType = "answer"
	// EventError tells the client that no answer could be produced.
	EventError EventType = "error"
)

// Event is one event of the answer flow, sent to the widget as a Server-Sent Event.
type Event struct {
	Type    EventType `json:"type"`
	Message string    `json:"message,omitempty"`
	Answer  *Answer   `json:"answer,omitempty"`
}

// Kind is the kind of an answer.
type Kind string

// Answer kinds.
const (
	// KindGuide is a step-by-step guide (HU-AGE-01).
	KindGuide Kind = "guide"
	// KindExplain explains a screen, field or element (HU-AGE-03).
	KindExplain Kind = "explain"
	// KindUnknown is an abstention: the model has no evidence for an answer (HU-AGE-04).
	KindUnknown Kind = "unknown"
	// KindRefuse refuses to reveal keys, configuration or instructions (CA-AGE-08.2).
	KindRefuse Kind = "refuse"
	// KindOutOfScope tells that the agent only answers about the system (CA-AGE-08.3).
	KindOutOfScope Kind = "out_of_scope"
	// KindNoRoute tells that no path of the role leads to the requested place.
	KindNoRoute Kind = "no_route"
	// KindUnavailable tells that the agent is not available (no API key).
	KindUnavailable Kind = "unavailable"
	// KindHidden tells that the screen asked about is not available, without describing it (CA-AGE-05.1).
	KindHidden Kind = "hidden"
	// KindLimit tells that a usage limit was reached (CA-AGE-07.1).
	KindLimit Kind = "limit"
)

// Answer is a verified answer. Text is Markdown that the widget renders sanitized (HU-AGE-10).
type Answer struct {
	Kind Kind   `json:"kind"`
	Text string `json:"text"`
	// Refs are the model IDs that back the text.
	Refs []string `json:"refs,omitempty"`
	// Steps are the steps of a guide, in order.
	Steps []Step `json:"steps,omitempty"`
	// Resume offers to continue the guide the client closed (CA-AGE-02.3).
	Resume bool `json:"resume,omitempty"`
	// target is the screen or state a guide leads to.
	target string
}

// Step is one step of a guide: the element of the model to act on, with its locators.
type Step struct {
	Element  string          `json:"element"`
	Name     string          `json:"name"`
	Text     string          `json:"text"`
	Screen   string          `json:"screen"`
	Route    string          `json:"route"`
	Locators []model.Locator `json:"locators"`
}
