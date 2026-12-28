package seed

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"log/slog"

	"github.com/camtordev/bunji/internal/execution"
	"github.com/camtordev/bunji/internal/seed/synth"
)

// Sentinel errors of the package.
var (
	// ErrSeedFailed reports a seed command that failed and the dev chose not to continue.
	ErrSeedFailed = errors.New("seed: seeder failed")
	// ErrUserFailed reports a test user that could not be created.
	ErrUserFailed = errors.New("seed: test user not created")
)

// ContinueID is the question that offers to continue after a failed seeder (CA-DAT-02.3).
const ContinueID = "seed.continue"

// Answers of the ContinueID question.
const (
	AnswerContinue = "continue"
	AnswerStop     = "stop"
)

// System runs commands in the running system; *execution.System implements it.
type System interface {
	// Exec runs command in the container of component with the extra variables env.
	Exec(ctx context.Context, component string, env map[string]string, command ...string) (string, error)
	// WebComponent returns the component that serves the web interface.
	WebComponent() string
	// WebFramework returns its framework, or "".
	WebFramework() string
}

// Web is the web interface of the running system.
type Web interface {
	// Failing reports whether the home page answers with a server error.
	Failing(ctx context.Context) bool
	// Restart starts the application again and waits until it answers.
	Restart(ctx context.Context) error
}

// Role is a role with its test users.
type Role struct {
	Name  string
	Users []User
}

// User is a test user. An empty password is generated.
type User struct {
	Login    string
	Password string
}

// Input is one data preparation.
type Input struct {
	// System is the running system.
	System System
	// SrcDir is the isolated copy of the project, to find its seeders.
	SrcDir string
	// Commands are the seed commands of config.yml; when present they replace the detected ones
	// (CA-DAT-02.2).
	Commands []string
	// Database is the database service of the sandbox; nil skips reading the schema.
	Database *Database
	// Web is the web interface of the system, to start the application again when it kept its failure from before its
	// database had tables; nil leaves it as it is.
	Web Web
	// Roles are the roles of config.yml with their users.
	Roles []Role
	// Answers are the saved answers of the recipe, e.g. seed.continue.
	Answers map[string]string
	// Asker answers questions; nil means non-interactive.
	Asker execution.Asker
	// Synthetic, when set, fills the tables that the seeders left empty (HU-DAT-03).
	Synthetic *Synthetic
}

// Synthetic configures the generation of synthetic data.
type Synthetic struct {
	// Seed makes the data reproducible; derive it from the analysis key without the version.
	Seed int64
	// Lang is the language of the texts.
	Lang string
	// Rows is the number of rows per table (0 is synth.DefaultRows) and RowsByTable overrides it per table.
	Rows        int
	RowsByTable map[string]int
	// Mapping is the column_mapping of the recipe; Mapper completes it for the unrecognized columns, and may be nil.
	Mapping map[string]string
	Mapper  synth.Mapper
}

// CommandRun is one seed command and its result.
type CommandRun struct {
	Command string `json:"command"`
	OK      bool   `json:"ok"`
	Error   string `json:"error,omitempty"`
	// Cause is the part of the output that says why it failed, which is often above its last line (E-117).
	Cause string `json:"cause,omitempty"`
	// seeds is true for a command that fills the database, unlike a migration.
	seeds bool
}

// DumpReport is the load of the SQL files with which the project creates its database.
type DumpReport struct {
	// Files are the loaded files, relative to the project, in order.
	Files []string `json:"files"`
	// Tables is the number of tables that the sandbox database has after the load.
	Tables int `json:"tables"`
	// Failed is the number of statements that failed; the others were loaded.
	Failed int `json:"failed,omitempty"`
	// Restarted is true when the application had to start again to work with its tables.
	Restarted bool `json:"restarted,omitempty"`
}

// UserRecord is a created test user. It is written to users.json in the workspace, never to the
// repository of the dev.
type UserRecord struct {
	Role      string `json:"role"`
	Login     string `json:"login"`
	Password  string `json:"password"`
	Generated bool   `json:"generated"`
	// Page is the address of the login of this user when it is not the usual one.
	Page string `json:"page,omitempty"`
}

// Report is the result of Prepare.
type Report struct {
	Commands []CommandRun `json:"commands"`
	// Source is "config" when the commands come from config.yml, "adapter" when detected.
	Source string `json:"source"`
	// Continued is true when the data is prepared without a seeder that failed, by the choice of the dev or because
	// nobody was there to answer.
	Continued bool                 `json:"continued"`
	Questions []execution.Question `json:"questions,omitempty"`
	Users     []UserRecord         `json:"users"`
	// Synthetic is what was generated for the empty tables; nil when the generator did not run.
	Synthetic *synth.Report `json:"synthetic,omitempty"`
	// SQLite is the file of the web component that got the synthetic data when there is no database service.
	SQLite *SQLiteFile `json:"sqlite,omitempty"`
	// Dump is the load of the SQL files of the project; nil when there was none.
	Dump *DumpReport `json:"dump,omitempty"`
	// Schema is the schema of the sandbox database after the migrations; nil when it could not be read.
	Schema   *Schema  `json:"-"`
	Warnings []string `json:"warnings,omitempty"`
	// made are the logins of the test users that the synthetic data already has.
	made map[string]bool
}

// noteUser keeps that the synthetic data has a test user.
func (r *Report) noteUser(login string) {
	if r.made == nil {
		r.made = map[string]bool{}
	}
	r.made[login] = true
}

// SQLiteFile is the SQLite database found in the web component, the client that opened it and why it was chosen.
type SQLiteFile struct {
	File   string `json:"file"`
	Client string `json:"client"`
	Why    string `json:"why"`
}

// Seeder prepares the data of the sandbox.
type Seeder interface {
	// Prepare runs the seed commands and creates the test users.
	Prepare(ctx context.Context, in Input) (*Report, error)
}

// Deps are the dependencies of New.
type Deps struct {
	// Random generates passwords; nil means crypto/rand.
	Random io.Reader
	// Logger is the injected logger; nil discards.
	Logger *slog.Logger
}

// New returns the Seeder.
func New(deps Deps) *Preparer {
	if deps.Random == nil {
		deps.Random = rand.Reader
	}
	if deps.Logger == nil {
		deps.Logger = slog.New(slog.DiscardHandler)
	}
	return &Preparer{deps: deps}
}
