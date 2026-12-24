package seed

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/camtordev/bunji/internal/execution"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// How long the home page has to recover by itself, and the application to answer after it starts again.
const (
	homeWait    = 10 * time.Second
	restartWait = 3 * time.Minute
)

// errDirectPort is returned by Restart when the container publishes the port of the system: Docker gives it another one
// when it starts again, and the saved address would be of nobody.
var errDirectPort = errors.New("seed: the application publishes its own port and cannot start again")

// webSystem is the Web of a system of the engine.
type webSystem struct {
	sys     *execution.System
	cmd     sandbox.Commander
	checker sandbox.Checker
}

func webOf(sys *execution.System) Web { return webSystem{sys: sys, cmd: sandbox.ExecCommander{}} }

// Failing gives the home page some time, since a pool of connections takes a while to try again. Only an answer with a
// server error counts: a page that is slow is not one that failed.
func (w webSystem) Failing(ctx context.Context) bool {
	if w.checker.Wait(ctx, w.sys.URL+"/", homeWait, nil) == nil {
		return false
	}
	client := w.checker.Client
	if client == nil {
		client = &http.Client{Timeout: homeWait}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, w.sys.URL+"/", nil)
	if err != nil {
		return false
	}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode >= http.StatusInternalServerError
}

// Restart restarts the container of the application. A closed sandbox has an entry point in front of it that keeps the
// port of the system, and so does one with a gateway.
func (w webSystem) Restart(ctx context.Context) error {
	app := w.sys.WebComponent()
	if w.sys.Network == "" && app == w.sys.Web {
		return errDirectPort
	}
	c := w.sys.Compose
	args := []string{"compose", "-p", c.Project}
	if c.ProjectDir != "" {
		args = append(args, "--project-directory", c.ProjectDir)
	}
	for _, f := range c.Files {
		args = append(args, "-f", f)
	}
	args = append(args, "restart", app)
	if out, err := w.cmd.Run(ctx, sandbox.Cmd{Name: "docker", Args: args}); err != nil {
		return fmt.Errorf("seed: restart %s: %w: %s", app, err, lastLine(out, nil))
	}
	if err := w.checker.Wait(ctx, w.sys.HealthURL, restartWait, nil); err != nil {
		return fmt.Errorf("seed: restart %s: %w", app, err)
	}
	return nil
}
