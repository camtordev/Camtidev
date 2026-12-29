package ready

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/llm"
	"github.com/camtordev/bunji/internal/seed"
	"github.com/camtordev/bunji/internal/seed/synth"
)

// Checker says with a browser whether the test users sign in.
type Checker interface {
	// Check signs in with the first user of each role and returns one result for each.
	Check(ctx context.Context, users []seed.UserRecord) ([]explore.Login, error)
}

// Containers runs commands in the containers of the application.
type Containers interface {
	// Exec runs a command in a container with the extra variables env and returns what it prints.
	Exec(ctx context.Context, component string, env map[string]string, command ...string) (string, error)
	// Logs returns what a container has written.
	Logs(ctx context.Context, component string) (string, error)
	// Restart starts a container again, with its files as they are.
	Restart(ctx context.Context, component string) error
}

// Preparer prepares the data of the application again, as the seed stage does: tables, generated rows and test users.
type Preparer interface {
	// Prepare returns what could not be prepared.
	Prepare(ctx context.Context, users []seed.UserRecord) ([]string, error)
}

// Recipe is how the application is built and started.
type Recipe interface {
	// Text returns the recipe, for the model to read it.
	Text() string
	// Amend applies operations to the recipe and returns the rejected ones, with the reason, and whether it changed.
	Amend(operations []json.RawMessage) ([]string, bool, error)
}

// Task is an application to leave ready.
type Task struct {
	// SrcDir is the copy of the project, that the model may read.
	SrcDir string
	// Framework of the application, if known.
	Framework string
	// App is the container of the application, and Components are all the ones where a command may run.
	App        string
	Components []string
	// Users are the test users.
	Users []seed.UserRecord
	// Data prepares the data again; nil when it cannot be.
	Data Preparer
	// Recipe is the one of the application; nil when it cannot change.
	Recipe Recipe
	// Paused is the work to go on with, after the application was built again.
	Paused *Paused
	// Notes are what the preparation of the data could not do.
	Notes []string
	// Image is the recipe again, also when the model cannot change it: Bunji itself gives the image what the
	// preparation of the data says that it lacks (E-117). Nil leaves it as it is.
	Image Recipe
	// DataLogs are the outputs of the commands of data that failed, with their causes.
	DataLogs []string
	// Answers keeps the answers of the dev; nil when they cannot be kept.
	Answers Answers
	// Database is the database service, for the actions on the row of a user; nil when there is none.
	Database *Database
}

// Command is an order that the model proposed and changed the application.
type Command struct {
	Component string `json:"component,omitempty"`
	Command   string `json:"command,omitempty"`
	// Prepare marks the step that prepares all the data again, instead of a command.
	Prepare bool `json:"prepare,omitempty"`
	// Restart marks the step that starts Component again, instead of a command.
	Restart bool `json:"restart,omitempty"`
	// Enroll marks the step in which the application creates its users through its interface, instead of a command.
	Enroll bool `json:"enroll,omitempty"`
	// CloneOf is, instead of a command, the role whose user was copied for Role.
	CloneOf string `json:"cloneOf,omitempty"`
	Role    string `json:"role,omitempty"`
	// Placed says that the user of Role has the password of that one in the other tables of accounts instead.
	Placed bool `json:"placed,omitempty"`
	// RoleChange is, instead of a command, the change of the database that gave its role to a user.
	RoleChange *synth.RoleChange `json:"roleChange,omitempty"`
	// Why is the reason that the model gave.
	Why string `json:"why,omitempty"`
}

// Outcome is how the application was left.
type Outcome struct {
	// Users are the test users that the exploration signs in with: the model may have found that the data of the
	// project already has one.
	Users []seed.UserRecord `json:"-"`
	// Logins is the last check.
	Logins []explore.Login `json:"logins"`
	// Commands are the ones that changed the application, in order.
	Commands []Command `json:"commands,omitempty"`
	// Tried are the actions that Bunji tried before the model, in order.
	Tried []Tried `json:"tried,omitempty"`
	// Turns is how many times the model answered.
	Turns int `json:"turns"`
	// Rebuilds is how many times the application was built again with a recipe that the model changed.
	Rebuilds int `json:"rebuilds,omitempty"`
	// Paused is set when the application has to be built again before the work goes on.
	Paused *Paused `json:"-"`
	// Stopped says why the model stopped before every user signed in.
	Stopped string `json:"stopped,omitempty"`
}

// Agent leaves applications ready.
type Agent struct {
	gw     llm.Gateway
	logger *slog.Logger
}

// New returns an agent that asks gw. Without a gateway it only checks.
func New(gw llm.Gateway, logger *slog.Logger) *Agent {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Agent{gw: gw, logger: logger}
}

// failed returns the logins that did not work.
func failed(logins []explore.Login) []explore.Login {
	var out []explore.Login
	for _, l := range logins {
		if !l.OK {
			out = append(out, l)
		}
	}
	return out
}
