package explore

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/camtordev/bunji/internal/llm"
)

// Sentinel errors of the package. Callers match them with errors.Is.
var (
	// ErrInvalidInput reports an exploration that cannot start, for example without a base URL.
	ErrInvalidInput = errors.New("explore: invalid input")
	// ErrBrowser reports a browser that could not start or answer.
	ErrBrowser = errors.New("explore: browser failed")
)

// Defaults of the limits, used when a limit is 0.
const (
	// DefaultMaxStates is the number of distinct states after which the exploration stops.
	DefaultMaxStates = 200
	// DefaultTimeout is the time after which the exploration stops.
	DefaultTimeout = 30 * time.Minute
	// DefaultLoginPath is visited when the start page has no login form.
	DefaultLoginPath = "/login"
)

// AnonymousRole is the role of the exploration when config.yml declares no role.
const AnonymousRole = "anonymous"

// Explorer walks a running system.
type Explorer interface {
	// Explore logs in with each role, visits the known routes and returns the model input, the
	// evidence and the report.
	Explore(ctx context.Context, in Input) (*Result, error)
}

// Browser opens isolated tabs: each tab has its own cookies and storage.
type Browser interface {
	// Open returns a new tab in a fresh browser context.
	Open(ctx context.Context) (Tab, error)
}

// Tab is one page of the browser. Each method returns the page it ends on, with the requests,
// errors and screenshot of that action. A failure of the page itself (a timeout, a 500) is part
// of the Page, not an error; the error is for a browser that stopped answering.
type Tab interface {
	// Visit navigates to url.
	Visit(ctx context.Context, url string) (Page, error)
	// Submit writes each value into its field and clicks the submit element.
	Submit(ctx context.Context, fills []Fill, submit string) (Page, error)
	// Probe writes each value as is, beyond maxlength too, turns off the browser validation of the
	// form and clicks the submit element, so the server validation answers (HU-EXP-03).
	Probe(ctx context.Context, fills []Fill, submit string) (Page, error)
	// Click clicks the element found by selector and returns the page it ends on: the same page
	// with a dialog, menu or tab open, or another page (HU-EXP-02).
	Click(ctx context.Context, selector string) (Page, error)
	// Confirm clicks the element and accepts the JavaScript dialogs it opens (HU-EXP-04); Click
	// dismisses them.
	Confirm(ctx context.Context, selector string) (Page, error)
	// Close closes the tab and its browser context.
	Close(ctx context.Context) error
}

// Clock tells the current time; tests inject a controllable clock.
type Clock interface {
	// Now returns the current time.
	Now() time.Time
}

// systemClock is the Clock backed by the system time.
type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now() }

// Role is a role with the credentials of its test user.
type Role struct {
	// Name is the role name of config.yml.
	Name string
	// Login is the user name or email.
	Login string
	// Password is the password; it never reaches the model, the report or the logs.
	Password string
	// Page is the address of the login of this user, when it is known; empty means the one that is found.
	Page string
}

// Limits bound the exploration; 0 means the default.
type Limits struct {
	// MaxStates is the number of distinct states after which it stops.
	MaxStates int
	// Timeout is the time after which it stops.
	Timeout time.Duration
}

// Granularity says when a click that changes a page is a new state (HU-EXP-02).
type Granularity string

// Granularities of the states found by clicks.
const (
	// GranularityFine records a new state for every distinct accessibility structure, names of the
	// controls included; it is the default.
	GranularityFine Granularity = "fine"
	// GranularityCoarse records a new state only when the roles of the structure change, so two
	// tabs with the same kind of controls are one state.
	GranularityCoarse Granularity = "coarse"
)

