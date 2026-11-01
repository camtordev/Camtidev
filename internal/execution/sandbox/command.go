package sandbox

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Cmd is one external command.
type Cmd struct {
	// Name is the executable, e.g. docker.
	Name string
	// Args are its arguments.
	Args []string
	// Env is added to the environment of the process.
	Env []string
	// Dir is the working directory; empty means the current one.
	Dir string
}

// String returns the command line, for logs.
func (c Cmd) String() string { return c.Name + " " + strings.Join(c.Args, " ") }

// Commander runs commands. Tests replace it with a double.
type Commander interface {
	// Run executes cmd and returns its combined output, also when it fails.
	Run(ctx context.Context, cmd Cmd) (string, error)
}

// ExecCommander runs commands with os/exec.
type ExecCommander struct{}

// Run executes cmd with os/exec.
func (ExecCommander) Run(ctx context.Context, c Cmd) (string, error) {
	cmd := exec.CommandContext(ctx, c.Name, c.Args...)
	cmd.Dir = c.Dir
	if len(c.Env) > 0 {
		cmd.Env = append(os.Environ(), c.Env...)
	}
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		return out.String(), fmt.Errorf("%s: %w", c.Name, err)
	}
	return out.String(), nil
}
