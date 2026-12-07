package ingest

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

// git runs the git command line (ADR-014) in one repository.
type git struct {
	bin  string
	repo string
}

// env disables optional locks, so read commands such as status never refresh the index of the dev
// repository, and interactive prompts, so a command never waits for input.
func (g git) env() []string {
	env := append(os.Environ(), "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0")
	if os.Getenv("GIT_SSH_COMMAND") == "" { // ssh must fail, not ask, when it has no usable key
		env = append(env, "GIT_SSH_COMMAND=ssh -o BatchMode=yes")
	}
	return env
}

func (g git) command(ctx context.Context, args ...string) *exec.Cmd {
	full := append([]string{"--no-optional-locks"}, args...)
	if g.repo != "" { // a runner without repository serves commands such as ls-remote
		full = append([]string{"-C", g.repo}, full...)
	}
	cmd := exec.CommandContext(ctx, g.bin, full...)
	cmd.Env = g.env()
	return cmd
}

// output runs git and returns its standard output. A failure wraps ErrGit with the trimmed stderr.
func (g git) output(ctx context.Context, args ...string) ([]byte, error) {
	cmd := g.command(ctx, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, g.failure(args, err, &stderr)
	}
	return out, nil
}

// line runs git and returns its output without the trailing newline.
func (g git) line(ctx context.Context, args ...string) (string, error) {
	out, err := g.output(ctx, args...)
	return strings.TrimSpace(string(out)), err
}

// stream runs git and passes its standard output to consume while it runs.
func (g git) stream(ctx context.Context, consume func(io.Reader) error, args ...string) error {
	cmd := g.command(ctx, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("%w: git %s: %w", ErrGit, args[0], err)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("%w: git %s: %w", ErrGit, args[0], err)
	}
	cerr := consume(out)
	if cerr != nil {
		_, _ = io.Copy(io.Discard, out)
	}
	if err := cmd.Wait(); err != nil {
		return g.failure(args, err, &stderr)
	}
	return cerr
}

func (g git) failure(args []string, err error, stderr *bytes.Buffer) error {
	msg := strings.TrimSpace(stderr.String())
	return fmt.Errorf("%w: git %s: %w: %s", ErrGit, strings.Join(args, " "), err, msg)
}
