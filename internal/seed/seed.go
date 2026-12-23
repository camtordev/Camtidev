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
}

// UserRecord is a created test user. It is written to users.json in the workspace, never to the
// repository of the dev.
type UserRecord struct {
	Role      string `json:"role"`
	Login     string `json:"login"`
	Password  string `json:"password"`
	Generated bool   `json:"generated"`
}

// Report is the result of Prepare.
type Report struct {
	Commands []CommandRun `json:"commands"`
	// Source is "config" when the commands come from config.yml, "adapter" when detected.
	Source string `json:"source"`
	// Continued is true when the dev chose to continue after a failed seeder.
	Continued bool                 `json:"continued"`
	Questions []execution.Question `json:"questions,omitempty"`
	Users     []UserRecord         `json:"users"`
	// Synthetic is what was generated for the empty tables; nil when the generator did not run.
	Synthetic *synth.Report `json:"synthetic,omitempty"`
	// SQLite is the file of the web component that got the synthetic data when there is no database service.
	SQLite *SQLiteFile `json:"sqlite,omitempty"`
	// Schema is the schema of the sandbox database after the migrations; nil when it could not be read.
	Schema   *Schema  `json:"-"`
	Warnings []string `json:"warnings,omitempty"`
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
