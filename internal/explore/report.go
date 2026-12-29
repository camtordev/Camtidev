package explore

import (
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/camtordev/bunji/internal/model"
)

// ProblemKind is a kind of technical failure (CA-EXP-05.1).
type ProblemKind string

// Kinds of technical failure.
const (
	ProblemServerError   ProblemKind = "server_error"   // ProblemServerError is a 5xx main response.
	ProblemJSError       ProblemKind = "js_error"       // ProblemJSError is an uncaught JavaScript error.
	ProblemFailedRequest ProblemKind = "failed_request" // ProblemFailedRequest is a failed request.
	ProblemBlank         ProblemKind = "blank"          // ProblemBlank is an empty screen after the load.
	ProblemTimeout       ProblemKind = "timeout"        // ProblemTimeout is a load beyond the limit.
)

// RouteStatus is the result of a route after the exploration.
type RouteStatus string

// Route statuses: "funcional", "con errores" and "inaccesible" of the specification.
const (
	// StatusFunctional is a route without technical failures (CA-EXP-05.3).
	StatusFunctional RouteStatus = "functional"
	// StatusError is a route with a technical failure, with its evidence (CA-EXP-05.1).
	StatusError RouteStatus = "error"
	// StatusUnreachable is a declared route that no link of the interface reaches (CA-EXP-05.2).
	StatusUnreachable RouteStatus = "unreachable"
)

// Access is the result of visiting a route with a role.
type Access string

// Access values.
const (
	// AccessAllowed means the route answered for the role.
	AccessAllowed Access = "allowed"
	// AccessDenied means 401, 403, 404 or a redirect to the login form.
	AccessDenied Access = "denied"
	// AccessError means the page failed for the role and works for another one (D-21).
	AccessError Access = "error"
)

// Stop reasons of an exploration that did not finish its work.
const (
	StopMaxStates = "max_states" // StopMaxStates means the state limit was reached.
	StopTimeout   = "timeout"    // StopTimeout means the time limit was reached.
)

// Problem is one technical failure with its evidence.
type Problem struct {
	Kind   ProblemKind `json:"kind"`
	Detail string      `json:"detail,omitempty"`
	// Role is the role that saw it.
	Role string `json:"role,omitempty"`
	// Evidence are the IDs of the evidence files: a state ID (screenshot) or a request ID.
	Evidence []string `json:"evidence,omitempty"`
}

// Login is the result of the login of one role (CA-EXP-01.1, CA-DAT-04.2).
type Login struct {
	Role  string `json:"role"`
	Login string `json:"login"`
	OK    bool   `json:"ok"`
	// Page is the route with the form, and URL the page the login ended on.
	Page  string `json:"page,omitempty"`
	URL   string `json:"url,omitempty"`
	Error string `json:"error,omitempty"`
	// Refused are the routes of the login forms that did not take the user.
	Refused []string `json:"refused,omitempty"`
	// SignedUp is true when the user was created with the sign-up of the application.
	SignedUp bool `json:"signed_up,omitempty"`
}

// RouteReport is the result of one known route.
type RouteReport struct {
	// Route is the route pattern, e.g. "/clientes/{id}".
	Route string `json:"route"`
	// Sample is the concrete path that was visited.
	Sample string `json:"sample"`
	// Declared is true for a route of Input.Routes; Linked for one a link of the interface reaches.
	Declared bool `json:"declared,omitempty"`
	Linked   bool `json:"linked"`
	// Access is the access of each role that visited it or whose pages called it. A role is missing when nothing
	// proves its access, such as a route of an API that asks for a token and was only opened by address.
	Access map[string]Access `json:"access"`
	// Status is the classification of CA-EXP-05.
	Status   RouteStatus `json:"status"`
	Problems []Problem   `json:"problems,omitempty"`
	// RoleProblems are the failures that only some roles saw of a route that works for another one, which do not make
	// it "with errors" (D-21).
	RoleProblems []Problem `json:"roleProblems,omitempty"`
	// External are the public hosts whose requests failed on the route: resources of the Internet, unreachable
	// from the sandbox, that do not make the route "with errors" (D-17).
	External []string `json:"external,omitempty"`
	// LoginRequired says that some role reached the route and a visitor without a session was sent away.
	LoginRequired bool `json:"loginRequired,omitempty"`
}

// Coverage is the share of known routes a role visited (CA-EXP-01.3).
type Coverage struct {
	Role    string `json:"role"`
	Known   int    `json:"known"`
	Reached int    `json:"reached"`
	// Percent is Reached over Known, rounded down; 100 when there is no known route.
	Percent int `json:"percent"`
}

