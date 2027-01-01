// Package live visits a running web system with a browser, as each role, and returns what is on its screens.
//
// It does not change the system. Once the session is open, the browser refuses every request that is not a read, and it
// only opens the addresses whose code proves that they show a screen and write nothing: many systems delete a record
// with a plain link, in any language. Only a copy that may change is visited whole (Options.Copy).
package live

import "time"

// Element is a link, a button or a tab of a screen.
type Element struct {
	Role, Name string // Role is link, button or tab.
	GoesTo     string // GoesTo is the path of the screen where it leads.
	Submits    string // Submits is the request that it sends, as "POST /customers".
	Confirms   bool
	Fills      []string // Fills are the names of the fields that it sends.
	State      string   // State is the dialog or tab where it is; empty when the screen shows it from the start.
	Roles      []string
	Capture    string
	Box        []int
}

// Field is an input of a screen.
type Field struct {
	Name, Label, Type, State string
	Named                    bool // Named is false when the input has no name and Name is its identifier or its label.
	Required                 bool
	MinLength, MaxLength     int
	Pattern                  string
	Options                  []string
	Capture                  string
	Box                      []int
	Observed                 []Rule // Observed are the checks that a copy of the system made when its form was sent.
}

// Rule is a check that was seen working, with the message that the user reads.
type Rule struct{ Type, Value, Message string }

// State is something that opens over a screen, such as a dialog or a tab.
type State struct{ Name, Kind, Title, Capture, OpenedBy string }

// Page is a screen as it was seen.
type Page struct {
	Path, Title, Capture string
	Elements             []Element
	Fields               []Field
	States               []State
	Refuses              []string // Refuses are the messages of a form that was not taken, when they are of no field.
	Shows                []string // Shows are the headings and the columns that the code has written, never data.
}

// Result is everything that was seen.
type Result struct {
	Roles []string
	Home  map[string]string // Home is the screen where each role starts.
	Pages map[string]*Page
	// Access is the HTTP status by path and role; 401 when it was sent to a login and 302 when it was sent to another
	// screen.
	Access   map[string]map[string]int
	Captures map[string][]byte
	// Samples is an address of each screen with a record, such as /clients/12 for /clients/{id}.
	Samples map[string]string
	Blocked int // Blocked counts the writes that the browser refused.
	// Avoided are the paths that were not opened because nothing proves that they only show a screen.
	Avoided []string
	Notes   []string
}

// User is an account of the system. Its password is used to enter and is never saved.
type User struct {
	Role     string `json:"role"`
	User     string `json:"user"`
	Password string `json:"password"`
	Login    string `json:"login,omitempty"` // Login is the path where this user enters, when it is not the usual one.
}

// Options say what to visit.
type Options struct {
	URL    string
	Login  string // Login is the path of the login; empty looks for it.
	Users  []User
	Chrome string // Chrome is the path of the browser; empty looks for it.
	// Routes are the paths that the code knows, such as /users/{id}.
	Routes []string
	// Reads says, for each path of the code that answers to GET, whether the code proves that opening it changes
	// nothing.
	Reads map[string]bool
	// Copy says that the system is a copy whose data may change, so nothing is left without a visit.
	Copy bool
	// Fixed tells whether a text is written in the code. A text that is not there may be data of a customer.
	Fixed func(string) bool
	// Full keeps the captures as they are; without it the cells of the tables and the values are blurred.
	Full bool
	// Limit is how long the visit can take; 0 has no limit. What was seen until then is kept.
	Limit time.Duration
	Max   int // Max is the number of screens to visit for each role.
}