// Input is one exploration.
type Input struct {
	// Database is the database of the application, for an installer that asks for it; nil when there is none.
	Database *Connection
	// AnalysisKey is the key of the analysis.
	AnalysisKey string
	// BaseURL is the address of the system as the browser sees it, without a trailing slash.
	BaseURL string
	// Roles are the roles with their test users; none means one anonymous visit.
	Roles []Role
	// Routes are the routes declared by the analysis, concrete paths such as "/hidden".
	Routes []string
	// Patterns are the declared routes with a parameter, such as "/product/{id}". They are not visited, for lack of
	// data, but they name the pages the exploration finds.
	Patterns []string
	// Only, when set, are the route patterns of the screens a regeneration explores again (HU-REG-02): any
	// other route is neither visited nor followed. A data segment of any name, such as {id} or
	// {customer}, matches any other.
	Only []string
	// Forms says that the run is only to learn from the forms of the routes of Only: each one that the server takes is
	// sent twice, and the texts that appear and belong to no field are kept.
	Forms bool
	// Exclude are the routes of exclude_paths: exact paths, path.Match patterns or a prefix ending
	// in "*". They are never visited (CA-EXP-01.4).
	Exclude []string
	// AllRoutes says that Routes and Patterns come from the framework itself, so no route is missing.
	AllRoutes bool
	// Later are the prefixes of the routes to visit once the rest of the system was explored, such as the
	// administration panel that Django adds: its many pages took the limit of states and left others unseen.
	Later []string
	// CheckGuests also opens without a session the pages that some role saw, to tell which ones ask for a login,
	// and the public ones when no role could sign in.
	CheckGuests bool
	// SignUp creates the only user of the dev with the sign-up of the application when its login is rejected: without a
	// seeder of the project nothing else can, since the application itself hashes the password (CA-DAT-04.3).
	SignUp bool
	// ProviderLogin says that the sandbox simulates the login providers, so signing in with one of them works.
	ProviderLogin bool
	// LoginPath is visited when the start page has no login form; empty means DefaultLoginPath.
	LoginPath string
	// Language is the language of the project (config.yml), for the messages of a page that does not declare its
	// own: the model accepts only language codes, so "und" (undetermined) broke the run of such an app.
	Language string
	// Limits bound the run.
	Limits Limits
	// Granularity decides which clicks give new states; empty means GranularityFine.
	Granularity Granularity
}

// Deps are the dependencies of New.
type Deps struct {
	// Browser opens the tabs. Required.
	Browser Browser
	// Clock measures the time limit; nil means the system clock.
	Clock Clock
	// Logger is the injected logger; nil discards.
	Logger *slog.Logger
	// LLM fills forms with coherent data (HU-EXP-07); nil uses deterministic values.
	LLM llm.Gateway
	// Resetter puts the database back to the template data around each destructive action
	// (HU-EXP-04); nil leaves the destructive actions undone.
	Resetter Resetter
	// Outbox reads the mail that the system sends; nil when it has no mail catcher.
	Outbox Outbox
	// Pause waits before a page is tried again while a component restarts; nil means a real wait.
	Pause func(ctx context.Context, d time.Duration) error
}

// Resetter puts the database of the system back to the template data, the data after the seed.
type Resetter interface {
	// Reset restores the template data.
	Reset(ctx context.Context) error
}

// Outbox is the mail that the system sent, which the sandbox caught (HU-SIM-03).
type Outbox interface {
	// Links returns the addresses in the messages, the newest message first.
	Links(ctx context.Context) ([]string, error)
}

// New returns the Explorer.
func New(deps Deps) *Crawler {
	if deps.Clock == nil {
		deps.Clock = systemClock{}
	}
	if deps.Logger == nil {
		deps.Logger = slog.New(slog.DiscardHandler)
	}
	if deps.Pause == nil {
		deps.Pause = pause
	}
	deps.Browser = newPatient(deps)
	return &Crawler{deps: deps}
}

// Crawler is the Explorer that follows links and visits known routes per role.
type Crawler struct {
	deps Deps
}

var _ Explorer = (*Crawler)(nil)

// Target tells a Launcher where the system answers.
type Target struct {
	// HostURL is the base URL on the host, e.g. http://127.0.0.1:49153.
	HostURL string
	// Network is the Docker network of the sandbox.
	Network string
	// Entry is a network that can publish ports, when Network is closed (internal): the browser starts on it to
	// publish its DevTools port and is then connected to Network. Empty when Network can publish ports itself.
	Entry string
	// InternalURL is the base URL inside Network, by service name, e.g. http://app:3000.
	InternalURL string
	// Proxy, when set, is the entry point of a closed sandbox used as the proxy of the browser, e.g.
	// http://gateway:80: the browser opens HostURL, the address of the health check and of the replica, so the
	// system sees the same Host everywhere (D-18). A Django app whose ALLOWED_HOSTS lists 127.0.0.1 then answers,
	// and an absolute URL the system builds goes through the entry point again.
	Proxy string
	// Hosts maps the hosts of the simulated login providers to the address of the simulators, for the browser to open
	// their pages; AuthorityKey is the SHA-256 of the public key, in base64, of the authority that signs them.
	Hosts        map[string]string
	AuthorityKey string
}

// Session is a started browser with the address of the system it must use.
type Session interface {
	Browser
	// BaseURL is the address of the system for this browser.
	BaseURL() string
	// Close stops the browser and removes what the launcher started.
	Close(ctx context.Context) error
}

// TimeTeller is a Session that tells in what its time went, as the attributes of a log line.
type TimeTeller interface {
	// TimeSpent returns pairs of names and values.
	TimeSpent() []any
}

// Launcher starts a browser that reaches the system; the chrome subpackage implements it.
type Launcher interface {
	// Launch starts the browser for t.
	Launch(ctx context.Context, t Target) (Session, error)
}