// Content is text of the application addressed to an AI, recorded as content and never followed
// (CA-EXP-09.1).
type Content struct {
	Route string `json:"route"`
	Text  string `json:"text"`
}

// Report is the summary of an exploration.
type Report struct {
	Logins   []Login       `json:"logins"`
	Routes   []RouteReport `json:"routes"`
	Coverage []Coverage    `json:"coverage"`
	// CommonErrors are the JavaScript errors of the shared layout, which do not mark each page (D-19).
	CommonErrors []CommonError `json:"common_errors,omitempty"`
	// Excluded are the links skipped because of exclude_paths (CA-EXP-01.4).
	Excluded []string  `json:"excluded,omitempty"`
	Content  []Content `json:"content,omitempty"`
	// States is the number of distinct states recorded.
	States int `json:"states"`
	// Visits is the number of page loads, the login included.
	Visits int `json:"visits"`
	// Stopped is StopMaxStates, StopTimeout or StopBudget when a limit cut the run, with the routes
	// left.
	Stopped string   `json:"stopped,omitempty"`
	Pending []string `json:"pending,omitempty"`
	// PendingVisits are the visits left undone, per role (HU-EXP-08).
	PendingVisits []PendingVisit `json:"pending_visits,omitempty"`
	// Frontier are the clicks left undone when a limit cut the run (HU-EXP-02).
	Frontier []Frontier `json:"frontier,omitempty"`
	// Probes are the submissions of the forms (HU-EXP-03).
	Probes []ProbeRecord `json:"probes,omitempty"`
	// ReusedForms are the forms that were not sent, or not in full, because an equal one was.
	ReusedForms []ReusedForm `json:"reused_forms,omitempty"`
	// PendingForms are the forms left without probes when a limit cut the run (CA-EXP-07.3).
	PendingForms []PendingForm `json:"pending_forms,omitempty"`
	// LLMCalls are the calls to the language model, all of them to fill forms (HU-EXP-07).
	LLMCalls []LLMCall `json:"llm_calls,omitempty"`
	// Destructive are the destructive actions found and whether they ran (HU-EXP-04).
	Destructive []DestructiveRecord `json:"destructive,omitempty"`
	// Resets are the database resets around them, in order (CA-EXP-04.1).
	Resets []ResetRecord `json:"resets,omitempty"`
	// Partial are the routes of a partial run: only their screens were explored (HU-REG-02).
	Partial []string `json:"partial,omitempty"`
}

// PendingVisit is a route a role did not visit because a limit cut the run.
type PendingVisit struct {
	Role  string `json:"role"`
	Route string `json:"route"`
}

// PendingList is explore/pending.json: what a limit left undone (CA-EXP-08.1). It is written on
// every run, with empty lists when nothing was left.
type PendingList struct {
	Stopped string         `json:"stopped,omitempty"`
	Visits  []PendingVisit `json:"visits"`
	Clicks  []Frontier     `json:"clicks"`
	Forms   []PendingForm  `json:"forms"`
}

// PendingList returns the pending list of the report.
func (r Report) PendingList() PendingList {
	out := PendingList{Stopped: r.Stopped, Visits: r.PendingVisits, Clicks: r.Frontier, Forms: r.PendingForms}
	if out.Visits == nil {
		out.Visits = []PendingVisit{}
	}
	if out.Clicks == nil {
		out.Clicks = []Frontier{}
	}
	if out.Forms == nil {
		out.Forms = []PendingForm{}
	}
	return out
}

// NetworkRecord is one request saved as evidence/network/<ID>.json.
type NetworkRecord struct {
	ID      string  `json:"id"`
	Role    string  `json:"role"`
	Action  string  `json:"action"`
	Request Request `json:"request"`
}

// EncodeRecord returns the bytes of the network/<ID>.json file of a record; its hash is the hash
// of the evidence.
func EncodeRecord(rec NetworkRecord) ([]byte, error) {
	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("explore: encode request %s: %w", rec.ID, err)
	}
	return append(data, '\n'), nil
}

// Result is the output of an exploration.
type Result struct {
	// Model has the entities and claims for the model Builder.
	Model model.Input
	// Report has the logins, routes, coverage and content.
	Report Report
	// Screenshots maps each state ID to its PNG capture.
	Screenshots map[string][]byte
	// Network maps each request ID to its record.
	Network map[string]NetworkRecord
}

func statusText(code int) string { return "HTTP " + strconv.Itoa(code) }
