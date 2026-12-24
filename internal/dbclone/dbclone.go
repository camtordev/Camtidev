package dbclone

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sync"
	"time"
)

// Engines.
const (
	EnginePostgres = "postgresql"
	EngineMySQL    = "mysql"
	EngineSQLite   = "sqlite"
	EngineMongo    = "mongodb"
)

// Methods recorded for each clone (CA-DAT-05.3).
const (
	MethodTemplateDatabase = "template-database"
	MethodDumpRestore      = "dump-restore"
	MethodFileCopy         = "file-copy"
	MethodOwnServer        = "own-server"
)

// ErrBadName is returned for a clone name that is not a plain identifier.
var ErrBadName = errors.New("dbclone: clone name must match [a-z][a-z0-9_]{0,40}")

var nameRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,40}$`)

// Runner runs a command inside the database container and returns its output. The caller decides how.
type Runner interface {
	Run(ctx context.Context, command ...string) (string, error)
}

// Clock tells the time; injected so the durations are testable.
type Clock interface{ Now() time.Time }

// Target is a cloned database a session connects to.
type Target struct {
	// DSN is the connection string of the clone.
	DSN string
	// Database is the name of the clone (the file path for SQLite).
	Database string
	// Method is how it was made (Method* constants).
	Method string
	// Duration is how long the clone took.
	Duration time.Duration
}

// Cloner makes the template and the clones.
type Cloner interface {
	// MakeTemplate freezes the current content of the database as the template, which rejects writes.
	MakeTemplate(ctx context.Context) error
	// Clone makes an independent copy of the template.
	Clone(ctx context.Context, name string) (Target, error)
	// Drop removes a clone.
	Drop(ctx context.Context, name string) error
}

// Config configures New.
type Config struct {
	Engine string
	// Runner runs commands in the database container (PostgreSQL, MySQL and MongoDB).
	Runner Runner
	Clock  Clock
	// Database, User and Password are the credentials of the sandbox database.
	Database, User, Password string
	// Host and Port are what clones' DSN points to, as the application sees them.
	Host string
	Port int
	// Dir is where SQLite keeps the template and the clones, and where MySQL keeps the dump inside its container.
	Dir string
	// DumpCommand is the dump program of MySQL or MariaDB; empty is mysqldump.
	DumpCommand string
	// Template is the archive of mongodump, inside the container, that every clone of MongoDB loads.
	Template string
	// Clones receives one JSON line per clone (clones.jsonl); nil records nothing.
	Clones io.Writer
}

// New returns the Cloner of the engine.
func New(cfg Config) (Cloner, error) {
	if cfg.Clock == nil {
		return nil, errors.New("dbclone: a clock is required")
	}
	rec := &recorder{w: cfg.Clones, clock: cfg.Clock}
	switch cfg.Engine {
	case EnginePostgres:
		return &postgres{cfg: cfg, rec: rec}, needRunner(cfg)
	case EngineMySQL:
		return &mysql{cfg: cfg, rec: rec}, needRunner(cfg)
	case EngineSQLite:
		if cfg.Dir == "" {
			return nil, errors.New("dbclone: sqlite needs a directory")
		}
		return &sqlite{cfg: cfg, rec: rec}, nil
	case EngineMongo:
		return newMongo(cfg, rec)
	default:
		return nil, fmt.Errorf("dbclone: unsupported engine %q", cfg.Engine)
	}
}

func needRunner(cfg Config) error {
	if cfg.Runner == nil {
		return errors.New("dbclone: a runner is required")
	}
	return nil
}

func checkName(name string) error {
	if !nameRe.MatchString(name) {
		return ErrBadName
	}
	return nil
}

// record is a line of clones.jsonl.
type record struct {
	Name       string `json:"name"`
	Method     string `json:"method"`
	DurationMS int64  `json:"duration_ms"`
	Time       string `json:"time"`
}

type recorder struct {
	mu    sync.Mutex
	w     io.Writer
	clock Clock
}

func (r *recorder) add(name, method string, d time.Duration) {
	if r.w == nil {
		return
	}
	b, err := json.Marshal(record{Name: name, Method: method, DurationMS: d.Milliseconds(),
		Time: r.clock.Now().UTC().Format(time.RFC3339Nano)})
	if err != nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	_, _ = r.w.Write(append(b, '\n'))
}
